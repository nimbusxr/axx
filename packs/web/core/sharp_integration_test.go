//go:build integration

package webcore

import (
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	"github.com/nimbusxr/axx/packs/internal/recording"
)

// board is a page that says what it sees of its window, with small text, a
// dialog and a frame, which another process draws where the board is opened at
// /another-sites or /sandboxed.
func board(t *testing.T) string {
	t.Helper()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		page(w, "Map", `<button onclick="this.textContent='Zoomed in'">Zoom in</button>`)
	}))
	t.Cleanup(other.Close)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		frame := `src="` + other.URL + `"`
		switch r.URL.Path {
		case "/another-sites":
			frame = `src="` + strings.Replace(other.URL, "127.0.0.1", "localhost", 1) + `"`
		case "/sandboxed":
			frame += ` sandbox="allow-scripts"`
		}
		var rows strings.Builder
		for i := range 80 {
			fmt.Fprintf(&rows, `<li>Parcel PX-%d from Rotterdam to Amersfoort</li>`, 4100+i)
		}
		page(w, "Board", `<style>body{margin:0;background:#fff;color:#000;font:11px/14px sans-serif} iframe{height:60px;border:0}
@media print{h1{color:red}}</style><h1>Board</h1><button onclick="alert('Eight parcels')">Count</button><button onclick="window.open('/','','width=420,height=300')">Open a window</button>
<iframe title="Map" `+frame+`></iframe><ol>`+rows.String()+`</ol>
<script>window.seen=[];for(const e of ['resize','scroll','blur','focus','visibilitychange','pointermove'])addEventListener(e,()=>seen.push(e),true);
matchMedia('(min-resolution: 1.5dppx)').onchange=()=>seen.push('resolution')</script>`)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

// edges is how sharp a picture's text is: how much one pixel of a line differs
// from the next, at the most, on the average of the lines that have text.
func edges(img *image.RGBA) float64 {
	sum, lines := 0, 0
	for y := range img.Rect.Dy() {
		most := 0
		for x := 1; x < img.Rect.Dx(); x++ {
			i := y*img.Stride + x*4
			most = max(most, int(img.Pix[i])-int(img.Pix[i-4]), int(img.Pix[i-4])-int(img.Pix[i]))
		}
		if most > 40 {
			sum, lines = sum+most, lines+1
		}
	}
	return float64(sum) / float64(max(lines, 1))
}

// enlarged is a picture made larger, as a video larger than its page shows it.
func enlarged(img *image.RGBA, size image.Point) *image.RGBA {
	out := image.NewRGBA(image.Rectangle{Max: size})
	xdraw.CatmullRom.Scale(out, out.Rect, img, img.Rect, xdraw.Src, nil)
	return out
}

// watchedFinely has what the test does watched as a demo watches it, and gives
// what it sees: a look at the browser, and a finer one.
func watchedFinely(t *testing.T) (see func() (*image.RGBA, recording.About), finer func(sc *core.Scenario) bool) {
	t.Helper()
	type screen struct {
		look  recording.Look
		about func() recording.About
	}
	got := make(chan screen, 8)
	recording.Watch(func(*core.Scenario) bool { return true }, func(_ *core.Scenario, _ string, look recording.Look, about func() recording.About) {
		got <- screen{look, about}
	})
	recording.WatchFine(func(*core.Scenario) bool { return true })
	t.Cleanup(func() {
		recording.Watch(nil, nil)
		recording.WatchFine(nil)
		// playwright-go acknowledges the last frame once it was held back for
		// the video's pace, by then of a browser that closed, which it logs:
		// the next test's harness gives it another logger.
		time.Sleep(3 * time.Second / recording.FrameRate)
	})
	var s screen
	see = func() (*image.RGBA, recording.About) {
		t.Helper()
		if s.look == nil {
			select {
			case s = <-got:
			case <-time.After(5 * time.Second):
				t.Fatal("what watches was shown no screen")
			}
		}
		// Once the page stands still: its frames come a moment after it changed.
		time.Sleep(400 * time.Millisecond)
		return s.look(), s.about()
	}
	return see, func(sc *core.Scenario) bool {
		take := recording.Refiner(sc, "browser")
		return take != nil && take()
	}
}

