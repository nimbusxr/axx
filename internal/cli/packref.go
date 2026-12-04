package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/config"
	"github.com/nimbusxr/axx/internal/engine"
	"github.com/nimbusxr/axx/internal/match"
	"github.com/nimbusxr/axx/internal/packref"
	"github.com/nimbusxr/axx/internal/packset"
	"github.com/nimbusxr/axx/internal/stepsearch"
)

// The steps of axx's packs a project does not use come from axx's reference
// of its packs (internal/packref), so an agent finds what a pack does, and
// its steps, before adding it, offline and at this axx's version.

// loadedPacks names the packs the engine loads.
func loadedPacks(e *engine.Engine) map[string]bool {
	out := map[string]bool{}
	for _, p := range e.Packs {
		out[p.Name] = true
	}
	return out
}

// otherInfos lists the steps of axx's packs the project does not use: of
// the one named, or of all of them when pack is "".
func otherInfos(e *engine.Engine, pack string) []StepInfo {
	loaded := loadedPacks(e)
	var names []string
	for _, n := range packref.Names() {
		if !loaded[n] && (pack == "" || n == pack) {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil
	}
	reg, err := packref.Registry(names...)
	if err != nil {
		return nil
	}
	var out []StepInfo
	for _, s := range stepInfosOf(reg, pack) {
		if !loaded[s.Pack] {
			out = append(out, s)
		}
	}
	return out
}

// betterElsewhere returns the steps of axx's packs the project does not use
// (others) that read like q better than any of the project's steps (mine),
// best first, and whether they leave the project's beside the point
// (stepsearch.Elsewhere): in a project without kafka, "kafka event key"
// finds kafka's steps, while "response status" in a REST project finds only
// the project's.
func betterElsewhere(mine, others []StepInfo, q string, limit int) ([]StepInfo, bool) {
	better, outclassed := stepsearch.Elsewhere(searchable(mine), searchable(others), q, limit)
	if len(better) == 0 {
		return nil, false
	}
	var keep []StepInfo
	for i, s := range others {
		if better[i] {
			keep = append(keep, s)
		}
	}
	found, _ := searchSteps(keep, q, limit)
	return found, outclassed
}

// foldedSteps are the steps as `axx steps` lists them, and counts them: each
// named-service twin folded into its step (Twin), without the leading forms.
func foldedSteps(infos []StepInfo) []StepInfo {
	ids := make([]string, len(infos))
	for i, s := range infos {
		ids[i] = s.ID
	}
	twins := stepsearch.Twins(ids)
	twinOf := make(map[string]string, len(twins))
	for twin, base := range twins {
		twinOf[base] = twin
	}
	out := make([]StepInfo, 0, len(infos))
	for _, s := range withoutLeading(infos) {
		if _, ok := twins[s.ID]; !ok {
			s.Twin = twinOf[s.ID]
			out = append(out, s)
		}
	}
	return out
}

// withoutLeading leaves out the leading forms of steps, as lists do.
func withoutLeading(infos []StepInfo) []StepInfo {
	return slices.DeleteFunc(slices.Clone(infos), func(s StepInfo) bool {
		_, leading := stepsearch.LeadingBase(s.ID)
		return leading
	})
}

// referencePack is a pack as axx's reference has it: its steps, without their
// code, which is all the commands that answer from it read.
type referencePack struct{ packref.Pack }

func (p referencePack) Manifest() core.Manifest {
	return core.Manifest{Name: p.Name, Doc: p.Doc, Requires: p.Requires, Params: p.Params, Steps: p.Steps}
}

// referenceEngine is the project's steps as axx's reference has them, for the
// commands that answer without the project's packs prepared
// (commandsFromReference). The project's own packs, which it has not got, are
// missing, and the note says so.
func (a *App) referenceEngine(cfg *config.Config) (*engine.Engine, error) {
	f, found, err := packset.Load(cfg.Dir)
	if err != nil || !found {
		return nil, a.notPrepared
	}
	entries, err := f.Entries()
	if err != nil {
		return nil, a.notPrepared
	}
	selection, custom := []packset.Entry{}, []string{}
	for _, en := range entries {
		if en.Kind == packset.Published {
			selection = append(selection, en)
		} else {
			custom = append(custom, en.Raw)
		}
	}
	compiled := map[string]core.Pack{}
	for _, p := range packref.Packs() {
		compiled[p.Name] = referencePack{p}
	}
	e, err := engine.New(engine.Options{Config: cfg, Logger: a.logger(), Selection: selection, Compiled: compiled})
	if err != nil {
		return nil, err
	}
	if a.note == "" {
		a.note = "axx could not prepare this project's packs (`axx validate` says why), so this answers from its own knowledge of the packs it publishes"
		if len(custom) > 0 {
			a.note += fmt.Sprintf("; the project's own packs (%s) are missing from it", strings.Join(custom, ", "))
		}
		fmt.Fprintf(a.Stderr, "note: %s\n", a.note)
	}
	return e, nil
}

func searchable(infos []StepInfo) []stepsearch.Step {
	docs := make([]stepsearch.Step, len(infos))
	for i, s := range infos {
		docs[i] = stepsearch.Step{ID: s.ID, Pack: s.Pack, Expr: s.Expr, Doc: s.Doc}
	}
	return docs
}

// findOther finds the step q names (its id, its expression, or a step line)
// among the steps of axx's packs the project does not use.
func findOther(e *engine.Engine, q string) (StepInfo, bool) {
	others := otherInfos(e, "")
	for _, s := range others {
		if s.ID == q || s.Expr == q || slices.Contains(s.Variants, q) {
			return s, true
		}
	}
	reg, err := packref.Registry(packNames(others)...)
	if err != nil {
		return StepInfo{}, false
	}
	line := stripKeyword(q)
	for _, text := range []string{line, line + ":"} {
		if ms := reg.Match(text); len(ms) > 0 {
			id := ms[0].Def().Step.ID
			for _, s := range others {
				if s.ID == id {
					return s, true
				}
			}
		}
	}
	return StepInfo{}, false
}

func packNames(infos []StepInfo) []string {
	var out []string
	for _, s := range infos {
		if !slices.Contains(out, s.Pack) {
			out = append(out, s.Pack)
		}
	}
	return out
}

// notInProject says how to add a pack the project does not use.
func notInProject(pack string) string {
	return fmt.Sprintf("the %s pack is not in this project: `axx pack add %s` adds it", pack, pack)
}

// renderPackMap lists axx's packs, one line each, with what they reach.
func renderPackMap(w io.Writer, used map[string]bool) {
	width := 0
	for _, p := range packset.Catalog {
		width = max(width, len(p.Name))
	}
	for _, p := range packset.Catalog {
		mark := ""
		if experimentalPack(p.Name) {
			mark = "  (experimental)"
		}
		if used[p.Name] {
			mark += "  (used)"
		}
		fmt.Fprintf(w, "  %-*s  %s%s\n", width, p.Name, p.Summary, mark)
	}
}

// PackDetail is `axx pack show`: a pack, what it reaches, its settings and
// its steps, as `axx steps` lists them (foldedSteps).
type PackDetail struct {
	Pack     string   `json:"pack"`
	Summary  string   `json:"summary"`
	Used     bool     `json:"used"`
	Requires []string `json:"requires,omitempty"`
	// Experimental is a pack that may still change, or go, in any release.
	Experimental bool       `json:"experimental,omitempty"`
	Doc          string     `json:"doc,omitempty"`
	Settings     []Setting  `json:"settings,omitempty"`
	Steps        []StepInfo `json:"steps"`
	// StepCount is the pack's number of steps (Steps may leave them out).
	StepCount int          `json:"stepCount"`
	Related   []PackSketch `json:"related,omitempty"`
	// Commands are what the pack adds to axx's command line.
	Commands []packref.CommandLine `json:"commands,omitempty"`
}

// Setting is a key of a pack's section in axx.yaml (packs.<name>).
type Setting struct {
	Key string `json:"key"`
	Doc string `json:"doc,omitempty"`
}

// PackSketch is a pack in one line.
type PackSketch struct {
	Pack    string `json:"pack"`
	Summary string `json:"summary"`
}

// settingsOf lists the top-level keys of a pack's settings schema.
func settingsOf(schema json.RawMessage) []Setting {
	var s struct {
		Properties map[string]struct {
			Description string `json:"description"`
		} `json:"properties"`
	}
	if len(schema) == 0 || json.Unmarshal(schema, &s) != nil {
		return nil
	}
	keys := make([]string, 0, len(s.Properties))
	for k := range s.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Setting, 0, len(keys))
	for _, k := range keys {
		out = append(out, Setting{Key: k, Doc: s.Properties[k].Description})
	}
	return out
}

