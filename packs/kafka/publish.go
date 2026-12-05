package kafka

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/iskorotkov/avro/v2"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sr"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/avrojson"
	"github.com/nimbusxr/axx/internal/compat/jsonx"
	"github.com/nimbusxr/axx/internal/compat/jvalue"
)

// addClient creates a topic client from the Java properties in t (nil for
// the defaults).
func addClient(sc *core.Scenario, svc *Service, topic string, t *core.Table) error {
	if _, ok := svc.client(topic); ok {
		return fmt.Errorf("Kafka topic client already exists: %s", topic) //nolint:staticcheck // user-facing message
	}
	var producerProps, consumerProps []prop
	if t != nil {
		pairs, err := t.Pairs()
		if err != nil {
			return err
		}
		for _, p := range pairs {
			key, isProducer := strings.CutPrefix(p.Key, "producer.")
			if !isProducer {
				var isConsumer bool
				if key, isConsumer = strings.CutPrefix(p.Key, "consumer."); !isConsumer {
					sc.Log("warning: property %q is ignored: prefix it with producer. or consumer.", p.Key)
					continue
				}
			}
			if p.Null {
				return fmt.Errorf("property %s has no value", p.Key)
			}
			pr := prop{Key: key, Value: p.Value}
			if isProducer {
				producerProps = append(producerProps, pr)
			} else {
				consumerProps = append(consumerProps, pr)
			}
		}
	}
	cfg, err := configOf(sc.Suite())
	if err != nil {
		return err
	}
	pspec, notes, err := translate(roleProducer, svc.Brokers, producerProps)
	if err != nil {
		return err
	}
	cspec, cnotes, err := translate(roleConsumer, svc.Brokers, consumerProps)
	if err != nil {
		return err
	}
	for _, n := range append(notes, cnotes...) {
		sc.Log("%s", n)
	}
	tc := &TopicClient{Topic: topic, Service: svc, producer: pspec, consumer: cspec}
	if tc.prod, err = producerFor(sc.Suite(), pspec); err != nil {
		return fmt.Errorf("creating the %s producer: %w", topic, err)
	}
	if pspec.Key.registered() || pspec.Value.registered() {
		if tc.preg, err = registryFor(sc.Suite(), pspec); err != nil {
			return err
		}
	}
	if tc.deser, err = deserializersFor(sc.Suite(), cspec); err != nil {
		return err
	}
	if tc.tailer, err = tailerFor(sc.Suite(), cspec, topic, cfg.MaxRecords); err != nil {
		return fmt.Errorf("creating the %s consumer: %w", topic, err)
	}
	svc.mu.Lock()
	defer svc.mu.Unlock()
	for _, c := range svc.clients {
		if c.Topic == topic {
			return fmt.Errorf("Kafka topic client already exists: %s", topic) //nolint:staticcheck // user-facing message
		}
	}
	svc.clients = append(svc.clients, tc)
	sc.Exchanged(core.Exchange{Peer: topic, Kind: "topic"})
	return nil
}

func loadPayload(sc *core.Scenario, ev *Event, file string) error {
	path, err := sc.ResolvePath(file)
	if err != nil {
		return fmt.Errorf("Error reading file: %w", err) //nolint:staticcheck // user-facing message
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Error reading file: %w", err) //nolint:staticcheck // user-facing message
	}
	ev.Payload, ev.Tombstone = string(b), false
	return nil
}

// setProperties sets each row's JSONPath to its value, which means what it
// says (ADR 0014): `42` the number, `"42"` the string, `null` JSON null, and
// `undefined` removes the property. Each property must be in the payload, as
// DocumentContext.set and delete need.
func setProperties(ev *Event, t *core.Table) error {
	pairs, err := t.Pairs()
	if err != nil {
		return err
	}
	values := make([]core.Value, len(pairs))
	for i, p := range pairs {
		if values[i], err = core.ParseValue(p.Value, p.Null, true); err != nil {
			return fmt.Errorf("%s: %w", p.Key, err)
		}
	}
	doc, err := parsePayload(ev)
	if err != nil {
		return err
	}
	for i, p := range pairs {
		if values[i].Undefined() {
			err = deletePath(doc, p.Key)
		} else {
			var v any
			if v, err = jvalue.SmartValue(values[i]); err == nil {
				err = setPath(doc, p.Key, v)
			}
		}
		if err != nil {
			return err
		}
	}
	return writePayload(ev, doc)
}

