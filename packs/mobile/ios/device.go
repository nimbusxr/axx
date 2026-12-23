package mobileios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/npm"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// runner runs an app for the scenarios that registered it.
type runner struct{ app *app }

func (r runner) Kind() string { return "ios" }

// RunsHere is whether this machine can run the app: a simulator needs a Mac,
// a device farm does not.
func (r runner) RunsHere() bool { return r.app.server != "" || runtime.GOOS == "darwin" }

// Start leases a simulator for the scenario and starts a session of the app
// on it, reset: the app installed afresh, its keychain and permissions
// reset, the permissions the registration grants granted, and the
// simulator's location set. The app is not launched yet.
func (r runner) Start(sc *core.Scenario) (mobilecore.Device, error) {
	a := r.app
	ctx := sc.Context()
	d := &running{app: a, bundleID: a.bundleID, scenario: sc}
	client := &appium.Client{URL: a.server}
	caps := wdaSession
	if a.server == "" {
		p, err := poolFor(sc, a.device)
		if err != nil {
			return nil, err
		}
		// Waiting for a device another scenario has, or for one being made
		// ready (a first boot takes minutes), is not the step's own work.
		release := sc.Hold()
		dev, err := p.lease(ctx)
		release()
		if err != nil {
			return nil, err
		}
		d.pool, d.dev, d.key = p, dev, p.key
		if err := d.reset(ctx, sc.Suite()); err != nil {
			p.release(dev)
			return nil, err
		}
		if err := dev.ensureWDA(ctx, sc.Suite().Logger().Warn); err != nil {
			p.release(dev)
			return nil, err
		}
		// WebDriverAgent itself: the session is a request to it, the app not
		// launched yet (a step launches it, or opens a link). Where it answers
		// now: one launched again has other ports.
		client = &appium.Client{URL: dev.wdaURL(), HTTP: &http.Client{}}
	}
	if d.dev == nil {
		caps = a.capabilities(d.bundleID)
	}
	s, err := client.NewSession(ctx, caps)
	if err != nil {
		d.releaseDevice()
		return nil, fmt.Errorf("cannot start the %s app: %w", a.name, err)
	}
	d.session = s
	// The app's screen is the app's, even while a banner or the status bar
	// of SpringBoard's is in front.
	if err := s.Settings(ctx, map[string]any{"defaultActiveApplication": d.bundleID}); err != nil {
		_ = d.Stop(true)
		return nil, fmt.Errorf("cannot start the %s app: %w", a.name, err)
	}
	// The screen's stream shows the app the way up it is: iOS gives a
	// screen's picture as the screen stands in the phone, with the way up the
	// app is beside it, and WebDriverAgent turns the stream's pictures by it
	// only when asked, as it turns its screenshots always. A folding iPhone's
	// inner screen stands upright in the phone and shows the app on its side.
	// A farm's WebDriverAgent of before the setting streams as it did.
	_ = s.Settings(ctx, map[string]any{"mjpegFixOrientation": true})
	if d.dev != nil {
		// A scenario answers what it leaves unanswered as it ends (Stop); one
		// stopped short (a killed run on a kept simulator) leaves its dialog,
		// which outlives the app it asked for and would take this scenario's
		// taps. The app has not started yet, so a dialog now is left over.
		// The answer stays with the app installed afresh: it is reset again.
		left, err := dismissLeftDialogs(ctx, s)
		if err == nil && left > 0 {
			d.resets = nil
			err = d.reset(ctx, sc.Suite())
			d.resets = append(d.resets, "a dialog left open dismissed")
		}
		if err != nil {
			_ = d.Stop(true)
			return nil, fmt.Errorf("cannot start the %s app: a dialog an earlier scenario left open: %w", a.name, err)
		}
		// An open folding iPhone shows the app on its inner screen: WebDriverAgent films,
		// screenshots and measures the screen that shows. The steps work without it.
		if err := d.followHinge(ctx); err != nil {
			sc.Suite().Logger().Warn("the folding iPhone's videos, screenshots and size may be of its outer screen while it is open", "simulator", d.dev.name, "error", err)
		}
	}
	return d, nil
}

