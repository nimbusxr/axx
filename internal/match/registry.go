// Package match compiles step definitions into Cucumber expressions and
// matches step text against them.
//
// Matching is pure and static: parameter types are registered with identity
// transforms, and the real (possibly scenario-dependent) transforms run later
// in Resolve. That lets dry runs, lint, `axx explain`, the MCP server and the
// language server match steps without executing anything.
package match

import (
	"cmp"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	cukexpr "github.com/cucumber/cucumber-expressions/go/v20"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/keepslot"
	"github.com/nimbusxr/axx/internal/kept"
)

// Def is a registered step definition.
type Def struct {
	Pack  string
	Step  core.StepDef
	Names []string // parameter type names of the full expression
}

// Variant is one concrete expression of a Def.
type Variant struct {
	Def  *Def
	Expr string
	// Also says the variant is of another wording of the step (StepDef.Also).
	Also   bool
	argPos []int
	// params are the parameter types of an Also variant's arguments.
	params []string
	cexpr  cukexpr.Expression
}

// Match is a successful match of step text against a variant.
type Match struct {
	Variant *Variant
	// Args has one entry per parameter of the full expression.
	Args []core.Arg
}

// Def returns the matched definition.
func (m Match) Def() *Def { return m.Variant.Def }

// InText is the arguments the text gave, in the text's order, for what shows
// them against it (reports). Args has them in the step's order, for its Run,
// and another wording of the step may say them in another order.
func (m Match) InText() []core.Arg {
	out := make([]core.Arg, 0, len(m.Args))
	for _, a := range m.Args {
		if a.Present {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b core.Arg) int { return cmp.Compare(a.Start, b.Start) })
	return out
}

// Param is a registered parameter type.
type Param struct {
	Pack string
	Type core.ParamType
	// builtin is set for Cucumber's own types (int, string, word...).
	builtin bool
}

// Registry holds parameter types and step definitions.
type Registry struct {
	ctypes   *cukexpr.ParameterTypeRegistry
	params   map[string]*Param
	defs     []*Def
	variants []*Variant
	byID     map[string]*Def

	cache sync.Map // text -> []Match
	// elsewhere finds undefined texts in packs the registry does not hold.
	elsewhere Elsewhere
	// checks are the checks the packs make of the project's features.
	checks []PackCheck
	// localOnly are the loaded packs only the local list of axx-packs.yaml
	// brings, which CI leaves out (SetLocalOnly).
	localOnly map[string]bool
	// leftOut are the packs of the local list this machine leaves out, and
	// why (SetLeftOut).
	leftOut map[string]bool
	leftWhy string
}

// SetLocalOnly says which of the packs loaded only the local list of
// axx-packs.yaml brings: CI leaves them out, so a test's step of one fails
// there (lint's local-pack-steps).
func (r *Registry) SetLocalOnly(packs []string) {
	r.localOnly = map[string]bool{}
	for _, p := range packs {
		r.localOnly[p] = true
	}
}

// LocalOnly reports whether pack is loaded only for the local list.
func (r *Registry) LocalOnly(pack string) bool { return r.localOnly[pack] }

// SetLeftOut says which packs of the local list this machine leaves out,
// and why: an undefined step of one says so (Suggestion.LeftOut).
func (r *Registry) SetLeftOut(packs []string, why string) {
	r.leftOut, r.leftWhy = map[string]bool{}, why
	for _, p := range packs {
		r.leftOut[p] = true
	}
}

// PackCheck is a check a pack makes of the project's features
// (core.FeatureCheck), with what it is called with: the pack's settings and
// the project's directory.
type PackCheck struct {
	Pack       string
	Check      core.FeatureCheck
	Settings   func(v any) error
	ProjectDir string
}

// AddCheck adds a pack's check of the features.
func (r *Registry) AddCheck(c PackCheck) { r.checks = append(r.checks, c) }

// Checks are the packs' checks of the features, in the order the packs load.
func (r *Registry) Checks() []PackCheck { return r.checks }

