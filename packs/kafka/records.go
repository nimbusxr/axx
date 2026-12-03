package kafka

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sr"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/avrojson"
	"github.com/nimbusxr/axx/internal/compat/jsonx"
	"github.com/nimbusxr/axx/internal/protoload"
)

// deserializers is a topic client's consumer-side key and value
// deserialization; records cache their decoded form per configuration.
type deserializers struct {
	id         string
	key, value serde
	reg        *registry
	// validate checks JSON Schema keys and values against their schema
	// (json.fail.invalid.schema).
	validate bool
}

// decoded is a record as the steps see it: the deserialized key, the
// value's toString() (for Avro, GenericData's rendering of the record) and
// the header values as strings.
type decoded struct {
	Key         *string
	KeyErr      string
	KeySchemaID int
	Value       *string
	ValueErr    string
	SchemaID    int
	Headers     []Header

	docOnce sync.Once
	doc     any
	docErr  error
}

// Header is a Kafka record header: its key and its value as text, nil for a
// null value. An Event's Headers are those it is published with, and the
// records the assertions read keep theirs the same way.
type Header struct {
	Key   string
	Value *string // nil for a null header value
}

// deserializersFor are the key and value deserializers of a consumer spec.
func deserializersFor(suite *core.Suite, spec *clientSpec) (*deserializers, error) {
	d := &deserializers{key: spec.Key, value: spec.Value, validate: spec.Registry.FailInvalid}
	if spec.Key.registered() || spec.Value.registered() {
		var err error
		if d.reg, err = registryFor(suite, spec); err != nil {
			return nil, err
		}
	}
	d.id = fmt.Sprintf("%d/%d/%v/%p", spec.Key, spec.Value, d.validate, d.reg)
	return d, nil
}

// view returns the record decoded with d, decoding it on first use.
func (r *record) view(ctx context.Context, d *deserializers) *decoded {
	r.mu.Lock()
	v, ok := r.views[d.id]
	r.mu.Unlock()
	if ok {
		return v
	}
	v, transient := d.decode(ctx, r.Record)
	if !transient {
		r.mu.Lock()
		if r.views == nil {
			r.views = map[string]*decoded{}
		}
		r.views[d.id] = v
		r.mu.Unlock()
	}
	return v
}

// decode deserializes a record. transient reports a failure worth retrying
// (the registry could not be reached), which is not cached.
func (d *deserializers) decode(ctx context.Context, r *kgo.Record) (_ *decoded, transient bool) {
	out := &decoded{}
	var err error
	var t1, t2 bool
	out.Key, out.KeySchemaID, t1, err = d.one(ctx, d.key, r.Key)
	if err != nil {
		out.KeyErr = err.Error()
	}
	out.Value, out.SchemaID, t2, err = d.one(ctx, d.value, r.Value)
	if err != nil {
		out.ValueErr = err.Error()
	}
	for _, h := range r.Headers {
		hv := Header{Key: h.Key}
		if h.Value != nil {
			s := javaString(h.Value)
			hv.Value = &s
		}
		out.Headers = append(out.Headers, hv)
	}
	return out, t1 || t2
}

