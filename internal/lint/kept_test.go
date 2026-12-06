package lint

import (
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v35"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/match"
)

// A `$>name` no step after it reads is kept for nothing: a warning at the
// step that keeps it. A Background's is read when a scenario reads it, and
// a name read in an outline's row is read.
func TestKeptValuesAreRead(t *testing.T) {
	reg := match.NewRegistry()
	if err := reg.AddPack("t", core.Manifest{Name: "t", Steps: []core.StepDef{
		{
			ID: "t.are", Keyword: "Then", Expr: "the answer's properties are:", Arg: core.ArgTable,
			Table: &core.TableDoc{Columns: []string{"JSONPath", "value"}, Values: core.JSONValues},
		},
		{ID: "t.asks", Keyword: "When", Expr: "the parcel at {word} is asked for"},
	}}); err != nil {
		t.Fatal(err)
	}
	src := `Feature: f
  Background:
    Given the answer's properties are:
      | shop   | $>shop   |
      | depot  | $>depot  |

  Scenario: one is read, one is not
    Then the answer's properties are:
      | trackingId | $>tracking |
      | barcode    | $>barcode  |
    And the parcel at /parcels/${var:tracking}/of/${var:shop} is asked for

  Scenario: nothing kept is read here
    Then the answer's properties are:
      | zone | $>zone |

  Scenario Outline: a row reads it
    Then the answer's properties are:
      | reference | $>reference |
    And the parcel at /parcels/<what> is asked for

    Examples:
      | what              |
      | PX-1              |
      | ${var:reference}  |
`
	_, pickles, err := feature.ParseSource("f.feature", []byte(src), messages.UUID{}.NewId)
	if err != nil {
		t.Fatal(err)
	}
	rr := CheckKept(reg, pickles, "")
	want := []struct {
		line int
		with string
	}{
		{3, "$>depot keeps a value that no step after it reads"},
		{8, "$>barcode keeps a value that no step after it reads"},
		{14, "$>zone keeps a value that no step after it reads"},
	}
	if len(rr.Findings) != len(want) {
		for _, f := range rr.Findings {
			t.Logf("%d %s", f.Locations[0].Line, f.Message)
		}
		t.Fatalf("%d findings, want %d", len(rr.Findings), len(want))
	}
	for i, w := range want {
		f := rr.Findings[i]
		if f.Code != CodeKeptUnread || f.Severity != SeverityWarning || f.Locations[0].Line != w.line || !strings.Contains(f.Message, w.with) {
			t.Errorf("finding %d: line %d, %s, %q\nwant line %d with %q", i, f.Locations[0].Line, f.Code, f.Message, w.line, w.with)
		}
	}
	if rr.Mode != ModeWarn || !rr.OK() || rr.Files != 1 {
		t.Errorf("the rule: mode %s, ok %v, %d files", rr.Mode, rr.OK(), rr.Files)
	}
}
