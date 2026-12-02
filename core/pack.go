// Package core is the public API for axx step packs. Every pack, the ones
// axx publishes (rest, mock, sql, ...) and anyone else's, implements the
// same Pack interface.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Pack is a bundle of steps, parameter types and hooks.
//
// A pack may also implement Preparer (setup before the services start),
// Initializer (suite-scoped setup such as connection pools), Finisher
// (checks of the run as a whole) and Closer (suite teardown). A run calls
// them in that order: Prepare, the services start, Init, the scenarios, Finish,
// the services stop, Close.
type Pack interface {
	Manifest() Manifest
}

// Preparer is implemented by packs that must set something up before the
// services start, such as a listener the services connect to when they start. The
// plan lists the scenarios the run will execute (for `axx up`, every
// scenario of the configured feature paths), so a pack can find what its
// steps will need. Close what Prepare opens with Suite.OnClose.
type Preparer interface {
	Prepare(ctx context.Context, s *Suite, plan *Plan) error
}

// Plan describes the scenarios a run is about to execute.
type Plan struct {
	Scenarios []PlannedScenario
}

// PlannedScenario is one scenario of a plan.
type PlannedScenario struct {
	ScenarioInfo
	Steps []PlannedStep
}

// PlannedStep is one step of a planned scenario and the definition it
// matched.
type PlannedStep struct {
	Text string
	// Pack and Definition identify the matched step definition; both are
	// empty when the step is undefined or ambiguous.
	Pack       string
	Definition string
	// Args are the matched arguments, untransformed (Raw is the step text).
	Args  []Arg
	Table *Table
}

// Steps returns the planned steps, in every scenario, that matched one of
// the given definition IDs.
func (p *Plan) Steps(definitions ...string) []PlannedStep {
	var out []PlannedStep
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			for _, d := range definitions {
				if st.Definition == d {
					out = append(out, st)
					break
				}
			}
		}
	}
	return out
}

// Initializer is implemented by packs that need suite-scoped setup.
type Initializer interface {
	Init(ctx context.Context, s *Suite) error
}

// Finisher is implemented by packs that check the run as a whole once every
// scenario has finished, such as problems no single scenario could be held
// responsible for. A returned error fails the run and is reported after the
// scenarios; it is not called for dry runs or interrupted runs.
type Finisher interface {
	Finish(ctx context.Context, s *Suite) error
}

// RunFinisher is implemented by packs that look at a run's scenarios once
// every one has finished: which ran, with which tags, and how each ended. A
// hook cannot: a scenario's outcome is set after its hooks ran, and a hook
// would be a step of every scenario's report. A returned error fails the run
// and is reported after the scenarios, as a Finisher's is; it is not called
// for dry runs or interrupted runs.
type RunFinisher interface {
	FinishRun(ctx context.Context, s *Suite, run Run) error
}

// Run is a finished run, as a pack sees it.
type Run struct {
	// Scenarios are the scenarios that ran, in the order of the run's
	// features. One a fail-fast run never reached is not among them.
	Scenarios []Outcome
	// Shard is the share of a run the run is ("2/3"), "" for one that is no
	// shard.
	Shard string
	// Partial says why the run is not a run of every scenario its
	// configuration selects ("it runs the paths it names"), "" when it is one.
	Partial string
	// Started and Ended are when the run's first scenario started and when
	// its last one ended.
	Started, Ended time.Time
	// Say tells the person who runs something of the run as a whole, a line
	// at a time: axx prints it after the scenarios' report, on standard
	// error. What a pack found of the run is said here, never logged.
	Say func(line string)
}

// Outcome is a scenario that ran, and how it ended.
type Outcome struct {
	ScenarioInfo
	// Status is "passed", "failed", "pending", "skipped", "undefined" or
	// "ambiguous": the scenario's outcome with its cleanup's.
	Status string
}