// inPage is what a script says in the scenario's page.
func inPage(t *testing.T, h *cloudtest.Harness, js string) any {
	t.Helper()
	s, err := current(h.SC)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.page()
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Evaluate(js)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// eventually is whether something comes to be so, on a machine as slow as CI's.
func eventually(so func() bool) bool {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if so() {
			return true
		}
	}
	return false
}

// A demo's picture of a page that stands still is as fine as a 4K video shows
// it, and the page does not know: nothing of it moves, it gets no event, and
// what the steps do on it works as it did.
func TestAPageIsPicturedFinelyAndDoesNotKnow(t *testing.T) {
	for name, c := range map[string]struct {
		app  [][]string
		size image.Point
	}{
		"a desktop's": {[][]string{{"viewport", "1000x600"}}, image.Pt(3000, 1800)},
		"a phone's":   {[][]string{{"device", "Pixel 7"}}, image.Pt(412*2160/412, 839*2160/412)},
		"in print":    {[][]string{{"viewport", "1000x600"}, {"media", "print"}}, image.Pt(3000, 1800)},
		// Its frames are the video's though a trace takes them too.
		"traced": {[][]string{{"viewport", "1000x600"}}, image.Pt(3000, 1800)},
	} {
		t.Run(name, func(t *testing.T) {
			url := board(t)
			see, finer := watchedFinely(t)
			traces := "never"
			if name == "traced" {
				traces = "always"
			}
			h := cloudtest.NewWith(t, map[string]any{Name: &Config{Traces: traces}}, Pack())
			h.OK("the depot web app with the following properties:", append([][]string{{"url", url}}, c.app...))
			h.OK(`the "/" page is opened`)
			plain, said := see()
			if plain == nil || said.Scale > 1 {
				t.Fatalf("the page's own frame is at a scale of %v", said.Scale)
			}
			if name == "a phone's" {
				k := sharpness(plain.Bounds().Size())
				c.size = image.Pt(int(float64(plain.Bounds().Dx())*k+.5), int(float64(plain.Bounds().Dy())*k+.5))
			} else if plain.Bounds().Size() != image.Pt(1000, 600) {
				t.Errorf("the page's own frame is %v, want every pixel of its 1000 by 600", plain.Bounds().Size())
			}
			const state = `() => JSON.stringify([innerWidth, innerHeight, outerWidth, outerHeight, screen.width, screen.height, devicePixelRatio, scrollX, scrollY, screen.orientation.type, matchMedia('print').matches, document.hasFocus()])`
			before := inPage(t, h, state)
			inPage(t, h, `() => { seen.length = 0 }`)

			taken := func() bool { return finer(h.SC) }
			if !eventually(taken) {
				t.Fatal("no finer picture of the page was taken")
			}
			fine, said := see()
			if d := fine.Bounds().Size().Sub(c.size); max(d.X, -d.X, d.Y, -d.Y) > 1 || said.Scale <= 1 {
				t.Errorf("the finer picture is %v at a scale of %v, want %v", fine.Bounds().Size(), said.Scale, c.size)
			}
			if was, is := edges(enlarged(plain, fine.Bounds().Size())), edges(fine); is < was*1.3 {
				t.Errorf("the page's text is no sharper: its edges are %.0f, and %.0f in the page's own frame, enlarged", is, was)
			}
			if after := inPage(t, h, state); after != before {
				t.Errorf("the page was %v, and is %v", before, after)
			}
			if got := inPage(t, h, `() => seen.join(' ')`); got != "" {
				t.Errorf("the page saw %v", got)
			}
			// On a slow machine the browser may still draw a part of the page
			// anew, once.
			if !eventually(func() bool { return !finer(h.SC) }) {
				t.Error("another picture is taken each time of a page as it was")
			}

			// The steps go on as they did: on a frame of the page, on a page
			// scrolled down, on its dialog, in a window it opens.
			h.OK(`the "Zoom in" button is clicked`)
			h.OK(`the page shows "Zoomed in"`)
			h.OK(`the page is scrolled to the bottom`)
			see()
			if !eventually(taken) {
				t.Error("no finer picture of the page scrolled down was taken")
			}
			down, said := see()
			if said.Scale <= 1 || slices.Equal(down.Pix, fine.Pix) {
				t.Error("the finer picture is not of the page as it is scrolled")
			}
			h.OK(`the page is scrolled to the top`)
			h.OK(`the "Count" button is clicked`)
			start := time.Now()
			if finer(h.SC) || time.Since(start) > time.Second {
				t.Errorf("a finer picture was asked of a page that waits for its dialog, for %s", time.Since(start))
			}
			h.OK(`the dialog is accepted`)
			h.OK(`the "Open a window" button is clicked`)
			see()
			if !eventually(taken) {
				t.Error("no finer picture of the window the page opened was taken")
			}
			if _, said := see(); said.Scale <= 1 {
				t.Error("the window the page opened shows as its frame has it")
			}
			// The page's media stay the app's on the next page too, where the
			// window was given them before its pictures were thought of.
			s, err := current(h.SC)
			if err != nil {
				t.Fatal(err)
			}
			p, err := s.page()
			if err != nil {
				t.Fatal(err)
			}
			s.photoMu.Lock()
			s.photographers = nil
			s.photoMu.Unlock()
			if _, _, err := s.photographer(p); err != nil {
				t.Fatal(err)
			}
			h.OK(`the "/" page is opened`)
			if got, want := inPage(t, h, `() => matchMedia('print').matches`), name == "in print"; got != want {
				t.Errorf("the next page is in print: %v, want %v", got, want)
			}
			if err := h.End("passed"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A page that holds a frame another process draws is left as it is: a finer
// picture of it could lose the next click in that frame.
func TestAPageWithAFrameOfAnotherProcessIsNotPhotographed(t *testing.T) {
	url := board(t)
	see, finer := watchedFinely(t)
	h := cloudtest.NewWith(t, map[string]any{Name: &Config{Traces: "never"}}, Pack())
	h.OK("the depot web app with the following properties:", [][]string{{"url", url}, {"viewport", "1000x600"}})
	for _, path := range []string{"/another-sites", "/sandboxed"} {
		h.OK(`the "` + path + `" page is opened`)
		see()
		if finer(h.SC) {
			t.Errorf("%s: a finer picture was taken", path)
		}
		if img, said := see(); img == nil || img.Bounds().Size() != image.Pt(1000, 600) || said.Scale > 1 {
			t.Errorf("%s: the page does not show as its frame has it, at a scale of %v", path, said.Scale)
		}
		h.OK(`the "Zoom in" button is clicked`)
		h.OK(`the page shows "Zoomed in"`)
	}
	// Without the frame it is photographed again.
	inPage(t, h, `() => document.querySelector('iframe').remove()`)
	if !eventually(func() bool { return finer(h.SC) }) {
		t.Error("no finer picture of the page was taken once the frame was gone")
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// Firefox and WebKit give no finer picture of a page beside its own: their
// pages show as their frames have them.
func TestTheOtherEnginesPagesShowAsTheirFramesAre(t *testing.T) {
	for _, engine := range []string{"firefox", "webkit"} {
		t.Run(engine, func(t *testing.T) {
			url := board(t)
			see, finer := watchedFinely(t)
			h := cloudtest.NewWith(t, nil, Pack())
			h.OK("the depot web app with the following properties:", [][]string{{"url", url}, {"engine", engine}, {"viewport", "1000x600"}})
			h.OK(`the "/" page is opened`)
			see()
			if finer(h.SC) {
				t.Error("a finer picture was taken")
			}
			if img, said := see(); img == nil || said.Scale > 1 {
				t.Errorf("the page shows at a scale of %v, want its frame", said.Scale)
			}
		})
	}
}
