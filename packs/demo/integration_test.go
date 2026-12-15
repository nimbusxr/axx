//go:build integration

package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/video"
	webcore "github.com/nimbusxr/axx/packs/web/core"
)

// shown is what the stage shows at a moment: the texts of its parts that are
// not hidden.
func shown(t *testing.T, s *studio, at float64) map[string]string {
	t.Helper()
	if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
		t.Fatal(err)
	}
	got, err := s.page.Evaluate(`() => {
		const text = (sel) => { const el = document.querySelector(sel); return el && !el.hidden && !el.closest('[hidden]') ? el.innerText : ''; };
		return {
			card: text('#stage .card'), subtitle: text('#stage .subtitle'), ticker: text('#stage .ticker'),
			diagram: [...document.querySelectorAll('.surface-diagram .grid')].filter((e) => !e.hidden && !e.closest('[hidden]')).map((e) => e.innerText).join('\n'), sent: text('.msg.sent.on'), seen: text('.msg.seen.on'),
			own: text('.own-scene'), said: (window.saidDirections || []).join(','),
			terminal: text('.surface-terminal .term-lines'), ledger: text('.surface-ledger'), probe: text('.surface-probe'),
		};
	}`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range got.(map[string]any) {
		out[k], _ = v.(string)
	}
	return out
}

// The stage, in a real browser, shows of each moment of a film what the
// timeline says: the card, then each step with its subtitle and what it sent
// and saw, and nothing of the steps the camera was off for.
func TestTheStageShowsEachMomentOfTheFilm(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil {
		t.Fatal(err)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	st := Settings{Theme: Theme{Caller: "shop"}}
	staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir(), st, staged)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()

	if got := shown(t, s, 1); got["card"] != "Holding a parcel at the depot" || got["subtitle"] != "" || got["diagram"] != "" {
		t.Errorf("during the card: %v", got)
	}
	// The request: its subtitle, the box of what it went to, what was sent
	// and, once the answer is back, what was seen.
	req := tl.Segments[1]
	each := DefaultPace.Exchange
	got := shown(t, s, req.Start+0.2*each)
	if !strings.HasPrefix(got["subtitle"], "Ms Okafor is away") || !strings.Contains(got["diagram"], "parcels") || !strings.Contains(got["diagram"], "shop") {
		t.Errorf("as the request goes out: %v", got)
	}
	if !strings.Contains(got["sent"], "PUT /api/parcels/PX-1/hold") || got["seen"] != "" || !strings.Contains(got["ticker"], "a PUT request to") {
		t.Errorf("as the request goes out, the messages: %v", got)
	}
	if got = shown(t, s, req.Start+0.95*each); !strings.Contains(got["seen"], "200 OK") || !strings.Contains(got["seen"], `"AT_DEPOT"`) {
		t.Errorf("once the answer is back: %v", got)
	}
	// The mock's call came from the system, and where the scenario talks to
	// one service, from that one.
	if got = shown(t, s, req.Start+each+0.3*each); !strings.Contains(got["sent"], "parcels → address") || !strings.Contains(got["sent"], "GET /v1/postcodes/DE/10115") {
		t.Errorf("the call the mock received: %v", got)
	}
	sel := tl.Segments[3]
	if got = shown(t, s, sel.Start+1.9); got["subtitle"] != "The depot's database has the hold at once." || !strings.Contains(got["seen"], "1 row") {
		t.Errorf("the selection: %v", got)
	}
	if got = shown(t, s, tl.Duration); got["subtitle"] != "That is the whole of it." {
		t.Errorf("at the end: %v", got)
	}

	// The film is as long as its timeline, with a chapter for each subtitle.
	out := filepath.Join(t.TempDir(), "hold.mp4")
	if err := Film(ctx, t.TempDir(), st, staged, out, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	track, err := video.ReadMP4(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(track.Samples) < 20 {
		t.Errorf("the film has %d frames", len(track.Samples))
	}
	for _, sub := range tl.Subtitles {
		if !bytes.Contains(data, []byte(sub.Text)) {
			t.Errorf("the film has no chapter %q", sub.Text)
		}
	}
}

// A project's own scene replaces the pack's of its name, its stylesheet is
// loaded, and its own directions reach its scenes as the film comes to them.
func TestAProjectsOwnLook(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	scene := `axxStage.scene('diagram', {
	mount(el) { el.innerHTML = '<p class="own-scene"></p>'; },
	render(el, state) { el.querySelector('.own-scene').textContent = 'ours: ' + (state.step ? state.step.text : ''); },
});
window.saidDirections = [];
axxStage.on('direction', (d) => window.saidDirections.push(d.name + ' ' + d.args.join(' ')));`
	if err := os.WriteFile(filepath.Join(dir, "demo", "scenes.js"), []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo", "stage.css"), []byte(`.own-scene { color: rgb(1, 2, 3); }`), 0o644); err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [confetti twice] [2s] The depot's", 1)
	st := Settings{Directions: []string{"confetti"}, Scenes: []string{"demo/scenes.js"}, Styles: []string{"demo/stage.css"}}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if got := shown(t, s, tl.Segments[1].Start+0.5); got["own"] != "ours: a PUT request to /api/parcels/PX-1/hold" || got["diagram"] != "" || got["said"] != "" {
		t.Errorf("the project's own scene: %v", got)
	}
	if got := shown(t, s, tl.Segments[3].Start+0.5); got["said"] != "confetti twice" {
		t.Errorf("the project's own direction: %v", got)
	}
	color, err := s.page.Evaluate(`() => getComputedStyle(document.querySelector('.own-scene')).color`)
	if err != nil || color != "rgb(1, 2, 3)" {
		t.Errorf("the project's stylesheet: %v, %v", color, err)
	}
}

// Behind the set, in a look with a camera, goes the wind of axx's landing
// page, in characters of the theme's text color, faint on its background. It
// is drawn from the moment, so the same moment has the same picture whenever
// it is asked for, and it changes as the video goes on. A window stands in
// from the picture's edges, with the wind round it, and is laid out at the
// size it shows at, not scaled, so that its letters are sharp. The flat look
// has no wind.
func TestWhatIsBehindTheSet(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show terminal] Ms Okafor", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	const look = `(t) => {
		axxStage.seek(t);
		const el = document.querySelector('.set-behind');
		if (!el) return { none: true };
		const canvas = el.querySelector('canvas');
		const px = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
		let sum = 0, drawn = 0, red = 0, tint = 0;
		for (let i = 0; i < px.length; i += 4) {
			if (px[i + 3] < 200) continue;
			drawn++;
			sum = (sum * 31 + (i / 4) * 7 + px[i]) % 1000000007;
			red += px[i] - px[i + 2];
			tint = Math.max(tint, Math.abs(px[i] - px[i + 1]));
		}
		const surface = document.querySelector('.surface-terminal'), term = surface.querySelector('.term').getBoundingClientRect(), style = getComputedStyle(surface);
		return { sum, drawn, tint, red: drawn ? red / drawn : 0, left: term.left / innerWidth, right: term.right / innerWidth, zoom: parseFloat(style.zoom), transform: style.transform };
	}`
	see := func(st Settings, lookName string, at float64) map[string]any {
		t.Helper()
		tl := CutWith(take, script, DefaultPace, Style{Look: lookName, Move: 0.9, Transition: 0.5, Card: "blur"})
		s, err := openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl, Theme: st.Theme})
		if err != nil {
			t.Fatal(err)
		}
		defer s.close()
		var start float64
		for _, seg := range tl.Segments {
			if seg.Kind == "step" {
				start = seg.Start + seg.Lead
				break
			}
		}
		got, err := s.page.Evaluate(look, start+at)
		if err != nil {
			t.Fatal(err)
		}
		first := got.(map[string]any)
		// Elsewhere, and back: the same moment is the same picture.
		later, err := s.page.Evaluate(look, start+at+0.7)
		if err != nil {
			t.Fatal(err)
		}
		again, err := s.page.Evaluate(look, start+at)
		if err != nil {
			t.Fatal(err)
		}
		if first["none"] != true {
			if fmt.Sprint(again.(map[string]any)["sum"]) != fmt.Sprint(first["sum"]) {
				t.Errorf("%s: the same moment has another wind: %v, then %v", lookName, first["sum"], again.(map[string]any)["sum"])
			}
			if fmt.Sprint(later.(map[string]any)["sum"]) == fmt.Sprint(first["sum"]) {
				t.Errorf("%s: the wind is the same 0.7 seconds on: %v", lookName, first["sum"])
			}
		}
		return first
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	// The pack's own theme: characters in grey, and the terminal in from the
	// edges, at its size by its layout and by no transform.
	set := see(Settings{}, LookSet, 0.6)
	if num(set["drawn"]) < 200 || num(set["tint"]) > 6 {
		t.Errorf("behind the set: %v, want characters in grey", set)
	}
	if num(set["left"]) < 0.06 || num(set["right"]) > 0.94 {
		t.Errorf("the terminal stands from %.3f to %.3f of the picture, want it in from the edges", num(set["left"]), num(set["right"]))
	}
	if set["transform"] != "none" || math.Abs(num(set["zoom"])-0.9) > 0.01 {
		t.Errorf("the terminal at rest: a transform of %v and a zoom of %v, want it laid out at nine tenths and not scaled", set["transform"], set["zoom"])
	}
	// A project's colors are the wind's.
	warm := see(Settings{Theme: Theme{Colors: map[string]string{"background": "#1a0d08", "text": "#ffb080"}}}, LookSet, 0.6)
	if num(warm["red"]) < 4 {
		t.Errorf("behind the set, with a project's warm colors: %v", warm)
	}
	// The flat look has no camera, and nothing behind.
	if flat := see(Settings{}, LookFlat, 0.6); flat["none"] != true {
		t.Errorf("the flat look has a backdrop: %v", flat)
	}
}

// The camera is one over the whole video, and what is behind the set is in
// its space: a move goes on across a change of scene, and the same moment
// seen from a camera turned has another wind behind the set.
func TestTheCameraGoesOnAcrossScenesAndTurnsTheWind(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show terminal] [camera rotate left 80deg at 0.2s for 10s] Ms Okafor", 1)
	src = strings.Replace(src, "# demo: [2s] The depot's", "# demo: [2s] [show terminal + diagram] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := CutWith(take, script, DefaultPace, Settings{}.style())
	var selection *Segment
	for i := range tl.Segments {
		if seg := &tl.Segments[i]; seg.Kind == "step" && seg.Step == 3 {
			selection = seg
		}
	}
	if len(tl.Camera) != 1 || selection == nil || tl.Camera[0].Start+tl.Camera[0].Over <= selection.Start+0.5 {
		t.Fatalf("the rotate %+v, which is to go on past the change of scene at %+v", tl.Camera, selection)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	turned := func(at float64) float64 {
		t.Helper()
		got, err := s.page.Evaluate(`(t) => { axxStage.seek(t); return parseFloat(getComputedStyle(document.getElementById('stage')).getPropertyValue('--turned')) || 0; }`, at)
		if err != nil {
			t.Fatal(err)
		}
		switch n := got.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return 0
	}
	before, after := turned(selection.Start-0.1), turned(selection.Start+0.4)
	if before == 0 || math.Abs(after) <= math.Abs(before) {
		t.Errorf("the camera's turn just before the change of scene %.2f°, and after it %.2f°: want it going on", before, after)
	}
	// The same moment, from the camera as it is and from one turned: the
	// wind behind the set is another.
	got, err := s.page.Evaluate(`(t) => {
		axxStage.seek(t);
		const root = document.getElementById('stage'), canvas = document.querySelector('.set-behind canvas');
		const sum = () => { const px = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data; let h = 0; for (let i = 0; i < px.length; i += 4) if (px[i + 3] > 200) h = (h * 31 + i) % 1000000007; return h; };
		const state = axxStage.stateAt(t), w = canvas.width / (window.devicePixelRatio || 1), h = canvas.height / (window.devicePixelRatio || 1);
		const I = [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1], c = Math.cos(0.6), sn = Math.sin(0.6);
		const Y = [c, 0, -sn, 0, 0, 1, 0, 0, sn, 0, c, 0, 0, 0, 0, 1];
		axxStage.behind(root, state, { looked: 0, view: { V: I, far: w * 1.5, w, x: w / 2, y: h / 2 } });
		const plain = sum();
		axxStage.behind(root, state, { looked: 0, view: { V: Y, far: w * 1.5, w, x: w / 2, y: h / 2 } });
		return [plain, sum()];
	}`, selection.Start+0.4)
	if err != nil {
		t.Fatal(err)
	}
	if sums := got.([]any); fmt.Sprint(sums[0]) == fmt.Sprint(sums[1]) {
		t.Errorf("the wind behind the set is the same seen from a camera turned: %v", sums)
	}
}

// A stage in the light mode has the pack's colors on a light ground: its
// windows, its letters, and the wind behind them in graphite. What stands
// aside is paler there, not darker. A color a project sets is its own in
// either mode.
func TestALightStage(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show terminal] Ms Okafor", 1)
	// The diagram stands aside while the terminal shows, and has the picture after.
	src = strings.Replace(src, "# demo: [2s] The depot's", "# demo: [show diagram] [2s] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	see := func(theme Theme) map[string]any {
		t.Helper()
		st := Settings{Theme: theme}
		tl := CutWith(take, script, DefaultPace, Style{Look: LookSet, Move: 0.9, Transition: 0.5, Card: "blur"})
		s, err := openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl, Theme: st.Theme})
		if err != nil {
			t.Fatal(err)
		}
		defer s.close()
		var at float64
		for _, seg := range tl.Segments {
			if seg.Kind == "step" {
				at = seg.Start + seg.Lead + 0.6
				break
			}
		}
		got, err := s.page.Evaluate(`(t) => {
			axxStage.seek(t);
			const lum = (c) => { const m = /rgba?\(([\d.]+)[, ]+([\d.]+)[, ]+([\d.]+)/.exec(c); return m ? (+m[1] + +m[2] + +m[3]) / 3 : -1; };
			const term = document.querySelector('.surface-terminal .term'), aside = document.querySelector('.surface-diagram');
			const canvas = document.querySelector('.set-behind canvas'), px = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
			let wind = 0, n = 0;
			for (let i = 0; i < px.length; i += 4) if (px[i + 3] > 200) { wind += px[i]; n++; }
			return { ground: lum(getComputedStyle(document.getElementById('stage')).backgroundColor), window: lum(getComputedStyle(term).backgroundColor), letters: lum(getComputedStyle(term.querySelector('.term-lines')).color), wind: n ? wind / n : -1, aside: getComputedStyle(aside).filter };
		}`, at)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	dark := see(Theme{})
	if num(dark["ground"]) > 30 || num(dark["letters"]) < 150 || !strings.Contains(fmt.Sprint(dark["aside"]), "brightness") {
		t.Errorf("the dark stage: %v", dark)
	}
	light := see(Theme{Mode: "light"})
	if num(light["ground"]) < 200 || num(light["window"]) < 190 || num(light["letters"]) > 90 || num(light["wind"]) > 140 || num(light["wind"]) < 0 {
		t.Errorf("the light stage: %v, want a light ground and window, dark letters, and the wind in graphite", light)
	}
	if aside := fmt.Sprint(light["aside"]); !strings.Contains(aside, "opacity") || strings.Contains(aside, "brightness") {
		t.Errorf("the light stage, what stands aside: %q, want it paler and not darker", aside)
	}
	own := see(Theme{Mode: "light", Colors: map[string]string{"background": "#102030"}})
	if num(own["ground"]) > 60 {
		t.Errorf("a project's own ground in the light mode: %v", own)
	}
}

// A stage that does not start says what it was doing, and which of its files
// did not load, with the browser's reason: here a project's scene whose
// preparing never ends, beside a script of the project's that is not there.
// A file that did not load used to be passed over in silence.
func TestAStageThatDoesNotStartSaysWhere(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	scene := `axxStage.scene('ledger', { prepare: () => new Promise(() => {}), render() {} });`
	if err := os.WriteFile(filepath.Join(dir, "demo", "scenes.js"), []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	was := stageStart
	stageStart = 2 * time.Second
	defer func() { stageStart = was }()
	st := Settings{Scenes: []string{"demo/scenes.js", "demo/not-there.js"}}
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace)})
	if err == nil {
		s.close()
		t.Fatal("a stage whose scene never gets ready started")
	}
	for _, want := range []string{"the demo's stage did not start (it was preparing the ledger scene; the page had loaded)", "(of its files, not-there.js: 404", "not-there.js did not load"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("a stage that did not start does not say %q: %v", want, err)
		}
	}
}

// A stage whose files the network lost on their way is loaded again: Chromium
// drops what is on its way when the machine's networks change (a container
// starting beside it), and the stage's server, on this machine, still has
// them. Here the connection is dropped under one of its scripts, the first
// time, and every time.
func TestAStageTheNetworkLostIsLoadedAgain(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	open := func(drops int) (int, error) {
		var mu sync.Mutex
		dropped := 0
		beforeStage = func(p playwright.Page) {
			_ = p.Route("**/said.js", func(r playwright.Route) {
				mu.Lock()
				drop := dropped < drops
				if drop {
					dropped++
				}
				mu.Unlock()
				if drop {
					_ = r.Abort("connectionreset")
					return
				}
				_ = r.Continue()
			})
		}
		defer func() { beforeStage = nil }()
		s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace)})
		if err == nil {
			s.close()
		}
		mu.Lock()
		defer mu.Unlock()
		return dropped, err
	}
	if dropped, err := open(1); err != nil || dropped != 1 {
		t.Errorf("a stage whose script the network lost once: %v, %d dropped", err, dropped)
	}
	dropped, err := open(10)
	if err == nil || dropped != stageTries || !strings.Contains(err.Error(), "said.js: net::ERR_CONNECTION_RESET") || !strings.Contains(err.Error(), fmt.Sprintf("(loaded %d times)", stageTries)) {
		t.Errorf("a stage whose script the network lost every time: %v, %d dropped", err, dropped)
	}
}

// A show's pages are in the person's own browser, which drops what is on its
// way when the machine's networks change, as Docker starts the demo's
// services while the show opens. The audience's page that lost a script on
// its way loads itself again, and a dropped connection to the show, and a
// dropped asking after it, are no end of the show; the presenter's page too.
func TestAShowsPagesGetPastTheNetworkDroppingThem(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{holdTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir, sh.ctx = t.TempDir(), t.TempDir(), context.Background()
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer sh.end()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: sh.projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	// The first time each, the network drops: a script of the stage's, the
	// connection that follows the show, and the asking after it that follows.
	var mu sync.Mutex
	dropped := map[string]int{}
	drop := func(page playwright.Page, pattern string, times int) {
		_ = page.Route(pattern, func(r playwright.Route) {
			mu.Lock()
			d := dropped[pattern] < times
			if d {
				dropped[pattern]++
			}
			mu.Unlock()
			if d {
				_ = r.Abort("connectionreset")
				return
			}
			_ = r.Continue()
		})
	}
	for _, at := range []string{"/", "/presenter"} {
		page, err := webcore.OwnPage(suite, 1280, 720, 1)
		if err != nil {
			t.Fatal(err)
		}
		mu.Lock()
		dropped = map[string]int{}
		mu.Unlock()
		if at == "/" {
			drop(page, "**/said.js", 1)
		}
		if _, err := page.Goto(srv.URL + at); err != nil {
			t.Fatal(err)
		}
		// The page loaded itself again at least once, for the script dropped
		// here: on CI's runner, where other tests' containers change the
		// machine's networks, it can lose another on its way, and loads itself
		// once more for it, as it should (again=2).
		ready := `() => window.axxReady === true && Number(new URL(location.href).searchParams.get('again')) >= 1`
		if at == "/presenter" {
			ready = `() => document.getElementById('beats').children.length > 0`
		}
		if _, err := page.WaitForFunction(ready, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(10000)}); err != nil {
			got, _ := page.Evaluate(`() => ({ url: location.href, ready: window.axxReady, errors: window.__axxErrors, lost: window.__axxLost })`)
			t.Fatalf("%s: the page did not get past a script the network dropped: %v", at, got)
		}
		// The connection that follows the show is dropped, and so is each
		// one the browser makes again; and the first two times the page asks
		// what the show is after that.
		drop(page, "**/demo.json", 2)
		if err := page.Route("**/events", func(r playwright.Route) { _ = r.Abort("connectionreset") }); err != nil {
			t.Fatal(err)
		}
		srv.CloseClientConnections()
		time.Sleep(2 * time.Second)
		over, err := page.Evaluate(`() => document.body.innerText.includes('The show is over')`)
		if err != nil || over != false {
			t.Errorf("%s: a connection the network dropped ended the show: %v %v", at, over, err)
		}
		mu.Lock()
		asked := dropped["**/demo.json"]
		mu.Unlock()
		if asked < 1 {
			t.Errorf("%s: the page did not ask after the show when its connection dropped", at)
		}
		_ = page.Close()
	}
}

// A project's scene that fails leaves the stage without a picture: the video
// is not made, at once, and what failed is said with where.
func TestAProjectsSceneThatFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	scene := `axxStage.on('frame', () => { document.querySelector('.nothing-of-this-name').textContent = 'drawn'; });`
	if err := os.WriteFile(filepath.Join(dir, "demo", "scenes.js"), []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	st := Settings{Scenes: []string{"demo/scenes.js"}}
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	began := time.Now()
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace)})
	if err == nil {
		s.close()
		t.Fatal("a stage whose scene fails started")
	}
	if !strings.Contains(err.Error(), "the demo's stage did not start") || !strings.Contains(err.Error(), "scenes.js, line 1") || !strings.Contains(err.Error(), "null") {
		t.Errorf("a scene that fails: %v", err)
	}
	if took := time.Since(began); took > 15*time.Second {
		t.Errorf("a scene that fails was waited for: %s", took.Round(time.Second))
	}
}

// A project's diagram, written in Mermaid, is the map the demo is drawn on,
// in characters: every box of it, the scenario's exchanges on its lines, the
// lines a cue lights, and another diagram where a cue goes to one. A cue that
// names what its diagram has not makes no film.
func TestAProjectsDiagrams(t *testing.T) {
	ctx := context.Background()
	system := "flowchart TD\n  shop([shop]) --> parcels\n  parcels --> parcels-db[(parcels-db)]\n  parcels -.-> address\n  parcels-db --> reports[Monthly reports]\n"
	other := "flowchart LR\n  parcels --> warehouse\n"
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [parcels-db --> reports] [2s] The depot's", 1)
	src = strings.Replace(src, "# demo: [speed 4x]", "# demo: [diagram other] [speed 4x]", 1)
	src = strings.Replace(src, "# demo: [action] Ms Okafor", "# demo: [action] [as shop] Ms Okafor", 1)
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"system", "other"}, Files: map[string]string{"system": "system.mmd", "other": "other.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	diagrams := []Diagram{{Name: "system", Source: system}, {Name: "other", Source: other}}
	s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: diagrams})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	lit := func() string {
		got, err := s.page.Evaluate(`() => [...new Set([...document.querySelectorAll('.surface-diagram .grid span')].filter((e) => /k-(coord|ok|told)/.test(e.className) && /[─│>┌┐└┘├┤┬┴┼╌╎]/.test(e.textContent)).map((e) => e.className.match(/k-(coord|ok|told)/)[1]))].sort().join(',')`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(string)
	}
	// The request: every box of the map is there, the one the scenario never
	// talks to among them, and the request goes along the shop's line.
	req := tl.Segments[1]
	got := shown(t, s, req.Start+0.2*DefaultPace.Exchange)
	for _, box := range []string{"shop", "parcels", "parcels-db", "address", "Monthly reports"} {
		if !strings.Contains(got["diagram"], box) {
			t.Errorf("the map has no %q:\n%s", box, got["diagram"])
		}
	}
	if lit() != "coord" {
		t.Errorf("as the request goes out, the lines lit: %q", lit())
	}
	// The selection: what the scenario found came along the system's own
	// line, and the cue's line is lit as told.
	sel := tl.Segments[3]
	shown(t, s, sel.Start+0.4)
	if lit() != "ok,told" {
		t.Errorf("as the selection plays, the lines lit: %q", lit())
	}
	// The cue went to the other diagram.
	if got = shown(t, s, tl.Segments[5].Start+0.1); !strings.Contains(got["diagram"], "warehouse") || strings.Contains(got["diagram"], "Monthly reports") {
		t.Errorf("after [diagram other]:\n%s", got["diagram"])
	}

	// Two diagrams side by side: both are drawn, and what a step found is on
	// the one that has its box.
	two := strings.Replace(src, "[diagram other] [speed 4x]", "[diagram system + other] [speed 4x]", 1)
	script, err = ParseScript("features/hold.demo.feature", []byte(two), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl2 := Cut(take, script, DefaultPace)
	s2, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl2, Diagrams: diagrams})
	if err != nil {
		t.Fatal(err)
	}
	got = shown(t, s2, tl2.Segments[5].Start+0.1)
	s2.close()
	if !strings.Contains(got["diagram"], "warehouse") || !strings.Contains(got["diagram"], "Monthly reports") {
		t.Errorf("after [diagram system + other], both diagrams:\n%s", got["diagram"])
	}
	// The picture shows two things at the most: two diagrams beside a screen
	// make no film.
	three := strings.Replace(two, "[diagram system + other]", "[show browser + diagram] [diagram system + other]", 1)
	script, _ = ParseScript("features/hold.demo.feature", []byte(three), st.known())
	if _, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace), Diagrams: diagrams}); err == nil || !strings.Contains(err.Error(), "two things at the most") {
		t.Errorf("two diagrams beside a browser: %v", err)
	}

	// What a cue names is in its diagram, and a diagram is a flowchart.
	bad := strings.Replace(src, "[parcels-db --> reports]", "[parcels-db --> nowhere]", 1)
	script, _ = ParseScript("features/hold.demo.feature", []byte(bad), st.known())
	if _, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace), Diagrams: diagrams}); err == nil || !strings.Contains(err.Error(), "the diagram system has no line from parcels-db to nowhere") {
		t.Errorf("a cue that lights a line there is not: %v", err)
	}
	if _, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: []Diagram{{Name: "system", Source: "flowchart LR\n  a --> "}}}); err == nil || !strings.Contains(err.Error(), "the diagram system cannot be read") {
		t.Errorf("a diagram that is no Mermaid: %v", err)
	}
}

// An upright video (a phone's) is the same stage on a page that is taller than
// it is wide: its short side is the wide video's, a map that is too wide for it
// is laid out from top to bottom, what stood side by side stands one over the
// other, and nothing is wider than the page.
func TestAnUprightVideo(t *testing.T) {
	ctx := context.Background()
	system := "flowchart LR\n  shop([shop]) --> parcels\n  parcels --> parcels-db[(parcels-db)]\n  parcels -.-> address\n  parcels-db --> reports[Monthly reports]\n  shop --> reports\n"
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [as shop] Ms Okafor", 1)
	// The same, with a picture of two surfaces.
	beside := strings.Replace(src, "# demo: [speed 4x]", "# demo: [show terminal + diagram] [speed 4x]", 1)
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"system"}, Files: map[string]string{"system": "system.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	take := holdTake()
	diagrams := []Diagram{{Name: "system", Source: system}}
	// Where each of the map's boxes is named, by the line of the map it is on,
	// and how the picture is laid out.
	const look = `() => {
		const grid = document.querySelector('.surface-diagram .grid');
		const lines = grid.innerText.split('\n'), at = {};
		for (const name of ['shop', 'parcels', 'parcels-db', 'address', 'Monthly reports']) at[name] = lines.findIndex((l) => new RegExp('[─═╌] ' + name + ' [─═╌]').test(l));
		const box = (sel) => { const el = document.querySelector(sel); if (!el || el.hidden || el.closest('[hidden]')) return null; const r = el.getBoundingClientRect(); return r.width ? { left: r.left, right: r.right, top: r.top, bottom: r.bottom } : null; };
		return { at, page: [innerWidth, innerHeight], map: box('.surface-diagram .grid'), terminal: box('.surface-terminal .term'), letters: parseFloat(getComputedStyle(grid).fontSize), subtitle: box('.subtitle p'),
			call: box('.surface-api .ap'), sent: box('.surface-api .ap-sent'), seen: box('.surface-api .ap-seen'), said: box('.subtitle') };
	}`
	see := func(src, size, look2 string, at func(tl *Timeline) float64) map[string]any {
		t.Helper()
		st := st
		st.Size = size
		script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
		if err != nil || len(script.Problems) > 0 {
			t.Fatal(err, script.Problems)
		}
		tl := CutWith(take, script, DefaultPace, Style{Look: look2, Move: 0.9, Transition: 0.5, Card: "blur"})
		s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: diagrams})
		if err != nil {
			t.Fatal(err)
		}
		defer s.close()
		if _, err := s.seek(time.Duration(at(tl) * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(look)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	request := func(tl *Timeline) float64 {
		for _, seg := range tl.Segments {
			if seg.Kind == "step" {
				return seg.End - 0.1
			}
		}
		return 0
	}
	both := func(tl *Timeline) float64 {
		for _, seg := range tl.Segments {
			if len(seg.Show) == 2 {
				return seg.End - 0.05
			}
		}
		t.Fatal("no picture of two surfaces")
		return 0
	}
	for _, look2 := range []string{LookSet, LookFlat} {
		// A wide video: the map from left to right, on a page 720 high.
		wide := see(src, "1920x1080", look2, request)
		at := wide["at"].(map[string]any)
		if page := wide["page"].([]any); num(page[0]) != 1280 || num(page[1]) != 720 {
			t.Errorf("%s: a wide video's page: %v", look2, page)
		}
		if num(at["shop"]) < 0 || num(at["shop"]) != num(at["parcels"]) {
			t.Errorf("%s: a wide video's map, the lines its boxes are on: %v", look2, at)
		}
		// An upright one: a page 720 wide, the map from top to bottom, as wide
		// as the page at the most, its letters larger than the wide layout's
		// would be there.
		up := see(src, "1080x1920", look2, request)
		at = up["at"].(map[string]any)
		if page := up["page"].([]any); num(page[0]) != 720 || num(page[1]) != 1280 {
			t.Errorf("%s: an upright video's page: %v", look2, page)
		}
		if !(num(at["shop"]) >= 0 && num(at["shop"]) < num(at["parcels"]) && num(at["parcels"]) < num(at["parcels-db"]) && num(at["parcels-db"]) == num(at["address"]) && num(at["address"]) < num(at["Monthly reports"])) {
			t.Errorf("%s: an upright video's map, the lines its boxes are on: %v", look2, at)
		}
		m := up["map"].(map[string]any)
		if num(m["left"]) < 0 || num(m["right"]) > 720 || num(up["letters"]) < 9 {
			t.Errorf("%s: an upright video's map from %v to %v of a page 720 wide, its letters %v", look2, m["left"], m["right"], up["letters"])
		}
		if sub := up["subtitle"].(map[string]any); num(sub["left"]) < 0 || num(sub["right"]) > 720 {
			t.Errorf("%s: an upright video's subtitle from %v to %v", look2, sub["left"], sub["right"])
		}
		// With a camera the request's window stands under the map: what came
		// back is under what was sent there, where a wide video has the two
		// side by side, and the window ends over the subtitle.
		if look2 == LookSet {
			pane := func(of map[string]any, name string) map[string]any {
				t.Helper()
				m, ok := of[name].(map[string]any)
				if !ok {
					t.Fatalf("%s: no %s of the request's window: %v", look2, name, of)
				}
				return m
			}
			if sent, seen := pane(wide, "sent"), pane(wide, "seen"); num(seen["left"]) < num(sent["right"])-1 {
				t.Errorf("a wide video's request: what was sent %v, what came back %v, want side by side", sent, seen)
			}
			sent, seen, call, m := pane(up, "sent"), pane(up, "seen"), pane(up, "call"), pane(up, "map")
			if num(seen["top"]) < num(sent["bottom"])-1 || num(call["top"]) < num(m["bottom"]) || num(call["bottom"]) > num(pane(up, "said")["top"]) || num(call["left"]) < 0 || num(call["right"]) > 720 {
				t.Errorf("an upright video's request: what was sent %v, what came back %v, in a window %v under a map %v", sent, seen, call, m)
			}
		}
		// Two surfaces: one over the other, each in the page. The map has
		// less room there, and is laid out the way that leaves its letters
		// larger in it: from left to right.
		two := see(beside, "1080x1920", look2, both)
		if at := two["at"].(map[string]any); num(at["shop"]) < 0 || num(at["shop"]) != num(at["parcels"]) {
			t.Errorf("%s: the map beside a terminal in an upright video, the lines its boxes are on: %v", look2, at)
		}
		term, m2 := two["terminal"], two["map"]
		if term == nil || m2 == nil {
			t.Fatalf("%s: two surfaces in an upright video: the terminal %v, the map %v", look2, term, m2)
		}
		tr, mr := term.(map[string]any), m2.(map[string]any)
		if (num(tr["bottom"]) > num(mr["top"]) && num(mr["bottom"]) > num(tr["top"])) || num(tr["left"]) < 0 || num(tr["right"]) > 720 || num(mr["left"]) < 0 || num(mr["right"]) > 720 {
			t.Errorf("%s: two surfaces in an upright video: the terminal %v, the map %v", look2, tr, mr)
		}
	}
}

// A cue has the window of what a step sent stand at the diagram's right, in
// a wide video: the two side by side, neither over the other, the diagram
// drawn in the room it has left, and in the window what came back under what
// was sent. At its left and over it are the same, the other way round. An
// upright video has no room at the side, and keeps it under.
func TestTheWindowStandsBesideTheDiagram(t *testing.T) {
	ctx := context.Background()
	system := "flowchart LR\n  shop([shop]) --> parcels\n  parcels --> parcels-db[(parcels-db)]\n  parcels -.-> address\n  parcels-db --> reports[Monthly reports]\n"
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"system"}, Files: map[string]string{"system": "system.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	take := holdTake()
	see := func(size, where string) map[string]map[string]any {
		t.Helper()
		src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [as shop] [window "+where+"] Ms Okafor", 1)
		script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
		if err != nil || len(script.Problems) > 0 {
			t.Fatal(err, script.Problems)
		}
		st := st
		st.Size = size
		tl := CutWith(take, script, DefaultPace, Style{Look: LookSet, Move: 0.9, Transition: 0.5, Card: "blur", Mapped: true})
		s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: []Diagram{{Name: "system", Source: system}}})
		if err != nil {
			t.Fatal(err)
		}
		defer s.close()
		var at float64
		for _, seg := range tl.Segments {
			if seg.Kind == "step" {
				at = seg.End - 0.1
				break
			}
		}
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const box = (sel) => { const el = document.querySelector(sel); if (!el || el.hidden || el.closest('[hidden]')) return { none: true }; const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom }; };
			return { board: box('.surface-diagram'), map: box('.surface-diagram .grid'), call: box('.surface-api .ap'), sent: box('.surface-api .ap-sent'), seen: box('.surface-api .ap-seen'), page: { right: innerWidth, bottom: innerHeight } };
		}`)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for k, v := range got.(map[string]any) {
			out[k], _ = v.(map[string]any)
		}
		return out
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	wide := see("1920x1080", "right")
	board, m, call, sent, seen := wide["board"], wide["map"], wide["call"], wide["sent"], wide["seen"]
	if call["none"] == true || num(call["left"]) < num(board["right"]) || num(call["right"]) > num(wide["page"]["right"]) || num(call["top"]) > num(board["bottom"]) {
		t.Errorf("a wide video: the window %v, want it at the right of the diagram's board %v", call, board)
	}
	if num(m["left"]) < num(board["left"]) || num(m["right"]) > num(board["right"]) {
		t.Errorf("a wide video: the map %v does not fit its board %v", m, board)
	}
	if num(seen["top"]) < num(sent["bottom"])-1 {
		t.Errorf("a wide video: what came back %v is not under what was sent %v", seen, sent)
	}
	left := see("1920x1080", "left")
	if board, call, m := left["board"], left["call"], left["map"]; call["none"] == true || num(call["right"]) > num(board["left"]) || num(call["left"]) < 0 || num(call["top"]) > num(board["bottom"]) || num(m["left"]) < num(board["left"]) || num(m["right"]) > num(board["right"]) {
		t.Errorf("a wide video: the window %v, want it at the left of the diagram's board %v, with the map %v in it", call, board, m)
	}
	top := see("1920x1080", "top")
	if board, call := top["board"], top["call"]; call["none"] == true || num(call["bottom"]) > num(board["top"]) || num(call["top"]) < 0 {
		t.Errorf("a wide video: the window %v, want it over the diagram's board %v", call, board)
	}
	bottom := see("1920x1080", "bottom")
	if board, call := bottom["board"], bottom["call"]; call["none"] == true || num(call["top"]) < num(board["bottom"]) {
		t.Errorf("a wide video: the window %v, want it under the diagram's board %v", call, board)
	}
	up := see("1080x1920", "right")
	if board, call := up["board"], up["call"]; call["none"] == true || num(call["top"]) < num(board["bottom"]) {
		t.Errorf("an upright video: the window %v, want it under the diagram's board %v", call, board)
	}
}