func setProperty(ev *Event, path string, v any) error {
	doc, err := parsePayload(ev)
	if err != nil {
		return err
	}
	if err := setPath(doc, path, v); err != nil {
		return err
	}
	return writePayload(ev, doc)
}

func parsePayload(ev *Event) (any, error) {
	if ev.Tombstone {
		return nil, fmt.Errorf("the kafka event is a tombstone, with no payload: set its payload from a file first")
	}
	doc, err := jsonx.Parse(ev.Payload)
	if err != nil {
		return nil, fmt.Errorf("the kafka event payload is not JSON: %w", err)
	}
	return doc, nil
}

func setPath(doc any, path string, v any) error {
	return pathError(path, jsonx.Set(doc, path, v))
}

func deletePath(doc any, path string) error {
	return pathError(path, jsonx.Delete(doc, path))
}

// pathError says why a property of the payload could not be set or removed.
func pathError(path string, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	var je *jsonx.Error
	if errors.As(err, &je) {
		msg = je.JavaMessage()
		if je.Kind.Is(jsonx.PathNotFound) && je.NoMessage {
			msg = path + " does not exist in the payload; the property must already be there (set it in the payload file)"
		}
	}
	return fmt.Errorf("Property not found in Kafka event payload: %s", msg) //nolint:staticcheck // user-facing message
}

func writePayload(ev *Event, doc any) error {
	s, err := jsonx.Marshal(doc)
	if err != nil {
		return err
	}
	ev.Payload = s
	return nil
}

// serializeKey applies the producer's key serializer to an event's key.
func (tc *TopicClient) serializeKey(sc *core.Scenario, ev *Event) ([]byte, string, error) {
	var ls *localSchema
	if ev.KeySchema != "" && ev.Key != nil {
		ref, err := parseRef(ev.KeySchema)
		if err != nil {
			return nil, "", err
		}
		if ls, err = tc.loadSchema(sc, ref); err != nil {
			return nil, "", err
		}
	}
	cfg, err := configOf(sc.Suite())
	if err != nil {
		return nil, "", err
	}
	return serializeKey(sc.Context(), tc.producer, tc.preg, tc.Topic, ev.Key, ls, cfg.LenientUnions)
}

// serializeKey applies a producer's key serializer to a key of topic: with a
// schema of its own (ls), as the Confluent serializer of its kind writes it;
// otherwise its text, or with KafkaAvroSerializer and
// KafkaJsonSchemaSerializer a string of their schema under the key subject.
func serializeKey(ctx context.Context, spec *clientSpec, reg *registry, topic string, key *string, ls *localSchema, lenient bool) ([]byte, string, error) {
	if key == nil {
		return nil, "", nil
	}
	if ls != nil {
		if spec.Key != ls.ref.format.serde() {
			return nil, "", fmt.Errorf("the key's schema %s is %s, and the %s kafka topic client serializes keys with %sSerializer: "+
				"set producer.key.serializer=%s and producer.schema.registry.url", ls.ref.text, ls.ref.format, topic, spec.Key, ls.ref.format.serde().class(false))
		}
		b, _, subject, err := ls.encode(ctx, spec, reg, topic, "key", []byte(*key), lenient)
		if err != nil {
			return nil, "", fmt.Errorf("serializing the key: %w", err)
		}
		return b, subject, nil
	}
	var text string
	switch spec.Key {
	case serdeAvro:
		// KafkaAvroSerializer writes a String key with the primitive "string" schema.
		text = `"string"`
	case serdeJSONSchema:
		text = stringKeySchema
	case serdeProtobuf:
		return nil, "", fmt.Errorf("the %s kafka topic client serializes keys with KafkaProtobufSerializer, which writes messages, not text: "+
			"give the key its schema with \"the %s kafka event key schema is <file>.proto\", and its fields with \"key properties are\"", topic, topic)
	default:
		return []byte(*key), "", nil
	}
	subject := topic + "-key"
	if strategy := spec.Registry.KeyStrategy; strategy != topicNameStrategy {
		return nil, "", fmt.Errorf("%s needs a record schema, got string: a key of text has the subject %s", strategy[strings.LastIndexByte(strategy, '.')+1:], subject)
	}
	id, _, err := reg.writerID(ctx, spec.Registry, subject, sr.Schema{Schema: text, Type: spec.Key.format().srType()})
	if err != nil {
		return nil, "", fmt.Errorf("serializing the key: %w", err)
	}
	var b []byte
	if spec.Key == serdeAvro {
		if b, err = avrojson.Marshal(avro.MustParse(`"string"`), *key); err != nil {
			return nil, "", fmt.Errorf("serializing the key: %w", err)
		}
	} else {
		b, _ = json.Marshal(*key)
	}
	return wire(id, b), subject, nil
}

