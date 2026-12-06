package kafka

import (
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// A check of an event keeps the value it finds where the feature writes
// `$>name` (ADR 0024): of the record that meets every expectation of the
// label, not of one looked at on the way to it.
func TestAnEventsValuesAreKeptForLaterSteps(t *testing.T) {
	h := newHarness(t, `{"timeout": "300ms"}`)
	h.offline("space-kafka")
	h.must("the orders kafka topic client")
	topic := fakeTopic(h.client("space-kafka", "orders"))
	for i, r := range []*kgo.Record{
		rec("k1", `{"id":"o-1","count":3,"tracking":"TRK-0001"}`),
		rec(`{"shop":"fjord-outdoor","order":2}`, `{"id":"o-2","count":4,"tracking":"TRK-0002"}`),
	} {
		r.Offset = int64(i)
		topic.add([]*kgo.Record{r}, nil)
	}

	h.must("the orders kafka event named second payload properties are:",
		[]string{"$.id", "$>order"}, []string{"$.tracking", "$>tracking"}, []string{"$.count", "4"})
	h.must("the orders kafka event named second key properties are:", []string{"shop", "$>shop"})

	// The second record's, which a later check finds again by them, and the
	// first record's are not.
	h.must("the orders kafka event named again payload properties are:",
		[]string{"$.id", "${var:order}"}, []string{"$.tracking", "${var:tracking}"}, []string{"$.count", "4"})
	h.must("the orders kafka event named again key properties are:", []string{"shop", "${var:shop}"}, []string{"order", "2"})
	h.fails("the orders kafka event named first payload properties are:", "No records found",
		[]string{"$.id", "${var:order}"}, []string{"$.count", "3"})

	// An event without the property is not the one, and nothing is kept.
	h.fails("the orders kafka event named none payload properties are:", "No records found", []string{"$.carrier", "$>carrier"})
	h.fails("the orders kafka event named other payload properties are:", "no step before this one kept a value as carrier", []string{"$.id", "${var:carrier}"})
	// What a step publishes keeps nothing.
	h.fails("the orders kafka event payload properties are:", "$>id: this step keeps no value", []string{"$.id", "$>id"})
}
