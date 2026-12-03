package kafka

import (
	"sync"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/contract"
)

// seen is a contract that keeps every message it is asked to check.
type seen struct {
	mu   sync.Mutex
	msgs []contract.Message
}

func (s *seen) Check(_ *core.Scenario, m contract.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs = append(s.msgs, m)
	return nil
}

// The contract is given a record's key, its partition and schema IDs, and a
// tombstone's lack of a payload: for the records the checks find, and for a
// project's own steps' records through CheckContract.
func TestTheContractIsGivenWhatARecordSays(t *testing.T) {
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.offline("events")
	h.must("the parcel-state kafka topic client")
	svc, _ := Context(h.sc).Service("events")
	c := &seen{}
	svc.contract = c
	topic := fakeTopic(h.client("events", "parcel-state"))
	topic.add([]*kgo.Record{
		{Topic: "parcel-state", Partition: 3, Key: []byte("LEJ|SHP-4101"), Value: []byte(`{"state":"DELIVERED"}`)},
		{Topic: "parcel-state", Partition: 1, Offset: 1, Key: []byte("LEJ|SHP-4102")},
	}, nil)
	h.must("the parcel-state kafka event named delivered key is LEJ|SHP-4101")
	h.must("the parcel-state kafka event named deleted metadata is:", []string{"serializedValueSize", "-1"})
	if len(c.msgs) != 2 {
		t.Fatalf("checked: %+v", c.msgs)
	}
	found, tomb := c.msgs[0], c.msgs[1]
	if found.Sent || *found.Key != "LEJ|SHP-4101" || found.Kafka.Partition != 3 || string(found.Payload) != `{"state":"DELIVERED"}` || found.NoPayload {
		t.Errorf("a record found: %+v %+v", found, found.Kafka)
	}
	if !tomb.NoPayload || *tomb.Key != "LEJ|SHP-4102" || tomb.Kafka.Partition != 1 {
		t.Errorf("a tombstone: %+v", tomb)
	}

	value := `{"state":"REGISTERED"}`
	key := "HAM|SHP-4103"
	if err := svc.CheckContract(h.sc, Record{
		Topic: "parcel-state", Partition: -1, Key: &key, Value: &value, ValueSchemaID: 9,
		Headers: []Header{{Key: "content-type", Value: &value}},
	}, true); err != nil {
		t.Fatal(err)
	}
	own := c.msgs[2]
	if !own.Sent || own.Kafka.Partition != -1 || own.Kafka.ValueSchemaID != 9 || own.Addresses[0] != "parcel-state" || own.ContentType != value {
		t.Errorf("a project's own record: %+v %+v", own, own.Kafka)
	}
}