// related lists the packs that build on name, or that it builds on.
func related(name string) []PackSketch {
	var out []PackSketch
	self, _ := packset.Lookup(name)
	for _, p := range packset.Catalog {
		if p.Name == name {
			continue
		}
		if slices.Contains(p.Requires, name) || slices.Contains(self.Requires, p.Name) {
			out = append(out, PackSketch{Pack: p.Name, Summary: p.Summary})
		}
	}
	return out
}

func renderPackDetail(w io.Writer, d PackDetail) error {
	fmt.Fprintf(w, "%s: %s\n", d.Pack, d.Summary)
	if d.Experimental {
		fmt.Fprintln(w, "Experimental: "+strings.TrimPrefix(experimentalNotice([]string{d.Pack}), "the "+d.Pack+" pack is experimental: "))
	}
	if !d.Used {
		fmt.Fprintln(w, notInProject(d.Pack))
	}
	if d.Doc != "" {
		fmt.Fprintf(w, "\n%s\n", strings.TrimSpace(d.Doc))
	}
	if len(d.Related) > 0 {
		fmt.Fprintln(w, "\nRelated packs:")
		for _, r := range d.Related {
			fmt.Fprintf(w, "  %s  %s\n", r.Pack, r.Summary)
		}
	}
	if len(d.Settings) > 0 {
		fmt.Fprintf(w, "\nSettings (packs.%s in axx.yaml):\n", d.Pack)
		for _, s := range d.Settings {
			fmt.Fprintf(w, "  %s  %s\n", s.Key, s.Doc)
		}
	}
	if len(d.Commands) > 0 {
		fmt.Fprintln(w, "\nCommands (`--help` on each says more):")
		for _, c := range d.Commands {
			fmt.Fprintf(w, "  %s  %s\n", strings.TrimSpace(c.Command+" "+c.Args), c.Short)
		}
	}
	fmt.Fprintln(w)
	switch {
	case d.StepCount == 0:
		_, err := fmt.Fprintln(w, "Steps: none of its own; its commands and the packs that build on it do the work.")
		return err
	case len(d.Steps) == 0:
		_, err := fmt.Fprintf(w, "Steps: `axx steps --pack %s` lists its %d steps.\n", d.Pack, d.StepCount)
		return err
	}
	if err := renderSteps(w, d.Steps, true); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w, "\nA step's line is usually enough to write it. `axx steps show <id>...` gives the documentation and examples of those that leave you unsure, several at once")
	return err
}

