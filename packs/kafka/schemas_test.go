package kafka

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sr"
)

// memRegistry is a Schema Registry in memory, as Confluent's answers: a
// schema registered under a subject gets an ID (the same schema, with the
// same references, the same one) and the subject's next version; a lookup
// finds a subject's version of a schema; schemas are read by ID and by a
// subject's version.
type memRegistry struct {
	mu       sync.Mutex
	schemas  []sr.Schema      // by ID-1
	subjects map[string][]int // a subject's versions: their IDs
	sent     []string         // "<subject> <type>" for each registration
	byKey    map[string]int   // ID by schema and references
	ts       *httptest.Server
}

func newMemRegistry(t *testing.T) *memRegistry {
	t.Helper()
	m := &memRegistry{subjects: map[string][]int{}, byKey: map[string]int{}}
	m.ts = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.ts.Close)
	return m
}

func schemaKey(s sr.Schema) string {
	refs, _ := json.Marshal(s.References)
	return s.Type.String() + "\x00" + s.Schema + "\x00" + string(refs)
}

func (m *memRegistry) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	parts := strings.Split(strings.Trim(r.URL.EscapedPath(), "/"), "/")
	for i, p := range parts {
		parts[i], _ = url.PathUnescape(p)
	}
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/vnd.schemaregistry.v1+json")
		_ = json.NewEncoder(w).Encode(v)
	}
	notFound := func() {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error_code":40403,"message":"not found"}`))
	}
	read := func() (sr.Schema, bool) {
		var s sr.Schema
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			return s, false
		}
		return s, true
	}
	switch {
	case len(parts) == 3 && parts[0] == "schemas" && parts[1] == "ids":
		id, _ := strconv.Atoi(parts[2])
		if id < 1 || id > len(m.schemas) {
			notFound()
			return
		}
		reply(m.schemas[id-1])
	case len(parts) == 3 && parts[0] == "subjects" && parts[2] == "versions" && r.Method == http.MethodPost:
		s, ok := read()
		if !ok {
			notFound()
			return
		}
		id, seen := m.byKey[schemaKey(s)]
		if !seen {
			m.schemas = append(m.schemas, s)
			id = len(m.schemas)
			m.byKey[schemaKey(s)] = id
		}
		subject := parts[1]
		if !containsInt(m.subjects[subject], id) {
			m.subjects[subject] = append(m.subjects[subject], id)
		}
		m.sent = append(m.sent, subject+" "+s.Type.String())
		reply(map[string]any{"id": id})
	case len(parts) == 2 && parts[0] == "subjects" && r.Method == http.MethodPost:
		s, ok := read()
		id, seen := m.byKey[schemaKey(s)]
		if !ok || !seen || !containsInt(m.subjects[parts[1]], id) {
			notFound()
			return
		}
		reply(m.version(parts[1], indexOf(m.subjects[parts[1]], id)+1))
	case len(parts) == 4 && parts[0] == "subjects" && parts[2] == "versions":
		versions := m.subjects[parts[1]]
		v := len(versions)
		if parts[3] != "latest" {
			v, _ = strconv.Atoi(parts[3])
		}
		if v < 1 || v > len(versions) {
			notFound()
			return
		}
		reply(m.version(parts[1], v))
	default:
		notFound()
	}
}

func (m *memRegistry) version(subject string, v int) map[string]any {
	id := m.subjects[subject][v-1]
	s := m.schemas[id-1]
	out := map[string]any{"subject": subject, "version": v, "id": id, "schema": s.Schema}
	if s.Type != sr.TypeAvro {
		out["schemaType"] = s.Type.String()
	}
	if len(s.References) > 0 {
		out["references"] = s.References
	}
	return out
}

func (m *memRegistry) registrations() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.sent...)
}

func containsInt(xs []int, x int) bool { return indexOf(xs, x) >= 0 }

func indexOf(xs []int, x int) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

