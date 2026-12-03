package match

import (
	"context"
	"testing"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/interp"
	"github.com/nimbusxr/axx/internal/secrets"
)

// named is what a pack's parameter type makes of the text it is given.
type named struct{ name string }

func expandingRegistry(t *testing.T) (*Registry, *core.Scenario) {
	t.Helper()
	r := NewRegistry()
	must(t, r.AddParams("db", []core.ParamType{{
		Name: "dbService", Regexps: []string{`([^\s]+)`},
		Transform: func(_ *core.Scenario, s string, _ []*string) (any, error) { return named{s}, nil },
	}}))
	must(t, r.AddSteps("demo", []core.StepDef{
		{ID: "fill", Expr: "the PIN field is filled with {string}", TextArgs: []int{0}},
		{ID: "is", Expr: "the property {word} is {string}", TypedArgs: []int{1}},
		{ID: "on", Expr: "the rows of {dbService}"},
		{ID: "json", Expr: "the payload properties are:", Arg: core.ArgTable, Table: &core.TableDoc{
			Columns: []string{"JSONPath", "value"}, Values: core.JSONValues, TextRows: []string{"routing key"},
		}},
		{ID: "text", Expr: "the headers are:", Arg: core.ArgTable, Table: &core.TableDoc{Columns: []string{"header", "value"}, Values: core.TextValues}},
		{ID: "props", Expr: "the service with the following properties:", Arg: core.ArgTable},
		{ID: "doc", Expr: "a message is sent:", Arg: core.ArgDocString},
	}))
	env := interp.MapLookup(map[string]string{"SHOP_TOKEN": "tok-secret"})
	sys := interp.MapLookup(map[string]string{"couriers.pin": "4711", "local.host": "localhost", "db": "parcels-db", "path": "$.reference"})
	res := &interp.Resolver{Lookups: map[string]interp.Lookup{"env": env, "sys": sys}}
	suite := core.NewSuite(core.SuiteOptions{Interpolate: res.MustExpand})
	return r, core.NewScenario(context.Background(), core.ScenarioInfo{ID: "1"}, suite, nil)
}

func resolve(t *testing.T, r *Registry, sc *core.Scenario, text string, table [][]string, doc string) core.Args {
	t.Helper()
	ms := r.Match(text)
	if len(ms) != 1 {
		t.Fatalf("%q matched %d steps", text, len(ms))
	}
	var tbl *core.Table
	if table != nil {
		tbl = &core.Table{Rows: table}
	}
	var ds *core.DocString
	if doc != "" {
		ds = &core.DocString{Content: doc}
	}
	args, err := r.Resolve(sc, ms[0], text, tbl, ds)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return args
}

// Every value a feature writes expands its references before the step
// runs, and a reference is text whatever it expands to (ADR 0014).
func TestEveryValueExpandsBeforeTheStepRuns(t *testing.T) {
	r, sc := expandingRegistry(t)

	// Text: the PIN is the text 4711.
	if got := resolve(t, r, sc, `the PIN field is filled with "${sys:couriers.pin}"`, nil, "").String(0); got != "4711" {
		t.Errorf("a text argument: %q", got)
	}
	// A typed argument: still the text, as the step reads it.
	a := resolve(t, r, sc, `the property ${sys:path} is '${sys:couriers.pin}'`, nil, "")
	if a.String(0) != "$.reference" {
		t.Errorf("a name: %q", a.String(0))
	}
	if v, err := core.ParseValue(a.String(1), false, false); err != nil || !v.Is(`"4711"`) {
		t.Errorf("a typed argument reads as %v %v, not the text 4711", v, err)
	}
	if v, _ := core.ParseValue(resolve(t, r, sc, `the property at is '{"pin": "${sys:couriers.pin}"}'`, nil, "").String(1), false, false); !v.Is(`{"pin":"4711"}`) {
		t.Errorf("JSON expands inside its strings: %v", v)
	}
	// A pack's parameter type finds what the expanded text names.
	if got := resolve(t, r, sc, "the rows of ${sys:db}", nil, "").Value(0); got != (named{"parcels-db"}) {
		t.Errorf("a service's name: %#v", got)
	}

	// A table of JSON values: the values stay text, the names expand as text.
	rows := resolve(t, r, sc, "the payload properties are:", [][]string{
		{"JSONPath", "value"},
		{"$.pin", "${sys:couriers.pin}"},
		{"${sys:path}", "42"},
		{"$.at", `{"pin": "${sys:couriers.pin}"}`},
		{"$.quoted", `"${sys:couriers.pin}"`},
		{"routing key", "${sys:couriers.pin}"},
		{"$.literal", "$${sys:couriers.pin}"},
	}, "").Table.Rows
	want := [][]string{
		{"JSONPath", "value"},
		{"$.pin", `"4711"`},
		{"$.reference", "42"},
		{"$.at", `{"pin": "4711"}`},
		{"$.quoted", `"4711"`},
		{"routing key", `"4711"`},
		{"$.literal", `"${sys:couriers.pin}"`},
	}
	for i := range want {
		if rows[i][0] != want[i][0] || rows[i][1] != want[i][1] {
			t.Errorf("row %d: %q, want %q", i, rows[i], want[i])
		}
	}

	// A table of text: the token is a secret, which failures mask.
	headers := resolve(t, r, sc, "the headers are:", [][]string{{"Authorization", "Bearer ${env:SHOP_TOKEN}"}}, "").Table.Rows
	if text, _, err := core.ParseText(headers[0][1], false, false); err != nil || text != "Bearer tok-secret" {
		t.Errorf("a text cell: %q %v", headers[0][1], err)
	}
	if rep := secrets.Replacer(sc); rep == nil || rep.Replace("Bearer tok-secret") != "Bearer "+secrets.Masked {
		t.Error("an ${env:..} value is a secret")
	}

	// A table of no values, a registration's, expands as text; a default
	// is the feature's text, no secret.
	props := resolve(t, r, sc, "the service with the following properties:", [][]string{
		{"url", "http://${sys:local.host}:8400"}, {"region", "${env:MISSING_REGION:-local}"},
	}, "").Table.Rows
	if props[0][1] != "http://localhost:8400" || props[1][1] != "local" {
		t.Errorf("a registration's table: %q", props)
	}
	if rep := secrets.Replacer(sc); rep != nil && rep.Replace("localhost") != "localhost" {
		t.Error("a default written in the feature is masked")
	}

	// A doc string.
	if got := resolve(t, r, sc, "a message is sent:", nil, `{"pin": "${sys:couriers.pin}"}`).DocString.Content; got != `{"pin": "4711"}` {
		t.Errorf("a doc string: %q", got)
	}
}
