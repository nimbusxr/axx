package kafka

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/iskorotkov/avro/v2"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/twmb/franz-go/pkg/sr"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/nimbusxr/axx/internal/avrojson"
	"github.com/nimbusxr/axx/internal/protoload"
	_ "github.com/nimbusxr/axx/internal/protoload/googletype" // Google's common types, which Confluent's Protobuf serializers know
)

// The schemas a step writes a key or a value with, Avro, JSON Schema or
// Protobuf, and the Confluent wire format each is written in: magic byte 0,
// the schema's ID, then the Avro binary, the JSON, or Protobuf's message
// indexes and binary.

// format is the kind of a schema file, by its extension.
type format int

const (
	formatAvro format = iota + 1
	formatJSON
	formatProtobuf
)

func (f format) String() string {
	switch f {
	case formatJSON:
		return "JSON Schema"
	case formatProtobuf:
		return "Protobuf"
	}
	return "Avro"
}

// serde is the (de)serializer that writes and reads the format.
func (f format) serde() serde {
	switch f {
	case formatJSON:
		return serdeJSONSchema
	case formatProtobuf:
		return serdeProtobuf
	}
	return serdeAvro
}

func (f format) srType() sr.SchemaType {
	switch f {
	case formatJSON:
		return sr.TypeJSON
	case formatProtobuf:
		return sr.TypeProtobuf
	}
	return sr.TypeAvro
}

// schemaRef is a schema file a step names, and for a Protobuf file the
// message after its #: schemas/scan.proto#ShipmentScanned.
type schemaRef struct {
	text    string
	path    string
	message string
	format  format
}

func parseRef(ref string) (schemaRef, error) {
	path, message, _ := strings.Cut(strings.TrimSpace(ref), "#")
	r := schemaRef{text: ref, path: path, message: message}
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".avsc":
		r.format = formatAvro
	case ".json":
		r.format = formatJSON
	case ".proto":
		r.format = formatProtobuf
	default:
		return r, fmt.Errorf("Supported schema types are .avsc (Avro), .json (JSON Schema) and .proto (Protobuf): %s is none of them", ref) //nolint:staticcheck // user-facing message
	}
	if message != "" && r.format != formatProtobuf {
		return r, fmt.Errorf("%s names a message after its #, which only a Protobuf file (.proto) has", ref)
	}
	return r, nil
}

// localSchema is a schema file read and parsed: what it registers, and what
// writes a value with it.
type localSchema struct {
	ref  schemaRef
	text string // as it is registered
	// name is the name the record subject strategies give it: an Avro
	// record's full name, a JSON schema's title, a Protobuf message's full
	// name; "" for a schema that has none.
	name  string
	avro  avro.Schema
	json  *jsonschema.Schema
	proto *protoload.Set
	md    protoreflect.MessageDescriptor
	// imports are the files a Protobuf file imports, which are registered
	// first, and referenced.
	imports []protoImport
}

// protoImport is a file a Protobuf schema imports: its import path, its text
// and the files it imports in turn.
type protoImport struct {
	name    string
	text    string
	imports []protoImport
}

