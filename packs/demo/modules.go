package demo

import (
	"embed"
	"io/fs"
	"slices"
	"sort"
	"sync"
)

// A module adds to the stage: scenes that draw surfaces of its own, styles,
// and the directions its scenes act on. It is a few files of JavaScript and
// CSS that use the stage as the pack's own scenes do (axxStage.scene,
// axxStage.on; the guide "Build a demo's scenes" says what a scene is given).
// A pack that builds on this one registers its module from its init, and a
// project has its own without a pack: the scripts, styles, surfaces and
// directions of packs.demo in axx.yaml. The pack's terminal is a module like
// any other (modules/terminal).

// Module is what a pack adds to the stage.
type Module struct {
	// Name names it, and is the folder its files are served from.
	Name string
	// Surfaces are the surfaces its scenes draw: what [show ...] can name.
	Surfaces []string
	// Directions are the directions its scenes act on, by name.
	Directions []string
	// CameraMoves are the moves of the camera its scripts register
	// (axxStage.cameraMove), Animations its animations (axxStage.animation)
	// and Looks the stage's looks (axxStage.look): what [camera ...],
	// [animate ...] and [look ...] can name. Each takes every option; a pack
	// that declares its motions' options and defaults registers them
	// (RegisterMotion).
	CameraMoves, Animations, Looks []string
	// Windows are those of its surfaces that show what a step sent, read or
	// found, and so have nothing to show before a step has played: a video
	// that would open on them opens on the project's diagram, where it has
	// one, and comes to them with their step.
	Windows []string
	// Files are its files; Scripts and Styles name those the stage loads,
	// in order, after the pack's own.
	Files   fs.FS
	Scripts []string
	Styles  []string
	// Data is what the module adds to what the stage plays of a take, for its
	// scripts (the stage's data has it under modules, by the module's name):
	// nil for nothing. What a module keeps for a demo it keeps in a folder of
	// its name in the demo's folder in .axx (Playing.Dir), and the stage
	// serves that folder's files to its scripts, under kept/ and its name.
	Data func(p Playing) any
}

// Playing is a take as the stage is about to play it.
type Playing struct {
	// ProjectDir is the project's folder, and Dir the demo's folder in .axx.
	ProjectDir, Dir string
	Take            *Take
	Timeline        *Timeline
}

// with adds to what the stage plays what the modules have for it.
func (s *Staged) with(projectDir, dir string) *Staged {
	for _, m := range Modules() {
		if m.Data == nil {
			continue
		}
		if d := m.Data(Playing{ProjectDir: projectDir, Dir: dir, Take: s.Take, Timeline: s.Timeline}); d != nil {
			if s.Modules == nil {
				s.Modules = map[string]any{}
			}
			s.Modules[m.Name] = d
		}
	}
	return s
}

var (
	modulesMu sync.Mutex
	modules   = map[string]Module{}
)

// RegisterModule adds a module to the stage of every demo.
func RegisterModule(m Module) {
	modulesMu.Lock()
	modules[m.Name] = m
	modulesMu.Unlock()
}

// Modules are the registered modules, by name.
func Modules() []Module {
	modulesMu.Lock()
	defer modulesMu.Unlock()
	out := make([]Module, 0, len(modules))
	for _, m := range modules {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ownWindows are the pack's own surfaces that show what a step sent and what
// came back.
var ownWindows = []string{"sent", "seen"}

// onlyWindows reports whether every one of the surfaces shows what a step
// said (the pack's own, and the modules' Windows): a picture of nothing, where
// no step has played yet.
func onlyWindows(shows []string) bool {
	if len(shows) == 0 {
		return false
	}
	known := Modules()
	for _, s := range shows {
		is := slices.Contains(ownWindows, s)
		for _, m := range known {
			is = is || slices.Contains(m.Windows, s)
		}
		if !is {
			return false
		}
	}
	return true
}

//go:embed modules
var moduleFiles embed.FS

// The pack's own modules: a terminal, which shows a demo's steps as someone
// would type them, an editor, which shows a file a step read, a table,
// which shows the rows a step found in a database, a queue, which shows
// the records a step published to a topic or found there, logs, which shows
// the entry a step found in a log, a trace, which shows the spans of the
// scenario's trace, and an api, which shows a request and what came back as
// an API client does. They are registered as another pack's are.
func init() {
	for _, name := range []string{"terminal", "editor", "table", "queue", "logs", "trace", "api"} {
		files, _ := fs.Sub(moduleFiles, "modules/"+name)
		m := Module{
			Name: name, Surfaces: []string{name},
			Files: files, Scripts: []string{name + ".js"}, Styles: []string{name + ".css"},
		}
		// The terminal has its prompt from the start; the others show what a
		// step said.
		if name != "terminal" {
			m.Windows = []string{name}
		}
		RegisterModule(m)
	}
}