// A project's sequence diagram is drawn too: who takes part, each with its
// line, and the messages in the diagram's order. A step lights the message
// that fits what it sent or found; a message the film has not come to is dim,
// and one it has shown stays.
func TestAProjectsSequenceDiagram(t *testing.T) {
	ctx := context.Background()
	seq := "sequenceDiagram\n  actor shop\n  participant parcels\n  participant db as parcels-db\n  participant address\n" +
		"  shop->>parcels: hold the parcel\n  parcels->>address: where is it going?\n  parcels->>db: keep the hold\n  Note over parcels: a note is not drawn\n  parcels-->>shop: the parcel, held\n  db-)parcels: never shown by this demo\n"
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [as shop] Ms Okafor", 1)
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"holding"}, Files: map[string]string{"holding": "holding.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: []Diagram{{Name: "holding", Source: seq}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// The text of the diagram's characters of a kind: what is lit, what is dim.
	of := func(kind string) string {
		got, err := s.page.Evaluate(`(kind) => [...document.querySelectorAll('.surface-diagram .grid span.k-' + kind)].map((e) => e.textContent).join('').replace(/[^A-Za-z?,' ]+/g, ' ').replace(/ +/g, ' ').trim()`, kind)
		if err != nil {
			t.Fatal(err)
		}
		return got.(string)
	}
	each := DefaultPace.Exchange
	req := tl.Segments[1]
	got := shown(t, s, req.Start+0.1*each)
	for _, who := range []string{"shop", "parcels", "parcels-db", "address"} {
		if !strings.Contains(got["diagram"], who) {
			t.Errorf("the sequence diagram has no %q:\n%s", who, got["diagram"])
		}
	}
	if strings.Contains(got["diagram"], "a note is not drawn") {
		t.Errorf("a note was drawn:\n%s", got["diagram"])
	}
	// The request goes out; nothing else has happened yet.
	if lit, dim := of("coord"), of("dim"); !strings.Contains(lit, "hold the parcel") || !strings.Contains(dim, "keep the hold") || !strings.Contains(dim, "the parcel, held") {
		t.Errorf("as the request goes out: lit %q, dim %q", lit, dim)
	}
	// Its answer comes back along the message that answers it.
	shown(t, s, req.Start+0.5*each)
	if ok := of("ok"); !strings.Contains(ok, "the parcel, held") {
		t.Errorf("as the answer comes back: %q", ok)
	}
	// The call the mock received is the message to it.
	shown(t, s, req.Start+each+0.2*each)
	if ok := of("ok"); !strings.Contains(ok, "where is it going?") {
		t.Errorf("the call the mock received: %q", ok)
	}
	// The selection found the row: the message to the database; the messages
	// shown before it stay, and the one the demo never shows stays dim.
	sel := tl.Segments[3]
	shown(t, s, sel.Start+0.4)
	if ok, past, dim := of("ok"), of("sub"), of("dim"); !strings.Contains(ok, "keep the hold") || !strings.Contains(past, "hold the parcel") || !strings.Contains(dim, "never shown by this demo") {
		t.Errorf("as the selection plays: lit %q, shown before %q, dim %q", ok, past, dim)
	}
}

// [hold response]: a step shows what it sent, and what came back shows with
// the step after it, which is where its cue says what the answer is.
func TestAResponseIsHeldForTheNextStep(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [hold response] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	var sel, check Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 3 {
			sel = seg
		}
		if seg.Kind == "step" && seg.Step == 4 {
			check = seg
		}
	}
	if !sel.HoldResponse || check.End == 0 {
		t.Fatalf("the selection holds its response, and the check follows it: %+v, %+v", sel, check)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// To the end of the selection, and while the picture holds after it: what
	// was asked, and nothing of what was found.
	for _, at := range []float64{sel.Start + 0.9*(sel.End-sel.Start), (sel.End + check.Start) / 2, check.Start + 0.05*(check.End-check.Start)} {
		got := shown(t, s, at)
		if !strings.Contains(got["sent"], "select parcels.holds") || got["seen"] != "" || strings.Contains(got["diagram"], "1 row") {
			t.Errorf("at %.2f, before the answer is shown: %v", at, got)
		}
	}
	// With the check, it is shown.
	if got := shown(t, s, check.Start+0.9*(check.End-check.Start)); !strings.Contains(got["seen"], "1 row") {
		t.Errorf("with the step after it: %v", got)
	}
	if got := shown(t, s, tl.Duration); !strings.Contains(got["seen"], "1 row") || !strings.Contains(got["diagram"], "1 row") {
		t.Errorf("at the end: %v", got)
	}
}

// [mark box text]: a cue writes in a box the scenario does not talk to, once
// its step is over, and what it wrote stays. A box its diagram has not makes
// no film.
func TestACueWritesInABox(t *testing.T) {
	ctx := context.Background()
	system := "flowchart LR\n  shop --> parcels\n  parcels --> parcels-db[(parcels-db)]\n  parcels-db -.-> reports\n"
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [mark reports ✅ ✓ sent] [2s] The depot's", 1)
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"system"}, Files: map[string]string{"system": "system.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	sel := tl.Segments[3]
	if len(tl.Marks) != 1 || tl.Marks[0].Box != "reports" || tl.Marks[0].Text != "✅ ✓ sent" || tl.Marks[0].At != sel.End {
		t.Fatalf("the mark is there when its step is over: %+v, the step ends at %v", tl.Marks, sel.End)
	}
	diagrams := []Diagram{{Name: "system", Source: system}}
	s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Diagrams: diagrams})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if got := shown(t, s, sel.Start+0.5); strings.Contains(got["diagram"], "sent") {
		t.Errorf("while its step plays, the box has nothing yet:\n%s", got["diagram"])
	}
	if got := shown(t, s, tl.Duration); !strings.Contains(got["diagram"], "✅") || !strings.Contains(got["diagram"], "✓ sent") {
		t.Errorf("after its step, to the end:\n%s", got["diagram"])
	}
	// An emoji takes two of the grid's cells: the lines of a box with one in
	// it are as long as the others'.
	width, err := s.page.Evaluate(`() => { const r = document.createRange(), pre = document.querySelector('.surface-diagram .grid'); const lines = pre.innerText.split('\n'); const w = (text) => { const span = document.createElement('span'); span.style.cssText = 'font:inherit;white-space:pre;visibility:hidden;position:absolute'; span.innerHTML = text; pre.appendChild(span); const v = span.getBoundingClientRect().width; span.remove(); return v; }; const html = pre.innerHTML.split('\n'); const i = html.findIndex((l) => l.includes('wide')); return [w(html[i]), w(html[i - 1])]; }`)
	if err != nil {
		t.Fatal(err)
	}
	// To half a pixel: a font's own rounding differs by less from one machine
	// to the next, and an edge out of line is off by a cell, some ten pixels.
	w, _ := width.([]any)
	px := func(v any) float64 {
		switch v := v.(type) {
		case float64:
			return v
		case int:
			return float64(v)
		}
		return math.NaN()
	}
	if len(w) != 2 || !(math.Abs(px(w[0])-px(w[1])) < 0.5) {
		t.Errorf("the line with an emoji is %v wide, and the one above it %v", w, width)
	}
	bad := strings.Replace(src, "[mark reports", "[mark warehouse", 1)
	script, _ = ParseScript("features/hold.demo.feature", []byte(bad), st.known())
	if _, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace), Diagrams: diagrams}); err == nil || !strings.Contains(err.Error(), "the diagram system has no box warehouse") {
		t.Errorf("a mark in a box there is not: %v", err)
	}
}

// The terminal, a module of the pack's: a request is the curl command that
// makes it, typed as the step plays, and what came back is printed when the
// film shows it, so a held response stays out of it too.
func TestTheTerminalTypesTheSteps(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show terminal + diagram] [hold response] Ms Okafor", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	var put, sel Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 2 {
			put = seg
		}
		if seg.Kind == "step" && seg.Step == 3 {
			sel = seg
		}
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	command := "$ curl -X PUT 'http://localhost:8080/api/parcels/PX-1/hold' \\\n    -H 'Content-Type: application/json' \\\n    -d '{\"until\":\"2026-11-27T18:00:00Z\",\"reason\":\"Recipient is away\"}'"
	// As the step begins, the command is being typed.
	if got := shown(t, s, put.Start+0.02*(put.End-put.Start)); !strings.HasPrefix(got["terminal"], "$ curl") || strings.Contains(got["terminal"], "hold'") || got["diagram"] == "" {
		t.Errorf("the command, as it is typed, beside the diagram: %v", got)
	}
	// Typed, and what came back held.
	if got := shown(t, s, put.Start+0.45*(put.End-put.Start)); !strings.Contains(got["terminal"], command) || strings.Contains(got["terminal"], "HTTP/1.1") {
		t.Errorf("the command, and no answer yet:\n%s", got["terminal"])
	}
	// The call the system made to a mock is a remark.
	if got := shown(t, s, put.Start+0.95*(put.End-put.Start)); !strings.Contains(got["terminal"], "# address: GET /v1/postcodes/DE/10115") || strings.Contains(got["terminal"], "HTTP/1.1") {
		t.Errorf("what the system called, and still no answer:\n%s", got["terminal"])
	}
	// With the step after it, what came back is printed, and what the
	// scenario looked at is a remark with what was there.
	got := shown(t, s, sel.Start+0.34*(sel.End-sel.Start))
	for _, want := range []string{command + "\nHTTP/1.1 200 OK\n{\n  \"reference\": \"PX-1\",", "# parcels-db: select parcels.holds where parcel_ref = PX-1"} {
		if !strings.Contains(got["terminal"], want) {
			t.Errorf("with the step after it, the terminal has no %q:\n%s", want, got["terminal"])
		}
	}
	if strings.Contains(got["terminal"], "1 row") {
		t.Errorf("what the selection found, before the film shows it:\n%s", got["terminal"])
	}
	// A terminal scrolls: its last lines are the ones it shows.
	got = shown(t, s, sel.Start+0.9*(sel.End-sel.Start))
	if !strings.Contains(got["terminal"], "1 row\n[\n  {\n    \"parcel_ref\": \"PX-1\",") || strings.HasPrefix(got["terminal"], "$ curl") {
		t.Errorf("what the selection found, at the terminal's end:\n%s", got["terminal"])
	}
}