func (d *deserializers) one(ctx context.Context, kind serde, b []byte) (text *string, schemaID int, transient bool, err error) {
	if b == nil {
		return nil, 0, false, nil
	}
	if !kind.registered() {
		s := javaString(b)
		return &s, 0, false, nil
	}
	f := kind.format()
	if len(b) < 5 || b[0] != 0 {
		return nil, 0, false, fmt.Errorf("not in the Confluent %s wire format (magic byte 0 and a schema ID)", f)
	}
	id := int(binary.BigEndian.Uint32(b[1:5]))
	s, err := d.reg.schema(ctx, id)
	if err != nil {
		return nil, id, true, err
	}
	if s.typ != f.srType() {
		return nil, id, false, fmt.Errorf("schema %d is %s, and the %s reads %s", id, s.typ, kind.class(true)[strings.LastIndexByte(kind.class(true), '.')+1:], f)
	}
	var str string
	switch f {
	case formatAvro:
		v, err := avrojson.DecodeBinary(s.avro, b[5:])
		if err != nil {
			return nil, id, false, fmt.Errorf("decoding with schema %d: %w", id, err)
		}
		str = avrojson.ObjectString(s.avro, v)
	case formatJSON:
		body := b[5:]
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
		if err != nil {
			return nil, id, false, fmt.Errorf("the JSON of schema %d: %w", id, err)
		}
		if d.validate && s.json != nil {
			if err := s.json.Validate(v); err != nil {
				return nil, id, false, fmt.Errorf("it does not match schema %d (json.fail.invalid.schema): %w", id, err)
			}
		}
		// A JSON string is the text it holds, as the deserializer gives a String.
		if t, ok := v.(string); ok {
			str = t
		} else {
			str = javaString(body)
		}
	case formatProtobuf:
		index, body, err := new(sr.ConfluentHeader).DecodeIndex(b[5:], 64)
		if err != nil {
			return nil, id, false, fmt.Errorf("the message indexes of schema %d: %w", id, err)
		}
		md, err := protoload.AtIndexes(s.proto.Main(), index, false)
		if err != nil {
			return nil, id, false, fmt.Errorf("schema %d: %w", id, err)
		}
		m := dynamicpb.NewMessage(md)
		if err := proto.Unmarshal(body, m); err != nil {
			return nil, id, false, fmt.Errorf("decoding %s with schema %d: %w", md.FullName(), id, err)
		}
		out, err := protoload.MarshalJSON(m, s.proto.Types())
		if err != nil {
			return nil, id, false, err
		}
		str = string(out)
	}
	return &str, id, false, nil
}

// wireID is the schema ID bytes a (de)serializer of kind wrote name, in the
// Confluent wire format: 0 for bytes in no schema.
func wireID(kind serde, b []byte) int {
	if !kind.registered() || len(b) < 5 || b[0] != 0 {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[1:5]))
}

// javaString is new String(bytes, UTF_8): malformed input becomes U+FFFD.
func javaString(b []byte) string { return strings.ToValidUTF8(string(b), "�") }

// payloadDoc parses the value like json-path-assert does (json-smart),
// once per decoded record.
func (d *decoded) payloadDoc() (any, error) {
	d.docOnce.Do(func() {
		if d.Value == nil {
			d.docErr = errors.New("the record has no value (tombstone)")
			return
		}
		d.doc, d.docErr = jsonx.Parse(*d.Value)
	})
	return d.doc, d.docErr
}

// headerValues returns the values of header key (distinct for the "headers
// match" step).
func (d *decoded) headerValues(key string, distinct bool) []*string {
	var out []*string
	for _, h := range d.Headers {
		if h.Key != key {
			continue
		}
		if distinct && containsValue(out, h.Value) {
			continue
		}
		out = append(out, h.Value)
	}
	return out
}

func containsValue(vs []*string, v *string) bool {
	for _, x := range vs {
		if (x == nil) == (v == nil) && (x == nil || *x == *v) {
			return true
		}
	}
	return false
}

// recordInfo is a record as world values and failure reports show it.
type recordInfo struct {
	Topic       string       `json:"topic"`
	Partition   int32        `json:"partition"`
	Offset      int64        `json:"offset"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Key         *string      `json:"key"`
	Headers     []headerInfo `json:"headers,omitempty"`
	Value       any          `json:"value"`
	KeySchemaID int          `json:"keySchemaId,omitempty"`
	SchemaID    int          `json:"schemaId,omitempty"`
	Error       string       `json:"error,omitempty"`
	Mismatch    string       `json:"mismatch,omitempty"`
}

type headerInfo struct {
	Key   string  `json:"key"`
	Value *string `json:"value"`
}

// info describes a record; limit truncates long values (0: no limit).
func info(r *record, d *decoded, limit int) recordInfo {
	out := recordInfo{
		Topic: r.Topic, Partition: r.Partition, Offset: r.Offset, Key: d.Key, KeySchemaID: d.KeySchemaID, SchemaID: d.SchemaID,
		Error: strings.TrimSpace(d.KeyErr + " " + d.ValueErr),
	}
	if !r.Timestamp.IsZero() {
		out.Timestamp = r.Timestamp.UTC().Format(time.RFC3339Nano)
	}
	for _, h := range d.Headers {
		out.Headers = append(out.Headers, headerInfo(h))
	}
	if d.Value != nil {
		text := *d.Value
		switch {
		case limit > 0 && len(text) > limit:
			out.Value = text[:limit] + "…"
		case json.Valid([]byte(text)):
			out.Value = json.RawMessage(text)
		default:
			out.Value = text
		}
	}
	return out
}
