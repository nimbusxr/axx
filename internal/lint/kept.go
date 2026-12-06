package lint

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/nimbusxr/axx/internal/check"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/kept"
	"github.com/nimbusxr/axx/internal/match"
)

// The kept values check. Where a step checks a value, `$>name` keeps what
// it finds for the `${var:name}` of the steps after it (ADR 0024), and the
// row then checks only that there is a value. A name no step reads is kept
// for nothing: what looks like a check of the value is none.

// KeptRuleID is the id of the builtin kept values check.
const KeptRuleID = "kept-values-read"

// CheckKept reports each `$>name` whose value no step after it reads, at the
// step that keeps it. A Background's is read when a scenario of the file
// reads it. Findings are warnings. workDir is what reported paths are
// relative to.
func CheckKept(reg *match.Registry, pickles []*feature.Pickle, workDir string) RuleResult {
	if workDir == "" {
		workDir, _ = os.Getwd()
	}
	rr := RuleResult{
		Name:        "Kept values are read",
		ID:          KeptRuleID,
		Description: "A `$>name` keeps the value a step finds for `${var:name}` in a later step; one that no step reads only checks that there is a value.",
		Type:        "builtin",
		Mode:        ModeWarn,
		Findings:    []Finding{},
	}
	type place struct {
		file string
		line int
		name string
	}
	// Each place a name is kept, and whether a scenario that has it reads it.
	read := map[place]bool{}
	texts := map[place]string{}
	var order []place
	files := map[string]bool{}
	for _, p := range pickles {
		files[p.Doc.Path] = true
		var seen kept.Seen
		lines := map[int]string{}
		for _, ps := range p.Steps {
			ms := reg.Match(ps.Text)
			if len(ms) != 1 {
				continue
			}
			src := p.StepSource(ps)
			lines[src.Line] = clip(strings.TrimSpace(src.Keyword) + " " + ps.Text)
			names, err := ms[0].Keeps(check.TableOf(ps))
			seen.Step(src.Line, names, err, check.TextsOf(ps)...)
		}
		unread := seen.Unread()
		for name, line := range seen.Kept() {
			at := place{p.Doc.Path, line, name}
			if _, known := read[at]; !known {
				order = append(order, at)
				texts[at] = lines[line]
			}
			if _, isUnread := unread[name]; !isUnread {
				read[at] = true
			} else if !read[at] {
				read[at] = false
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		if order[i].file != order[j].file {
			return order[i].file < order[j].file
		}
		return order[i].line < order[j].line
	})
	for _, at := range order {
		if read[at] {
			continue
		}
		l := Location{File: relSlash(workDir, at.file), Line: at.line, Text: texts[at], abs: at.file}
		rr.Findings = append(rr.Findings, Finding{
			Code: CodeKeptUnread, Severity: SeverityWarning, Locations: []Location{l},
			Message: fmt.Sprintf("$>%s keeps a value that no step after it reads: the row only checks that there is a value. "+
				"Read it in a later step with ${var:%s}, or write the value the step must find", at.name, at.name),
		})
	}
	for f := range files {
		rr.files = append(rr.files, f)
	}
	sort.Strings(rr.files)
	rr.Files = len(rr.files)
	sortFindings(rr.Findings)
	return rr
}
