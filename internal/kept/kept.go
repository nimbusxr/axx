// Package kept has the values a scenario's steps found where the feature
// wrote `$>name`, for the `${var:name}` of the steps after them (ADR 0024).
// A `$>name` where a step checks a value is the only way a value gets here:
// the engine stores what a step found once the step has passed (Store), and
// nothing else does. It is no package of core's, so that no pack of a
// project's can store one either.
package kept

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/nimbusxr/axx/core"
)

// Error codes: a `$>name` that cannot keep, and a `${var:name}` that has
// nothing to read.
const (
	KeepCode = "AXX-E0210"
	ReadCode = "AXX-E0211"
)

// Error is a `$>name` or a `${var:name}` that cannot be: its message ends
// with its code, as a value's does (core.ValueError), so that a step that
// fails on it shows what axx validate reports.
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Message + " [" + e.Code + "]" }

// Message is err's message without its code, and the code, when err is an
// Error.
func Message(err error) (message, code string, ok bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.Message, e.Code, true
	}
	return "", "", false
}

func keepError(format string, a ...any) error {
	return &Error{Code: KeepCode, Message: fmt.Sprintf(format, a...)}
}

// Names are the names the cells and arguments of one step keep, as the
// feature wrote them, or the error of one that cannot: a value is kept
// alone in a value's place, or after a pattern, and each name once.
type Names struct {
	names []string
	err   error
}

// Cell reads one cell or argument of a step as the feature wrote it, before
// anything in it expands. value says it is a value the step reads by the
// rule, and pattern that it is text a step may check a value against (a
// pattern): any other is read no further. It says whether the cell keeps,
// as what name, and what the feature wrote before it.
func (n *Names) Cell(cell string, value, pattern bool) (rest, name string, keeps bool) {
	if n.err != nil || (!value && !pattern) {
		return "", "", false
	}
	if rest, name, ok := core.KeepUnspaced(cell); ok {
		if pattern {
			n.err = keepError("%s: a space goes between a pattern and what keeps its value. Write %s $>%s", clip(cell), clip(rest), name)
		} else {
			n.err = keepError("%s: a value that is checked is the value written, so there is nothing to keep. Write $>%s alone to keep what the step finds, or the whole text in double quotes", clip(cell), name)
		}
		return "", "", false
	}
	if !core.KeepLike(cell) {
		return "", "", false
	}
	name, alone := core.KeepName(cell)
	after := false
	if !alone {
		rest, name, after = core.KeepAfter(cell)
	}
	switch {
	case !alone && !after:
		n.err = keepError("%s keeps no value: after $> comes a name of letters, digits, dots, hyphens and underscores that starts with a letter, like $>tracking. For the text itself, write it in double quotes", clip(cell))
		return "", "", false
	case after && !pattern:
		n.err = keepError("%s: a value that is checked is the value written, so there is nothing to keep. Write $>%s alone to keep what the step finds, or the whole text in double quotes", clip(rest+" $>"+name), name)
		return "", "", false
	}
	for _, have := range n.names {
		if have == name {
			n.err = keepError("$>%s is written twice in this step: a name keeps one value", name)
			return "", "", false
		}
	}
	n.names = append(n.names, name)
	return rest, name, true
}

// Kept are the names, or the error of the first cell that cannot keep.
// keyword is what the step is, as its definition says (Given, When or
// Then): a step that sets something up or does something checks no value,
// and keeps none.
func (n *Names) Kept(keyword string) ([]string, error) {
	if n.err == nil && len(n.names) > 0 && (keyword == "Given" || keyword == "When") {
		name := n.names[0]
		return nil, keepError("$>%s: this step keeps no value. A value is kept where a step checks one, and this one sets something up or does something. For the text itself, write \"$>%s\" in double quotes", name, name)
	}
	return n.names, n.err
}

// NothingFound is the error of a step that passed and found nothing for a
// name its cell keeps: the step does not check that value, or checks it in
// a way of its own and gives nothing (core.KeepOf).
func NothingFound(name string) error {
	return keepError("$>%s: the step passed without finding a value to keep there. It does not check that value, or its pack checks it in a way of its own that keeps none. For the text itself, write \"$>%s\" in double quotes", name, name)
}

