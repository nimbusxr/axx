// Package check matches the steps of parsed feature files against a step
// registry and reports every step that cannot run: undefined, ambiguous,
// given the wrong argument, or given a value the rule cannot read (ADR 0014),
// in a table or in the step's own text. `axx validate`, `axx doctor`, the MCP
// server and the language server all report through it, so they always agree.
package check

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	messages "github.com/cucumber/messages/go/v35"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/kept"
	"github.com/nimbusxr/axx/internal/match"
)

// Problem kinds.
const (
	Undefined = "undefined"
	Ambiguous = "ambiguous"
	Argument  = "argument"
	// Value is a table cell, or a step's own value, that could be read two
	// ways (ADR 0014): its Line is the cell's row, or the step's.
	Value = "value"
)

// ValueCode is the error code of a Value problem.
const ValueCode = core.ValueErrorCode

// KeepCode and ReadCode are the codes of a Value problem of a `$>name` that
// cannot keep, and of a `${var:name}` with nothing to read (ADR 0024).
const (
	KeepCode = kept.KeepCode
	ReadCode = kept.ReadCode
)

// Problem is one step that cannot run.
type Problem struct {
	Kind string
	// URI and Line locate the step in its feature file (Line is 1-based).
	URI  string
	Line int
	// Text is the step text after Scenario Outline substitution.
	Text string
	// Message explains an argument or value problem.
	Message string
	// Code is the problem's error code, when it has one (ValueCode).
	Code string
	// Suggestions are the closest steps to an undefined one.
	Suggestions []match.Suggestion
	// Candidates are the matching definitions of an ambiguous step, as
	// "id: expression".
	Candidates []string
}

// Result is the outcome of checking pickles.
type Result struct {
	// Steps counts every pickle step, including repeats of Background and
	// Scenario Outline steps.
	Steps    int
	Problems []Problem
}

// Pickles checks every step of pickles. A step shared by several pickles (a
// Background step, or an outline step with the same text and table) is
// checked once, and a problem at the same place is reported once: an outline's
// examples give a step's table their values, so each row of them is checked.
func Pickles(reg *match.Registry, pickles []*feature.Pickle) Result {
	res := Result{Problems: []Problem{}}
	type key struct {
		uri         string
		line        int
		text, table string
	}
	seen := map[key]bool{}
	type problemKey struct {
		uri                 string
		line                int
		kind, text, message string
	}
	reported := map[problemKey]bool{}
	report := func(pr Problem) {
		k := problemKey{pr.URI, pr.Line, pr.Kind, pr.Text, pr.Message}
		if !reported[k] {
			reported[k] = true
			res.Problems = append(res.Problems, pr)
		}
	}
	for _, p := range pickles {
		// What the scenario's steps keep and read, in their order (ADR 0024).
		var seenKept kept.Seen
		for _, ps := range p.Steps {
			res.Steps++
			src := p.StepSource(ps)
			ms := reg.Match(ps.Text)
			if len(ms) == 1 {
				names, err := ms[0].Keeps(TableOf(ps))
				keeps, reads := seenKept.Step(src.Line, names, err, TextsOf(ps)...)
				for _, msg := range keeps {
					report(Problem{Kind: Value, Code: KeepCode, URI: p.Doc.URI, Line: src.Line, Text: ps.Text, Message: msg})
				}
				for _, msg := range reads {
					report(Problem{Kind: Value, Code: ReadCode, URI: p.Doc.URI, Line: src.Line, Text: ps.Text, Message: msg})
				}
			}
			k := key{p.Doc.URI, src.Line, ps.Text, tableKey(ps)}
			if seen[k] {
				continue
			}
			seen[k] = true
			pr := Problem{URI: p.Doc.URI, Line: src.Line, Text: ps.Text}
			switch len(ms) {
			case 0:
				pr.Kind = Undefined
				pr.Suggestions = reg.Suggest(ps.Text, 3)
			case 1:
				hasTable := ps.Argument != nil && ps.Argument.DataTable != nil
				hasDoc := ps.Argument != nil && ps.Argument.DocString != nil
				for _, err := range ms[0].ValueErrors() {
					report(Problem{Kind: Value, Code: ValueCode, URI: p.Doc.URI, Line: src.Line, Text: ps.Text, Message: valueMessage(err)})
				}
				msg := ArgumentProblem(ms[0], hasTable, hasDoc)
				if msg == "" {
					for _, vp := range valueProblems(ms[0].Def().Step.Table, ps, p.StepTableLines(ps)) {
						report(Problem{Kind: Value, Code: ValueCode, URI: p.Doc.URI, Line: orLine(vp.line, src.Line), Text: ps.Text, Message: vp.message})
					}
					continue
				}
				pr.Kind, pr.Message = Argument, msg
			default:
				pr.Kind = Ambiguous
				for _, m := range ms {
					pr.Candidates = append(pr.Candidates, m.Def().Step.ID+": "+m.Variant.Expr)
				}
			}
			report(pr)
		}
	}
	return res
}

