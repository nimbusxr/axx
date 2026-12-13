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

// TestDeviceSheet writes stills of the phone's scene with the screens of
// several devices, upright and on their side, into the folder
// AXX_DEMO_DEVICES names: for a person to look at. The screens' pictures
// are those AXX_DEMO_DEVICES_FOOTAGE has (each device's name, .jpg), or
// drawn ones. AXX_DEMO_DEVICES_LABEL comes before each still's label. It
// needs a browser, so it runs only when asked.
func TestDeviceSheet(t *testing.T) {
	dir, footageDir := os.Getenv("AXX_DEMO_DEVICES"), os.Getenv("AXX_DEMO_DEVICES_FOOTAGE")
	if dir == "" {
		t.Skip("AXX_DEMO_DEVICES names no folder")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Each device's screen is as large as its screenshots are, and is tapped
	// near its top left.
	devices := []struct {
		name  string
		w, h  int
		tap   [2]int
		show  []string
		still string
		label string
		fold  string
	}{
		{"phone-portrait", 786, 1704, [2]int{300, 500}, []string{"phone"}, "A-phone-portrait", "phone, upright", ""},
		{"ipad-portrait", 1640, 2360, [2]int{300, 500}, []string{"tablet"}, "B-ipad-portrait", "iPad, upright", ""},
		{"ipad-landscape", 2360, 1640, [2]int{300, 500}, []string{"tablet"}, "C-ipad-landscape", "iPad, on its side", ""},
		{"android-tablet", 2560, 1600, [2]int{300, 500}, []string{"tablet"}, "D-android-tablet-landscape", "Android tablet, on its side", ""},
		{"phone-landscape", 1704, 786, [2]int{300, 200}, []string{"phone"}, "E-phone-landscape", "phone, on its side", ""},
		{"ipad-portrait", 1640, 2360, [2]int{300, 500}, []string{"tablet", "diagram"}, "F-ipad-portrait-beside", "iPad, upright, beside the diagram", ""},
		{"ipad-landscape", 2360, 1640, [2]int{300, 500}, []string{"tablet", "diagram"}, "G-ipad-landscape-beside", "iPad, on its side, beside the diagram", ""},
	}
	// AXX_DEMO_DEVICES_SET=fold has the folding phones instead: shut and open,
	// of the two shapes there are (a tall one that opens nearly square, and a
	// wide one), with a phone for their size.
	if os.Getenv("AXX_DEMO_DEVICES_SET") == "fold" {
		devices = devices[:0]
		add := func(name string, w, h int, show []string, still, label, fold string) {
			devices = append(devices, struct {
				name  string
				w, h  int
				tap   [2]int
				show  []string
				still string
				label string
				fold  string
			}{name, w, h, [2]int{300, 500}, show, still, label, fold})
		}
		add("fold-shut", 1080, 2424, []string{"foldable"}, "A-fold-shut", "folding phone, shut", "closed")
		add("fold-open", 2076, 2152, []string{"foldable"}, "B-fold-half", "folding phone, partly open", "half")
		add("fold-open", 2076, 2152, []string{"foldable"}, "C-fold-open", "folding phone, unfolded", "open")
		add("wide-fold-shut", 1398, 2034, []string{"foldable"}, "D-wide-fold-shut", "wide folding phone, shut", "closed")
		add("wide-fold-open", 2853, 2007, []string{"foldable"}, "E-wide-fold-open", "wide folding phone, unfolded", "open")
		add("phone-portrait", 786, 1704, []string{"phone"}, "F-phone", "a phone, for size", "")
		add("fold-open", 2076, 2152, []string{"foldable", "diagram"}, "G-fold-open-beside", "folding phone, unfolded, beside the diagram", "open")
	}
	prefix := os.Getenv("AXX_DEMO_DEVICES_LABEL")
	footage := t.TempDir()
	take := holdTake()
	request := take.Steps[2]
	take.Steps = nil
	tl := &Timeline{Look: LookSet, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
	for i, d := range devices {
		from := float64(4 * i)
		step := TakeStep{Keyword: "When", Text: `the "PX-4117" row is tapped in the courier app`, Line: 10 + i, Pack: "mobile-ios", Status: "passed", Start: from, End: from + 4, Surface: d.show[0]}
		if len(d.show) > 1 {
			step.Exchanges = request.Exchanges
		}
		take.Steps = append(take.Steps, step)
		picture := filepath.Join(footageDir, d.name+".jpg")
		if footageDir == "" {
			picture = drawnScreenOf(t, t.TempDir(), d.name, d.w, d.h)
		}
		data, err := os.ReadFile(picture)
		if err != nil {
			t.Fatal(err)
		}
		file := fmt.Sprintf("phone-%02d.jpg", i)
		if err := os.WriteFile(filepath.Join(footage, file), data, 0o644); err != nil {
			t.Fatal(err)
		}
		var folds []string
		if d.fold != "" {
			folds = []string{d.fold}
		}
		take.Footage = append(take.Footage,
			Shot{Surface: d.show[0], File: file, At: from, Folds: folds},
			Shot{Surface: d.show[0], File: file, At: from + 2, Pointer: []int{d.tap[0], d.tap[1]}, Presses: i + 1, Folds: folds})
		tl.Subtitles = append(tl.Subtitles, Subtitle{Start: float64(4 * i), End: float64(4*i + 4), Text: prefix + d.label})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: float64(4 * i), End: float64(4*i + 4), Show: d.show})
	}
	tl.Duration = float64(4 * len(devices))
	size := os.Getenv("AXX_DEMO_DEVICES_SIZE")
	if size == "" {
		size = "1920x1080"
	}
	st := Settings{Theme: Theme{Caller: "shop"}, footage: footage, Size: size, hand: handCached()}
	ctx := context.Background()
	studio, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Theme: st.Theme})
	if err != nil {
		t.Fatal(err)
	}
	defer studio.close()
	for i, d := range devices {
		for _, at := range []struct {
			name string
			t    float64
		}{{"", 0.6}, {"-touch", 2.12}} {
			if _, err := studio.seek(time.Duration((float64(4*i) + at.t) * float64(time.Second))); err != nil {
				t.Fatal(err)
			}
			img, err := studio.shot()
			if err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, d.still+at.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
}
