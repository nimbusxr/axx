//go:build integration

package mobileios

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	_ "image/png" // the screenshots are PNGs
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
	"github.com/nimbusxr/axx/packs/mobile/internal/courierapi"
)

// The integration tests run the parcels example's couriers' app on
// simulators axx makes: of AXX_IOS_DEVICE, or iPhone 16, with the app built
// (xcodebuild in examples/parcels/courier/ios; see its README).

var courierApp = filepath.Join("..", "..", "..", "examples", "parcels", "courier", "ios", "build", "Debug-iphonesimulator", "Courier.app")

func simulator(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("xcrun"); err != nil {
		t.Skip("no Xcode: iOS simulators run on a Mac")
	}
	if name := os.Getenv("AXX_IOS_DEVICE"); name != "" {
		return name
	}
	return "iPhone 16"
}

// foldingSimulator is the iPhone that folds, for the test of what its pages show: the device type
// Xcode has for it, where Xcode has one.
func foldingSimulator(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("xcrun"); err != nil {
		t.Skip("no Xcode: iOS simulators run on a Mac")
	}
	const name = "iPhone Duo"
	out, err := exec.Command("xcrun", "simctl", "list", "devicetypes").Output()
	if err != nil {
		t.Fatalf("cannot list Xcode's device types: %v", err)
	}
	if !strings.Contains(string(out), name+" (") {
		t.Skipf("this Xcode has no %s, the iPhone that folds", name)
	}
	return name
}

func courierBuild(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(courierApp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p, "Info.plist")); err != nil {
		t.Fatalf("the couriers' app is not built: see examples/parcels/courier/ios/README.md (%v)", err)
	}
	return p
}

// harness runs the packs for a test; a failed one prints the screen it read
// and the end of its logs.
func harness(t *testing.T) *cloudtest.Harness {
	t.Helper()
	return harnessWith(t, nil)
}

// harnessWith is harness with the packs' settings, and more packs to run beside them. The tests share one simulator, kept booted
// from one test to the next (packs.mobile-ios.keep), as a run's worker has one for its scenarios:
// each scenario still has it to itself, and its app reset. Setting up a simulator takes minutes
// on a hosted runner, and it is done once. Like any kept simulator, it stays booted after the
// tests, for the next run.
func harnessWith(t *testing.T, config map[string]any, more ...core.Pack) *cloudtest.Harness {
	t.Helper()
	cfg := map[string]any{Name: map[string]any{"keep": true}}
	maps.Copy(cfg, config)
	h := cloudtest.NewWith(t, cfg, append([]core.Pack{appcore.Pack(), mobilecore.Pack(), Pack()}, more...)...)
	once := new(sync.Once)
	reports.Store(h, once)
	t.Cleanup(func() { once.Do(func() { report(t, h) }) })
	return h
}

// reports are the harnesses' failure reports, each made once: by the scenario a test warmed
// (warm), whose end comes first, or at the test's end.
var reports sync.Map // *cloudtest.Harness → *sync.Once

