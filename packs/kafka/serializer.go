package kafka

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/iskorotkov/avro/v2"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/nimbusxr/axx/core"
)

// What other packs reuse to produce a topic's records as the publish steps
// do, at rates of their own: the producer of a service's topic, its
// options, and its serialization.

// producerSpec is the producer configuration of topic on the service: its
// topic client's, or that of a topic client with no properties.
func (s *Service) producerSpec(topic string) (*clientSpec, *registry, error) {
	if tc, ok := s.client(topic); ok {
		return tc.producer, tc.preg, nil
	}
	spec, _, err := translate(roleProducer, s.Brokers, nil)
	if err != nil {
		return nil, nil, err
	}
	return spec, nil, nil
}

// Producer returns the client the publish steps produce topic's records
// with on the service: that of the topic client the scenario created for
// topic or, without one, that of a topic client with no properties. Every
// topic client of the run with the same producer configuration shares it,
// and the run closes it when it ends: do not close it.
func (s *Service) Producer(sc *core.Scenario, topic string) (*kgo.Client, error) {
	if tc, ok := s.client(topic); ok {
		return tc.prod, nil
	}
	spec, _, err := s.producerSpec(topic)
	if err != nil {
		return nil, err
	}
	return producerFor(sc.Suite(), spec)
}

// ProducerOpts returns the options Producer's client is made with: its
// connection's (brokers, client.id, security.protocol, SASL, TLS and their
// timeouts) and its producing's (acks, idempotence, compression, linger,
// batch and buffer sizes, retries, partitioner), for a pack that makes a
// client of its own (and closes it), to produce at a rate the shared one is
// not tuned for, say. Options appended after them take precedence.
func (s *Service) ProducerOpts(sc *core.Scenario, topic string) ([]kgo.Opt, error) {
	spec, _, err := s.producerSpec(topic)
	if err != nil {
		return nil, err
	}
	return producerOpts(spec, sc.Suite().ResolvePath)
}

// Serializer returns the serialization of topic's producer on the service:
// that of the topic client the scenario created for topic or, without one,
// that of a topic client with no properties, which writes keys and values
// as text.
func (s *Service) Serializer(sc *core.Scenario, topic string) (*Serializer, error) {
	spec, reg, err := s.producerSpec(topic)
	if err != nil {
		return nil, err
	}
	if reg == nil && (spec.Key.registered() || spec.Value.registered()) {
		if reg, err = registryFor(sc.Suite(), spec); err != nil {
			return nil, err
		}
	}
	cfg, err := configOf(sc.Suite())
	if err != nil {
		return nil, err
	}
	return &Serializer{topic: topic, spec: spec, reg: reg, lenient: cfg.LenientUnions, schemas: map[string]*localSchema{}}, nil
}

// Serializer writes a topic's record keys and values as its producer
// writes those of the events the publish steps publish: with its key and
// value serializers and, for the Confluent serializers (Avro, JSON Schema,
// Protobuf), its Schema Registry, its subject name strategies and its way
// to the schema ID (auto.register.schemas, use.schema.id,
// use.latest.version, or a lookup). It keeps the schemas it parsed and the
// IDs it was given, and is safe for concurrent use: a schema that several
// records need at once is registered once.
type Serializer struct {
	topic   string
	spec    *clientSpec
	reg     *registry
	lenient bool

	mu      sync.Mutex
	schemas map[string]*localSchema
}

// Key serializes a record key as the publish steps serialize an event's key
// of text: its text with a String or ByteArray serializer; with
// KafkaAvroSerializer or KafkaJsonSchemaSerializer, a string of their schema
// under the key subject, in the Confluent wire format.
func (z *Serializer) Key(ctx context.Context, key string) ([]byte, error) {
	b, _, err := serializeKey(ctx, z.spec, z.reg, z.topic, &key, nil, z.lenient)
	return b, err
}

// AvroValue serializes value as the "is published using schema" step does
// an event's payload with an .avsc: as a value of schema (an .avsc's text)
// under the subject the producer's value.subject.name.strategy names, with
// the schema ID the registry gives, in Avro's binary encoding framed in the
// Confluent wire format (magic byte 0, the ID in four big-endian bytes, the
// Avro bytes). value is in the generic representation of
// github.com/iskorotkov/avro/v2: a record a map[string]any of its fields, an
// int an int, a long an int64, a union's value nil or map[string]any{"<branch
// type>": value}. The producer must serialize values with
// KafkaAvroSerializer.
func (z *Serializer) AvroValue(ctx context.Context, schema string, value any) ([]byte, error) {
	ls, err := z.text(formatAvro, schema)
	if err != nil {
		return nil, err
	}
	return ls.encodeAvroValue(ctx, z.spec, z.reg, z.topic, value)
}

// AvroJSON is AvroValue for a value in Avro's JSON encoding, which an
// event's payload file holds, read as the publish step reads it (with
// packs.kafka.lenientUnions).
func (z *Serializer) AvroJSON(ctx context.Context, schema string, payload []byte) ([]byte, error) {
	ls, err := z.text(formatAvro, schema)
	if err != nil {
		return nil, err
	}
	b, _, _, err := ls.encode(ctx, z.spec, z.reg, z.topic, "value", payload, z.lenient)
	return b, err
}

// JSONSchemaValue serializes a JSON payload as the "is published using
// schema" step does with a .json schema: under the subject the producer's
// value.subject.name.strategy names (the schema's title for the record
// strategies), with the schema ID the registry gives, as magic byte 0, the
// ID in four big-endian bytes and the JSON, compact; checked against the
// schema first with json.fail.invalid.schema. schema is the schema's text.
// The producer must serialize values with KafkaJsonSchemaSerializer.
func (z *Serializer) JSONSchemaValue(ctx context.Context, schema string, payload []byte) ([]byte, error) {
	ls, err := z.text(formatJSON, schema)
	if err != nil {
		return nil, err
	}
	b, _, _, err := ls.encode(ctx, z.spec, z.reg, z.topic, "value", payload, z.lenient)
	return b, err
}

