package match

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/interp"
	"github.com/nimbusxr/axx/internal/jsonassert"
	"github.com/nimbusxr/axx/internal/kept"
)

// answer is what the test's service answered.
const answer = `{"reference":"PX-1","trackingId":"TRK-20260925-0007","parcels":3,"weight":2.0,"big":12345678901234567890,` +
	`"signed":true,"note":null,"to":{"city":"Berlin"},"odd":"a ${sys:local.host} \"b\"","count":"42"}`

// keepingSteps is a registry of steps that check an answer, and steps that
// use what was kept; used is what the last of those was given. No step
// says anything of keeping: the checks read their values by the rule and
// compare them as the rule does, and one compares in a way of its own.
func keepingSteps(t *testing.T) (r *Registry, sc *core.Scenario, used *core.Args) {
	t.Helper()
	r, used = NewRegistry(), &core.Args{}
	use := func(_ *core.Scenario, a core.Args) error { *used = a; return nil }
	must(t, r.AddSteps("demo", []core.StepDef{
		{
			ID: "are", Keyword: "Then", Expr: "the answer's properties are:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues, Undefined: true},
			Run:   func(_ *core.Scenario, a core.Args) error { return jsonassert.Properties(answer, a.Table, false) },
		},
		{
			ID: "match", Keyword: "Then", Expr: "the answer's properties match:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "pattern"}},
			Run:   func(_ *core.Scenario, a core.Args) error { return jsonassert.Properties(answer, a.Table, true) },
		},
		// As the guide to a project's own steps has it: ParseValue, then Is.
		{
			ID: "one", Keyword: "Then", Expr: "the answer's reference is {string}", TypedArgs: []int{0},
			Run: func(_ *core.Scenario, a core.Args) error {
				if v, err := core.ParseValue(a.String(0), false, false); err != nil || !v.Is(`"PX-1"`) {
					return errors.New("the reference is PX-1")
				}
				return nil
			},
		},
		// A pack's step with no word of what its table holds, read the same way.
		{
			ID: "own", Expr: "the answer has:", Arg: core.ArgTable,
			Run: func(_ *core.Scenario, a core.Args) error {
				pairs, err := a.Table.Pairs()
				if err != nil {
					return err
				}
				has := map[string]string{"parcels": "3", "reference": `"PX-1"`}
				for _, p := range pairs {
					if v, err := core.ParseValue(p.Value, p.Null, false); err != nil || !v.Is(has[p.Key]) {
						return errors.New("the answer's " + p.Key + " is not " + core.KeepWritten(p.Value))
					}
				}
				return nil
			},
		},
		// Text against text, in a way of the step's own, which gives what it
		// found.
		{
			ID: "city", Keyword: "Then", Expr: "the answer's city is {string}", TextArgs: []int{0},
			Run: func(_ *core.Scenario, a core.Args) error {
				if _, keep, ok := core.KeepOf(a.String(0)); ok {
					keep.Found(`"Berlin"`)
					return nil
				}
				if a.String(0) != "Berlin" {
					return errors.New("the city is Berlin")
				}
				return nil
			},
		},
		// The same, by a step that knows nothing of keeping.
		{
			ID: "zone", Keyword: "Then", Expr: "the answer's zone is {string}", TextArgs: []int{0},
			Run: func(_ *core.Scenario, a core.Args) error {
				if a.String(0) != "DE-1" {
					return errors.New("the zone is DE-1, not " + a.String(0))
				}
				return nil
			},
		},
		{
			ID: "looks", Keyword: "Then", Expr: "the answer is looked at with:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues},
			Run:   func(*core.Scenario, core.Args) error { return nil },
		},
		{
			ID: "sends", Keyword: "Given", Expr: "a request with the properties:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues}, Run: use,
		},
		{
			ID: "headers", Keyword: "Given", Expr: "a request with the headers:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"header", "value"}, Values: core.TextValues}, Run: use,
		},
		{ID: "asks", Keyword: "When", Expr: "the parcel at {word} is asked for", Run: use},
		{ID: "says", Keyword: "Given", Expr: "the note is {string}", TextArgs: []int{0}, Run: use},
		{ID: "is", Keyword: "Given", Expr: "the count is {string}", TypedArgs: []int{0}, Run: use},
	}))
	sys := interp.MapLookup(map[string]string{"local.host": "localhost"})
	res := &interp.Resolver{Lookups: map[string]interp.Lookup{"sys": sys}}
	suite := core.NewSuite(core.SuiteOptions{Interpolate: res.MustExpand})
	return r, core.NewScenario(context.Background(), core.ScenarioInfo{ID: "1"}, suite, nil), used
}