// report prints, for a failed test, what the app showed, the simulator's log, axx's AR library's
// log and the end of the packs' mobile logs.
func report(t *testing.T, h *cloudtest.Harness) {
	if !t.Failed() {
		return
	}
	// What the app showed, as the pack read it, while its session lasts.
	_ = mobilecore.OnDevice(h.SC, "courier", func(_ context.Context, d mobilecore.Device) error {
		// The scenario's context is over by now; the session is not.
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		src, err := d.Session().Source(ctx)
		t.Logf("the courier app's page source at the failure (%v):\n%s", err, src)
		// What the simulator's own log says, in the last minutes, of the app, of the document
		// picker and the files it shows, and of each tap XCTest made (where, and when), with
		// the errors of each of those processes; what UIKit in the app says of each touch it was
		// given and sent on to a window (a tap XCTest made and the app did nothing with either
		// never came to the app, or came and was not taken: twice a tap left the app as it was,
		// and the log had only that XCTest made it); all of what iOS's resolver of documents
		// for apps and its store of document ids say; and what SpringBoard, iOS's service of
		// notifications and RunningBoard say of the app (its notifications, its priority);
		// and what the simulator's touch service says of each tap's finger: XCTest makes a tap
		// with a touchscreen of its own, which it takes away a tenth of a second after the
		// finger is up, and a finger still down then is cancelled (a tap on "Measure parcel"
		// began in the app and was cancelled 170 ms on, with no finger up: the log had no word
		// of the service's). A tap whose "presence: touching" is followed by "digitizer
		// detached" with no "presence: none" between them is that.
		// What the device says of itself: the simulator may be one the axx host runs.
		udid, _ := d.Describe()["udid"].(string)
		if udid != "" {
			out, err := exec.CommandContext(ctx, "xcrun", "simctl", "spawn", udid, "log", "show", "--last", "2m", "--style", "compact", "--predicate", //nolint:gosec // the test's own simulator
				`subsystem BEGINSWITH "com.apple.DocumentManager" OR subsystem BEGINSWITH "com.apple.FileProvider" OR subsystem BEGINSWITH "example.parcels"`+
					` OR (process == "testmanagerd" AND eventMessage BEGINSWITH "Synthesizing event")`+
					` OR ((process == "Courier" OR process CONTAINS[c] "document" OR process CONTAINS[c] "fileprovider") AND messageType IN {16, 17})`+
					` OR (process == "Courier" AND subsystem == "com.apple.UIKit" AND category == "EventDispatch")`+
					` OR process == "ResolverService" OR process == "revisiond" OR eventMessage BEGINSWITH "axx models:" OR eventMessage BEGINSWITH "[axx ar]"`+
					` OR ((process == "SpringBoard" OR process == "usernotificationsd" OR process == "runningboardd") AND eventMessage CONTAINS[c] "courier")`+
					` OR (process == "backboardd" AND subsystem == "com.apple.BackBoard" AND category == "TouchEvents" AND (eventMessage CONTAINS "presence:" OR eventMessage CONTAINS "digitizer" OR eventMessage BEGINSWITH "cancel"))`+
					` OR (process == "testmanagerd" AND subsystem == "com.apple.recap" AND eventMessage CONTAINS "service")`).CombinedOutput()
			lines := strings.Split(string(out), "\n")
			t.Logf("the simulator's log (%v):\n%s", err, strings.Join(lines[max(0, len(lines)-2000):], "\n"))
		}
		// What axx's AR library did in the app: the scene it drew from each pose, and each
		// raycast (from where, and what it hit).
		if r, ok := d.(*running); ok && r.app.camera != nil {
			b, err := os.ReadFile(r.app.camera.log)
			lines := strings.Split(string(b), "\n")
			t.Logf("the end of axx's AR library's log (%v):\n%s", err, strings.Join(lines[max(0, len(lines)-150):], "\n"))
		}
		return nil
	})
	logs, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "*.log"))
	for _, l := range logs {
		b, _ := os.ReadFile(l)
		lines := strings.Split(string(b), "\n")
		t.Logf("the end of %s:\n%s", filepath.Base(l), strings.Join(lines[max(0, len(lines)-80):], "\n"))
	}
	// The screens its failed steps attached, where CI's job keeps what a failure leaves.
	for _, kept := range keepScreens(t.Name(), h.Sink.Attachments, os.Getenv("AXX_TEST_FAILURES")) {
		t.Log(kept)
	}
}

// warm makes the test's simulator before its scenario: setting up the
// simulator axx clones, on a runner that has none yet, and the first
// download of WebDriverAgent take longer than a scenario may.
// The scenario then leases the clone, and resets it as ever.
func warm(t *testing.T, h *cloudtest.Harness, device string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	p, err := poolFor(h.SC, device)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(cloudtest.HostedEnv) != "" {
		// Through an axx host, the host's side has the simulators, in a pool of its own, and
		// leases one as the scenario starts: the simulator this machine keeps (CI's is made
		// before the tests, scripts/ios-simulator.sh), or a clone it makes. A simulator leased
		// here would stay this side's, and the host's side then made a second one beside it,
		// from a simulator to clone it had to set up first: a first boot, which takes a hosted
		// runner most of the job's ten minutes. So only what both sides share and no scenario
		// has time for is made ready here: WebDriverAgent's first download.
		if _, err := wdaFor(ctx, h.SC.Suite()); err != nil {
			t.Fatal(err)
		}
	} else {
		d, err := p.lease(ctx)
		if err != nil {
			t.Fatal(err)
		}
		p.release(d)
	}
	// A WebDriverAgent that ended as it started and was launched again is in the packs' log,
	// which a test that passes does not print: the test says so itself, with what became of
	// it, so that CI's runs that got over it show it too.
	t.Cleanup(func() {
		for _, l := range strings.Split(h.Logged(), "\n") {
			if strings.Contains(l, "WebDriverAgent ended as it started") {
				t.Logf("on this test's simulator: %s", l)
			}
		}
	})
	// The scenario starts now, with all of its time. It ends before the test's other cleanups
	// run: a failure's report is made before it does, while the app runs.
	h.NewScenarioWithin(scenarioLimit)
	if once, ok := reports.Load(h); ok {
		t.Cleanup(func() { once.(*sync.Once).Do(func() { report(t, h) }) })
	}
}