// ProtobufJSON serializes a payload in proto JSON as the "is published
// using schema" step does with a .proto: as message (its full name, its name
// in the file's package, or "" for the file's one message) of protoFile, a
// path, whose imports are found next to it; under the subject the producer's
// value.subject.name.strategy names, the files it imports registered first;
// as magic byte 0, the ID in four big-endian bytes, Confluent's message
// indexes and the message's binary. The producer must serialize values with
// KafkaProtobufSerializer.
func (z *Serializer) ProtobufJSON(ctx context.Context, protoFile, message string, payload []byte) ([]byte, error) {
	if err := needsSerializer(z.spec, z.topic, formatProtobuf); err != nil {
		return nil, err
	}
	key := "proto\x00" + protoFile + "#" + message
	z.mu.Lock()
	ls, ok := z.schemas[key]
	z.mu.Unlock()
	if !ok {
		var err error
		ref := schemaRef{text: protoFile, path: protoFile, message: message, format: formatProtobuf}
		if ls, err = loadSchema(ref, protoFile, ""); err != nil {
			return nil, err
		}
		z.mu.Lock()
		z.schemas[key] = ls
		z.mu.Unlock()
	}
	b, _, _, err := ls.encode(ctx, z.spec, z.reg, z.topic, "value", payload, z.lenient)
	return b, err
}

// text returns a schema of a format given as its text, parsed once.
func (z *Serializer) text(f format, text string) (*localSchema, error) {
	if err := needsSerializer(z.spec, z.topic, f); err != nil {
		return nil, err
	}
	key := f.String() + "\x00" + text
	z.mu.Lock()
	ls, ok := z.schemas[key]
	z.mu.Unlock()
	if ok {
		return ls, nil
	}
	ls = &localSchema{ref: schemaRef{text: "the schema", path: "the schema", format: f}}
	switch f {
	case formatAvro:
		s, err := parseSchema(text)
		if err != nil {
			return nil, fmt.Errorf("invalid Avro schema: %w", err)
		}
		ls.avro, ls.text = s, compactSchema([]byte(text), s)
		// Messages name the schema as the type it is.
		ls.ref.path = string(s.Type())
		if named, ok := s.(avro.NamedSchema); ok {
			ls.ref.path = named.FullName()
		}
		if named, ok := s.(*avro.RecordSchema); ok {
			ls.name = named.FullName()
		}
	case formatJSON:
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(text)); err != nil {
			return nil, fmt.Errorf("invalid JSON Schema: %w", err)
		}
		s, err := compileJSONSchema("axx:///serializer.json", []byte(text))
		if err != nil {
			return nil, fmt.Errorf("invalid JSON Schema: %w", err)
		}
		ls.json, ls.text = s, compact.String()
		var head struct {
			Title string `json:"title"`
		}
		_ = json.Unmarshal([]byte(text), &head)
		ls.name = head.Title
	}
	z.mu.Lock()
	z.schemas[key] = ls
	z.mu.Unlock()
	return ls, nil
}

// RecordHeaders are the record headers the publish steps send for an
// event's headers: a null value as the text null, as the Java client sent
// String.valueOf(null).
func RecordHeaders(headers []Header) []kgo.RecordHeader {
	var out []kgo.RecordHeader
	for _, h := range headers {
		v := "null"
		if h.Value != nil {
			v = *h.Value
		}
		out = append(out, kgo.RecordHeader{Key: h.Key, Value: []byte(v)})
	}
	return out
}

// Deserializer returns the deserialization of topic's consumer on the
// service: that of the topic client the scenario created for topic or,
// without one, that of a topic client with no properties, which reads keys
// and values as text.
func (s *Service) Deserializer(sc *core.Scenario, topic string) (*Deserializer, error) {
	if tc, ok := s.client(topic); ok {
		return &Deserializer{d: tc.deser}, nil
	}
	spec, _, err := translate(roleConsumer, s.Brokers, nil)
	if err != nil {
		return nil, err
	}
	d, err := deserializersFor(sc.Suite(), spec)
	if err != nil {
		return nil, err
	}
	return &Deserializer{d: d}, nil
}

// Deserializer reads a topic's records as the consumer checks read them:
// with its key and value deserializers and, for the Confluent
// deserializers, the schema each record names in the Schema Registry. It is
// safe for concurrent use.
type Deserializer struct{ d *deserializers }

// Decode reads a record as the consumer checks do: its key and value as
// text (an Avro value as Avro's text form of it, a JSON Schema one as its
// JSON, a Protobuf one as proto JSON), the schema IDs they name, its headers
// and metadata. A key or a value it cannot read is an error, and the Record
// then has what it could read.
func (z *Deserializer) Decode(ctx context.Context, r *kgo.Record) (Record, error) {
	d, _ := z.d.decode(ctx, r)
	rec := Record{
		Topic: r.Topic, Partition: r.Partition, Offset: r.Offset, Timestamp: r.Timestamp,
		Key: d.Key, Value: d.Value, KeySchemaID: d.KeySchemaID, ValueSchemaID: d.SchemaID, Headers: d.Headers,
	}
	switch {
	case d.KeyErr != "":
		return rec, fmt.Errorf("the key: %s", d.KeyErr)
	case d.ValueErr != "":
		return rec, fmt.Errorf("the value: %s", d.ValueErr)
	}
	return rec, nil
}