// NewRegistry returns a registry containing Cucumber's built-in parameter
// types.
func NewRegistry() *Registry {
	r := &Registry{
		ctypes: cukexpr.NewParameterTypeRegistry(),
		params: map[string]*Param{},
		byID:   map[string]*Def{},
	}
	for _, b := range builtinParams {
		r.params[b.Name] = &Param{Pack: "cucumber", Type: b, builtin: true}
	}
	return r
}

// AddParams registers a pack's parameter types. Call it for every pack before
// AddSteps, because steps may use parameter types from other packs.
func (r *Registry) AddParams(pack string, params []core.ParamType) error {
	for _, p := range params {
		if existing, ok := r.params[p.Name]; ok {
			return fmt.Errorf("parameter type {%s} from %s is already defined by %s", p.Name, pack, existing.Pack)
		}
		if len(p.Regexps) == 0 {
			return fmt.Errorf("parameter type {%s} from %s has no regexps", p.Name, pack)
		}
		res := make([]*regexp.Regexp, 0, len(p.Regexps))
		for _, s := range p.Regexps {
			re, err := regexp.Compile(s)
			if err != nil {
				return fmt.Errorf("parameter type {%s} from %s: %w", p.Name, pack, err)
			}
			res = append(res, re)
		}
		pt, err := cukexpr.NewParameterType(p.Name, res, p.Name, nil, p.Snippet, false, false)
		if err != nil {
			return fmt.Errorf("parameter type {%s} from %s: %w", p.Name, pack, err)
		}
		if err := r.ctypes.DefineParameterType(pt); err != nil {
			return fmt.Errorf("parameter type {%s} from %s: %w", p.Name, pack, err)
		}
		r.params[p.Name] = &Param{Pack: pack, Type: p}
	}
	return nil
}

// AddSteps registers a pack's steps.
func (r *Registry) AddSteps(pack string, steps []core.StepDef) error {
	for _, s := range steps {
		if s.ID == "" {
			return fmt.Errorf("%s: step %q has no ID", pack, s.Expr)
		}
		if other, ok := r.byID[s.ID]; ok {
			return fmt.Errorf("%s: step ID %q is already used by %s", pack, s.ID, other.Pack)
		}
		vars, names, err := expandVariants(s.Expr)
		if err != nil {
			return fmt.Errorf("%s: step %s: %w", pack, s.ID, err)
		}
		for _, i := range slices.Concat(s.TextArgs, s.TypedArgs) {
			if i < 0 || i >= len(names) {
				return fmt.Errorf("%s: step %s: it says argument %d holds a value, and has %d", pack, s.ID, i, len(names))
			}
			if !r.givesText(names[i]) {
				return fmt.Errorf("%s: step %s: it says argument %d holds a value, and its {%s} gives no text", pack, s.ID, i, names[i])
			}
		}
		def := &Def{Pack: pack, Step: s, Names: names}
		said := map[string]bool{}
		for _, v := range vars {
			ce, err := cukexpr.NewCucumberExpression(v.expr, r.ctypes)
			if err != nil {
				return fmt.Errorf("%s: step %s: expression %q: %w", pack, s.ID, v.expr, err)
			}
			r.variants = append(r.variants, &Variant{Def: def, Expr: v.expr, argPos: v.argPos, cexpr: ce})
			said[v.expr] = true
		}
		for _, alt := range s.Also {
			alts, altNames, err := expandVariants(alt)
			if err != nil {
				return fmt.Errorf("%s: step %s: %w", pack, s.ID, err)
			}
			exprs := make([]cukexpr.Expression, len(alts))
			for i, v := range alts {
				if exprs[i], err = cukexpr.NewCucumberExpression(v.expr, r.ctypes); err != nil {
					return fmt.Errorf("%s: step %s: expression %q: %w", pack, s.ID, v.expr, err)
				}
			}
			slots, err := r.alsoSlots(altNames, names)
			if err != nil {
				return fmt.Errorf("%s: step %s: wording %q: %w", pack, s.ID, alt, err)
			}
			for i, v := range alts {
				pos, params := make([]int, len(v.argPos)), make([]string, len(v.argPos))
				for j, p := range v.argPos {
					pos[j], params[j] = slots[p], altNames[p]
				}
				if said[v.expr] {
					return fmt.Errorf("%s: step %s: wording %q: the step already says %q", pack, s.ID, alt, v.expr)
				}
				said[v.expr] = true
				if missing := leftOut(pos, vars, names); missing != "" {
					return fmt.Errorf("%s: step %s: wording %q: %q leaves out %s: a wording takes the parameters a form of its step takes",
						pack, s.ID, alt, v.expr, missing)
				}
				r.variants = append(r.variants, &Variant{Def: def, Expr: v.expr, Also: true, argPos: pos, params: params, cexpr: exprs[i]})
			}
		}
		r.defs = append(r.defs, def)
		r.byID[s.ID] = def
	}
	r.cache = sync.Map{}
	return nil
}