// taskRequestPriority is the priority the app's last background task made its first request at,
// as iOS's networking logs it when a request starts ("qos(0x19)"; 0x9 is the background's, the
// lowest). The task's handler runs on a queue, and what it starts takes the queue's priority.
func taskRequestPriority(t *testing.T, h *cloudtest.Harness) string {
	t.Helper()
	var log string
	err := mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		udid, _ := d.Describe()["udid"].(string)
		out, err := exec.CommandContext(ctx, "xcrun", "simctl", "spawn", udid, "log", "show", "--last", "2m", "--style", "compact", "--predicate", //nolint:gosec // the test's own simulator
			`process == "Courier" AND (eventMessage BEGINSWITH "Starting simulated task" OR eventMessage CONTAINS "resuming, timeouts")`).CombinedOutput()
		log = string(out)
		return err
	})
	if err != nil {
		t.Fatalf("cannot read the simulator's log: %v\n%s", err, log)
	}
	i := strings.LastIndex(log, "Starting simulated task")
	if i < 0 {
		t.Fatalf("the simulator's log has no background task started:\n%s", log)
	}
	m := requestPriority.FindStringSubmatch(log[i:])
	if m == nil {
		t.Fatalf("the simulator's log has no request the background task made:\n%s", log[i:])
	}
	return m[1]
}

var requestPriority = regexp.MustCompile(`resuming, timeouts\([^)]*\) qos\((0x[0-9a-f]+)\)`)

// keyboardStaysUp checks that the on-screen keyboard is up just after a field was filled, and
// stays up: XCTest types as a keyboard plugged in does, and without the library's keyboard.m the
// app's keyboard put the on-screen one away for it and brought it back a second later, sliding a
// sheet over it as a step tapped the sheet's button (an iPad (A16), iOS 27.2: 10 taps of 10 lost).
// Put away, an iPhone's keyboard is below the screen, and an iPad's is gone.
func keyboardStaysUp(t *testing.T, h *cloudtest.Harness) {
	t.Helper()
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		win, err := d.Session().Window(ctx)
		if err != nil {
			t.Errorf("cannot read the window's size: %v", err)
			return nil
		}
		for start := time.Now(); time.Since(start) < 1500*time.Millisecond; {
			keyboard, err := d.Session().Find(ctx, "class name", "XCUIElementTypeKeyboard")
			var r appium.Rect
			if err == nil {
				r, err = keyboard.Rect(ctx)
			}
			if err != nil || r.Y+r.Height > win.Height+1 {
				t.Errorf("%v after the field was filled, the on-screen keyboard is not up: %+v %v", time.Since(start).Round(time.Millisecond), r, err)
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
		return nil
	})
}

// scenarioLimit is how long a scenario may take: on a hosted runner, a
// simulator is slow for minutes after it boots, and a journey of twenty-odd
// steps takes longer than the harness's usual five.
const scenarioLimit = 15 * time.Minute

func signIn(h *cloudtest.Harness) {
	h.OK(`the courier app is launched`)
	h.OK(`the "Sign in" button is disabled in the courier app`)
	h.OK(`the "Courier ID" field in the courier app is filled with "CR-LEJ-12"`)
	h.OK(`the "PIN" field in the courier app is filled with "${env:COURIER_PIN}"`)
	h.OK(`the "Sign in" button is tapped in the courier app`)
}