// step runs a step as the runner does: resolved, then run by the registry.
func step(r *Registry, sc *core.Scenario, line int, text string, table ...[]string) error {
	ms := r.Match(text)
	if len(ms) != 1 {
		return errors.New("the test's step matched no step, or several: " + text)
	}
	sc.SetStep(&core.StepInfo{Text: text, Line: line})
	defer sc.SetStep(nil)
	var tbl *core.Table
	if table != nil {
		tbl = &core.Table{Rows: table}
	}
	args, err := r.Resolve(sc, ms[0], text, tbl, nil)
	if err != nil {
		return err
	}
	return r.Run(sc, ms[0], args)
}

func passes(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// fails says err is an error with want in it and, when code is given, a
// keep or read error of that code.
func fails(t *testing.T, err error, code, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("the error: %v\nwant one with: %s", err, want)
	}
	if code == "" {
		return
	}
	if _, got, ok := kept.Message(err); !ok || got != code {
		t.Errorf("the error's code is %q, want %s: %v", got, code, err)
	}
}

// A `$>name` where a step checks a value keeps what the step finds there,
// and `${var:name}` in a later step is that value: with its type where it
// is the whole value, and as text within a longer one.
func TestAStepKeepsWhatItFindsForTheStepsAfter(t *testing.T) {
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, "the answer's properties are:",
		[]string{"reference", "PX-1"},
		[]string{"trackingId", "$>tracking"},
		[]string{"parcels", "$>parcels"},
		[]string{"weight", "$>weight"},
		[]string{"big", "$>big"},
		[]string{"signed", "$>signed"},
		[]string{"note", "$>note"},
		[]string{"to", "$>to"},
		[]string{"count", "$>count"},
	))

	// The whole value: what it was, type and all.
	passes(t, step(r, sc, 4, "a request with the properties:",
		[]string{"tracking", "${var:tracking}"},
		[]string{"parcels", "${var:parcels}"},
		[]string{"weight", "${var:weight}"},
		[]string{"big", "${var:big}"},
		[]string{"signed", "${var:signed}"},
		[]string{"note", "${var:note}"},
		[]string{"to", "${var:to}"},
		[]string{"count", "${var:count}"},
		[]string{"label", "parcel ${var:tracking} of ${var:parcels}"},
		[]string{"quoted", `"${var:parcels}"`},
	))
	for i, want := range []string{
		`"TRK-20260925-0007"`, `3`, `2.0`, `12345678901234567890`, `true`, `null`, `{"city":"Berlin"}`,
		`"42"`, `"parcel TRK-20260925-0007 of 3"`, `"3"`,
	} {
		row := used.Table.Rows[i]
		v, err := core.ParseValue(row[1], false, false)
		if err != nil || !v.Is(want) {
			t.Errorf("%s reads as %s (%v), want %s", row[0], row[1], err, want)
		}
	}
	// Where only text fits, its text.
	passes(t, step(r, sc, 5, "a request with the headers:", []string{"X-Parcels", "${var:parcels}"}, []string{"X-Tracking", "${var:tracking}"}))
	if got := used.Table.Rows[0][1] + " " + used.Table.Rows[1][1]; got != `"3" "TRK-20260925-0007"` {
		t.Errorf("text cells: %s", got)
	}
	// In a name, a path or a step's own text, its text too.
	passes(t, step(r, sc, 6, "the parcel at /parcels/${var:tracking}/scans is asked for"))
	if got := used.String(0); got != "/parcels/TRK-20260925-0007/scans" {
		t.Errorf("a path: %q", got)
	}
	passes(t, step(r, sc, 7, `the note is "about ${var:tracking}"`))
	if got := used.String(0); got != "about TRK-20260925-0007" {
		t.Errorf("a text argument: %q", got)
	}
	passes(t, step(r, sc, 8, `the count is '${var:count}'`))
	if v, err := core.ParseValue(used.String(0), false, false); err != nil || !v.Is(`"42"`) {
		t.Errorf("a typed argument: %s (%v), want the string 42", used.String(0), err)
	}
	// $${ writes the reference itself.
	passes(t, step(r, sc, 9, `the note is "write $${var:tracking}"`))
	if got := used.String(0); got != "write ${var:tracking}" {
		t.Errorf("an escaped reference: %q", got)
	}
}

