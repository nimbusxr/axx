package demo

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"sort"
	"sync"

	"github.com/nimbusxr/axx/core"
)

// A tool is something done with a demo in place of making its video: a pack
// that builds on this one adds its own (the studio, which shows a demo and
// changes its cues), as the pack has its own show before an audience. Its
// name is the flag of `axx demo` that runs it, and it is given the demo,
// opened: its file, its script, its settings and what the stage needs.

// Tool is a tool of a pack's.
type Tool struct {
	// Name is the flag that runs it, without its dashes: "studio" for
	// `axx demo --studio hold.demo.feature`.
	Name string
	// Usage says what it does, in a line, for the command's help.
	Usage string
	// Run runs it on a demo.
	Run func(call *core.CommandCall, demo *Opened) error
}

var (
	toolsMu sync.Mutex
	tools   = map[string]Tool{}
)

// RegisterTool adds a tool to `axx demo`. A pack registers its tool from its
// init.
func RegisterTool(t Tool) {
	toolsMu.Lock()
	tools[t.Name] = t
	toolsMu.Unlock()
}

// Tools are the registered tools, by name.
func Tools() []Tool {
	toolsMu.Lock()
	defer toolsMu.Unlock()
	out := make([]Tool, 0, len(tools))
	for _, t := range tools {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Opened is a demo as a tool works on it.
type Opened struct {
	// ProjectDir is the project's folder, File the demo's feature file, URI
	// the file as the project names it (its path from the project's folder,
	// with slashes), and Dir the folder its takes and videos are in.
	ProjectDir, File, URI, Dir string
	// Settings are the project's (packs.demo).
	Settings Settings
	// Script is the file's cues, as it was last read: with what is wrong in
	// them (Problems), which a tool says and the video's command refuses.
	Script *Script
	// Diagrams are the project's diagrams.
	Diagrams []Diagram
}

// Reread reads the demo's file again, after it changed: its script is what
// the file says now.
func (o *Opened) Reread() error {
	src, err := os.ReadFile(o.File)
	if err != nil {
		return fmt.Errorf("cannot read the demo's feature file: %w", err)
	}
	script, err := o.Read(src)
	if err != nil {
		return err
	}
	o.Script = script
	return nil
}

// Read reads src as the demo's file: the script it would be, with what is
// wrong in its cues. A tool that changes the file reads its change with it
// before it writes.
func (o *Opened) Read(src []byte) (*Script, error) {
	return ParseScript(o.URI, src, o.Settings.known())
}

// Takes are the demo's last takes that passed, one for each scenario or row
// that ran, in the file's order: what `axx demo` kept of its last run.
func (o *Opened) Takes() []*Take { return lastTakes(o.Dir) }

// Cut is a take as the video shows it with the script as it stands: what the
// stage plays. row is which row of a Scenario Outline the take is, from 0.
func (o *Opened) Cut(take *Take, row int) *Staged {
	pace := o.Settings.pace()
	pace.Row = row
	return (&Staged{Take: take, Timeline: CutWith(take, o.Script, pace, o.Settings.style()), Theme: o.Settings.Theme, Diagrams: o.Diagrams}).with(o.ProjectDir, o.Dir)
}

// Uncut is the take as the video would show it if it left out no step: the
// script with its calls ([cut], [action]) taken out. A tool lays the whole
// run out by it, the steps the video leaves out where they would be.
func (o *Opened) Uncut(take *Take, row int) *Timeline {
	pace := o.Settings.pace()
	pace.Row = row
	all := *o.Script
	all.Cues = make([]Cue, len(o.Script.Cues))
	for i, c := range o.Script.Cues {
		c.Directions = slices.DeleteFunc(slices.Clone(c.Directions), func(d Direction) bool { return d.Name == "cut" || d.Name == "action" })
		all.Cues[i] = c
	}
	return CutWith(take, &all, pace, o.Settings.style())
}

// ReadingTime is how long a subtitle of some words stays at the least, at
// the project's pace: the time it takes to read.
func (o *Opened) ReadingTime(text string) float64 { return readingTime(text, o.Settings.pace()) }

// Stage serves the stage: its page and its files, and what it plays, which
// is what staged gives each time the page asks. A tool has it in a frame of
// its own page, with ?embed, and tells it what to show (stage/play.js says
// how).
func (o *Opened) Stage(staged func() *Staged) http.Handler {
	mux, _ := stageMux(o.ProjectDir, o.Settings, staged, nil)
	return mux
}

// OpenBrowser opens an address in the person's browser.
func OpenBrowser(ctx context.Context, url string) { openBrowser(ctx, url) }

// open opens a demo for a tool: what the video's command has read of it, and
// what the stage needs from this machine.
func open(call *core.CommandCall, st Settings, abs, uri string, script *Script) (*Opened, error) {
	o := &Opened{ProjectDir: call.ProjectDir, File: abs, URI: uri, Dir: takeDir(call.ProjectDir, uri), Settings: st, Script: script}
	var err error
	if o.Diagrams, err = diagramsOf(call.ProjectDir, st); err != nil {
		return nil, err
	}
	if len(o.Diagrams) > 0 {
		if o.Settings.mermaid, err = mermaidFile(call.Context, func() {
			fmt.Fprintf(call.Stderr, "axx: downloading Mermaid %s, once: it reads the project's diagrams\n", mermaidVersion)
		}); err != nil {
			return nil, err
		}
	}
	// The hand that works a phone, where a video made here has brought it.
	o.Settings.hand = handCached()
	o.Settings.footage = o.Dir
	return o, nil
}

// Names are what a cue of this demo can name: the pack's own, the modules'
// and the project's. A tool offers them as choices.
type Names struct {
	Surfaces []string `json:"surfaces"`
	Diagrams []string `json:"diagrams"`
	Framings []string `json:"framings"`
	Looks    []string `json:"looks"`
	Windows  []string `json:"windows"`
	// Eases are how a motion gets where it goes, Sides the ways it goes, and
	// Targets what the camera can look at beside the surfaces.
	Eases   []string `json:"eases"`
	Sides   []string `json:"sides"`
	Targets []string `json:"targets"`
	// Motions are what the camera, a surface and a transition can do, by
	// who, each with the options it takes and their defaults: the pack's,
	// the modules' and the project's. Defaults are the project's own
	// defaults (packs.demo.defaults), which a tool says are the project's.
	Motions  map[string][]Motion `json:"motions"`
	Defaults Defaults            `json:"defaults,omitempty"`
}

// Names are what a cue of the demo can name.
func (o *Opened) Names() Names {
	k := o.Settings.known()
	n := Names{
		Surfaces: append(slices.Clone(Surfaces), k.Surfaces...), Diagrams: append([]string{}, k.Diagrams...), Framings: slices.Clone(Framings),
		Looks: append(slices.Clone(Looks), k.Looks...), Windows: slices.Clone(Windows),
		Eases: slices.Clone(Eases), Sides: slices.Clone(Sides), Targets: slices.Clone(Targets),
		Motions: map[string][]Motion{}, Defaults: o.Settings.Defaults,
	}
	own := k.own()
	for _, who := range []string{WhoCamera, WhoAnimate} {
		for _, name := range motionNames(who, own[who]) {
			m, _ := motionNamed(who, name, own[who])
			n.Motions[who] = append(n.Motions[who], m)
		}
	}
	return n
}

// StepLines are the lines the take's steps are on in the demo's file as it
// is now, in the take's order: a take is older than the file's last change.
func (o *Opened) StepLines(take *Take, row int) []int {
	if lines, _, ok := o.Script.Placed(take, row); ok {
		return lines
	}
	lines := make([]int, len(take.Steps))
	for i, st := range take.Steps {
		lines[i] = st.Line
	}
	return lines
}
