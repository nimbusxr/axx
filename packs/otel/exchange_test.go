package otel

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
)

// A trace as an exchange has it: its spans in the order they began, each
// with when it began since the first and how long it took, in
// milliseconds, the ones a step is about marked, and none of their
// attributes.
func TestATraceAsAnExchangeHasIt(t *testing.T) {
	at := time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)
	span := func(id, parent, name string, start, took time.Duration, status string) Span {
		return Span{
			SpanID: id, ParentSpanID: parent, Name: name, Service: "parcels-api", Kind: "SERVER", Status: status,
			Start: at.Add(start), End: at.Add(start + took), Attributes: map[string]string{"http.request.header.authorization": `"Bearer secret"`},
		}
	}
	store := span("b", "a", "store parcel", 4*time.Millisecond, 7500*time.Microsecond, "UNSET")
	spans := []Span{store, span("a", "", "POST /api/parcels", 0, 20*time.Millisecond, "OK")}
	seen := traceSeen(spans, []Span{store})
	if seen.Title != "store parcel (parcels-api, 8ms)" || seen.MediaType != core.MimeJSON {
		t.Errorf("the title: %q, %s", seen.Title, seen.MediaType)
	}
	var got []tracedSpan
	if err := json.Unmarshal([]byte(seen.Body), &got); err != nil {
		t.Fatal(err, seen.Body)
	}
	want := []tracedSpan{
		{ID: "a", Name: "POST /api/parcels", Service: "parcels-api", Kind: "SERVER", Status: "OK", Start: 0, Duration: 20},
		{ID: "b", Parent: "a", Name: "store parcel", Service: "parcels-api", Kind: "SERVER", Status: "UNSET", Start: 4, Duration: 7.5, About: true},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the spans:\n got %+v\nwant %+v", got, want)
	}
	if json.Valid([]byte(seen.Body)) && len(seen.Body) > 0 && containsAny(seen.Body, "secret", "authorization") {
		t.Errorf("an exchange has a span's attributes: %s", seen.Body)
	}
	// A trace with no span the step is about says how many it has, and one
	// with none has nothing to show.
	if got := traceSeen(spans, nil).Title; got != "2 spans" {
		t.Errorf("no span to name: %q", got)
	}
	if got := traceSeen(nil, nil); got.Title != "0 spans" || got.Body != "" {
		t.Errorf("an empty trace: %+v", got)
	}
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		for i := 0; i+len(w) <= len(s); i++ {
			if s[i:i+len(w)] == w {
				return true
			}
		}
	}
	return false
}

// A log in a line, and a step's conditions as it wrote them.
func TestALogAndAStepsConditionsInALine(t *testing.T) {
	if got := logLine(Log{Severity: "ERROR", Service: "parcels-api", Body: "the printer\n  is out of labels"}); got != "ERROR parcels-api: the printer is out of labels" {
		t.Errorf("a log: %q", got)
	}
	if got := logLine(Log{Severity: "INFO", Body: "started"}); got != "INFO started" {
		t.Errorf("a log of no service: %q", got)
	}
	table := &core.Table{Rows: [][]string{{"name", "POST /api/parcels"}, {"attribute http.route", "/api/parcels"}}}
	if got := asked(table); got != "name = POST /api/parcels and attribute http.route = /api/parcels" {
		t.Errorf("conditions: %q", got)
	}
}