// A kept value is what a service said: nothing in it is expanded, whatever
// it looks like.
func TestAKeptValueIsNeverExpanded(t *testing.T) {
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, "the answer's properties are:", []string{"odd", "$>odd"}))
	passes(t, step(r, sc, 4, `the note is "${var:odd} on ${sys:local.host}"`))
	if got, want := used.String(0), `a ${sys:local.host} "b" on localhost`; got != want {
		t.Errorf("the note is %q, want %q", got, want)
	}
}

// After a pattern, a `$>name` keeps the value that matched it; alone in a
// table of patterns, whatever is there.
func TestAPatternChecksAValueAndKeepsIt(t *testing.T) {
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, "the answer's properties match:",
		[]string{"trackingId", `TRK-\d{8}-\d{4} $>tracking`},
		[]string{"parcels", "$>parcels"},
		[]string{"reference", `PX-\d+`},
	))
	passes(t, step(r, sc, 4, "a request with the properties:", []string{"tracking", "${var:tracking}"}, []string{"parcels", "${var:parcels}"}))
	if got := used.Table.Rows[0][1] + " " + used.Table.Rows[1][1]; got != `"TRK-20260925-0007" 3` {
		t.Errorf("kept after a pattern, and alone: %s", got)
	}
	// A value that does not match is kept by no name.
	r, sc, _ = keepingSteps(t)
	fails(t, step(r, sc, 3, "the answer's properties match:", []string{"trackingId", `PX-\d+ $>tracking`}), "", "do not match")
	fails(t, step(r, sc, 4, `the note is "${var:tracking}"`), kept.ReadCode, "no step before this one kept a value as tracking")
}

// A step does nothing to keep: one that reads its value by the rule and
// compares it as the rule does keeps what it found, in its own text or in a
// table it says nothing of.
func TestAStepKeepsByComparingAsTheRuleDoes(t *testing.T) {
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, `the answer's reference is '$>reference'`))
	passes(t, step(r, sc, 4, "the answer has:", []string{"parcels", "$>parcels"}, []string{"reference", "PX-1"}))
	passes(t, step(r, sc, 5, "a request with the properties:", []string{"reference", "${var:reference}"}, []string{"parcels", "${var:parcels}"}))
	if got := used.Table.Rows[0][1] + " " + used.Table.Rows[1][1]; got != `"PX-1" 3` {
		t.Errorf("kept by comparing: %s", got)
	}
	// In double quotes it is the text, which the reference is not.
	fails(t, step(r, sc, 6, `the answer's reference is '"$>reference"'`), "", "the reference is PX-1")
	// A step's message says the cell as the feature wrote it.
	fails(t, step(r, sc, 7, "the answer has:", []string{"weight", "$>weight"}), "", "the answer's weight is not $>weight")
}

// A step that compares in a way of its own gives what it found (KeepOf);
// one that does not is told so, whether it fails by its own comparison or
// passes without one.
func TestAStepThatComparesItsOwnWay(t *testing.T) {
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, `the answer's city is "$>city"`))
	passes(t, step(r, sc, 4, `the note is "to ${var:city}"`))
	if got := used.String(0); got != "to Berlin" {
		t.Errorf("kept by a step's own comparison: %q", got)
	}
	fails(t, step(r, sc, 5, `the answer's zone is "$>zone"`), "", "the zone is DE-1, not $>zone")
	fails(t, step(r, sc, 6, "the answer is looked at with:", []string{"reference", "$>reference"}),
		kept.KeepCode, "$>reference: the step passed without finding a value to keep there")
	fails(t, step(r, sc, 7, `the note is "${var:reference}"`), kept.ReadCode, "no step before this one kept a value as reference")
}