// alsoSlots says which of a step's arguments each parameter of another wording
// takes: the first left of its type, or else the first left, when both give the
// step text (a Run reads each argument as its parameter's type gives it).
func (r *Registry) alsoSlots(alt, names []string) ([]int, error) {
	slots := make([]int, len(alt))
	used := make([]bool, len(names))
	for i, name := range alt {
		slots[i] = -1
		for j, n := range names {
			if !used[j] && n == name {
				slots[i], used[j] = j, true
				break
			}
		}
	}
	for i := range alt {
		if slots[i] >= 0 {
			continue
		}
		for j := range names {
			if !used[j] {
				slots[i], used[j] = j, true
				break
			}
		}
		if slots[i] < 0 {
			return nil, fmt.Errorf("it has more parameters than the step")
		}
		if !r.givesText(alt[i]) || !r.givesText(names[slots[i]]) {
			return nil, fmt.Errorf("its {%s} cannot take the place of the step's {%s}", alt[i], names[slots[i]])
		}
	}
	return slots, nil
}

// givesText says a parameter type gives a step the text it matched, or, for
// {string}, the text inside its quotes.
func (r *Registry) givesText(name string) bool {
	p, ok := r.params[name]
	return ok && (p.Type.Transform == nil || name == "string")
}

// leftOut names the parameters that a form of a wording, which takes the step's
// arguments pos, leaves out of the closest form of the step. It is "" when a
// form of the step takes just those.
func leftOut(pos []int, forms []variant, names []string) string {
	var closest []string
	for _, f := range forms {
		var missing []string
		for _, p := range f.argPos {
			if !slices.Contains(pos, p) {
				missing = append(missing, "{"+names[p]+"}")
			}
		}
		if len(f.argPos)-len(missing) != len(pos) {
			continue // it lacks some of pos
		}
		if len(missing) == 0 {
			return ""
		}
		if closest == nil || len(missing) < len(closest) {
			closest = missing
		}
	}
	return strings.Join(closest, ", ")
}

// AddPack registers a pack's parameter types and steps.
func (r *Registry) AddPack(name string, m core.Manifest) error {
	if err := r.AddParams(name, m.Params); err != nil {
		return err
	}
	return r.AddSteps(name, m.Steps)
}

// Defs returns all step definitions in registration order.
func (r *Registry) Defs() []*Def { return r.defs }

// Variants returns every concrete expression in registration order.
func (r *Registry) Variants() []*Variant { return r.variants }

// Params returns all parameter types sorted by name.
func (r *Registry) Params() []*Param {
	out := make([]*Param, 0, len(r.params))
	for _, p := range r.params {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type.Name < out[j].Type.Name })
	return out
}

// Def returns the definition with the given ID.
func (r *Registry) Def(id string) (*Def, bool) {
	d, ok := r.byID[id]
	return d, ok
}

// Match returns every variant matching text. Zero results means the step is
// undefined; more than one means it is ambiguous. Results are memoized.
func (r *Registry) Match(text string) []Match {
	if v, ok := r.cache.Load(text); ok {
		return v.([]Match)
	}
	var out []Match
	for _, v := range r.variants {
		args, err := v.cexpr.Match(text)
		if err != nil || args == nil {
			continue
		}
		full := make([]core.Arg, len(v.Def.Names))
		for i, name := range v.Def.Names {
			full[i] = core.Arg{Param: name}
		}
		for i, a := range args {
			g := a.Group()
			arg := &full[v.argPos[i]]
			arg.Present = true
			if v.params != nil {
				arg.Param = v.params[i]
			}
			if g.Value() != nil {
				arg.Raw = *g.Value()
			}
			arg.Start = g.Start()
			for _, c := range g.Children() {
				arg.Groups = append(arg.Groups, c.Value())
			}
		}
		out = append(out, Match{Variant: v, Args: full})
	}
	r.cache.Store(text, out)
	return out
}

