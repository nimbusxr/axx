package logs

import (
	"fmt"
	"strings"

	"github.com/nimbusxr/axx/core"
)

// What the steps say they looked for in a log and found there
// (core.Exchange), for a pack that shows the run: the pattern, the entry
// that matched it, and the log's lines round the entry.
const (
	// exchangeBefore and exchangeAfter are how many of the log's lines an
	// exchange has before an entry and after it.
	exchangeBefore, exchangeAfter = 5, 1
	// exchangeLine is where a long line is cut, and exchangeEntries how many
	// entries the exchange of a count has.
	exchangeLine, exchangeEntries = 240, 8
)

// found says that a step found an entry of the log that matches the
// pattern: the entry's first line, and the lines round it.
func (l *Log) found(sc *core.Scenario, pattern string, s span) {
	lines, first, last := linesOf(l.Text(), s)
	from, to := max(0, first-exchangeBefore), min(len(lines), last+1+exchangeAfter)
	sc.Exchanged(core.Exchange{
		Peer: l.Name, Kind: "log",
		Sent: &core.Message{Title: "entry matching " + pattern},
		Seen: &core.Message{Title: cut(lines[first]), MediaType: "text/plain", Body: joined(lines[from:to])},
	})
}

// counted says that a step counted the log's entries that match the
// pattern: how many, and the first line of each.
func (l *Log) counted(sc *core.Scenario, pattern string, spans []span) {
	var entries []string
	for _, s := range spans[:min(len(spans), exchangeEntries)] {
		lines, first, _ := linesOf(l.Text(), s)
		entries = append(entries, lines[first])
	}
	seen := &core.Message{Title: fmt.Sprintf("%d %s", len(spans), plural(len(spans), "entry", "entries"))}
	if len(entries) > 0 {
		seen.MediaType, seen.Body = "text/plain", joined(entries)
	}
	sc.Exchanged(core.Exchange{
		Peer: l.Name, Kind: "log",
		Sent: &core.Message{Title: fmt.Sprintf("%d %s matching %s", len(spans), plural(len(spans), "entry", "entries"), pattern)},
		Seen: seen,
	})
}

// linesOf is a text's lines, and which of them a match begins and ends in.
func linesOf(text string, s span) (lines []string, first, last int) {
	lines = strings.Split(strings.TrimRight(text, "\n"), "\n")
	first = strings.Count(text[:min(s.start, len(text))], "\n")
	// A match that ends with a line's end ends in that line.
	end := min(max(s.end, s.start), len(text))
	if end > s.start && text[end-1] == '\n' {
		end--
	}
	last = strings.Count(text[:end], "\n")
	first, last = min(first, len(lines)-1), min(last, len(lines)-1)
	return lines, first, max(first, last)
}

func joined(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = cut(l)
	}
	return strings.Join(out, "\n")
}

// cut is a line as an exchange has it: without what ends it, and cut where
// it is long.
func cut(line string) string {
	line = strings.TrimRight(line, "\r")
	if r := []rune(line); len(r) > exchangeLine {
		return string(r[:exchangeLine]) + "…"
	}
	return line
}