// dismissLeftDialogs dismisses the dialogs the system shows, one after
// another, and says how many there were.
func dismissLeftDialogs(ctx context.Context, s *appium.Session) (int, error) {
	n := 0
	for range 5 {
		text, err := s.AlertText(ctx)
		if noAlert(err) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		if err := s.DismissAlert(ctx); err != nil && !noAlert(err) {
			// A dialog without a button that declines.
			if err := s.AcceptAlert(ctx); err != nil && !noAlert(err) {
				return n, err
			}
		}
		n++
		// The dialog takes a moment to go, and another can follow it.
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
			t, err := s.AlertText(ctx)
			if noAlert(err) || (err == nil && t != text) {
				break
			}
			select {
			case <-ctx.Done():
				return n, ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
	return n, fmt.Errorf("dialogs keep showing")
}

func noAlert(err error) bool {
	var ae *appium.Error
	return errors.As(err, &ae) && ae.Code == "no such alert"
}

// wdaSession is what a session asks WebDriverAgent for, as Appium's XCUITest driver asks it
// for a simulator whose app it leaves to axx: no app launched or ended with the session, and
// every action waits for the app to be still (a tap on a dialog still coming in is lost
// otherwise, as the Save Password dialog after a sign-in). The software keyboard shows, as on
// a phone, rather than the Mac's keyboard standing in for it.
var wdaSession = map[string]any{
	"shouldWaitForQuiescence":                true,
	"eventloopIdleDelaySec":                  0,
	"maxTypingFrequency":                     60,
	"shouldUseSingletonTestManager":          true,
	"shouldTerminateApp":                     false,
	"forceAppLaunch":                         false,
	"useNativeCachingStrategy":               true,
	"forceSimulatorSoftwareKeyboardPresence": true,
}

// capabilities are what a session asks an Appium server of the project's own
// or a device farm's for: it installs the app afresh itself.
func (a *app) capabilities(bundleID string) map[string]any {
	caps := map[string]any{
		"platformName":             "iOS",
		"appium:automationName":    "XCUITest",
		"appium:noReset":           false,
		"appium:autoLaunch":        false,
		"appium:newCommandTimeout": 0, // the scenario holds the session
	}
	if a.path != "" {
		caps["appium:app"] = a.path
	}
	if bundleID != "" {
		caps["appium:bundleId"] = bundleID
	}
	for k, v := range a.caps {
		caps[k] = v
	}
	return caps
}

// running is an app running on a simulator for a scenario.
type running struct {
	scenario *core.Scenario
	app      *app
	pool     *pool
	dev      *device
	key      string
	bundleID string
	session  *appium.Session
	resets   []string
	// resetAt is when the scenario reset the simulator, and appDir the app's bundle (Courier.app):
	// what the simulator logged of the app since, a failure shows.
	resetAt    time.Time
	appDir     string
	bundlePath string // resolved test build, including its build configuration directory
	// stopTravel ends the route the phone is on (Travel), and waits for it to stop.
	stopTravel func()
	// screen is the screen WebDriverAgent was told to show (show), 0 for its main one; stopFollow
	// ends following a folding iPhone's hinge (followHinge).
	screenMu   sync.Mutex
	screen     int64
	screens    []wdaScreen // the phone's screens, as WebDriverAgent lists them (show)
	stopFollow func()
}

func (d *running) Session() *appium.Session { return d.session }

// Travel has the simulator report the phone moving along the route, as CoreLocation reports a
// person walking or driving: each run of legs at one speed is a simctl location scenario, which
// moves the phone and gives its speed and course, every second. The phone stays at the last point.
func (d *running) Travel(_ context.Context, r mobilecore.Route) (<-chan struct{}, error) {
	if d.stopTravel != nil {
		d.stopTravel() // a new route replaces the one before
	}
	ctx, cancel := context.WithCancel(context.Background())
	arrived, done := make(chan struct{}), make(chan struct{})
	udid, set := d.dev.udid, d.dev.set
	go func() {
		defer close(done)
		for _, run := range runs(r) {
			// A stop: the phone stands where it is.
			args := []string{"location", udid, "set", waypoint(run.Legs[0].From)}
			if run.Legs[0].Speed > 0 {
				args = []string{"location", udid, "start", "--speed=" + strconv.FormatFloat(run.Legs[0].Speed, 'f', 3, 64), "--interval=1", waypoint(run.Legs[0].From)}
				for _, l := range run.Legs {
					args = append(args, waypoint(l.To))
				}
			}
			if _, err := set.simctl(ctx, args...); err != nil {
				return
			}
			select {
			case <-time.After(run.Duration()):
			case <-ctx.Done():
				return
			}
		}
		last := r.Legs[len(r.Legs)-1].To
		_, _ = set.simctl(ctx, "location", udid, "set", waypoint(last))
		close(arrived)
	}()
	d.stopTravel = func() { cancel(); <-done; d.stopTravel = nil }
	return arrived, nil
}

// runs are a route's legs, the ones in a row at one speed together.
func runs(r mobilecore.Route) []mobilecore.Route {
	var out []mobilecore.Route
	for _, l := range r.Legs {
		if n := len(out); n > 0 && out[n-1].Legs[len(out[n-1].Legs)-1].Speed == l.Speed {
			out[n-1].Legs = append(out[n-1].Legs, l)
			continue
		}
		out = append(out, mobilecore.Route{Legs: []mobilecore.Leg{l}})
	}
	return out
}

func waypoint(p mobilecore.Point) string {
	return strconv.FormatFloat(p.Lat, 'f', -1, 64) + "," + strconv.FormatFloat(p.Lon, 'f', -1, 64)
}

// reset leaves the simulator as the scenario starts from: the app installed
// afresh (with it go its data and its notifications), its keychain and
// permissions reset, the permissions the registration grants granted, and
// the simulator's location set, or none.
func (d *running) reset(ctx context.Context, s *core.Suite) error {
	udid, set := d.dev.udid, d.dev.set
	d.resetAt = time.Now()
	path := ""
	if d.app.path != "" {
		var err error
		path, err = appBundle(s, d.app.path)
		if err != nil {
			return fmt.Errorf("the %s app: %w", d.app.name, err)
		}
		d.appDir = filepath.Base(path)
		d.bundlePath = path
		if d.bundleID == "" {
			if d.bundleID, err = bundleIDOf(ctx, path); err != nil {
				return fmt.Errorf("the %s app: %w", d.app.name, err)
			}
		}
	}
	_, _ = set.simctl(ctx, "terminate", udid, d.bundleID) // not running is fine
	if path != "" {
		if err := uninstall(ctx, set, udid, d.bundleID); err != nil {
			return err
		}
	}
	if _, err := set.simctl(ctx, "keychain", udid, "reset"); err != nil {
		return err
	}
	if _, err := set.simctl(ctx, "privacy", udid, "reset", "all", d.bundleID); err != nil {
		return err
	}
	if path != "" {
		if _, err := set.simctl(ctx, "install", udid, path); err != nil {
			return fmt.Errorf("cannot install the %s app: %w", d.app.name, err)
		}
		d.resets = append(d.resets, "app installed afresh")
	}
	d.resets = append(d.resets, "keychain reset", "permissions reset")
	// A grant made here does not end the app once a step has launched it. The simulator does
	// end an app that runs as what the app is allowed changes, but its privacy service (tccd)
	// ends the processes it finds then, each by its process id, before it answers the change,
	// and simctl returns after that answer: held for three seconds, tccd kept simctl waiting
	// for those three seconds. No process of the app runs now, and none launched later is
	// ended: on an iOS 27.2 simulator an app launched as simctl returned kept its process, 30
	// times of 30. Location is locationd's, which ends nothing.
	for _, service := range d.app.permissions {
		if _, err := set.simctl(ctx, "privacy", udid, "grant", service, d.bundleID); err != nil {
			return fmt.Errorf("cannot grant the %s app %s (xcrun simctl help privacy lists what a simulator grants): %w", d.app.name, service, err)
		}
	}
	if len(d.app.permissions) > 0 {
		d.resets = append(d.resets, "permissions: "+strings.Join(d.app.permissions, ", "))
	}
	if loc := d.app.location; loc != nil {
		lat, lon := strconv.FormatFloat(loc[0], 'f', -1, 64), strconv.FormatFloat(loc[1], 'f', -1, 64)
		if _, err := set.simctl(ctx, "location", udid, "set", lat+","+lon); err != nil {
			return err
		}
		d.resets = append(d.resets, "location "+lat+", "+lon)
	} else if _, err := set.simctl(ctx, "location", udid, "clear"); err != nil {
		return err
	}
	if len(d.app.photos) > 0 {
		if _, err := set.simctl(ctx, append([]string{"addmedia", udid}, d.app.photos...)...); err != nil {
			return fmt.Errorf("cannot put the %s app's photos in the simulator's library: %w", d.app.name, err)
		}
		// The library cannot be emptied: the next scenario gets another simulator.
		d.dev.media = true
		d.resets = append(d.resets, "photos: "+strings.Join(d.app.photos, ", "))
	}
	if err := d.putDocuments(ctx); err != nil {
		return err
	}
	if err := d.foldBack(ctx); err != nil {
		return err
	}
	d.resets = append(d.resets, "language "+d.app.locale, "time zone "+d.app.timezone)
	return nil
}

// uninstall removes the app from the simulator, if it has it.
func uninstall(ctx context.Context, set simSet, udid, bundleID string) error {
	if _, err := set.simctl(ctx, "get_app_container", udid, bundleID); err != nil {
		return nil //nolint:nilerr // the app has no container there: it is not installed
	}
	_, err := set.simctl(ctx, "uninstall", udid, bundleID)
	return err
}

// appBundle is the app a registration names: a simulator build (.app), or
// it zipped, unzipped once for the run.
func appBundle(s *core.Suite, path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		if !strings.HasSuffix(path, ".app") {
			return "", fmt.Errorf("%s is not an app: a simulator build is a folder named <name>.app", path)
		}
		return path, nil
	}
	if !strings.HasSuffix(strings.ToLower(path), ".zip") {
		return "", fmt.Errorf("%s is not an app: a simulator build is a folder named <name>.app, or it zipped", path)
	}
	return core.Cached(s, Name+"/unzipped/"+path, func() (string, error) {
		body, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		dir, err := os.MkdirTemp("", "axx-ios-app-")
		if err != nil {
			return "", err
		}
		s.OnClose(func(context.Context) error { return os.RemoveAll(dir) })
		if err := npm.Unzip(body, dir); err != nil {
			return "", fmt.Errorf("%s: %w", path, err)
		}
		apps, _ := filepath.Glob(filepath.Join(dir, "*.app"))
		if len(apps) != 1 {
			return "", fmt.Errorf("%s holds %d apps (<name>.app) at its top, not one", path, len(apps))
		}
		return apps[0], nil
	})
}

// bundleIDOf reads an app's bundle identifier from its Info.plist.
func bundleIDOf(ctx context.Context, app string) (string, error) {
	out, err := exec.CommandContext(ctx, "plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", filepath.Join(app, "Info.plist")).Output() //nolint:gosec // macOS's plutil
	if err != nil {
		return "", fmt.Errorf("cannot read the bundle identifier of %s: %w", app, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (d *running) Screen(ctx context.Context) (*mobilecore.Screen, error) {
	src, err := d.session.Source(ctx)
	if err != nil {
		// An app that is not running shows nothing: it quit, or a step closed it.
		if state, serr := d.state(ctx); serr == nil && state < runningSuspended {
			return &mobilecore.Screen{}, nil
		}
		return nil, fmt.Errorf("cannot read the %s app's screen: %w", d.app.name, err)
	}
	return parseSource(src)
}

// runningSuspended is the first state XCUITest reports of a running app:
// 1 is not running, 2 suspended, 3 in the background, 4 in the foreground.
const runningSuspended = 2

// runningForeground is the state XCUITest reports of the app in front.
const runningForeground = 4

func (d *running) state(ctx context.Context) (int, error) {
	var state int
	err := d.appCommand(ctx, "queryAppState", "state", map[string]any{"bundleId": d.bundleID}, &state)
	return state, err
}

// appCommand runs one of the app commands: WebDriverAgent's own (/wda/apps/<path>)
// on a simulator axx runs, Appium's mobile: command (command) on another
// server.
func (d *running) appCommand(ctx context.Context, command, path string, args map[string]any, out any) error {
	if d.dev == nil {
		return d.session.Mobile(ctx, command, args, out)
	}
	return d.session.Command(ctx, http.MethodPost, "/wda/apps/"+path, args, out)
}

// Launch brings the app to the front; one that is not running starts in the
// registration's language, region and time zone.
func (d *running) Launch(ctx context.Context) error {
	state, err := d.state(ctx)
	if err != nil {
		return err
	}
	if state >= runningSuspended {
		return d.appCommand(ctx, "activateApp", "activate", map[string]any{"bundleId": d.bundleID}, nil)
	}
	return d.start(ctx)
}

func (d *running) start(ctx context.Context) error {
	env := map[string]string{"TZ": d.app.timezone}
	if d.app.camera != nil {
		for k, v := range d.app.camera.env() {
			env[k] = v
		}
	}
	version := ""
	if d.dev != nil {
		version = d.dev.version
		if _, lib := springboardReport(d.dev.udid); lib != "" {
			// An app's explicit library list replaces launchd's default. Keep
			// simulator support alongside the app's own test libraries.
			(&Launch{Environment: env}).InsertLibrary(lib)
		}
	}
	if err := prepareLaunch(d.scenario, &Launch{
		App: d.app.name, BundleID: d.bundleID, BundlePath: d.bundlePath, SourcePath: d.app.path, Version: version,
		Simulator: d.dev != nil, Environment: env, Files: d.Files,
	}); err != nil {
		return err
	}
	args := map[string]any{
		"bundleId":    d.bundleID,
		"arguments":   d.app.launchArguments(),
		"environment": env,
	}
	err := d.appCommand(ctx, "launchApp", "launch", args, nil)
	// The app is installed afresh before each scenario, and SpringBoard learns of it a moment
	// after simctl does: a launch in between is refused as an app it does not know.
	for deadline := time.Now().Add(30 * time.Second); err != nil && strings.Contains(err.Error(), "is unknown to FrontBoard") && time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
		err = d.appCommand(ctx, "launchApp", "launch", args, nil)
	}
	if err == nil || !strings.Contains(err.Error(), "Timed out attempting to launch app") {
		return err
	}
	// XCTest gives up on a launch that takes long on a busy Mac, though the app may be up all the
	// same: one in front is launched; else it is launched once more.
	if state, serr := d.state(ctx); serr == nil && state == runningForeground {
		return nil
	}
	return d.appCommand(ctx, "launchApp", "launch", args, nil)
}

func (d *running) Restart(ctx context.Context) error {
	if err := d.appCommand(ctx, "terminateApp", "terminate", map[string]any{"bundleId": d.bundleID}, nil); err != nil {
		return err
	}
	return d.start(ctx)
}

// Background sends the app to the background, as the home gesture does.
func (d *running) Background(ctx context.Context) error {
	if d.dev == nil {
		return d.session.Mobile(ctx, "backgroundApp", map[string]any{"seconds": -1}, nil)
	}
	return d.session.ServerCommand(ctx, http.MethodPost, "/wda/homescreen", nil, nil)
}

// OpenLink opens a link in the app, which starts first when it is not
// running, so that it has the registration's language and time zone.
func (d *running) OpenLink(ctx context.Context, url string) error {
	state, err := d.state(ctx)
	if err != nil {
		return err
	}
	if state < runningSuspended {
		if err := d.start(ctx); err != nil {
			return err
		}
	}
	args := map[string]any{"url": url, "bundleId": d.bundleID}
	if d.dev == nil {
		return d.session.Mobile(ctx, "deepLink", args, nil)
	}
	// XCTest opens it in the app itself, as the app's own link: simctl openurl
	// hands it to the system, which may not pass it on (DTCD's permit links).
	return d.session.Command(ctx, http.MethodPost, "/url", args, nil)
}

// Swipe swipes across the screen, as a finger does. Down pulls, as a person pulls a list to
// refresh it: from high on the screen to low, held there a moment. XCUITest's own swipe down is a
// flick too short for that: it never refreshed a SwiftUI List, on an idle Mac or a busy one.
func (d *running) Swipe(ctx context.Context, direction string) error {
	if direction == "down" {
		w, err := d.session.Window(ctx)
		if err != nil {
			return err
		}
		x := w.Width / 2
		return d.session.DragAndHold(ctx, x, w.Height*0.3, x, w.Height*0.75, 500*time.Millisecond, 300*time.Millisecond)
	}
	args := map[string]any{"direction": direction}
	if d.dev == nil {
		return d.session.Mobile(ctx, "swipe", args, nil)
	}
	return d.session.Gesture(ctx, "/wda/swipe", "swipe", args)
}

// Scroll scrolls the first thing on the screen that scrolls up and down, and tells whether the
// screen changed.
func (d *running) Scroll(ctx context.Context, direction string) (bool, error) {
	before, err := d.session.Source(ctx)
	if err != nil {
		return false, err
	}
	s, err := parseSource(before)
	if err != nil {
		return false, err
	}
	// The scroll view the screen shows; else one on the screen that iOS 27 says is not visible
	// (a SwiftUI List's collection view). A row that scrolls sideways is neither: a drag up it
	// moves nothing, and one half as long as the row is tall is a tap on what is in it (a shop's
	// row of departments over its page, 28 points tall: the drag of 14 points opened a
	// department). So a row is never scrolled up or down (Screen.Row), and a screen whose only
	// scrolling view is a row has nothing to scroll.
	var views []*mobilecore.Node
	for _, n := range s.Nodes {
		if n.Scrolling && n.Displayed && !s.Row(n) {
			views = append(views, n)
		}
	}
	if len(views) == 0 {
		// One that has some of the screen: a SwiftUI List's collection view is the screen's
		// size until it has scrolled, and a point taller after (853 of 852), so one asked to
		// be on the screen all of it was no scroll view from the second page on, and a look
		// down a long list stopped a page in.
		for _, n := range s.Nodes {
			b := n.Bounds
			if n.Scrolling && !s.Row(n) && b.Width > 0 && b.Height > 0 && b.X < s.Size.X+s.Size.Width && b.Y < s.Size.Y+s.Size.Height && b.X+b.Width > s.Size.X && b.Y+b.Height > s.Size.Y {
				views = append(views, n)
			}
		}
	}
	if len(views) == 0 {
		return false, nil
	}
	// A page as wide for its height as a row (on a phone on its side) is no row: it comes after
	// the views that are not as wide, as Android asks them first.
	slices.SortStableFunc(views, func(a, b *mobilecore.Node) int {
		switch {
		case a.Sideways() == b.Sideways():
			return 0
		case a.Sideways():
			return 1
		}
		return -1
	})
	// A list that makes its rows as it scrolls has nothing for XCTest to scroll to, so a page of
	// it is swiped: a finger drags the view by half of what shows of it (the part the keyboard
	// leaves, when one is up: lower, it would type), at a walking pace and held a moment at the
	// end, so that the view does not coast past rows a step has yet to see. (WebDriverAgent's
	// own scroll took seven to eight seconds a page of a SwiftUI list, and now and then moved
	// nothing with more of the list to go; this takes a second or so.)
	if d.dev != nil {
		v := uncovered(views[0])
		if low := s.Size.Y + s.Size.Height; v.Y+v.Height > low {
			v.Height = low - v.Y
		}
		if v.Height > 0 && (direction == "up" || direction == "down") {
			x, from, to := v.X+v.Width/2, v.Y+v.Height*0.75, v.Y+v.Height*0.25 // down: the finger pushes the view up
			if direction == "up" {
				from, to = to, from
			}
			args := map[string]any{"fromX": x, "fromY": from, "toX": x, "toY": to, "pressDuration": 0.05, "velocity": 800, "holdDuration": 0.2}
			if err := d.session.Gesture(ctx, "/wda/pressAndDragWithVelocity", "dragFromToWithVelocity", args); err != nil {
				return false, err
			}
			after, err := d.Screen(ctx)
			if err != nil {
				return false, err
			}
			return placed(after) != placed(s), nil
		}
	}
	// A device another Appium server drives is scrolled with that server's commands. With the
	// keyboard up, the finger goes in the part of the view above it: the platform's own scroll
	// swipes low in the view, on the keys, and types.
	if v := uncovered(views[0]); d.dev == nil && v.Height > 0 && v.Height < views[0].Bounds.Height {
		x, top, bottom := v.X+v.Width/2, v.Y+v.Height*0.2, v.Y+v.Height*0.8
		from, to := bottom, top // down: the finger pushes the view up
		if direction == "up" {
			from, to = top, bottom
		}
		if err := d.session.Drag(ctx, x, from, x, to, 500*time.Millisecond); err != nil {
			return false, err
		}
		after, err := d.session.Source(ctx)
		return after != before, err
	}
	el, err := d.session.Find(ctx, views[0].Using, views[0].Value)
	if err != nil {
		return false, err
	}
	args := map[string]any{"elementId": el.ID, "direction": direction}
	if d.dev == nil {
		err = d.session.Mobile(ctx, "scroll", args, nil)
	} else {
		err = d.session.Gesture(ctx, "/wda/element/"+el.ID+"/scroll", "scroll", args)
	}
	if err != nil {
		return false, err
	}
	after, err := d.session.Source(ctx)
	return after != before, err
}

// placed is what a screen shows and where, in order: two screens with the same are where a
// scroll left them.
func placed(s *mobilecore.Screen) string {
	var b strings.Builder
	for _, n := range s.Visible() {
		fmt.Fprintf(&b, "%s@%.0f,%.0f\n", n.Name(), n.Bounds.X, n.Bounds.Y)
	}
	return b.String()
}

// ScrollRow scrolls a row that scrolls sideways by most of its width, and tells whether the
// screen changed: a finger drags along it, the other way.
func (d *running) ScrollRow(ctx context.Context, row *mobilecore.Node, direction string) (bool, error) {
	before, err := d.session.Source(ctx)
	if err != nil {
		return false, err
	}
	b := row.Bounds
	y, from, to := b.Y+b.Height/2, b.X+b.Width*0.85, b.X+b.Width*0.15
	if direction == "left" {
		from, to = to, from
	}
	if err := d.session.Drag(ctx, from, y, to, y, 500*time.Millisecond); err != nil {
		return false, err
	}
	after, err := d.session.Source(ctx)
	return after != before, err
}

// OpenNotifications opens Notification Center with a finger from the top
// edge; SpringBoard shows it, and activating the app closes it again.
func (d *running) OpenNotifications(ctx context.Context) (mobilecore.Notifications, error) {
	w, err := d.session.Window(ctx)
	if err != nil {
		return nil, err
	}
	if err := d.session.Settings(ctx, map[string]any{"defaultActiveApplication": springboard}); err != nil {
		return nil, err
	}
	// A banner iOS shows of a notification (the app's own, while it was in front) stays at the top
	// for a few seconds, where a finger pulling Notification Center down takes hold of it instead,
	// and a pull that comes as the app is still leaving the screen opens nothing. So Notification
	// Center is pulled down once no banner shows, and again, as a person does, until it shows. A
	// banner can come in as the finger pulls (on GitHub's runner, seconds after the app posted its
	// notification): the pull then opens nothing, and the banner is waited out before the next.
	for pull := 0; ; pull++ {
		open, err := d.bannersGone(ctx)
		if err != nil {
			return nil, err
		}
		if open {
			return notificationCenter{d}, nil
		}
		if err := d.session.Drag(ctx, w.Width*0.2, 0, w.Width*0.2, w.Height*0.7, 400*time.Millisecond); err != nil {
			return nil, fmt.Errorf("cannot open Notification Center: %w", err)
		}
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			if d.notificationCenterShows(ctx) {
				return notificationCenter{d}, nil
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
		if pull == 2 {
			return nil, errors.New("the notifications did not open: Notification Center was pulled down from the top of the screen three times")
		}
	}
}

// notificationRows finds Notification Center's rows, each of a notification (or the stack of an
// app's), labeled with all its texts. A banner shows a notification as a row does, but is in no
// row: so a banner is never taken for Notification Center, nor for one of its notifications.
const notificationRows = "name == 'ListCell'"

// notificationCenterShows reports whether Notification Center shows: its date, or its rows.
func (d *running) notificationCenterShows(ctx context.Context) bool {
	els, err := d.session.FindAll(ctx, d.predicate(), "name == 'lockscreen-date-view' OR "+notificationRows)
	return err == nil && len(els) > 0
}

// bannersGone waits, up to 12 seconds, until no banner shows, and reports whether Notification
// Center shows (a pull may have opened it after all): while it is shut, a notification that shows
// is a banner.
func (d *running) bannersGone(ctx context.Context) (bool, error) {
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); {
		if d.notificationCenterShows(ctx) {
			return true, nil
		}
		banners, err := d.session.FindAll(ctx, d.predicate(), "name == 'NotificationShortLookView'")
		if err != nil || len(banners) == 0 {
			return false, nil //nolint:nilerr // no banner found: none to wait for
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return false, nil
}

// notificationCenter looks for notifications by asking for them, not by
// reading SpringBoard's whole screen: that takes a minute on a busy machine.
type notificationCenter struct{ d *running }

func (n notificationCenter) Shows(ctx context.Context, text string) (bool, error) {
	q := predicateString(text)
	els, err := n.d.session.FindAll(ctx, n.d.predicate(), "label CONTAINS[c] "+q+" OR value CONTAINS[c] "+q)
	if appium.IsNoSuchElement(err) || err == nil && len(els) == 0 {
		return false, n.unfold(ctx)
	}
	return len(els) > 0, err
}

// unfold shows the notifications iOS folded away: those already seen (as a banner, say) wait
// behind a "1 Notification" pill at the bottom of Notification Center, which a person taps.
func (n notificationCenter) unfold(ctx context.Context) error {
	pills, err := n.d.session.FindAll(ctx, n.d.predicate(), "type == 'XCUIElementTypeButton' AND label MATCHES '^[0-9]+ Notifications?$'")
	if err != nil || len(pills) == 0 {
		return nil //nolint:nilerr // nothing folded: nothing to unfold
	}
	return pills[0].Click(ctx)
}

// Texts are the notifications' texts: SpringBoard labels each with all of
// them, like "PARCELS COURIER, now, PX-MOB-9401 delivered, Signed by ...".
func (n notificationCenter) Texts(ctx context.Context) []string {
	els, err := n.d.session.FindAll(ctx, n.d.predicate(), "name == 'NotificationShortLookView'")
	if err != nil {
		return nil
	}
	var out []string
	for _, el := range els {
		if label, err := el.Attribute(ctx, "label"); err == nil && label != "" {
			out = append(out, label)
		}
	}
	return out
}

// NotificationLog is what the simulator logged of the app's notifications since the scenario
// reset it: the app's own lines (by its bundle identifier, as apps name their log) and its
// background tasks', and what iOS's notification service did with its requests. The last 40.
func (n notificationCenter) NotificationLog(ctx context.Context) string {
	d := n.d
	if d.dev == nil || d.resetAt.IsZero() {
		return ""
	}
	app := fmt.Sprintf("subsystem == %q", d.bundleID)
	if d.appDir != "" {
		app = fmt.Sprintf(`processImagePath CONTAINS %q AND (subsystem == %q OR subsystem BEGINSWITH "com.apple.BackgroundTasks" OR subsystem == "com.apple.UserNotifications")`, "/"+d.appDir+"/", d.bundleID)
	}
	// What became of the app's notification requests is in the daemon that takes them and in
	// SpringBoard, which runs them through its pipeline to Notification Center (iOS 27 runs it
	// there): their UserNotifications lines that name the app.
	predicate := fmt.Sprintf(`(%s) OR ((process == "usernotificationsd" OR process == "SpringBoard") AND `+
		`(subsystem BEGINSWITH "com.apple.UserNotifications" OR subsystem BEGINSWITH "com.apple.usernotificationsd") AND composedMessage CONTAINS %q)`, app, d.bundleID)
	out, err := d.dev.set.simctl(ctx, "spawn", d.dev.udid, "log", "show", "--start", d.resetAt.Format("2006-01-02 15:04:05"), "--style", "compact", "--predicate", predicate)
	if err != nil {
		return ""
	}
	return lastLines(out, 400, 300)
}

// NotificationSystem is what the simulator's notification system was doing in the last minute and
// a half, and where SpringBoard's threads are now: it runs a notification through its pipeline to
// Notification Center (iOS 27), so a notification posted but never shown, or shown late, stopped
// there. Its notifications' log, not only the lines that name the app, with every error and fault
// SpringBoard logged; and a sample of its threads (the Mac's sample(1), which reads a simulator's
// processes as its own). SpringBoard's other lines are left out: its updates of every process's
// state, the lock screen's posters and XCTest's own requests filled the last 4000 lines with 30
// seconds, on a busy Mac, which left out where a notification's pipeline had stalled.
func (n notificationCenter) NotificationSystem(ctx context.Context) string {
	d := n.d
	if d.dev == nil {
		return ""
	}
	var b strings.Builder
	out, err := d.dev.set.simctl(ctx, "spawn", d.dev.udid, "log", "show", "--last", "90s", "--style", "compact",
		"--predicate", notificationSystemLog)
	if err == nil {
		fmt.Fprintf(&b, "--- SpringBoard's and usernotificationsd's log of notifications, and their errors, the last 90 seconds:\n%s\n", lastLines(out, 4000, 400))
	}
	services, err := d.dev.set.simctl(ctx, "spawn", d.dev.udid, "launchctl", "list")
	if err != nil {
		return b.String()
	}
	for _, l := range strings.Split(services, "\n") {
		f := strings.Fields(l)
		if len(f) == 3 && f[2] == "com.apple.SpringBoard" {
			if _, err := strconv.Atoi(f[0]); err != nil {
				break
			}
			file := filepath.Join(os.TempDir(), "axx-springboard-"+f[0]+".sample.txt")
			defer os.Remove(file)
			cmd := exec.CommandContext(ctx, "sample", f[0], "2", "-file", file) //nolint:gosec // the Mac's sampler, on the simulator's SpringBoard
			if out, err := cmd.CombinedOutput(); err != nil {
				fmt.Fprintf(&b, "--- SpringBoard's threads: cannot sample them: %v: %s\n", err, out)
			} else if sample, err := os.ReadFile(file); err == nil {
				fmt.Fprintf(&b, "--- SpringBoard's threads (pid %s):\n%s\n", f[0], sample)
			}
			break
		}
	}
	return b.String()
}

// notificationSystemLog is the simulator's log of its notification system: the notification
// subsystems' lines in SpringBoard and usernotificationsd, and their errors and faults.
const notificationSystemLog = `(process == "SpringBoard" OR process == "usernotificationsd") AND ` +
	`(subsystem BEGINSWITH "com.apple.UserNotifications" OR subsystem BEGINSWITH "com.apple.usernotificationsd" OR ` +
	`subsystem BEGINSWITH "com.apple.BulletinBoard" OR subsystem BEGINSWITH "com.apple.donotdisturb" OR messageType IN {16, 17})`

// AppLog is what the simulator logged of the app since the scenario reset it: its own process's
// lines, and the system's UserNotifications and BackgroundTasks lines that name it.
func (d *running) AppLog(ctx context.Context) string {
	if d.dev == nil || d.resetAt.IsZero() || d.appDir == "" {
		return ""
	}
	predicate := fmt.Sprintf(`processImagePath CONTAINS %q OR ((process == "usernotificationsd" OR process == "SpringBoard" OR process == "dasd") AND composedMessage CONTAINS %q)`,
		"/"+d.appDir+"/", d.bundleID)
	out, err := d.dev.set.simctl(ctx, "spawn", d.dev.udid, "log", "show", "--start", d.resetAt.Format("2006-01-02 15:04:05"), "--style", "compact", "--predicate", predicate)
	if err != nil {
		return ""
	}
	return lastLines(out, 3000, 500)
}

// lastLines are a log's last lines (its header and blank lines left out), each cut to width.
func lastLines(log string, n, width int) string {
	var lines []string
	for _, l := range strings.Split(log, "\n") {
		if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "Timestamp ") || strings.HasPrefix(l, "Filtering the log data") || strings.HasPrefix(l, "getpwuid_r") {
			continue
		}
		if len(l) > width {
			l = strings.ToValidUTF8(l[:width], "") + "…"
		}
		lines = append(lines, l)
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// find is the row of the notification that shows a text in Notification Center, where it rests:
// it is taken once it stands still, as Notification Center slides in. A banner iOS shows of the
// notification is in no row, so it is never held or tapped in the row's place: on GitHub's
// runner, a banner that came in as Notification Center was pulled down was held as it went, and
// iOS opened the app for it. One already seen (as a banner) waits below the screen, where a
// person swipes up to bring it into view.
func (n notificationCenter) find(ctx context.Context, text string) (*appium.Element, appium.Rect, error) {
	q := predicateString(text)
	w, err := n.d.session.Window(ctx)
	if err != nil {
		return nil, appium.Rect{}, err
	}
	var last appium.Rect
	swipes, missing, moving := 0, 0, 0
	for {
		els, err := n.d.session.FindAll(ctx, n.d.predicate(), notificationRows+" AND (label CONTAINS[c] "+q+" OR value CONTAINS[c] "+q+")")
		if err != nil {
			return nil, appium.Rect{}, err
		}
		var el *appium.Element
		var at appium.Rect
		for _, e := range els {
			if r, err := e.Rect(ctx); err == nil {
				el, at = e, r
				break
			}
		}
		switch {
		case el == nil && missing == 10:
			return nil, appium.Rect{}, fmt.Errorf("no notification shows %q", text)
		case el == nil:
			// Notification Center shows its date as it opens, before its rows.
			missing++
		case at.Y >= w.Height && swipes < 2:
			swipes++
			if err := n.d.session.Drag(ctx, w.Width/2, w.Height*0.6, w.Width/2, w.Height*0.25, 300*time.Millisecond); err != nil {
				return nil, appium.Rect{}, fmt.Errorf("cannot bring the notifications below the screen into view: %w", err)
			}
			last = appium.Rect{}
			continue
		case at == last || moving == 10:
			return el, at, nil
		default:
			last = at
			moving++
		}
		select {
		case <-ctx.Done():
			return nil, appium.Rect{}, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// Open taps the notification, as a person opens it, until SpringBoard opens the app where the
// notification leads. iOS answers a tap in one of three ways: it opens the app; on a phone
// without Face ID unlock, as a simulator is, it slides the notification aside to show an Open
// button on its row, which a person then taps; or, when the notification tops a stack of the
// app's notifications, it spreads the stack out, and a person taps the notification again.
func (n notificationCenter) Open(ctx context.Context, text string) error {
	q := predicateString(text)
	for tap := 0; tap < 3; tap++ {
		_, at, err := n.find(ctx, text)
		if err != nil {
			return err
		}
		// The notification's own button, on its row (a banner has one too), tapped as XCTest taps
		// a control: a finger's tap Notification Center can take for the start of a slide.
		buttons, err := n.d.session.FindAll(ctx, n.d.predicate(), "type == 'XCUIElementTypeButton' AND (name == 'ListCell' OR name BEGINSWITH 'ShortLook.Platter') AND label CONTAINS[c] "+q)
		if err != nil {
			return err
		}
		var button *appium.Element
		for _, b := range buttons {
			if r, err := b.Rect(ctx); err == nil && r.Y < at.Y+at.Height && r.Y+r.Height > at.Y {
				button = b
				break
			}
		}
		if button == nil {
			return fmt.Errorf("the notification %q has no button to open it", text)
		}
		if err := button.Click(ctx); err != nil {
			return err
		}
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
			if n.appInFront(ctx) {
				return nil
			}
			if open, ok := n.openButton(ctx, at); ok {
				// A finger's tap where it shows: XCTest's tap of the button loses it as iOS
				// slides the row.
				x, y := open.X+open.Width/2, open.Y+open.Height/2
				if err := n.d.session.Drag(ctx, x, y, x, y, 0); err != nil {
					return err
				}
				deadline = time.Now().Add(5 * time.Second)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}
	return fmt.Errorf("the notification %q did not open the app: it was tapped three times", text)
}

// appInFront reports whether SpringBoard has brought the app to the front.
func (n notificationCenter) appInFront(ctx context.Context) bool {
	state, err := n.d.state(ctx)
	return err == nil && state == runningForeground
}

// openButton is where the Open button iOS shows beside a notification it slid aside is, on the
// notification's row; false while there is none.
func (n notificationCenter) openButton(ctx context.Context, row appium.Rect) (appium.Rect, bool) {
	buttons, err := n.d.session.FindAll(ctx, n.d.predicate(), "type == 'XCUIElementTypeButton' AND name == 'swipe-action-button-identifier'")
	if err != nil {
		return appium.Rect{}, false
	}
	for _, b := range buttons {
		if r, err := b.Rect(ctx); err == nil && r.Y < row.Y+row.Height && r.Y+r.Height > row.Y {
			return r, true
		}
	}
	return appium.Rect{}, false
}

// Act holds the notification, as a person does to see its actions, and taps the one of that
// name in the menu iOS shows. A hold that shows no menu (Notification Center still sliding in) is
// held again, once, as a person does. iOS shows the menu in Notification Center only on a phone
// with a proximity sensor: axx's library gives the simulator's SpringBoard one (springboard.go).
func (n notificationCenter) Act(ctx context.Context, text, action string) error {
	q := predicateString(action)
	for hold := 0; ; hold++ {
		el, _, err := n.find(ctx, text)
		if err != nil {
			return err
		}
		if err := el.TouchAndHold(ctx, 1500*time.Millisecond); err != nil {
			return fmt.Errorf("cannot hold the notification: %w", err)
		}
		for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
			buttons, err := n.d.session.FindAll(ctx, n.d.predicate(), "type == 'XCUIElementTypeButton' AND label ==[c] "+q)
			if err == nil && len(buttons) > 0 {
				return buttons[0].Click(ctx)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
		if hold == 1 {
			break
		}
	}
	var names []string
	all, _ := n.d.session.FindAll(ctx, n.d.predicate(), "type == 'XCUIElementTypeButton'")
	for _, b := range all {
		if label, err := b.Attribute(ctx, "label"); err == nil && label != "" {
			names = append(names, label)
		}
	}
	err := fmt.Errorf("the notification's menu has no action %q: %s", action, strings.Join(names, ", "))
	switch status := springboardStatus(n.d.dev.udid); status {
	case "ok":
		return err
	case "":
		status = "it runs without axx's library"
		fallthrough
	default:
		return fmt.Errorf("%w (iOS shows a notification's actions in Notification Center only on a phone with a proximity sensor, which axx gives the simulator's SpringBoard: %s)", err, status)
	}
}

// Close brings the app back. activateApp returns as Notification Center starts
// to slide away, and a tap before it has gone lands on it, not on the app: so
// it waits, up to five seconds, for SpringBoard to stop showing notifications.
func (n notificationCenter) Close(ctx context.Context) error {
	if err := n.d.appCommand(ctx, "activateApp", "activate", map[string]any{"bundleId": n.d.bundleID}, nil); err != nil {
		return err
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		els, err := n.d.session.FindAll(ctx, n.d.predicate(), "name == 'NotificationShortLookView'")
		if err != nil || len(els) == 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return n.d.session.Settings(ctx, map[string]any{"defaultActiveApplication": n.d.bundleID})
}

// predicate is the locator strategy of an NSPredicate: WebDriverAgent's name for it, or Appium's
// on an Appium server.
func (d *running) predicate() string {
	if d.dev == nil {
		return "-ios predicate string"
	}
	return "predicate string"
}

// predicateString is a text as a string of an NSPredicate.
func predicateString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// springboard is iOS's home screen app, which shows notifications.
const springboard = "com.apple.springboard"

// SystemBars is the status bar, with its clock, in the screenshot's pixels.
// ScrollToShow has the node's scroll view show the node. The view is asked to scroll to it
// first: XCTest's own scroll to an element, which moves the view at once, with no finger on the
// glass (a web page's control a screen and a half away shows in a twentieth of a second). It
// does not work everywhere (it refuses now and then, and a SwiftUI scroll view of plain text has
// nothing for it to work through), so what it leaves is done by swiping: steady drags (no
// flick), each as far as the node still is from the view's middle, at most most of the view's
// height, watching where the node is.
func (d *running) ScrollToShow(ctx context.Context, n *mobilecore.Node, _ string) (bool, error) {
	if n == nil {
		return false, nil
	}
	view := n.Parent
	for view != nil && !view.Scrolling {
		view = view.Parent
	}
	if view == nil || n.Using == "" || view.Bounds.Height <= 0 {
		return false, nil
	}
	el, err := d.session.Find(ctx, n.Using, n.Value)
	if err != nil {
		return false, err
	}
	v := uncovered(view)
	x, middle, reach := v.X+v.Width/2, v.Y+v.Height/2, v.Height*0.6
	// Asked first. Whether it showed the node is read below, as after a drag: a node it left out
	// of view, or under the keyboard, is brought the rest of the way by swiping.
	d.scrollTo(ctx, el)
	if err := d.scrub(ctx, el, view, v); err != nil {
		return false, err
	}
	last := math.NaN()
	for range 200 {
		r, err := el.Rect(ctx)
		if err != nil {
			return false, err
		}
		if r.Y >= v.Y && r.Y+r.Height <= v.Y+v.Height {
			return true, nil
		}
		if r.Y == last { // the view does not move: at its end, or it does not scroll so
			return false, nil
		}
		last = r.Y
		far := math.Max(-reach, math.Min(reach, r.Y+r.Height/2-middle))
		from := middle + far/2
		if err := d.session.Drag(ctx, x, from, x, from-far, 500*time.Millisecond); err != nil {
			return false, err
		}
	}
	return false, nil
}

// scrollTo asks XCTest to scroll to an element, as it does itself before it taps one out of
// view. An element it cannot scroll to is left where it is.
func (d *running) scrollTo(ctx context.Context, el *appium.Element) {
	if d.dev == nil {
		_ = d.session.Mobile(ctx, "scrollToElement", map[string]any{"elementId": el.ID}, nil)
		return
	}
	_ = d.session.Command(ctx, http.MethodPost, "/wda/element/"+el.ID+"/scrollTo", map[string]any{}, nil)
}

// uncovered is the part of a scroll view the keyboard leaves showing: a finger that lands on the
// keyboard types, and a control under it does not show.
func uncovered(view *mobilecore.Node) mobilecore.Rect {
	v := view.Bounds
	root := view
	for root.Parent != nil {
		root = root.Parent
	}
	if k := keyboardOf(root); k != nil && k.Bounds.Height > 0 && k.Bounds.Y > v.Y && k.Bounds.Y < v.Y+v.Height {
		v.Height = k.Bounds.Y - v.Y
	}
	return v
}

// keyboardOf is the keyboard on the screen n is the top of, or nil.
func keyboardOf(n *mobilecore.Node) *mobilecore.Node {
	if n.Class == "XCUIElementTypeKeyboard" {
		return n
	}
	for _, c := range n.Children {
		if k := keyboardOf(c); k != nil {
			return k
		}
	}
	return nil
}

// pagesRE reads a scroll bar's label, like "Vertical scroll bar, 25 pages".
var pagesRE = regexp.MustCompile(`^Vertical scroll bar, (\d+) pages?$`)

// scrub takes a long scroll view to the control in one move, when it is more than a screen and
// a half away: as a person does in a long text, it grabs the scroll bar (shown by a nudge of the
// text: it shows only while the view moves) and drags it to where the control is. The drags after
// it take the view the last stretch. A view with no scroll bar, or a short one, is left as it is.
// v is the part of the view the keyboard leaves showing, where the nudge goes.
func (d *running) scrub(ctx context.Context, el *appium.Element, view *mobilecore.Node, v mobilecore.Rect) error {
	var bar *mobilecore.Node
	pages := 0.0
	for _, c := range view.Children {
		if m := pagesRE.FindStringSubmatch(c.Label); m != nil {
			bar = c
			pages, _ = strconv.ParseFloat(m[1], 64)
			break
		}
	}
	if bar == nil || pages < 3 || bar.Bounds.Height <= 0 {
		return nil
	}
	r, err := el.Rect(ctx)
	if err != nil {
		return err
	}
	t := bar.Bounds
	off := r.Y + r.Height/2 - (v.Y + v.Height/2)
	if math.Abs(off) < 1.5*v.Height {
		return nil
	}
	// Where the view is, and where the control is, as shares of how far it scrolls.
	at, _ := strconv.ParseFloat(strings.TrimSuffix(bar.Text, "%"), 64)
	from := at / 100
	to := math.Max(0, math.Min(1, from+off/((pages-1)*v.Height)))
	thumb := math.Max(t.Height/pages, 24)
	y := func(share float64) float64 { return t.Y + share*(t.Height-thumb) + thumb/2 }
	gx := t.X + t.Width*0.85 // the bar, drawn at the view's edge
	nudge := 40.0
	if to < from {
		nudge = -nudge
	}
	if err := d.pressDrag(ctx, v.X+v.Width/2, v.Y+v.Height/2+nudge/2, v.X+v.Width/2, v.Y+v.Height/2-nudge/2, 0.05); err != nil {
		return err
	}
	return d.pressDrag(ctx, gx, y(from), gx, y(to), 0.6)
}

// pressDrag presses a point for hold seconds and drags it to another, with WebDriverAgent's own
// gesture, which goes on at once: the W3C actions wait two seconds for the view to settle, by when
// the scroll bar has faded and a finger on it drags the text instead.
func (d *running) pressDrag(ctx context.Context, fromX, fromY, toX, toY, hold float64) error {
	args := map[string]any{"fromX": fromX, "fromY": fromY, "toX": toX, "toY": toY, "duration": hold}
	if d.dev == nil {
		return d.session.Mobile(ctx, "dragFromToForDuration", args, nil)
	}
	return d.session.Gesture(ctx, "/wda/dragfromtoforduration", "dragFromToForDuration", args)
}

// HideKeyboard closes the keyboard when it shows: an iPhone's keyboard has no key that only
// hides it, so it presses return (or done), as a person does to end the editing; never go, send
// or search, which would act.
func (d *running) HideKeyboard(ctx context.Context) (bool, error) {
	shown, err := d.keyboardShown(ctx)
	if err != nil || !shown {
		return false, err
	}
	// A bar over the keyboard with a Done button (a web form's, with its arrows; a number pad's,
	// which has no key that closes it) closes the keyboard and does nothing else: it is tapped
	// in place of a key, since return sends a web form.
	if closed, err := d.closeWithBar(ctx, false); err != nil || closed {
		return closed, err
	}
	keys := []string{"return", "Return", "done", "Done"}
	// WebDriverAgent taps one of these keys and gives the keyboard three seconds to go. When the
	// keyboard is still there, it says it knows no way to close it: the keyboard may be still
	// going, or still coming in, with no keys to tap yet. On a busy machine (a small CI runner) it
	// takes longer either way: it is given time to go, and closed again once it can be.
	for deadline := time.Now().Add(15 * time.Second); ; {
		if d.dev == nil {
			err = d.session.Mobile(ctx, "hideKeyboard", map[string]any{"keys": keys}, nil)
		} else {
			err = d.session.Command(ctx, http.MethodPost, "/wda/keyboard/dismiss", map[string]any{"keyNames": keys}, nil)
		}
		var ae *appium.Error
		if err == nil || !errors.As(err, &ae) || !strings.Contains(ae.Message, "Did not know how to dismiss the keyboard") {
			break
		}
		// No key closes this keyboard (a number pad): the last button of the bar over it does,
		// whatever the bar calls it.
		if closed, berr := d.closeWithBar(ctx, true); berr != nil || closed {
			return closed, berr
		}
		if !time.Now().Before(deadline) {
			break
		}
		gone, gerr := d.keyboardGone(ctx, 2*time.Second)
		if gerr != nil {
			return false, gerr
		}
		if gone {
			return true, nil
		}
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// closeWithBar taps the button that closes the keyboard in the bar over it, and reports whether
// the keyboard went: the bar's Done, or, when any is true, the bar's last button.
func (d *running) closeWithBar(ctx context.Context, any bool) (bool, error) {
	src, err := d.session.Source(ctx)
	if err != nil {
		return false, err
	}
	s, err := parseSource(src)
	if err != nil || len(s.Nodes) == 0 {
		return false, err
	}
	done := barDone(s, any)
	if done == nil {
		return false, nil
	}
	x, y := done.Bounds.Center()
	if err := d.session.Drag(ctx, x, y, x, y, 0); err != nil {
		return false, err
	}
	return d.keyboardGone(ctx, 3*time.Second)
}

// barDone is the button that closes the keyboard in the bar over it: the one named Done, or,
// when any is true, the bar's last button (a bar in another language). The bar is a toolbar
// that sits on the keyboard's top edge; nil when the keyboard has none.
func barDone(s *mobilecore.Screen, any bool) *mobilecore.Node {
	var keyboard *mobilecore.Node
	for _, n := range s.Nodes {
		if n.Class == "XCUIElementTypeKeyboard" && n.Bounds.Height > 0 {
			keyboard = n
		}
	}
	if keyboard == nil {
		return nil
	}
	for _, bar := range s.Nodes {
		// On the keyboard's top edge: its bottom within a row's height of the keyboard's top.
		if gap := keyboard.Bounds.Y - (bar.Bounds.Y + bar.Bounds.Height); bar.Class != "XCUIElementTypeToolbar" || gap < -8 || gap > 60 {
			continue
		}
		// Its buttons are some views deep in it.
		var done, last *mobilecore.Node
		var walk func(n *mobilecore.Node)
		walk = func(n *mobilecore.Node) {
			for _, b := range n.Children {
				walk(b)
				if b.Class != "XCUIElementTypeButton" || b.Bounds.Width <= 0 {
					continue
				}
				if done == nil && strings.EqualFold(b.Name(), "done") {
					done = b
				}
				if last == nil || b.Bounds.X > last.Bounds.X {
					last = b
				}
			}
		}
		walk(bar)
		if done != nil {
			return done
		}
		if any && last != nil {
			return last
		}
	}
	return nil
}

// keyboardGone waits, up to within, for the keyboard to go, and reports whether it did.
func (d *running) keyboardGone(ctx context.Context, within time.Duration) (bool, error) {
	for deadline := time.Now().Add(within); ; {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if shown, err := d.keyboardShown(ctx); err == nil && !shown {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
	}
}

// keyboardShown is whether the keyboard shows: the screen has it.
func (d *running) keyboardShown(ctx context.Context) (bool, error) {
	if d.dev == nil {
		return d.session.KeyboardShown(ctx)
	}
	_, err := d.session.Find(ctx, "class name", "XCUIElementTypeKeyboard")
	if appium.IsNoSuchElement(err) {
		return false, nil
	}
	return err == nil, err
}

// integratedScreen is a screen of a simulator's own in what simctl io enumerate prints: its
// size in pixels. A folding iPhone has two, its outer one and its inner one.
var integratedScreen = regexp.MustCompile(`Screen Type: Integrated\s+Pixel Size: \{(\d+), (\d+)\}`)

// ownScreens are the areas, in pixels, of the screens a simulator's device has of its own, the
// smallest first.
func ownScreens(enumerated string) []int {
	var areas []int
	for _, m := range integratedScreen.FindAllStringSubmatch(enumerated, -1) {
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		areas = append(areas, w*h)
	}
	slices.Sort(areas)
	return areas
}

// Kind is what the device is, as it says: a folding phone where its simulator has two screens of
// its own (an outer one and an inner one, hinge.go), and otherwise a tablet where its
// interface is an iPad's (UIKit's idiom, which WebDriverAgent reports, a farm's device's too), a
// phone where it is an iPhone's.
func (d *running) Kind(ctx context.Context) (string, error) {
	if d.dev != nil {
		folds, err := d.dev.folds(ctx)
		if err != nil {
			return "", err
		}
		if folds {
			return mobilecore.KindFoldable, nil
		}
	}
	// UIUserInterfaceIdiomPad, of UIKit's idioms.
	const pad = 1
	var info struct {
		Idiom *int `json:"userInterfaceIdiom"`
	}
	var err error
	if d.dev == nil {
		err = d.session.Mobile(ctx, "deviceInfo", nil, &info)
	} else {
		err = d.session.Command(ctx, http.MethodGet, "/wda/device/info", nil, &info)
	}
	switch {
	case err != nil:
		return "", fmt.Errorf("cannot ask the %s app's device what it is: %w", d.app.name, err)
	case info.Idiom == nil:
		return "", fmt.Errorf("the %s app's device does not say what it is: its driver gives no interface idiom", d.app.name)
	case *info.Idiom == pad:
		return mobilecore.KindTablet, nil
	}
	return mobilecore.KindPhone, nil
}

// ScreenSize is how large the device's screen is as it shows now, in metres: its size in
// points, as WebDriverAgent says it with its scale, over the pixels an inch of it has, as Xcode
// has them for the simulator's device type (screenPitch). A farm's device, of which axx knows
// no device type, does not say.
func (d *running) ScreenSize(ctx context.Context) ([2]float64, error) {
	if d.dev == nil {
		return [2]float64{}, errors.New("a farm's device does not say how large its screen is")
	}
	pitch, err := screenPitch(ctx, d.dev)
	if err != nil {
		return [2]float64{}, err
	}
	var info struct {
		ScreenSize struct{ Width, Height float64 } `json:"screenSize"`
		Scale      float64                         `json:"scale"`
	}
	if err := d.session.Command(ctx, http.MethodGet, "/wda/screen", nil, &info); err != nil {
		return [2]float64{}, err
	}
	if info.Scale == 0 {
		info.Scale = 1
	}
	const inch = 0.0254
	return [2]float64{info.ScreenSize.Width * info.Scale / pitch * inch, info.ScreenSize.Height * info.Scale / pitch * inch}, nil
}

// capabilitiesRead are each simulator's device type's capabilities, as JSON, by its UDID, read
// once.
var capabilitiesRead sync.Map

// screenPitch is how many pixels an inch of a simulator's screen has, as Xcode has it for its
// device type (capabilities.plist's main-screen-pitch: 460 for an iPhone 16 and an iPhone Duo's
// two screens, 264 for an iPad (A16), 326 for an iPad mini (A20 Pro)).
func screenPitch(ctx context.Context, dev *device) (float64, error) {
	caps, plist, err := capabilities(ctx, dev)
	if err != nil {
		return 0, err
	}
	pitch, err := pitchOf(caps)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", plist, err)
	}
	return pitch, nil
}

// capabilities is what Xcode has of a simulator's device type (its capabilities.plist, as
// JSON), and where it has it.
func capabilities(ctx context.Context, dev *device) ([]byte, string, error) {
	type read struct {
		caps  []byte
		plist string
	}
	if r, ok := capabilitiesRead.Load(dev.udid); ok {
		return r.(read).caps, r.(read).plist, nil
	}
	sims, err := simulators(ctx, dev.set)
	if err != nil {
		return nil, "", err
	}
	typeID := ""
	for _, s := range sims {
		if s.UDID == dev.udid {
			typeID = s.DeviceType
		}
	}
	types, err := deviceTypes(ctx)
	if err != nil {
		return nil, "", err
	}
	folder := ""
	for _, t := range types {
		if t.Identifier == typeID {
			folder = t.BundlePath
		}
	}
	if folder == "" {
		return nil, "", fmt.Errorf("the simulator %s is of no device type Xcode has (%q)", dev.name, typeID)
	}
	plist := filepath.Join(folder, "Contents", "Resources", "capabilities.plist")
	out, err := exec.CommandContext(ctx, "plutil", "-convert", "json", "-o", "-", plist).Output() //nolint:gosec // Xcode's own file
	if err != nil {
		return nil, "", fmt.Errorf("cannot read %s: %w", plist, err)
	}
	capabilitiesRead.Store(dev.udid, read{out, plist})
	return out, plist, nil
}

// ScreenCorners is how round the corners of the screen that shows are, as Xcode has them for the
// simulator's device type (capabilities.plist's displays, in points), their radii in metres: its
// upper left, upper right, lower right and lower left, as the device stands upright. An iPhone
// Duo's outer screen is round at its free side (59 points) and nearly square at its spine (8),
// its inner one round all round (55). A farm's device does not say.
func (d *running) ScreenCorners(ctx context.Context) ([4]float64, error) {
	if d.dev == nil {
		return [4]float64{}, errors.New("a farm's device does not say how round its screen's corners are")
	}
	caps, plist, err := capabilities(ctx, d.dev)
	if err != nil {
		return [4]float64{}, err
	}
	d.screenMu.Lock()
	shown := d.screen
	d.screenMu.Unlock()
	corners, err := cornersOf(caps, shown)
	if err != nil {
		return [4]float64{}, fmt.Errorf("%s: %w", plist, err)
	}
	return corners, nil
}

// cornersOf is how round the corners of a screen are, in metres, in a device type's capabilities
// as JSON: of the screen numbered so (as WebDriverAgent numbers them), or of its first, its main
// one, for 0. A screen's corners are given as it stands in its device (its nativeOrientation, in
// degrees): turned to how the device stands upright, a quarter clockwise for each 90.
func cornersOf(capabilities []byte, screen int64) ([4]float64, error) {
	var c struct {
		Capabilities struct {
			Displays []struct {
				ScreenID    int64   `json:"screenID"`
				UL          float64 `json:"cornerRadiusUL"`
				UR          float64 `json:"cornerRadiusUR"`
				LR          float64 `json:"cornerRadiusLR"`
				LL          float64 `json:"cornerRadiusLL"`
				Scale       float64 `json:"scale"`
				DPI         float64 `json:"hdpi"`
				Orientation int     `json:"nativeOrientation"`
			} `json:"displays"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(capabilities, &c); err != nil {
		return [4]float64{}, err
	}
	for i, d := range c.Capabilities.Displays {
		if d.ScreenID != screen && (screen != 0 || i > 0) {
			continue
		}
		if d.Scale <= 0 || d.DPI <= 0 {
			return [4]float64{}, fmt.Errorf("its screen %d says no scale or hdpi", d.ScreenID)
		}
		const inch = 0.0254
		m := func(points float64) float64 { return points * d.Scale / d.DPI * inch }
		corners := [4]float64{m(d.UL), m(d.UR), m(d.LR), m(d.LL)}
		for range ((d.Orientation/90)%4 + 4) % 4 {
			corners = [4]float64{corners[3], corners[0], corners[1], corners[2]}
		}
		return corners, nil
	}
	return [4]float64{}, fmt.Errorf("it lists no screen %d", screen)
}

// pitchOf is the pixels an inch of the main screen has, in a device type's capabilities as JSON.
func pitchOf(capabilities []byte) (float64, error) {
	var c struct {
		Capabilities struct {
			Screen struct {
				Pitch float64 `json:"main-screen-pitch"`
			} `json:"ScreenDimensionsCapability"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(capabilities, &c); err != nil {
		return 0, err
	}
	if c.Capabilities.Screen.Pitch <= 0 {
		return 0, errors.New("it says no main-screen-pitch")
	}
	return c.Capabilities.Screen.Pitch, nil
}

// Fold is how the simulator's device is folded, as iOS says it (hinge.go): a folding iPhone is
// "closed", "half" (partly open) or "open", and WebDriverAgent shows the screen that shows then.
// Any other simulator, and a farm's device, says "".
func (d *running) Fold(ctx context.Context) (string, error) {
	if d.dev == nil {
		return "", nil
	}
	folds, err := d.dev.folds(ctx)
	if err != nil || !folds {
		return "", err
	}
	fold, err := d.dev.hinge(ctx)
	if err != nil {
		return "", err
	}
	return fold, d.show(ctx, fold)
}

// statusBarWait is how long the status bar's place is read again for, when iOS drew the bar
// anew as it was read; a variable, for tests.
var statusBarWait = 5 * time.Second

func (d *running) SystemBars(ctx context.Context) ([]mobilecore.Rect, error) {
	var info struct {
		StatusBarSize struct{ Width, Height float64 } `json:"statusBarSize"`
		Scale         float64                         `json:"scale"`
	}
	// WebDriverAgent finds the status bar, then measures it. iOS draws the bar anew now and then
	// (as a dialog goes: once 0.8 seconds after a permission's dialog was accepted), and what
	// WebDriverAgent found is gone when it measures it: a stale element, which failed the step.
	// The bar is there again a moment later, so it is read again, as a control that went stale
	// is, for a few seconds.
	var err error
	for deadline := time.Now().Add(statusBarWait); ; {
		if d.dev == nil {
			err = d.session.Mobile(ctx, "deviceScreenInfo", nil, &info)
		} else {
			err = d.session.Command(ctx, http.MethodGet, "/wda/screen", nil, &info)
		}
		if err == nil || !appium.IsStale(err) || !time.Now().Before(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read where the simulator's status bar is: %w", err)
	}
	if info.Scale == 0 {
		info.Scale = 1
	}
	return []mobilecore.Rect{{Width: info.StatusBarSize.Width * info.Scale, Height: info.StatusBarSize.Height * info.Scale}}, nil
}

// Stream is WebDriverAgent's screen stream; none for a farm's device.
func (d *running) Stream() string {
	if d.dev == nil || d.dev.mjpegPort == 0 {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(d.dev.mjpegPort)
}

// ScreenKey is ios- and the device type and iOS version, or the simulator
// the pool clones or uses, or the farm's device name.
func (d *running) ScreenKey() string {
	name := d.key
	if name == "" {
		name = d.app.device
	}
	if name == "" {
		name, _ = d.session.Capabilities["deviceName"].(string)
	}
	return "ios-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, name)
}

func (d *running) Describe() map[string]any {
	out := map[string]any{"app": d.bundleID, "resets": d.resets}
	if d.dev != nil {
		out["simulator"] = d.dev.name
		out["udid"] = d.dev.udid
		if d.dev.source != "" {
			out["cloned from"] = d.dev.source
		}
		out["lease"] = "this scenario's own"
	} else {
		out["appium"] = d.app.server
	}
	return out
}

// Stop ends the session and gives the simulator back to its pool.
func (d *running) Stop(bool) error {
	var err error
	if d.stopFollow != nil {
		d.stopFollow()
	}
	if d.session != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		// A dialog the scenario left unanswered outlives the app it asked
		// for. Answered now, what the answer records goes with the app when
		// the next scenario installs it afresh.
		_, derr := dismissLeftDialogs(ctx, d.session)
		err = errors.Join(derr, d.session.Delete(ctx))
	}
	// The app ends with its scenario: left running, it goes on with what it was doing (an AR view
	// draws the scene sixty times a second) until a scenario on its simulator starts it afresh,
	// and takes the Mac's processors from the scenarios running beside it. On the Mac mini, two AR
	// views left so starved SpringBoard, whose notifications then never showed, and WebDriverAgent.
	if d.dev != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, _ = d.dev.set.simctl(ctx, "terminate", d.dev.udid, d.bundleID) // not running is fine
		cancel()
		// A folding iPhone a step folded is left as the run found it: the simulator is kept for
		// the runs after this one, another project's too. The next scenario's reset folds it back
		// too (foldBack), after a run that ended before this.
		if d.dev.foldKnown && d.dev.fold != "" && hingeOf(d.dev.udid) != d.dev.fold {
			ctx, cancel := context.WithTimeout(context.Background(), 2*foldWait)
			err = errors.Join(err, d.dev.moveHinge(ctx, d.dev.fold))
			cancel()
		}
	}
	d.releaseDevice()
	return err
}

func (d *running) releaseDevice() {
	if d.stopTravel != nil {
		d.stopTravel()
	}
	if d.pool != nil && d.dev != nil {
		d.pool.release(d.dev)
		d.dev = nil
	}
}