// A courier finds a parcel far down a long round. The round is a list that makes its rows as it
// scrolls, so the screen has nothing of a row further on: the step looks for it a page at a time
// until the row shows, and scrolls back up to a row it passed.
func TestACourierFindsAParcelFarDownTheRoundOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.LongRound(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "PX-MOB-9401" list item is shown in the courier app`)
	h.OK(`the "PX-MOB-9436" list item is scrolled into view in the courier app`)
	h.OK(`the "PX-MOB-9436" list item is shown in the courier app`)
	h.OK(`the "PX-MOB-9403" list item is tapped in the courier app`)
	h.OK(`the "Mark delivered" button is disabled in the courier app`)
	h.OK(`the courier app shows "PX-MOB-9403"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier reads a parcel's page on an iPhone that folds, shut. Its back button floats over the
// page, in a view as large as the screen, and UIKit's accessibility answered Apple's test
// framework that nothing behind that view is visible: the page had no text, no field and no
// button for a step (library/visible.m, which corrects the answer). The page is read as any
// iPhone's: a button it shows, a field, and a button further down than this screen is high. And
// the back button, outside its navigation bar, had no label (library/backbutton.m): it is the
// one labelled with the round's title, as an iPhone's back button is, and goes back to the round.
func TestACourierReadsAParcelOnAFoldingIPhone(t *testing.T) {
	device := foldingSimulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Measure parcel" button is shown in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is scrolled into view in the courier app`)
	h.OK(`the "Mark delivered" button is enabled in the courier app`)
	h.OK(`the "Today's deliveries" button is tapped in the courier app`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier's folding iPhone is folded, half folded and opened by the step, from the simulator
// as it boots (shut): iOS says it is folded as the step said, the app goes on on the screen that
// shows, which is what WebDriverAgent films (the inner one, its picture wider than tall, while the
// phone is open), and the next scenario starts with the phone as the run found it.
func TestACourierFoldsAFoldingIPhoneOnASimulator(t *testing.T) {
	device := foldingSimulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	register := func() {
		h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	}
	// How the phone is folded, and whether the screen WebDriverAgent shows is wider than tall.
	folded := func() (string, bool) {
		var fold string
		var wide bool
		if err := mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
			var err error
			if fold, err = d.(mobilecore.Folding).Fold(ctx); err != nil {
				return err
			}
			shot, err := d.Session().Screenshot(ctx)
			if err != nil {
				return err
			}
			c, _, err := image.DecodeConfig(bytes.NewReader(shot))
			wide = c.Width > c.Height
			return err
		}); err != nil {
			t.Fatalf("how the phone is folded: %v", err)
		}
		return fold, wide
	}
	register()
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	found, _ := folded()
	t.Logf("the run found the phone %q", found)
	ways := []struct {
		step, fold string
		wide       bool
	}{{"unfolded", "open", true}, {"half folded", "half", true}, {"folded", "closed", false}, {"unfolded", "open", true}}
	for i, w := range ways {
		h.OK(`the courier app's phone is ` + w.step)
		if got, wide := folded(); got != w.fold || wide != w.wide {
			t.Fatalf("after %q the phone says it is %q and shows a screen wider than tall %v, want %q and %v", w.step, got, wide, w.fold, w.wide)
		}
		// The app is in front, where it was, and steps work on the screen that shows.
		if i == 0 {
			h.OK(`the courier app shows "Hello, Hanna Wolf"`)
			h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
		}
		h.OK(`the courier app shows "PX-MOB-9401"`)
		h.OK(`the "Measure parcel" button is shown in the courier app`)
	}
	// As it is already: nothing to do.
	h.OK(`the courier app's phone is unfolded`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	h.NewScenarioWithin(scenarioLimit)
	register()
	h.OK(`the courier app is launched`)
	if got, _ := folded(); got != found {
		t.Errorf("the next scenario starts with the phone %q; the run found it %q", got, found)
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
	// Before the app is launched in a scenario, too: the phone it starts on.
	h.NewScenarioWithin(scenarioLimit)
	register()
	h.OK(`the courier app's phone is half folded`)
	h.OK(`the courier app is launched`)
	h.OK(`the courier app shows "Sign in"`)
	if got, wide := folded(); got != "half" || !wide {
		t.Errorf("the app was launched on a phone that says it is %q, its screen wider than tall %v; want half, and wide", got, wide)
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier delivers a parcel on a simulator, with every step of the packs;
// the next scenario, on the same simulator, starts signed out (the first kept
// its sign-in in the keychain, which outlives the app), and iOS asks again
// for notifications. One simulator for both, as a run's worker has.
func TestCouriersOnASimulator(t *testing.T) {
	device := simulator(t)
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"}, {"locale", "en-GB"}, {"location", "51.3397, 12.3731"},
	})
	signIn(h)
	h.OK(`the courier app's dialog shows "Send You Notifications"`)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Mark delivered" button is disabled in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	keyboardStaysUp(t, h)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the courier app shows "Mark PX-MOB-9401 delivered?"`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	// A runner reads SpringBoard's screen in seconds, not in a fraction of one.
	h.OK(`within 30s the courier app shows a notification "PX-MOB-9401 delivered"`)
	// A notification that never came: the failure attaches what the simulator logged of the app's
	// notifications, the app posting the one that did come among them, and what the system did
	// with it (iOS 27's SpringBoard saves it to Notification Center); the step's log has its end.
	_ = h.Fails(`within 1s the courier app shows a notification "PX-MOB-0000 delivered"`, `shows no notification "PX-MOB-0000 delivered"`)
	if !slices.ContainsFunc(h.Sink.Logs, func(l string) bool { return strings.Contains(l, "logged of its notifications (the end of it)") }) {
		t.Errorf("the failure's log has nothing the device logged of the app's notifications: %q", h.Sink.Logs)
	}
	i := slices.IndexFunc(h.Sink.Attachments, func(a cloudtest.Attachment) bool { return strings.Contains(a.Name, "logged of its notifications") })
	if i < 0 {
		t.Fatalf("the failure attaches no notifications log: %d attachments", len(h.Sink.Attachments))
	}
	if log := string(h.Sink.Attachments[i].Body); !strings.Contains(log, "notified PX-MOB-9401 delivered") || !strings.Contains(log, "Saving notification") {
		t.Errorf("the notifications log has not the app posting the notification and the system saving it:\n%s", log)
	}
	// And what the notification system was doing: SpringBoard's log and its threads.
	j := slices.IndexFunc(h.Sink.Attachments, func(a cloudtest.Attachment) bool { return strings.Contains(a.Name, "notification system") })
	if j < 0 || !strings.Contains(string(h.Sink.Attachments[j].Body), "SpringBoard's threads (pid ") || !strings.Contains(string(h.Sink.Attachments[j].Body), "SpringBoard[") {
		t.Errorf("the failure attaches no account of SpringBoard's log and threads")
	}
	h.OK(`the "Back to deliveries" button is tapped in the courier app`)
	h.OK(`the courier app does not show "PX-MOB-9401"`)
	// The pull refreshes the list: the app asks for the day's deliveries again.
	lists := api.Lists()
	h.OK("the courier app is swiped down")
	for deadline := time.Now().Add(5 * time.Second); api.Lists() == lists; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Error("the swipe down did not refresh the deliveries")
			break
		}
	}
	h.OK(`the courier app is opened with the "parcels-courier://deliveries/PX-MOB-9402" link`)
	h.OK(`the courier app shows "Prager Str. 3, 04103 Leipzig"`)
	h.OK("the courier app is sent to the background")
	h.OK("the courier app is brought back")
	h.OK(`the courier app shows "Prager Str. 3, 04103 Leipzig"`)
	h.OK("the courier app is restarted")
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	for _, l := range h.Sink.Logs {
		// What the device logged of the app's notifications, which the notification that never came
		// quotes above, is the device's text, not axx's: it names SpringBoard's threads in hex, and a
		// thread can be 4711 (SpringBoard[2997:4711]).
		if strings.Contains(l, "4711") && !strings.Contains(l, "logged of its notifications") {
			t.Errorf("the PIN is in the logs: %s", l)
		}
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	h.NewScenarioWithin(scenarioLimit)
	h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	h.OK(`the courier app is launched`)
	h.OK(`the courier app shows "Sign in"`)
	h.OK(`the "Courier ID" field in the courier app has the value '""'`)
	signIn(h)
	h.OK(`the courier app's dialog shows "Send You Notifications"`)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// recordingsKept checks that the scenario kept a trace of the courier app,
// its screen after each step, and a video of its phone as it ran, with a
// chapter for each step; and that the run kept one more, of its scenarios.
func recordingsKept(t *testing.T, h *cloudtest.Harness) {
	t.Helper()
	traces, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "traces", "*-courier-*.html"))
	videos, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "videos", "test-*.mp4"))
	if len(traces) != 1 || len(videos) != 1 {
		t.Fatalf("traces %v, videos %v; the scenario's logs:\n%s", traces, videos, strings.Join(h.Sink.Logs, "\n"))
	}
	page, _ := os.ReadFile(traces[0])
	if n := strings.Count(string(page), "data:image/jpeg;base64,"); n < 5 {
		t.Errorf("the trace has %d screens, not one for each step from the app's start", n)
	}
	movie, _ := os.ReadFile(videos[0])
	if len(movie) < 8 || string(movie[4:8]) != "ftyp" || !bytes.Contains(movie, []byte("avcC")) {
		t.Errorf("the video is not H.264 in an MP4 file: %q", movie[:min(len(movie), 16)])
	}
	// The first step's chapter opens every video; steps that start in the same moment share one.
	for _, want := range []string{"chpl", "* the courier ios app with the following properties:"} {
		if !bytes.Contains(movie, []byte(want)) {
			t.Errorf("the video's chapters lack %q", want)
		}
	}
	if err := h.Suite.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("AXX_KEEP_RECORDINGS"); dir != "" {
		_ = os.CopyFS(dir, os.DirFS(filepath.Join(h.Dir, ".axx", "mobile")))
	}
	run, err := os.ReadFile(filepath.Join(h.Dir, ".axx", "mobile", "videos", "run.mp4"))
	if err != nil || len(run) <= len(movie) || !bytes.Contains(run, []byte("✓ "+h.SC.Name)) {
		t.Errorf("the run's video is not the scenario's after cards: %d bytes, the scenario's %d (%v)", len(run), len(movie), err)
	}
}

