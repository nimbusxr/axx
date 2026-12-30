package fixtures

import (
	"errors"
	"strings"

	"github.com/nimbusxr/axx/internal/compat/jsonx"
)

// A fixture's values take from one another: a $ref into its own document
// takes the value it names, an expression is computed from its arguments,
// the metadata names values of the data and the data reads the metadata.
// They settle in whatever order that takes: a value is worked out as soon
// as what it takes from is there, round after round, until a round settles
// nothing more. What is left then names a value there is none of, which is
// said, or takes from itself through the others: a circular reference, which
// no order resolves.

// errNotYet is how a lookup says that what a $ref names has not settled, or
// is not there: the $ref stays as it is for now.
var errNotYet = errors.New("what the $ref names is not there yet")

// settledIn resolves $refs into scope: a value that has settled. One that
// has not, or that is not there, is not there yet; once nothing more
// settles (last), a value that is not there resolves to nothing, which the
// $ref says.
func settledIn(scope any, last *bool) References {
	return func(_, pointer string) (any, error) {
		return settledValue(jsonPointer(scope, pointer), *last)
	}
}

func settledValue(v any, last bool) (any, error) {
	if defined(v) == nil {
		if last {
			return nil, nil
		}
		return nil, errNotYet
	}
	if unsettled(v) {
		return nil, errNotYet
	}
	return copyValue(v), nil
}

// unsettledIn counts the values of v that still take from another.
func unsettledIn(v any) int {
	switch x := v.(type) {
	case string:
		if isExpression(x) {
			return 1
		}
	case *jsonx.Object:
		if has(x, refKeyword) {
			return 1
		}
		n := 0
		for _, k := range x.Keys() {
			n += unsettledIn(get(x, k))
		}
		return n
	case []any:
		n := 0
		for _, e := range x {
			n += unsettledIn(e)
		}
		return n
	}
	return 0
}

// unsettledAt names the values of v that still take from another, by their
// paths under prefix.
func unsettledAt(v any, prefix string) []string {
	switch x := v.(type) {
	case string:
		if isExpression(x) {
			return []string{prefix}
		}
	case *jsonx.Object:
		if has(x, refKeyword) {
			return []string{prefix}
		}
		var out []string
		for _, k := range x.Keys() {
			at := k
			if prefix != "" {
				at = prefix + "." + k
			}
			out = append(out, unsettledAt(get(x, k), at)...)
		}
		return out
	case []any:
		var out []string
		for i, e := range x {
			out = append(out, unsettledAt(e, prefix+"["+itoa(i)+"]")...)
		}
		return out
	}
	return nil
}

// unsettledAlong reports whether a value on the way to path, or the one at
// it, still takes from another: what is at the path is not known yet.
func unsettledAlong(tree *jsonx.Object, path string) bool {
	segs, err := parsePath(path)
	if err != nil {
		return false
	}
	var cursor any = tree
	for _, s := range segs {
		if o, ok := cursor.(*jsonx.Object); ok && has(o, refKeyword) {
			return true
		}
		if cursor, err = s.step(cursor, path, ""); err != nil || cursor == nil {
			return false
		}
	}
	return unsettled(cursor)
}

// loopError says which values never settled: each takes from another of
// them, a circular reference.
func loopError(where string, names []string) error {
	const most = 6
	shown := names
	if len(shown) > most {
		shown = append(append([]string(nil), names[:most]...), "and "+itoa(len(names)-most)+" more")
	}
	return genError("%s: %s cannot be worked out: each takes its value from another of them, or from one that does (a circular reference)", where, strings.Join(shown, ", "))
}

// settling is one fixture's data and metadata as they settle.
type settling struct {
	e     *evaluator
	where string
	// dir is the fixture's directory, which its $refs to other documents
	// are relative to.
	dir        string
	data, meta *jsonx.Object
	// whole says that the metadata is settled with the data, as an instance
	// has both. Without it only the data is, and of the metadata what the
	// data asks for: nothing else reads it when fixtures are generated.
	whole bool
	// identities are the identities of the data, and derive the value one
	// has when the data gives it none: it is there for whatever names it.
	identities []Identity
	derive     func(Identity) string
}

// run settles the fixture.
func (s *settling) run() error {
	e := s.e
	scopes := map[string]*jsonx.Object{ScopeData: s.data, ScopeMetadata: s.meta}
	last := false
	lookup := settledIn(s.data, &last)
	if !s.whole {
		e.ask = asking(e, s.meta, s.where+" -> metadata", s.dir, scopes, lookup)
		defer func() { e.ask = nil }()
	}
	left := func() int {
		n := unsettledIn(s.data)
		if s.whole {
			n += unsettledIn(s.meta)
		}
		return n
	}
	// round reports whether it derived an identity, which another value may be waiting for.
	round := func() (bool, error) {
		derived := false
		if err := e.evaluateTree(s.data, s.where, scopes); err != nil {
			return false, err
		}
		if err := walkRefs(s.data, "", lookup, true); err != nil {
			return false, naming(err, s.where)
		}
		for _, id := range s.identities {
			if id.Derive == "authored" || unsettledAlong(s.data, id.Path) {
				continue
			}
			present, err := pathGet(s.data, id.Path)
			if err != nil {
				return false, naming(err, s.where)
			}
			if defined(present) != nil {
				continue
			}
			if err := pathSet(s.data, id.Path, s.derive(id)); err != nil {
				return false, naming(err, s.where)
			}
			derived = true
		}
		if s.whole {
			// The metadata's pathless $refs name the data it travels with.
			if err := walkRefs(s.meta, "", lookup, true); err != nil {
				return false, naming(err, s.where+" -> metadata")
			}
			if err := e.evaluateTree(s.meta, s.where+" -> metadata", scopes); err != nil {
				return false, err
			}
		}
		return derived, nil
	}
	for before := left(); ; {
		derived, err := round()
		if err != nil {
			return err
		}
		n := left()
		// Nothing takes from another any more: another round would change nothing.
		if n == 0 {
			return nil
		}
		if n >= before && !derived {
			break
		}
		before = n
	}
	// Nothing more settles. What names a value there is none of says so.
	last, e.last = true, true
	defer func() { e.last = false }()
	if _, err := round(); err != nil {
		return err
	}
	names := unsettledAt(s.data, "")
	if s.whole {
		names = append(names, unsettledAt(s.meta, "metadata")...)
	}
	return loopError(s.where, names)
}

// asking works out a value of the metadata when an expression reads it,
// where nothing else settles the metadata: its $refs to other documents, its
// pathless $refs, which name the data, and its expressions, each as far as
// what it takes from is there. What it works out stays in the metadata.
func asking(e *evaluator, meta *jsonx.Object, where, dir string, scopes map[string]*jsonx.Object, lookup References) func(string) (any, error) {
	busy := map[string]bool{}
	return func(path string) (any, error) {
		// A value that reads itself, through others, waits for ever: a
		// circular reference.
		if busy[path] {
			return nil, errWaits
		}
		busy[path] = true
		defer delete(busy, path)
		v, err := pathGet(meta, path)
		if err != nil {
			return nil, err
		}
		if e.references != nil {
			if v, err = resolveRefValue(v, dir, e.references, false); err != nil {
				return nil, naming(err, where)
			}
		}
		if v, err = resolveRefValue(v, "", lookup, true); err != nil {
			return nil, naming(err, where)
		}
		if v, err = e.evaluateValue(v, meta, where, scopes); err != nil {
			return nil, err
		}
		if err := setPath(meta, path, v, "metadata path"); err != nil {
			return nil, err
		}
		return v, nil
	}
}
