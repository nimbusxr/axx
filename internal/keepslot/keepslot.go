// Package keepslot is how a value a step finds gets from the step to the
// engine, where a feature wrote `$>name` (ADR 0024). The engine opens a
// slot for each such cell of the step it is about to run, and hands the
// step the cell with the slot's mark after the name (`$>name#7`). What
// reads the cell by the rule (core.ParseValue) finds the slot by that mark,
// and what compares it (core.Value.Is) puts what it found there. The engine
// takes it once the step has passed.
//
// A feature cannot write the mark: a name has no `#`. Nothing here stores a
// value for a scenario; the engine does (internal/kept).
package keepslot

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Slot is where one step puts what it found for one `$>name`.
type Slot struct {
	// Name is the name the value is kept as.
	Name string

	mu    sync.Mutex
	found string
	has   bool
}

// Found puts what the step found, as JSON text. A step that looks again
// until it passes puts it each time: the last is what it found.
func (s *Slot) Found(found string) {
	s.mu.Lock()
	s.found, s.has = found, true
	s.mu.Unlock()
}

// Value is what the step found, if it found anything.
func (s *Slot) Value() (found string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.found, s.has
}

var (
	open sync.Map // the mark's number → *Slot
	ids  atomic.Uint64
	// marked is a cell the engine marked: `$>name#7`, alone or after what
	// the step checks the value against.
	marked = regexp.MustCompile(`^(?:(.*\S)\s+)?\$>([A-Za-z][A-Za-z0-9_.-]*)#([0-9]+)$`)
)

// Open opens a slot for name, and returns it with the text that stands for
// it in the step's cell.
func Open(name string) (cell string, s *Slot) {
	id := strconv.FormatUint(ids.Add(1), 10)
	s = &Slot{Name: name}
	open.Store(id, s)
	return "$>" + name + "#" + id, s
}

// Close closes the slot a cell stands for: nothing finds it after.
func Close(cell string) {
	if m := marked.FindStringSubmatch(cell); m != nil {
		open.Delete(m[3])
	}
}

// Parse reads a cell the engine marked: what comes before the `$>name`
// (a pattern, or nothing), and the slot. It is not ok for any other text,
// and for a mark whose slot is closed.
func Parse(cell string) (rest string, s *Slot, ok bool) {
	// Every value a step reads comes through here: few have a mark.
	if !strings.Contains(cell, "$>") {
		return "", nil, false
	}
	m := marked.FindStringSubmatch(cell)
	if m == nil {
		return "", nil, false
	}
	v, found := open.Load(m[3])
	if !found {
		return "", nil, false
	}
	s = v.(*Slot)
	if s.Name != m[2] {
		return "", nil, false
	}
	return m[1], s, true
}