// FeatureCheck is a check a pack makes of a project's features, beside axx's
// own: what it finds is a warning of `axx lint`, which `axx validate` and
// `axx run` report too, an editor marks in the file, and an agent's
// validation returns. A pack that reads something of its own in a feature (a
// tag it gives a meaning to, say) says here when it is wrong, before a run
// finds out.
type FeatureCheck struct {
	// ID names the check among lint's rules ("control-tags"); Name and
	// Description say what it checks, to a person.
	ID          string
	Name        string
	Description string
	// Run looks at the features' scenarios, and returns what is wrong.
	Run func(call *FeatureCheckCall) []FeatureFinding
}

// FeatureCheckCall is what a FeatureCheck is given.
type FeatureCheckCall struct {
	// Scenarios are the scenarios of the features that are checked.
	Scenarios []ScenarioInfo
	// Settings decodes the pack's settings (packs.<name> in axx.yaml) into
	// v; ProjectDir is the directory of axx.yaml.
	Settings   func(v any) error
	ProjectDir string
}

// FeatureFinding is something a FeatureCheck found wrong with a scenario.
type FeatureFinding struct {
	// URI and Line are the scenario's (ScenarioInfo's).
	URI  string
	Line int
	// Tag is the tag the finding is about ("@asvs:6.2.99"), when it is
	// about one: the finding is then reported where the tag is written.
	Tag string
	// At is the line of the feature file the finding is about, with its
	// column, when it is about one that is no scenario's and no tag's (a
	// comment a pack reads): the finding is then reported there.
	At     int
	Column int
	// Message says what is wrong, and what would be right.
	Message string
}

// Closer is implemented by packs that hold suite-scoped resources.
type Closer interface {
	Close(ctx context.Context) error
}

// Relauncher is implemented by packs that run some of axx's commands again in
// another process: desktop-macos runs those that drive Mac apps under axx's
// launcher, the process macOS asks for the permissions they need (ADR 0016).
// Before one of axx's commands runs, and before its command hooks, axx asks
// the project's packs in the order they load. The first that relaunches it
// has run it to its end, and axx ends with code, its exit code. command is
// the command's words after axx ("run", "steps list"), and args are axx's
// arguments, as the command line gave them. ctx says whether the command is
// a pack's that runs scenarios (RunsScenarios), which the pack cannot tell
// by its name. The command run again must not be relaunched: the pack tells
// it so.
type Relauncher interface {
	Relaunch(ctx context.Context, command string, args []string) (code int, relaunched bool, err error)
}

// Manifest describes everything a pack contributes.
type Manifest struct {
	// Name identifies the pack, e.g. "rest".
	Name string `json:"name"`
	// Version of the pack (axx's packs report the axx version).
	Version string `json:"version,omitempty"`
	// Namespace identifies the pack's state, e.g. "rest".
	Namespace string `json:"namespace,omitempty"`
	// Doc is a Markdown summary shown in `axx steps` and generated docs.
	Doc string `json:"doc,omitempty"`
	// Experimental marks a pack that may still change, or go, in any release:
	// what it adds (its steps, settings, commands and what they write) is not
	// yet under the promises axx makes of what a suite builds on. A project
	// adds it as it adds any pack, which is how it says it wants it; axx says
	// that it is experimental when the project adds it, and when a run or
	// one of its own commands uses it. A pack that is to stay drops the mark.
	Experimental bool `json:"experimental,omitempty"`
	// Requires names the packs axx publishes that this pack builds on
	// (gcp-core for gcp-storage): selecting it loads them too, before it.
	Requires []string    `json:"requires,omitempty"`
	Params   []ParamType `json:"params,omitempty"`
	Steps    []StepDef   `json:"steps"`
	Hooks    []Hook      `json:"hooks,omitempty"`
	// Tools are what the pack lets coding agents do through `axx mcp`.
	Tools []Tool `json:"tools,omitempty"`
	// Commands are what the pack adds to axx's command line.
	Commands []Command `json:"commands,omitempty"`
	// CommandHooks run before or after axx's commands, and those packs add.
	CommandHooks []CommandHook `json:"commandHooks,omitempty"`
	// FixtureFunctions are the expression functions the pack adds to the
	// project's fixture factories: "${ name(args) }".
	FixtureFunctions []FixtureFunction `json:"fixtureFunctions,omitempty"`
	// ConfigSchema is a JSON Schema for the pack's section in axx.yaml.
	ConfigSchema json.RawMessage `json:"configSchema,omitempty"`
	// Checks are what `axx doctor` checks for the pack, in a project that
	// uses it.
	Checks []Check `json:"-"`
	// FeatureChecks are the checks the pack makes of the project's features,
	// whose findings are lint's warnings.
	FeatureChecks []FeatureCheck `json:"-"`
}

