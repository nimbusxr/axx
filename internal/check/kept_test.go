package check

import (
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v35"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/match"
)

// What a scenario's steps keep (`$>name`) and read (`${var:name}`) is
// checked as the feature writes it, without running anything (ADR 0024): a
// value kept where the step finds none, a name kept twice, and a value read
// that no step before keeps.
func TestPicklesKeptValues(t *testing.T) {
	reg := match.NewRegistry()
	if err := reg.AddPack("t", core.Manifest{Name: "t", Steps: []core.StepDef{
		{
			ID: "t.are", Keyword: "Then", Expr: "the answer's properties are:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues},
		},
		{
			ID: "t.match", Keyword: "Then", Expr: "the answer's properties match:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "pattern"}},
		},
		{ID: "t.is", Keyword: "Then", Expr: "the answer's reference is {string}", TypedArgs: []int{0}},
		{
			ID: "t.sends", Keyword: "Given", Expr: "a request with the properties:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues},
		},
		{ID: "t.asks", Keyword: "When", Expr: "the parcel at {word} is asked for"},
		{ID: "t.doc", Keyword: "Given", Expr: "a note is sent:", Arg: core.ArgDocString},
	}}); err != nil {
		t.Fatal(err)
	}
	src := `Feature: f
  Background:
    Given the answer's properties are:
      | shop | $>shop |

  Scenario: what is kept is read by the steps after
    Then the answer's properties are:
      | trackingId | $>tracking |
    And the answer's properties match:
      | barcode | ^PX[0-9]{11}$ $>barcode |
    And the answer's reference is '$>reference'
    And the parcel at /parcels/${var:tracking}/${var:shop} is asked for
    And a request with the properties:
      | barcode   | ${var:barcode}        |
      | reference | PX-${var:reference}   |
      | literal   | "$>tracking"          |
      | escaped   | $${var:nobody}        |
    And a note is sent:
      """
      About ${var:tracking}.
      """

  Scenario: a value is kept where a step finds one
    When a request with the properties:
      | tracking | $>tracking |
    Then the answer's properties are:
      | reference | PX-1 $>reference |
      | zone      | $>2nd            |

  Scenario: a name is kept in one place, and read after it
    Then the answer's properties are:
      | trackingId | $>tracking         |
      | reference  | ${var:tracking}    |
    And the answer's properties are:
      | zone | $>tracking |
    And the parcel at /parcels/${var:barcode} is asked for
    And the answer's properties are:
      | shop | $>shop |

  Scenario Outline: an outline's rows each keep their own
    Then the answer's properties are:
      | <path> | $><name> |
    And the parcel at /parcels/${var:<read>} is asked for

    Examples:
      | path       | name     | read     |
      | trackingId | tracking | tracking |
      | zone       | zone     | tracking |
`
	_, pickles, err := feature.ParseSource("f.feature", []byte(src), messages.UUID{}.NewId)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		line       int
		code, with string
	}{
		{24, KeepCode, "$>tracking: this step keeps no value. A value is kept where a step checks one"},
		{26, KeepCode, "a value that is checked is the value written"},
		{31, ReadCode, "${var:tracking}: this step keeps tracking itself"},
		{34, KeepCode, "$>tracking: the step at line 31 already keeps a value as tracking"},
		{36, ReadCode, "${var:barcode}: no step before this one keeps a value as barcode"},
		{37, KeepCode, "$>shop: the step at line 3 already keeps a value as shop"},
		{43, ReadCode, "${var:tracking}: no step before this one keeps a value as tracking"},
	}
	got := Pickles(reg, pickles).Problems
	if len(got) != len(want) {
		for _, p := range got {
			t.Logf("%d %s %s", p.Line, p.Code, p.Message)
		}
		t.Fatalf("%d problems, want %d", len(got), len(want))
	}
	for i, w := range want {
		p := got[i]
		if p.Kind != Value || p.Line != w.line || p.Code != w.code || !strings.Contains(p.Message, w.with) {
			t.Errorf("problem %d: line %d, %s, %q\nwant line %d, %s, with %q", i, p.Line, p.Code, p.Message, w.line, w.code, w.with)
		}
	}
}