// There must be a value to keep, and a step that fails keeps nothing.
func TestNothingIsKeptWhereThereIsNothingOrTheStepFails(t *testing.T) {
	r, sc, _ := keepingSteps(t)
	fails(t, step(r, sc, 3, "the answer's properties are:", []string{"pickup", "$>pickup"}), "", "JSON properties do not have the expected values: pickup")
	// The row that keeps found its value, and another row failed the step.
	fails(t, step(r, sc, 4, "the answer's properties are:", []string{"trackingId", "$>tracking"}, []string{"parcels", "4"}), "", "parcels")
	fails(t, step(r, sc, 5, `the note is "${var:tracking}"`), kept.ReadCode, "${var:tracking}: no step before this one kept a value as tracking")
}

// `$>name` is the only way a value is kept, and it keeps where a step finds
// a value and nowhere else: each of these is refused before the step runs.
func TestAValueIsKeptOnlyWhereAStepFindsOne(t *testing.T) {
	for _, c := range []struct {
		name, text string
		table      [][]string
		want       string
	}{
		{"a value the step sends", "a request with the properties:", [][]string{{"tracking", "$>tracking"}}, "$>tracking: this step keeps no value. A value is kept where a step checks one"},
		{"a text the step sends", "a request with the headers:", [][]string{{"X-Tracking", "$>tracking"}}, "$>tracking: this step keeps no value"},
		{"a step's own value that it sets", `the note is "$>note"`, nil, "$>note: this step keeps no value"},
		{"beside a value", "the answer's properties are:", [][]string{{"reference", "PX-1 $>reference"}}, "a value that is checked is the value written"},
		{"a name that is none", "the answer's properties are:", [][]string{{"reference", "$>1st"}}, "$>1st keeps no value: after $> comes a name"},
		{"no name", "the answer's properties are:", [][]string{{"reference", "$>"}}, "$> keeps no value"},
		{"twice in a step", "the answer's properties are:", [][]string{{"reference", "$>id"}, {"trackingId", "$>id"}}, "$>id is written twice in this step"},
		{"no space after a pattern", "the answer's properties match:", [][]string{{"reference", `^PX-\d+$$>reference`}}, `a space goes between a pattern and what keeps its value. Write ^PX-\d+$ $>reference`},
		{"no space after a value", "the answer's properties are:", [][]string{{"reference", "PX-1$>reference"}}, "a value that is checked is the value written"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, sc, used := keepingSteps(t)
			fails(t, step(r, sc, 3, c.text, c.table...), kept.KeepCode, c.want)
			if used.Text != "" {
				t.Errorf("the step ran: %s", used.Text)
			}
		})
	}
	// A `$` a backslash escapes is the pattern's own, and the text after it
	// too: the pattern is all of the cell, and matches nothing here.
	r, sc, _ := keepingSteps(t)
	fails(t, step(r, sc, 3, "the answer's properties match:", []string{"reference", `PX-1\$>reference`}), "", "do not match")
	// In double quotes it is the text, which a step sends as any other.
	r, sc, used := keepingSteps(t)
	passes(t, step(r, sc, 3, "a request with the properties:", []string{"note", `"$>tracking"`}))
	if v, _ := core.ParseValue(used.Table.Rows[0][1], false, false); !v.Is(`"$>tracking"`) {
		t.Errorf("the text in double quotes: %s", used.Table.Rows[0][1])
	}
}

// A name is kept in one place of a scenario, and read after it: never in
// the step that keeps it.
func TestANameIsKeptInOnePlaceAndReadAfterIt(t *testing.T) {
	r, sc, _ := keepingSteps(t)
	passes(t, step(r, sc, 3, "the answer's properties are:", []string{"trackingId", "$>tracking"}))
	fails(t, step(r, sc, 4, "the answer's properties are:", []string{"reference", "$>tracking"}), kept.KeepCode, "a step before this one already kept a value as tracking")
	// The step that kept it, run again (a person has it try once more).
	passes(t, step(r, sc, 3, "the answer's properties are:", []string{"trackingId", "$>tracking"}))

	// Every cell of a step is filled in before the step runs.
	r, sc, _ = keepingSteps(t)
	fails(t, step(r, sc, 3, "the answer's properties are:", []string{"trackingId", "$>tracking"}, []string{"reference", "${var:tracking}"}),
		kept.ReadCode, "${var:tracking}: no step before this one kept a value as tracking")
	fails(t, step(r, sc, 4, `the note is "${var:1st}"`), kept.ReadCode, "${var:1st} names no kept value")
}
