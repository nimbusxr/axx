package demo

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
)

// TestStills writes pictures of the sample demo at moments of its film, and
// the film, into the folder AXX_DEMO_STILLS names: for a person to look at.
// It needs a browser, so it runs only when asked.
func TestStills(t *testing.T) {
	dir := os.Getenv("AXX_DEMO_STILLS")
	if dir == "" {
		t.Skip("AXX_DEMO_STILLS names no folder")
	}
	s, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil {
		t.Fatal(err)
	}
	take := holdTake()
	tl := Cut(take, s, DefaultPace)
	st := Settings{Theme: Theme{Caller: "shop"}}
	staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	studio, err := openStudio(ctx, t.TempDir(), st, staged)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []float64{1, 3.6, 4.4, 5.6, 6.3, 7.2, 9.2, 10.5, 14} {
		if _, err := studio.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		img, err := studio.shot()
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("still-%04.1f.png", at)))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	studio.close()
	start := time.Now()
	if err := Film(ctx, t.TempDir(), st, staged, filepath.Join(dir, "hold.mp4"), nil); err != nil {
		t.Fatal(err)
	}
	t.Logf("a film of %.1f seconds made in %s", tl.Duration, time.Since(start).Round(time.Millisecond))
}

// reelTake is a take with something for every surface the pack has: a
// request (the terminal, the diagram), a file read (the editor), a page (the
// browser), an app (the phone) and a selection (the diagram). Its screens'
// pictures are in dir: those AXX_DEMO_REEL_FOOTAGE has (browser*.jpg,
// phone*.jpg, from a real take), or drawn ones.
func reelTake(t *testing.T, dir string) *Take {
	t.Helper()
	take := holdTake()
	steps := take.Steps
	take.Peers = append(take.Peers, Peer{"features", "folder"})
	take.Steps = []TakeStep{
		steps[2], // 0: the request
		{
			Keyword: "Then", Text: `the features/hold.demo.feature file contains "Hold a parcel"`, Line: 20, Pack: "files", Status: "passed", Start: 1, End: 1.1,
			Exchanges: []core.Exchange{{Peer: "features", Kind: "folder", Seen: &core.Message{Title: "features/hold.demo.feature", Body: holdFeature}}},
		},
		{Keyword: "When", Text: `the "Register" button is clicked on the portal page`, Line: 21, Pack: "web-core", Status: "passed", Start: 2, End: 4},
		{Keyword: "When", Text: `the "Photo at the door" button is tapped in the courier app`, Line: 22, Pack: "mobile-android", Status: "passed", Start: 4, End: 6},
		steps[3], // 4: the selection
	}
	take.Steps[0].Start, take.Steps[0].End = 0, 1
	take.Steps[4].Start, take.Steps[4].End = 6, 7
	for surface, span := range map[string][2]float64{"browser": {2, 4}, "phone": {4, 6}} {
		files, _ := filepath.Glob(filepath.Join(os.Getenv("AXX_DEMO_REEL_FOOTAGE"), surface+"*.jpg"))
		if os.Getenv("AXX_DEMO_REEL_FOOTAGE") == "" || len(files) == 0 {
			files = []string{drawnScreen(t, dir, surface)}
		}
		for i, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			name := fmt.Sprintf("%s-%02d.jpg", surface, i)
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatal(err)
			}
			shot := Shot{Surface: surface, File: name, At: span[0] + (span[1]-span[0])*float64(i)/float64(len(files))}
			if surface == "browser" {
				shot.Title, shot.Address = "Register a parcel", "portal.parcels.example/register"
			}
			take.Footage = append(take.Footage, shot)
		}
	}
	// The page's pointer, which the stage draws: it comes to a field, and
	// then to the button it presses. The page's picture stays as it is.
	if pages, _ := filepath.Glob(filepath.Join(dir, "browser-*.jpg")); len(pages) == 1 {
		for _, p := range []struct {
			at            float64
			x, y, presses int
		}{{2.5, 420, 200, 0}, {3.3, 900, 520, 1}} {
			take.Footage = append(take.Footage, Shot{
				Surface: "browser", File: "browser-00.jpg", At: p.at, Title: "Register a parcel", Address: "portal.parcels.example/register",
				Pointer: []int{p.x, p.y}, Presses: p.presses,
			})
		}
	}
	// The finger on the phone, which the stage draws as a hand: a tap on a
	// row, and one on another further down.
	if phones, _ := filepath.Glob(filepath.Join(dir, "phone-*.jpg")); len(phones) == 1 {
		for _, p := range []struct {
			at            float64
			x, y, presses int
		}{{4.6, 300, 330, 1}, {5.4, 180, 880, 2}} {
			take.Footage = append(take.Footage, Shot{Surface: "phone", File: "phone-00.jpg", At: p.at, Pointer: []int{p.x, p.y}, Presses: p.presses})
		}
	}
	slices.SortStableFunc(take.Footage, func(a, b Shot) int { return cmp.Compare(a.At, b.At) })
	return take
}

