package kafka

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/nimbusxr/axx/core"
)

// A record's metadata is checked as Java's ConsumerRecord says it, with the
// label's other expectations, and a value means what it says.
func TestTheMetadataOfARecord(t *testing.T) {
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.offline("events")
	h.must("the depot-scans kafka topic client")
	topic := fakeTopic(h.client("events", "depot-scans"))
	at := time.Date(2027, 3, 14, 9, 30, 0, 0, time.UTC)
	scanned := &kgo.Record{Topic: "depot-scans", Partition: 2, Offset: 41, Timestamp: at, LeaderEpoch: 3, Key: []byte("LEJ|SHP-4101"), Value: []byte(`{"depot":"LEJ"}`)}
	deleted := &kgo.Record{Topic: "depot-scans", Partition: 4, Offset: 7, Timestamp: at, LeaderEpoch: -1, Key: []byte("LEJ|SHP-4102")}
	topic.add([]*kgo.Record{scanned, deleted}, nil)

	h.must("the depot-scans kafka event named scanned key is LEJ|SHP-4101")
	h.must("the depot-scans kafka event named scanned metadata is:",
		[]string{"topic", "depot-scans"}, []string{"partition", "2"}, []string{"offset", "41"},
		[]string{"timestamp", "1805016600000"}, []string{"timestampType", "CreateTime"}, []string{"leaderEpoch", "3"},
		[]string{"serializedKeySize", "12"}, []string{"serializedValueSize", "15"},
		[]string{"keySchemaId", "null"}, []string{"valueSchemaId", "null"})
	h.must("the depot-scans kafka event named by-time metadata is:", []string{"timestamp", "2027-03-14T09:30:00Z"}, []string{"partition", "2"})
	h.must("the depot-scans kafka event named deleted metadata is:", []string{"serializedValueSize", "-1"}, []string{"leaderEpoch", "null"})

	// A record on another partition, or a value of another type, matches nothing.
	h.fails("the depot-scans kafka event named moved metadata is:", "No records found", []string{"partition", "3"})
	if !mismatched(stateKey.Of(h.sc).last.Recent, "partition is 2, expected 3") {
		t.Errorf("the failure says each record's partition: %+v", stateKey.Of(h.sc).last.Recent)
	}
	h.fails("the depot-scans kafka event named text metadata is:", "No records found", []string{"partition", `"2"`})
	h.fails("the depot-scans kafka event named later metadata is:", "No records found", []string{"timestamp", "2027-03-14T09:31:00Z"})
	if !mismatched(stateKey.Of(h.sc).last.Recent, "timestamp is 2027-03-14T09:30:00Z (1805016600000), expected 2027-03-14T09:31:00Z") {
		t.Errorf("a timestamp as text: %+v", stateKey.Of(h.sc).last.Recent)
	}

	// A field a record has not fails the step at once, with the nearest.
	err := h.run("the depot-scans kafka event named typo metadata is:", []string{"partiton", "2"})
	if err == nil || core.IsAssertion(err) || !strings.Contains(err.Error(), "a record's metadata has no partiton; did you mean partition?") {
		t.Errorf("a misspelled field: %v", err)
	}
	h.fails("the depot-scans kafka event named bad metadata is:", "timestamp \"yesterday\" is no time", []string{"timestamp", `"yesterday"`})

	// Matchers of a label hold on one record together.
	h.must("the depot-scans kafka event named both key is LEJ|SHP-4102")
	var ae *core.AssertionError
	if err := h.run("the depot-scans kafka event named both metadata is:", []string{"partition", "2"}); !errors.As(err, &ae) {
		t.Fatalf("a key and a partition of different records: %v", err)
	}
	if got := strings.Join(ae.Expected.([]string), "; "); got != `key == "LEJ|SHP-4102"; partition == 2` {
		t.Errorf("expected: %s", got)
	}
}

// A drafted event's metadata sets its partition and timestamp; the broker
// gives the rest. A tombstone has no payload until a file gives it one.
func TestADraftedEventsMetadataAndTombstones(t *testing.T) {
	h := newHarness(t, "")
	h.offline("events")
	h.must("the parcel-state kafka topic client")
	h.must("a parcel-state kafka event")
	h.must("the parcel-state kafka event metadata is:", []string{"partition", "2"}, []string{"timestamp", "2027-03-14T09:30:00Z"})
	ev := h.client("events", "parcel-state").events[0]
	if ev.Partition == nil || *ev.Partition != 2 || ev.Timestamp == nil || ev.Timestamp.UnixMilli() != 1805016600000 {
		t.Fatalf("metadata: %v %v", ev.Partition, ev.Timestamp)
	}
	h.must("the parcel-state kafka event metadata is:", []string{"timestamp", "1805016660000"})
	if ev.Timestamp.UnixMilli() != 1805016660000 {
		t.Errorf("a timestamp in milliseconds: %v", ev.Timestamp)
	}
	for _, c := range []struct{ field, value, want string }{
		{"offset", "4", "an event's offset is the broker's to give when it is published"},
		{"partition", "-1", "it is a partition's number, from 0"},
		{"partition", `"2"`, "it is a partition's number, from 0"},
		{"timestamp", "1.5", "it is a number of milliseconds since 1970, or a time as text"},
		{"timestamps", "1", "did you mean timestamp?"},
	} {
		h.fails("the parcel-state kafka event metadata is:", c.want, []string{c.field, c.value})
	}

	h.must("the parcel-state kafka event payload is null")
	if !ev.Tombstone {
		t.Fatal("not a tombstone")
	}
	h.fails("the parcel-state kafka event payload properties are:", "the kafka event is a tombstone, with no payload", []string{"$.state", "DELIVERED"})
	h.file("state.json", `{"state":"DELIVERED"}`)
	h.must("the parcel-state kafka event payload is a state.json resource")
	if ev.Tombstone || ev.Payload != `{"state":"DELIVERED"}` {
		t.Errorf("a payload from a file: tombstone %v, %q", ev.Tombstone, ev.Payload)
	}
}

// A metadata value may be a property, read as text: a time a hook before
// the run told, say. One no one set says so.
func TestMetadataValuesNameProperties(t *testing.T) {
	expand := func(s string) string {
		return strings.ReplaceAll(s, "${sys:scale.weighed.at}", "2026-03-14T09:30:00.000Z")
	}
	table := func(rows ...[]string) *core.Table { return &core.Table{Rows: rows} }
	ev := &Event{}
	if err := setMetadata(ev, table([]string{"timestamp", "${sys:scale.weighed.at}"}), expand); err != nil || ev.Timestamp.UnixMilli() != 1773480600000 {
		t.Fatalf("a drafted event's timestamp from a property: %v %v", ev.Timestamp, err)
	}
	m, err := newMetadataMatcher("timestamp", "${sys:scale.weighed.at}", false, expand)
	if err != nil || m.at == nil || m.at.UnixMilli() != 1773480600000 {
		t.Fatalf("an expected timestamp from a property: %+v %v", m, err)
	}
	unset := func(s string) string { return s }
	if err := setMetadata(&Event{}, table([]string{"timestamp", "${sys:scale.weighed.at}"}), unset); err == nil ||
		!strings.Contains(err.Error(), "names a property that is not set") {
		t.Errorf("a property no one set: %v", err)
	}
}