// The table, a module of the pack's: what a step found in a database is a
// window with what it asked and the rows that came back, a column for each
// of theirs. A cue shows it ([show table]); in a look with a camera it also
// stands under the diagram while a selection plays, in place of the API
// call's window, which has a request there; and none of the windows there
// covers another.
func TestTheTableShowsWhatASelectionFound(t *testing.T) {
	read := func(s *studio, at float64) map[string]any {
		t.Helper()
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const on = (el) => !!el && !el.hidden && !el.closest('[hidden]') && getComputedStyle(el.closest('.surface')).opacity > 0.5;
			const all = (sel) => [...document.querySelectorAll('.surface-table ' + sel)].filter(on).map((e) => e.textContent);
			const box = (sel) => { const el = document.querySelector(sel); return on(el) ? el.getBoundingClientRect() : null; };
			const boxes = ['.surface-diagram', '.surface-api .ap', '.surface-sent .said', '.surface-seen .said', '.surface-table .tb'].map(box).filter((b) => b);
			let covered = 0;
			for (const a of boxes) for (const b of boxes) if (a !== b && a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1) covered++;
			return {
				peer: all('.tb-peer').join(), count: all('.tb-count').join(), ask: all('.tb-ask').join(), columns: all('th:not(.tb-rest)').join('|'), cells: all('tbody td:not(.tb-rest)').join('|'),
				by: all('td.tb-by').join('|'), sent: on(document.querySelector('.surface-sent .said')), seen: on(document.querySelector('.surface-seen .said')),
				table: on(document.querySelector('.surface-table .tb')), covered,
				api: on(document.querySelector('.surface-api .ap')), method: (document.querySelector('.surface-api .ap-method') || {}).textContent || '', status: (document.querySelector('.surface-api .ap-status') || {}).textContent || '',
				// The diagram is no larger than its board.
				fits: (() => {
					const board = box('.surface-diagram');
					if (!board) return true;
					const grid = document.querySelector('.surface-diagram .grid').getBoundingClientRect();
					return grid.top >= board.top && grid.bottom <= board.bottom && grid.left >= board.left && grid.right <= board.right;
				})(),
			};
		}`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	step := func(tl *Timeline, n int) Segment {
		for _, seg := range tl.Segments {
			if seg.Kind == "step" && seg.Step == n {
				return seg
			}
		}
		t.Fatalf("no segment of step %d", n)
		return Segment{}
	}
	take := holdTake()
	// More came back than the take has of it.
	take.Steps[3].Exchanges[0].Seen = &core.Message{Title: "3 rows", MediaType: "application/json", Body: `[{"parcel_ref":"PX-1","until":"2026-11-27T18:00:00Z","days":3,"note":null},{"parcel_ref":"PX-1","until":"2026-12-04T18:00:00Z","days":7,"note":"again"}]`}

	// A cue shows it, alone.
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [2s] [show table] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	sel := step(tl, 3)
	got := read(s, sel.Start+0.95*(sel.End-sel.Start))
	s.close()
	for key, want := range map[string]string{
		"peer": "parcels-db", "count": "3 rows", "ask": "select parcels.holds where parcel_ref = PX-1",
		"columns": "|parcel_ref|until|days|note", "by": "PX-1|PX-1",
		"cells": "1|PX-1|2026-11-27T18:00:00Z|3|null|2|PX-1|2026-12-04T18:00:00Z|7|again|…|1 more",
	} {
		if got[key] != want {
			t.Errorf("the table's %s: %q, want %q", key, got[key], want)
		}
	}

	// With a camera, nothing said: the request has the API call's window
	// under the diagram, once, and the selection the table in its place.
	plain, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Settings{}.known())
	if err != nil || len(plain.Problems) > 0 {
		t.Fatal(err, plain.Problems)
	}
	st := Settings{}
	tl = CutWith(take, plain, DefaultPace, st.style())
	s, err = openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	put := step(tl, 2)
	if got := read(s, put.Start+put.Lead+0.4*(put.End-put.Start-put.Lead)); got["api"] != true || got["method"] != "PUT" || got["sent"] != false || got["seen"] != false || got["table"] != false || fmt.Sprint(got["covered"]) != "0" || got["fits"] != true {
		t.Errorf("a request, under the diagram: %v", got)
	}
	sel = step(tl, 3)
	if got := read(s, sel.Start+sel.Lead+0.95*(sel.End-sel.Start-sel.Lead)); got["api"] != false || got["sent"] != false || got["seen"] != false || got["table"] != true || got["count"] != "3 rows" || fmt.Sprint(got["covered"]) != "0" || got["fits"] != true {
		t.Errorf("a selection, under the diagram: %v", got)
	}
}

// A desktop app is its windows on the stage, and nothing of the screen
// around them: the take says where they are in each picture, and the stage
// shows the part of the screen they are ever in, so that a dialog that comes
// changes nothing of the picture's size. The pointer is the stage's to draw
// there too.
func TestADesktopAppIsItsWindows(t *testing.T) {
	footage := t.TempDir()
	file := filepath.Base(drawnScreen(t, footage, "desktop"))
	const feature = `Feature: f
  Scenario: s
    # demo: The clerk registers the parcel.
    When the "Register" button is clicked in the depot app
`
	script, err := ParseScript("f.demo.feature", []byte(feature), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	// The screen is 1280 by 720. The app's window is there from the start,
	// and a dialog comes over its corner, and beyond it.
	window, dialog := [4]int{300, 150, 640, 420}, [4]int{800, 400, 300, 200}
	take := &Take{
		Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Steps: []TakeStep{{Keyword: "When", Text: `the "Register" button is clicked in the depot app`, Line: 4, Pack: "desktop-linux", Status: "passed", Start: 0, End: 2}},
		Footage: []Shot{
			{Surface: "desktop", File: file, At: 0.05, Screens: [][4]int{window}, Pointer: []int{320, 170}},
			{Surface: "desktop", File: file, At: 1.6, Screens: [][4]int{dialog, window}, Pointer: []int{900, 500}},
		},
	}
	tl := Cut(take, script, DefaultPace)
	var step Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" {
			step = seg
		}
	}
	if !slices.Equal(step.Show, []string{"desktop"}) {
		t.Fatalf("the step shows %v, want the desktop", step.Show)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	read := func(run float64) []float64 {
		t.Helper()
		at := step.Start + (run-step.From)/(step.To-step.From)*(step.End-step.Start)
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const c = document.querySelector('.surface-desktop canvas'), ctx = c.getContext('2d'), p = document.querySelector('.surface-desktop .pointer');
			const there = (x, y) => ctx.getImageData(x, y, 1, 1).data[3] > 200 ? 1 : 0;
			// In the window, beside both, where the dialog comes, and at the window's very corner.
			return [c.width, c.height, there(100, 100), there(700, 100), there(700, 350), there(1, 1), p.hidden ? 0 : 1, parseFloat(p.style.left) || 0, parseFloat(p.style.top) || 0];
		}`)
		if err != nil {
			t.Fatal(err)
		}
		var out []float64
		for _, v := range got.([]any) {
			switch x := v.(type) {
			case int:
				out = append(out, float64(x))
			case float64:
				out = append(out, x)
			}
		}
		return out
	}
	// The part of the screen the two are ever in: 800 by 450, from the
	// window's corner.
	if got := read(0.4); !slices.Equal(got[:6], []float64{800, 450, 1, 0, 0, 0}) {
		t.Errorf("the window alone: %v, want an 800 by 450 picture with the window in it, nothing beside it or where the dialog comes, and a round corner", got[:6])
	}
	got := read(1.95)
	if !slices.Equal(got[:6], []float64{800, 450, 1, 0, 1, 0}) {
		t.Errorf("with the dialog: %v, want the same picture with the dialog in it too", got[:6])
	}
	if got[6] != 1 || math.Abs(got[7]-75) > 0.01 || math.Abs(got[8]-(500.0-150)/450*100) > 0.01 {
		t.Errorf("the pointer: shown %v at %v%%, %v%% of the picture, want 75%%, 77.78%%", got[6], got[7], got[8])
	}
}

// A folding phone is drawn as it is folded, which the run says with each
// picture of its screen, in its own surface: one body of two halves about
// the hinge, the left one over the right one shut (its outer screen, on that
// half's back, facing out), both turned a little toward each other partly
// open, and both flat unfolded. The hand is on the screen it touches: the
// outer one, then the half it touches.
func TestAFoldingPhoneIsDrawnAsItIsFolded(t *testing.T) {
	footage := t.TempDir()
	states := []struct {
		name string
		w, h int
		fold string
		tap  [2]int
	}{{"shut", 1080, 2424, "closed", [2]int{300, 500}}, {"half", 2076, 2152, "half", [2]int{300, 500}}, {"open", 2076, 2152, "open", [2]int{1700, 500}}}
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true}
	tl := &Timeline{Look: LookFlat, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
	for i, d := range states {
		from := float64(4 * i)
		file := filepath.Base(drawnScreenOf(t, footage, d.name, d.w, d.h))
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4 + i, Pack: "mobile-android", Status: "passed", Start: from, End: from + 4, Surface: "foldable"})
		take.Footage = append(take.Footage,
			Shot{Surface: "foldable", File: file, At: from, Folds: []string{d.fold}},
			Shot{Surface: "foldable", File: file, At: from + 2, Pointer: []int{d.tap[0], d.tap[1]}, Presses: i + 1, Folds: []string{d.fold}})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: from, End: from + 4, Show: []string{"foldable"}})
	}
	tl.Duration = float64(4 * len(states))
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	type body struct {
		Class         string
		Left, Right   string
		Right0, Left0 bool
		Hands         []bool
		W, H          float64
	}
	look := func(i int) body {
		t.Helper()
		if _, err := s.seek(time.Duration((float64(4*i) + 2.05) * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		// The hands, in the order of the screens: the right half's, the left
		// half's, the outer one's.
		got, err := s.page.Evaluate(`() => {
			const p = document.querySelector('.surface-foldable .phone'), style = getComputedStyle(p);
			const hand = (q) => !p.querySelector(q + ' .hand').hidden;
			return JSON.stringify({ class: p.className, left: style.getPropertyValue('--swing-l').trim(), right: style.getPropertyValue('--swing-r').trim(),
				hands: [hand('.fold-right > .phone-front'), hand('.fold-left > .phone-front'), hand('.fold-back')],
				w: p.offsetWidth, h: p.offsetHeight });
		}`)
		if err != nil {
			t.Fatal(err)
		}
		var b body
		if err := json.Unmarshal([]byte(got.(string)), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	shut, half, open := look(0), look(1), look(2)
	for _, c := range []struct {
		name        string
		got         body
		left, right string
		hands       []bool
	}{
		{"shut", shut, "180.000deg", "0.000deg", []bool{false, false, true}},
		{"partly open", half, "7.000deg", "7.000deg", []bool{false, true, false}},
		{"unfolded", open, "0.000deg", "0.000deg", []bool{true, false, false}},
	} {
		if c.got.Class != "phone fold" || c.got.Left != c.left || c.got.Right != c.right || !slices.Equal(c.got.Hands, c.hands) {
			t.Errorf("%s: class %q, halves turned %s and %s, hands %v; want a folding phone, its halves turned %s and %s, hands %v",
				c.name, c.got.Class, c.got.Left, c.got.Right, c.got.Hands, c.left, c.right, c.hands)
		}
	}
	// Opened, it is as tall as shut (its hinge is), and about twice as wide.
	if math.Abs(open.H-shut.H) > 1 || open.W < 1.7*shut.W {
		t.Errorf("shut %.0f by %.0f, unfolded %.0f by %.0f: want it as tall, and near twice as wide", shut.W, shut.H, open.W, open.H)
	}
}

// Each corner of a screen is as round, next to its roundest, as its device
// says: an iPhone Duo's outer screen, shut, nearly square at its hinge (8
// points there, 59 at its free side), from the first picture of it, before the
// device said; its inner one, open, as round at every corner. A device that
// does not say has its screen as round at every corner.
func TestAScreensCornersAreAsItsDeviceSays(t *testing.T) {
	footage := t.TempDir()
	m := func(points float64) float64 { return points * 3 / 460 * 0.0254 }
	outer, inner := [4]float64{m(8), m(59), m(59), m(8)}, [4]float64{m(55), m(55), m(55), m(55)}
	devices := []struct {
		name, surface string
		w, h          int
		fold          string
		corners       [4]float64
	}{{"shut", "foldable", 1398, 2034, "closed", outer}, {"open", "foldable", 2853, 2007, "open", inner}, {"phone", "phone", 1179, 2556, "", [4]float64{}}}
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true}
	tl := &Timeline{Look: LookFlat, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
	for i, d := range devices {
		from := float64(4 * i)
		file := filepath.Base(drawnScreenOf(t, footage, d.name, d.w, d.h))
		var folds []string
		var corners [][4]float64
		if d.fold != "" {
			folds = []string{d.fold}
		}
		if d.corners != [4]float64{} {
			corners = [][4]float64{d.corners}
		}
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4 + i, Pack: "mobile-ios", Status: "passed", Start: from, End: from + 4, Surface: d.surface})
		// The first picture of each comes before its device said its corners.
		take.Footage = append(take.Footage,
			Shot{Surface: d.surface, File: file, At: from, Folds: folds},
			Shot{Surface: d.surface, File: file, At: from + 2, Folds: folds, Corners: corners})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: from, End: from + 4, Show: []string{d.surface}})
	}
	tl.Duration = float64(4 * len(devices))
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// The radii of a screen's glass, upper left, upper right, lower right and
	// lower left, in the page's pixels, at a moment.
	radii := func(at float64, surface, screen string) [4]float64 {
		t.Helper()
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`([surface, screen]) => {
			const c = getComputedStyle(document.querySelector('.surface-' + surface + ' .phone ' + screen + ' canvas'));
			return JSON.stringify([c.borderTopLeftRadius, c.borderTopRightRadius, c.borderBottomRightRadius, c.borderBottomLeftRadius].map(parseFloat));
		}`, []string{surface, screen})
		if err != nil {
			t.Fatal(err)
		}
		var r [4]float64
		if err := json.Unmarshal([]byte(got.(string)), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	near := func(a, b float64) bool { return math.Abs(a-b) <= 0.02*math.Max(a, b)+0.05 }
	for _, at := range []float64{0.5, 2.5} {
		r := radii(at, "foldable", ".fold-back > .phone-front")
		if r[1] <= 0 || !near(r[0], r[1]*8/59) || !near(r[3], r[2]*8/59) || !near(r[1], r[2]) {
			t.Errorf("shut, at %.1fs: the outer screen's corners are %v; want them at its hinge 8/59 of those at its free side", at, r)
		}
	}
	l, r := radii(6.5, "foldable", ".fold-left > .phone-front"), radii(6.5, "foldable", ".fold-right > .phone-front")
	if l[0] <= 0 || !near(l[0], l[3]) || !near(l[0], r[1]) || !near(r[1], r[2]) {
		t.Errorf("open: the inner screen's corners are %v and %v; want its four outer ones alike", l, r)
	}
	if p := radii(10.5, "phone", ".phone-front"); p[0] <= 0 || !near(p[0], p[1]) || !near(p[1], p[2]) || !near(p[2], p[3]) {
		t.Errorf("a phone that does not say: its screen's corners are %v; want them alike", p)
	}
}

// An unfolded phone's inner screen is one screen across its halves: where the
// halves' pictures meet, at the hinge, it has no crease, no line darker than
// the picture there.
func TestAnUnfoldedPhoneHasNoCrease(t *testing.T) {
	footage := t.TempDir()
	file := filepath.Base(drawnScreenOf(t, footage, "open", 2853, 2007))
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Steps:   []TakeStep{{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4, Pack: "mobile-ios", Status: "passed", Start: 0, End: 4, Surface: "foldable"}},
		Footage: []Shot{{Surface: "foldable", File: file, At: 0, Folds: []string{"open"}}}}
	tl := &Timeline{Look: LookFlat, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}, Duration: 4,
		Segments: []Segment{{Kind: "step", Step: 0, From: 0, To: 4, Start: 0, End: 4, Show: []string{"foldable"}}}}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if _, err := s.seek(2 * time.Second); err != nil {
		t.Fatal(err)
	}
	// Where the right half's picture begins, on the page: the hinge.
	got, err := s.page.Evaluate(`() => {
		const r = document.querySelector('.surface-foldable .fold-right > .phone-front canvas').getBoundingClientRect();
		return JSON.stringify([r.left, r.top, r.bottom, innerWidth]);
	}`)
	if err != nil {
		t.Fatal(err)
	}
	var at [4]float64
	if err := json.Unmarshal([]byte(got.(string)), &at); err != nil {
		t.Fatal(err)
	}
	img, err := s.shot()
	if err != nil {
		t.Fatal(err)
	}
	scale := float64(img.Bounds().Dx()) / at[3]
	hinge := int(at[0] * scale)
	// The picture's rows and the ground between them, from a fifth of the way
	// down to the bottom, either side of the hinge as far as a twentieth of the
	// screen's half.
	darkest, where := 255.0, image.Point{}
	near := int(float64(img.Bounds().Dx()) * 0.02)
	for y := int((at[1] + (at[2]-at[1])*0.2) * scale); y < int((at[2]-(at[2]-at[1])*0.05)*scale); y++ {
		for x := hinge - near; x <= hinge+near; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if l := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257; l < darkest {
				darkest, where = l, image.Pt(x, y)
			}
		}
	}
	if darkest < 200 {
		t.Errorf("unfolded, the screen has a line at its hinge: a pixel of %.0f at %v, where the picture is 228 or lighter", darkest, where)
	}
}