// A scenario keeps what the settings ask: a trace and a video of its phone.
func TestRecordingsOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harnessWith(t, map[string]any{"mobile-core": map[string]any{"traces": "always", "videos": "always"}})
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK("the courier app is swiped down")
	// How the device is folded, which a demo draws it by: the folding iPhone's simulator says how
	// it is (shut as it boots; a simulator kept from run to run, as Device Hub left it), and its
	// screenshots are of the screen that shows then, the inner one wider than tall; any other
	// simulator says nothing.
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		fold, err := d.(mobilecore.Folding).Fold(ctx)
		if err != nil {
			t.Errorf("the %s simulator does not say how it is folded: %v", device, err)
			return nil
		}
		if !strings.Contains(device, "Duo") {
			if fold != "" {
				t.Errorf("the %s simulator says it is folded %q", device, fold)
			}
			return nil
		}
		shot, err := d.Session().Screenshot(ctx)
		if err != nil {
			t.Errorf("the %s simulator's screenshot: %v", device, err)
			return nil
		}
		c, _, err := image.DecodeConfig(bytes.NewReader(shot))
		if wide := c.Width > c.Height; err != nil || !slices.Contains([]string{"closed", "half", "open"}, fold) || wide != (fold != "closed") {
			t.Errorf("the %s simulator says it is folded %q, and its screenshot is %dx%d (%v): the outer screen is taller than wide, the inner one wider", device, fold, c.Width, c.Height, err)
		}
		return nil
	})
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
	recordingsKept(t, h)
}

