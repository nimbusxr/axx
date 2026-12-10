// Package engine assembles configuration, step packs, the match registry
// and the shared suite. Every command that works with steps (run, validate,
// steps, explain, mcp) builds on it so they always agree.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	messages "github.com/cucumber/messages/go/v35"
	tagexpr "github.com/cucumber/tag-expressions/go/v11"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/axxerr"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/exitcode"
	"github.com/nimbusxr/axx/internal/feature"
	"github.com/nimbusxr/axx/internal/interp"
	"github.com/nimbusxr/axx/internal/match"
	"github.com/nimbusxr/axx/internal/packref"
	"github.com/nimbusxr/axx/internal/packset"
	"github.com/nimbusxr/axx/internal/runner"
	"github.com/nimbusxr/axx/internal/secrets"
)

// Error codes produced while assembling packs.
const (
	CodePack     = "AXX-E0300"
	CodeResource = "AXX-E0301"
)

// NamedPack is a pack with its registration name.
type NamedPack struct {
	Name string
	Pack core.Pack
}

var (
	compiledMu sync.Mutex
	compiled   = map[string]core.Pack{}
)

// Register makes a pack compiled into this axx available under its
// axx-packs.yaml entry (rest, ./steps, a module path). axx builds itself
// with a project's packs; the builds call it before running.
func Register(key string, p core.Pack) {
	compiledMu.Lock()
	compiled[key] = p
	compiledMu.Unlock()
}

// Compiled returns the packs compiled into this axx, by entry.
func Compiled() map[string]core.Pack {
	compiledMu.Lock()
	defer compiledMu.Unlock()
	return maps.Clone(compiled)
}

// CompiledPacks returns core and every pack compiled into this axx.
func CompiledPacks() []NamedPack { return Ordered(Compiled()) }

// Ordered returns core and the packs: axx's packs in catalog order, then
// the others by entry.
func Ordered(comp map[string]core.Pack) []NamedPack {
	comp = maps.Clone(comp)
	out := []NamedPack{{Name: "core", Pack: core.ParamsPack()}}
	for _, p := range packset.Catalog {
		if pk, ok := comp[p.Name]; ok {
			out = append(out, NamedPack{Name: p.Name, Pack: pk})
			delete(comp, p.Name)
		}
	}
	keys := make([]string, 0, len(comp))
	for k := range comp {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, NamedPack{Name: comp[k].Manifest().Name, Pack: comp[k]})
	}
	return out
}

// CodeUnknownPack: axx-packs.yaml names a pack that is not compiled into
// this axx.
const CodeUnknownPack = "AXX-E0302"