// Resolve transforms a match's arguments within a scenario and attaches the
// step's data table or doc string.
func (r *Registry) Resolve(sc *core.Scenario, m Match, text string, table *core.Table, doc *core.DocString) (core.Args, error) {
	args := core.Args{Text: text, List: make([]core.Arg, len(m.Args)), Table: table, DocString: doc}
	copy(args.List, m.Args)
	step := m.Def().Step
	ex := expander{sc: sc}
	// What the step's cells and arguments keep (ADR 0024), read as the
	// feature wrote them, before anything in them expands: each is given to
	// the step with the mark of where what it finds goes.
	keeps := &keeping{ex: ex}
	for i := range args.List {
		a := &args.List[i]
		if !a.Present {
			continue
		}
		p, ok := r.params[a.Param]
		if !ok {
			return args, fmt.Errorf("undefined parameter type {%s}", a.Param)
		}
		// A pack's parameter type (a service, an element) finds what its
		// text names: the text expands first. axx's own give their text as it
		// is written, which is read, then expanded.
		custom := p.Type.Transform != nil && !builtinParam(a.Param)
		if custom {
			raw, err := ex.text(a.Raw)
			if err != nil {
				return args, err
			}
			a.Raw = raw
		}
		v, err := transform(sc, p, a)
		if err != nil {
			return args, err
		}
		// A value is read by the rule here, before any reference in it
		// expands: a reference is a string, whatever it expands to.
		if text, ok := v.(string); ok {
			if text, err = step.ReadArg(i, a.Param, text); err != nil {
				return args, err
			}
			isValue := slices.Contains(step.TextArgs, i) || slices.Contains(step.TypedArgs, i)
			if marked, ok, err := keeps.cell(text, isValue, a.Param == "pattern"); err != nil {
				return args, err
			} else if ok {
				text = marked
			} else if !custom {
				if slices.Contains(step.TypedArgs, i) {
					text, err = ex.value(text, core.JSONValues, step.TypedArgsUndefined)
				} else {
					text, err = ex.text(text)
				}
				if err != nil {
					return args, err
				}
			}
			v = text
		}
		a.Value = v
	}
	var err error
	if args.Table, err = ex.table(table, step.Table, keeps); err != nil {
		return args, err
	}
	if doc != nil && strings.Contains(doc.Content, "${") {
		d := *doc
		if d.Content, err = ex.text(doc.Content); err != nil {
			return args, err
		}
		args.DocString = &d
	}
	if _, err := keeps.names.Kept(step.Keyword); err != nil {
		keeps.close()
		return args, err
	}
	if len(keeps.slots) == 0 {
		return args, nil
	}
	// Nothing finds the step's marks once its scenario has ended.
	kept.AtEnd(sc, keeps.close)
	return args.Keeping(keeps), nil
}

// keeping is what the engine opens for the `$>name` cells and arguments of
// one step: a slot for each, whose mark the step is given in the cell.
type keeping struct {
	ex    expander
	names kept.Names
	cells []string
	slots []*keepslot.Slot
}

// cell reads one cell or argument as the feature wrote it (kept.Names.Cell
// says what value and pattern are). Where it keeps, it is the cell to give
// the step: the slot's mark, after what the feature wrote before it, whose
// references expand as any text's.
func (k *keeping) cell(cell string, value, pattern bool) (marked string, ok bool, err error) {
	rest, name, ok := k.names.Cell(cell, value, pattern)
	if !ok {
		return cell, false, nil
	}
	marked, slot := keepslot.Open(name)
	k.cells, k.slots = append(k.cells, marked), append(k.slots, slot)
	if rest == "" {
		return marked, true, nil
	}
	if rest, err = k.ex.text(rest); err != nil {
		return "", false, err
	}
	return rest + " " + marked, true, nil
}

func (k *keeping) close() {
	for _, c := range k.cells {
		keepslot.Close(c)
	}
}