// Seen is what a scenario's steps keep and read, as their feature writes
// them, in order and without running anything: Step says what is wrong with
// a step's, given the steps before it, as the run would find it.
type Seen struct {
	lines map[string]int // the line of the step that keeps each name
	read  map[string]bool
}

// Step reads one step: its line, the names it keeps (and the error of one
// it cannot keep), and everything it writes (its text, its table's cells,
// its doc string). Each message is one thing wrong, without its code.
func (s *Seen) Step(line int, keeps []string, keepErr error, texts ...string) (keepProblems, readProblems []string) {
	if s.lines == nil {
		s.lines, s.read = map[string]int{}, map[string]bool{}
	}
	for _, text := range texts {
		for _, name := range Refs(text) {
			at, before := s.lines[name]
			switch {
			case before && at != line:
				s.read[name] = true
			case before || contains(keeps, name):
				readProblems = append(readProblems, fmt.Sprintf("${var:%s}: this step keeps %s itself, and every value of a step is filled in before the step runs. Read it in a step after this one", name, name))
			default:
				readProblems = append(readProblems, fmt.Sprintf("${var:%s}: no step before this one keeps a value as %s. A step keeps the value it finds where its table has $>%s", name, name, name))
			}
		}
	}
	if msg, _, ok := Message(keepErr); ok {
		keepProblems = append(keepProblems, msg)
	}
	for _, name := range keeps {
		if at, ok := s.lines[name]; ok && at != line {
			keepProblems = append(keepProblems, fmt.Sprintf("$>%s: the step at line %d already keeps a value as %s. A scenario keeps a name in one place: give this one another name", name, at, name))
			continue
		}
		s.lines[name] = line
	}
	return dedupe(keepProblems), dedupe(readProblems)
}

// Kept are the names the steps keep, each with the line of the step that
// keeps it.
func (s *Seen) Kept() map[string]int {
	out := make(map[string]int, len(s.lines))
	for name, line := range s.lines {
		out[name] = line
	}
	return out
}

