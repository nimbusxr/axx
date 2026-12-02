package otel

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
)

// What the steps say they looked for in the scenario's trace and found
// (core.Exchange), for a pack that shows the run: what a step asked, the
// span or the log it is about, and the trace's spans, or its logs.
const (
	// exchangeSpans and exchangeLogs are how many of a trace's spans and
	// logs an exchange has.
	exchangeSpans, exchangeLogs = 40, 12
	// exchangeText is where a long log is cut.
	exchangeText = 240
)

// tracePeer names the scenario's trace as what its steps look at.
const tracePeer = "trace"

// tracedSpan is a span as an exchange has it: when it began, in
// milliseconds since the trace's first span did, how long it took, and
// whether it is one the step is about. It has none of a span's attributes.
type tracedSpan struct {
	ID       string  `json:"id"`
	Parent   string  `json:"parent,omitempty"`
	Name     string  `json:"name"`
	Service  string  `json:"service,omitempty"`
	Kind     string  `json:"kind,omitempty"`
	Status   string  `json:"status,omitempty"`
	Start    float64 `json:"start"`
	Duration float64 `json:"duration"`
	About    bool    `json:"about,omitempty"`
}

// traced says that a step looked at the scenario's trace: what it asked,
// and the trace's spans, with those the step is about marked.
func (st *ScenarioContext) traced(sc *core.Scenario, asked string, about []Span) {
	sc.Exchanged(core.Exchange{Peer: tracePeer, Kind: "trace", Sent: &core.Message{Title: asked}, Seen: traceSeen(st.Spans(), about)})
}

// traceSeen is a trace as an exchange has it: the first span the step is
// about in a line, and the spans in the order they began, as JSON.
func traceSeen(spans, about []Span) *core.Message {
	spans = slices.Clone(spans)
	slices.SortStableFunc(spans, func(a, b Span) int { return cmp.Compare(a.Start.UnixNano(), b.Start.UnixNano()) })
	seen := &core.Message{Title: fmt.Sprintf("%d spans", len(spans))}
	if len(spans) == 1 {
		seen.Title = "1 span"
	}
	if len(about) > 0 {
		s := about[0]
		seen.Title = fmt.Sprintf("%s (%s, %s)", s.Name, s.Service, s.Duration().Round(time.Millisecond))
	}
	if len(spans) == 0 {
		return seen
	}
	ms := func(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
	out := make([]tracedSpan, 0, min(len(spans), exchangeSpans))
	for _, s := range spans[:min(len(spans), exchangeSpans)] {
		out = append(out, tracedSpan{
			ID: s.SpanID, Parent: s.ParentSpanID, Name: s.Name, Service: s.Service, Kind: s.Kind, Status: s.Status,
			Start: ms(s.Start.Sub(spans[0].Start)), Duration: ms(s.Duration()),
			About: slices.ContainsFunc(about, func(a Span) bool { return a.SpanID == s.SpanID }),
		})
	}
	if b, err := json.Marshal(out); err == nil {
		seen.MediaType, seen.Body = core.MimeJSON, string(b)
	}
	return seen
}

// logged says that a step found a log of the scenario's trace: what it
// asked, the log, and the trace's logs, a line each.
func (st *ScenarioContext) logged(sc *core.Scenario, asked string, found Log) {
	logs := st.Logs()
	lines := make([]string, 0, min(len(logs), exchangeLogs))
	for _, l := range logs[:min(len(logs), exchangeLogs)] {
		lines = append(lines, logLine(l))
	}
	sc.Exchanged(core.Exchange{
		Peer: tracePeer, Kind: "log",
		Sent: &core.Message{Title: asked},
		Seen: &core.Message{Title: logLine(found), MediaType: "text/plain", Body: strings.Join(lines, "\n")},
	})
}

// logLine is a log in a line: its severity, its service and its body, cut
// where it is long.
func logLine(l Log) string {
	body := strings.Join(strings.Fields(l.Body), " ")
	if r := []rune(body); len(r) > exchangeText {
		body = string(r[:exchangeText]) + "…"
	}
	if l.Service == "" {
		return l.Severity + " " + body
	}
	return fmt.Sprintf("%s %s: %s", l.Severity, l.Service, body)
}

// asked is a step's table of conditions in a line, as the step wrote
// them: "name = POST /api/parcels and status = OK".
func asked(t *core.Table) string {
	if t == nil {
		return ""
	}
	parts := make([]string, 0, len(t.Rows))
	for _, row := range t.Rows {
		if len(row) == 2 {
			parts = append(parts, row[0]+" = "+row[1])
		}
	}
	return strings.Join(parts, " and ")
}