// A phone and a tablet are each drawn in their own surface, as the run's
// device said what it is, upright or on its side as the picture is. A device
// on its side is the device upright turned a quarter to its right, as large
// as it is upright, its buttons where they are on it; and the hand beside it
// is as large as a hand is.
func TestATabletAndADeviceOnItsSide(t *testing.T) {
	footage := t.TempDir()
	devices := []struct {
		name, surface string
		w, h          int
	}{{"phone", "phone", 592, 1280}, {"tablet", "tablet", 820, 1180}, {"tablet-side", "tablet", 1180, 820}, {"phone-side", "phone", 1280, 592}}
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true}
	tl := &Timeline{Look: LookFlat, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
	for i, d := range devices {
		from := float64(4 * i)
		file := filepath.Base(drawnScreenOf(t, footage, d.name, d.w, d.h))
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4 + i, Pack: "mobile-ios", Status: "passed", Start: from, End: from + 4, Surface: d.surface})
		take.Footage = append(take.Footage,
			Shot{Surface: d.surface, File: file, At: from},
			Shot{Surface: d.surface, File: file, At: from + 2, Pointer: []int{d.w / 4, d.h / 4}, Presses: i + 1})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: from, End: from + 4, Show: []string{d.surface}})
	}
	tl.Duration = float64(4 * len(devices))
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	type body struct {
		Class, Long, Turned string
		W, H                float64
		Keys                []string
		Hand, Side          float64
	}
	look := func(i int) body {
		t.Helper()
		// As the step touches: the hand is on the screen.
		if _, err := s.seek(time.Duration((float64(4*i) + 2.05) * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`(surface) => {
			const p = document.querySelector('.surface-' + surface + ' .phone'), svg = p.querySelector('.hand svg');
			const keys = [...p.querySelector('.phone-layer .key').parentElement.querySelectorAll('.key')].map((k) => k.getAttribute('style').split(':')[0]);
			const r = p.getBoundingClientRect();
			return JSON.stringify({ class: p.className, long: p.dataset.long, turned: getComputedStyle(p).getPropertyValue('--side').trim(), w: p.offsetWidth, h: p.offsetHeight, keys,
				hand: svg.getBoundingClientRect().width, side: Math.max(r.width, r.height) });
		}`, devices[i].surface)
		if err != nil {
			t.Fatal(err)
		}
		var b body
		if err := json.Unmarshal([]byte(got.(string)), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	phone, tablet, tabletSide, phoneSide := look(0), look(1), look(2), look(3)
	for _, c := range []struct {
		name, class, long, turned string
		got                       body
		keys                      []string
		upright, w                float64
	}{
		{"a phone upright", "phone", "0.1500", "0.000deg", phone, []string{"right", "left", "left"}, 0, 0},
		{"a tablet upright", "phone tablet", "0.2476", "0.000deg", tablet, []string{"top", "right", "right"}, 0, 0},
		{"a tablet on its side", "phone tablet", "0.2476", "90.000deg", tabletSide, []string{"top", "right", "right"}, tablet.H, tablet.W},
		{"a phone on its side", "phone", "0.1500", "90.000deg", phoneSide, []string{"right", "left", "left"}, phone.H, phone.W},
	} {
		if c.got.Class != c.class || c.got.Long != c.long || c.got.Turned != c.turned || !slices.Equal(c.got.Keys, c.keys) {
			t.Errorf("%s: class %q, long %q, turned %s, buttons on %v; want %q, %q, %s, %v", c.name, c.got.Class, c.got.Long, c.got.Turned, c.got.Keys, c.class, c.long, c.turned, c.keys)
		}
		// Turned, it is as large as it was upright.
		if c.upright > 0 && (math.Abs(c.got.W-c.upright) > 1 || math.Abs(c.got.H-c.w) > 1) {
			t.Errorf("%s: %.0f by %.0f, want %.0f by %.0f, as large as upright", c.name, c.got.W, c.got.H, c.upright, c.w)
		}
	}
	// Both are as tall as the room upright.
	if math.Abs(phone.H-tablet.H) > 1 {
		t.Errorf("upright, the phone is %.0f high and the tablet %.0f: want both as tall as the room", phone.H, tablet.H)
	}
	// The hand is as large beside a tablet, 25 cm long, as beside a phone,
	// 15 cm long, which it does not change.
	if beside, want := (tablet.Hand/tablet.Side)/(phone.Hand/phone.Side), 0.15/0.2476; math.Abs(beside/want-1) > 0.06 {
		t.Errorf("beside a tablet the hand is %.2f as large for the device's size as beside a phone, want %.2f", beside, want)
	}
}

// A device is as long as its screen says it is, where its device said how large its screen
// is: a wide folding phone (an iPhone Duo's, 77.2 by 112.3 mm shut) is shorter than a phone (an
// iPhone 16's, 65.1 by 141.1 mm), so the hand beside it is larger for its size.
func TestADeviceIsAsLongAsItsScreenSays(t *testing.T) {
	footage := t.TempDir()
	devices := []struct {
		name, surface string
		w, h          int
		fold          string
		size          [2]float64
	}{{"phone", "phone", 1179, 2556, "", [2]float64{0.0651, 0.1411}}, {"wide-fold", "foldable", 1398, 2034, "closed", [2]float64{0.0772, 0.1123}}}
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true}
	tl := &Timeline{Look: LookFlat, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}}
	for i, d := range devices {
		from := float64(4 * i)
		file := filepath.Base(drawnScreenOf(t, footage, d.name, d.w, d.h))
		var folds []string
		if d.fold != "" {
			folds = []string{d.fold}
		}
		sizes := [][2]float64{d.size}
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4 + i, Pack: "mobile-ios", Status: "passed", Start: from, End: from + 4, Surface: d.surface})
		take.Footage = append(take.Footage,
			Shot{Surface: d.surface, File: file, At: from, Folds: folds, Sizes: sizes},
			Shot{Surface: d.surface, File: file, At: from + 2, Pointer: []int{d.w / 4, d.h / 4}, Presses: i + 1, Folds: folds, Sizes: sizes})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: from, End: from + 4, Show: []string{d.surface}})
	}
	tl.Duration = float64(4 * len(devices))
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	type body struct {
		Long       string
		Hand, Side float64
	}
	look := func(i int) body {
		t.Helper()
		if _, err := s.seek(time.Duration((float64(4*i) + 2.05) * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		// The hand where the stage has no model of one, and the device's long
		// side upright (a folding phone shut: its hinge).
		got, err := s.page.Evaluate(`(surface) => {
			const p = document.querySelector('.surface-' + surface + ' .phone');
			const svg = [...p.querySelectorAll('.hand')].find((h) => !h.hidden).querySelector('svg'), r = p.getBoundingClientRect();
			return JSON.stringify({ long: p.dataset.long, hand: svg.getBoundingClientRect().width, side: r.height });
		}`, devices[i].surface)
		if err != nil {
			t.Fatal(err)
		}
		var b body
		if err := json.Unmarshal([]byte(got.(string)), &b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	phone, fold := look(0), look(1)
	// Each as long as its screen, with its rim: 2% of its length at each end.
	if phone.Long != "0.1470" || fold.Long != "0.1170" {
		t.Errorf("the phone is %s m long and the folding phone %s; want 0.1470 and 0.1170", phone.Long, fold.Long)
	}
	// Both as long as the room is high, the hand beside the folding phone as
	// many times larger for its length as the phone is longer.
	if beside, want := (fold.Hand/fold.Side)/(phone.Hand/phone.Side), 0.1470/0.1170; math.Abs(beside/want-1) > 0.06 {
		t.Errorf("beside the folding phone the hand is %.2f as large for its length as beside the phone, want %.2f", beside, want)
	}
}

// A hand works a phone on the stage, where the take has the finger apart
// from the phone's pictures: it is not there for what a step did with the
// camera off, it comes for a touch and is there, touching, as the step
// touches, and it goes again when it has nothing more to touch for a while.
func TestAHandWorksAPhone(t *testing.T) {
	footage := t.TempDir()
	file := filepath.Base(drawnScreen(t, footage, "phone"))
	const feature = `Feature: f
  Scenario: s
    # demo: [cut]
    Given the "Sign in" button is tapped in the courier app
    # demo: [action] The courier opens the parcel.
    When the "PX-1" list item is tapped in the courier app
    # demo: And marks it delivered.
    And the "Mark delivered" button is tapped in the courier app
`
	script, err := ParseScript("f.demo.feature", []byte(feature), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	step := func(line int, text string, start, end float64) TakeStep {
		return TakeStep{Keyword: "When", Text: text, Line: line, Pack: "mobile-android", Status: "passed", Start: start, End: end}
	}
	// The phone's picture is 592 by 1280.
	take := &Take{
		Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Steps: []TakeStep{
			step(4, `the "Sign in" button is tapped in the courier app`, 0, 1),
			step(6, `the "PX-1" list item is tapped in the courier app`, 1, 6),
			step(8, `the "Mark delivered" button is tapped in the courier app`, 6, 8),
		},
		Footage: []Shot{
			{Surface: "phone", File: file, At: 0.05},
			{Surface: "phone", File: file, At: 0.5, Pointer: []int{296, 1000}, Presses: 1},
			{Surface: "phone", File: file, At: 1.6, Pointer: []int{148, 320}, Presses: 2},
			{Surface: "phone", File: file, At: 6.8, Pointer: []int{296, 960}, Presses: 3},
		},
	}
	tl := Cut(take, script, DefaultPace)
	var opens, marks Segment
	for _, seg := range tl.Segments {
		switch {
		case seg.Kind == "step" && seg.Step == 1:
			opens = seg
		case seg.Kind == "step" && seg.Step == 2:
			marks = seg
		case seg.Kind == "step" && seg.Step == 0:
			t.Fatalf("the step the camera was off for has time in the video: %+v", seg)
		}
	}
	at := func(seg Segment, run float64) float64 {
		return seg.Start + (run-seg.From)/(seg.To-seg.From)*(seg.End-seg.Start)
	}
	if gap := at(marks, 6.8) - at(opens, 1.6); !(gap > 3.6) {
		t.Fatalf("the two touches are %.1f s apart in the video: the test wants them further apart than a hand stays", gap)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	read := func(video float64) (shows bool, x, y float64, press bool) {
		t.Helper()
		if _, err := s.seek(time.Duration(video * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const h = document.querySelector('.surface-phone .hand');
			return [!h.hidden, parseFloat(h.style.left) || 0, parseFloat(h.style.top) || 0, h.dataset.press === 'on', !!h.closest('.phone-screen')];
		}`)
		if err != nil {
			t.Fatal(err)
		}
		a := got.([]any)
		n := func(v any) float64 {
			switch x := v.(type) {
			case int:
				return float64(x)
			case float64:
				return x
			}
			return 0
		}
		if a[4] != true {
			t.Fatal("the hand is not on the phone's screen")
		}
		return a[0] == true, n(a[1]), n(a[2]), a[3] == true
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	// Nothing of the touch the camera was off for.
	if shows, _, _, _ := read(at(opens, 1.6) - 0.9); shows {
		t.Error("a hand where the camera was off for the touch")
	}
	// On its way for the first touch the video shows, and there as it is made.
	if shows, _, _, press := read(at(opens, 1.6) - 0.3); !shows || press {
		t.Errorf("coming for the touch: shown %v, touching %v", shows, press)
	}
	if shows, x, y, press := read(at(opens, 1.6) + 0.05); !shows || !near(x, 25) || !near(y, 25) || !press {
		t.Errorf("at the touch: shown %v at %v%%, %v%% (want 25%%, 25%%), touching %v", shows, x, y, press)
	}
	// Gone, with nothing to touch for a while; and back for the next touch.
	if shows, _, _, _ := read(at(opens, 1.6) + 2); shows {
		t.Error("the hand stays over the screen with nothing to touch")
	}
	if shows, x, y, press := read(at(marks, 6.8) + 0.05); !shows || !near(x, 50) || !near(y, 75) || !press {
		t.Errorf("at the next touch: shown %v at %v%%, %v%% (want 50%%, 75%%), touching %v", shows, x, y, press)
	}
}

// Where the stage has the model of a hand (hand.go: downloaded once, and
// pinned), that is the hand that works a phone: a hand sketched in
// pencil, seen through, over the stage, with its forefinger's tip where the
// run touched, and gone when it has nothing to touch. The pointer then
// only marks the place. A hand that could not be drawn says why.
func TestTheHandIsAModelOfOne(t *testing.T) {
	ctx := context.Background()
	hand, err := handFiles(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"three.module.js", "three.core.js", "hand.glb"} {
		if info, err := os.Stat(filepath.Join(hand, name)); err != nil || info.Size() == 0 {
			t.Fatalf("the hand's %s: %v", name, err)
		}
	}
	footage := t.TempDir()
	take := reelTake(t, footage)
	// In each look: with a camera, and in the flat one, where the phone
	// stands beside what the moment shows with it and the hand is drawn
	// where it stands then.
	for _, look := range []string{LookSet, LookFlat} {
		t.Run(look, func(t *testing.T) { handAtTheTouch(t, take, footage, hand, look) })
	}
}

func handAtTheTouch(t *testing.T, take *Take, footage, hand, look string) {
	ctx := context.Background()
	tl := reelTimeline(look)
	var phone Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 3 {
			phone = seg
		}
	}
	s, err := openStudio(ctx, t.TempDir(), Settings{footage: footage, hand: hand}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	at := func(run float64) float64 {
		return phone.Start + (run-phone.From)/(phone.To-phone.From)*(phone.End-phone.Start)
	}
	// The nails and the wrinkles marked on the hand are drawn after the hand,
	// which hides those behind it: a curled finger's nail does not show
	// through the back of the hand. The model is the same in every look.
	if look == LookSet {
		order, err := s.page.Evaluate(`async () => {
			const hand = (await window.axxHand).made.hand;
			let marks = 0, after = 0;
			hand.root.traverse((o) => { if (o.isMesh && o !== hand.mesh) { marks++; if (o.renderOrder > hand.mesh.renderOrder) after++; } });
			return [marks, after];
		}`)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := order.([]any); !ok || len(got) != 2 || fmt.Sprint(got[0]) == "0" || fmt.Sprint(got[0]) != fmt.Sprint(got[1]) {
			t.Errorf("the hand's marks, and those drawn after the hand: %v, want every one of them", order)
		}
	}
	// What is drawn of the hand, which the screen shows through: whether its
	// canvas shows, how much of it is painted at all, and whether it is
	// painted just below and right of the finger's
	// tip, where the finger is, and not further up and left of it, where
	// nothing of a hand is.
	read := func(video float64) map[string]any {
		t.Helper()
		if _, err := s.seek(time.Duration(video * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const c = document.querySelector('.hand-model'), mark = document.querySelector('.surface-phone .hand');
			if (!c || c.hidden) return { shown: false, problem: axxStage.handProblem || '', flat: !!mark && !mark.hidden && getComputedStyle(mark.querySelector('svg')).display !== 'none' };
			const copy = document.createElement('canvas');
			copy.width = c.width; copy.height = c.height;
			const ctx = copy.getContext('2d');
			ctx.drawImage(c, 0, 0);
			const data = ctx.getImageData(0, 0, c.width, c.height).data;
			let painted = 0;
			for (let i = 3; i < data.length; i += 4) if (data[i] > 3) painted++;
			const r = c.getBoundingClientRect(), m = mark.getBoundingClientRect(), k = c.width / r.width;
			const there = (dx, dy) => data[(Math.round((m.top - r.top + dy) * k) * c.width + Math.round((m.left - r.left + dx) * k)) * 4 + 3] > 3;
			return { shown: true, problem: axxStage.handProblem || '', share: painted / (c.width * c.height), finger: there(3, 8), beside: there(-45, -45), flat: getComputedStyle(mark.querySelector('svg')).display !== 'none' };
		}`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if got := read(at(4.6) - 1.2); got["shown"] != false || got["flat"] != false {
		t.Errorf("before the first touch: %v, want no hand", got)
	}
	got := read(at(4.6) + 0.05)
	share, _ := got["share"].(float64)
	if got["shown"] != true || got["finger"] != true || got["beside"] != false || got["flat"] != false || share < 0.02 || share > 0.5 {
		t.Errorf("at the touch: %v, want the model's forefinger at the touch, of a hand's size, and no flat hand", got)
	}
}

// A stage whose hand cannot be loaded (its library is not there, or cannot
// be read) does not wait for it: it starts, says why, and draws the flat
// hand.
func TestAStageWhoseHandDoesNotLoad(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"missing":    {},
		"unreadable": {"three.module.js": "this is no script (", "three.core.js": "", "hand.glb": ""},
	} {
		t.Run(name, func(t *testing.T) {
			hand := t.TempDir()
			for file, body := range files {
				if err := os.WriteFile(filepath.Join(hand, file), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			footage := t.TempDir()
			take := reelTake(t, footage)
			tl := reelTimeline(LookSet)
			var phone Segment
			for _, seg := range tl.Segments {
				if seg.Kind == "step" && seg.Step == 3 {
					phone = seg
				}
			}
			s, err := openStudio(context.Background(), t.TempDir(), Settings{footage: footage, hand: hand}, &Staged{Take: take, Timeline: tl})
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			at := phone.Start + (4.6-phone.From)/(phone.To-phone.From)*(phone.End-phone.Start) + 0.05
			if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
				t.Fatal(err)
			}
			got, err := s.page.Evaluate(`() => {
				const mark = document.querySelector('.surface-phone .hand');
				return [!!mark && !mark.hidden && getComputedStyle(mark.querySelector('svg')).display !== 'none', !!document.querySelector('.hand-model'), axxStage.handProblem || ''];
			}`)
			if err != nil {
				t.Fatal(err)
			}
			if a := got.([]any); a[0] != true || a[1] != false || a[2] == "" {
				t.Errorf("the flat hand shown: %v; a model's canvas: %v; why: %q", a[0], a[1], a[2])
			}
		})
	}
}

// A page's pointer is the stage's to draw, where the take has it apart from
// the page's pictures: it is not there before a step acted, it sets off
// before the next step acts and is where that step acts as it does, and a
// press leaves a ring for a moment.
func TestTheStageMovesAPagesPointer(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	tl := reelTimeline(LookSet)
	var page Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 2 {
			page = seg
		}
	}
	st := Settings{footage: footage}
	s, err := openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// The moment of the video the page's picture is of a moment of the run.
	at := func(run float64) float64 {
		return page.Start + (run-page.From)/(page.To-page.From)*(page.End-page.Start)
	}
	read := func(video float64) (shows bool, x, y float64, press bool) {
		t.Helper()
		if _, err := s.seek(time.Duration(video * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const p = document.querySelector('.surface-browser .pointer'), page = document.querySelector('.surface-browser .win-page');
			return [!p.hidden, parseFloat(p.style.left) || 0, parseFloat(p.style.top) || 0, p.dataset.press === 'on', page.contains(p)];
		}`)
		if err != nil {
			t.Fatal(err)
		}
		a := got.([]any)
		n := func(v any) float64 {
			switch x := v.(type) {
			case int:
				return float64(x)
			case float64:
				return x
			}
			return 0
		}
		if a[4] != true {
			t.Fatal("the pointer is not over the page")
		}
		return a[0] == true, n(a[1]), n(a[2]), a[3] == true
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	// The picture is 1280 by 720: the field is at 420, 200, the button at 900, 520.
	fieldX, fieldY, buttonX, buttonY := 420.0/1280*100, 200.0/720*100, 900.0/1280*100, 520.0/720*100
	if shows, _, _, _ := read(at(2.5) - 0.6); shows {
		t.Error("a pointer before any step acted")
	}
	if shows, x, y, press := read(at(2.5) + 0.05); !shows || !near(x, fieldX) || !near(y, fieldY) || press {
		t.Errorf("at the field: shows %v at %v, %v (want %v, %v), pressing %v", shows, x, y, fieldX, fieldY, press)
	}
	// On its way to the button, before the step that presses it acts.
	if _, x, y, press := read(at(3.3) - 0.2); !(x > fieldX+1 && x < buttonX-1 && y > fieldY+1 && y < buttonY-1) || press {
		t.Errorf("on its way: at %v, %v, between %v, %v and %v, %v; pressing %v", x, y, fieldX, fieldY, buttonX, buttonY, press)
	}
	if _, x, y, press := read(at(3.3) + 0.05); !near(x, buttonX) || !near(y, buttonY) || !press {
		t.Errorf("at the button as the step acts: at %v, %v (want %v, %v), pressing %v", x, y, buttonX, buttonY, press)
	}
	if _, x, _, press := read(at(3.3) + 0.8); !near(x, buttonX) || press {
		t.Errorf("after the press: at %v, pressing %v", x, press)
	}
}

// The stage colors a text by its language (axxStage.colour): each piece of
// it is what its language's rules say, a text that was cut short is still
// what it began as, and a project's script adds a language of its own, which
// a file's name then finds.
func TestTheStageColorsATextByItsLanguage(t *testing.T) {
	dir := t.TempDir()
	own := `axxStage.language('ledger', { files: /\.ledger$/, rules: [['comment', /;.*/], ['number', /-?\d+\.\d\d/]] });`
	if err := os.WriteFile(filepath.Join(dir, "ledger.js"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	st := Settings{Scenes: []string{"ledger.js"}}
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: Cut(take, script, DefaultPace)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// Each text as its pieces: what each is, and its text.
	read := func(text, language string) string {
		t.Helper()
		got, err := s.page.Evaluate(`([text, language]) => {
			const el = document.createElement('div');
			el.innerHTML = axxStage.colour(text, language);
			return [...el.childNodes].filter((n) => n.textContent.trim()).map((n) => (n.className ? n.className.slice(2) : 'plain') + ':' + n.textContent.trim()).join(' ');
		}`, []any{text, language})
		if err != nil {
			t.Fatal(err)
		}
		return got.(string)
	}
	for _, c := range []struct{ language, text, want string }{
		{"json", `{"until": "Friday", "days": 3, "held": true}`, `sign:{ name:"until" sign:: string:"Friday" sign:, name:"days" sign:: number:3 sign:, name:"held" sign:: value:true sign:}`},
		// A line that was cut is still a string.
		{"json", `  "reason": "Recipient is aw…`, `name:"reason" sign:: string:"Recipient is aw…`},
		{"yaml", "packs:\n  - name: demo # ours\n    size: 1080", `name:packs sign:: sign:- name:name sign:: plain:demo comment:# ours name:size sign:: number:1080`},
		{"go", "func hold(ref string) error { return nil } // held", `keyword:func call:hold sign:( plain:ref type:string sign:) type:error sign:{ keyword:return value:nil sign:} comment:// held`},
		{"shell", `curl -X PUT 'http://localhost:8080/hold' | jq .status # ask`, `call:curl type:-X plain:PUT string:'http://localhost:8080/hold' sign:| call:jq plain:.status comment:# ask`},
		// A command as far as it is typed.
		{"shell", `curl -d '{"until"`, `call:curl type:-d string:'{"until"`},
		{"sql", "SELECT ref, count(*) FROM holds WHERE day = 'Friday' -- all", `keyword:SELECT plain:ref sign:, call:count sign:( sign:* sign:) keyword:FROM plain:holds keyword:WHERE plain:day sign:= string:'Friday' comment:-- all`},
		{"javascript", "const held = await hold(`PX-${n}`); // go", "keyword:const plain:held sign:= keyword:await call:hold sign:( string:`PX-${n}` sign:) sign:; comment:// go"},
		{"python", "@retry\ndef hold(ref):\n    return None  # held", `meta:@retry keyword:def call:hold sign:( plain:ref sign:) sign:: keyword:return value:None comment:# held`},
		{"xml", `<hold ref="PX-1">away &amp; back</hold>`, `keyword:<hold name:ref plain:= string:"PX-1" keyword:> plain:away value:&amp; plain:back keyword:</hold keyword:>`},
		{"toml", "[hold]\ndays = 3 # at most", `keyword:[hold] name:days sign:= number:3 comment:# at most`},
		{"diff", "--- a/hold.go\n+++ b/hold.go\n@@ -1 +1 @@\n-old\n+new", `meta:--- a/hold.go meta:+++ b/hold.go meta:@@ -1 +1 @@ removed:-old added:+new`},
		{"log", `2026-11-27T18:00:00Z ERROR hold failed ref=PX-1`, `comment:2026-11-27T18:00:00Z removed:ERROR plain:hold failed name:ref plain:=PX-1`},
		{"http", "HTTP/1.1 404 Not Found\nContent-Type: text/plain", `meta:HTTP/1.1 removed:404 Not Found name:Content-Type plain:: text/plain`},
		{"output", `hold (30 seconds): .axx/demo/hold/hold.mp4, 2 passed`, `plain:hold ( number:30 plain:seconds): call:.axx/demo/hold/hold.mp4 plain:, number:2 added:passed`},
		{"ledger", "12.50 ; paid", `number:12.50 comment:; paid`},
		// A text of no known language is as it is.
		{"", `{"a": <1>}`, `plain:{"a": <1>}`},
	} {
		if got := read(strings.ReplaceAll(c.text, "\\n", "\n"), c.language); got != c.want {
			t.Errorf("%s: %s\n got %s\nwant %s", c.language, c.text, got, c.want)
		}
	}
	// A text's language is found by its file's name, its media type, or how
	// it begins.
	got, err := s.page.Evaluate(`() => [['hold.go', '', ''], ['Dockerfile', '', ''], ['book.ledger', '', ''], ['', 'application/json', ''], ['', '', ' [1]'], ['', '', '<a/>'], ['notes.txt', 'text/plain', 'hello']].map((a) => axxStage.languageOf(...a) || '-').join(' ')`)
	if err != nil {
		t.Fatal(err)
	}
	if want := "go shell ledger json json xml -"; got != want {
		t.Errorf("languages: %v, want %v", got, want)
	}
}

// The queue, a module of the pack's: what a step published to a topic and
// what it found there are the topic's records in a lane, and the one the
// step is about with its key, its place and its payload. An event the
// scenario published and then found is one record, marked as read. A cue
// shows it ([show queue]); in a look with a camera it also stands under the
// diagram while a record plays, in place of the two windows that say what
// was sent and what came back.
func TestTheQueueShowsATopicsRecords(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: [show queue] The shop's system announces the parcel.
    When the registered event is published to the parcel-events topic
    # demo: [show queue] And the depots hear of it, and of the one before.
    Then the parcel-events topic has the events
`
	event := &core.Message{Title: "key PX-2", MediaType: "application/json", Body: `{"reference":"PX-2","status":"REGISTERED"}`}
	take := &Take{
		Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Peers: []Peer{{"parcel-events", "topic"}},
		Steps: []TakeStep{
			{Keyword: "When", Text: "the registered event is published to the parcel-events topic", Line: 4, Pack: "kafka", Status: "passed", End: 0.1, Exchanges: []core.Exchange{
				{Peer: "parcel-events", Kind: "topic", Sent: event},
			}},
			{Keyword: "Then", Text: "the parcel-events topic has the events", Line: 6, Pack: "kafka", Status: "passed", Start: 0.1, End: 0.2, Exchanges: []core.Exchange{
				{Peer: "parcel-events", Kind: "topic", Seen: &core.Message{Title: "key PX-1, partition 0, offset 6", MediaType: "application/json", Body: `{"reference":"PX-1"}`}},
				{Peer: "parcel-events", Kind: "topic", Seen: &core.Message{Title: "key PX-2, partition 0, offset 7", MediaType: event.MediaType, Body: event.Body}},
			}},
		},
	}
	read := func(s *studio, at float64) map[string]any {
		t.Helper()
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const on = (el) => !!el && !el.hidden && !el.closest('[hidden]') && getComputedStyle(el.closest('.surface')).opacity > 0.5;
			const all = (sel) => [...document.querySelectorAll('.surface-queue ' + sel)].filter(on).map((e) => e.textContent);
			const cells = [...document.querySelectorAll('.surface-queue .qu-cell')].filter(on).map((e) => e.textContent + (e.classList.contains('sent') ? ' sent' : '') + (e.classList.contains('read') ? ' read' : '') + (e.classList.contains('about') ? ' about' : ''));
			return {
				peer: all('.qu-peer').join(), kind: all('.qu-kind').join(), count: all('.qu-count').join(), cells: cells.join('|'), about: all('.qu-about > *').join('|'),
				body: all('.qu-body').join().replace(/\s+/g, ''), names: document.querySelectorAll('.surface-queue .qu-body .c-name').length,
				queue: on(document.querySelector('.surface-queue .qu')), sent: on(document.querySelector('.surface-sent .said')), seen: on(document.querySelector('.surface-seen .said')),
			};
		}`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	step := func(tl *Timeline, n int) Segment {
		for _, seg := range tl.Segments {
			if seg.Kind == "step" && seg.Step == n {
				return seg
			}
		}
		t.Fatalf("no segment of step %d", n)
		return Segment{}
	}
	script, err := ParseScript("f.demo.feature", []byte(feature), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	// Published: one record, with no place on the topic yet.
	pub := step(tl, 0)
	got := read(s, pub.Start+0.95*(pub.End-pub.Start))
	for key, want := range map[string]string{
		"peer": "parcel-events", "kind": "topic", "count": "1 record", "cells": "newkey PX-2 sent about", "about": "key PX-2|published",
		"body": `{"reference":"PX-2","status":"REGISTERED"}`,
	} {
		if got[key] != want {
			t.Errorf("published, the queue's %s: %q, want %q", key, got[key], want)
		}
	}
	if fmt.Sprint(got["names"]) != "2" {
		t.Errorf("the payload's colors: %v names, want its two", got["names"])
	}
	// Found: the one before it, and the published one, read where it is.
	found := step(tl, 1)
	got = read(s, found.Start+0.99*(found.End-found.Start))
	s.close()
	for key, want := range map[string]string{
		"count": "2 records", "cells": "7key PX-2 sent read about|6key PX-1 read",
		"about": "key PX-2|partition 0|offset 7|published, and found on the topic",
	} {
		if got[key] != want {
			t.Errorf("found, the queue's %s: %q, want %q", key, got[key], want)
		}
	}

	// With a camera, nothing said: the queue stands under the diagram while
	// a record plays, in place of the windows of what was sent and seen.
	plain, err := ParseScript("f.demo.feature", []byte(strings.ReplaceAll(feature, "[show queue] ", "")), Settings{}.known())
	if err != nil || len(plain.Problems) > 0 {
		t.Fatal(err, plain.Problems)
	}
	st := Settings{}
	tl = CutWith(take, plain, DefaultPace, st.style())
	s, err = openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	pub = step(tl, 0)
	if got := read(s, pub.Start+pub.Lead+0.95*(pub.End-pub.Start-pub.Lead)); got["queue"] != true || got["sent"] != false || got["seen"] != false || got["count"] != "1 record" {
		t.Errorf("a published event, under the diagram: %v", got)
	}
}

// The logs and the trace, modules of the pack's: the entry a step found in a
// log is marked among the log's lines round it, under what was searched
// for; and the trace's spans are bars, a child under its parent, the span a
// step is about marked. Cues show them ([show logs], [show trace]); in a
// look with a camera each also stands under the diagram while a step looks
// at a log or at the trace, and neither is a box on the map of the system.
func TestTheLogsAndTheTraceShowWhatAStepFound(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: The shop registers a parcel.
    When a POST request to /api/parcels
    # demo: [show logs] The service says so in its log,
    Then the parcels log has an entry matching 'registered reference=PX-1'
    # demo: [show trace] and its trace shows where the time went.
    And the "store parcel" span is a child of the "POST /api/parcels" span
`
	take := &Take{
		Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Peers: []Peer{{"parcels", "service"}, {"trace", "trace"}},
		Steps: []TakeStep{
			{Keyword: "When", Text: "a POST request to /api/parcels", Line: 4, Pack: "rest", Status: "passed", End: 0.1, Exchanges: []core.Exchange{
				{Peer: "parcels", Kind: "service", Sent: &core.Message{Title: "POST /api/parcels"}, Seen: &core.Message{Title: "201 Created"}},
			}},
			{Keyword: "Then", Text: "the parcels log has an entry matching 'registered reference=PX-1'", Line: 6, Pack: "logs", Status: "passed", Start: 0.1, End: 0.2, Exchanges: []core.Exchange{{
				Peer: "parcels", Kind: "log", Sent: &core.Message{Title: "entry matching registered reference=PX-1"},
				Seen: &core.Message{Title: "10:00:03 INFO parcel registered reference=PX-1 took=18ms", MediaType: "text/plain", Body: "10:00:01 INFO request received method=POST path=/api/parcels\n10:00:02 DEBUG address checked postcode=10115\n10:00:03 INFO parcel registered reference=PX-1 took=18ms\n10:00:03 INFO event published topic=parcel-events"},
			}}},
			{Keyword: "And", Text: `the "store parcel" span is a child of the "POST /api/parcels" span`, Line: 8, Pack: "otel", Status: "passed", Start: 0.2, End: 0.3, Exchanges: []core.Exchange{{
				Peer: "trace", Kind: "trace", Sent: &core.Message{Title: `"store parcel" is a child of "POST /api/parcels"`},
				Seen: &core.Message{Title: "store parcel (parcels-api, 8ms)", MediaType: "application/json", Body: `[{"id":"a","name":"POST /api/parcels","service":"parcels-api","status":"OK","start":0,"duration":20,"about":true},{"id":"c","parent":"a","name":"check address","service":"parcels-api","start":1,"duration":3},{"id":"b","parent":"a","name":"store parcel","service":"parcels-api","start":5,"duration":7.5,"about":true},{"id":"d","parent":"b","name":"INSERT parcels","service":"parcels-db","status":"ERROR","start":6,"duration":1200}]`},
			}}},
		},
	}
	step := func(tl *Timeline, n int) Segment {
		for _, seg := range tl.Segments {
			if seg.Kind == "step" && seg.Step == n {
				return seg
			}
		}
		t.Fatalf("no segment of step %d", n)
		return Segment{}
	}
	read := func(s *studio, at float64) map[string]any {
		t.Helper()
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const on = (el) => !!el && !el.hidden && !el.closest('[hidden]') && getComputedStyle(el.closest('.surface')).opacity > 0.5;
			const all = (sel) => [...document.querySelectorAll(sel)].filter(on).map((e) => e.textContent);
			return {
				log: all('.surface-logs .lg-peer').join(), searched: all('.surface-logs .lg-ask').join(), lines: all('.surface-logs .lg-line').length,
				found: all('.surface-logs .lg-line.found').join('|'), state: all('.surface-logs .lg-count').join(),
				asked: all('.surface-trace .tr-ask').join(), count: all('.surface-trace .tr-count').join(),
				spans: [...document.querySelectorAll('.surface-trace .tr-span')].filter(on).map((e) => e.querySelector('b').textContent + '@' + parseFloat(e.querySelector('.tr-name').style.paddingLeft) + (e.classList.contains('about') ? '*' : '') + (e.classList.contains('error') ? '!' : '')).join('|'),
				times: all('.surface-trace .tr-time em').join('|'),
				logs: on(document.querySelector('.surface-logs .lg')), trace: on(document.querySelector('.surface-trace .tr')), sent: on(document.querySelector('.surface-sent .said')),
				map: [...document.querySelectorAll('.surface-diagram .grid')].map((e) => e.innerText).join(),
			};
		}`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	// A still of the moment, where AXX_DEMO_REEL names a folder for them.
	still := func(s *studio, name string) {
		dir := os.Getenv("AXX_DEMO_REEL")
		if dir == "" {
			return
		}
		img, err := s.shot()
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	script, err := ParseScript("f.demo.feature", []byte(feature), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	logs := step(tl, 1)
	got := read(s, logs.Start+0.99*(logs.End-logs.Start))
	still(s, "logs-alone")
	for key, want := range map[string]string{
		"log": "parcels", "searched": "entry matching registered reference=PX-1", "found": "10:00:03 INFO parcel registered reference=PX-1 took=18ms", "state": "found",
	} {
		if got[key] != want {
			t.Errorf("the logs' %s: %q, want %q", key, got[key], want)
		}
	}
	if fmt.Sprint(got["lines"]) != "4" {
		t.Errorf("%v lines of the log, want the four the step saw", got["lines"])
	}
	trace := step(tl, 2)
	got = read(s, trace.Start+0.99*(trace.End-trace.Start))
	still(s, "trace-alone")
	s.close()
	for key, want := range map[string]string{
		"asked": `"store parcel" is a child of "POST /api/parcels"`, "count": "4 spans, 1.21 s",
		// A child is under its parent, however the trace has them in time.
		"spans": "POST /api/parcels@0*|check address@1.6|store parcel@1.6*|INSERT parcels@3.2!",
		"times": "20 ms|3 ms|7.5 ms|1.20 s",
	} {
		if got[key] != want {
			t.Errorf("the trace's %s: %q, want %q", key, got[key], want)
		}
	}

	// With a camera, nothing said: each stands under the diagram while its
	// step plays, in place of the windows of what was sent and seen; and
	// the map has no box for the trace, and none for the log.
	plain, err := ParseScript("f.demo.feature", []byte(strings.NewReplacer("[show logs] ", "", "[show trace] ", "").Replace(feature)), Settings{}.known())
	if err != nil || len(plain.Problems) > 0 {
		t.Fatal(err, plain.Problems)
	}
	st := Settings{}
	tl = CutWith(take, plain, DefaultPace, st.style())
	s, err = openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	logs = step(tl, 1)
	got = read(s, logs.Start+logs.Lead+0.99*(logs.End-logs.Start-logs.Lead))
	still(s, "logs-with-the-diagram")
	if got["logs"] != true || got["trace"] != false || got["sent"] != false || got["state"] != "found" {
		t.Errorf("a look at a log, under the diagram: %v", got)
	}
	trace = step(tl, 2)
	got = read(s, trace.Start+trace.Lead+0.99*(trace.End-trace.Start-trace.Lead))
	still(s, "trace-with-the-diagram")
	if got["trace"] != true || got["logs"] != false || got["sent"] != false || got["count"] != "4 spans, 1.21 s" {
		t.Errorf("a look at the trace, under the diagram: %v", got)
	}
	if m := fmt.Sprint(got["map"]); !strings.Contains(m, "parcels") || strings.Contains(m, "trace") {
		t.Errorf("the map of the system:\n%s", m)
	}
}

// The API call, a module of the pack's: a request a step made is its method
// and its address in a line, with the status that came back, and under it
// what was sent beside what came back. A response that is held for the step
// after shows with that step, as in every scene.
func TestTheAPICallShowsARequestAndWhatCameBack(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show api] [hold response] Ms Okafor", 1)
	src = strings.Replace(src, "# demo: [2s] The depot's", "# demo: [2s] [show api] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	var put, sel Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 2 {
			put = seg
		}
		if seg.Kind == "step" && seg.Step == 3 {
			sel = seg
		}
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	read := func(at float64) map[string]any {
		t.Helper()
		if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`() => {
			const text = (sel) => { const el = document.querySelector('.surface-api ' + sel); return el && !el.closest('[hidden]') ? el.textContent : ''; };
			return {
				peer: text('.ap-peer'), method: text('.ap-method'), address: text('.ap-address'), status: text('.ap-status'),
				shows: parseFloat(getComputedStyle(document.querySelector('.surface-api .ap-status')).opacity) > 0.5,
				sent: text('.ap-sent pre').replace(/\s+/g, ''), seen: text('.ap-seen pre').replace(/\s+/g, ''),
				names: document.querySelectorAll('.surface-api .ap-sent .c-name').length,
			};
		}`)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	// As the step plays: the request, and nothing of what came back, which
	// is held.
	got := read(put.Start + 0.3*(put.End-put.Start))
	for key, want := range map[string]string{
		"peer": "parcels", "method": "PUT", "address": "http://localhost:8080/api/parcels/PX-1/hold",
		"sent": `{"until":"2026-11-27T18:00:00Z","reason":"Recipientisaway"}`, "seen": "", "status": "",
	} {
		if got[key] != want {
			t.Errorf("the request's %s: %q, want %q", key, got[key], want)
		}
	}
	if fmt.Sprint(got["names"]) != "2" {
		t.Errorf("the request's colors: %v names, want its two", got["names"])
	}
	// With the step after it, what came back.
	got = read(sel.Start + 0.95*(sel.End-sel.Start))
	if got["status"] != "200 OK" || got["shows"] != true || !strings.HasPrefix(fmt.Sprint(got["seen"]), `{"reference":"PX-1","status":"AT_DEPOT"`) {
		t.Errorf("what came back, with the step after: %v", got)
	}
	if dir := os.Getenv("AXX_DEMO_REEL"); dir != "" {
		img, err := s.shot()
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "api.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}

// A project's own surface: a name in packs.demo.surfaces, and a scene one of
// its scripts registers under it, which [show ...] puts on the stage, alone or
// beside another. A surface no scene draws makes no film.
func TestAProjectsOwnSurface(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	scene := `axxStage.scene('ledger', {
	mount(el) { el.innerHTML = '<p class="rows"></p>'; },
	render(el, state) { el.querySelector('.rows').textContent = 'ledger: ' + (state.now.sent ? state.now.sent.title : '') + ' / ' + (state.now.seen ? state.now.seen.title : ''); },
});`
	if err := os.WriteFile(filepath.Join(dir, "demo", "ledger.js"), []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [show ledger + diagram] [2s] The depot's", 1)
	st := Settings{Surfaces: []string{"ledger"}, Scenes: []string{"demo/ledger.js"}}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	sel := tl.Segments[3]
	if got := shown(t, s, tl.Segments[1].Start+0.5); got["ledger"] != "" || got["diagram"] == "" {
		t.Errorf("before the cue, the diagram alone: %v", got)
	}
	if got := shown(t, s, sel.Start+0.1*(sel.End-sel.Start)); got["ledger"] != "ledger: select parcels.holds where parcel_ref = PX-1 /" || got["diagram"] == "" {
		t.Errorf("the project's surface beside the diagram, as the step asks: %v", got)
	}
	if got := shown(t, s, sel.Start+0.9*(sel.End-sel.Start)); got["ledger"] != "ledger: select parcels.holds where parcel_ref = PX-1 / 1 row" {
		t.Errorf("and with what the step found: %v", got)
	}
	// Named in axx.yaml, and drawn by no scene.
	st.Scenes = nil
	if _, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: tl}); err == nil || !strings.Contains(err.Error(), "[show ledger]: no scene draws ledger") {
		t.Errorf("a surface no scene draws: %v", err)
	}
}

// A pack that builds on this one adds a module: its files, served to the
// stage, with the surfaces and the directions cues can then name.
func TestAPacksModule(t *testing.T) {
	RegisterModule(Module{
		Name: "probe", Surfaces: []string{"probe"}, Directions: []string{"flash"},
		Files: fstest.MapFS{
			"probe.js": {Data: []byte(`axxStage.scene('probe', {
	mount(el) { el.innerHTML = '<p class="probe"></p>'; },
	render(el, state) { el.querySelector('.probe').textContent = 'probe: ' + (state.step ? state.step.text : ''); },
});
window.saidDirections = [];
axxStage.on('direction', (d) => window.saidDirections.push(d.name + ' ' + d.args.join(' ')));`)},
			"probe.css": {Data: []byte(`.probe { color: rgb(4, 5, 6); }`)},
		},
		Scripts: []string{"probe.js"}, Styles: []string{"probe.css"},
	})
	t.Cleanup(func() {
		modulesMu.Lock()
		delete(modules, "probe")
		modulesMu.Unlock()
	})
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [show probe] [flash red] [2s] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if got := shown(t, s, tl.Segments[3].Start+0.5); !strings.HasPrefix(got["probe"], "probe: a selection of rows") || got["diagram"] != "" || got["said"] != "flash red" {
		t.Errorf("the module's surface and direction: %v", got)
	}
	color, err := s.page.Evaluate(`() => getComputedStyle(document.querySelector('.probe')).color`)
	if err != nil || color != "rgb(4, 5, 6)" {
		t.Errorf("the module's stylesheet: %v, %v", color, err)
	}
}

// Before an audience the step after a held response has not run yet: what
// came back stays held until the presenter goes on to it.
func TestAResponseIsHeldBeforeAnAudience(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [hold response] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	// The run as it stands after the selection: the check has not run.
	take := holdTake()
	take.Steps[4].Status = ""
	pace := DefaultPace
	pace.Live, pace.Card, pace.Entered = true, 0.6, 3
	tl := Cut(take, script, pace)
	if last := tl.Segments[len(tl.Segments)-1]; last.Step != 3 || !last.HoldResponse {
		t.Fatalf("the show is at the selection: %+v", tl.Segments)
	}
	live := &Live{Mode: "live", Cursor: 2, Entered: 3, Waiting: true, Beats: []string{}}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl, Live: live})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// A show's page plays in its own time: the moment is asked for and read
	// in one go, with no picture of its own between.
	got, err := s.page.Evaluate(`(t) => {
		axxStage.seek(t);
		const text = (sel) => { const el = document.querySelector(sel); return el && !el.hidden && !el.closest('[hidden]') ? el.innerText : ''; };
		return [text('.msg.sent.on'), text('.msg.seen.on'), text('.surface-diagram .grid')];
	}`, tl.Duration)
	if err != nil {
		t.Fatal(err)
	}
	if now, ok := got.([]any); !ok || len(now) != 3 || !strings.Contains(now[0].(string), "select parcels.holds") || now[1] != "" || strings.Contains(now[2].(string), "1 row") {
		t.Errorf("at the selection's end, before the presenter goes on: %v", got)
	}
}

// Before an audience the camera moves as in a video, in the presenter's
// time: a move plays as its step begins, the step does not wait for it, and
// going back to a beat shows the picture the camera had there.
func TestAShowMovesTheCamera(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [show terminal] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	// The run as it stands after the selection: the check has not run.
	take := holdTake()
	take.Steps[4].Status = ""
	pace := DefaultPace
	pace.Live, pace.Card, pace.Entered = true, 0.6, 3
	tl := CutWith(take, script, pace, Style{Look: LookSet, Move: 0.9, Transition: 0.5, Card: "blur"})
	var request, selection *Segment
	for i := range tl.Segments {
		if seg := &tl.Segments[i]; seg.Kind == "step" && seg.Step == 2 {
			request = seg
		} else if seg.Kind == "step" && seg.Step == 3 {
			selection = seg
		}
	}
	if request == nil || selection == nil {
		t.Fatalf("the show's steps: %+v", tl.Segments)
	}
	if selection.Camera == nil || selection.Camera.Move != "swing" || selection.Camera.Over != 0.9 || selection.Lead != 0 {
		t.Fatalf("the selection, which shows the terminal after the diagram: a camera of %+v and a lead of %v, want a sweep the step does not wait for", selection.Camera, selection.Lead)
	}
	live := &Live{Mode: "live", Cursor: 2, Entered: 3, Waiting: true, Beats: []string{}}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl, Live: live})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// A show's page plays in its own time: the moment is asked for and read
	// in one go, with no picture of its own between.
	see := func(at float64) map[string]any {
		t.Helper()
		got, err := s.page.Evaluate(`(t) => {
			axxStage.seek(t);
			const c = axxStage.stateAt(t).camera;
			const of = (name) => { const el = document.querySelector('.surface-' + name); const r = el.getBoundingClientRect(); const st = getComputedStyle(el); return { left: r.left, right: r.right, blurred: /blur\((?!0px)/.test(st.filter), seen: !el.hidden && st.opacity !== '0' }; };
			return { raw: c.raw, look: document.getElementById('stage').dataset.look || '', terminal: of('terminal'), diagram: of('diagram'), wide: innerWidth };
		}`, at)
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	front := func(now map[string]any, name string) bool {
		m := now[name].(map[string]any)
		return m["seen"] == true && m["blurred"] == false && num(m["left"]) >= 0 && num(m["right"]) <= num(now["wide"])
	}
	// As the selection begins the camera is on its way from the diagram.
	if now := see(selection.Start + 0.3); now["look"] != "set" || !(num(now["raw"]) > 0.1 && num(now["raw"]) < 0.9) {
		t.Errorf("as the selection begins: %v", now)
	}
	// Once it is there the terminal is in front, sharp and whole, and the
	// diagram stands aside, out of focus.
	if now := see(selection.Start + 1.2); num(now["raw"]) != 1 || !front(now, "terminal") || now["diagram"].(map[string]any)["blurred"] != true {
		t.Errorf("once the camera is at the terminal: %v", now)
	}
	// Back at the request the diagram is in front again.
	if now := see(request.End - 0.05); !front(now, "diagram") || front(now, "terminal") {
		t.Errorf("back at the request: %v", now)
	}
}

// Animations on the stage: a card that slides off to the right (reverse)
// stays over the step after it until its slide ends; merge has what is in
// both scenes make room before what comes fades in, beside it; and a slide
// in reverse takes a surface that shows off to the right.
func TestAnimationsOnTheStage(t *testing.T) {
	src := holdFeature
	for _, r := range [][2]string{
		{"# demo: [card 3s] Holding", "# demo: [card 2s solid] [animate slide card reverse at 1.5s for 1s] Holding"},
		{"# demo: [action] Ms Okafor", "# demo: [action] [show terminal] Ms Okafor"},
		{"# demo: [2s] The depot's", "# demo: [2s] [show terminal + diagram] [animate merge everything for 1s] The depot's"},
		{"# demo: [speed 4x] [pause 2s] And nothing", "# demo: [pause 2s] [animate slide terminal reverse at 0.1s for 0.4s] And nothing"},
	} {
		if !strings.Contains(src, r[0]) {
			t.Fatalf("the sample has no %q", r[0])
		}
		src = strings.Replace(src, r[0], r[1], 1)
	}
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := CutWith(take, script, DefaultPace, Settings{}.style())
	var card, selection, check *Segment
	for i := range tl.Segments {
		switch seg := &tl.Segments[i]; {
		case seg.Kind == "card":
			card = seg
		case seg.Kind == "step" && seg.Step == 3:
			selection = seg
		case seg.Kind == "step" && seg.Step == 4:
			check = seg
		}
	}
	if card == nil || selection == nil || check == nil || card.Until != card.Start+2.5 {
		t.Fatalf("the card %+v, the selection %+v, the check %+v", card, selection, check)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	type seen struct {
		Shown          bool
		X, Left, Right float64
		Opacity        float64
	}
	look := func(at float64, what string) seen {
		t.Helper()
		got, err := s.page.Evaluate(`([t, what]) => {
			axxStage.seek(t);
			const el = document.querySelector(what === 'card' ? '#stage .card' : '.surface-' + what);
			const st = getComputedStyle(el), r = el.getBoundingClientRect();
			const m = st.transform && st.transform !== 'none' ? new DOMMatrix(st.transform) : new DOMMatrix();
			return { shown: !el.hidden && st.display !== 'none', x: m.m41, left: r.left, right: r.right, opacity: parseFloat(st.opacity) };
		}`, []any{at, what})
		if err != nil {
			t.Fatal(err)
		}
		m := got.(map[string]any)
		f := func(k string) float64 {
			switch n := m[k].(type) {
			case int:
				return float64(n)
			case float64:
				return n
			}
			return -1
		}
		return seen{Shown: m["shown"] == true, X: f("x"), Left: f("left"), Right: f("right"), Opacity: f("opacity")}
	}
	// The card slides off to the right, and stays over what comes after it
	// until its slide ends.
	if a, b, c := look(card.Start+1.9, "card"), look(card.End+0.2, "card"), look(card.Start+2.7, "card"); !a.Shown || a.X <= 0 || !b.Shown || b.X <= a.X || c.Shown {
		t.Errorf("the card at 1.9 s %+v, after its end %+v, after its slide %+v: want it going right, still there after its end, and gone after its slide", a, b, c)
	}
	// By the merge, the terminal makes room, and the diagram fades in beside
	// it once there is room.
	before, early, after := look(selection.Start-0.05, "terminal"), look(selection.Start+0.1, "diagram"), look(selection.Start+1.2, "terminal")
	diagram := look(selection.Start+1.2, "diagram")
	if after.Right-after.Left > 0.9*(before.Right-before.Left) || early.Opacity > 0.2 || diagram.Opacity < 0.95 || diagram.Left < after.Right-1 {
		t.Errorf("the merge: the terminal before %+v and after %+v, the diagram as it begins %+v and after %+v", before, after, early, diagram)
	}
	// The slide in reverse takes the terminal off to the right.
	start, mid, gone := look(check.Start+0.12, "terminal"), look(check.Start+0.3, "terminal"), look(check.Start+0.7, "terminal")
	if mid.Left <= start.Left || (gone.Shown && gone.Opacity > 0.01 && gone.Left < start.Left+200) {
		t.Errorf("the terminal sliding off: as it starts %+v, on its way %+v, after %+v", start, mid, gone)
	}
}

// A card smaller than the picture stands beside what the picture shows,
// where its cue says: at its left, and above it.
func TestACardBesideTheOthers(t *testing.T) {
	for _, tc := range []struct {
		place string
		ok    func(card, term map[string]float64) bool
	}{
		{"left", func(c, m map[string]float64) bool { return c["right"] <= m["left"]+1 && c["width"] > 0.3*m["width"] }},
		{"top", func(c, m map[string]float64) bool { return c["bottom"] <= m["top"]+1 && c["height"] > 0.2*m["height"] }},
	} {
		src := strings.Replace(holdFeature, "# demo: [action] Ms Okafor", "# demo: [action] [show terminal] [card 4s 0.4x "+tc.place+" solid] Ms Okafor", 1)
		script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{Surfaces: []string{"terminal"}})
		if err != nil || len(script.Problems) > 0 {
			t.Fatal(err, script.Problems)
		}
		take := holdTake()
		tl := CutWith(take, script, DefaultPace, Settings{}.style())
		var at float64
		for _, seg := range tl.Segments {
			if seg.Card != nil {
				at = seg.Start + 0.5
				break
			}
		}
		if at == 0 {
			t.Fatalf("%s: no segment has the card: %+v", tc.place, tl.Segments)
		}
		s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.page.Evaluate(`(t) => {
			axxStage.seek(t);
			const box = (el) => { const r = el.getBoundingClientRect(); return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height }; };
			const card = document.querySelector('.surface-card');
			return { card: card && !card.hidden ? box(card) : null, text: card ? card.innerText : '', term: box(document.querySelector('.surface-terminal')) };
		}`, at)
		s.close()
		if err != nil {
			t.Fatal(err)
		}
		m := got.(map[string]any)
		if m["card"] == nil || !strings.Contains(fmt.Sprint(m["text"]), "Ms Okafor") {
			t.Errorf("%s: the card beside the terminal: %v", tc.place, m)
			continue
		}
		nums := func(v any) map[string]float64 {
			out := map[string]float64{}
			for k, x := range v.(map[string]any) {
				switch n := x.(type) {
				case int:
					out[k] = float64(n)
				case float64:
					out[k] = n
				}
			}
			return out
		}
		if card, term := nums(m["card"]), nums(m["term"]); !tc.ok(card, term) {
			t.Errorf("%s: the card %v, the terminal %v", tc.place, card, term)
		}
	}
}

// A card beside the others is in the set only while it is on: once its
// animation has taken it away, it does not stand aside in the set as a
// surface does, after another card came and went before it too.
func TestACardThatWentStaysGone(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [card 3s] Holding", "# demo: [card 3s] [animate dissolve card for 0.4s] [animate dissolve card at 2.4s for 0.4s] Holding", 1)
	src = strings.Replace(src, "    # demo: [action] Ms Okafor", "    # demo: [card 2s 0.4x right solid] [animate slide card reverse for 0.4s] [animate slide card at 1.6s for 0.4s] A note beside\n    # demo: [action] Ms Okafor", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := CutWith(take, script, DefaultPace, Settings{}.style())
	on, after := -1.0, -1.0
	for i, seg := range tl.Segments {
		if seg.Card != nil && on < 0 {
			on = seg.Start + 1
		}
		if on >= 0 && seg.Card == nil && i > 0 && tl.Segments[i-1].Card != nil {
			after = (seg.Start + seg.End) / 2
		}
	}
	if on < 0 || after < 0 {
		t.Fatalf("no segment has the card, or none comes after it: %+v", tl.Segments)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	seen := func(at float64) float64 {
		t.Helper()
		got, err := s.page.Evaluate(`(t) => {
			axxStage.seek(t);
			const card = document.querySelector('.surface-card');
			return !card || card.hidden ? 0 : Number(getComputedStyle(card).opacity);
		}`, at)
		if err != nil {
			t.Fatal(err)
		}
		switch n := got.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	if o := seen(on); o < 0.5 {
		t.Fatalf("the card is not seen while it is on (%.1fs): opacity %v", on, o)
	}
	if o := seen(after); o > 0.01 {
		t.Errorf("the card stands in the set after it went (%.1fs): opacity %v", after, o)
	}
}

// A show is recorded from its presenter's page, and its video made: the
// show as it went at the presenter's pace, with the voice as its sound.
// Here what the pages would send is sent as they send it: where the show
// was, a pen's stroke, and a voice of two seconds.
func TestAShowIsRecordedAndMadeIntoAVideo(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{holdTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir, sh.ctx = t.TempDir(), t.TempDir(), context.Background()
	said := &lockedText{}
	sh.said = said
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	post := func(path, kind string, body []byte) *http.Response {
		t.Helper()
		res, err := http.Post(srv.URL+path, kind, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode >= 300 {
			said, _ := io.ReadAll(res.Body)
			t.Fatalf("%s: %s %s", path, res.Status, said)
		}
		return res
	}
	var started struct {
		Stamp string `json:"stamp"`
		Since int64  `json:"since"`
	}
	if err := json.NewDecoder(post("/record/start", "application/json", []byte(`{"tracks":["voice","pen"]}`)).Body).Decode(&started); err != nil {
		t.Fatal(err)
	}
	if l := sh.staged().Live; l.Recording == nil || l.Recording.Stamp != started.Stamp {
		t.Fatalf("the show's pages are not told it records: %+v", l.Recording)
	}
	// The recording began two seconds ago: the pages' clock says where the
	// show was over them.
	sh.mu.Lock()
	sh.recording.Since -= 2000
	since := sh.recording.Since
	sh.mu.Unlock()
	var samples [][5]float64
	for k := 0; k <= 60; k++ {
		samples = append(samples, [5]float64{float64(since) + float64(k)*1000/30, float64(k) / 30, float64(k) / 30, 0, 0})
	}
	// What the pages send as the show records. Here the face and the
	// strokes come before where the show was, which the video waits for:
	// the pages send them as they go, and the video is made a moment
	// behind. A stroke as it is drawn, and once it is done, is one stroke.
	post("/record/strokes?stamp="+started.Stamp, "application/json", []byte(fmt.Sprintf(`[{"id":"a","tool":"pen","points":[[%d,0.2,0.5]]}]`, since+500)))
	post("/record/strokes?stamp="+started.Stamp, "application/json", []byte(fmt.Sprintf(`[{"id":"a","tool":"pen","points":[[%d,0.2,0.5],[%d,0.8,0.5]]}]`, since+500, since+900)))
	// The face: twelve pictures a second, as the pages take them.
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	var times []int64
	for k := range 24 {
		times = append(times, since+int64(k)*1000/12)
		img := image.NewRGBA(image.Rect(0, 0, 480, 480))
		draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: uint8(100 + k*6), G: 60, B: 50, A: 255}), image.Point{}, draw.Src)
		fw, _ := mw.CreateFormFile("frame", "face.jpg")
		_ = jpeg.Encode(fw, img, nil)
	}
	tw, _ := json.Marshal(times)
	_ = mw.WriteField("times", string(tw))
	_ = mw.Close()
	post("/record/face?stamp="+started.Stamp, mw.FormDataContentType(), form.Bytes())
	body, _ := json.Marshal(samples)
	post("/record/show?stamp="+started.Stamp, "application/json", body)
	// The video is made as it records: once it stops, what is left of it
	// is the last seconds, and the voice, which the presenter's page sends
	// then.
	post("/record/stop", "", nil)
	voice := &video.Sound{Rate: 48000, Channels: 1, Samples: make([]int16, 96000)}
	for i := range voice.Samples {
		voice.Samples[i] = int16(8000 * math.Sin(float64(i)*2*math.Pi*440/48000))
	}
	post("/record/voice?stamp="+started.Stamp+"&begin="+strconv.FormatInt(since, 10), "audio/wav", voice.WAV())
	began := time.Now()
	sh.making.Wait()
	t.Logf("a video of %.1f seconds, with a face, done %s after the recording stopped", 2.0, time.Since(began).Round(time.Millisecond))
	made := sh.staged().Live.Made
	if made == nil || made.Error != "" || made.File == "" || made.Seconds < 1.9 || made.Note != "" {
		t.Fatalf("the video of the recording: %+v", made)
	}
	if strings.Contains(said.String(), "made again") {
		t.Errorf("the video was made again, as something came late:\n%s", said.String())
	}
	sh.mu.Lock()
	strokes := len(sh.recs[0].Strokes)
	sh.mu.Unlock()
	if strokes != 1 {
		t.Errorf("a stroke sent as it is drawn is kept as %d", strokes)
	}
	data, err := os.ReadFile(made.File)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("soun")) || len(data) < 10000 {
		t.Errorf("the video, %d bytes, has no sound", len(data))
	}
	// What was recorded is kept beside the demo's takes.
	for _, name := range []string{"show.json", "voice.wav", "staged-0.json"} {
		if _, err := os.Stat(filepath.Join(sh.dir, "presentations", started.Stamp, name)); err != nil {
			t.Errorf("the recording has no %s: %v", name, err)
		}
	}
	res, err := http.Get(srv.URL + "/" + made.Video)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Errorf("the video is not served: %v %v", err, res)
	}
	// A video canceled is made again, from all that was recorded.
	sh.mu.Lock()
	sh.made.File, sh.made.Video, sh.made.Canceled = "", "", true
	sh.mu.Unlock()
	_ = os.Remove(made.File)
	post("/record/video?stamp="+started.Stamp, "", nil)
	sh.making.Wait()
	if again := sh.staged().Live.Made; again == nil || again.File == "" || again.Error != "" {
		t.Fatalf("the video made again: %+v", again)
	}
	if _, err := os.Stat(made.File); err != nil {
		t.Errorf("the video made again is not there: %v", err)
	}
}

// lockedText is what is written to it, from any goroutine.
type lockedText struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedText) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// While the presenter's face is recorded, the audience sees it, in a circle
// at the bottom right, as large and where the video of the presentation has
// it: from the camera, or, where the page cannot have one (as here), the
// pictures the presenter's page sends it.
func TestTheFaceShowsToTheAudience(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{holdTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir = t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	sh.ctx = ctx
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer func() { cancel(); sh.making.Wait() }()
	defer sh.end()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: sh.projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	page, err := webcore.OwnPage(suite, 1280, 720, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := page.Goto(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := page.WaitForFunction(`() => window.axxReady === true`, nil); err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(srv.URL+"/record/start", "application/json", strings.NewReader(`{"tracks":["face"]}`))
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("record: %v %v", err, res)
	}
	if _, err := page.WaitForFunction(`() => !document.querySelector('.face-live').hidden && !!document.querySelector('.face-live').dataset.from`, nil); err != nil {
		t.Fatalf("the audience sees no circle for the face: %v", err)
	}
	// The presenter's page sends a picture of the face; where the page has
	// no camera of its own, it shows that.
	if _, err := page.Evaluate(`async () => {
		const c = document.createElement('canvas');
		c.width = c.height = 64;
		const g = c.getContext('2d');
		g.fillStyle = '#e00';
		g.fillRect(0, 0, 64, 64);
		const blob = await new Promise((done) => c.toBlob(done, 'image/jpeg'));
		new BroadcastChannel('axx-show-pen').postMessage({ face: blob });
	}`); err != nil {
		t.Fatal(err)
	}
	got, err := page.WaitForFunction(`() => {
		const f = document.querySelector('.face-live'), img = f.querySelector('img');
		if (f.dataset.from === 'sent' && !(img.complete && img.naturalWidth > 0)) return false;
		const r = f.getBoundingClientRect(), unit = Math.min(innerWidth, innerHeight);
		return { from: f.dataset.from, size: r.width / unit, right: (innerWidth - r.right) / unit, bottom: (innerHeight - r.bottom) / unit, round: getComputedStyle(f).borderRadius };
	}`, nil)
	if err != nil {
		t.Fatalf("the face's picture is not shown: %v", err)
	}
	v, _ := got.JSONValue()
	m := v.(map[string]any)
	num := func(k string) float64 { f, _ := m[k].(float64); return f }
	if math.Abs(num("size")-0.22) > 0.01 || math.Abs(num("right")-0.035) > 0.01 || math.Abs(num("bottom")-0.035) > 0.01 || m["round"] != "50%" {
		t.Errorf("the face's circle: %v, want 0.22 of the picture's short side, 0.035 in from the bottom right", m)
	}
	// Stopped, it goes.
	if res, err := http.Post(srv.URL+"/record/stop", "", nil); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("stop: %v %v", err, res)
	}
	if _, err := page.WaitForFunction(`() => document.querySelector('.face-live').hidden`, nil); err != nil {
		t.Errorf("the face's circle stays after the recording: %v", err)
	}
}

// The presenter's page chooses the face, and it shows on the show at once,
// from the show page's own camera, with nothing recording; chosen no more,
// it goes. The presenter's page chooses it again the next time it opens in
// that browser.
func TestTheFaceShowsWithoutARecording(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{holdTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir = t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	sh.ctx = ctx
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer func() { cancel(); sh.making.Wait() }()
	defer sh.end()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: sh.projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	show, err := webcore.OwnPage(suite, 1280, 720, 1)
	if err != nil {
		t.Fatal(err)
	}
	camera := `navigator.mediaDevices.getUserMedia = async () => {
		const c = document.createElement('canvas');
		c.width = 640; c.height = 480;
		const g = c.getContext('2d');
		setInterval(() => { g.fillStyle = '#3a6'; g.fillRect(0, 0, 640, 480); }, 30);
		return c.captureStream(30);
	};`
	if err := show.AddInitScript(playwright.Script{Content: &camera}); err != nil {
		t.Fatal(err)
	}
	if _, err := show.Goto(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := show.WaitForFunction(`() => window.axxReady === true`, nil); err != nil {
		t.Fatal(err)
	}
	presenter, err := show.Context().NewPage()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := presenter.Goto(srv.URL + "/presenter"); err != nil {
		t.Fatal(err)
	}
	if err := presenter.Locator(`[data-take="face"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if _, err := show.WaitForFunction(`() => !document.querySelector('.face-live').hidden && document.querySelector('.face-live').dataset.from === 'camera'`, nil); err != nil {
		t.Fatalf("the face does not show without a recording: %v", err)
	}
	sh.mu.Lock()
	recording := sh.recording
	sh.mu.Unlock()
	if recording != nil {
		t.Error("choosing the face started a recording")
	}
	if err := presenter.Locator(`[data-take="face"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if _, err := show.WaitForFunction(`() => document.querySelector('.face-live').hidden`, nil); err != nil {
		t.Errorf("the face stays when it is chosen no more: %v", err)
	}
	// Chosen, the presenter's page opened again chooses it, and the show has it.
	if err := presenter.Locator(`[data-take="face"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if _, err := presenter.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, err := presenter.WaitForFunction(`() => document.querySelector('[data-take="face"]').classList.contains('on')`, nil); err != nil {
		t.Errorf("the presenter's page does not remember the face: %v", err)
	}
	if _, err := show.WaitForFunction(`() => !document.querySelector('.face-live').hidden`, nil); err != nil {
		t.Errorf("the face does not show again: %v", err)
	}
}

// The audience's page, in front, takes the face's pictures for the video,
// twelve a second, and sends them as it goes, with where the show is: the
// video is made as the show records, and is done a moment after it stops.
func TestTheAudiencesPageTakesTheFace(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{holdTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir = t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	sh.ctx = ctx
	said := &lockedText{}
	sh.said = said
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer func() { cancel(); sh.making.Wait() }()
	defer sh.end()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: sh.projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	page, err := webcore.OwnPage(suite, 1280, 720, 1)
	if err != nil {
		t.Fatal(err)
	}
	// A camera of the page's own: a picture that changes, as a face does.
	camera := `navigator.mediaDevices.getUserMedia = async () => {
		const c = document.createElement('canvas');
		c.width = 640; c.height = 480;
		const g = c.getContext('2d');
		let k = 0;
		setInterval(() => { g.fillStyle = 'rgb(' + (k++ * 7 % 255) + ',90,60)'; g.fillRect(0, 0, 640, 480); }, 30);
		return c.captureStream(30);
	};`
	if err := page.AddInitScript(playwright.Script{Content: &camera}); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Goto(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	if _, err := page.WaitForFunction(`() => window.axxReady === true`, nil); err != nil {
		t.Fatal(err)
	}
	res, err := http.Post(srv.URL+"/record/start", "application/json", strings.NewReader(`{"tracks":["face"]}`))
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("record: %v %v", err, res)
	}
	if _, err := page.WaitForFunction(`() => document.querySelector('.face-live').dataset.from === 'camera'`, nil); err != nil {
		t.Fatalf("the audience's page has no camera: %v", err)
	}
	time.Sleep(3 * time.Second)
	res, err = http.Post(srv.URL+"/record/stop", "", nil)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("stop: %v %v", err, res)
	}
	stopped := time.Now()
	sh.making.Wait()
	t.Logf("the video was done %s after the recording stopped", time.Since(stopped).Round(time.Millisecond))
	sh.mu.Lock()
	rec, made := sh.recs[0], *sh.made
	sh.mu.Unlock()
	// Twelve a second, from when the camera was there.
	if n := len(rec.Face); float64(n) < 8*(rec.Seconds-0.5) {
		t.Errorf("the audience's page took %d pictures of the face in %.1f seconds, want about twelve a second", n, rec.Seconds)
	}
	if len(rec.Samples) == 0 {
		t.Error("the audience's page said nothing of where the show was")
	}
	if made.File == "" || made.Error != "" {
		t.Fatalf("the video: %+v\n%s", made, said.String())
	}
	if strings.Contains(said.String(), "made again") {
		t.Errorf("the video was made again, as something came late:\n%s", said.String())
	}
}

// Before an audience the show waits at a beat, and the wind behind it does
// not: the same moment of the show has another wind as time goes on around
// it. A video has one time, and the same moment is the same picture.
func TestTheWindGoesOnWhileAShowWaits(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	pace := DefaultPace
	pace.Live, pace.Card, pace.Entered = true, 0.6, 3
	tl := CutWith(take, script, pace, Style{Look: LookSet, Move: 0.9, Transition: 0.5, Card: "blur"})
	live := &Live{Mode: "live", Cursor: 2, Entered: 3, Waiting: true, Beats: []string{}}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl, Live: live})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	const look = `([t, around]) => {
		if (around === null) axxStage.seek(t); else axxStage.seek(t, around);
		const canvas = document.querySelector('.set-behind canvas'), px = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
		let sum = 0;
		for (let i = 0; i < px.length; i += 4) if (px[i + 3] > 200) sum = (sum * 31 + (i / 4) * 7 + px[i]) % 1000000007;
		return sum;
	}`
	see := func(at float64, around any) string {
		t.Helper()
		got, err := s.page.Evaluate(look, []any{at, around})
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(got)
	}
	at := tl.Duration
	if a, b := see(at, 10.0), see(at, 12.5); a == b {
		t.Errorf("the show waits at %.1f s: the wind is the same 2.5 seconds on (%s)", at, a)
	}
	// The same moment drawn twice is the same picture. The two are drawn in
	// one go: the show's page draws by itself too, in its own time, and a
	// picture of its own between the two would be another moment's.
	twice := func(around any) (string, string) {
		t.Helper()
		got, err := s.page.Evaluate(`(args) => { const look = `+look+`; return [look(args), look(args)]; }`, []any{at, around})
		if err != nil {
			t.Fatal(err)
		}
		both, _ := got.([]any)
		if len(both) != 2 {
			t.Fatalf("the two pictures: %v", got)
		}
		return fmt.Sprint(both[0]), fmt.Sprint(both[1])
	}
	if a, b := twice(10.0); a != b {
		t.Errorf("the same moment, with the same time around it: %s, then %s", a, b)
	}
	if a, b := twice(nil); a != b {
		t.Errorf("a video's moment: %s, then %s", a, b)
	}
}

// Before an audience a card goes when the presenter goes on from it: the
// introduction after it is read over the picture, not over the card, though
// time stops at the beat's end.
func TestAShowsCardGoes(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	intro := strings.Replace(holdFeature, "  Scenario: A shop holds a parcel", "  # demo: This is what we are about to see.\n  Scenario: A shop holds a parcel", 1)
	if script, err = ParseScript("features/hold.demo.feature", []byte(intro), Known{}); err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	pace := DefaultPace
	pace.Live, pace.Card, pace.Entered = true, 0.6, 2
	tl := CutWith(take, script, pace, Style{Look: LookSet, Move: 0.9, Transition: 0.5, Card: "blur"})
	if len(tl.Beats) < 2 || len(tl.Segments) < 2 || tl.Segments[0].Kind != "card" || tl.Segments[1].Kind != "hold" {
		t.Fatalf("the show's opening: beats %v, segments %+v", tl.Beats, tl.Segments)
	}
	if hold := tl.Segments[1]; hold.End-hold.Start < 0.55 {
		t.Fatalf("the picture after the card lasts %.2f s, want as long as the card takes to go", hold.End-hold.Start)
	}
	live := &Live{Mode: "live", Cursor: 1, Entered: 2, Waiting: true, Beats: []string{}}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl, Live: live})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	// The end of the introduction's beat, where a show's time stops.
	end := tl.Segments[1].End - 0.001
	got, err := s.page.Evaluate(`(t) => {
		axxStage.seek(t);
		const card = document.querySelector('#stage .card'), style = getComputedStyle(card);
		return [card.hidden || style.display === 'none' || parseFloat(style.opacity) < 0.05, document.querySelector('#stage .subtitle').innerText];
	}`, end)
	if err != nil {
		t.Fatal(err)
	}
	if now, ok := got.([]any); !ok || len(now) != 2 || now[0] != true || !strings.Contains(fmt.Sprint(now[1]), "about to see") {
		t.Errorf("at the end of the introduction's beat: the card gone %v, with %q under it", got.([]any)[0], got.([]any)[1])
	}
}

// What a step did with the camera off ([cut]) stays out of the picture: the
// audience never saw it.
func TestWhatACutStepDidIsNotShown(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	// A step under [cut] seeds the database, and the first step on camera
	// sends nothing.
	take := holdTake()
	take.Steps[1].Exchanges = append(take.Steps[1].Exchanges, core.Exchange{Peer: "parcels-db", Kind: "database", Sent: &core.Message{Title: "seed parcels.holds: 1 row"}})
	take.Steps[2].Exchanges = nil
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	put := tl.Segments[1]
	if put.Kind != "step" || put.Step != 2 {
		t.Fatalf("the first step on camera: %+v", put)
	}
	if got := shown(t, s, put.Start+0.5*(put.End-put.Start)); got["sent"] != "" || got["seen"] != "" || strings.Contains(got["diagram"], "seed") {
		t.Errorf("at the first step on camera, of the step before it: %v", got)
	}
}

// A command a step ran is that command in the terminal, typed out, with what
// it printed: a long thing (a file) in smaller letters, so that more of it
// shows, a demo's cues in it picked out, and how it ended where that was not
// well.
func TestTheTerminalShowsACommand(t *testing.T) {
	src := `Feature: A demo of a demo

  Scenario: A team shows a demo's file
    # demo: [show terminal] A demo is a feature file.
    When the cat command is run with "hold.demo.feature"
    # demo: And a command that fails says so.
    And the axx command is run with "demo missing.demo.feature"
`
	script, err := ParseScript("features/meta.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	file := strings.TrimRight(holdFeature, "\n")
	take := &Take{
		Version: TakeVersion, Feature: "features/meta.demo.feature", Scenario: "A team shows a demo's file", Line: 3, Passed: true,
		Peers: []Peer{{"cat", "command"}, {"axx", "command"}},
		Steps: []TakeStep{
			{Keyword: "When", Text: `the cat command is run with "hold.demo.feature"`, Line: 5, Pack: "cli", Status: "passed", End: 0.01, Exchanges: []core.Exchange{{
				Peer: "cat", Kind: "command", Sent: &core.Message{Title: "cat hold.demo.feature"},
				Seen: &core.Message{Title: "exit code 0", MediaType: "text/plain", Body: file},
			}}},
			{Keyword: "And", Text: `the axx command is run with "demo missing.demo.feature"`, Line: 7, Pack: "cli", Status: "passed", Start: 0.01, End: 0.02, Exchanges: []core.Exchange{{
				Peer: "axx", Kind: "command", Sent: &core.Message{Title: "axx demo missing.demo.feature"},
				Seen: &core.Message{Title: "exit code 2", MediaType: "text/plain", Body: "error: no such file: missing.demo.feature"},
			}}},
		},
	}
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	look := func(at float64) (text string, dense bool, cues, failed int) {
		t.Helper()
		got := shown(t, s, at)
		v, err := s.page.Evaluate(`() => [document.querySelector('.term').classList.contains('dense'), document.querySelectorAll('.term-lines .t-cue').length, document.querySelectorAll('.term-lines .t-failed').length]`)
		if err != nil {
			t.Fatal(err)
		}
		a := v.([]any)
		n := func(x any) int {
			switch x := x.(type) {
			case int:
				return x
			case float64:
				return int(x)
			}
			return 0
		}
		return got["terminal"], a[0] == true, n(a[1]), n(a[2])
	}
	cat := tl.Segments[0]
	// As the step begins, the command is being typed, and nothing is printed.
	if text, _, _, _ := look(cat.Start + 0.05*(cat.End-cat.Start)); !strings.HasPrefix(text, "$ cat") || strings.Contains(text, "Feature:") {
		t.Errorf("the command, as it is typed:\n%s", text)
	}
	// Then the whole file, in smaller letters, with its cues picked out.
	text, dense, cues, _ := look(cat.Start + 0.9*(cat.End-cat.Start))
	if !strings.Contains(text, "$ cat hold.demo.feature\n"+file) || !dense || cues != strings.Count(file, "# demo:") {
		t.Errorf("the file the command printed (small letters: %v, %d cues, want %d):\n%s", dense, cues, strings.Count(file, "# demo:"), text)
	}
	// A command that failed says how it ended.
	text, dense, _, failed := look(tl.Duration)
	if !strings.Contains(text, "$ axx demo missing.demo.feature\nerror: no such file: missing.demo.feature\nexit code 2") || failed != 1 || dense {
		t.Errorf("the command that failed (small letters: %v, %d failures):\n%s", dense, failed, text)
	}
}

// The editor shows a file a step read: a tab with its name, its lines
// numbered, a feature file's keywords and a demo's cues colored, with a
// cue's directions apart from what the audience reads. And a terminal has
// only what happened while it was on: not the file the editor showed.
func TestTheEditorShowsAFile(t *testing.T) {
	src := `Feature: A demo of a demo

  Scenario: A team shows a demo's file
    # demo: [show editor] Meet the demo file.
    Then the hold.demo.feature file in the project folder contains "# demo:"
    # demo: [show terminal] And one command runs it.
    When the axx command is run with "demo hold.demo.feature"
`
	script, err := ParseScript("features/meta.demo.feature", []byte(src), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	file := strings.TrimRight(holdFeature, "\n")
	take := &Take{
		Version: TakeVersion, Feature: "features/meta.demo.feature", Scenario: "A team shows a demo's file", Line: 3, Passed: true,
		Peers: []Peer{{"project", "folder"}, {"axx", "command"}},
		Steps: []TakeStep{
			{Keyword: "Then", Text: `the hold.demo.feature file in the project folder contains "# demo:"`, Line: 5, Pack: "files", Status: "passed", End: 0.01, Exchanges: []core.Exchange{{
				Peer: "project", Kind: "folder", Sent: &core.Message{Title: "read hold.demo.feature"},
				Seen: &core.Message{Title: "features/hold.demo.feature", MediaType: "text/plain", Body: file},
			}}},
			{Keyword: "When", Text: `the axx command is run with "demo hold.demo.feature"`, Line: 7, Pack: "cli", Status: "passed", Start: 0.01, End: 0.02, Exchanges: []core.Exchange{{
				Peer: "axx", Kind: "command", Sent: &core.Message{Title: "axx demo hold.demo.feature"},
				Seen: &core.Message{Title: "exit code 0", MediaType: "text/plain", Body: "hold (30 seconds): hold.mp4"},
			}}},
		},
	}
	tl := Cut(take, script, DefaultPace)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	read := tl.Segments[0]
	if _, err := s.seek(time.Duration((read.Start + 0.5*(read.End-read.Start)) * float64(time.Second))); err != nil {
		t.Fatal(err)
	}
	got, err := s.page.Evaluate(`() => {
		const all = (sel) => [...document.querySelectorAll('.surface-editor ' + sel)].map((e) => e.textContent);
		return {
			tab: all('.ed-tab')[0], path: all('.ed-path')[0], numbers: all('.ed-no').length, first: all('.ed-code')[0],
			keywords: all('.e-keyword'), steps: all('.e-step').length, directions: all('.e-direction'), cues: all('.e-cue').filter((c) => c.trim()).length, comments: all('.e-comment'),
		};
	}`)
	if err != nil {
		t.Fatal(err)
	}
	ed := got.(map[string]any)
	if ed["tab"] != "hold.demo.feature" || ed["path"] != "features" || fmt.Sprint(ed["numbers"]) != fmt.Sprint(strings.Count(file, "\n")+1) || ed["first"] != "# demo: [card 3s] Holding a parcel at the depot" {
		t.Errorf("the file in the editor: tab %v in %v, %v lines, first %q", ed["tab"], ed["path"], ed["numbers"], ed["first"])
	}
	if fmt.Sprint(ed["keywords"]) != "[Feature Scenario]" || fmt.Sprint(ed["steps"]) != "5" {
		t.Errorf("a feature file's colors: keywords %v, %v steps", ed["keywords"], ed["steps"])
	}
	// A cue's directions apart from what the audience reads; a comment that
	// is no cue is a comment.
	if fmt.Sprint(ed["directions"]) != "[[card 3s] [cut] [action] [2s] [speed 4x] [pause 2s]]" || fmt.Sprint(ed["comments"]) != "[# a note of the author's own #  not a part of it]" {
		t.Errorf("a demo's cues: directions %v, comments %v", ed["directions"], ed["comments"])
	}
	// The terminal, when it comes on: the command, and nothing of the file.
	if got := shown(t, s, tl.Duration); !strings.Contains(got["terminal"], "$ axx demo hold.demo.feature\nhold (30 seconds): hold.mp4") || strings.Contains(got["terminal"], "Feature:") || strings.Contains(got["terminal"], "read hold") {
		t.Errorf("the terminal after the editor:\n%s", got["terminal"])
	}
}

// Moves of the camera of different kinds at once combine, as the guide's
// dolly zoom has them: the camera comes nearer as its lens goes wider, and
// the one does not stop the other.
func TestCameraMovesCombine(t *testing.T) {
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [camera zoom 2x for 1s] [camera fov 80deg for 1s] [2s] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := CutWith(take, script, DefaultPace, Settings{}.style())
	if len(tl.Camera) != 2 {
		t.Fatalf("the moves the cut has: %+v", tl.Camera)
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if _, err := s.seek(time.Duration((tl.Camera[0].Start + 1.5) * float64(time.Second))); err != nil {
		t.Fatal(err)
	}
	got, err := s.page.Evaluate(`() => axxStage.camera.now.z`)
	if err != nil {
		t.Fatal(err)
	}
	// As near as the zoom, by the lens: the plain lens is 2·atan(1/3) wide.
	lens := (1.0 / 3) / math.Tan(40*math.Pi/180)
	if z, ok := got.(float64); !ok || math.Abs(z-2*lens) > 0.01 {
		t.Errorf("the camera is %v as near, not %.3f: the zoom %+v and the lens %+v", got, 2*lens, tl.Camera[0], tl.Camera[1])
	}
}

// A project's own moves of the camera and of a surface, as the guide "Build a
// demo's scenes" writes them: its script registers them, axx.yaml names
// them, a cue says them, and the picture has them.
func TestAProjectsOwnMoves(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	motion := `axxStage.cameraMove('lift', (m, was, { geo }) => ({ y: was.y - (m.by || 0.1) * geo.area.h, pitch: was.pitch - 4 }));
axxStage.animation('lean', { place: (m, was) => ({ roll: (m.side === 'left' ? -1 : 1) * (m.angle || 8), y: was.y - 0.02 }) });`
	if err := os.WriteFile(filepath.Join(dir, "demo", "motion.js"), []byte(motion), 0o644); err != nil {
		t.Fatal(err)
	}
	var st Settings
	st.Scenes = []string{"demo/motion.js"}
	st.Own.Camera, st.Own.Animate = []string{"lift"}, []string{"lean"}
	src := strings.Replace(holdFeature, "# demo: [2s] The depot's", "# demo: [camera lift 15% for 0.5s] [animate lean diagram left for 0.5s] [2s] The depot's", 1)
	script, err := ParseScript("features/hold.demo.feature", []byte(src), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := holdTake()
	tl := CutWith(take, script, DefaultPace, st.style())
	lean := slices.IndexFunc(tl.Animations, func(m Move) bool { return m.Kind == "lean" })
	if len(tl.Camera) != 1 || tl.Camera[0].Kind != "lift" || tl.Camera[0].By != 0.15 || lean < 0 || tl.Animations[lean].Side != "left" {
		t.Fatalf("the moves the cut has: %+v, %+v", tl.Camera, tl.Animations)
	}
	s, err := openStudio(context.Background(), dir, st, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if _, err := s.seek(time.Duration((tl.Camera[0].Start + 1) * float64(time.Second))); err != nil {
		t.Fatal(err)
	}
	got, err := s.page.Evaluate(`() => ({ y: axxStage.camera.now.y, h: axxStage.camera.now.h, diagram: document.querySelector('.surface-diagram').style.transform })`)
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	y, h := m["y"].(float64), m["h"].(float64)
	// The camera rose by 15% of the picture, and the diagram leans: turned
	// in the picture's plane, by the matrix the camera sees it through.
	if y > -0.14*h || y < -0.16*h || !strings.HasPrefix(m["diagram"].(string), "matrix3d(") {
		t.Errorf("the camera at %v of a picture %v high, the diagram %v", y, h, m["diagram"])
	}
}

// A take whose request got a long body back, and whose selection found
// many rows: more than a window has room for.
func longTake() *Take {
	take := holdTake()
	var events, rows []string
	for i := 1; i <= 30; i++ {
		events = append(events, fmt.Sprintf(`{"at":"2026-11-%02dT10:15:00Z","kind":"SCANNED","depot":"depot-%02d","note":"scanned at the gate of depot %d, bay %d, by the evening shift"}`, i, i, i, i*3))
		rows = append(rows, fmt.Sprintf(`{"parcel_ref":"PX-%d","until":"2026-11-27T18:00:00Z","reason":"Recipient is away","placed_at":"2026-11-%02dT10:15:00Z","placed_by":"shop-%d","depot":"depot-%02d","bay":%d,"released":false}`, i, i, i, i, i*3))
	}
	take.Steps[2].Exchanges[0].Seen.Body = `{"reference":"PX-1","status":"AT_DEPOT","events":[` + strings.Join(events, ",") + `],"last":"event-30"}`
	take.Steps[3].Exchanges[0].Seen = &core.Message{Title: "30 rows", MediaType: "application/json", Body: "[" + strings.Join(rows, ",") + "]"}
	return take
}

// Before an audience the presenter looks into the picture: a window has
// everything of what it shows and scrolls where it stands, as high as in a
// video; a click on it pulls it forward, as large as the picture, and Esc
// puts it back, with the show going on; f pulls forward what the step is
// about, and going on puts it back. The presenter's picture of the show
// does as the audience's page does.
func TestAShowsWindowsScrollAndComeForward(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	sh := newShow(script, Settings{}, []*Take{longTake()}, "Hold a parcel")
	sh.mu.Lock()
	sh.playFallback()
	sh.mu.Unlock()
	sh.dir, sh.projectDir, sh.ctx = t.TempDir(), t.TempDir(), context.Background()
	sh.said = &lockedText{}
	mux, _ := stageMux(sh.projectDir, sh.st, sh.staged, sh)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer sh.end()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: sh.projectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	page, err := webcore.OwnPage(suite, 1280, 720, 1)
	if err != nil {
		t.Fatal(err)
	}
	// The presenter's picture of the show, in the same browser.
	mirror, err := page.Context().NewPage()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		page playwright.Page
		url  string
	}{{mirror, srv.URL + "/?mirror"}, {page, srv.URL + "/"}} {
		if _, err := p.page.Goto(p.url); err != nil {
			t.Fatal(err)
		}
		if _, err := p.page.WaitForFunction(`() => window.axxReady === true`, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := page.BringToFront(); err != nil {
		t.Fatal(err)
	}
	shots := os.Getenv("AXX_DEMO_SHOTS")
	shot := func(name string) {
		t.Helper()
		if shots == "" {
			return
		}
		if _, err := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(shots, name+".png"))}); err != nil {
			t.Fatal(err)
		}
	}
	say := func(word string) {
		t.Helper()
		res, err := http.Post(srv.URL+"/control/"+word, "", nil)
		if err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode >= 300 {
			t.Fatalf("%s: %s", word, res.Status)
		}
	}
	wait := func(p playwright.Page, what, js string) {
		t.Helper()
		if _, err := p.WaitForFunction(js, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(15000)}); err != nil {
			state, _ := p.Evaluate(`() => ({ errors: window.__axxErrors, forward: !!document.querySelector('#stage > .forward:not([hidden])'), ticker: (document.querySelector('.ticker') || {}).innerText })`)
			t.Fatalf("%s: %v (%v)", what, err, state)
		}
	}
	num := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	// A part of a window that scrolls, where it stands or pulled forward:
	// how far it is scrolled, how much there is, where it is on the page,
	// and how many of its lines it shows.
	part := func(p playwright.Page, sel string) map[string]any {
		t.Helper()
		got, err := p.Evaluate(`(sel) => {
			const el = document.querySelector(sel);
			if (!el) return null;
			const r = el.getBoundingClientRect(), lh = parseFloat(getComputedStyle(el).lineHeight);
			return { top: el.scrollTop, all: el.scrollHeight - el.clientHeight, high: el.clientHeight, lines: el.clientHeight / lh, x: r.left + r.width / 2, y: r.top + r.height / 2, w: r.width, h: r.height, text: el.innerText, scrolls: el.dataset.scroll !== undefined, more: el.dataset.more || '' };
		}`, sel)
		if err != nil || got == nil {
			t.Fatalf("%s: %v %v", sel, err, got)
		}
		return got.(map[string]any)
	}
	const answer = `#stage .surfaces > .surface-api .ap-seen pre`
	const answerForward = `#stage > .forward > .surface-api .ap-seen pre`
	const isForward = `() => { const f = document.querySelector('#stage > .forward'); return !f.hidden && getComputedStyle(f).getPropertyValue('--come') === '1.000'; }`
	const isBack = `() => document.querySelector('#stage > .forward').hidden`

	// The request's beat: what came back is all there, in a part as high as
	// a video has it, which scrolls.
	say("forward")
	wait(page, "what came back shows", `() => { const el = document.querySelector('`+answer+`'); return !!el && el.innerText.includes('"reference"') && getComputedStyle(el).opacity === '1'; }`)
	shot("1-stands")
	a := part(page, answer)
	if a["scrolls"] != true || !strings.Contains(a["text"].(string), `"last": "event-30"`) || num(a["all"]) < 100 || a["more"] != "down right" && a["more"] != "down" {
		t.Errorf("what came back, where it stands: scrolls %v, more %q, %v to scroll, its end there %v", a["scrolls"], a["more"], a["all"], strings.Contains(a["text"].(string), `"last": "event-30"`))
	}
	if lines := num(a["lines"]); lines < 3 || lines > 7 || math.Abs(lines-math.Round(lines)) > 0.05 {
		t.Errorf("what came back shows %.2f lines where it stands, want the few whole lines a video has", lines)
	}
	if err := page.Mouse().Move(num(a["x"]), num(a["y"])); err != nil {
		t.Fatal(err)
	}
	if err := page.Mouse().Wheel(0, 180); err != nil {
		t.Fatal(err)
	}
	wait(page, "the wheel scrolls it", `() => document.querySelector('`+answer+`').scrollTop > 100`)
	wait(mirror, "the presenter's picture scrolls with it", `() => document.querySelector('`+answer+`').scrollTop > 10`)
	shot("2-scrolled")
	if b, m := part(page, answer), part(mirror, answer); math.Abs(num(b["top"])/num(b["all"])-num(m["top"])/num(m["all"])) > 0.03 {
		t.Errorf("scrolled to %v of %v, and the presenter's picture to %v of %v", b["top"], b["all"], m["top"], m["all"])
	}

	// A click pulls it forward: the same window, as large as the picture.
	line := part(page, `#stage .surfaces > .surface-api .ap-line`)
	if err := page.Mouse().Click(num(line["x"]), num(line["y"])); err != nil {
		t.Fatal(err)
	}
	wait(page, "the click pulls it forward", isForward)
	wait(mirror, "the presenter's picture pulls it forward", isForward)
	shot("3-forward")
	f := part(page, answerForward)
	if f["scrolls"] != true || num(f["h"]) < 380 || num(f["w"]) < 400 || !strings.Contains(f["text"].(string), `"last": "event-30"`) {
		t.Errorf("pulled forward, what came back is %v by %v, scrolls %v", f["w"], f["h"], f["scrolls"])
	}
	if err := page.Mouse().Move(num(f["x"]), num(f["y"])); err != nil {
		t.Fatal(err)
	}
	if err := page.Mouse().Wheel(0, 400); err != nil {
		t.Fatal(err)
	}
	wait(page, "it scrolls there", `() => document.querySelector('`+answerForward+`').scrollTop > 300`)
	wait(mirror, "the presenter's picture scrolls with it there", `() => document.querySelector('`+answerForward+`').scrollTop > 10`)
	shot("4-forward-scrolled")

	// Esc puts it back, and the show goes on.
	if err := page.Keyboard().Press("Escape"); err != nil {
		t.Fatal(err)
	}
	wait(page, "Esc puts it back", isBack)
	wait(mirror, "the presenter's picture puts it back", isBack)
	select {
	case <-sh.quit:
		t.Fatal("Esc ended the show, with a window pulled forward")
	default:
	}
	// f pulls forward what the step is about, and going on puts it back.
	if err := page.Keyboard().Press("f"); err != nil {
		t.Fatal(err)
	}
	wait(page, "f pulls it forward", isForward)
	if got, _ := page.Evaluate(`() => [...document.querySelectorAll('#stage > .forward > .surface')].map((s) => s.className).join()`); got != "surface surface-api" {
		t.Errorf("f pulled forward %v, want the API call's window", got)
	}
	say("forward")
	wait(page, "going on puts it back", isBack)

	// The selection's beat: all the rows, which scroll down and across.
	const rows = `#stage .surfaces > .surface-table .tb-body`
	wait(page, "the rows show", `() => { const el = document.querySelector('`+rows+`'); return !!el && !el.closest('[hidden]') && el.querySelectorAll('tbody tr').length === 30 && getComputedStyle(el.querySelector('tbody tr:last-child')).opacity === '1'; }`)
	shot("5-table")
	if r := part(page, rows); r["scrolls"] != true || num(r["all"]) < 100 || !strings.Contains(r["more"].(string), "down") {
		t.Errorf("the rows, where they stand: scrolls %v, more %q, %v to scroll", r["scrolls"], r["more"], r["all"])
	}
	count := part(page, `#stage .surfaces > .surface-table .tb-ask`)
	if err := page.Mouse().Click(num(count["x"]), num(count["y"])); err != nil {
		t.Fatal(err)
	}
	wait(page, "the click pulls the table forward", isForward)
	shot("6-table-forward")
	if r := part(page, `#stage > .forward > .surface-table .tb-body`); num(r["h"]) < 380 {
		t.Errorf("pulled forward, the rows are %v high", r["h"])
	}
	// The down arrow scrolls it there.
	if err := page.Keyboard().Press("ArrowDown"); err != nil {
		t.Fatal(err)
	}
	wait(page, "the down arrow scrolls what is forward", `() => document.querySelector('#stage > .forward > .surface-table .tb-body').scrollTop > 30`)
	// A click beside it puts it back.
	if err := page.Mouse().Click(12, 300); err != nil {
		t.Fatal(err)
	}
	wait(page, "a click beside it puts it back", isBack)
	// The diagram comes forward too, larger than where it stands.
	small := part(page, `#stage .surfaces > .surface-diagram .grid`)
	if err := page.Mouse().Click(num(small["x"]), num(small["y"])); err != nil {
		t.Fatal(err)
	}
	wait(page, "the click pulls the diagram forward", isForward)
	shot("7-diagram-forward")
	if large := part(page, `#stage > .forward > .surface-diagram .grid`); num(large["w"]) < 1.3*num(small["w"]) {
		t.Errorf("pulled forward, the diagram is %v wide, and %v where it stands", large["w"], small["w"])
	}
	if err := page.Keyboard().Press("f"); err != nil {
		t.Fatal(err)
	}
	wait(page, "f puts it back", isBack)
	for _, p := range []playwright.Page{page, mirror} {
		if said, _ := p.Evaluate(`() => (window.__axxErrors || []).join('; ')`); said != "" {
			t.Errorf("the show's page: %v", said)
		}
	}
}

// Before an audience every window has everything of what it shows, and the
// picture is still the video's: each window is where and as large as a
// video has it, with the same lines showing, until someone scrolls it. What
// a window has more than it shows is there to scroll to, and pulled forward
// it is as large as the picture.
func TestAShowsPictureIsTheVideosUntilItIsScrolled(t *testing.T) {
	const feature = `Feature: f
  Scenario: s
    # demo: The shop registers a parcel.
    When a POST request to /api/parcels
    # demo: The service says so in its log,
    Then the parcels log has an entry matching 'registered reference=PX-1'
    # demo: its trace shows where the time went,
    And the "store parcel" span is a child of the "POST /api/parcels" span
    # demo: and the depots hear of it.
    And the parcel-events topic has the events
    # demo: [show terminal] The whole run is one command.
    When the axx command is run with "run"
    # demo: [show editor] And this is its feature file.
    Then the parcels.feature file in the project folder contains "Feature:"
`
	var events, logs, spans, printed, file []string
	for i := 1; i <= 40; i++ {
		events = append(events, fmt.Sprintf(`{"at":"2026-11-%02dT10:15:00Z","kind":"SCANNED","depot":"depot-%02d"}`, i%28+1, i))
		logs = append(logs, fmt.Sprintf("10:00:%02d DEBUG address checked postcode=101%02d attempt=%d", i, i, i))
		spans = append(spans, fmt.Sprintf(`{"id":"s%d","parent":"a","name":"check %d","service":"parcels-api","start":%d,"duration":2}`, i, i, i))
		printed = append(printed, fmt.Sprintf("  ✓ scenario %d passed in %d ms", i, 100+i))
		file = append(file, fmt.Sprintf("    And the response body has reference %d", i))
	}
	logs[29] = "10:00:30 INFO parcel registered reference=PX-1 took=18ms"
	body := `{"reference":"PX-1","events":[` + strings.Join(events, ",") + `],"last":"event-40"}`
	take := &Take{
		Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true,
		Peers: []Peer{{"parcels", "service"}, {"trace", "trace"}, {"parcel-events", "topic"}, {"axx", "command"}, {"project", "folder"}},
		Steps: []TakeStep{
			{Keyword: "When", Text: "a POST request to /api/parcels", Line: 4, Pack: "rest", Status: "passed", End: 0.1, Exchanges: []core.Exchange{
				{Peer: "parcels", Kind: "service", Address: "http://localhost:8080", Sent: &core.Message{Title: "POST /api/parcels", MediaType: "application/json", Body: body}, Seen: &core.Message{Title: "201 Created", MediaType: "application/json", Body: body}},
			}},
			{Keyword: "Then", Text: "the parcels log has an entry matching 'registered reference=PX-1'", Line: 6, Pack: "logs", Status: "passed", Start: 0.1, End: 0.2, Exchanges: []core.Exchange{{
				Peer: "parcels", Kind: "log", Sent: &core.Message{Title: "entry matching registered reference=PX-1"},
				Seen: &core.Message{Title: logs[29], MediaType: "text/plain", Body: strings.Join(logs, "\n")},
			}}},
			{Keyword: "And", Text: `the "store parcel" span is a child of the "POST /api/parcels" span`, Line: 8, Pack: "otel", Status: "passed", Start: 0.2, End: 0.3, Exchanges: []core.Exchange{{
				Peer: "trace", Kind: "trace", Sent: &core.Message{Title: `"store parcel" is a child of "POST /api/parcels"`},
				Seen: &core.Message{Title: "store parcel (parcels-api, 8ms)", MediaType: "application/json", Body: `[{"id":"a","name":"POST /api/parcels","service":"parcels-api","status":"OK","start":0,"duration":60},` + strings.Join(spans, ",") + `,{"id":"b","parent":"a","name":"store parcel","service":"parcels-api","start":45,"duration":7.5,"about":true}]`},
			}}},
			{Keyword: "And", Text: "the parcel-events topic has the events", Line: 10, Pack: "kafka", Status: "passed", Start: 0.3, End: 0.4, Exchanges: []core.Exchange{
				{Peer: "parcel-events", Kind: "topic", Seen: &core.Message{Title: "key PX-1, partition 0, offset 6", MediaType: "application/json", Body: body}},
			}},
			{Keyword: "When", Text: `the axx command is run with "run"`, Line: 12, Pack: "cli", Status: "passed", Start: 0.4, End: 0.5, Exchanges: []core.Exchange{{
				Peer: "axx", Kind: "command", Sent: &core.Message{Title: "axx run"},
				Seen: &core.Message{Title: "exit code 0", MediaType: "text/plain", Body: strings.Join(printed, "\n")},
			}}},
			{Keyword: "Then", Text: `the parcels.feature file in the project folder contains "Feature:"`, Line: 14, Pack: "files", Status: "passed", Start: 0.5, End: 0.6, Exchanges: []core.Exchange{{
				Peer: "project", Kind: "folder", Sent: &core.Message{Title: "read parcels.feature"},
				Seen: &core.Message{Title: "features/parcels.feature", MediaType: "text/plain", Body: "Feature: Parcels\n\n  Scenario: A shop registers a parcel\n    When a POST request to /api/parcels\n" + strings.Join(file, "\n")},
			}}},
		},
	}
	script, err := ParseScript("f.demo.feature", []byte(feature), Settings{}.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	tl := CutWith(take, script, DefaultPace, Settings{}.style())
	video, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer video.close()
	live := &Live{Mode: "recorded", Entered: len(tl.Beats), Beats: []string{}}
	show, err := openStudio(context.Background(), t.TempDir(), Settings{}, &Staged{Take: take, Timeline: tl, Live: live, Mark: "recorded"})
	if err != nil {
		t.Fatal(err)
	}
	defer show.close()
	// The windows of a moment: where each is, and the lines that show in
	// it, as far as it is made of lines; in a show, also how much each of
	// its parts that scroll has to scroll to. A show's page plays in its own
	// time: the moment is asked for and read in one go.
	const windows = `([t, pull]) => {
		axxStage.view(pull ? { name: pull, m: 1 } : null);
		axxStage.seek(t);
		const out = {};
		const from = pull ? '#stage > .forward > .surface' : '#stage .surfaces > .surface';
		for (const s of document.querySelectorAll(from)) {
			const pane = s.querySelector('.pane');
			if (s.hidden || !pane || pane.hidden || getComputedStyle(s).opacity < 0.5 || s.dataset.stands === 'aside') continue;
			const r = pane.getBoundingClientRect();
			const within = (el, box) => { const q = el.getBoundingClientRect(), b = box.getBoundingClientRect(); return q.height > 0 && q.top + q.height / 2 > b.top && q.top + q.height / 2 < b.bottom; };
			const lines = [...pane.querySelectorAll('.lg-line, .tr-span, .ed-line, .t-line')].filter((l) => within(l, l.closest('[data-scroll]') || pane)).map((l) => l.textContent);
			const plain = pane.querySelector('.term-lines');
			const parts = [...pane.querySelectorAll('[data-scroll]')].filter((p) => !p.hidden && p.clientHeight > 0);
			out[[...s.classList].find((c) => c.startsWith('surface-')).slice(8)] = {
				x: r.left, y: r.top, w: r.width, h: r.height,
				lines: lines.length || !plain ? lines : plain.textContent.split('\n'),
				parts: parts.length, more: parts.reduce((sum, p) => sum + p.scrollHeight - p.clientHeight, 0),
			};
		}
		return { windows: out, errors: (window.__axxErrors || []).join('; ') };
	}`
	type window struct {
		X, Y, W, H float64
		Lines      []string
		Parts      int
		More       float64
	}
	read := func(s *studio, at float64, pull string) map[string]window {
		t.Helper()
		got, err := s.page.Evaluate(windows, []any{at, pull})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(got)
		var out struct {
			Windows map[string]window `json:"windows"`
			Errors  string            `json:"errors"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if out.Errors != "" {
			t.Fatalf("the stage at %.2f: %s", at, out.Errors)
		}
		return out.Windows
	}
	// What each step shows, and whether that has more than its room.
	want := []string{"api", "logs", "trace", "queue", "terminal", "editor"}
	n := 0
	for _, seg := range tl.Segments {
		if seg.Kind != "step" {
			continue
		}
		name := want[seg.Step]
		at := seg.End - 0.01
		in, on := read(video, at, "")[name], read(show, at, "")[name]
		if in.W == 0 || on.W == 0 {
			t.Fatalf("step %d: the %s window shows in the video (%v) and in the show (%v)", seg.Step, name, in.W > 0, on.W > 0)
		}
		n++
		if math.Abs(in.X-on.X) > 1.5 || math.Abs(in.Y-on.Y) > 1.5 || math.Abs(in.W-on.W) > 1.5 || math.Abs(in.H-on.H) > 1.5 {
			t.Errorf("the %s window is at %.0f,%.0f and %.0f by %.0f in a video, and at %.0f,%.0f and %.0f by %.0f in a show", name, in.X, in.Y, in.W, in.H, on.X, on.Y, on.W, on.H)
		}
		// The lines a video shows are the ones a show shows first: the
		// last of them, where the window is a terminal, whose lines stand
		// at its bottom.
		if len(in.Lines) > 0 {
			same := len(on.Lines) > 0 && len(on.Lines) <= len(in.Lines)+1
			for i := 0; same && i < min(len(in.Lines), len(on.Lines)); i++ {
				a, b := in.Lines[i], on.Lines[i]
				if name == "terminal" {
					a, b = in.Lines[len(in.Lines)-1-i], on.Lines[len(on.Lines)-1-i]
				}
				same = strings.TrimSpace(a) == strings.TrimSpace(b)
			}
			// A terminal's first lines are cut off where they do not all fit.
			if !same || name != "terminal" && math.Abs(float64(len(in.Lines)-len(on.Lines))) > 1 {
				t.Errorf("the %s window shows, in a video, %d lines:\n%s\nand in a show %d:\n%s", name, len(in.Lines), strings.Join(in.Lines, "\n"), len(on.Lines), strings.Join(on.Lines, "\n"))
			}
		}
		if in.Parts != 0 || on.Parts == 0 || on.More < 50 {
			t.Errorf("the %s window: %d parts scroll in a video; in a show %d, with %.0f more than they show", name, in.Parts, on.Parts, on.More)
		}
		// Pulled forward it is as large as the picture.
		if f := read(show, at, name)[name]; f.W < 0.7*1280 || f.H < 0.55*720 || f.Parts == 0 {
			t.Errorf("pulled forward, the %s window is %.0f by %.0f, with %d parts that scroll", name, f.W, f.H, f.Parts)
		}
		if dir := os.Getenv("AXX_DEMO_SHOTS"); dir != "" {
			// A show's page draws in its own time: for a picture of a moment
			// it is kept from drawing another.
			if _, err := show.page.Evaluate(`() => { window.requestAnimationFrame = () => 0; }`); err != nil {
				t.Fatal(err)
			}
			for k, s := range map[string]*studio{"video": video, "show": show} {
				if _, err := s.page.Evaluate(windows, []any{at, ""}); err != nil {
					t.Fatal(err)
				}
				if _, err := s.page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, fmt.Sprintf("every-%d-%s-%s.png", seg.Step, name, k)))}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := show.page.Evaluate(windows, []any{at, name}); err != nil {
				t.Fatal(err)
			}
			if _, err := show.page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, fmt.Sprintf("every-%d-%s-forward.png", seg.Step, name)))}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n != len(want) {
		t.Errorf("%d of the %d steps showed their window", n, len(want))
	}
}

// In a look without a camera, and on a light stage, a show's windows scroll
// and come forward as in any: what came back under the diagram has all of
// its body, and a click pulls the diagram forward with it.
func TestAFlatLightShowScrollsAndComesForward(t *testing.T) {
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), Known{})
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	var st Settings
	st.Look, st.Theme.Mode = LookFlat, "light"
	take := longTake()
	tl := CutWith(take, script, DefaultPace, st.style())
	live := &Live{Mode: "recorded", Entered: len(tl.Beats), Beats: []string{}}
	s, err := openStudio(context.Background(), t.TempDir(), st, &Staged{Take: take, Timeline: tl, Theme: st.Theme, Live: live})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	var request Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 2 {
			request = seg
		}
	}
	// The moment the request's answer shows, before the mock's call does:
	// asked for and read in one go, as a show's page plays in its own time.
	at := request.Start + (request.End-request.Start)*0.45
	got, err := s.page.Evaluate(`([t, pull]) => {
		window.requestAnimationFrame = () => 0;
		axxStage.view(pull ? { name: 'diagram', m: 1 } : null);
		axxStage.seek(t);
		const pre = document.querySelector((pull ? '#stage > .forward' : '#stage .surfaces') + ' .msg.seen.on pre');
		const forward = document.querySelector('#stage > .forward');
		return { look: document.getElementById('stage').dataset.look, mode: document.documentElement.dataset.mode, scrolls: !!pre && pre.dataset.scroll !== undefined, whole: !!pre && pre.innerText.includes('"last": "event-30"'), more: pre ? pre.scrollHeight - pre.clientHeight : 0, high: pre ? pre.getBoundingClientRect().height : 0, forward: !forward.hidden, errors: (window.__axxErrors || []).join('; ') };
	}`, []any{at, false})
	if err != nil {
		t.Fatal(err)
	}
	m := got.(map[string]any)
	if m["look"] != "flat" || m["mode"] != "light" || m["scrolls"] != true || m["whole"] != true || m["forward"] != false || m["errors"] != "" {
		t.Fatalf("what came back, under the diagram: %v", m)
	}
	if dir := os.Getenv("AXX_DEMO_SHOTS"); dir != "" {
		if _, err := s.page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "flat-1-stands.png"))}); err != nil {
			t.Fatal(err)
		}
	}
	got, err = s.page.Evaluate(`([t]) => {
		axxStage.view({ name: 'diagram', m: 1 });
		axxStage.seek(t);
		const pre = document.querySelector('#stage > .forward .msg.seen.on pre');
		return { scrolls: !!pre && pre.dataset.scroll !== undefined, high: pre ? pre.getBoundingClientRect().height : 0, forward: !document.querySelector('#stage > .forward').hidden, errors: (window.__axxErrors || []).join('; ') };
	}`, []any{at})
	if err != nil {
		t.Fatal(err)
	}
	f := got.(map[string]any)
	high := func(v any) float64 {
		switch n := v.(type) {
		case int:
			return float64(n)
		case float64:
			return n
		}
		return -1
	}
	if f["forward"] != true || f["scrolls"] != true || f["errors"] != "" || high(f["high"]) < high(m["high"]) {
		t.Errorf("pulled forward, what came back is %v high (%v where it stands): %v", f["high"], m["high"], f)
	}
	if dir := os.Getenv("AXX_DEMO_SHOTS"); dir != "" {
		if _, err := s.page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, "flat-2-forward.png"))}); err != nil {
			t.Fatal(err)
		}
	}
}

// A show's page is in a browser's window of any size, which its presenter
// changes as they go (onto the audience's screen, to the whole of it): the
// diagram stays on its board, where it stands and pulled forward, in a wide
// window, a narrow one, and after the window changed.
func TestAShowsDiagramStaysOnItsBoardInAnyWindow(t *testing.T) {
	ctx := context.Background()
	system := "flowchart LR\n  shop([shop]) --> portal --> parcels\n  shop --> parcels\n  parcels --> parcels-db[(parcels-db)]\n  parcels --> address\n  parcels -.-> parcel-events{{parcel-events}} -.-> billing\n  subgraph partners\n    address\n    billing\n  end\n"
	var st Settings
	st.Diagrams = Diagrams{Names: []string{"system"}, Files: map[string]string{"system": "system.mmd"}}
	var err error
	if st.mermaid, err = mermaidFile(ctx, nil); err != nil {
		t.Fatal(err)
	}
	script, err := ParseScript("features/hold.demo.feature", []byte(holdFeature), st.known())
	if err != nil || len(script.Problems) > 0 {
		t.Fatal(err, script.Problems)
	}
	take := longTake()
	tl := CutWith(take, script, DefaultPace, st.style())
	live := &Live{Mode: "recorded", Entered: len(tl.Beats), Beats: []string{}}
	s, err := openStudio(ctx, t.TempDir(), st, &Staged{Take: take, Timeline: tl, Live: live, Diagrams: []Diagram{{Name: "system", Source: system}}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	var selection Segment
	for _, seg := range tl.Segments {
		if seg.Kind == "step" && seg.Step == 3 {
			selection = seg
		}
	}
	// How far the map goes past its board, at each side, where it stands
	// and pulled forward: asked for and read in one go, as a show's page
	// plays in its own time.
	past := func(pull bool) map[string]float64 {
		t.Helper()
		got, err := s.page.Evaluate(`async ([t, pull]) => {
			window.requestAnimationFrame = () => 0;
			await new Promise((done) => setTimeout(done, 60));
			axxStage.view(pull ? { name: 'diagram', m: 1 } : null);
			axxStage.seek(t);
			axxStage.seek(t);
			const board = document.querySelector((pull ? '#stage > .forward' : '#stage .surfaces') + ' > .surface-diagram');
			const b = board.getBoundingClientRect(), m = board.querySelector('.maps').getBoundingClientRect();
			const under = pull ? null : document.querySelector('#stage .surfaces > .surface-table .pane');
			const u = under ? under.getBoundingClientRect() : null;
			return { left: b.left - m.left, right: m.right - b.right, top: b.top - m.top, bottom: m.bottom - b.bottom, wide: m.width / innerWidth, offLeft: -b.left, offRight: b.right - innerWidth, offBottom: (u ? u.bottom : b.bottom) - innerHeight, overlap: u ? b.bottom - u.top : 0 };
		}`, []any{selection.End - 0.01, pull})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for k, v := range got.(map[string]any) {
			switch n := v.(type) {
			case int:
				out[k] = float64(n)
			case float64:
				out[k] = n
			}
		}
		return out
	}
	for _, size := range [][2]int{{1280, 720}, {1728, 1117}, {1100, 900}, {1280, 720}, {2200, 800}} {
		if err := s.page.SetViewportSize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		for _, pull := range []bool{false, true} {
			p := past(pull)
			where := "where it stands"
			if pull {
				where = "pulled forward"
			}
			for _, side := range []string{"left", "right", "top", "bottom", "offLeft", "offRight", "offBottom", "overlap"} {
				if p[side] > 1 {
					t.Errorf("in a window of %d by %d, %s: the map is %.0f past its board's %s (%v)", size[0], size[1], where, p[side], side, p)
					break
				}
			}
			if pull && p["wide"] < 0.5 {
				t.Errorf("in a window of %d by %d, pulled forward, the map is %.2f of the window wide", size[0], size[1], p["wide"])
			}
			if dir := os.Getenv("AXX_DEMO_SHOTS"); dir != "" {
				if _, err := s.page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(filepath.Join(dir, fmt.Sprintf("window-%dx%d-%v.png", size[0], size[1], pull)))}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// A picture of the stage leaves the page as it was, at the video's pixels: a
// 4K video's every frame is drawn at three pixels a point, its phones laid out
// as finely as its first frame's, not only the first frame.
func TestAPictureOfTheStageLeavesItsPixelsAsTheyAre(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	s, err := openStudio(context.Background(), t.TempDir(), Settings{Size: "3840x2160", footage: footage}, &Staged{Take: take, Timeline: reelTimeline(LookSet)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	for i := range 3 {
		if _, err := s.seek(time.Duration(2+i) * time.Second); err != nil {
			t.Fatal(err)
		}
		img, err := s.shot()
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got != image.Pt(3840, 2160) {
			t.Fatalf("picture %d is %v, want 3840x2160", i+1, got)
		}
		ratio, err := s.page.Evaluate(`() => devicePixelRatio`)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(ratio) != "3" {
			t.Fatalf("after picture %d the page has %v pixels a point, want 3", i+1, ratio)
		}
	}
}

// A 4K video's devices are whole in every frame: a set with a tablet, a phone
// and an unfolded phone standing on it is more than the browser draws with
// its own memory, and its pictures then miss tiles of a screen, a different
// few each frame.
func TestA4KSetOfDevicesIsWholeInEveryFrame(t *testing.T) {
	footage := t.TempDir()
	devices := []struct {
		name, surface string
		w, h          int
		folds         []string
	}{{"tablet", "tablet", 1488, 2266, nil}, {"phone", "phone", 1179, 2556, nil}, {"open", "foldable", 2560, 1800, []string{"open"}}}
	take := &Take{Version: TakeVersion, Feature: "f.demo.feature", Scenario: "s", Line: 2, Passed: true}
	tl := &Timeline{Look: LookSet, Subtitles: []Subtitle{}, Beats: []float64{}, Camera: []Move{}, Duration: 12}
	for i, d := range devices {
		from := float64(4 * i)
		file := filepath.Base(drawnScreenOf(t, footage, d.name, d.w, d.h))
		take.Steps = append(take.Steps, TakeStep{Keyword: "When", Text: `the "PX-1" list item is tapped in the courier app`, Line: 4 + i, Pack: "mobile-ios", Status: "passed", Start: from, End: from + 4, Surface: d.surface})
		take.Footage = append(take.Footage, Shot{Surface: d.surface, File: file, At: from, Folds: d.folds})
		tl.Segments = append(tl.Segments, Segment{Kind: "step", Step: i, From: from, To: from + 4, Start: from, End: from + 4, Show: []string{d.surface}})
	}
	s, err := openStudio(context.Background(), t.TempDir(), Settings{Size: "3840x2160", footage: footage}, &Staged{Take: take, Timeline: tl})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	for i := range 10 {
		at := 9*time.Second + time.Duration(i)*time.Second/5
		if _, err := s.seek(at); err != nil {
			t.Fatal(err)
		}
		img, err := s.shot()
		if err != nil {
			t.Fatal(err)
		}
		// The unfolded phone's right half, whose picture is light all over
		// (drawnScreenOf): what is dark there is a tile left out.
		got, err := s.page.Evaluate(`() => { const r = document.querySelector('.surface-foldable .fold-right > .phone-front canvas').getBoundingClientRect(); return [r.left, r.top, r.width, r.height].map((v) => Math.round(v * devicePixelRatio)); }`)
		if err != nil {
			t.Fatal(err)
		}
		var box [4]int
		for j, v := range got.([]any) {
			box[j] = v.(int)
		}
		x0, y0, w, h := box[0], box[1], box[2], box[3]
		dark, n := 0, 0
		for y := y0 + h/10; y < y0+h*9/10; y += 4 {
			for x := x0 + w/10; x < x0+w*9/10; x += 4 {
				r, g, b, _ := img.At(x, y).RGBA()
				if (r+g+b)/3>>8 < 120 {
					dark++
				}
				n++
			}
		}
		if n == 0 || dark*4 > n {
			t.Fatalf("at %v the unfolded phone's right half (%v) is %d of %d dark: tiles of it are not drawn", at, box, dark, n)
		}
	}
}

// A video is filmed in stretches, by several browsers at once, and is one
// video all the same: as long as its timeline, every frame of it decoding,
// with a key frame where each stretch starts. And where they start is the
// video's own: filmed by one browser, it has the same frames at the same
// times.
func TestAVideoFilmedInStretchesIsOneVideo(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	tl := reelTimeline(LookSet)
	tl.Duration = 25 // three stretches, the last a short one
	// Small: what it checks is where the stretches meet, which is the same
	// at any size, and a runner of CI draws every pixel in software, twice
	// over (one browser, then three). At its 30 frames a second, as fewer
	// change more from one to the next, and the encoder starts a key frame
	// of its own where a picture is new.
	st := Settings{Theme: Theme{Caller: "shop"}, Size: "640x360", footage: footage}
	staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
	film := func(browsers int) *video.Track {
		t.Helper()
		most := filmersMost
		filmersMost = browsers
		defer func() { filmersMost = most }()
		out := filepath.Join(t.TempDir(), "reel.mp4")
		if err := Film(context.Background(), t.TempDir(), st, staged, out, nil); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		track, err := video.ReadMP4(data)
		if err != nil {
			t.Fatal(err)
		}
		frames, err := video.Frames(data)
		if err != nil {
			t.Fatalf("with %d browsers, the video does not decode: %v", browsers, err)
		}
		if len(frames) != len(track.Samples) {
			t.Errorf("with %d browsers, %d of the video's %d frames decode", browsers, len(frames), len(track.Samples))
		}
		if d := track.Duration - time.Duration(tl.Duration*float64(time.Second)); d < -50*time.Millisecond || d > 50*time.Millisecond {
			t.Errorf("with %d browsers, the video lasts %s, not the timeline's %.1fs", browsers, track.Duration, tl.Duration)
		}
		return track
	}
	keys := func(track *video.Track) []time.Duration {
		var at []time.Duration
		for _, s := range track.Samples {
			if s.Key {
				at = append(at, s.At.Round(time.Millisecond))
			}
		}
		return at
	}
	several := film(3)
	var want []time.Duration
	for at := 0.0; at < tl.Duration; at += stretchSeconds {
		want = append(want, time.Duration(at*float64(time.Second)))
	}
	if got := keys(several); !slices.Equal(got, want) {
		t.Errorf("the key frames are at %v, not where the stretches start (%v)", got, want)
	}
	one := film(1)
	if len(one.Samples) != len(several.Samples) || !slices.Equal(keys(one), keys(several)) {
		t.Errorf("filmed by one browser, the video has %d frames, key frames at %v; by three, %d, at %v", len(one.Samples), keys(one), len(several.Samples), keys(several))
	}
}

// A stage that films loads its take's pictures as its frames ask for them,
// and draws every moment as a stage that had them all from the start:
// forward, back, and back again to a picture it let go of.
func TestAStageThatFilmsHasEachPictureAsItIsAskedFor(t *testing.T) {
	footage := t.TempDir()
	take := reelTake(t, footage)
	// Each picture of the browser a file of its own, marked apart: a stage
	// that showed another than the moment's would differ.
	page, err := os.ReadFile(filepath.Join(footage, "browser-00.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	base, err := jpeg.Decode(bytes.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	for i := range take.Footage {
		shot := &take.Footage[i]
		if shot.Surface != "browser" {
			continue
		}
		marked := image.NewRGBA(base.Bounds())
		draw.Draw(marked, marked.Bounds(), base, image.Point{}, draw.Src)
		draw.Draw(marked, image.Rect(0, 0, 40*(i+1), 60), image.NewUniform(color.RGBA{uint8(50 * i), 120, 200, 255}), image.Point{}, draw.Src)
		shot.File = fmt.Sprintf("browser-marked-%02d.jpg", i)
		var b bytes.Buffer
		if err := jpeg.Encode(&b, marked, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(footage, shot.File), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tl := reelTimeline(LookSet)
	st := Settings{Theme: Theme{Caller: "shop"}, footage: footage, Size: "1280x720"}
	ctx := context.Background()
	staged := &Staged{Take: take, Timeline: tl, Theme: st.Theme}
	all, err := openStudio(ctx, t.TempDir(), st, staged)
	if err != nil {
		t.Fatal(err)
	}
	defer all.close()
	asked, err := openStudio(ctx, t.TempDir(), st, staged.asked(footage))
	if err != nil {
		t.Fatal(err)
	}
	defer asked.close()
	loaded := func() int {
		n, err := asked.page.Evaluate(`() => performance.getEntriesByType('resource').filter((e) => e.name.includes('/footage/')).length`)
		if err != nil {
			t.Fatal(err)
		}
		switch n := n.(type) {
		case int:
			return n
		case float64:
			return int(n)
		}
		return -1
	}
	files := map[string]bool{}
	for _, s := range take.Footage {
		files[s.File] = true
	}
	// Its first picture is drawn as it opens: a picture of each screen.
	if n := loaded(); n == 0 || n > 2 {
		t.Errorf("as it opened the stage loaded %d of the take's %d pictures, not one of each of its 2 screens", n, len(files))
	}
	for _, at := range []float64{1, 1.5, 6.9, 13, 19.7, 20.75, 25.3, 33.4, 42, 44.5, 2.5, 1, 23.1} {
		if at > tl.Duration {
			continue
		}
		var shots [2]image.Image
		for k, s := range []*studio{all, asked} {
			if _, err := s.seek(time.Duration(at * float64(time.Second))); err != nil {
				t.Fatal(err)
			}
			if shots[k], err = s.shot(); err != nil {
				t.Fatal(err)
			}
		}
		if differ := differentPixels(shots[0], shots[1]); differ > 0 {
			t.Errorf("at %.2fs the stage that loads its pictures as asked differs in %d pixels", at, differ)
		}
	}
}

// differentPixels is how many pixels of two pictures of one size differ by
// more than a shade: Chrome draws one picture on a canvas a level of a
// color apart at times, by the way it came to draw it, which no eye sees.
func differentPixels(a, b image.Image) int {
	if a.Bounds() != b.Bounds() {
		return a.Bounds().Dx() * a.Bounds().Dy()
	}
	apart := func(p, q uint32) bool { return max(p, q)-min(p, q) > 2<<8 }
	n := 0
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if apart(r1, r2) || apart(g1, g2) || apart(b1, b2) {
				n++
			}
		}
	}
	return n
}