// A courier shares the van's location and drives east along Grimmaische Straße at 50 km/h: the
// app hears the phone move, with its speed and course, and reports it; the step waits for the
// phone to arrive.
func TestACourierSharesTheVanOnASimulator(t *testing.T) {
	device := simulator(t)
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"}, {"location", "51.3397, 12.3731"},
	})
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "Share van location" switch is tapped in the courier app`)
	h.OK(`the courier app's dialog shows "use your location"`)
	h.OK(`the courier app's dialog is accepted`)
	h.OK("the courier app's phone travels at 50 km/h through:", [][]string{{"51.3397", "12.3731"}, {"51.3397", "12.3760"}})
	// Its course, where CoreLocation gives one: the simulators of older Xcodes report none.
	api.TheVanTravelled(t, [2]float64{51.3397, 12.3731}, [2]float64{51.3397, 12.3760}, 50/3.6, false)
}

// A courier delivers with the app in the background: the delivered notification's Next delivery
// action (in the menu a long press shows) opens the next parcel, and the notification of that
// one, tapped, today's deliveries.
func TestACourierFollowsNotificationsOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"},
	})
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK("the courier app is sent to the background")
	h.OK(`the "Next delivery" action of the "PX-MOB-9401 delivered" notification is tapped in the courier app`)
	h.OK(`the courier app shows "Prager Str. 3, 04103 Leipzig"`)
	h.OK(`the "Signed by" field in the courier app is filled with "Lena Vogel"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK("the courier app is sent to the background")
	h.OK(`the "PX-MOB-9402 delivered" notification is tapped in the courier app`)
	h.OK(`the courier app shows "No deliveries left today."`)
}

// parcelScene is the parcels example's scene of a parcel on a porch, 60 cm long, its front corners
// in guards.
var parcelScene = filepath.Join("..", "..", "..", "examples", "parcels", "acceptance", "scenes", "parcel-on-porch.glb")

// A courier measures a parcel with the app's AR view, whose camera sees a scene: a tap on each
// of the parcel's front corners (on the guard over it, which lands on the corner), and the app
// measures them exactly 60 cm apart. A scene object the scene has not got is named with those it
// has; and a running app whose camera is given a scene starts again, to see it.
func TestACourierMeasuresAParcelOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	scene, err := filepath.Abs(parcelScene)
	if err != nil {
		t.Fatal(err)
	}
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"},
	})
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK("the courier app's camera sees " + scene)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`) // started again, the courier still signed in
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Measure parcel" button is tapped in the courier app`)
	h.OK(`the courier app shows "Tap one end of the parcel, then the other"`)
	_ = h.Fails(`the "parcel" in the courier app's camera view is tapped`, `its objects are "front left corner", "front right corner"`)
	h.OK(`the "front left corner" in the courier app's camera view is tapped`)
	h.OK(`the "front right corner" in the courier app's camera view is tapped`)
	h.OK(`the courier app shows "60 cm"`)
	// The app ends with its scenario: its AR view, left drawing the scene, would take the Mac's
	// processors from the scenarios running beside it, for the rest of the run.
	var udid string
	_ = mobilecore.OnDevice(h.SC, "courier", func(_ context.Context, d mobilecore.Device) error {
		// What the device says of itself: the simulator may be one the axx host runs.
		udid, _ = d.Describe()["udid"].(string)
		return nil
	})
	if udid == "" {
		t.Fatal("the courier app's device names no simulator")
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ps", "-Ao", "args").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.Contains(l, udid) && strings.Contains(l, "Courier.app/Courier") {
			t.Errorf("the courier app outlives its scenario: %s", l)
		}
	}
}