// drawnScreen draws a picture that stands for a screen, where the reel has
// no real one: a page in a browser's picture, an app's screen in a phone's.
func drawnScreen(t *testing.T, dir, surface string) string {
	t.Helper()
	if surface == "phone" {
		return drawnScreenOf(t, dir, surface, 592, 1280)
	}
	return drawnScreenOf(t, dir, surface, 1280, 720)
}

// drawnScreenOf draws a screen's picture of w by h, named after name.
func drawnScreenOf(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Bounds(), color.RGBA{250, 250, 252, 255})
	fill(image.Rect(0, 0, w, h/12), color.RGBA{28, 60, 110, 255})
	for i := range 5 {
		y := h/8 + i*h/7
		fill(image.Rect(w/12, y, w-w/12, y+h/10), color.RGBA{228, 232, 240, 255})
		fill(image.Rect(w/12+16, y+16, w/3, y+h/10-16), color.RGBA{90, 120, 170, 255})
	}
	path := filepath.Join(dir, "drawn-"+name+".jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return path
}

// reelTimeline is a timeline made by hand that goes through every move the
// camera has and every way a card comes and goes, in one look, with a
// subtitle that names each as a cue would.
func reelTimeline(look string) *Timeline {
	tl := &Timeline{Look: look}
	at := 0.0
	add := func(seconds float64, seg Segment, said string) {
		seg.Start, seg.End = at, at+seconds
		if seg.Kind == "card" {
			tl.Beats = append(tl.Beats, at)
		} else if said != "" {
			if n := len(tl.Subtitles); n > 0 && tl.Subtitles[n-1].Text == said {
				tl.Subtitles[n-1].End = seg.End
			} else {
				tl.Subtitles = append(tl.Subtitles, Subtitle{Start: at, End: seg.End, Text: said})
				tl.Beats = append(tl.Beats, at)
			}
		}
		tl.Segments = append(tl.Segments, seg)
		at = seg.End
	}
	step := func(i int, from, to float64, show ...string) Segment {
		return Segment{Kind: "step", Step: i, From: from, To: to, Show: show}
	}
	// held is the picture staying as step i left it, while the camera moves.
	held := func(i int, at float64, cam Camera, show ...string) Segment {
		return Segment{Kind: "hold", Step: i, From: at, To: at, Show: show, Camera: &cam}
	}
	// A card lies over the picture as the step before it left it.
	card := func(text, kind string, after int, at float64) Segment {
		return Segment{Kind: "card", Step: after, From: at, To: at, Text: text, Transition: &Transition{Kind: kind, Over: 0.6}}
	}
	gone := func(seg Segment, kind string) Segment {
		seg.Transition = &Transition{Kind: kind, Over: 0.6}
		return seg
	}

	add(2.2, card("look: "+look, "cut", -1, 0), "")
	add(4, gone(step(0, 0, 1, "terminal"), "dissolve"), "The card dissolves away: [animate dissolve card]. A terminal, alone.")
	said := "By itself, to the next scene, the camera swings round to the editor."
	// The move is on the step itself: the editor has its file from the
	// step's start, and the camera comes to it as it opens.
	moved := step(1, 1, 1.1, "editor")
	moved.Camera = &Camera{Move: "swing", Over: 1.2}
	add(4.4, moved, said)
	said = "By itself, straight across to a scene of two, the terminal beside the editor."
	add(3.6, held(1, 1.1, Camera{Move: "glide", Over: 1}, "terminal", "editor"), said)
	said = "[show editor] [camera zoom]: in the editor's scene, the camera comes in close."
	add(1.2, held(1, 1.1, Camera{Move: "glide", Over: 1}, "editor"), said)
	tl.Camera = append(tl.Camera, Move{Start: at, Over: 1, Kind: "zoom", Near: 1.6})
	add(2.4, held(1, 1.1, Camera{Move: "cut"}, "editor"), said)
	said = "By itself, across to the browser."
	add(1, held(1, 2, Camera{Move: "glide", Over: 1}, "browser"), said)
	add(3.2, step(2, 2, 4, "browser"), said)
	said = "By itself, round to the phone, with the diagram beside it."
	add(1.2, held(2, 4, Camera{Move: "swing", Over: 1.2}, "phone", "diagram"), said)
	add(3.4, step(3, 4, 6, "phone", "diagram"), said)
	said = "[camera rotate phone]: in the phone's scene, the camera goes round it to one side, and stays there."
	add(1, held(3, 6, Camera{Move: "glide", Over: 1}, "phone"), said)
	tl.Camera = append(tl.Camera, Move{Start: at, Over: 2.5, Kind: "rotate", Surface: "phone", Angle: 30, Side: "right"})
	add(4, held(3, 6, Camera{Move: "cut"}, "phone"), said)
	add(2.6, card("One hour later", "blur", 3, 6), "")
	said = "That card was [animate blur card]: the stage went out of focus behind it."
	add(1, gone(held(3, 6, Camera{Move: "swing", Over: 1}, "diagram"), "blur"), said)
	add(3.4, step(4, 6, 7, "diagram"), said)
	add(2.4, card("The next morning", "scale", 4, 7), "")
	said = "That one was [animate scale card]. And the camera draws back to the whole set, as a video ends."
	add(5, gone(held(4, 7, Camera{Move: "out", Over: 1.4, Framing: "set"}, "diagram"), "scale"), said)
	tl.Duration = at
	return tl
}