// selectPacks returns core plus the listed packs, in the order listed, each
// after the packs it requires.
func selectPacks(entries []packset.Entry, compiled map[string]core.Pack) ([]NamedPack, error) {
	out := []NamedPack{{Name: "core", Pack: core.ParamsPack()}}
	loaded := map[string]bool{"core": true}
	var add func(key string, np NamedPack) error
	add = func(key string, np NamedPack) error {
		if loaded[np.Name] {
			return nil
		}
		loaded[np.Name] = true
		for _, req := range np.Pack.Manifest().Requires {
			pk, ok := compiled[req]
			if !ok {
				return axxerr.New(CodeUnknownPack, exitcode.Usage, "pack %s builds on %s: add %s to %s", key, req, req, packset.FileName)
			}
			if err := add(req, NamedPack{Name: req, Pack: pk}); err != nil {
				return err
			}
		}
		out = append(out, np)
		return nil
	}
	for _, e := range entries {
		pk, ok := compiled[e.Key()]
		if !ok {
			if e.Kind == packset.Published {
				if _, known := packset.Lookup(e.Name); !known {
					return nil, axxerr.New(CodeUnknownPack, exitcode.Usage, "%s: %q is not a pack axx publishes", packset.FileName, e.Name).
						WithHint("axx's packs: %s; other packs are listed by path (./steps) or Go module path", strings.Join(packset.Names(), ", "))
				}
			}
			return nil, axxerr.New(CodeUnknownPack, exitcode.Usage, "%s: pack %s is not built into this axx", packset.FileName, e.Key()).
				WithHint("run axx from the project directory so it can build itself with the project's packs")
		}
		name := e.Key()
		if e.Kind != packset.Published {
			name = pk.Manifest().Name
		}
		if err := add(e.Key(), NamedPack{Name: name, Pack: pk}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// projectSelection is the packs the project's axx-packs.yaml lists, beside
// cfg's axx.yaml, that this machine uses (nil without one), and those of
// its local list it leaves out (packset.File.Used).
func projectSelection(cfg *config.Config) (used, leftOut []packset.Entry, err error) {
	if cfg.Dir == "" {
		return nil, nil, nil
	}
	f, found, err := packset.Load(cfg.Dir)
	if err != nil {
		return nil, nil, axxerr.Wrap(err, CodeUnknownPack, exitcode.Usage, "cannot read %s", packset.FileName)
	}
	if !found {
		return nil, nil, nil
	}
	used, leftOut, err = f.Used()
	if err != nil {
		return nil, nil, axxerr.Wrap(err, CodeUnknownPack, exitcode.Usage, "invalid %s", packset.FileName)
	}
	if used == nil {
		used = []packset.Entry{}
	}
	return used, leftOut, nil
}

// ProjectPacks returns core and the packs of the project cfg is the
// configuration of, compiled into this axx, in the order they load: what a
// run of it loads, without loading them.
func ProjectPacks(cfg *config.Config) ([]NamedPack, error) {
	sel, _, err := projectSelection(cfg)
	if err != nil {
		return nil, err
	}
	return selectPacks(sel, Compiled())
}

// localOnly are the packs of loaded that only the local list brings: not
// the shared packs nor a pack one of them builds on.
func localOnly(sel []packset.Entry, loaded []NamedPack, compiled map[string]core.Pack) []string {
	var shared []packset.Entry
	for _, e := range sel {
		if !e.LocalOnly {
			shared = append(shared, e)
		}
	}
	if len(shared) == len(sel) {
		return nil
	}
	everywhere, err := selectPacks(shared, compiled)
	if err != nil {
		return nil
	}
	have := map[string]bool{}
	for _, p := range everywhere {
		have[p.Name] = true
	}
	var out []string
	for _, p := range loaded {
		if !have[p.Name] {
			out = append(out, p.Name)
		}
	}
	return out
}

// Engine is an assembled axx environment.
type Engine struct {
	// Declared is false for a project without axx-packs.yaml: it loads no
	// packs.
	Declared bool
	Config   *config.Config
	Packs    []NamedPack
	Registry *match.Registry
	Hooks    []runner.PackHook
	Suite    *core.Suite
	Logger   *slog.Logger

	resolver *interp.Resolver
	inited   []NamedPack
	// shard and partial are what kind of run the engine's is (RunIs).
	shard, partial string
	// said is what the packs said of the run as a whole (core.Run.Say).
	said []string
	// told is what the services and hooks told axx (SetProperties).
	toldMu sync.Mutex
	told   map[string]string
}

// Options configures New.
type Options struct {
	Config *config.Config
	Logger *slog.Logger
	// Packs overrides the pack list (tests and tools); nil means the
	// project's axx-packs.yaml.
	Packs []NamedPack
	// Selection overrides the project's axx-packs.yaml (tests). When nil,
	// the file next to axx.yaml is used; without one, no pack is loaded.
	Selection []packset.Entry
	// Compiled overrides the packs compiled into this axx (tests).
	Compiled map[string]core.Pack
	// IDE receives the lines packs announce to an IDE running axx; nil
	// when none does.
	IDE io.Writer
}

// New registers packs and builds the suite. It does not start anything.
func New(opts Options) (*Engine, error) {
	cfg := opts.Config
	if cfg == nil {
		cfg = &config.Config{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	packs := opts.Packs
	declared := packs != nil
	var only []string
	var leftOut []packset.Entry
	if packs == nil {
		sel := opts.Selection
		if sel == nil {
			var err error
			if sel, leftOut, err = projectSelection(cfg); err != nil {
				return nil, err
			}
		}
		declared = sel != nil
		comp := opts.Compiled
		if comp == nil {
			comp = Compiled()
		}
		var err error
		if packs, err = selectPacks(sel, comp); err != nil {
			return nil, err
		}
		only = localOnly(sel, packs, comp)
	}
	e := &Engine{Config: cfg, Registry: match.NewRegistry(), Logger: logger, Declared: declared}
	e.resolver = cfg.Resolver(e.toldProperty, os.LookupEnv)
	e.Packs = packs
	loaded := make([]string, len(packs))
	for i, p := range packs {
		loaded[i] = p.Name
	}
	e.Registry.SetElsewhere(packref.Finder(loaded))
	e.Registry.SetLocalOnly(only)
	if len(leftOut) > 0 {
		names := make([]string, len(leftOut))
		for i, l := range leftOut {
			names[i] = l.Key()
		}
		_, why := packset.LocalLeftOut()
		e.Registry.SetLeftOut(names, why)
	}

	manifests := make([]core.Manifest, len(packs))
	for i, p := range packs {
		manifests[i] = p.Pack.Manifest()
		if err := e.Registry.AddParams(p.Name, manifests[i].Params); err != nil {
			return nil, axxerr.Wrap(err, CodePack, exitcode.Usage, "cannot load pack %s", p.Name)
		}
	}
	for i, p := range packs {
		if err := e.Registry.AddSteps(p.Name, manifests[i].Steps); err != nil {
			return nil, axxerr.Wrap(err, CodePack, exitcode.Usage, "cannot load pack %s", p.Name)
		}
		for _, h := range manifests[i].Hooks {
			e.Hooks = append(e.Hooks, runner.PackHook{Pack: p.Name, Hook: h})
		}
	}

	sections := packConfig(cfg)
	for i, p := range packs {
		for _, c := range manifests[i].FeatureChecks {
			e.Registry.AddCheck(match.PackCheck{Pack: p.Name, Check: c, ProjectDir: cfg.Dir, Settings: func(v any) error {
				raw := sections[p.Name]
				if len(raw) == 0 {
					return nil
				}
				if err := json.Unmarshal(raw, v); err != nil {
					return fmt.Errorf("packs.%s: %w", p.Name, err)
				}
				return nil
			}})
		}
	}

	e.Suite = core.NewSuite(core.SuiteOptions{
		PackConfig:      sections,
		Interpolate:     func(s string) string { return e.resolver.MustExpand(s) },
		ResolvePath:     e.ResolvePath,
		ResolvePathFrom: e.ResolvePathFrom,
		Logger:          logger,
		ProjectDir:      cfg.Dir,
		Announce:        announcer(opts.IDE),
		Watch:           cfg.Run.Watch,
		Slowdown:        cfg.Run.Slowdown.D(),
		Invoke: func(sc *core.Scenario, text string, table *core.Table, doc *core.DocString) error {
			return e.Invoke(sc, text, table, doc)
		},
		HostScenario: e.hostScenario,
		Services:     declaredServices(cfg),
	})
	return e, nil
}

// hostScenario runs the packs' hooks of the core.HostScenario phase on a
// scenario the axx host has for one of a run's, in their order, those whose
// tags the scenario's match.
func (e *Engine) hostScenario(sc *core.Scenario) error {
	var hooks []runner.PackHook
	for _, h := range e.Hooks {
		if h.Hook.Phase == core.HostScenario {
			hooks = append(hooks, h)
		}
	}
	sort.SliceStable(hooks, func(i, j int) bool { return hooks[i].Hook.Order < hooks[j].Hook.Order })
	for _, h := range hooks {
		if strings.TrimSpace(h.Hook.Tags) != "" {
			ev, err := tagexpr.Parse(h.Hook.Tags)
			if err != nil {
				return fmt.Errorf("hook %s: invalid tag expression %q: %w", h.Hook.ID, h.Hook.Tags, err)
			}
			if !ev.Evaluate(sc.Tags) {
				continue
			}
		}
		if err := h.Hook.Run(sc); err != nil {
			return axxerr.Wrap(err, CodePack, exitcode.Environment, "pack %s failed to set up the scenario in the axx host", h.Pack)
		}
	}
	return nil
}

// Plan matches the steps of the scenarios a run will execute, for packs
// implementing core.Preparer.
func (e *Engine) Plan(pickles []*feature.Pickle) *core.Plan {
	plan := &core.Plan{Scenarios: make([]core.PlannedScenario, 0, len(pickles))}
	for _, p := range pickles {
		sc := core.PlannedScenario{ScenarioInfo: core.ScenarioInfo{
			ID: p.Id, Name: p.Name, URI: p.Uri, Line: p.Line, Tags: p.TagNames, Dir: p.Dir(),
		}}
		for _, ps := range p.Steps {
			st := core.PlannedStep{Text: ps.Text}
			ms := e.Registry.Match(ps.Text)
			if len(ms) == 1 {
				st.Pack, st.Definition, st.Args = ms[0].Def().Pack, ms[0].Def().Step.ID, ms[0].Args
			}
			if ps.Argument != nil && ps.Argument.DataTable != nil {
				t := &core.Table{Rows: make([][]string, len(ps.Argument.DataTable.Rows))}
				for i, row := range ps.Argument.DataTable.Rows {
					for _, c := range row.Cells {
						t.Rows[i] = append(t.Rows[i], c.Value)
					}
				}
				st.Table = t
				if len(ms) == 1 {
					// A row naming the table's columns is not the step's data.
					st.Table = ms[0].Def().Step.Table.WithoutNamesRow(t)
				}
			}
			sc.Steps = append(sc.Steps, st)
		}
		plan.Scenarios = append(plan.Scenarios, sc)
	}
	return plan
}

// Prepare runs the packs' before-the-apps-start setup (core.Preparer) with
// the plan of the given scenarios. Hosts call it before starting the apps.
func (e *Engine) Prepare(ctx context.Context, pickles []*feature.Pickle) error {
	var plan *core.Plan
	for _, p := range e.Packs {
		pr, ok := p.Pack.(core.Preparer)
		if !ok {
			continue
		}
		if plan == nil {
			plan = e.Plan(pickles)
		}
		if err := pr.Prepare(ctx, e.Suite, plan); err != nil {
			return axxerr.Wrap(err, CodePack, exitcode.Environment, "pack %s failed to prepare the run", p.Name)
		}
	}
	return nil
}

// Init runs suite-scoped setup for packs that need it (connection pools...).
func (e *Engine) Init(ctx context.Context) error {
	for _, p := range e.Packs {
		if in, ok := p.Pack.(core.Initializer); ok {
			if err := in.Init(ctx, e.Suite); err != nil {
				return axxerr.Wrap(err, CodePack, exitcode.Environment, "pack %s failed to initialize", p.Name)
			}
		}
		e.inited = append(e.inited, p)
	}
	return nil
}

// Experimental are the project's packs that are experimental
// (core.Manifest.Experimental), in the order they load.
func (e *Engine) Experimental() []string {
	var names []string
	for _, p := range e.Packs {
		if p.Pack.Manifest().Experimental {
			names = append(names, p.Name)
		}
	}
	return names
}

// RunIs says what kind of run the engine's is, for the packs that look at it
// once it has finished (core.RunFinisher): the shard it is of a run ("" for
// none), and why it is not a run of every scenario its configuration selects
// ("" when it is one).
func (e *Engine) RunIs(shard, partial string) { e.shard, e.partial = shard, partial }

// AfterRun lets packs implementing core.Finisher check the run as a whole,
// and those implementing core.RunFinisher look at its scenarios; each
// returned error becomes a run error.
func (e *Engine) AfterRun(ctx context.Context, res *runner.RunResult) []runner.RunError {
	var out []runner.RunError
	var run *core.Run
	for _, p := range e.inited {
		if f, ok := p.Pack.(core.Finisher); ok {
			if err := f.Finish(ctx, e.Suite); err != nil {
				out = append(out, runner.RunError{Source: p.Name, Message: err.Error()})
			}
		}
		if f, ok := p.Pack.(core.RunFinisher); ok {
			if run == nil {
				run = e.finished(res)
			}
			if err := f.FinishRun(ctx, e.Suite, *run); err != nil {
				out = append(out, runner.RunError{Source: p.Name, Message: err.Error()})
			}
		}
	}
	return out
}

// Said is what the packs said of the run as a whole, once it has finished
// (core.Run.Say), in the order they said it.
func (e *Engine) Said() []string { return e.said }

// finished is a run that ended, as a pack sees it.
func (e *Engine) finished(res *runner.RunResult) *core.Run {
	run := &core.Run{Shard: e.shard, Partial: e.partial, Say: func(line string) { e.said = append(e.said, line) }}
	if res == nil {
		return run
	}
	run.Started = res.Started
	run.Ended = res.Started
	if res.NotRun > 0 && run.Partial == "" {
		run.Partial = "it stopped before every scenario ran"
	}
	for _, sr := range res.Scenarios {
		p := sr.Pickle
		run.Scenarios = append(run.Scenarios, core.Outcome{
			ScenarioInfo: core.ScenarioInfo{ID: p.Id, Name: p.Name, URI: p.Uri, Line: p.Line, Tags: p.TagNames, Attempt: sr.Attempt},
			Status:       sr.Status.String(),
		})
		if end := sr.Started.Add(sr.Duration); end.After(run.Ended) {
			run.Ended = end
		}
	}
	return run
}

// Close releases suite resources and closes packs (reverse order).
func (e *Engine) Close(ctx context.Context) error {
	errs := []error{e.Suite.Close(ctx)}
	for i := len(e.inited) - 1; i >= 0; i-- {
		if c, ok := e.inited[i].Pack.(core.Closer); ok {
			errs = append(errs, c.Close(ctx))
		}
	}
	e.inited = nil
	return errors.Join(errs...)
}

// ResolvePath resolves a resource path referenced by a step (seed file,
// schema, payload): absolute paths are used as-is; relative paths are
// searched in `resources` roots and then the config directory.
func (e *Engine) ResolvePath(p string) (string, error) { return e.ResolvePathFrom("", p) }

// ResolvePathFrom resolves a path a feature file in dir names: next to the
// feature file first, then as ResolvePath.
func (e *Engine) ResolvePathFrom(dir, p string) (string, error) {
	p = strings.TrimPrefix(p, "classpath:")
	if filepath.IsAbs(p) {
		if _, err := os.Stat(p); err != nil {
			return "", axxerr.New(CodeResource, exitcode.Failed, "resource %s not found", p)
		}
		return p, nil
	}
	var tried []string
	for _, base := range e.SearchDirs(dir) {
		cand := filepath.Join(base, filepath.FromSlash(p))
		if _, err := os.Stat(cand); err == nil {
			return cand, nil
		}
		tried = append(tried, cand)
	}
	return "", axxerr.New(CodeResource, exitcode.Failed, "resource %s not found", p).
		WithHint("looked in: %s (put it next to the feature file, or configure `resources` in axx.yaml)", strings.Join(tried, ", "))
}

// SearchDirs are the directories a path a feature file in dir names is
// looked for in, in order: dir (when not empty), then the ResourceRoots.
func (e *Engine) SearchDirs(dir string) []string {
	roots := e.ResourceRoots()
	if dir == "" {
		return roots
	}
	out := []string{filepath.Clean(dir)}
	for _, r := range roots {
		if filepath.Clean(r) != out[0] {
			out = append(out, r)
		}
	}
	return out
}

// ResourceRoots are the directories ResolvePath looks in, in order: the
// `resources` roots, then the config directory.
func (e *Engine) ResourceRoots() []string {
	var out []string
	for _, root := range append(append([]string{}, e.Config.Resources...), ".") {
		if !filepath.IsAbs(root) {
			root = filepath.Join(e.Config.Dir, root)
		}
		out = append(out, root)
	}
	return out
}

// Invoke runs a step by text inside a scenario, for steps that are built
// from other steps.
//
// A leading Gherkin keyword is ignored.
func (e *Engine) Invoke(sc *core.Scenario, text string, table *core.Table, doc *core.DocString) error {
	text = strings.TrimSpace(text)
	for _, kw := range []string{"Given ", "When ", "Then ", "And ", "But ", "* "} {
		if strings.HasPrefix(text, kw) {
			text = strings.TrimSpace(text[len(kw):])
			break
		}
	}
	ms := e.Registry.Match(text)
	switch len(ms) {
	case 0:
		return fmt.Errorf("undefined step %q", text)
	case 1:
	default:
		return fmt.Errorf("ambiguous step %q (%d definitions match)", text, len(ms))
	}
	args, err := e.Registry.Resolve(sc, ms[0], text, table, doc)
	if err != nil {
		return err
	}
	if ms[0].Def().Step.Run == nil {
		return fmt.Errorf("step %s has no implementation", ms[0].Def().Step.ID)
	}
	return secrets.Hide(sc, e.Registry.Run(sc, ms[0], args))
}

// SetProperties gives the steps the properties the services and hooks told
// axx (lifecycle.PropertiesEnv), as ${sys:name}: over axx.yaml's, under -D's.
func (e *Engine) SetProperties(told map[string]string) {
	e.toldMu.Lock()
	defer e.toldMu.Unlock()
	e.told = told
}

func (e *Engine) toldProperty(name string) (string, bool) {
	e.toldMu.Lock()
	defer e.toldMu.Unlock()
	v, ok := e.told[name]
	return v, ok
}

// Interpolate expands ${env:}/${sys:} references like configuration values.
func (e *Engine) Interpolate(s string) string { return e.resolver.MustExpand(s) }

// FeaturePaths resolves the feature paths to load: explicit CLI args
// (relative to the working directory) or run.paths (relative to the config
// directory, default "features").
func (e *Engine) FeaturePaths(args []string) ([]string, map[string][]int, error) {
	if len(args) > 0 {
		wd, err := os.Getwd()
		if err != nil {
			return nil, nil, err
		}
		abs := make([]string, len(args))
		for i, a := range args {
			if filepath.IsAbs(a) {
				abs[i] = a
			} else {
				abs[i] = filepath.Join(wd, a)
			}
		}
		paths, lines := feature.ParseLineSpecs(abs, e.Config.Dir)
		return paths, lines, nil
	}
	paths := e.Config.Run.Paths
	if len(paths) == 0 {
		paths = []string{"features"}
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		if filepath.IsAbs(p) {
			out[i] = p
		} else {
			out[i] = filepath.Join(e.Config.Dir, p)
		}
	}
	return out, nil, nil
}

// LoadFeatures parses features under paths (URIs relative to the config dir).
func (e *Engine) LoadFeatures(paths []string) (*feature.Set, error) {
	set, err := feature.Load(paths, e.Config.Dir, messages.UUID{}.NewId)
	var ae *axxerr.Error
	if err != nil && e.Config.File == "" && errors.As(err, &ae) && ae.Code == feature.CodeNotFound {
		// No axx.yaml: the paths are the working directory's, likely not the
		// project's.
		ae.Hint = "no axx.yaml was found here or above, up to the repository's root: run axx in the folder of your axx.yaml, or name it with --config"
	}
	return set, err
}

// Manifests returns each pack's manifest.
func (e *Engine) Manifests() map[string]core.Manifest {
	out := make(map[string]core.Manifest, len(e.Packs))
	for _, p := range e.Packs {
		out[p.Name] = p.Pack.Manifest()
	}
	return out
}

// PackNames returns registered pack names in order.
func (e *Engine) PackNames() []string {
	out := make([]string, len(e.Packs))
	for i, p := range e.Packs {
		out[i] = p.Name
	}
	return out
}

// String identifies the engine for debugging.
func (e *Engine) String() string {
	return fmt.Sprintf("engine(%d packs, %d steps)", len(e.Packs), len(e.Registry.Defs()))
}

// announcer writes packs' IDE lines, one at a time.
func announcer(w io.Writer) func(string) {
	if w == nil {
		return nil
	}
	var mu sync.Mutex
	return func(line string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintln(w, line)
	}
}

// declaredServices are axx.yaml's services, each with the folder axx runs it
// in, for the folders whose owner is a service.
func declaredServices(cfg *config.Config) []core.DeclaredService {
	out := make([]core.DeclaredService, 0, len(cfg.Services))
	for _, svc := range cfg.Services {
		dir := filepath.FromSlash(svc.Dir)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cfg.Dir, dir)
		}
		out = append(out, core.DeclaredService{Name: svc.Name, Dir: filepath.Clean(dir)})
	}
	return out
}
