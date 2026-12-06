package match

import (
	"strings"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/kept"
	"github.com/nimbusxr/axx/internal/secrets"
)

// Every value a feature writes expands its references once, here, before the
// step runs: ${sys:name}, ${env:NAME} (whose value is then a secret, which
// failures and reports mask), ${token:name} and ${var:name}, the value a
// step before kept (ADR 0024). That is every argument, every cell of its
// table, its doc string, the names and paths among them, and patterns ($${
// writes a literal ${). A step never expands one itself.
//
// A value is read by the rule before it expands (ADR 0014), so a reference
// is text, whatever it expands to: `${sys:couriers.pin}` is the text 4711,
// never the number. A value cell or argument that holds a string expands
// into the quoted form of its text, which reads back as that text whatever
// it holds; JSON expands inside its strings; any other cell, a name or a
// pattern, expands as text.
//
// A kept value is the value it was: a value that is ${var:name} and nothing
// else is that value with its type, the number 42 or the string "42" as the
// step found it. In a longer text, and where only text fits, it is its text.

// expander expands the references of one step's values.
type expander struct {
	sc *core.Scenario
}

func (e expander) text(s string) (string, error) {
	if !strings.Contains(s, "${") {
		return s, nil
	}
	return secrets.Resolve(e.sc, s)
}

// value expands a value written as a cell or a typed argument: read by the
// rule first, so that the step's own reading of what this gives reads the
// value it was, its strings expanded. A value the rule cannot read is left
// for the step to report.
func (e expander) value(s string, kind core.ValueKind, undefined bool) (string, error) {
	if !strings.Contains(s, "${") {
		return s, nil
	}
	if kind == core.TextValues {
		text, isUndefined, err := core.ParseText(s, s == "", undefined)
		if err != nil || isUndefined {
			return s, nil //nolint:nilerr // the step reports what the rule cannot read
		}
		out, err := e.text(text)
		return `"` + out + `"`, err
	}
	if name, ok := kept.Whole(s); ok {
		return e.kept(name)
	}
	v, err := core.ParseValue(s, s == "", undefined)
	if err != nil {
		return s, nil //nolint:nilerr // the step reports what the rule cannot read
	}
	if text, ok := v.Str(); ok {
		out, err := e.text(text)
		return `"` + out + `"`, err
	}
	if v.Undefined() || v.IsNull() {
		return s, nil
	}
	expanded, err := v.Expand(e.text)
	if err != nil {
		return "", err
	}
	return expanded.JSON(), nil
}

// kept is the value a step before kept as name, as a value cell writes it:
// a string in double quotes, and any other value as JSON has it.
func (e expander) kept(name string) (string, error) {
	text, err := e.text("${var:" + name + "}")
	if err != nil {
		return "", err
	}
	if found, _ := kept.JSON(e.sc, name); !strings.HasPrefix(found, `"`) {
		return found, nil
	}
	return `"` + text + `"`, nil
}

// table is a copy of t with every cell expanded: the value cells doc says
// the table has as values, the others as text. A cell that keeps what the
// step finds (`$>name`) is the one keeps gives for it.
func (e expander) table(t *core.Table, doc *core.TableDoc, keeps *keeping) (*core.Table, error) {
	if t == nil {
		return nil, nil
	}
	out := &core.Table{Rows: make([][]string, len(t.Rows))}
	for i, row := range t.Rows {
		out.Rows[i] = make([]string, len(row))
		for j, cell := range row {
			value, pattern := cellKind(doc, row, j)
			marked, ok, err := keeps.cell(cell, value, pattern)
			if err != nil {
				return nil, err
			}
			if ok {
				out.Rows[i][j] = marked
				continue
			}
			if kind, ok := valueCell(doc, row, j); ok {
				out.Rows[i][j], err = e.value(cell, kind, doc.Undefined)
			} else {
				out.Rows[i][j], err = e.text(cell)
			}
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// valueCell says whether cell j of a row is a value, and of what kind: the
// last column's cells in a table of named columns, every cell in a table
// without (TableDoc.Values); a row TextRows names holds text.
func valueCell(doc *core.TableDoc, row []string, j int) (core.ValueKind, bool) {
	if doc == nil || doc.Values == core.NotValues {
		return core.NotValues, false
	}
	if len(doc.Columns) > 0 && j != len(row)-1 {
		return core.NotValues, false
	}
	kind := doc.Values
	if kind == core.JSONValues && len(row) > 0 && doc.RowIsText(strings.TrimSpace(row[0])) {
		kind = core.TextValues
	}
	return kind, true
}