// ArgKind declares which Gherkin step argument a step accepts.
type ArgKind int

const (
	// ArgNone accepts neither a data table nor a doc string.
	ArgNone ArgKind = iota
	// ArgTable requires a data table.
	ArgTable
	// ArgDocString requires a doc string.
	ArgDocString
	// ArgOptional accepts either or neither.
	ArgOptional
)

func (k ArgKind) String() string {
	switch k {
	case ArgTable:
		return "table"
	case ArgDocString:
		return "docstring"
	case ArgOptional:
		return "optional"
	default:
		return "none"
	}
}

// MarshalText implements encoding.TextMarshaler.
func (k ArgKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler: the names MarshalText
// writes.
func (k *ArgKind) UnmarshalText(b []byte) error {
	for _, c := range []ArgKind{ArgNone, ArgTable, ArgDocString, ArgOptional} {
		if c.String() == string(b) {
			*k = c
			return nil
		}
	}
	return fmt.Errorf("unknown step argument kind %q", b)
}

// StepFunc executes a step. Returning an *AssertionError (see Fail) marks the
// step failed with expected/actual values; any other error marks it errored.
type StepFunc func(sc *Scenario, args Args) error

// StepDef defines one step.
type StepDef struct {
	// ID is stable and unique across all packs, e.g. "rest.response.status".
	ID string `json:"id"`
	// Expr is a Cucumber Expression. Segments wrapped in [[ ]] are optional
	// variants: "the response status code is {int}[[ on {service}]]" registers
	// both the short and long form. Arguments are always numbered by their
	// position in the full expression; absent optional arguments report
	// Present(i) == false.
	Expr string `json:"expr"`
	// Keyword is the conventional Gherkin keyword (Given/When/Then); matching
	// ignores keywords, this only guides docs and snippets.
	Keyword string `json:"keyword,omitempty"`
	// Doc is Markdown documentation.
	Doc string `json:"doc,omitempty"`
	// Examples are complete step lines; tooling checks that each one matches.
	Examples []string `json:"examples,omitempty"`
	Arg      ArgKind  `json:"arg"`
	// TableTypes are the types of a key/value data table's values, by key,
	// for the properties that name files. The step still reads its table
	// itself; editors use them. "filepath" is a file the step reads, like a
	// {filepath} parameter: editors link it, complete its path and warn when
	// it is missing (a property that also takes URLs names a file as a path
	// or a file: URL). "url" is a URL whose file: form names a file that may
	// appear only during the run, such as a log: editors link it when it
	// exists and complete its path.
	TableTypes map[string]string `json:"tableTypes,omitempty"`
	// Table says what the data table of a step with a table holds, for the
	// reference: its columns, and the rows it knows.
	Table *TableDoc `json:"table,omitempty"`
	// Also are other wordings of the step, those people reach for by
	// themselves (`a` for `the`): they run the step, and lists leave them out.
	// Each parameter takes the argument of the step's parameter of its type,
	// in order, and one of a type the step lacks the next argument left, when
	// both types give the step text (`{integer}` for `{string}`).
	//
	// Registration refuses a wording that does not take the same parameters as
	// its step: every form of it (each choice of its [[...]] parts) must take
	// what a form of the step takes, and say something the step does not. A
	// line that also matches the step in another form (`{word}` for `{string}`,
	// on a quoted word) is ambiguous: keep the types apart.
	//
	// Parameters of one type bind in the order they are written, whatever the
	// wording's words say, and registration cannot tell: `to {word} copy {word}`
	// for `copy {word} to {word}` would swap them. Keep them in the step's order,
	// or give such a wording a step of its own whose Run puts its arguments back
	// in order, as the REST pack's `.leading` forms do.
	Also []string `json:"also,omitempty"`
	// TextArgs are the step's arguments that hold a value where only text fits
	// (ADR 0014), by the places Args.String takes: what it sets or checks against
	// text, like a header's value or the text a page shows. Before Run, the
	// runner reads each by the rule, ahead of any `${...}` in it, and Run gets
	// the text: `'"5"'` is the text 5, `'application/json'` that text, and
	// `'5'` fails with the form to write. axx validate reports the same. Every
	// wording of the step (Also) has these places too. An argument that finds
	// something (a label, a file's name) or has a grammar of its own (a pattern,
	// a command line) is no value: leave it out.
	TextArgs []int `json:"-"`
	// TypedArgs are the step's arguments that hold a value of any type, read by
	// the rule (`'42'` an integer, `'"42"'` a string), by the same places. The
	// runner and axx validate report one the rule cannot read; Run gets the
	// text as written, and reads it itself with ParseValue.
	TypedArgs []int `json:"-"`
	// TypedArgsUndefined says TypedArgs take `undefined`: no such property.
	TypedArgsUndefined bool `json:"-"`
	// Since is the axx version that introduced the step.
	Since string `json:"since,omitempty"`
	// DeprecatedBy, if set, explains what to use instead.
	DeprecatedBy string `json:"deprecated,omitempty"`
	// Absence says the step checks that something did not happen, like a
	// request that was not received or text a page does not show. Such a
	// check also passes when the action never ran: axx lint hints at
	// scenarios that check nothing else.
	Absence bool `json:"absence,omitempty"`
	// Timeout overrides the default step timeout when positive.
	Timeout time.Duration `json:"-"`
	Source  SourceRef     `json:"source,omitzero"`
	Run     StepFunc      `json:"-"`
}

// TableDoc says what a step's data table holds.
type TableDoc struct {
	// Columns name the table's columns, like "property" and "value", or
	// "JSONPath" and "value".
	Columns []string `json:"columns,omitempty"`
	// Rows are the rows the table knows, by their first cell: a service's
	// properties, the metrics of a check. A table of any rows has none.
	Rows []TableRow `json:"rows,omitempty"`
	// Note says more of the table, in a sentence or two.
	Note string `json:"note,omitempty"`
	// Values is what the table's value cells are (ADR 0014): those of its
	// last column, in a table of named columns, or every cell of a table
	// without. axx validate reports the cells the rule cannot read.
	Values ValueKind `json:"values,omitempty"`
	// Undefined says the value cells take `undefined`: no such property,
	// parameter or field.
	Undefined bool `json:"undefined,omitempty"`
	// TextRows are the rows of a table of JSON values that hold text, by
	// their first cell: exactly a key of the list, or, for `attribute
	// <name>`, that field and a name of its own (`attribute eventType`).
	TextRows []string `json:"textRows,omitempty"`
}

// WithoutNamesRow returns the table without its first row when that row
// names the table's columns: the step reference shows a table's shape as its
// columns' names (| JSONPath | value |), and a table may start with them,
// as a row of names, or not. The cells must equal Columns, ignoring case and
// surrounding spaces, and there must be two columns or more: a one-word row
// of a one-column table could as well be its data. Any other table comes
// back as it is.
func (d *TableDoc) WithoutNamesRow(t *Table) *Table {
	if d == nil || len(d.Columns) < 2 || t == nil || len(t.Rows) == 0 || len(t.Rows[0]) != len(d.Columns) {
		return t
	}
	for i, c := range t.Rows[0] {
		if !strings.EqualFold(strings.TrimSpace(c), d.Columns[i]) {
			return t
		}
	}
	return &Table{Rows: t.Rows[1:]}
}

// TableRow is a row a step's data table knows.
type TableRow struct {
	// Name is its first cell, like "url"; "header.<name>" stands for a
	// header's name after "header.".
	Name string `json:"name"`
	// Takes says what its second cell takes, in a phrase: "the URL the
	// browser finds the app at".
	Takes string `json:"takes"`
	// Values are the values it takes, when it takes one of a set.
	Values []string `json:"values,omitempty"`
	// Default is its value when the table has no such row.
	Default string `json:"default,omitempty"`
	// Required says the table must have it.
	Required bool `json:"required,omitempty"`
}

// SourceRef locates a definition for go-to-definition and error messages.
type SourceRef struct {
	URI  string `json:"uri,omitempty"`
	Line int    `json:"line,omitempty"`
}

// ParamType is a custom Cucumber Expression parameter type.
type ParamType struct {
	Name    string   `json:"name"`
	Regexps []string `json:"regexps"`
	// Doc says what the type takes, in a phrase: "a duration, like 5s".
	Doc string `json:"doc,omitempty"`
	// Values are the values the type takes, when it takes one of a set,
	// like the kinds of an element: the reference lists them.
	Values []string `json:"values,omitempty"`
	// Examples are values it takes, for the reference: "5s", "2m".
	Examples []string `json:"examples,omitempty"`
	// Snippet marks the type as a candidate when generating snippets for
	// undefined steps. Broad types such as [^\s]+ should leave it false.
	Snippet bool `json:"snippet,omitempty"`
	// Transform converts the matched text. It runs inside the scenario, so it
	// may consult scenario state (e.g. look up a registered service). groups
	// holds the regexp's capture groups (nil entries for groups that did not
	// participate). A nil Transform yields the matched text.
	Transform func(sc *Scenario, match string, groups []*string) (any, error) `json:"-"`
}

// Phase says when a hook runs.
type Phase int

const (
	BeforeScenario Phase = iota
	AfterScenario
	BeforeStep
	AfterStep
	// HostScenario is not a moment of a run: the hook runs in the axx host,
	// once for each of a run's scenarios as the host has it (the scenario a
	// pack's side in the host works in, [Suite.BeginHostScenario]), before
	// the host starts anything of it. A pack that builds on a pack with a
	// side in the host sets up there what it sets up in a run's scenario,
	// like what it does as an app launches; what its two sides must know of
	// each other, it notes ([Scenario.Note]).
	HostScenario
	// StepFailed runs when a step's own work failed, before its AfterStep
	// hooks: the scenario's progress has the failure. A hook that returns
	// [ErrRetryStep] has the step run once more, and the hooks again should
	// it fail again; any other error, and nil, leave the step failed. It is
	// for where a person follows the run and decides (a demo before an
	// audience): a run nobody follows has no such hook, and its steps run
	// once.
	StepFailed
)

// ErrRetryStep is what a [StepFailed] hook returns to have the step that
// failed run once more.
var ErrRetryStep = errors.New("run the step once more")

func (p Phase) String() string {
	switch p {
	case BeforeScenario:
		return "beforeScenario"
	case AfterScenario:
		return "afterScenario"
	case BeforeStep:
		return "beforeStep"
	case AfterStep:
		return "afterStep"
	case HostScenario:
		return "hostScenario"
	case StepFailed:
		return "stepFailed"
	}
	return "unknown"
}

// MarshalText implements encoding.TextMarshaler.
func (p Phase) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// Hook runs around scenarios or steps.
type Hook struct {
	ID    string `json:"id"`
	Phase Phase  `json:"phase"`
	// Tags is an optional tag expression limiting which scenarios run the hook.
	Tags string `json:"tags,omitempty"`
	// Order sorts hooks of the same phase; lower runs first for Before* and
	// last for After*.
	Order  int                      `json:"order,omitempty"`
	Source SourceRef                `json:"source,omitzero"`
	Run    func(sc *Scenario) error `json:"-"`
}