// loadSchema reads the schema file of ref, at path (found as the step finds
// files), whose imports are looked for next to it and then in the project.
func loadSchema(ref schemaRef, path, projectDir string) (*localSchema, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("Schema file not found: %s: %w", ref.path, err) //nolint:staticcheck // user-facing message
	}
	ls := &localSchema{ref: ref}
	switch ref.format {
	case formatAvro:
		if ls.avro, err = parseSchema(string(raw)); err != nil {
			return nil, fmt.Errorf("invalid Avro schema %s: %w", ref.path, err)
		}
		ls.text = compactSchema(raw, ls.avro)
		if named, ok := ls.avro.(*avro.RecordSchema); ok {
			ls.name = named.FullName()
		}
	case formatJSON:
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return nil, fmt.Errorf("invalid JSON Schema %s: %w", ref.path, err)
		}
		ls.text = compact.String()
		if ls.json, err = compileJSONSchema("file://"+filepath.ToSlash(path), raw); err != nil {
			return nil, fmt.Errorf("invalid JSON Schema %s: %w", ref.path, err)
		}
		var head struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal(raw, &head)
		ls.name = head.Title
	case formatProtobuf:
		dirs := []string{filepath.Dir(path)}
		if projectDir != "" {
			dirs = append(dirs, projectDir)
		}
		if ls.proto, err = protoload.Compile(filepath.Base(path), dirs); err != nil {
			return nil, fmt.Errorf("invalid Protobuf file %s: %w", ref.path, err)
		}
		fd := ls.proto.Main()
		if ref.message != "" {
			ls.md, err = protoload.MessageNamed(fd, ref.message)
		} else {
			ls.md, err = protoload.TheMessage(fd)
		}
		if err != nil {
			return nil, err
		}
		ls.text, ls.name = string(raw), string(ls.md.FullName())
		if ls.imports, err = importsOf(fd, dirs); err != nil {
			return nil, err
		}
	}
	return ls, nil
}

// compileJSONSchema compiles a JSON schema, draft 7 unless it says otherwise.
func compileJSONSchema(url string, raw []byte) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft7)
	if err := c.AddResource(url, doc); err != nil {
		return nil, err
	}
	return c.Compile(url)
}

// knownProtoTypes are the files Confluent's Protobuf serializer neither
// registers nor references (skip.known.types): the Schema Registry knows
// them.
func knownProtoType(name string) bool {
	return strings.HasPrefix(name, "google/protobuf/") || strings.HasPrefix(name, "google/type/") ||
		name == "confluent/meta.proto" || name == "confluent/type/decimal.proto"
}

