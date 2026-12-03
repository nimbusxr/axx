package asyncapi

import (
	"testing"

	"github.com/nimbusxr/axx/internal/contract"
)

// A Kafka record is checked against the Kafka bindings of its channel and
// message: the topic the channel's records are on, its partitions, the key's
// schema and where the record names its schema; and a Protobuf payload
// against the .proto's root message.
func TestKafkaRecordsAndTheirBindings(t *testing.T) {
	s := loadDoc(t, "kafka")
	key := func(k string) *string { return &k }
	scan := func(payload, k string, partition int32, schemaID int) contract.Message {
		m := msg("kafka", "depot-scans.v1", payload)
		if k != "" {
			m.Key = key(k)
		}
		m.Kafka = &contract.KafkaRecord{Partition: partition, ValueSchemaID: schemaID}
		return m
	}
	const good = `{"shipmentId":"SHP-4101","weightGrams":1200,"location":{"depot":"LEJ","position":{"latitude":51.4,"longitude":12.2}},"scannedAt":"2027-03-14T09:30:00Z"}`
	state := func(payload, k string, schemaID int) contract.Message {
		m := msg("kafka", "parcel-state", payload)
		if k != "" {
			m.Key = key(k)
		}
		m.Kafka = &contract.KafkaRecord{Partition: 0, ValueSchemaID: schemaID}
		return m
	}
	tombstone := state("", `{"building":"LEJ","shipmentId":"SHP-4101"}`, 0)
	tombstone.NoPayload = true
	badTombstone := state("", `{"building":"leipzig","shipmentId":"SHP-4101"}`, 0)
	badTombstone.NoPayload = true
	runChecks(t, s, []checkCase{
		{name: "a record that keeps its contract", m: scan(good, "LEJ|SHP-4101", 5, 12)},
		{name: "proto names do as well as JSON names", m: scan(`{"shipment_id":"SHP-4101","weight_grams":"1200"}`, "LEJ|SHP-4101", 0, 12)},
		{name: "the channel's address is not its topic", m: msg("kafka", "depot.scans", good), want: []string{"validation.channel.unknown"}},
		{
			name: "a field the message has not", m: scan(`{"shipmentId":"SHP-4101","weight":3}`, "LEJ|SHP-4101", 0, 12),
			want: []string{"validation.message.payload.schema.protobuf"}, with: []string{"payload is no parcels.scans.v1.ShipmentScanned", "weight"},
		},
		{
			name: "a value of the wrong type", m: scan(`{"shipmentId":4101}`, "LEJ|SHP-4101", 0, 12),
			want: []string{"validation.message.payload.schema.protobuf"},
		},
		{
			name: "a key that breaks its pattern", m: scan(good, "LEJ-SHP-4101", 0, 12),
			want: []string{"validation.message.key.schema.pattern"},
		},
		{name: "a record without a key", m: scan(good, "", 0, 12), want: []string{"validation.message.key.schema.type"}},
		{
			name: "a partition the topic has not", m: scan(good, "LEJ|SHP-4101", 6, 12),
			want: []string{"validation.message.partition"}, with: []string{"on partition 6, and the scans channel's topic has 6 partitions (0 to 5)"},
		},
		{
			name: "a value that names no schema", m: scan(good, "LEJ|SHP-4101", 0, 0),
			want: []string{"validation.message.schemaIdLocation"}, with: []string{"schemaIdLocation: payload"},
		},
		{name: "a key that is an object", m: state(`{"state":"DELIVERED"}`, `{"building":"LEJ","shipmentId":"SHP-4101"}`, 0)},
		{
			name: "a key object that breaks its schema", m: state(`{"state":"DELIVERED"}`, `{"building":"LEJ"}`, 0),
			want: []string{"validation.message.key.schema.required"},
		},
		{
			name: "a value that names its schema in its payload", m: state(`{"state":"DELIVERED"}`, `{"building":"LEJ","shipmentId":"SHP-4101"}`, 7),
			want: []string{"validation.message.schemaIdLocation"}, with: []string{"names schema 7 in its payload"},
		},
		{name: "a tombstone's key is checked, its payload not", m: tombstone},
		{name: "a tombstone's key that breaks its schema", m: badTombstone, want: []string{"validation.message.key.schema.pattern"}},
	})
}

// The finding keys of the Kafka bindings can be given levels.
func TestKafkaFindingKeys(t *testing.T) {
	for _, k := range []string{
		"validation.message.key.schema.pattern", "validation.message.key.format", "validation.message.partition",
		"validation.message.schemaIdLocation", "validation.message.payload.schema.protobuf", "validation.message.key",
	} {
		if err := checkKey(k); err != nil {
			t.Errorf("%s: %v", k, err)
		}
	}
}