const scansProtoFile = `syntax = "proto3";
package parcels.scans.v1;

import "google/protobuf/timestamp.proto";
import "parcels/common/v1/depot.proto";

message ShipmentScanned {
  string shipment_id = 1;
  int64 weight_grams = 2;
  parcels.common.v1.Depot depot = 3;
  google.protobuf.Timestamp scanned_at = 4;
  message Damage {
    string note = 1;
  }
  repeated Damage damages = 5;
}

message ScanKey {
  string building = 1;
  string shipment_id = 2;
}
`

const depotProtoFile = `syntax = "proto3";
package parcels.common.v1;

message Depot {
  string code = 1;
}
`

// A Protobuf payload is written as Confluent's serializer writes it: the
// file it imports registered first under its import path (the well-known
// types not), the schema with a reference to it, the message's indexes and
// its binary; and the consumer checks read it back as proto JSON.
func TestProtobufRecordsRoundTrip(t *testing.T) {
	reg := newMemRegistry(t)
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.file("schemas/scans.proto", scansProtoFile)
	h.file("schemas/parcels/common/v1/depot.proto", depotProtoFile)
	h.offline("events")
	h.must("a depot-scans kafka topic client with the following properties:",
		[]string{"producer.value.serializer", protobufSerializer}, []string{"producer.schema.registry.url", reg.ts.URL},
		[]string{"consumer.value.deserializer", protobufDeserializer}, []string{"consumer.schema.registry.url", reg.ts.URL})
	svc, _ := Context(h.sc).Service("events")
	z, err := svc.Serializer(h.sc, "depot-scans")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	b, err := z.ProtobufJSON(ctx, h.dir+"/schemas/scans.proto", "ShipmentScanned",
		[]byte(`{"shipmentId":"SHP-4101","weightGrams":1200,"depot":{"code":"LEJ"},"scannedAt":"2027-03-14T09:30:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(reg.registrations(), "; "); got != "parcels/common/v1/depot.proto PROTOBUF; depot-scans-value PROTOBUF" {
		t.Errorf("registered: %s", got)
	}
	if b[0] != 0 || binary.BigEndian.Uint32(b[1:5]) != 2 || b[5] != 0 {
		t.Errorf("magic byte, schema 2, the first message's single 0: % x", b[:6])
	}
	main := reg.schemas[1]
	if len(main.References) != 1 || main.References[0] != (sr.SchemaReference{Name: "parcels/common/v1/depot.proto", Subject: "parcels/common/v1/depot.proto", Version: 1}) {
		t.Errorf("references: %+v", main.References)
	}
	// A nested message's indexes: the first message's first nested one.
	nested, err := z.ProtobufJSON(ctx, h.dir+"/schemas/scans.proto", "ShipmentScanned.Damage", []byte(`{"note":"torn"}`))
	if err != nil || nested[5] != 4 || nested[6] != 0 || nested[7] != 0 {
		t.Errorf("indexes [0,0]: % x %v", nested[:8], err)
	}

	topic := fakeTopic(h.client("events", "depot-scans"))
	topic.add([]*kgo.Record{{Topic: "depot-scans", Key: []byte("LEJ|SHP-4101"), Value: b}}, nil)
	h.must("the depot-scans kafka event named scanned payload properties are:",
		[]string{"$.shipmentId", "SHP-4101"}, []string{"$.weightGrams", "1200"}, []string{"$.depot.code", "LEJ"},
		[]string{"$.scannedAt", "2027-03-14T09:30:00Z"}, []string{"$.damages", "[]"})
	h.must("the depot-scans kafka event named scanned metadata is:", []string{"valueSchemaId", "2"}, []string{"keySchemaId", "null"})

	// A payload that does not fit its message fails before the registry is asked.
	before := len(reg.registrations())
	if _, err := z.ProtobufJSON(ctx, h.dir+"/schemas/scans.proto", "ShipmentScanned", []byte(`{"shipmentId":"SHP-4101","weight":3}`)); err == nil ||
		!strings.Contains(err.Error(), "does not match parcels.scans.v1.ShipmentScanned") {
		t.Errorf("a field it has not: %v", err)
	}
	if _, err := z.ProtobufJSON(ctx, h.dir+"/schemas/scans.proto", "", []byte(`{}`)); err == nil ||
		!strings.Contains(err.Error(), "defines several messages (ShipmentScanned, ScanKey): name the one to write after a #") {
		t.Errorf("a file of several messages: %v", err)
	}
	if len(reg.registrations()) != before {
		t.Error("the registry was asked about a payload that does not fit")
	}

	// Its own Deserializer reads it as the checks do.
	d, err := svc.Deserializer(h.sc, "depot-scans")
	if err != nil {
		t.Fatal(err)
	}
	rec, err := d.Decode(ctx, &kgo.Record{Topic: "depot-scans", Value: b})
	if err != nil || rec.ValueSchemaID != 2 || !strings.Contains(*rec.Value, `"weightGrams":1200`) {
		t.Errorf("decoded: %+v %v", rec, err)
	}
}

// A JSON Schema payload is written as magic byte 0, the ID and the compact
// JSON; it is checked against its schema only with json.fail.invalid.schema,
// as Java does, and its title names the subject of the record strategies.
func TestJSONSchemaRecordsRoundTrip(t *testing.T) {
	reg := newMemRegistry(t)
	const schema = `{"$schema":"http://json-schema.org/draft-07/schema#","title":"ParcelState","type":"object",
	  "required":["state"],"properties":{"state":{"type":"string","enum":["REGISTERED","DELIVERED"]}}}`
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.offline("events")
	h.must("a parcel-state kafka topic client with the following properties:",
		[]string{"producer.value.serializer", jsonSchemaSerializer}, []string{"producer.schema.registry.url", reg.ts.URL},
		[]string{"producer.value.subject.name.strategy", recordNameStrategy}, []string{"producer.key.serializer", jsonSchemaSerializer},
		[]string{"consumer.value.deserializer", jsonSchemaDeserializer}, []string{"consumer.schema.registry.url", reg.ts.URL},
		[]string{"consumer.key.deserializer", jsonSchemaDeserializer})
	h.must("a strict kafka topic client with the following properties:",
		[]string{"producer.value.serializer", jsonSchemaSerializer}, []string{"producer.schema.registry.url", reg.ts.URL},
		[]string{"producer.json.fail.invalid.schema", "true"})
	svc, _ := Context(h.sc).Service("events")
	ctx := context.Background()
	z, _ := svc.Serializer(h.sc, "parcel-state")
	b, err := z.JSONSchemaValue(ctx, schema, []byte("{\n  \"state\": \"DELIVERED\"\n}"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b[5:]) != `{"state":"DELIVERED"}` || binary.BigEndian.Uint32(b[1:5]) != 1 {
		t.Errorf("the wire format: % x", b)
	}
	if got := strings.Join(reg.registrations(), "; "); got != "ParcelState JSON" {
		t.Errorf("the subject of RecordNameStrategy is the title: %s", got)
	}
	if _, err := z.JSONSchemaValue(ctx, schema, []byte(`{"state":"LOST"}`)); err != nil {
		t.Errorf("without json.fail.invalid.schema it is not checked: %v", err)
	}
	strict, _ := svc.Serializer(h.sc, "strict")
	if _, err := strict.JSONSchemaValue(ctx, schema, []byte(`{"state":"LOST"}`)); err == nil || !strings.Contains(err.Error(), "json.fail.invalid.schema") {
		t.Errorf("with json.fail.invalid.schema: %v", err)
	}

	// A key of text in a JSON Schema client is a JSON string of Java's String schema.
	key, err := z.Key(ctx, "LEJ|SHP-4101")
	if err != nil {
		t.Fatal(err)
	}
	if string(key[5:]) != `"LEJ|SHP-4101"` {
		t.Errorf("the key: %q", key[5:])
	}
	topic := fakeTopic(h.client("events", "parcel-state"))
	topic.add([]*kgo.Record{{Topic: "parcel-state", Key: key, Value: b}}, nil)
	h.must("the parcel-state kafka event named delivered key is LEJ|SHP-4101")
	h.must("the parcel-state kafka event named delivered payload properties are:", []string{"$.state", "DELIVERED"})
	h.must("the parcel-state kafka event named delivered metadata is:", []string{"keySchemaId", "2"}, []string{"valueSchemaId", "1"})
}

// A key with a schema of its own: its properties set in the order of the
// rows, written with its schema under the key subject, and read back by the
// consumer checks as JSON.
func TestAKeyWithItsOwnSchema(t *testing.T) {
	reg := newMemRegistry(t)
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.file("schemas/scans.proto", scansProtoFile)
	h.file("schemas/parcels/common/v1/depot.proto", depotProtoFile)
	h.offline("events")
	h.must("a depot-scans kafka topic client with the following properties:",
		[]string{"producer.key.serializer", protobufSerializer}, []string{"producer.schema.registry.url", reg.ts.URL},
		[]string{"consumer.key.deserializer", protobufDeserializer}, []string{"consumer.schema.registry.url", reg.ts.URL})
	h.must("a depot-scans kafka event")
	h.must("the depot-scans kafka event key schema is schemas/scans.proto#ScanKey")
	h.must("the depot-scans kafka event key properties are:", []string{"shipmentId", "SHP-4101"}, []string{"$.building", "LEJ"})
	tc := h.client("events", "depot-scans")
	ev := tc.events[0]
	if *ev.Key != `{"shipmentId":"SHP-4101","building":"LEJ"}` {
		t.Errorf("the key, in the rows' order: %s", *ev.Key)
	}
	h.must("the depot-scans kafka event key properties are:", []string{"building", "HAM"}, []string{"location.depot", `"04"`})
	if *ev.Key != `{"shipmentId":"SHP-4101","building":"HAM","location":{"depot":"04"}}` {
		t.Errorf("a key that keeps its other properties: %s", *ev.Key)
	}
	h.must("the depot-scans kafka event key properties are:", []string{"location", "undefined"})
	key, subject, err := tc.serializeKey(h.sc, ev)
	if err != nil {
		t.Fatal(err)
	}
	if subject != "depot-scans-key" || key[5] != 2 || key[6] != 2 {
		t.Errorf("subject %s, indexes % x (the second message, [1])", subject, key[5:7])
	}
	h.fails("the depot-scans kafka event key schema is schemas/scans.avsc#ScanKey", "names a message after its #, which only a Protobuf file (.proto) has")

	topic := fakeTopic(tc)
	topic.add([]*kgo.Record{{Topic: "depot-scans", Key: key, Value: []byte(`{}`)}}, nil)
	h.must("the depot-scans kafka event named scanned key properties are:", []string{"building", "HAM"}, []string{"$.shipmentId", "SHP-4101"})
	h.fails("the depot-scans kafka event named other key properties are:", "No records found", []string{"building", "LEJ"})
	if !mismatched(stateKey.Of(h.sc).last.Recent, `key building is "HAM", expected LEJ`) {
		t.Errorf("the failure says what the key has: %+v", stateKey.Of(h.sc).last.Recent)
	}

	// A Protobuf key of text cannot be written: the serializer writes messages.
	h.must("a plain-key kafka topic client with the following properties:",
		[]string{"producer.key.serializer", protobufSerializer}, []string{"producer.schema.registry.url", reg.ts.URL})
	h.must("a plain-key kafka event")
	h.must("the plain-key kafka event key is LEJ|SHP-4101")
	plain := h.client("events", "plain-key")
	if _, _, err := plain.serializeKey(h.sc, plain.events[0]); err == nil || !strings.Contains(err.Error(), "which writes messages, not text") {
		t.Errorf("a Protobuf key of text: %v", err)
	}
}
