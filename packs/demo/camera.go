package demo

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
)

// A camera videos one screen of a scenario for its take: it looks at the
// screen as a video of it would, and keeps a picture each time the screen
// changed, with when. The stage shows the picture of the moment it plays.

// footageRate is how often a camera looks at its screen, a second.
const footageRate = 20

type camera struct {
	sc      *core.Scenario
	dir     string
	stamp   string
	surface string
	look    recording.Look
	// about is what the screen says of itself, where it does: nil otherwise.
	about func() recording.About
	halt  chan struct{}
	done  chan struct{}
	shots []Shot
	last  uint64
	// looking is held for each look at the screen: the camera's own, and
	// refine's.
	looking sync.Mutex

	mu sync.Mutex
	// changed is when the screen was last seen to change.
	changed time.Time
	// wide is how wide the last picture is.
	wide int
}

// pictures is what the cameras tell one picture from the next by, many times a
// second: a quick hash, as a 4K picture is 33 MB.
var pictures = maphash.MakeSeed()

// lastChange is when the camera last saw its screen change.
func (c *camera) lastChange() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed
}

// settle waits until the screens the cameras video show what the step that
// just ran did: for a change, when one comes, and then until they are still.
// A step's own time is over by then; the wait is the video's, so that each
// step has its picture, whatever the speed of the run. A screen of the step's
// surface that has no picture yet (a browser the step opened, whose first
// frame comes a second later) is waited for: the steps after it would
// otherwise have none of their own, and show a picture of later.
func settle(cams []*camera, surface string) {
	const (
		forChange = 350 * time.Millisecond
		still     = 180 * time.Millisecond
		most      = 2500 * time.Millisecond
	)
	start := time.Now()
	for {
		var last time.Time
		blank := false
		for _, c := range cams {
			at := c.lastChange()
			if at.After(last) {
				last = at
			}
			if at.IsZero() && c.surface == surface {
				blank = true
			}
		}
		now := time.Now()
		switch {
		case now.Sub(start) >= most:
			return
		case blank:
		case last.After(start) && now.Sub(last) >= still:
			return
		case !last.After(start) && now.Sub(start) >= forChange:
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// refine has the screens the cameras video taken finer, where they can be.
func refine(cams []*camera) {
	for _, c := range cams {
		c.refine()
	}
}

// settled keeps, for each scenario that is recorded, when the camera's wait
// after each of its steps was over, by the step's line; began, when a step
// of a show went on, once the presenter said so.
var settled = struct {
	mu    sync.Mutex
	at    map[*core.Scenario]map[int]float64
	began map[*core.Scenario]map[int]float64
	// acted is the screen each step said it acted on (recording.Acted).
	acted map[*core.Scenario]map[int]string
}{at: map[*core.Scenario]map[int]float64{}, began: map[*core.Scenario]map[int]float64{}, acted: map[*core.Scenario]map[int]string{}}

// actedNow keeps the screen the step running said it acted on.
func actedNow(sc *core.Scenario, line int, surface string) {
	if surface == "" {
		return
	}
	settled.mu.Lock()
	defer settled.mu.Unlock()
	if settled.acted[sc] == nil {
		settled.acted[sc] = map[int]string{}
	}
	settled.acted[sc][line] = surface
}

// actedAt is the screen a step said it acted on, or "".
func actedAt(sc *core.Scenario, line int) string {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	return settled.acted[sc][line]
}

// beganNow notes that the running step goes on now: the time it waited for
// the presenter is over.
func beganNow(sc *core.Scenario, line int) {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	if settled.began[sc] == nil {
		settled.began[sc] = map[int]float64{}
	}
	settled.began[sc][line] = time.Since(sc.Started()).Seconds()
}

// beganAt is when a step of a show went on, or 0.
func beganAt(sc *core.Scenario, line int) float64 {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	return settled.began[sc][line]
}

// settledNow notes that the camera has the picture of what the running step
// did.
func settledNow(sc *core.Scenario, line int) {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	if settled.at[sc] == nil {
		settled.at[sc] = map[int]float64{}
	}
	settled.at[sc][line] = time.Since(sc.Started()).Seconds()
}

// settledAt is when the camera had the picture of what a step did, or 0.
func settledAt(sc *core.Scenario, line int) float64 {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	return settled.at[sc][line]
}

// forget drops what was kept of a scenario that is over.
func forget(sc *core.Scenario) {
	settled.mu.Lock()
	defer settled.mu.Unlock()
	delete(settled.at, sc)
	delete(settled.began, sc)
	delete(settled.acted, sc)
}

// video starts a camera on a scenario's screen. Its pictures go into the
// demo's folder, beside the take.
func film(sc *core.Scenario, dir, stamp, surface string, look recording.Look, about func() recording.About) *camera {
	c := &camera{sc: sc, dir: dir, stamp: stamp, surface: surface, look: look, about: about, halt: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(c.done)
		t := time.NewTicker(time.Second / footageRate)
		defer t.Stop()
		for {
			c.shoot()
			select {
			case <-c.halt:
				c.shoot()
				return
			case <-t.C:
			}
		}
	}()
	return c
}

// shoot keeps the screen's picture when it changed.
func (c *camera) shoot() {
	c.looking.Lock()
	defer c.looking.Unlock()
	c.see()
}

// see is shoot's look at the screen. The caller holds looking.
func (c *camera) see() {
	img := c.look()
	if img == nil {
		return
	}
	shot := c.shotOf()
	sum := maphash.Bytes(pictures, img.Pix)
	if sum == c.last {
		// The same picture, of a screen that says something else of itself by
		// now (a page's title, come after its first picture): the picture
		// again, with that.
		if before := c.sofar(); len(before) > 0 && !before[len(before)-1].saysAs(shot) {
			shot.File, shot.At = before[len(before)-1].File, time.Since(c.sc.Started()).Seconds()
			c.mu.Lock()
			c.shots = append(c.shots, shot)
			c.mu.Unlock()
		}
		return
	}
	c.last, c.wide = sum, img.Bounds().Dx()
	c.mu.Lock()
	c.changed = time.Now()
	c.mu.Unlock()
	file, err := c.keep(img, fmt.Sprintf("%s-%05d.jpg", c.surface, len(c.sofar())))
	if err != nil {
		return
	}
	shot.File, shot.At = file, time.Since(c.sc.Started()).Seconds()
	c.mu.Lock()
	c.shots = append(c.shots, shot)
	c.mu.Unlock()
}

// shotOf is a shot of the screen as it was last looked at, with what it says
// of itself.
func (c *camera) shotOf() Shot {
	shot := Shot{Surface: c.surface}
	if c.about == nil {
		return shot
	}
	said := c.about()
	shot.Title, shot.Address, shot.Scale, shot.Folds, shot.Sizes, shot.Corners = said.Title, said.Address, said.Scale, said.Folds, said.Sizes, said.Corners
	for _, r := range said.Screens {
		shot.Screens = append(shot.Screens, [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()})
	}
	if said.Pointer != nil {
		shot.Pointer, shot.Presses = []int{said.Pointer.X, said.Pointer.Y}, said.Presses
	}
	return shot
}

// keep writes a picture into the run's folder, and says which file of the
// demo's it is.
func (c *camera) keep(img image.Image, name string) (string, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		return "", err
	}
	name = filepath.Join(fmt.Sprintf("footage-%d-%s", c.sc.Line, c.stamp), name)
	path := filepath.Join(c.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return filepath.ToSlash(name), os.WriteFile(path, buf.Bytes(), 0o644)
}

// refine has the screen take a finer picture of what it shows, where it can,
// and puts it in the place of the last one: the video shows what stood on the
// screen as fine from the moment it stood there, and never sees it grow
// sharp. It is called between steps, once the screens stand still.
func (c *camera) refine() {
	take := recording.Refiner(c.sc, c.surface)
	if take == nil {
		return
	}
	c.looking.Lock()
	defer c.looking.Unlock()
	c.see()
	if !take() {
		return
	}
	img := c.look()
	before := c.sofar()
	if img == nil || len(before) == 0 {
		return
	}
	sum := maphash.Bytes(pictures, img.Pix)
	if sum == c.last {
		return
	}
	// The picture before it may be on its way to an audience's page: it stays
	// in its file.
	file, err := c.keep(img, fmt.Sprintf("%s-%05d-fine.jpg", c.surface, len(before)))
	if err != nil {
		return
	}
	now, k := c.shotOf(), float64(img.Bounds().Dx())/float64(c.wide)
	c.mu.Lock()
	defer c.mu.Unlock()
	last := len(c.shots) - 1
	was := c.shots[last]
	for i := last - 1; i >= 0 && c.shots[i].File == was.File; i-- {
		c.shots[i] = c.shots[i].finer(file, k, now.Scale)
	}
	now.File, now.At = file, was.At
	c.shots[last] = now
	c.last, c.wide = sum, img.Bounds().Dx()
}

// sofar are the pictures the camera has taken until now.
func (c *camera) sofar() []Shot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Shot(nil), c.shots...)
}

// stop ends the recording and returns the pictures.
func (c *camera) stop() []Shot {
	close(c.halt)
	<-c.done
	return c.sofar()
}
