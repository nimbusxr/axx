package desktopcore

import (
	"image"
	"math"
	"sync"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// A scenario's video is its desktop as it ran, the pointer drawn where it
// was, and beside it the scenario's steps, each as it stands (to run,
// running, passed, failed, skipped): package recording keeps it, as it keeps
// the mobile packs'. A run keeps one more, run.mp4: its kept scenarios one
// after another, each after a card with its name and how it ended.

// startRecording records the scenario's desktop from its first app's start,
// when the settings keep its video.
func startRecording(sc *core.Scenario, s *scenario) {
	cfg, err := settingsFor(sc.Suite())
	// What watches the scenario's screens (a demo) is shown the desktop
	// whatever the settings keep.
	watched := recording.Watched(sc)
	if err != nil || cfg.videos == "never" && !watched {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.desktop == nil || (s.recorder != nil || cfg.videos == "never") && (s.shown || !watched) {
		return
	}
	desk := s.desktop
	// What watches may want the screen as fine as it is: asked once, as the
	// answer is the same for the whole scenario.
	fine := watched && recording.Fine(sc)
	// The screen as a video has it, a pixel a point, or with its every pixel
	// (whole), and what the desktop said of it: where the pointer is, and
	// where the scenario's windows are, in that picture.
	see := func(whole bool) (*image.RGBA, recording.About) {
		sh, err := desk.Screen()
		if err != nil || sh.Image == nil {
			return nil, recording.About{}
		}
		f := int(math.Max(1, math.Round(sh.Scale)))
		var said recording.About
		if whole && f > 1 {
			// As it is: a display that draws at a scale has that many pixels
			// to a point, which what shows the picture is told.
			said.Scale = float64(f)
			f = 1
		}
		screen := downscale(sh.Image, float64(f))
		if sh.HasPointer {
			said.Pointer = &image.Point{X: sh.Pointer.X / f, Y: sh.Pointer.Y / f}
		}
		for _, w := range sh.Windows {
			if r := image.Rect(w.Min.X/f, w.Min.Y/f, w.Max.X/f, w.Max.Y/f).Intersect(screen.Bounds()); !r.Empty() {
				said.Screens = append(said.Screens, r)
			}
		}
		return screen, said
	}
	look := func() *image.RGBA {
		screen, said := see(false)
		if screen != nil && said.Pointer != nil {
			video.DrawPointer(screen, *said.Pointer, 1)
		}
		return screen
	}
	if s.recorder == nil && cfg.videos != "never" {
		s.recorder = recording.Record(sc, look, video.ScreenQuality)
	}
	if watched && !s.shown {
		s.shown = true
		// What watches is shown the screen without the pointer, and told
		// where it is and where the scenario's windows are, as of the same
		// look: it frames the windows and draws the pointer itself.
		var mu sync.Mutex
		var last recording.About
		recording.ScreenOf(sc, "desktop", func() *image.RGBA {
			screen, said := see(fine)
			if screen != nil {
				mu.Lock()
				last = said
				mu.Unlock()
			}
			return screen
		}, func() recording.About {
			mu.Lock()
			defer mu.Unlock()
			return last
		})
	}
}

// finishVideo keeps the scenario's video when the settings say, and adds it
// to the run's.
func finishVideo(sc *core.Scenario, s *scenario, cfg *settings, failed bool) {
	r := s.recorder
	if r == nil {
		return
	}
	s.recorder = nil
	recording.Keep(sc, "desktop", r, cfg.videos, failed)
}
