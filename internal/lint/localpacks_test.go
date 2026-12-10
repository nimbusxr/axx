package lint

import (
	"strings"
	"testing"

	messages "github.com/cucumber/messages/go/v35"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/match"
)

// A test's step of a pack only the local list brings fails in CI, which
// leaves the pack out: an error at the step, once for a Background's; the
// steps of the other packs are fine.
func TestAStepOfALocalPackIsAnError(t *testing.T) {
	reg := match.NewRegistry()
	for _, m := range []core.Manifest{
		{Name: "rest", Steps: []core.StepDef{{ID: "rest.get", Keyword: "When", Expr: "the parcel {word} is asked for"}}},
		{Name: "studio", Steps: []core.StepDef{{ID: "studio.opens", Keyword: "Given", Expr: "the studio is open"}}},
	} {
		if err := reg.AddPack(m.Name, m); err != nil {
			t.Fatal(err)
		}
	}
	src := `Feature: f
  Background:
    Given the studio is open

  Scenario: one
    When the parcel PX-1 is asked for

  Scenario: two
    When the parcel PX-2 is asked for
`
	_, pickles, err := feature.ParseSource("f.feature", []byte(src), messages.UUID{}.NewId)
	if err != nil {
		t.Fatal(err)
	}
	if rr := CheckLocalPacks(reg, pickles, ""); len(rr.Findings) != 0 {
		t.Fatalf("no local pack, and findings: %+v", rr.Findings)
	}
	reg.SetLocalOnly([]string{"studio"})
	rr := CheckLocalPacks(reg, pickles, "")
	if rr.Mode != ModeError || len(rr.Findings) != 1 {
		t.Fatalf("findings: %+v", rr)
	}
	f := rr.Findings[0]
	if f.Code != CodeLocalPackStep || f.Severity != SeverityError || f.Locations[0].Line != 3 ||
		!strings.Contains(f.Message, "studio.opens of the studio pack, which axx-packs.yaml lists under local") {
		t.Errorf("finding: %+v", f)
	}
}
