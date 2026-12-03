package kafka

import (
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/contract"
)

// Record is a Kafka record as the consumer checks read it: its key and value
// as text (a key or a value in a schema as its JSON), the schema IDs they
// name, and its headers and metadata. The contract check takes one, and a
// Deserializer gives one.
type Record struct {
	Topic string
	// Partition is the partition it is on: -1 for an event the producer has
	// not given one yet.
	Partition int32
	Offset    int64
	Timestamp time.Time
	// Key is nil for a record without a key, and Value for one without a
	// value (a tombstone).
	Key   *string
	Value *string
	// KeySchemaID and ValueSchemaID are the Schema Registry IDs the key and
	// the value name in the Confluent wire format, 0 for none.
	KeySchemaID, ValueSchemaID int
	Headers                    []Header
}

// CheckContract checks a record of the service against the contract its
// asyncapi row names, as the publish steps check what they publish and the
// consumer checks the records they find: its key, its value (a tombstone's
// none), its headers and, through the contract's Kafka bindings, its topic,
// partition and schema IDs. sent tells a record the scenario publishes from
// one it found. A project's own steps call it to hold what they publish, or
// find, to the contract as the pack's are. It fails when the record breaks
// the contract at the ERROR level, and logs what it breaks at lower levels;
// a service without a contract checks nothing.
func (s *Service) CheckContract(sc *core.Scenario, rec Record, sent bool) error {
	c := s.contract
	if c == nil {
		return nil
	}
	m := contract.Message{
		Protocol: "kafka", Addresses: []string{rec.Topic}, Headers: map[string]string{}, Sent: sent,
		Key: rec.Key, NoPayload: rec.Value == nil,
		Kafka: &contract.KafkaRecord{Partition: rec.Partition, KeySchemaID: rec.KeySchemaID, ValueSchemaID: rec.ValueSchemaID},
	}
	if rec.Value != nil {
		m.Payload = []byte(*rec.Value)
	}
	for _, h := range rec.Headers {
		if h.Value == nil {
			continue
		}
		m.Headers[h.Key] = *h.Value
		if strings.EqualFold(h.Key, "content-type") {
			m.ContentType = *h.Value
		}
	}
	return c.Check(sc, m)
}

// recordOf is a record the consumer read, as a Record.
func recordOf(r *record, d *decoded) Record {
	return Record{
		Topic: r.Topic, Partition: r.Partition, Offset: r.Offset, Timestamp: r.Timestamp,
		Key: d.Key, Value: d.Value, KeySchemaID: d.KeySchemaID, ValueSchemaID: d.SchemaID, Headers: d.Headers,
	}
}

// sending is an event about to be published, as a Record: on the partition
// it names, or -1 for the partitioner's, and with the schema IDs its key and
// value were serialized with.
func (tc *TopicClient) sending(ev *Event, key, value []byte) Record {
	rec := Record{Topic: tc.Topic, Partition: -1, Key: ev.Key, Headers: ev.Headers}
	if ev.Partition != nil {
		rec.Partition = *ev.Partition
	}
	if ev.Timestamp != nil {
		rec.Timestamp = *ev.Timestamp
	}
	if !ev.Tombstone {
		payload := ev.Payload
		rec.Value = &payload
	}
	rec.KeySchemaID = wireID(tc.producer.Key, key)
	rec.ValueSchemaID = wireID(tc.producer.Value, value)
	return rec
}