// A courier gets out of the van, walks up the garden path, steps onto the porch and points the
// phone down at the parcel to measure it: the app's camera sees the scene from wherever the phone
// is. From the van, the parcel is out of the camera's view.
func TestACourierWalksUpToAParcelAndMeasuresItOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	scene, err := filepath.Abs(parcelScene)
	if err != nil {
		t.Fatal(err)
	}
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"},
	})
	h.OK("the courier app's camera sees " + scene)
	h.OK(`the courier app's phone moves to the scene's "by the van" camera`)
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Measure parcel" button is tapped in the courier app`)
	_ = h.Fails(`the "front left corner" in the courier app's camera view is tapped`, `the "front left corner" is out of the camera's view`)
	h.OK(`the courier app's phone travels the scene's "up the garden path" path`)
	h.OK("the courier app's phone moves 1 m forward")
	h.OK("the courier app's phone turns 40 degrees down")
	h.OK(`the "front left corner" in the courier app's camera view is tapped`)
	h.OK(`the "front right corner" in the courier app's camera view is tapped`)
	h.OK(`the courier app shows "60 cm"`)
}

// A courier scans a parcel's label with the app's camera, which sees a photo of it: the app reads
// its QR code (a metadata output) and opens the parcel.
func TestACourierScansALabelOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"permissions", "camera"},
	})
	h.OK("the courier app's camera sees " + courierapi.Label(t))
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the "Scan label" button is tapped in the courier app`)
	h.OK(`the courier app shows "Lena Vogel"`)
	_ = h.Fails(`the "label" in the courier app's camera view is tapped`, "which has no objects to tap: a scene names them")
}

// A courier photographs the parcel where they left it: the camera sees the porch scene, and the
// photo (a photo output) reaches the service as a JPEG, upright as the phone was held.
func TestACourierPhotographsAParcelAtTheDoorOnASimulator(t *testing.T) {
	device := simulator(t)
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	scene, err := filepath.Abs(parcelScene)
	if err != nil {
		t.Fatal(err)
	}
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"permissions", "camera"},
	})
	h.OK("the courier app's camera sees " + scene)
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Photo at the door" button is tapped in the courier app`)
	h.OK(`the "Take photo" button is tapped in the courier app`)
	h.OK(`the courier app shows "photo-at-the-door.jpg attached"`)
	docs := api.Documents()
	if len(docs) != 1 || docs[0].Name != "photo-at-the-door.jpg" || docs[0].ContentType != "image/jpeg" {
		t.Fatalf("documents: %+v", docs)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(docs[0].Content))
	if err != nil || cfg.Width != 1920 || cfg.Height != 1080 {
		t.Errorf("the photo: %+v, %v", cfg, err)
	}
	// Taken upright: the photo says to turn it a quarter (EXIF orientation 6), as an iPhone's does.
	if !bytes.Contains(docs[0].Content[:min(len(docs[0].Content), 4096)], []byte{0x01, 0x12, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01, 0x00, 0x06}) {
		t.Errorf("the photo is not marked to be turned upright")
	}
}