// TestLookReel makes a short video of every move and transition in each
// look, and stills of it, into the folder AXX_DEMO_REEL names: for a person
// to look at, and pick. It needs a browser, so it runs only when asked.
// AXX_DEMO_REEL_LOOKS names the looks (set, layers and flat when it does not).
func TestLookReel(t *testing.T) {
	dir := os.Getenv("AXX_DEMO_REEL")
	if dir == "" {
		t.Skip("AXX_DEMO_REEL names no folder")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	looks := strings.Fields(os.Getenv("AXX_DEMO_REEL_LOOKS"))
	if len(looks) == 0 {
		looks = []string{LookSet, LookLayers, LookFlat}
	}
	footage := t.TempDir()
	take := reelTake(t, footage)
	// AXX_DEMO_REEL_SIZE is the project's size setting, for a look at a
	// larger video.
	st := Settings{Theme: Theme{Caller: "shop"}, footage: footage, Size: os.Getenv("AXX_DEMO_REEL_SIZE")}
	ctx := context.Background()
	// AXX_DEMO_REEL_HAND has the hand that works the phone drawn as a model
	// of one, which is downloaded for it.
	if os.Getenv("AXX_DEMO_REEL_HAND") != "" {
		hand, err := handFiles(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		st.hand = hand
	}
	var parts []*Staged
	for _, look := range looks {
		tl := reelTimeline(look)
		staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
		parts = append(parts, staged)
		studio, err := openStudio(ctx, t.TempDir(), st, staged)
		if err != nil {
			t.Fatal(err)
		}
		var spent time.Duration
		for _, at := range []float64{19.7, 20.6, 20.75, 20.95, 23.9, 24.3, 25.3, 25.7, 1, 2.5, 5, 6.6, 6.9, 7.2, 9, 11.4, 13, 15, 16.5, 18.6, 19.1, 21, 22.6, 23.1, 25, 27.5, 29.5, 32.5, 33.4, 35, 37.5, 39.8, 40.4, 42, 44.5} {
			if at > tl.Duration {
				continue
			}
			start := time.Now()
			if _, err := studio.seek(time.Duration(at * float64(time.Second))); err != nil {
				t.Fatal(err)
			}
			img, err := studio.shot()
			if err != nil {
				t.Fatal(err)
			}
			spent += time.Since(start)
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%04.1f.png", look, at)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
		studio.close()
		t.Logf("look %s: %.1f seconds, its stills in %s", look, tl.Duration, spent.Round(time.Millisecond))
	}
	if os.Getenv("AXX_DEMO_REEL_STILLS_ONLY") != "" {
		return
	}
	start := time.Now()
	if err := FilmOf(ctx, t.TempDir(), st, parts, looks, filepath.Join(dir, "reel.mp4"), nil); err != nil {
		t.Fatal(err)
	}
	t.Logf("the reel made in %s", time.Since(start).Round(time.Millisecond))
}

// TestMoveSheet writes stills of every transition between two scenes, every
// move of the camera within one and every way a card comes, into the folder
// AXX_DEMO_SHEET names: a few moments of each, for a person to look at them
// side by side. It needs a browser, so it runs only when asked.
func TestMoveSheet(t *testing.T) {
	dir := os.Getenv("AXX_DEMO_SHEET")
	if dir == "" {
		t.Skip("AXX_DEMO_SHEET names no folder")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	footage := t.TempDir()
	take := reelTake(t, footage)
	// The hand that works a phone, as axx demo has it: from axx's cache,
	// where a run of axx demo put it.
	st := Settings{Theme: Theme{Caller: "shop"}, footage: footage, Size: "1280x720", hand: handCached()}
	if os.Getenv("AXX_DEMO_SHEET_HAND") == "pointer" {
		// What a machine that cannot have the hand shows.
		st.hand = ""
	}
	if st.hand == "" {
		t.Log("no hand: the phone has the pointer instead (axx demo downloads the hand once)")
	}
	ctx := context.Background()
	step := func(i int, from, to float64, show ...string) Segment {
		return Segment{Kind: "step", Step: i, From: from, To: to, Show: show}
	}
	// shoot writes a still of a timeline at each of some moments.
	shoot := func(name string, segs []Segment, camera, surfaces []Move, at []float64) {
		t.Helper()
		tl := &Timeline{Look: LookSet, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: camera, Animations: surfaces, Backs: "plain"}
		now := 0.0
		for _, seg := range segs {
			d := seg.End
			seg.Start, seg.End = now, now+d
			tl.Segments = append(tl.Segments, seg)
			now = seg.End
		}
		tl.Duration = now
		studio, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Theme: st.Theme})
		if err != nil {
			t.Fatal(err)
		}
		defer studio.close()
		for i, moment := range at {
			if _, err := studio.seek(time.Duration(moment * float64(time.Second))); err != nil {
				t.Fatal(err)
			}
			img, err := studio.shot()
			if err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%d.png", name, i)))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
	// lasting is a segment that lasts so long: its End is its length until
	// shoot lays it on the timeline.
	lasting := func(seconds float64, seg Segment) Segment { seg.End = seconds; return seg }
	only := os.Getenv("AXX_DEMO_SHEET_ONLY")
	wanted := func(name string) bool { return only == "" || strings.HasPrefix(name, only) }
	// A move as the cut has it from a cue: every option the motion takes,
	// with its default where the cue says nothing.
	moveOf := func(who string, words ...string) Move {
		said, m, problem := readMotion(who, words, nil, nil)
		if problem != "" {
			t.Fatal(problem)
		}
		mv := Defaults(nil).move(who, said, m)
		mv.Start = 1
		return mv
	}
	// From the diagram's scene to the browser's, by each animation that can
	// change a scene; and the phone into the browser, by the ways that turn
	// one into the other.
	for _, m := range motions[WhoAnimate] {
		if m.Name == "cut" || !m.goes("scene") || !wanted("scene-"+m.Name) {
			continue
		}
		to := step(2, 2, 4, "browser")
		to.Camera, to.Lead = &Camera{Move: m.Name, Over: 1.2, Side: "right"}, 1.2
		shoot("scene-"+m.Name, []Segment{lasting(2, step(0, 0, 1, "diagram")), lasting(3.2, to)}, nil, nil, []float64{2 + 0.24, 2 + 0.45, 2 + 0.6, 2 + 0.96})
	}
	for _, c := range []string{"spin", "morph"} {
		if !wanted("into-" + c) {
			continue
		}
		to := step(2, 2, 4, "browser")
		to.Camera, to.Lead = &Camera{Move: c, Over: 1.4, From: "phone", To: "browser"}, 1.4
		shoot("into-"+c+"-phone-browser", []Segment{lasting(2, step(3, 4, 6, "phone")), lasting(3.4, to)}, nil, nil, []float64{2 + 0.2, 2 + 0.5, 2 + 0.75, 2 + 1.1, 2 + 1.38})
	}
	// In a scene of the browser beside the diagram, each thing the camera
	// does: it moves at one second, and stays where it went.
	scene := func() []Segment {
		return []Segment{
			lasting(1, Segment{Kind: "hold", Step: 2, From: 2, To: 2, Show: []string{"browser", "diagram"}}),
			lasting(4.5, step(2, 2, 4, "browser", "diagram")),
		}
	}
	for _, words := range [][]string{
		{"zoom"},
		{"zoom", "browser"},
		{"zoom", "diagram", "snap"},
		{"zoom", "40%", "30%", "2.5x"},
		{"move", "right", "25%"},
		{"move", "diagram"},
		{"rotate"},
		{"rotate", "browser", "left", "60deg"},
		{"rotate", "up", "20deg"},
		{"fov", "25deg"},
		{"fov", "70deg"},
		{"focus", "browser"},
	} {
		name := "camera-" + strings.Join(words, "-")
		if !wanted(name) {
			continue
		}
		m := moveOf(WhoCamera, words...)
		shoot(name, scene(), []Move{m}, nil, []float64{1, 1 + m.Over*0.4, 1 + m.Over, 5.4})
	}
	// A dolly zoom: the camera comes nearer as its lens goes wider.
	if wanted("camera-dolly") {
		z, f := moveOf(WhoCamera, "zoom", "browser", "2x", "for", "2s"), moveOf(WhoCamera, "fov", "80deg", "for", "2s")
		shoot("camera-dolly", scene(), []Move{z, f}, nil, []float64{1, 1.8, 3, 5.4})
	}
	// Back home: in, and out again to the whole stage.
	if wanted("camera-home") {
		in, out := moveOf(WhoCamera, "rotate", "browser", "left", "40deg"), moveOf(WhoCamera, "rotate", "0deg")
		in.Start, in.Over, out.Start = 0.1, 0.8, 1.4
		shoot("camera-home", scene(), []Move{in, out}, nil, []float64{1, 1.8, 2.4, 5.4})
	}
	// What a surface does by itself, the camera still: the phone beside the
	// diagram, and the browser.
	phone := func() []Segment {
		return []Segment{
			lasting(1, Segment{Kind: "hold", Step: 3, From: 6, To: 6, Show: []string{"phone", "diagram"}}),
			lasting(4.5, step(3, 4, 6, "phone", "diagram")),
		}
	}
	for _, words := range [][]string{
		{"spin", "phone"},
		{"turn", "phone", "right"},
		{"turn", "phone", "up", "20deg"},
		{"flip", "phone", "up"},
		{"scale", "phone", "1.2x"},
		{"move", "phone", "30%", "40%"},
		{"spin", "diagram"},
		{"turn", "diagram", "left", "40deg"},
		{"dissolve", "phone", "forward"},
		{"slide", "diagram", "forward", "right"},
		{"iris", "phone", "forward"},
		{"dissolve", "everything", "forward"},
		{"turn", "phone", "reverse", "60deg"},
		{"dissolve", "phone", "reverse"},
		{"move", "phone", "reverse", "90%", "20%"},
		{"slide", "phone", "+", "diagram", "reverse", "up"},
	} {
		name := "animate-" + strings.Join(words, "-")
		if !wanted(name) {
			continue
		}
		m := moveOf(WhoAnimate, words...)
		shoot(name, phone(), nil, []Move{m}, []float64{1, 1 + m.Over*0.3, 1 + m.Over*0.6, 5.4})
	}
	// A card whose background is the stage out of focus, there at once as a
	// video opens on it; and cards of the other backgrounds.
	for _, bg := range []string{"blur", "solid", "clear"} {
		if !wanted("card-bg-" + bg) {
			continue
		}
		card := lasting(2, Segment{Kind: "card", Step: -1, From: 0, To: 0, Text: "One hour later", Background: bg, Transition: &Transition{Kind: "cut"}})
		shoot("card-bg-"+bg, []Segment{card, lasting(2, step(0, 0, 1, "diagram"))}, nil, nil, []float64{0, 1})
	}
	// A card, as it comes in by each animation played in reverse, as any
	// surface does.
	for _, m := range motions[WhoAnimate] {
		if m.Name == "none" || !m.goes(WayReverse) || !wanted("card-"+m.Name) {
			continue
		}
		card := lasting(2, Segment{Kind: "card", Step: 0, From: 1, To: 1, Text: "One hour later", Background: "blur"})
		in := Move{Kind: m.Name, Surface: "card", Way: WayReverse, Start: 1.5, Over: 0.8, Side: "up", Angle: 60, Near: 0.5, Point: &[2]float64{0.5, 1.1}}
		shoot("card-"+m.Name, []Segment{lasting(1.5, step(0, 0, 1, "diagram")), card}, nil, []Move{in}, []float64{1.5 + 0.2, 1.5 + 0.45})
	}
}
