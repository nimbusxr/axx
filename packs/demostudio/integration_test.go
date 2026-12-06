//go:build integration

package demostudio

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/nimbusxr/axx/core"
	webcore "github.com/nimbusxr/axx/packs/web/core"
)

// The studio in a browser: the demo plays in its frame, a click on the
// video's time picks what plays there, and what is typed is in the feature
// file and in the picture.
func TestTheStudioInABrowser(t *testing.T) {
	w := open(t)
	closed := make(chan struct{})
	// The studio's answer to the next change waits to be let go when held is
	// set, as on a slow machine: the change is made at once, and the page
	// hears of it late. answered says when it has been sent.
	var held atomic.Bool
	letGo, answered := make(chan struct{}), make(chan struct{}, 1)
	studio := w.handler(func() { close(closed) })
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !held.Swap(false) {
			studio.ServeHTTP(rw, r)
			return
		}
		rec := httptest.NewRecorder()
		studio.ServeHTTP(rec, r)
		<-letGo
		maps.Copy(rw.Header(), rec.Header())
		rw.WriteHeader(rec.Code)
		_, _ = rw.Write(rec.Body.Bytes())
		answered <- struct{}{}
	}))
	defer srv.Close()
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: w.demo.ProjectDir})
	defer func() { _ = suite.Close(context.Background()) }()
	page, err := webcore.OwnPage(suite, 1440, 900, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	// What goes wrong in the page is said when a wait fails.
	if err := page.AddInitScript(playwright.Script{Content: playwright.String(`window.__errors = []; addEventListener('error', (e) => window.__errors.push(e.message + ' at ' + e.lineno)); addEventListener('unhandledrejection', (e) => window.__errors.push(String(e.reason && e.reason.stack || e.reason)));`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := page.Goto(srv.URL + "/"); err != nil {
		t.Fatal(err)
	}
	wait := func(what, js string, arg any) {
		t.Helper()
		// What is not there yet is waited for, as what is not so yet.
		safe := `((f) => (a) => { try { return f(a); } catch (e) { return false; } })(` + js + `)`
		if _, err := page.WaitForFunction(safe, arg); err != nil {
			// What the page says then: what it saved, and whether it plays.
			says, _ := page.Evaluate(`() => [document.getElementById('saved').textContent, document.getElementById('play').textContent, document.getElementById('clock').textContent, (document.getElementById('refused') || {}).textContent || '', 'marks: ' + [...document.querySelectorAll('#lanes .blk.mark')].map((b) => b.textContent).join(), 'side: ' + (document.querySelector('#inspector .what') || {}).textContent, (document.querySelector('#inspector .quiet') || {}).textContent, 'pointer in: ' + document.activeElement.tagName, 'box: ' + JSON.stringify((document.querySelector('#inspector textarea') || {}).value), 'cards: ' + [...document.querySelectorAll('#lanes .blk.card')].map((b) => JSON.stringify(b.title)).join(), 'errors: ' + window.__errors.join(' ; ')].join(' | ')`)
			t.Fatalf("%s: %v\n  the page: %v", what, err, says)
		}
	}
	// The stage is in the frame, the video's time is under it as tracks, the
	// library has its pictures, and nothing is picked: the side says so.
	wait("the stage in the studio's frame", `() => { const f = document.getElementById('stage'); return f.contentWindow && f.contentWindow.axxReady === true && document.querySelectorAll('#lanes .blk.step').length === 2; }`, nil)
	wait("the video's length", `() => /\/ 0:\d\d\.\d/.test(document.getElementById('clock').textContent) && !/\/ 0:00\.0/.test(document.getElementById('clock').textContent)`, nil)
	wait("nothing picked, and the library", `() => /Nothing is picked/.test(document.getElementById('inspector').textContent) && document.querySelectorAll('#library .tile').length === 5 && !!document.querySelector('#library [data-use="rotate"]')`, nil)
	subtitle := func(text string) string {
		return `() => document.getElementById('stage').contentDocument.querySelector('.subtitle').textContent.includes(` + "`" + text + "`" + `)`
	}
	what := func(title string) string {
		return `() => (document.querySelector('#inspector .what') || {}).textContent === '` + title + `'`
	}
	file := func(has string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !strings.Contains(w.file(t), has); {
			if time.Now().After(deadline) {
				says, _ := page.Evaluate(`() => [document.getElementById('saved').textContent, (document.getElementById('refused') || {}).textContent, JSON.stringify((document.querySelector('#inspector textarea') || {}).value)].join(' | ')`)
				t.Fatalf("the file has no %q (the page: %v):\n%s", has, says, w.file(t))
			}
			time.Sleep(40 * time.Millisecond)
		}
	}
	stopped := `() => document.getElementById('play').textContent === '▶'`
	// calls waits for the call the cues above each step have: "cut",
	// "action" or "", by the step's first words.
	calls := func(want map[string]string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); ; {
			got, text := map[string]string{}, w.file(t)
			lines := strings.Split(text, "\n")
			for step := range want {
				got[step] = ""
				for i, l := range lines {
					if !strings.HasPrefix(strings.TrimSpace(l), step) {
						continue
					}
					for k := i - 1; k >= 0 && strings.HasPrefix(strings.TrimSpace(lines[k]), "#"); k-- {
						for _, c := range []string{"cut", "action"} {
							if strings.Contains(lines[k], "["+c+"]") {
								got[step] = c
							}
						}
					}
					break
				}
			}
			if maps.Equal(got, want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("the calls above the steps are %v, not %v:\n%s", got, want, text)
			}
			time.Sleep(40 * time.Millisecond)
		}
	}
	mouse := page.Mouse()
	// menuAtHead right-clicks a track where the video is, and picks one of
	// what can be done there.
	menuAtHead := func(part string, item *regexp.Regexp) {
		t.Helper()
		head, err := page.Locator("#head").BoundingBox()
		if err != nil {
			t.Fatal(err)
		}
		lane, err := page.Locator(`#lanes .lane[data-part="` + part + `"]`).BoundingBox()
		if err != nil {
			t.Fatal(err)
		}
		if err := mouse.Click(head.X+head.Width/2+2, lane.Y+lane.Height/2, playwright.MouseClickOptions{Button: playwright.MouseButtonRight}); err != nil {
			t.Fatal(err)
		}
		if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: item}).First().Click(); err != nil {
			t.Fatal(err)
		}
	}

	// A click on a line of narration picks it: the side is the narration and
	// nothing else, and what is typed is in the file and in the picture.
	if err := page.Locator("#lanes .say").Filter(playwright.LocatorFilterOptions{HasText: "The depot's database"}).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the narration, alone at the side", `() => document.querySelector('#inspector .what').textContent === 'Narration' && document.querySelector('#inspector textarea').value === "The depot's database has the hold at once." && !!document.querySelector('#inspector [data-time="sayat"]') && !document.querySelector('#inspector .chips')`, nil)
	wait("the picture at that line", subtitle("The depot's database has the hold at once."), nil)
	if err := page.Locator("#inspector textarea").Fill("The depot's database holds it at once."); err != nil {
		t.Fatal(err)
	}
	file("# demo: [2s] The depot's database holds it at once.")
	wait("the picture with what was typed", subtitle("The depot's database holds it at once."), nil)

	// The picture's track has a row for each thing in it. A click on the
	// window's row is the window: where it stands, and nothing else. A
	// choice is written at once, and the line plays again to its end.
	wait("the picture's rows", `() => { const rows = [...document.querySelectorAll('#lanes .lane.things .row:not([data-row="card"])')].map((r) => [...r.querySelectorAll('.blk:not(.mark)')].map((b) => b.textContent).join('|')); return rows.length === 2 && rows[0] === 'diagram' && rows[1] === 'request|table'; }`, nil)
	if err := page.Locator("#lanes .lane.things .row .blk").Filter(playwright.LocatorFilterOptions{HasText: "table"}).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the window, alone at the side", `() => document.querySelector('#inspector .what').textContent === 'Window' && !!document.querySelector('#inspector [data-set="window"][data-value="bottom"].now') && !document.querySelector('#inspector textarea')`, nil)
	if err := page.Locator(`#inspector [data-set="window"][data-value="right"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[window right]")
	wait("the line to end", stopped, nil)
	wait("the window's place on its row", `() => [...document.querySelectorAll('#lanes .lane.things .row .blk')].some((b) => b.textContent === 'table · right')`, nil)

	// The camera: a right-click on its track puts a zoom where the video is,
	// and the side has what it does, from Go, and every option it takes with
	// where its value comes from.
	menuAtHead("camera", regexp.MustCompile(`^Add a camera move`))
	if err := page.Locator(`.flyout .mtile`).Filter(playwright.LocatorFilterOptions{HasText: regexp.MustCompile(`^zoom$`)}).Click(); err != nil {
		t.Fatal(err)
	}
	file("[camera zoom")
	wait("the camera, at the side, and its shelf in the library", `() => document.querySelector('#inspector .what').textContent === 'Camera' && /comes nearer/.test(document.querySelector('#inspector .big').title) && ![...document.querySelectorAll('#inspector .from')].some((f) => f.classList.contains('set')) && document.querySelector('#library .tabs .on').dataset.tab === 'camera' && document.querySelectorAll('#library .tile').length === 5`, nil)
	wait("the move to end", stopped, nil)
	// A picture from the library is another move in its place: one move.
	if err := page.Locator(`#library [data-use="rotate"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[camera rotate")
	if got := w.file(t); strings.Contains(got, "[camera zoom") {
		t.Fatalf("the zoom is still there beside the rotation:\n%s", got)
	}
	wait("the rotation at the side", `() => /goes round/.test(document.querySelector('#inspector .big').title) && !!document.querySelector('#inspector input[data-time="angle"]')`, nil)
	wait("the move to end", stopped, nil)
	// The options are folded, with their values in a line; opened, they
	// stay open.
	wait("the options folded, with their values", `() => !document.querySelector('#inspector details[data-sec="options"]').open && /30°/.test(document.querySelector('#inspector details[data-sec="options"] summary').textContent)`, nil)
	if err := page.Locator(`#inspector details[data-sec="options"] summary`).Click(); err != nil {
		t.Fatal(err)
	}
	// An option the cue sets says so, and goes back to its default.
	if err := page.Locator(`#inspector input[type="number"][data-time="angle"]`).Fill("45"); err != nil {
		t.Fatal(err)
	}
	file("45deg")
	wait("the angle, set here", `() => !!document.querySelector('#inspector [data-reset="angle"]')`, nil)
	wait("the move to end", stopped, nil)
	if err := page.Locator(`#inspector [data-reset="angle"]`).Click(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); strings.Contains(w.file(t), "45deg"); {
		if time.Now().After(deadline) {
			t.Fatalf("the angle is still in the cue:\n%s", w.file(t))
		}
		time.Sleep(40 * time.Millisecond)
	}
	wait("the move to end", stopped, nil)

	// An animation is of the surface whose row is picked: with none, the
	// library says so and adds nothing.
	if err := page.Keyboard().Press("Escape"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`#library [data-tab="animate"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`#library [data-use="spin"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("where to click for a surface's move", `() => /Click a surface's row/.test(document.getElementById('saved').textContent)`, nil)
	if strings.Contains(w.file(t), "[animate") {
		t.Fatalf("a surface's move with no surface picked:\n%s", w.file(t))
	}
	if err := page.Locator("#lanes .lane.things .row .blk").Filter(playwright.LocatorFilterOptions{HasText: "diagram"}).First().Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`#library [data-tab="animate"]`).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`#library [data-use="spin"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate spin diagram")
	wait("the diagram's spin on its row, and at the side", `() => document.querySelector('#inspector .what').textContent === 'Animation · diagram' && [...document.querySelectorAll('#lanes .lane.things .row[data-row="diagram"] .blk.move.own')].length === 1`, nil)
	wait("the spin to end", stopped, nil)

	// The window changes at once where no cue says how: a right-click on its
	// row where it changes, and one of the library's is how it does.
	// Removed, its cue goes, and it changes at once again.
	if err := page.Locator(`#lanes .lane.things .row[data-row="window"] .blk:not(.mark):not(.move)`).Nth(1).Click(playwright.LocatorClickOptions{Button: playwright.MouseButtonRight, Position: &playwright.Position{X: 3, Y: 6}}); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: "How the window changes here"}).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the window's change, alone at the side, with no animation", `() => document.querySelector('#inspector .what').textContent === 'Animation · window' && /No animation here/.test(document.getElementById('inspector').textContent) && document.querySelector('#library .tabs .on').dataset.tab === 'animate'`, nil)
	// What is how one thing becomes another, not what it does in place.
	wait("the window's shelf", `() => !!document.querySelector('#library [data-use="wipe"]') && !document.querySelector('#library [data-use="spin"]')`, nil)
	if err := page.Locator(`#library [data-use="wipe"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate wipe window]")
	wait("the transition to end", stopped, nil)
	if err := page.Locator(`#inspector [data-act="remove"]`).Click(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); strings.Contains(w.file(t), "[animate wipe window]"); {
		if time.Now().After(deadline) {
			t.Fatalf("the window's wipe still in the file:\n%s", w.file(t))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if strings.Contains(w.file(t), "none") {
		t.Fatalf("the studio wrote none:\n%s", w.file(t))
	}

	// An animation of everything, at a moment, played in reverse: from a
	// right-click on a surface's row, with the way it goes at the top of the
	// pictures to pick from.
	if err := page.Locator(`#lanes .lane.things .row[data-row="diagram"] .blk:not(.mark):not(.move)`).First().Click(playwright.LocatorClickOptions{Button: playwright.MouseButtonRight, Position: &playwright.Position{X: 4, Y: 6}}); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: "Animate everything"}).Hover(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.flyout .fsegs button`).Filter(playwright.LocatorFilterOptions{HasText: "Reverse"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.flyout .mtile`).Filter(playwright.LocatorFilterOptions{HasText: regexp.MustCompile(`^dissolve$`)}).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate dissolve everything reverse")
	wait("everything's dissolve at the side, reverse", `() => document.querySelector('#inspector .what').textContent === 'Animation · everything' && !!document.querySelector('#inspector [data-set="way"][data-value="reverse"].set')`, nil)
	wait("the dissolve to end", stopped, nil)
	// The studio's answer to the removal is held back: what is picked and
	// dragged before it comes must stay so (below).
	held.Store(true)
	if err := page.Locator(`#inspector [data-act="remove"]`).Click(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(10 * time.Second); strings.Contains(w.file(t), "[animate dissolve everything reverse"); {
		if time.Now().After(deadline) {
			t.Fatalf("the dissolve still in the file:\n%s", w.file(t))
		}
		time.Sleep(100 * time.Millisecond)
	}

	// A step: how long it plays, and how long the picture holds after it. An
	// edge of its block is dragged, and the file says the hold. (The last
	// step's hold is at the video's end, with no room to drag it further.)
	if err := page.Locator("#lanes .blk.step").First().Click(); err != nil {
		t.Fatal(err)
	}
	wait("the step, alone at the side", `() => document.querySelector('#inspector .what').textContent === 'Step' && document.querySelectorAll('#inspector input[type="range"]').length === 2 && !document.querySelector('#inspector textarea')`, nil)
	grip, err := page.Locator(`#lanes .grip[data-grip="pause"]`).BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	lanes, err := page.Locator("#lanes").BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	_ = mouse.Move(grip.X+grip.Width/2, grip.Y+grip.Height/2)
	_ = mouse.Down()
	_ = mouse.Move(min(grip.X+lanes.Width*0.12, lanes.X+lanes.Width-2), grip.Y+grip.Height/2, playwright.MouseMoveOptions{Steps: playwright.Int(6)})
	wait("what the drag says", `() => /the picture holds for \d/.test(document.getElementById('tip').textContent) && !document.getElementById('tip').hidden`, nil)
	// The answer to the removal comes now, with the edge held: the step
	// stays picked, and the drag is written when the edge is let go.
	select {
	case letGo <- struct{}{}:
	case <-time.After(30 * time.Second):
		t.Fatal("the studio was not asked for the removal")
	}
	select {
	case <-answered:
	case <-time.After(30 * time.Second):
		t.Fatal("the studio did not answer the removal")
	}
	wait("the removal's answer taken, and the step still picked", `() => ![...document.querySelectorAll('#lanes .blk')].some((b) => /dissolve/.test(b.title)) && document.querySelector('#inspector .what').textContent === 'Step'`, nil)
	_ = mouse.Up()
	for deadline := time.Now().Add(10 * time.Second); !regexp.MustCompile(`\[pause \d+(\.\d)?s\]`).MatchString(w.file(t)); {
		if time.Now().After(deadline) {
			says, _ := page.Evaluate(`() => [document.getElementById('saved').textContent, document.getElementById('tip').textContent, (document.querySelector('#inspector .what') || {}).textContent, (document.getElementById('refused') || {}).textContent, document.querySelectorAll('#lanes .grip').length].join(' | ')`)
			t.Fatalf("the file, after the edge was dragged (the page: %v):\n%s", says, w.file(t))
		}
		time.Sleep(50 * time.Millisecond)
	}
	wait("the line to end", stopped, nil)

	// A voice, given as a microphone's would be, from a moment of the video:
	// a take on the voice's row, and nothing in the feature file. A click on
	// it is the take, alone.
	before := w.file(t)
	if _, err := page.Evaluate(`async () => {
		const rate = 48000, n = rate, out = new DataView(new ArrayBuffer(44 + n * 2)), text = (at, s) => [...s].forEach((c, i) => out.setUint8(at + i, c.charCodeAt(0)));
		text(0, 'RIFF'); out.setUint32(4, 36 + n * 2, true); text(8, 'WAVEfmt '); out.setUint32(16, 16, true);
		out.setUint16(20, 1, true); out.setUint16(22, 1, true); out.setUint32(24, rate, true); out.setUint32(28, rate * 2, true);
		out.setUint16(32, 2, true); out.setUint16(34, 16, true); text(36, 'data'); out.setUint32(40, n * 2, true);
		for (let i = 0; i < n; i++) out.setInt16(44 + i * 2, 8000 * Math.sin(2 * Math.PI * 440 * i / rate), true);
		const res = await axxStudio.sendVoice(4.5, out.buffer);
		if (res.error) throw new Error(res.error);
	}`); err != nil {
		t.Fatal(err)
	}
	wait("the voice on its row", `() => document.querySelectorAll('#lanes .row[data-rec="voice"] .blk.take').length === 1`, nil)
	if got := w.file(t); got != before {
		t.Fatalf("the file, with a voice recorded:\n%s", got)
	}
	if err := page.Locator(`#lanes .row[data-rec="voice"] .blk.take`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the voice, alone at the side", `() => document.querySelector('#inspector .what').textContent === 'voice' && /1\.0 s/.test(document.querySelector('#inspector .where').textContent) && !!document.querySelector('#inspector [data-act="remove"]')`, nil)

	// A pen, on its own row, from a moment of the video: what is drawn on the
	// picture as the video plays is a take of its own.
	pen, err := page.Locator(`#lanes .row[data-rec="pen"]`).BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	if err := mouse.Click(pen.X+pen.Width*0.15, pen.Y+pen.Height/2); err != nil {
		t.Fatal(err)
	}
	wait("a moment of the pen's row to record from", `() => document.querySelector('#inspector .what').textContent === 'Record' && !!document.querySelector('#inspector [data-take="pen"][data-value="pen"].on') && !document.querySelector('#inspector [data-take="voice"].on')`, nil)
	if err := page.Locator("#inspector [data-record]").Click(); err != nil {
		t.Fatal(err)
	}
	wait("the picture to draw on", `() => document.getElementById('over').classList.contains('draws') && !document.getElementById('over').hidden`, nil)
	box, err := page.Locator("#over").BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	_ = mouse.Move(box.X+box.Width*0.25, box.Y+box.Height*0.5)
	_ = mouse.Down()
	_ = mouse.Move(box.X+box.Width*0.5, box.Y+box.Height*0.55, playwright.MouseMoveOptions{Steps: playwright.Int(8)})
	_ = mouse.Up()
	wait("the stroke as it is drawn", `() => document.querySelectorAll('#over .ink').length === 1`, nil)
	if err := page.Locator("#inspector [data-stop]").Click(); err != nil {
		t.Fatal(err)
	}
	wait("the pen's take on its row", `() => document.querySelectorAll('#lanes .row[data-rec="pen"] .blk.take').length === 1 && document.querySelectorAll('#lanes .row[data-rec="voice"] .blk.take').length === 1`, nil)
	wait("the take to end", stopped, nil)
	if got := w.file(t); got != before {
		t.Fatalf("the file, with a pen recorded:\n%s", got)
	}

	// The feature file, with what changed in it since the studio opened.
	if err := page.Locator(`#file`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the file, its changes marked", `() => !document.querySelector('.filedrawer').hidden && document.querySelectorAll('.filedrawer .dl.add').length > 0 && /since the studio opened/.test(document.querySelector('.filedrawer .fd-sum').textContent)`, nil)
	if err := page.Locator(`.filedrawer [data-mode="whole"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the whole file", `() => [...document.querySelectorAll('.filedrawer .dl code')].some((c) => /Feature: Hold a parcel/.test(c.textContent))`, nil)
	if err := page.Locator(`.filedrawer .fd-close`).Click(); err != nil {
		t.Fatal(err)
	}

	// The calls: a mark on the Steps track where steps are left out opens
	// the run, the timeline's other view: every step, the left-out one
	// hatched, and [cut] and [action] where they act. The action is dragged
	// to the next step, a step is brought back, the cut is removed, and Undo
	// has it all back.
	if err := page.Locator(`#lanes .blk.leftout`).First().Click(); err != nil {
		t.Fatal(err)
	}
	wait("the run, with its calls and the step left out, picked", `() => !!document.querySelector('#views [data-view="run"].on') && [...document.querySelectorAll('#lanes .blk.call')].map((c) => c.textContent).join() === 'cut,action' && document.querySelectorAll('#lanes .blk.step.run.out').length === 1 && !!document.querySelector('#lanes .blk.step.run.out.sel[data-runstep="0"]') && document.querySelector('#inspector .what').textContent === 'Step'`, nil)
	action, err := page.Locator(`#lanes .blk.call.action`).BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	then, err := page.Locator(`#lanes .blk.step.run[data-runstep="2"]`).BoundingBox()
	if err != nil {
		t.Fatal(err)
	}
	_ = mouse.Move(action.X+action.Width/2, action.Y+action.Height/2)
	_ = mouse.Down()
	_ = mouse.Move(then.X+1, action.Y+action.Height/2, playwright.MouseMoveOptions{Steps: playwright.Int(6)})
	wait("what the drag says", `() => /^action before: Then/.test(document.getElementById('tip').textContent) && !document.getElementById('tip').hidden`, nil)
	_ = mouse.Up()
	calls(map[string]string{"Given": "cut", "When": "", "Then": "action"})
	wait("two steps left out", `() => document.querySelectorAll('#lanes .blk.step.run.out').length === 2`, nil)
	if err := page.Locator(`#lanes .blk.step.run[data-runstep="1"]`).Click(playwright.LocatorClickOptions{Button: playwright.MouseButtonRight}); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: "Bring it back into the video"}).Click(); err != nil {
		t.Fatal(err)
	}
	calls(map[string]string{"Given": "cut", "When": "action", "Then": ""})
	if err := page.Locator(`#lanes .blk.call.cut`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the cut at the side", what("Cut"), nil)
	if err := page.Keyboard().Press("Delete"); err != nil {
		t.Fatal(err)
	}
	calls(map[string]string{"Given": "", "When": "", "Then": ""})
	wait("every step in the video, and no calls", `() => !document.querySelector('#lanes .blk.step.run.out') && !document.querySelector('#lanes .blk.call')`, nil)
	if err := page.Locator(`#undo`).Click(); err != nil {
		t.Fatal(err)
	}
	calls(map[string]string{"Given": "cut", "When": "action", "Then": ""})
	if err := page.Locator(`#views [data-view="video"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the video again, the step left out", `() => !!document.querySelector('#views [data-view="video"].on') && !!document.querySelector('#lanes .blk.leftout')`, nil)

	// A card is added from the timeline, by a right-click on the Steps track:
	// one before the step after that place. It is in the file at once,
	// picked, with its words to change. It has no animation until one is
	// added: a right-click on it, and one of the animations, forward or
	// reverse, which is a block on the card's row as any surface's.
	// The right-click is on the mark of the step left out, which is a place
	// of the track as any other: a click on the mark shows the run, a
	// right-click there has what the track has, and the video stays.
	if err := page.Locator(`#lanes .blk.leftout`).Click(playwright.LocatorClickOptions{Button: playwright.MouseButtonRight}); err != nil {
		t.Fatal(err)
	}
	wait("the track's menu on the mark of the step left out, and the video still", `() => [...document.querySelectorAll('.menu button')].some((b) => /Add a card here/.test(b.textContent)) && ![...document.querySelectorAll('.menu button')].some((b) => /Leave it out/.test(b.textContent)) && !!document.querySelector('#views [data-view="video"].on') && !!document.querySelector('#lanes .blk.leftout')`, nil)
	if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: regexp.MustCompile(`^Add a card here$`)}).First().Click(); err != nil {
		t.Fatal(err)
	}
	file("# demo: [card 3s] A card")
	wait("the card, alone at the side", `() => document.querySelector('#inspector .what').textContent === 'Card' && document.querySelector('#inspector textarea').value === 'A card' && document.querySelectorAll('#lanes .blk.card').length === 2`, nil)
	if err := page.Locator("#inspector textarea").Fill("Later that day"); err != nil {
		t.Fatal(err)
	}
	file("# demo: [card 3s] Later that day")
	wait("the card, with no animation", `() => !document.querySelector('#lanes .row[data-row="card"] .blk.move')`, nil)
	wait("the card's words on its block", `() => !!document.querySelector('#lanes .row[data-row="card"] .blk.card[title="Later that day"]')`, nil)
	if err := page.Locator(`#lanes .row[data-row="card"] .blk.card[title="Later that day"]`).Click(playwright.LocatorClickOptions{Button: playwright.MouseButtonRight, Position: &playwright.Position{X: 3, Y: 6}}); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.menu button`).Filter(playwright.LocatorFilterOptions{HasText: "Animate the card"}).Hover(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.flyout .fsegs button`).Filter(playwright.LocatorFilterOptions{HasText: "Reverse"}).Click(); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`.flyout .mtile`).Filter(playwright.LocatorFilterOptions{HasText: regexp.MustCompile(`^scale$`)}).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate scale card reverse")
	wait("the card's scale at the side, reverse, and on its row", `() => document.querySelector('#inspector .what').textContent === 'Animation · card' && !!document.querySelector('#inspector [data-set="way"][data-value="reverse"].set') && document.querySelectorAll('#lanes .row[data-row="card"] .blk.move').length === 1`, nil)
	wait("the card to have played", stopped, nil)
	// Removed, its cue goes, and Undo has it back.
	if err := page.Locator(`#inspector [data-act="remove"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("# demo: [card 3s] Later that day")
	if err := page.Locator(`#undo`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate scale card reverse")
	// Smaller than the picture, the card is beside the others: it says how
	// large, and where it stands, which the side has once it is smaller.
	if err := page.Locator(`#lanes .row[data-row="card"] .blk.card[title^="Later that day"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the card at the side, the whole picture", `() => document.querySelector('#inspector .what').textContent === 'Card' && document.querySelector('#inspector input[type="number"][data-time="cardsize"]').value === '100' && !document.querySelector('#inspector [data-set="cardplace"]')`, nil)
	if err := page.Locator(`#inspector input[type="number"][data-time="cardsize"]`).Fill("50"); err != nil {
		t.Fatal(err)
	}
	file("[card 3s 0.5x]")
	wait("where it stands, at the side", `() => !!document.querySelector('#inspector [data-set="cardplace"][data-value="left"]')`, nil)
	if err := page.Locator(`#inspector [data-set="cardplace"][data-value="left"]`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[card 3s 0.5x left]")
	wait("the card beside the others, on its row", `() => !!document.querySelector('#lanes .row[data-row="card"] .blk.card.laid')`, nil)

	// A line of narration is removed, and added again where the video is.
	if err := page.Locator("#lanes .say").Filter(playwright.LocatorFilterOptions{HasText: "The depot's database"}).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the narration, at the side", what("Narration"), nil)
	if err := page.Locator(`#inspector [data-act="remove"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("the line gone from its track", `() => ![...document.querySelectorAll('#lanes .say')].some((b) => /depot/.test(b.textContent))`, nil)
	if err := page.Locator("#lanes .blk.step").Last().Click(); err != nil {
		t.Fatal(err)
	}
	wait("the step to end", stopped, nil)
	menuAtHead("narration", regexp.MustCompile(`^Add a line here$`))
	wait("a line to type, with the pointer in it", `() => document.querySelector('#inspector .what').textContent === 'Narration' && document.activeElement === document.querySelector('#inspector textarea')`, nil)
	if err := page.Locator("#inspector textarea").Fill("And there it is."); err != nil {
		t.Fatal(err)
	}
	file("And there it is.")
	wait("the new line on its track", `() => [...document.querySelectorAll('#lanes .say')].some((b) => b.textContent === 'And there it is.')`, nil)

	// Merge is in the library, marked as what goes where the scene changes:
	// clicked, it goes to the change of scene nearest, and where the video
	// has none, the studio says so and writes nothing.
	if err := page.Keyboard().Press("Escape"); err != nil {
		t.Fatal(err)
	}
	if err := page.Locator(`#library [data-tab="animate"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("merge in the library, marked", `() => !!document.querySelector('#library [data-use="merge"] .tag')`, nil)
	unmerged := w.file(t)
	if err := page.Locator(`#library [data-use="merge"]`).Click(); err != nil {
		t.Fatal(err)
	}
	wait("where the scene would change", `() => /no change of scene/.test(document.getElementById('saved').textContent)`, nil)
	if got := w.file(t); got != unmerged {
		t.Fatalf("merge with no change of scene wrote:\n%s", got)
	}

	// Auto: on, the video adds gentle animations of its own, dashed (the
	// card's blur); Adopt all writes them into the file and turns it off.
	if err := page.Locator(`#auto`).Click(); err != nil {
		t.Fatal(err)
	}
	file("# demo: [auto] [card 3s]")
	wait("auto on, the card's blur dashed", `() => document.getElementById('auto').classList.contains('on') && !document.getElementById('adoptall').hidden && !!document.querySelector('#lanes .row[data-row="card"] .blk.move.auto')`, nil)
	if err := page.Locator(`#adoptall`).Click(); err != nil {
		t.Fatal(err)
	}
	file("[animate blur card at 2.5s]")
	if strings.Contains(w.file(t), "[auto]") {
		t.Fatalf("auto still in the file after Adopt all:\n%s", w.file(t))
	}
	wait("auto off, nothing dashed", `() => !document.getElementById('auto').classList.contains('on') && !document.querySelector('#lanes .row[data-row="card"] .blk.move.auto')`, nil)

	// The changes are taken back, one after another, and the studio closes.
	for range 30 {
		// One at a time: the page says when it has taken one back, and only
		// then whether there is another.
		more, err := page.Evaluate(`() => { const b = document.getElementById('undo'); if (b.disabled) return false; document.getElementById('saved').textContent = ''; b.click(); return true; }`)
		if err != nil {
			t.Fatal(err)
		}
		if more != true {
			break
		}
		wait("the change taken back", `() => /Taken back/.test(document.getElementById('saved').textContent)`, nil)
	}
	wait("nothing more to take back", `() => document.getElementById('undo').disabled`, nil)
	if got := w.file(t); got != holdFeature {
		t.Fatalf("the file, with the changes taken back:\n%s", got)
	}
	if err := page.Locator("#close").Click(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the studio did not close")
	}
}