// onTheDevice opens the device's own files in the system's document picker: under Browse on an
// iPhone, and in the picker's sidebar on an iPad, which has no Browse.
func onTheDevice(h *cloudtest.Harness, device string) {
	if strings.HasPrefix(device, "iPad") {
		h.OK(`the "On My iPad" text is tapped in the courier app`)
		return
	}
	h.OK(`the "Browse" button is tapped in the courier app`)
	h.OK(`the "On My iPhone" text is tapped in the courier app`)
}

// A courier attaches a document from the phone's files to a delivery: the recipient's leave to
// put the parcel in his garage, which the documents property put On My iPhone, picked in the
// system's document picker as a courier picks it.
func TestACourierAttachesADocumentOnASimulator(t *testing.T) {
	device := simulator(t)
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	pdf := courierapi.SafePlaceAuthorization(t)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"documents", pdf},
	})
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Attach document" button is tapped in the courier app`)
	onTheDevice(h, device)
	h.OK(`the "safe-place-PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the courier app shows "safe-place-PX-MOB-9401.pdf attached"`)
	want, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	docs := api.Documents()
	if len(docs) != 1 || docs[0].Reference != "PX-MOB-9401" || docs[0].Name != "safe-place-PX-MOB-9401.pdf" ||
		docs[0].ContentType != "application/pdf" || !bytes.Equal(docs[0].Content, want) {
		t.Errorf("the service has %+v, want PX-MOB-9401's safe-place-PX-MOB-9401.pdf (application/pdf, %d bytes)", docs, len(want))
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	// The next scenario on the simulator finds nothing a scenario before put in its files.
	h.NewScenarioWithin(scenarioLimit)
	h.OK("the courier ios app with the following properties:", [][]string{{"app", courierBuild(t)}, {"device", device}})
	signIn(h)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Attach document" button is tapped in the courier app`)
	onTheDevice(h, device)
	h.OK(`the courier app does not show "safe-place-PX-MOB-9401"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// The round reminder, a background task iOS runs now and then, runs now: the courier, in another
// app, is told how many deliveries are left today. The app is suspended by then, as iOS suspends an
// app in the background, and SpringBoard wakes it for the task. A task runs once for each time the
// app schedules it, and the app schedules the next as it runs: once the courier delivers one, it
// runs again, and tells of the one left. A name the app does not permit fails, naming those it does.
func TestACourierIsRemindedOfTheRoundOnASimulator(t *testing.T) {
	device := simulator(t)
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := harness(t)
	warm(t, h, device)
	h.OK("the courier ios app with the following properties:", [][]string{
		{"app", courierBuild(t)}, {"device", device}, {"timezone", "Europe/Berlin"},
	})
	signIn(h)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "PX-MOB-9401"`)
	h.OK("the courier app is sent to the background")
	time.Sleep(15 * time.Second) // iOS suspends the app a few seconds into the background
	_ = h.Fails(`the "example.parcels.courier.round-reminders" background task is run in the courier app`, `its background tasks are "example.parcels.courier.round-reminder"`)
	h.OK(`the "example.parcels.courier.round-reminder" background task is run in the courier app`)
	if got := taskRequestPriority(t, h); got == "0x9" {
		t.Errorf("the task's request for the deliveries ran at the background's priority (qos %s): a Mac whose processors are busy leaves that waiting, "+
			"and the task outruns its 30 seconds (the library's onScreenQueue)", got)
	}
	// A fresh simulator's first notification: SpringBoard's notifications pipeline (its Do Not
	// Disturb resolution, its notification intelligence) has delivered it a minute late on CI's
	// runner.
	h.OK(`within 1m the courier app shows a notification "2 deliveries left today"`)
	h.OK(`the courier app shows a notification "Next: PX-MOB-9401"`)
	h.OK("the courier app is brought back")
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK("the courier app is sent to the background")
	h.OK(`the "example.parcels.courier.round-reminder" background task is run in the courier app`)
	h.OK(`within 30s the courier app shows a notification "1 delivery left today"`)
}