// TableOf is a step's data table, or nil.
func TableOf(ps *messages.PickleStep) *core.Table {
	if ps.Argument == nil || ps.Argument.DataTable == nil {
		return nil
	}
	t := &core.Table{Rows: make([][]string, len(ps.Argument.DataTable.Rows))}
	for i, r := range ps.Argument.DataTable.Rows {
		for _, c := range r.Cells {
			t.Rows[i] = append(t.Rows[i], c.Value)
		}
	}
	return t
}

// TextsOf is everything a step writes: its text, its table's cells and its
// doc string.
func TextsOf(ps *messages.PickleStep) []string {
	out := []string{ps.Text}
	if ps.Argument == nil {
		return out
	}
	if t := ps.Argument.DataTable; t != nil {
		for _, r := range t.Rows {
			for _, c := range r.Cells {
				out = append(out, c.Value)
			}
		}
	}
	if d := ps.Argument.DocString; d != nil {
		out = append(out, d.Content)
	}
	return out
}

// tableKey is the cells of a step's table, as one string.
func tableKey(ps *messages.PickleStep) string {
	if ps.Argument == nil || ps.Argument.DataTable == nil {
		return ""
	}
	var b strings.Builder
	for _, r := range ps.Argument.DataTable.Rows {
		for _, c := range r.Cells {
			b.WriteString(strconv.Quote(c.Value))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// ArgumentProblem says what is wrong with the data table or doc string given
// to a matched step, or returns "" when it is right.
func ArgumentProblem(m match.Match, hasTable, hasDoc bool) string {
	switch m.Def().Step.Arg.String() {
	case "table":
		if !hasTable {
			return "this step requires a data table"
		}
	case "docstring":
		if !hasDoc {
			return "this step requires a doc string"
		}
	case "none":
		if hasTable {
			return "this step does not accept a data table"
		}
		if hasDoc {
			return "this step does not accept a doc string"
		}
	}
	return ""
}

type valueProblem struct {
	line    int
	message string
}

// valueProblems are the value cells of a step's table that the rule cannot
// read: an empty cell, a number in a form JSON does not have, a value that
// is not text where only text fits. lines are the rows' lines.
func valueProblems(td *core.TableDoc, ps *messages.PickleStep, lines []int) []valueProblem {
	if td == nil || td.Values == core.NotValues || ps.Argument == nil || ps.Argument.DataTable == nil {
		return nil
	}
	rows := make([][]string, len(ps.Argument.DataTable.Rows))
	for i, r := range ps.Argument.DataTable.Rows {
		for _, c := range r.Cells {
			rows[i] = append(rows[i], c.Value)
		}
	}
	t := td.WithoutNamesRow(&core.Table{Rows: rows})
	skipped := len(rows) - len(t.Rows)
	var out []valueProblem
	for i, row := range t.Rows {
		for _, c := range td.ValueCells(row) {
			cell := row[c] // as the steps read it: only an empty cell is empty
			var err error
			switch {
			case td.Values == core.TextValues, len(td.Columns) >= 2 && td.RowIsText(row[0]):
				_, _, err = core.ParseText(cell, cell == "", td.Undefined)
			case td.Values == core.JSONValues:
				_, err = core.ParseValue(cell, cell == "", td.Undefined)
			}
			if err == nil {
				continue
			}
			label := fmt.Sprintf("cell %d", c+1)
			if len(td.Columns) >= 2 {
				label = strings.TrimSpace(row[0])
			}
			line := 0
			if k := skipped + i; k < len(lines) {
				line = lines[k]
			}
			out = append(out, valueProblem{line: line, message: label + ": " + valueMessage(err)})
		}
	}
	return out
}

// valueMessage is a value's error without its code, which the Problem has.
func valueMessage(err error) string {
	if ve := (*core.ValueError)(nil); errors.As(err, &ve) {
		return ve.Message()
	}
	return err.Error()
}

// orLine is a, or b when a is 0.
func orLine(a, b int) int {
	if a == 0 {
		return b
	}
	return a
}