// Unread are the names the steps keep and no step after reads, each with
// the line of the step that keeps it.
func (s *Seen) Unread() map[string]int {
	out := map[string]int{}
	for name, line := range s.lines {
		if !s.read[name] {
			out[name] = line
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func dedupe(list []string) []string {
	var out []string
	for _, s := range list {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func readError(format string, a ...any) error {
	return &Error{Code: ReadCode, Message: fmt.Sprintf(format, a...)}
}

// nameText is a name as `$>name` and `${var:name}` write it.
var nameText = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)

type value struct {
	found string // as JSON text
	line  int    // of the step that kept it
}

type store struct {
	mu     sync.Mutex
	values map[string]value
	atEnd  []func()
}

var key = core.NewStateKey("kept", func(*core.Scenario) *store { return &store{values: map[string]value{}} },
	func(_ *core.Scenario, st *store) error {
		st.mu.Lock()
		defer st.mu.Unlock()
		for _, end := range st.atEnd {
			end()
		}
		st.atEnd = nil
		return nil
	})

// AtEnd has end called when the scenario ends: the engine closes what it
// opened for the scenario's steps there.
func AtEnd(sc *core.Scenario, end func()) {
	st := key.Of(sc)
	st.mu.Lock()
	st.atEnd = append(st.atEnd, end)
	st.mu.Unlock()
}

// Store keeps what the scenario's step found as name, as JSON text. A
// scenario keeps a name in one place: another step that keeps it is refused,
// so that a reader finds where a value comes from. The same step run again
// keeps it anew.
func Store(sc *core.Scenario, name, found string) error {
	if !json.Valid([]byte(found)) {
		return fmt.Errorf("what the step found for $>%s is no JSON value: %s", name, clip(found))
	}
	line := 0
	if step := sc.Step(); step != nil {
		line = step.Line
	}
	st := key.Of(sc)
	st.mu.Lock()
	defer st.mu.Unlock()
	if have, ok := st.values[name]; ok && have.line != line {
		return keepError("$>%s: a step before this one already kept a value as %s. A scenario keeps a name in one place: give this one another name", name, name)
	}
	st.values[name] = value{found: found, line: line}
	return nil
}

// JSON is the value a step of the scenario kept as name, as JSON text.
func JSON(sc *core.Scenario, name string) (string, bool) {
	st := key.Of(sc)
	st.mu.Lock()
	defer st.mu.Unlock()
	v, ok := st.values[name]
	return v.found, ok
}

// Text is a kept value as text: a string's text, and any other value as
// JSON writes it.
func Text(found string) string {
	var s string
	if strings.HasPrefix(found, `"`) && json.Unmarshal([]byte(found), &s) == nil {
		return s
	}
	return found
}

// Shown is a kept value for a log or a message, cut where it is long.
func Shown(found string) string { return clip(found) }

func clip(s string) string {
	if r := []rune(s); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return s
}

// Whole is the name of the reference that is all of s: `${var:name}` and
// nothing else. A value written so is the kept value itself, with its type.
func Whole(s string) (name string, ok bool) {
	if body, isRef := strings.CutPrefix(s, "${var:"); isRef && strings.HasSuffix(body, "}") {
		if name = strings.TrimSuffix(body, "}"); nameText.MatchString(name) {
			return name, true
		}
	}
	return "", false
}

// Refs are the names the `${var:name}` references of s read, in order, each
// once. `$${var:name}` is literal text and reads none.
func Refs(s string) []string {
	var out []string
	_, _ = scan(s, func(name string) (string, error) {
		if nameText.MatchString(name) {
			for _, n := range out {
				if n == name {
					return "", nil
				}
			}
			out = append(out, name)
		}
		return "", nil
	})
	return out
}

// Protect is s with each `${var:name}` set aside, and the kept values they
// read as text. What is set aside comes back with Restore, once the other
// references of s are expanded: a kept value is what a service said, and
// nothing in it is ever expanded. It fails on a name no step before this
// one kept.
func Protect(sc *core.Scenario, s string) (protected string, values []string, err error) {
	if !strings.Contains(s, "${var:") {
		return s, nil, nil
	}
	protected, err = scan(s, func(name string) (string, error) {
		if !nameText.MatchString(name) {
			return "", readError("${var:%s} names no kept value: a name is letters, digits, dots, hyphens and underscores, and starts with a letter", name)
		}
		found, ok := JSON(sc, name)
		if !ok {
			return "", readError("${var:%s}: no step before this one kept a value as %s. A step keeps the value it finds where its table has $>%s", name, name, name)
		}
		values = append(values, Text(found))
		return placeholder(len(values) - 1), nil
	})
	return protected, values, err
}

// Restore puts the values Protect set aside back.
func Restore(s string, values []string) string {
	for i, v := range values {
		s = strings.ReplaceAll(s, placeholder(i), v)
	}
	return s
}

// placeholder stands for a kept value while the references around it are
// expanded: text no feature writes.
func placeholder(i int) string { return "\x00kept:" + strconv.Itoa(i) + "\x00" }

// scan is s with each `${var:name}` replaced by what replace gives for its
// name. `$${...}` is an escape, as for every reference: it is left as it is,
// with what is inside it.
func scan(s string, replace func(name string) (string, error)) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "$${"):
			end := closing(s, i+2)
			if end < 0 {
				b.WriteString(s[i:])
				return b.String(), nil
			}
			b.WriteString(s[i : end+1])
			i = end + 1
		case strings.HasPrefix(s[i:], "${var:"):
			end := closing(s, i+1)
			if end < 0 {
				b.WriteString(s[i:])
				return b.String(), nil
			}
			out, err := replace(s[i+len("${var:") : end])
			if err != nil {
				return "", err
			}
			b.WriteString(out)
			i = end + 1
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String(), nil
}

// closing is the index of the '}' that closes the '{' at open.
func closing(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