// wire is the Confluent wire format of Avro and JSON Schema: magic byte 0,
// the schema ID (4 bytes, big-endian) and the Avro binary or the JSON.
func wire(id int, body []byte) []byte {
	out := append([]byte{0, 0, 0, 0, 0}, body...)
	binary.BigEndian.PutUint32(out[1:5], uint32(id))
	return out
}

// needsSerializer refuses to publish with a schema of a format through a
// producer that does not serialize values with that format's serializer.
func needsSerializer(spec *clientSpec, topic string, f format) error {
	if spec.Value != f.serde() {
		return fmt.Errorf("the %s kafka topic client serializes values with %sSerializer; publishing with %s schema needs "+
			"producer.value.serializer=%s and producer.schema.registry.url", topic, spec.Value, map[format]string{formatAvro: "an Avro", formatJSON: "a JSON", formatProtobuf: "a Protobuf"}[f], f.serde().class(false))
	}
	return nil
}

// decodeAvroJSON reads a payload in Avro's JSON encoding as a value of
// schema, named in messages by name.
func decodeAvroJSON(schema avro.Schema, payload []byte, lenient bool, topic, name string) (any, error) {
	value, err := avrojson.Decode(schema, payload, avrojson.Options{LenientUnions: lenient})
	if err != nil {
		hint := ""
		var de *avrojson.Error
		if errors.As(err, &de) && strings.Contains(de.Msg, "union value") && !lenient {
			hint = " (Avro's JSON encoding wraps union values as {\"<branch>\": value}; set packs.kafka.lenientUnions to accept bare values)"
		}
		return nil, fmt.Errorf("the %s kafka event payload does not match schema %s: %w%s", topic, name, err, hint)
	}
	return value, nil
}

// compactSchema is the schema text registered for an .avsc: its JSON
// compacted, or the parsed schema's when it is not valid JSON.
func compactSchema(raw []byte, schema avro.Schema) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return schema.String()
	}
	return compact.String()
}

// loadSchema reads the schema file a step names, found as the step finds
// files.
func (tc *TopicClient) loadSchema(sc *core.Scenario, ref schemaRef) (*localSchema, error) {
	path, err := sc.ResolvePath(ref.path)
	if err != nil {
		return nil, fmt.Errorf("Schema file not found: %s: %w", ref.path, err) //nolint:staticcheck // user-facing message
	}
	return loadSchema(ref, path, sc.Suite().ProjectDir())
}