// importsOf are the files fd imports that Confluent's serializer registers,
// each with its own, read from dirs.
func importsOf(fd protoreflect.FileDescriptor, dirs []string) ([]protoImport, error) {
	var out []protoImport
	imports := fd.Imports()
	for i := range imports.Len() {
		imp := imports.Get(i)
		name := imp.Path()
		if knownProtoType(name) {
			continue
		}
		var text []byte
		var err error
		for _, d := range dirs {
			if text, err = os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err == nil {
				break
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s imports %s, which is not next to it nor in the project", fd.Path(), name)
		}
		nested, err := importsOf(imp.FileDescriptor, dirs)
		if err != nil {
			return nil, err
		}
		out = append(out, protoImport{name: name, text: string(text), imports: nested})
	}
	return out, nil
}

// encode writes a key or a value (kind) of topic with the schema, from its
// JSON, as the producer's Confluent serializer does: under the subject its
// strategy for the kind names, with the schema ID the registry gives. The
// JSON is read with the schema first, so a key or a payload that does not
// fit it fails before the registry is asked anything.
func (ls *localSchema) encode(ctx context.Context, spec *clientSpec, reg *registry, topic, kind string, payload []byte, lenient bool) (b []byte, id int, subject string, err error) {
	strategy := spec.Registry.ValueStrategy
	if kind == "key" {
		strategy = spec.Registry.KeyStrategy
	}
	if subject, err = subjectName(strategy, topic, kind, ls); err != nil {
		return nil, 0, "", err
	}
	what := fmt.Sprintf("the %s kafka event's %s", topic, map[string]string{"key": "key", "value": "payload"}[kind])
	var avroValue any
	var body []byte
	switch ls.ref.format {
	case formatAvro:
		if avroValue, err = decodeAvroJSON(ls.avro, payload, lenient, topic, ls.ref.path); err != nil {
			return nil, 0, "", err
		}
	case formatJSON:
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
		if err != nil {
			return nil, 0, "", fmt.Errorf("%s is not JSON: %w", what, err)
		}
		if spec.Registry.FailInvalid {
			if err := ls.json.Validate(v); err != nil {
				return nil, 0, "", fmt.Errorf("%s does not match schema %s (json.fail.invalid.schema): %w", what, ls.ref.path, err)
			}
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, payload); err != nil {
			return nil, 0, "", err
		}
		body = compact.Bytes()
	case formatProtobuf:
		msg, err := protoload.FromJSON(ls.md, payload, ls.proto.Types())
		if err != nil {
			return nil, 0, "", fmt.Errorf("%s does not match %s in %s: %w", what, ls.md.FullName(), ls.ref.path, err)
		}
		if body, err = (proto.MarshalOptions{Deterministic: true}).Marshal(msg); err != nil {
			return nil, 0, "", err
		}
	}
	schema := sr.Schema{Schema: ls.text, Type: ls.ref.format.srType()}
	if ls.ref.format == formatProtobuf {
		if schema.References, err = reg.references(ctx, spec.Registry, ls.imports); err != nil {
			return nil, 0, "", err
		}
	}
	id, writer, err := reg.writerID(ctx, spec.Registry, subject, schema)
	if err != nil {
		return nil, 0, "", err
	}
	switch ls.ref.format {
	case formatAvro:
		b, err := avroBody(ls.avro, writer, avroValue, id, what)
		return b, id, subject, err
	case formatJSON:
		return wire(id, body), id, subject, nil
	}
	out, err := new(sr.ConfluentHeader).AppendEncode(nil, id, protoload.Indexes(ls.md, spec.Registry.Normalize))
	if err != nil {
		return nil, 0, "", err
	}
	return append(out, body...), id, subject, nil
}

// avroBody writes an Avro value with the registry's schema when it gave one
// (use.schema.id, use.latest.version), and otherwise the local one, framed
// with its ID.
func avroBody(local avro.Schema, writer *registered, value any, id int, what string) ([]byte, error) {
	s := local
	if writer != nil && writer.avro != nil {
		s = writer.avro
	}
	body, err := avrojson.Marshal(s, value)
	if err != nil {
		return nil, fmt.Errorf("serializing %s with schema %d: %w", what, id, err)
	}
	return wire(id, body), nil
}

// encodeAvroValue writes a value already read as Avro's generic
// representation, as encode writes one read from JSON.
func (ls *localSchema) encodeAvroValue(ctx context.Context, spec *clientSpec, reg *registry, topic string, value any) ([]byte, error) {
	subject, err := subjectName(spec.Registry.ValueStrategy, topic, "value", ls)
	if err != nil {
		return nil, err
	}
	id, writer, err := reg.writerID(ctx, spec.Registry, subject, sr.Schema{Schema: ls.text, Type: sr.TypeAvro})
	if err != nil {
		return nil, err
	}
	return avroBody(ls.avro, writer, value, id, "the "+topic+" kafka event's payload")
}

// subjectName names the registry subject of a key's or a value's schema, by
// the strategy: <topic>-<kind>, the schema's name (an Avro record's, a JSON
// schema's title, a Protobuf message's), or <topic>-<name>.
func subjectName(strategy, topic, kind string, ls *localSchema) (string, error) {
	switch strategy {
	case recordNameStrategy, topicRecordStrategy:
		short := strategy[strings.LastIndexByte(strategy, '.')+1:]
		if ls.name == "" {
			switch ls.ref.format {
			case formatJSON:
				return "", fmt.Errorf("%s names the subject by a JSON schema's title, and %s has none", short, ls.ref.path)
			default:
				return "", fmt.Errorf("%s needs a record schema, got %s", short, ls.avro.Type())
			}
		}
		if strategy == recordNameStrategy {
			return ls.name, nil
		}
		return topic + "-" + ls.name, nil
	}
	return topic + "-" + kind, nil
}

// references registers, or looks up, the files a Protobuf schema imports, as
// Confluent's serializer does before the schema itself: each after the ones
// it imports, under the subject of reference.subject.name.strategy, and
// references the version that gives.
func (r *registry) references(ctx context.Context, spec registrySpec, imports []protoImport) ([]sr.SchemaReference, error) {
	var out []sr.SchemaReference
	for _, imp := range imports {
		nested, err := r.references(ctx, spec, imp.imports)
		if err != nil {
			return nil, err
		}
		subject := imp.name
		if spec.QualifiedReferences {
			subject = strings.ReplaceAll(strings.TrimSuffix(imp.name, ".proto"), "/", ".")
		}
		schema := sr.Schema{Schema: imp.text, Type: sr.TypeProtobuf, References: nested}
		if spec.Normalize {
			ctx = sr.WithParams(ctx, sr.Normalize)
		}
		var version int
		switch {
		case spec.UseLatest:
			got, err := r.cl.SchemaByVersion(ctx, subject, -1)
			if err != nil {
				return nil, fmt.Errorf("reading the latest schema of subject %s, which %s is: %w", subject, imp.name, err)
			}
			version = got.Version
		default:
			if spec.AutoRegister && !spec.ReferenceLookupOnly {
				if _, err := r.cl.RegisterSchema(ctx, subject, schema, -1, -1); err != nil {
					return nil, fmt.Errorf("registering %s under subject %s: %w", imp.name, subject, err)
				}
			}
			got, err := r.cl.LookupSchema(ctx, subject, schema)
			if err != nil {
				return nil, fmt.Errorf("looking %s up under subject %s: %w", imp.name, subject, err)
			}
			version = got.Version
		}
		out = append(out, sr.SchemaReference{Name: imp.name, Subject: subject, Version: version})
	}
	return out, nil
}

// stringKeySchema is the JSON schema Confluent's JSON Schema serializer
// writes a String key with, as its schema generator makes it.
const stringKeySchema = `{"$schema":"http://json-schema.org/draft-07/schema#","title":"String","type":"string"}`

// registered is a schema of the Schema Registry, parsed to read with.
type registered struct {
	typ   sr.SchemaType
	avro  avro.Schema
	json  *jsonschema.Schema
	proto *protoload.Set
}

// parseRegistered parses a schema the registry gave for id, with the files
// its references name.
func (r *registry) parseRegistered(ctx context.Context, id int, got sr.Schema) (*registered, error) {
	out := &registered{typ: got.Type}
	var err error
	switch got.Type {
	case sr.TypeAvro:
		out.avro, err = parseSchema(got.Schema)
	case sr.TypeJSON:
		out.json, err = compileJSONSchema(fmt.Sprintf("registry:///schemas/%d", id), []byte(got.Schema))
	case sr.TypeProtobuf:
		srcs := map[string]string{}
		if err := r.referencedFiles(ctx, got.References, srcs); err != nil {
			return nil, err
		}
		main := fmt.Sprintf("schema-%d.proto", id)
		srcs[main] = got.Schema
		out.proto, err = protoload.CompileSources(srcs, main, false)
	default:
		return nil, fmt.Errorf("schema %d is of the type %s, which axx cannot read", id, got.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("schema %d: %w", id, err)
	}
	return out, nil
}

// referencedFiles fetches the files a Protobuf schema's references name, and
// theirs, by the names it imports them by.
func (r *registry) referencedFiles(ctx context.Context, refs []sr.SchemaReference, srcs map[string]string) error {
	for _, ref := range refs {
		if _, ok := srcs[ref.Name]; ok {
			continue
		}
		got, err := r.cl.SchemaByVersion(ctx, ref.Subject, ref.Version)
		if err != nil {
			return fmt.Errorf("fetching %s (subject %s, version %d) from the registry: %w", ref.Name, ref.Subject, ref.Version, err)
		}
		srcs[ref.Name] = got.Schema.Schema
		if err := r.referencedFiles(ctx, got.References, srcs); err != nil {
			return err
		}
	}
	return nil
}
