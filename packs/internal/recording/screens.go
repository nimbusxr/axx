package recording

import (
	"image"
	"net/url"
	"strings"
	"sync"

	"github.com/nimbusxr/axx/core"
)

// A scenario's screen is also for what shows the run to people in a picture
// of its own: the demo pack films a stage, and a browser or a phone is a part
// of its picture. Such a pack watches the screens (Watch); a pack that has a
// screen says so (Screen) whenever one is watched (Watched), whatever its own
// videos setting says. The screens are named by what they are: "browser",
// "phone", "tablet", "foldable" (a phone that folds), "desktop".

// About is what a screen says of itself beside its picture, for what frames
// the picture as the thing it is of: a browser's window, a phone.
type About struct {
	// Title and Address are a page's, as a browser shows them on its tab
	// and in its address bar (Address: see AddressOf).
	Title, Address string
	// Screens are where each screen is in the picture, which may have a
	// ground round it and several of them side by side (a phone each).
	// None is one screen, the whole picture.
	Screens []image.Rectangle
	// Pointer is where the pointer is in the picture, where the screen has
	// one and gives its picture without it: what shows the picture draws
	// the pointer itself, and moves it as it likes. Presses is how many
	// times it has pressed until now.
	Pointer *image.Point
	Presses int
	// Scale is how many of the picture's pixels a point of the screen is,
	// where that is more than one: a picture as fine as its screen (Fine)
	// of a display that draws at a scale.
	Scale float64
	// Folds is how each of Screens' devices is folded, where one is a
	// folding phone: "closed" (its outer screen shows), "half" (partly open)
	// or "open" (unfolded flat), and "" for a device that does not fold.
	// None where none folds.
	Folds []string
	// Sizes is how large each of Screens' devices' screen is, as it shows
	// now: its width and its height, in metres, as its device gives its
	// pixels and how many of them make an inch. Zero for one whose device
	// does not say; none where none says.
	Sizes [][2]float64
	// Corners is how round the corners of each of Screens' devices' screen
	// are as it shows now, their radii in metres (upper left, upper right,
	// lower right, lower left, as the device stands upright), where the
	// device says: none where none says.
	Corners [][4]float64
}

// AddressOf is a page's address as a browser's address bar shows it to
// people: its host and its path, without the scheme, and without what
// follows a "?" or a "#", which is where an address carries what is not for
// showing.
func AddressOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Host + strings.TrimSuffix(u.EscapedPath(), "/")
}

var watching struct {
	sync.Mutex
	wants  func(sc *core.Scenario) bool
	fine   func(sc *core.Scenario) bool
	screen func(sc *core.Scenario, surface string, look Look, about func() About)
}

// Watch has screen told of every screen of the scenarios wants says yes to:
// what sees it, and, where the screen says anything of itself, what says it
// (nil where it does not). There is one watcher: the last one set. Nil for
// both stops it.
func Watch(wants func(sc *core.Scenario) bool, screen func(sc *core.Scenario, surface string, look Look, about func() About)) {
	watching.Lock()
	watching.wants, watching.screen = wants, screen
	watching.Unlock()
}

// WatchFine says which of the watched scenarios' screens are wanted as fine
// as they are: nil is none of them.
func WatchFine(fine func(sc *core.Scenario) bool) {
	watching.Lock()
	watching.fine = fine
	watching.Unlock()
}

// Fine reports whether what watches the scenario's screens wants them as
// fine as they are, rather than at the size and the weight a scenario's own
// video has: a pack then gives its screen's every pixel, at the device's or
// the browser's cost.
func Fine(sc *core.Scenario) bool {
	watching.Lock()
	wants, fine := watching.wants, watching.fine
	watching.Unlock()
	return wants != nil && fine != nil && wants(sc) && fine(sc)
}

// Watched reports whether the scenario's screens are watched: a pack then
// has its screen ready, as for a video.
func Watched(sc *core.Scenario) bool {
	watching.Lock()
	wants := watching.wants
	watching.Unlock()
	return wants != nil && wants(sc)
}

// acted is the screen the step running said it acts on, for a scenario that
// has several screens a step can be on (a phone and a tablet).
var acted = core.NewStateKey("recording/acted", func(*core.Scenario) *actedOn { return &actedOn{} }, nil)

type actedOn struct {
	sync.Mutex
	surface string
}

// Acted says the step running acts on the scenario's screen of that kind
// ("phone", "tablet", "foldable"): what watches the screens shows the step on
// it. It keeps nothing for a scenario nobody watches.
func Acted(sc *core.Scenario, surface string) {
	if !Watched(sc) {
		return
	}
	a := acted.Of(sc)
	a.Lock()
	a.surface = surface
	a.Unlock()
}

// ActedOn is the screen the step running said it acts on, or "" where it said
// none, and forgets it: each step says its own.
func ActedOn(sc *core.Scenario) string {
	a, ok := acted.Peek(sc)
	if !ok {
		return ""
	}
	a.Lock()
	defer a.Unlock()
	s := a.surface
	a.surface = ""
	return s
}

// Screen says the scenario has a screen of that kind, which look sees. It
// does nothing for a scenario nobody watches.
func Screen(sc *core.Scenario, surface string, look Look) { ScreenOf(sc, surface, look, nil) }

// ScreenOf is Screen for a screen that says something of itself: about is
// asked as often as look.
func ScreenOf(sc *core.Scenario, surface string, look Look, about func() About) {
	watching.Lock()
	wants, screen := watching.wants, watching.screen
	watching.Unlock()
	if wants != nil && screen != nil && wants(sc) {
		screen(sc, surface, look, about)
	}
}

// finer is what has each of a scenario's screens that can give a finer
// picture of itself, by the screen's kind.
var finer = core.NewStateKey("recording/finer", func(*core.Scenario) *finerScreens {
	return &finerScreens{by: map[string]func() bool{}}
}, nil)

type finerScreens struct {
	sync.Mutex
	by map[string]func() bool
}

// Refinable says the scenario's screen of that kind sends its pictures
// coarser than it can give one that is asked for: refine has it take one, of
// what it shows now, and reports whether look's picture is a finer one of the
// same after it than before.
func Refinable(sc *core.Scenario, surface string, refine func() bool) {
	f := finer.Of(sc)
	f.Lock()
	f.by[surface] = refine
	f.Unlock()
}

// Refiner is what has the scenario's screen of that kind take a finer picture
// of what it shows now (Refinable), or nil where it takes none. What calls it
// does so between steps, once the screen stands still: never while a step
// acts on it.
func Refiner(sc *core.Scenario, surface string) func() bool {
	f, ok := finer.Peek(sc)
	if !ok {
		return nil
	}
	f.Lock()
	defer f.Unlock()
	return f.by[surface]
}
