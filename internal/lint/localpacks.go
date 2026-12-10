package lint

import (
	"fmt"
	"os"
	"strings"

	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/match"
)

// The local packs check. axx-packs.yaml lists under local the packs people
// use on their own machines (a demo, a tool), which CI leaves out: a test
// with a step of one passes on a person's machine and fails in CI, where the
// step is undefined. It is told here, on the machine that has the pack,
// before CI finds it.

// LocalPacksRuleID is the id of the builtin local packs check.
const LocalPacksRuleID = "local-pack-steps"

// CheckLocalPacks reports each step of a pack that only the local list of
// axx-packs.yaml brings (match.Registry.LocalOnly). Findings are errors, as
// the rounds check's are: `axx lint` fails on them unless lint.config.mode or
// --mode says warn. workDir is what reported paths are relative to.
func CheckLocalPacks(reg *match.Registry, pickles []*feature.Pickle, workDir string) RuleResult {
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	rr := RuleResult{
		Name:        "Steps of local packs",
		ID:          LocalPacksRuleID,
		Description: "A test's steps come from the packs every machine has: CI leaves out the packs axx-packs.yaml lists under local.",
		Type:        "builtin",
		Mode:        ModeError,
		Findings:    []Finding{},
	}
	seen := map[string]bool{}
	files := map[string]bool{}
	for _, p := range pickles {
		files[p.Doc.Path] = true
		for _, ps := range p.Steps {
			ms := reg.Match(ps.Text)
			if len(ms) != 1 || !reg.LocalOnly(ms[0].Def().Pack) {
				continue
			}
			src := p.StepSource(ps)
			l := Location{File: relSlash(workDir, p.Doc.Path), Line: src.Line, Text: clip(strings.TrimSpace(src.Keyword) + " " + ps.Text), abs: p.Doc.Path}
			// Background and outline steps repeat per pickle: report a line once.
			once := fmt.Sprintf("%s:%d", l.abs, l.Line)
			if seen[once] {
				continue
			}
			seen[once] = true
			pack := ms[0].Def().Pack
			rr.Findings = append(rr.Findings, Finding{
				Code: CodeLocalPackStep, Severity: SeverityError, Locations: []Location{l},
				Message: fmt.Sprintf("this is %s of the %s pack, which axx-packs.yaml lists under local: CI leaves it out, so this test fails there. "+
					"List the pack under packs, for every machine (`axx pack add` moves it there), or use a step of a pack every machine has", ms[0].Def().Step.ID, pack),
			})
		}
	}
	for f := range files {
		rr.files = append(rr.files, f)
	}
	rr.Files = len(rr.files)
	sortFindings(rr.Findings)
	return rr
}
