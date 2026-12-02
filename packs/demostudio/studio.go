// Package demostudio is the demo-studio pack: a page where a demo is watched
// from its last run and its telling is changed until it is right, each change
// written into the demo's feature file as it is made.
//
// It builds on the demo pack as any pack can: it registers a tool with it
// (demo.RegisterTool), which `axx demo --studio` runs, and has the demo's
// stage in a frame of its page (demo.Opened.Stage). The feature file is the
// one thing a studio saves that is a part of the project: what is recorded
// over a demo is kept in .axx, beside its takes, and is nobody's to commit.
package demostudio

import (
	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/demo"
)

// Name is the pack's name.
const Name = "demo-studio"

// Pack returns the demo-studio pack.
func Pack() core.Pack { return pack{} }

type pack struct{}

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name: Name, Namespace: Name, Doc: packDoc, Experimental: true,
		Requires: []string{demo.Name},
		Steps:    []core.StepDef{},
	}
}

const packDoc = `A studio for a demo: a page where you watch a demo from its last run and change how it is told, until it is right. ` + "`axx demo --studio features/hold.demo.feature`" + ` opens it.

- **What you change.** What a line says and when it shows, how long a step lasts and the pause after it, what the picture shows, where its window stands, what the camera does, and every animation of a surface, a card or the whole stage: each a block on the video's time, to drag and to time by its ends, with its options at the side and where each comes from. A library has every motion, to click onto what is picked or drag onto the timeline, and a right click has what can be done where it is. The picture follows as you change it, with no new run: the run is the last one ` + "`axx demo`" + ` made.
- **What it leaves out.** The timeline's other view is the whole run: every step, the ones the video leaves out too, with ` + "`[cut]`" + ` and ` + "`[action]`" + ` where they act, to drag from one step to another.
- **What you record.** Your voice, your face, a pen and a pointer, each a track of its own, from any moment of the video: takes to move and trim, which go with the step they start in. They are kept in .axx, never in the feature file.
- **What it writes.** Every change is a ` + "`# demo:`" + ` line of the demo's feature file, written as you make it: the file is the demo, and the studio is a faster way to write it. Whatever the studio does, a line typed by hand does too.
- **What it leaves alone.** The scenario's steps: a studio changes how a demo is told, never what is tested.`

func init() {
	demo.RegisterTool(demo.Tool{
		Name:  "studio",
		Usage: "open the demo in the studio: watch its last run, and change how it is told, each change written into the feature file",
		Run:   run,
	})
}
