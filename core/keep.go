package core

import (
	"regexp"

	"github.com/nimbusxr/axx/internal/keepslot"
)

// A value a step finds can be kept for the steps after it (ADR 0024). Where
// a step checks a value, `$>name` in the value's place keeps what the step
// finds there as name: there must be a value, whatever it is. Where a step
// checks a value against a pattern, `<pattern> $>name` checks it and keeps
// it. A later step reads it with `${var:name}`.
//
// That is the only way a value is kept: no step sets one, and neither does
// a setting or a pack's code.
//
// A step does nothing for it. The engine hands the step its cell, and a
// step that reads the cell by the rule and compares it as the rule does
// (ParseValue, then Value.Is) keeps what it found by comparing: a Value
// read from such a cell is any value, and Is takes the one that is there.
// A step that compares in a way of its own, text against text or against a
// pattern, gives what it found with KeepOf. The engine takes it once the
// step has passed, and fails a step that passed and found nothing to keep.

var (
	keepAlone = regexp.MustCompile(`^\$>([A-Za-z][A-Za-z0-9_.-]*)$`)
	keepAfter = regexp.MustCompile(`^(.*\S)\s+\$>([A-Za-z][A-Za-z0-9_.-]*)$`)
	// keepLike is text that starts or ends as a `$>name` does, with a name
	// that is none: a typo of one.
	keepLike = regexp.MustCompile(`^\$>|\s\$>\S*$`)
	// keepEnd is a `$>name` at the end of a text.
	keepEnd = regexp.MustCompile(`\$>([A-Za-z][A-Za-z0-9_.-]*)$`)
)

// KeepName is the name a cell keeps what the step finds there as, as a
// feature writes it: the cell is `$>name` and nothing else.
func KeepName(cell string) (name string, ok bool) {
	if m := keepAlone.FindStringSubmatch(cell); m != nil {
		return m[1], true
	}
	return "", false
}

// KeepAfter is a cell that says something of a value and keeps it, as a
// feature writes it: `<pattern> $>name` is the pattern and the name.
func KeepAfter(cell string) (rest, name string, ok bool) {
	if m := keepAfter.FindStringSubmatch(cell); m != nil {
		return m[1], m[2], true
	}
	return "", "", false
}

// KeepLike says a cell is written as one that keeps a value, well or not:
// it starts with `$>`, or ends with one after a space.
func KeepLike(cell string) bool { return keepLike.MatchString(cell) }

// KeepUnspaced is a cell that ends in a `$>name` with no space before it:
// `^PX-[0-9]+$$>reference` for `^PX-[0-9]+$ $>reference`. As a pattern it
// could match nothing, since its `$` is the value's end. A `$` a backslash
// escapes is the pattern's own, and no such cell.
func KeepUnspaced(cell string) (rest, name string, ok bool) {
	at := keepEnd.FindStringSubmatchIndex(cell)
	if at == nil || at[0] == 0 {
		return "", "", false
	}
	rest, name = cell[:at[0]], cell[at[2]:at[3]]
	if last := rest[len(rest)-1]; last == ' ' || last == '\t' {
		return "", "", false
	}
	escapes := 0
	for i := len(rest) - 1; i >= 0 && rest[i] == '\\'; i-- {
		escapes++
	}
	return rest, name, escapes%2 == 0
}

// Keep is where a step puts the value it found, for a cell or an argument
// of its own that the feature wrote `$>name` in.
type Keep struct{ slot *keepslot.Slot }

// Name is the name the value is kept as.
func (k Keep) Name() string { return k.slot.Name }

// Found gives what the step found, as JSON text: `"PX-1"` a string, `42` a
// number. A step that checks again until it passes gives what it found each
// time, and the last is kept, once the step has passed.
func (k Keep) Found(found string) { k.slot.Found(found) }

// KeepOf reads a cell or an argument as the engine gave it to the step, for
// a step that compares in a way of its own: when the feature wrote `$>name`
// there, it is what the feature wrote before it (a pattern, or nothing) and
// where to put what the step found. A step that reads its values by the
// rule and compares them with Value.Is needs none of this.
func KeepOf(cell string) (rest string, k Keep, ok bool) {
	rest, slot, ok := keepslot.Parse(cell)
	if !ok {
		return "", Keep{}, false
	}
	return rest, Keep{slot}, true
}

// KeepWritten is a cell or an argument as the feature wrote it, for a
// message: one that keeps comes to a step with a mark after its name, which
// no reader of the feature wrote.
func KeepWritten(cell string) string {
	rest, slot, ok := keepslot.Parse(cell)
	switch {
	case !ok:
		return cell
	case rest == "":
		return "$>" + slot.Name
	}
	return rest + " $>" + slot.Name
}
