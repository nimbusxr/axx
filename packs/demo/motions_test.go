// SPDX-License-Identifier: Apache-2.0
package demo

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDeviceMotions films the devices turning on their side and back, and
// the folding phones folding shut, partly open and unfolded, each tapped
// while it is still, into the folder
// AXX_DEMO_MOTIONS names: a video of each, and stills in the middle of each
// motion, for a person to look at. AXX_DEMO_MOTIONS_SIZE is the video's size
// (1920x1080). It needs a browser, so it runs only when asked.
func TestDeviceMotions(t *testing.T) {
	dir := os.Getenv("AXX_DEMO_MOTIONS")
	if dir == "" {
		t.Skip("AXX_DEMO_MOTIONS names no folder")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	size := os.Getenv("AXX_DEMO_MOTIONS_SIZE")
	if size == "" {
		size = "1920x1080"
	}
	// Each device's poses, one every few seconds: its screen's picture's
	// size, how it is folded, and how many of its pixels make an inch, as
	// its device says (Xcode's for the iPhones and the iPad).
	type pose struct {
		w, h int
		fold string
		ppi  float64
	}
	const hold = 2.5
	for _, d := range []struct {
		name, surface string
		poses         []pose
	}{
		// An iPhone 16's screen, and an iPad (A16)'s.
		{"phone", "phone", []pose{{1179, 2556, "", 460}, {2556, 1179, "", 460}, {1179, 2556, "", 460}}},
		{"tablet", "tablet", []pose{{1640, 2360, "", 264}, {2360, 1640, "", 264}, {1640, 2360, "", 264}}},
		// A wide folding phone (the iPhone Duo's screens): shut, its outer
		// screen upright; unfolded, its inner screen wider than it is tall.
		{"wide-fold", "foldable", []pose{{1398, 2034, "closed", 460}, {2853, 2007, "open", 460}, {2853, 2007, "half", 460}, {2853, 2007, "open", 460}, {1398, 2034, "closed", 460}}},
		// A tall folding phone (the Pixel 9 Pro Fold's): unfolded nearly
		// square; shut on its side, and upright again.
		{"tall-fold", "foldable", []pose{{1080, 2424, "closed", 422}, {2076, 2152, "open", 373}, {1080, 2424, "closed", 422}, {2424, 1080, "closed", 422}, {1080, 2424, "closed", 422}}},
	} {
		t.Run(d.name, func(t *testing.T) {
			footage := t.TempDir()
			take := &Take{Version: TakeVersion, Feature: "features/motions.demo.feature", Scenario: d.name, Line: 3, Passed: true, Peers: []Peer{}}
			tl := &Timeline{Look: LookSet, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
			end := hold * float64(len(d.poses))
			take.Steps = []TakeStep{{Keyword: "When", Text: "the " + d.name + " turns and folds in the courier app", Line: 4, Pack: "mobile-ios", Status: "passed", Start: 0, End: end, Surface: d.surface}}
			for i, p := range d.poses {
				picture := drawnScreenOf(t, t.TempDir(), fmt.Sprintf("%s-%d", d.name, i), p.w, p.h)
				data, err := os.ReadFile(picture)
				if err != nil {
					t.Fatal(err)
				}
				file := fmt.Sprintf("%s-%02d.jpg", d.surface, i)
				if err := os.WriteFile(filepath.Join(footage, file), data, 0o644); err != nil {
					t.Fatal(err)
				}
				var folds []string
				if p.fold != "" {
					folds = []string{p.fold}
				}
				// Each pose is tapped while the device is still, a third of the way
				// across its screen and a quarter down: the hand is on each.
				at := hold * float64(i)
				screen := [][4]int{{0, 0, p.w, p.h}}
				sizes := [][2]float64{{float64(p.w) / p.ppi * 0.0254, float64(p.h) / p.ppi * 0.0254}}
				take.Footage = append(take.Footage,
					Shot{Surface: d.surface, File: file, At: at, Screens: screen, Folds: folds, Sizes: sizes},
					Shot{Surface: d.surface, File: file, At: at + hold/2, Screens: screen, Folds: folds, Sizes: sizes, Pointer: []int{p.w / 3, p.h / 4}, Presses: i + 1})
				label := fmt.Sprintf("%d by %d", p.w, p.h)
				if p.fold != "" {
					label += ", " + p.fold
				}
				tl.Subtitles = append(tl.Subtitles, Subtitle{Start: at, End: at + hold, Text: d.name + ": " + label})
			}
			tl.Segments = []Segment{{Kind: "step", Step: 0, From: 0, To: end, Start: 0, End: end, Show: []string{d.surface}}}
			tl.Duration = end
			st := Settings{Theme: Theme{Caller: "shop"}, footage: footage, Size: size, hand: handCached()}
			staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
			ctx := context.Background()
			if err := Film(ctx, t.TempDir(), st, staged, filepath.Join(dir, d.name+".mp4"), nil); err != nil {
				t.Fatal(err)
			}
			studio, err := openStudio(ctx, t.TempDir(), st, staged)
			if err != nil {
				t.Fatal(err)
			}
			defer studio.close()
			// Each change, a quarter, half and three quarters through.
			for i := 1; i < len(d.poses); i++ {
				for _, along := range []float64{-0.25, 0, 0.25} {
					at := hold*float64(i) + along*0.5
					if _, err := studio.seek(time.Duration(at * float64(time.Second))); err != nil {
						t.Fatal(err)
					}
					img, err := studio.shot()
					if err != nil {
						t.Fatal(err)
					}
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d-%+.2f.png", d.name, i, along)))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, img); err != nil {
						t.Fatal(err)
					}
					_ = f.Close()
				}
			}
		})
	}
}
