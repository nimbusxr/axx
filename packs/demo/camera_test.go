package demo

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
)

// A step on a screen that has no picture yet waits for its first one: a
// browser the step opened sends its first frame a second later, and the
// steps after it would otherwise have none of their own. A screen of another
// surface with no picture yet is not waited for.
func TestASettleWaitsForTheFirstPicture(t *testing.T) {
	browser, phone := &camera{surface: "browser"}, &camera{surface: "phone"}
	go func() {
		time.Sleep(700 * time.Millisecond)
		browser.mu.Lock()
		browser.changed = time.Now()
		browser.mu.Unlock()
	}()
	start := time.Now()
	settle([]*camera{browser, phone}, "browser")
	if waited := time.Since(start); waited < 700*time.Millisecond || waited > 2*time.Second {
		t.Errorf("waited %s for the browser's first picture, which came after 700ms", waited)
	}
	start = time.Now()
	settle([]*camera{phone}, "browser")
	if waited := time.Since(start); waited > time.Second {
		t.Errorf("waited %s for a phone that has no picture, on a step in the browser", waited)
	}
}

// A screen that can take a finer picture of what stands on it has it in the
// place of the coarser one, from the moment that one was taken: the video
// never sees the screen grow sharp, nor takes that for a change of it.
func TestAFinerPictureTakesThePlaceOfTheLastOne(t *testing.T) {
	sc := core.NewScenario(t.Context(), core.ScenarioInfo{Line: 3}, core.NewSuite(core.SuiteOptions{}), nil)
	paint := func(w, h int, c color.Color) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		return img
	}
	shown, scale, presses := paint(100, 50, color.White), 0.0, 0
	var next *image.RGBA
	recording.Refinable(sc, "browser", func() bool {
		if next == nil {
			return false
		}
		shown, scale, next = next, 3, nil
		return true
	})
	dir := t.TempDir()
	c := &camera{surface: "browser", sc: sc, dir: dir, stamp: "1", look: func() *image.RGBA { return shown }, about: func() recording.About {
		at := image.Pt(shown.Rect.Dx()/2, shown.Rect.Dy()/5)
		return recording.About{Scale: scale, Pointer: &at, Presses: presses, Screens: []image.Rectangle{shown.Rect}}
	}}
	c.shoot()
	shown = paint(100, 50, color.Black)
	c.shoot()
	// The pointer pressed on the same picture: a shot of the same file.
	presses = 1
	c.shoot()
	before, changed := slices.Clone(c.sofar()), c.lastChange()
	if len(before) != 3 || before[1].File != before[2].File {
		t.Fatalf("the shots: %+v", before)
	}

	c.refine()
	if got := c.sofar(); !slices.EqualFunc(got, before, func(a, b Shot) bool { return a.File == b.File && a.At == b.At }) {
		t.Errorf("a screen that takes no finer picture changed its shots: %+v", got)
	}

	next = paint(300, 150, color.Black)
	c.refine()
	got := c.sofar()
	if len(got) != 3 || got[0].File != before[0].File || got[0].Scale != 0 {
		t.Fatalf("the shots: %+v", got)
	}
	for i, s := range got[1:] {
		was := before[i+1]
		if s.File == was.File || s.File != got[2].File || s.At != was.At || s.Presses != was.Presses {
			t.Errorf("shot %d is %+v, was %+v: want the finer picture at the same moment", i+1, s, was)
		}
		if s.Scale != 3 || !slices.Equal(s.Pointer, []int{150, 30}) || !slices.Equal(s.Screens, [][4]int{{0, 0, 300, 150}}) {
			t.Errorf("shot %d says %+v, want its pointer and its screen where they are in the finer picture", i+1, s)
		}
	}
	if !c.lastChange().Equal(changed) {
		t.Error("the finer picture counts as a change of the screen, which a step would wait for")
	}
	f, err := os.Open(filepath.Join(dir, filepath.FromSlash(got[2].File)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if size, err := jpeg.DecodeConfig(f); err != nil || size.Width != 300 {
		t.Errorf("the finer picture's file is %d pixels wide: %v", size.Width, err)
	}
	// An audience's page may still be loading the one before.
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(before[2].File))); err != nil {
		t.Errorf("the coarser picture's file is gone: %v", err)
	}
	// The next look finds the screen as it is.
	c.shoot()
	if len(c.sofar()) != 3 {
		t.Error("the finer picture was taken for another change of the screen")
	}
}