// cellKind says what a cell of a step's table is, for what it may keep: a
// value the step reads by the rule (TableDoc.Values), or, in a table of no
// such values, the last cell of a row of two or more, which a step may
// check a value against (a pattern, or a value a pack of a project reads
// itself). Any other cell names something.
func cellKind(doc *core.TableDoc, row []string, j int) (value, pattern bool) {
	if _, ok := valueCell(doc, row, j); ok {
		return true, false
	}
	return false, (doc == nil || doc.Values == core.NotValues) && len(row) >= 2 && j == len(row)-1
}

// Run runs the step of m with the arguments Resolve gave, and keeps what
// the step found for its `$>name` cells once it has passed: the only way a
// value is kept (ADR 0024). A step that failed keeps nothing, and a step
// that passed and found nothing for one fails.
func (r *Registry) Run(sc *core.Scenario, m Match, args core.Args) error {
	if err := m.Def().Step.Run(sc, args); err != nil {
		return err
	}
	keeps, _ := args.Kept().(*keeping)
	if keeps == nil {
		return nil
	}
	for _, slot := range keeps.slots {
		found, ok := slot.Value()
		if !ok {
			return kept.NothingFound(slot.Name)
		}
		if err := kept.Store(sc, slot.Name, found); err != nil {
			return err
		}
		sc.Log("$>%s is %s", slot.Name, kept.Shown(found))
	}
	return nil
}

// builtinParam says a parameter type is one of Cucumber's, axx's own.
func builtinParam(name string) bool {
	for _, p := range builtinParams {
		if p.Name == name {
			return true
		}
	}
	return false
}

// ValueErrors are the errors Resolve gives for the arguments that hold values
// the rule cannot read (ADR 0014), one each: what the step shows on its own,
// without running it.
func (m Match) ValueErrors() []error {
	var out []error
	for i, a := range m.Args {
		if !a.Present {
			continue
		}
		text := a.Raw
		if a.Param == "string" {
			text = unquoteString(a.Raw)
		}
		if _, err := m.Def().Step.ReadArg(i, a.Param, text); err != nil {
			out = append(out, err)
		}
	}
	return out
}

// Keeps are the names the step's cells and arguments keep (`$>name`), as
// the feature wrote them, or the error of one that cannot keep: what
// Resolve finds, without a scenario or anything expanded (ADR 0024).
func (m Match) Keeps(table *core.Table) ([]string, error) {
	step := m.Def().Step
	var names kept.Names
	for i, a := range m.Args {
		if !a.Present {
			continue
		}
		text := a.Raw
		if a.Param == "string" {
			text = unquoteString(a.Raw)
		}
		text, err := step.ReadArg(i, a.Param, text)
		if err != nil {
			continue // a value the rule cannot read, which ValueErrors has
		}
		isValue := slices.Contains(step.TextArgs, i) || slices.Contains(step.TypedArgs, i)
		names.Cell(text, isValue, a.Param == "pattern")
	}
	if t := step.Table.WithoutNamesRow(table); t != nil {
		for _, row := range t.Rows {
			for j, cell := range row {
				value, pattern := cellKind(step.Table, row, j)
				names.Cell(cell, value, pattern)
			}
		}
	}
	return names.Kept(step.Keyword)
}