// publishWithSchema publishes an event with a schema file: Avro (.avsc),
// JSON Schema (.json) or Protobuf (.proto, its message after a #), written
// as the producer's Confluent serializer of that kind writes it.
func (tc *TopicClient) publishWithSchema(sc *core.Scenario, ev *Event, schemaRef string) error {
	ref, err := parseRef(schemaRef)
	if err != nil {
		return err
	}
	if err := needsSerializer(tc.producer, tc.Topic, ref.format); err != nil {
		return err
	}
	if ev.Tombstone {
		// A serializer writes no value for null, whatever its schema.
		return tc.produce(sc, ev, nil, published{Schema: schemaRef})
	}
	ls, err := tc.loadSchema(sc, ref)
	if err != nil {
		return err
	}
	cfg, err := configOf(sc.Suite())
	if err != nil {
		return err
	}
	b, id, subject, err := ls.encode(sc.Context(), tc.producer, tc.preg, tc.Topic, "value", []byte(ev.Payload), cfg.LenientUnions)
	if err != nil {
		return err
	}
	sc.Attach("application/json", []byte(ev.Payload), tc.Topic+" kafka event")
	return tc.produce(sc, ev, b, published{SchemaID: id, Subject: subject, Schema: schemaRef})
}

func (tc *TopicClient) publishPlain(sc *core.Scenario, ev *Event) error {
	if ev.Tombstone {
		return tc.produce(sc, ev, nil, published{})
	}
	if v := tc.producer.Value; v.registered() {
		return fmt.Errorf("the %s kafka topic client serializes values with %sSerializer: publish with \"is published using schema <file>%s\"",
			tc.Topic, v, map[format]string{formatAvro: ".avsc", formatJSON: ".json", formatProtobuf: ".proto"}[v.format()])
	}
	sc.Attach("text/plain", []byte(ev.Payload), tc.Topic+" kafka event")
	return tc.produce(sc, ev, []byte(ev.Payload), published{})
}

func (tc *TopicClient) produce(sc *core.Scenario, ev *Event, value []byte, info published) error {
	key, keySubject, err := tc.serializeKey(sc, ev)
	if err != nil {
		return err
	}
	rec := &kgo.Record{Topic: tc.Topic, Key: key, Value: value, Headers: RecordHeaders(ev.Headers)}
	if err := tc.Service.CheckContract(sc, tc.sending(ev, key, value), true); err != nil {
		return err
	}
	prod := tc.prod
	if ev.Partition != nil {
		// The partition the event names, in place of the partitioner's.
		spec := *tc.producer
		spec.Partitioner = "manual"
		if prod, err = producerFor(sc.Suite(), &spec); err != nil {
			return fmt.Errorf("creating the %s producer: %w", tc.Topic, err)
		}
		rec.Partition = *ev.Partition
	}
	if ev.Timestamp != nil {
		rec.Timestamp = *ev.Timestamp
	}
	res, err := prod.ProduceSync(sc.Context(), rec).First()
	if err != nil {
		if why := PartitionRefusal(rec); why != nil {
			// franz-go's error says neither the partitioner nor its reason.
			return fmt.Errorf("publishing the %s kafka event: %w", tc.Topic, why)
		}
		if ev.Timestamp != nil && errors.Is(err, kerr.InvalidTimestamp) {
			return fmt.Errorf("publishing the %s kafka event: %w: the broker refuses a timestamp this far from its clock (%s); "+
				"its log.message.timestamp.before.max.ms and log.message.timestamp.after.max.ms say how far, and Kafka 4 refuses one more than an hour ahead",
				tc.Topic, err, ev.Timestamp.Format(time.RFC3339))
		}
		return fmt.Errorf("publishing the %s kafka event: %w", tc.Topic, err)
	}
	info.Partition, info.Offset = res.Partition, res.Offset
	if !res.Timestamp.IsZero() {
		info.Timestamp = res.Timestamp.UTC().Format(time.RFC3339Nano)
	}
	tc.mu.Lock()
	ev.Published = append(ev.Published, info)
	tc.mu.Unlock()
	tc.published(sc, ev)
	msg := fmt.Sprintf("published to %s partition %d offset %d", tc.Topic, res.Partition, res.Offset)
	if ev.Tombstone {
		msg = "published a tombstone (no value) " + strings.TrimPrefix(msg, "published ")
	}
	if info.SchemaID > 0 {
		msg += fmt.Sprintf(" (schema %d, subject %s)", info.SchemaID, info.Subject)
	}
	if keySubject != "" {
		msg += fmt.Sprintf(" (%s key, subject %s)", tc.producer.Key.format(), keySubject)
	}
	sc.Log("%s", msg)
	return nil
}