// stepInfosOf describes the steps of a registry: the pack named, or all of
// them when pack is "".
func stepInfosOf(reg *match.Registry, pack string) []StepInfo {
	variants := map[*match.Def][]string{}
	for _, v := range reg.Variants() {
		if !v.Also {
			variants[v.Def] = append(variants[v.Def], v.Expr)
		}
	}
	params := map[string]string{}
	for _, p := range reg.Params() {
		params[p.Type.Name] = p.Type.Doc
	}
	var out []StepInfo
	for _, d := range reg.Defs() {
		if pack != "" && d.Pack != pack {
			continue
		}
		s := d.Step
		info := StepInfo{
			ID: s.ID, Pack: d.Pack, Expr: s.Expr, Variants: variants[d], Keyword: s.Keyword,
			Arg: s.Arg.String(), Doc: s.Doc, Examples: s.Examples, Since: s.Since, Deprecated: s.DeprecatedBy,
		}
		if s.Table != nil {
			info.Columns, info.Rows, info.TableNote = s.Table.Columns, s.Table.Rows, s.Table.Notes()
		}
		seen := map[string]bool{}
		for _, n := range d.Names {
			if !seen[n] {
				seen[n] = true
				info.Params = append(info.Params, ParamInfo{Name: n, Doc: params[n]})
			}
		}
		out = append(out, info)
	}
	return out
}