func transform(sc *core.Scenario, p *Param, a *core.Arg) (any, error) {
	if p.Type.Transform == nil {
		return a.Raw, nil
	}
	v, err := p.Type.Transform(sc, a.Raw, a.Groups)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// builtinParams mirrors Cucumber's built-in parameter types with the value
// conversions Cucumber-JVM applies (so {int} overflows are errors, {string}
// strips quotes and unescapes).
var builtinParams = []core.ParamType{
	{Name: "int", Regexps: []string{`-?\d+`, `\d+`}, Doc: "a whole number", Examples: []string{"200", "3"}, Transform: intTransform(math.MinInt32, math.MaxInt32, "Integer")},
	{Name: "byte", Regexps: []string{`-?\d+`, `\d+`}, Doc: "a whole number, from -128 to 127", Examples: []string{"12"}, Transform: intTransform(math.MinInt8, math.MaxInt8, "Byte")},
	{Name: "short", Regexps: []string{`-?\d+`, `\d+`}, Doc: "a whole number, from -32768 to 32767", Examples: []string{"1200"}, Transform: intTransform(math.MinInt16, math.MaxInt16, "Short")},
	{Name: "long", Regexps: []string{`-?\d+`, `\d+`}, Doc: "a whole number, however large", Examples: []string{"9007199254740993"}, Transform: func(_ *core.Scenario, s string, _ []*string) (any, error) {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, transformError("long", s, "Long")
		}
		return n, nil
	}},
	{Name: "biginteger", Regexps: []string{`-?\d+`, `\d+`}, Doc: "a whole number of any size", Examples: []string{"123456789012345678901234567890"}, Transform: func(_ *core.Scenario, s string, _ []*string) (any, error) {
		n, ok := new(big.Int).SetString(s, 10)
		if !ok {
			return nil, transformError("biginteger", s, "BigInteger")
		}
		return n, nil
	}},
	{Name: "float", Regexps: []string{`[-+]?(?:\d+(?:\.\d+)?|\.\d+)(?:[E][+-]?\d+)?`}, Doc: "a decimal number", Examples: []string{"2.5", "0.1"}, Transform: floatTransform(32, "float", "Float")},
	{Name: "double", Regexps: []string{`[-+]?(?:\d+(?:\.\d+)?|\.\d+)(?:[E][+-]?\d+)?`}, Doc: "a decimal number", Examples: []string{"19.90"}, Transform: floatTransform(64, "double", "Double")},
	{Name: "bigdecimal", Regexps: []string{`[-+]?(?:\d+(?:\.\d+)?|\.\d+)(?:[E][+-]?\d+)?`}, Doc: "a decimal number of any precision", Examples: []string{"0.1000000000000000055"}, Transform: func(_ *core.Scenario, s string, _ []*string) (any, error) {
		f, ok := new(big.Float).SetString(s)
		if !ok {
			return nil, transformError("bigdecimal", s, "BigDecimal")
		}
		return f, nil
	}},
	{Name: "word", Regexps: []string{`[^\s]+`}, Doc: "one word, with no spaces", Examples: []string{"parcels", "PX-4101"}},
	{Name: "string", Regexps: []string{`"([^"\\]*(\\.[^"\\]*)*)"|'([^'\\]*(\\.[^'\\]*)*)'`}, Doc: "text in double or single quotes, which the step leaves out", Examples: []string{`"Get a quote"`, `'Express'`}, Transform: stringTransform},
	{Name: "", Regexps: []string{`.*`}, Doc: "anonymous: any text"},
}

func intTransform(minV, maxV int64, javaType string) func(*core.Scenario, string, []*string) (any, error) {
	return func(_ *core.Scenario, s string, _ []*string) (any, error) {
		// At int's size: a value an int cannot hold fails, where a
		// conversion would cut it.
		n, err := strconv.ParseInt(s, 10, strconv.IntSize)
		if err != nil || n < minV || n > maxV {
			return nil, transformError(strings.ToLower(javaType), s, javaType)
		}
		return int(n), nil
	}
}

func floatTransform(bits int, name, javaType string) func(*core.Scenario, string, []*string) (any, error) {
	return func(_ *core.Scenario, s string, _ []*string) (any, error) {
		f, err := strconv.ParseFloat(s, bits)
		if err != nil {
			return nil, transformError(name, s, javaType)
		}
		if bits == 32 {
			return float32(f), nil
		}
		return f, nil
	}
}

func transformError(param, value, javaType string) error {
	return fmt.Errorf("parameter type {%s} failed to transform [%s] to %s", param, value, javaType)
}

// stringTransform removes the surrounding quotes and unescapes \" and \'
// exactly as Cucumber-JVM does.
func stringTransform(_ *core.Scenario, raw string, _ []*string) (any, error) {
	return unquoteString(raw), nil
}

func unquoteString(raw string) string {
	if len(raw) < 2 {
		return raw
	}
	quote := raw[0]
	inner := raw[1 : len(raw)-1]
	if quote == '"' {
		return strings.ReplaceAll(inner, `\"`, `"`)
	}
	return strings.ReplaceAll(inner, `\'`, `'`)
}
