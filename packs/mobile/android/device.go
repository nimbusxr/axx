package mobileandroid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// runner runs an app for the scenarios that registered it.
type runner struct{ app *app }

func (r runner) Kind() string { return "android" }

// RunsHere is whether this machine can run the app: an emulator or a device
// runs on every OS.
func (r runner) RunsHere() bool { return true }

// Start leases a device for the scenario and starts a session of the app on
// it, reset: the app installed and its data cleared, the device's time zone
// and location set, and the app's permissions exactly those the registration
// grants. The app is not launched yet. A device of the machine's runs the
// UiAutomator2 server axx keeps on it; a device an Appium server runs (the
// appium property: a farm's), a session of that server.
func (r runner) Start(sc *core.Scenario) (mobilecore.Device, error) {
	a := r.app
	ctx := sc.Context()
	d := &running{app: a, scenario: sc}
	if a.server != "" {
		return d.startOnAppium(ctx)
	}
	logDir := filepath.Join(sc.Suite().ProjectDir(), ".axx", "mobile")
	p, err := poolFor(sc, a.device)
	if err != nil {
		return nil, err
	}
	// Waiting for a device another scenario has, or for one being made
	// ready (a first boot takes minutes), is not the step's own work.
	release := sc.Hold()
	dev, err := p.lease(ctx, logDir)
	release()
	if err != nil {
		return nil, err
	}
	d.pool, d.dev, d.sdk, d.logDir = p, dev, p.sdk, logDir
	if a.camera != nil && dev.avd != "" && !dev.environment {
		if err := p.bootAfresh(ctx, dev, logDir); err != nil {
			d.releaseDevice()
			return nil, err
		}
	}
	if err := d.begin(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// begin starts a session of the app on the scenario's device, reset: the UiAutomator2 server
// running, the device and the app reset, the app's permissions granted. It gives the device
// back when it fails.
func (d *running) begin(ctx context.Context) error {
	a, dev := d.app, d.dev
	if err := d.pool.startServer(ctx, dev, d.logDir); err != nil {
		d.releaseDevice()
		return err
	}
	if err := d.resetDevice(ctx); err != nil {
		d.releaseDevice()
		return err
	}
	if err := d.resetApp(ctx); err != nil {
		d.releaseDevice()
		return err
	}
	caps := map[string]any{"platformName": "Android"}
	for k, v := range a.caps {
		caps[k] = v
	}
	s, err := dev.server.client.NewSession(ctx, caps)
	if err != nil {
		d.releaseDevice()
		return fmt.Errorf("cannot start the %s app: %w", a.name, err)
	}
	xpath1(ctx, s)
	if dev.scrolls != nil {
		wholeScreen(ctx, s)
	}
	d.session, d.caps = s, caps
	s.Revive, s.Replaces = d.revive, appium.ReplaceByValue
	if err := d.grant(ctx); err != nil {
		_ = d.Stop(true)
		return err
	}
	d.awaitBroadcasts(ctx)
	return nil
}

// awaitBroadcasts waits, a minute at most, until Android has delivered the broadcasts the
// scenario's reset sent, before the app starts: its force-stop's, which has Android's job
// scheduler cancel every job of the app as it gets it, and its cleared data's. On a busy emulator
// they wait in Android's queues: on CI, the force-stop's reached the job scheduler 13 seconds
// late, after the app had started again and WorkManager had handed it a job, which it cancelled.
// Android 14 and later wait for them (am wait-for-broadcast-barrier); an older Android, which
// cannot, goes on at once, as before.
func (d *running) awaitBroadcasts(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	start := time.Now()
	out, err := d.sdk.shell(ctx, d.dev.serial, "am", "wait-for-broadcast-barrier")
	took := time.Since(start).Round(100 * time.Millisecond)
	if d.scenario == nil {
		return
	}
	switch {
	case ctx.Err() != nil:
		d.scenario.Log("Android had not delivered the broadcasts of the %s app's reset after %s: the scenario goes on", d.app.name, took)
	case err == nil && strings.Contains(out, "barrier passed") && took >= 2*time.Second:
		d.scenario.Log("Android delivered the broadcasts of the %s app's reset in %s", d.app.name, took)
	}
}

// seeCamera has the device's camera see what the app's camera sees, now that a step gave it
// something else: an emulator whose camera does not render its environment (started from a
// snapshot saved with another camera) starts afresh first, and the scenario's session with it.
func (d *running) seeCamera(ctx context.Context) error {
	if d.app.camera != nil && d.dev.avd != "" && !d.dev.environment {
		if err := d.pool.bootAfresh(ctx, d.dev, d.logDir); err != nil {
			return err
		}
		// The device is reset again, its location fed anew: the feed before is the emulator's
		// before.
		if d.stopFeed != nil {
			d.stopFeed()
			d.stopFeed = nil
		}
		d.resets = nil
		d.scenario.Log("the %s app's emulator started afresh, for its camera: the app starts again from a clean state, as a scenario's first does", d.app.name)
		// begin shows the camera, as it resets the device.
		return d.begin(ctx)
	}
	return d.showCamera(ctx)
}

// xpath1 has the session find elements with UiAutomator2's XPath 1.0 engine,
// of the same results for the pack's paths (a class and its bounds): its
// XPath 2.0 engine copies the screen's accessibility nodes, and fails now and
// then ("Cannot set AccessibilityNodeInfo's field 'mSealed'"). A driver that
// lacks the setting finds them as before.
func xpath1(ctx context.Context, s *appium.Session) {
	_ = s.Settings(ctx, map[string]any{"enforceXPath1": true})
}

// startOnAppium starts a session of the app on an Appium server, which
// resets the app and holds the device.
func (d *running) startOnAppium(ctx context.Context) (mobilecore.Device, error) {
	a := d.app
	s, err := (&appium.Client{URL: a.server}).NewSession(ctx, a.capabilities(nil))
	if err != nil {
		return nil, fmt.Errorf("cannot start the %s app: %w", a.name, err)
	}
	xpath1(ctx, s)
	s.Replaces = appium.ReplaceByCommand
	d.session = s
	d.pkg = a.pkg
	if d.pkg == "" {
		d.pkg, _ = s.Capabilities["appPackage"].(string)
	}
	if err := d.grant(ctx); err != nil {
		_ = d.Stop(true)
		return nil, err
	}
	return d, nil
}

// resetApp leaves the app as a scenario starts from it: installed (the APK
// the registration names, the first time the device runs it in a run, over
// any version it has), stopped, its data cleared (and with it the
// permissions it was granted), and in the registration's language.
func (d *running) resetApp(ctx context.Context) error {
	d.resetAt = time.Now()
	a, serial := d.app, d.dev.serial
	d.pkg = a.pkg
	if d.pkg == "" {
		pkg, err := apkPackage(a.apk)
		if err != nil {
			return fmt.Errorf("the %s app's package: %w", a.name, err)
		}
		d.pkg = pkg
	}
	if a.apk != "" && !d.dev.installed[a.apk] {
		if _, err := d.sdk.install(ctx, serial, a.apk, "-t"); err != nil {
			return fmt.Errorf("cannot install the %s app: %w", a.name, err)
		}
		d.dev.installed[a.apk] = true
	}
	if _, err := d.sdk.shell(ctx, serial, "am", "force-stop", d.pkg); err != nil {
		return err
	}
	out, err := d.sdk.shell(ctx, serial, "pm", "clear", d.pkg)
	if err != nil {
		return fmt.Errorf("cannot clear the %s app's data: %w", a.name, err)
	}
	if !strings.Contains(out, "Success") {
		return fmt.Errorf("cannot clear the %s app's data (is %s installed?): %s", a.name, d.pkg, out)
	}
	lang, country := a.language()
	tag := lang
	if country != "" {
		tag += "-" + country
	}
	// The app's own language (Android 13 and later), which leaves the
	// device's alone.
	if _, err := d.sdk.shell(ctx, serial, "cmd", "locale", "set-app-locales", d.pkg, "--locales", tag); err != nil {
		return fmt.Errorf("cannot set the %s app's language to %s (an app's own language needs Android 13 or later): %w", a.name, tag, err)
	}
	d.resets = append(d.resets, "language "+tag)
	return nil
}

// capabilities are what the session asks Appium for.
func (a *app) capabilities(dev *device) map[string]any {
	lang, country := a.language()
	caps := map[string]any{
		"platformName":                  "Android",
		"appium:automationName":         "UiAutomator2",
		"appium:noReset":                false, // the app's data is cleared
		"appium:fullReset":              false,
		"appium:autoLaunch":             false, // a step launches it, or opens a link
		"appium:autoGrantPermissions":   false, // the registration's permissions only
		"appium:disableWindowAnimation": true,
		"appium:newCommandTimeout":      0, // the scenario holds the session
		"appium:language":               lang,
	}
	if country != "" {
		caps["appium:locale"] = country
	}
	if a.apk != "" {
		caps["appium:app"] = a.apk
		// The APK the scenario names is the app it tests: installed the first
		// time the device runs it, whatever version the device has.
		caps["appium:enforceAppInstall"] = dev == nil || !dev.installed[a.apk]
	}
	if a.pkg != "" {
		caps["appium:appPackage"] = a.pkg
	}
	if a.activity != "" {
		caps["appium:appActivity"] = a.activity
	}
	if dev != nil {
		caps["appium:udid"] = dev.serial
		caps["appium:systemPort"] = dev.systemPort
		caps["appium:mjpegServerPort"] = dev.mjpegPort
	}
	for k, v := range a.caps {
		caps[k] = v
	}
	return caps
}

// running is an app running on a device for a scenario.
type running struct {
	scenario *core.Scenario
	// component is the activity a launch starts, found once.
	component string
	app       *app
	pool      *pool
	dev       *device
	sdk       *sdk
	session   *appium.Session
	pkg       string
	resets    []string
	// logDir and caps are where the server's log goes and what its sessions ask, to start
	// both again should the server crash under the scenario (revive).
	logDir   string
	caps     map[string]any
	reviving sync.Mutex
	// stopFeed ends the emulator's location fixes (feedLocation) and waits for them to stop.
	stopFeed func()
	// route is the route the phone travels, which the location fixes follow.
	route travelling
	// resetAt is when the scenario reset the app: its log starts there.
	resetAt time.Time
	// shown is the app's camera the device's camera shows (camera.go); nil for the default.
	shown *camera
}

func (d *running) Session() *appium.Session { return d.session }

// revive starts the UiAutomator2 server again after it crashed under the scenario (its own
// process: the app is as it was), and a session on it, which the scenario's becomes. Its log
// keeps the device's crash log, which says why. A server also ends when adb loses the device for
// a moment, and the app's host ports with it: revive gives the app those again.
func (d *running) revive(ctx context.Context) error {
	// A step and the recorder may both find the server dead: the first starts it again, and the
	// second finds the session answering.
	d.reviving.Lock()
	defer d.reviving.Unlock()
	if d.session.Alive(ctx) {
		return nil
	}
	if err := d.pool.startServer(ctx, d.dev, d.logDir); err != nil {
		return err
	}
	if err := d.reachHostPorts(ctx); err != nil {
		return err
	}
	s, err := d.dev.server.client.NewSession(ctx, d.caps)
	if err != nil {
		return err
	}
	xpath1(ctx, s)
	if d.dev.scrolls != nil {
		wholeScreen(ctx, s)
	}
	d.session.Renew(s.ID)
	d.resets = append(d.resets, "the UiAutomator2 server started again after it crashed")
	return nil
}

// reachHostPorts makes what the app reaches as localhost: the registration's host ports, and none
// another scenario's registration gave. adb keeps them only while it has the device: when it
// loses the device under a scenario (an emulator that stalls), they go with it, and revive makes
// them again with the server.
func (d *running) reachHostPorts(ctx context.Context) error {
	if _, err := d.sdk.run(ctx, d.dev.serial, "reverse", "--remove-all"); err != nil {
		return err
	}
	for _, port := range d.app.hostPorts {
		tcp := "tcp:" + strconv.Itoa(port)
		if _, err := d.sdk.run(ctx, d.dev.serial, "reverse", tcp, tcp); err != nil {
			return fmt.Errorf("the %s app cannot reach port %d of this machine: %w", d.app.name, port, err)
		}
	}
	return nil
}

// resetDevice sets what the app sees of the device: nothing a scenario
// before left open over it (the notification shade, a dialog of the
// system's), its time zone and its location.
func (d *running) resetDevice(ctx context.Context) error {
	if err := d.foldBack(ctx); err != nil {
		return err
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "statusbar", "collapse"); err != nil {
		return err
	}
	// Like the dialog of another app that is not responding, which a slow
	// machine shows over everything.
	if _, err := d.sdk.shell(ctx, d.dev.serial, "am", "broadcast", "-a", "android.intent.action.CLOSE_SYSTEM_DIALOGS"); err != nil {
		return err
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "settings", "put", "global", "auto_time_zone", "0"); err != nil {
		return err
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "alarm", "set-timezone", d.app.timezone); err != nil {
		return err
	}
	d.resets = append(d.resets, "time zone "+d.app.timezone)
	if d.dev.avd != "" {
		// Where the scenario before left an emulator is not where this one starts:
		// the registration's location, or the emulator's own.
		loc := defaultLocation
		if d.app.location != nil {
			if err := d.noGPS(); err != nil {
				return err
			}
			loc = *d.app.location
		}
		lon, lat := strconv.FormatFloat(loc[1], 'f', -1, 64), strconv.FormatFloat(loc[0], 'f', -1, 64)
		if _, err := d.sdk.run(ctx, d.dev.serial, "emu", "geo", "fix", lon, lat); err != nil {
			return err
		}
		d.resets = append(d.resets, "location "+lat+", "+lon)
		d.feedLocation(lon, lat)
	}
	if err := d.putPhotos(ctx); err != nil {
		return err
	}
	if err := d.putDocuments(ctx); err != nil {
		return err
	}
	if err := d.reachHostPorts(ctx); err != nil {
		return err
	}
	if len(d.app.hostPorts) > 0 {
		ports := make([]string, len(d.app.hostPorts))
		for i, p := range d.app.hostPorts {
			ports[i] = strconv.Itoa(p)
		}
		d.resets = append(d.resets, "host ports "+strings.Join(ports, ", "))
	}
	// What the camera sees: the scenario's, or the default rather than the scenario's before.
	if err := d.showCamera(ctx); err != nil {
		return err
	}
	d.noFrontCamera(ctx)
	if c := d.app.camera; c != nil {
		d.resets = append(d.resets, "camera "+c.sees)
	}
	return nil
}

// feedLocation has the emulator report where it is every second until the scenario ends, as a
// phone's GPS does. A geo fix is a single report: an app that asks for its current location,
// not the last one the phone had, waits for the next report, and none came. A route the phone
// travels (Travel) moves the reports along it, with the speed and bearing the emulator's GPS
// takes; an emulator without it gets plain geo fixes.
func (d *running) feedLocation(lon, lat string) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	sdk, serial, gps := d.sdk, d.dev.serial, d.dev.control
	la, _ := strconv.ParseFloat(lat, 64)
	lo, _ := strconv.ParseFloat(lon, 64)
	at := mobilecore.Fix{Point: mobilecore.Point{Lat: la, Lon: lo}}
	go func() {
		defer close(done)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				if f := d.route.at(now); f != nil {
					at = *f
				}
				if gps != nil && gps.setGPS(ctx, at.Lat, at.Lon, at.Speed, at.Course) == nil {
					continue
				}
				_, _ = sdk.run(ctx, serial, "emu", "geo", "fix", strconv.FormatFloat(at.Lon, 'f', -1, 64), strconv.FormatFloat(at.Lat, 'f', -1, 64))
			}
		}
	}()
	// The next scenario on the emulator gets no fix of this one's.
	d.stopFeed = func() { cancel(); <-done }
}

// Travel has the emulator report the phone moving along the route, every second, with its speed
// and bearing; at the last point, it stays.
func (d *running) Travel(_ context.Context, r mobilecore.Route) (<-chan struct{}, error) {
	if d.stopFeed == nil {
		return nil, fmt.Errorf("the %s app's device reports no location of axx's to move: only an emulator axx starts does", d.app.name)
	}
	if err := d.noGPS(); err != nil {
		return nil, err
	}
	return d.route.set(r, time.Now()), nil
}

// noGPS is why the app's emulator tells its apps no location: its AVD has no GPS, so what axx
// gives the emulator never reaches an app, which waits for a location that does not come. Nil
// for an emulator that has one, and for a device whose AVD axx does not know.
func (d *running) noGPS() error {
	if d.dev.avd == "" {
		return nil
	}
	dir := avdDir(d.dev.avd)
	if avdHasGPS(dir) {
		return nil
	}
	return fmt.Errorf("the %s emulator has no GPS (hw.gps = no in %s, as a tablet's device has it), so the %s app would never be told where it is: set hw.gps = yes there, or run the app on a device that has one",
		d.dev.avd, filepath.Join(dir, "config.ini"), d.app.name)
}

// travelling is the route the phone is on, if it is on one: where it is at a moment.
type travelling struct {
	mu      sync.Mutex
	r       *mobilecore.Route
	start   time.Time
	arrived chan struct{}
}

func (t *travelling) set(r mobilecore.Route, start time.Time) <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.r, t.start, t.arrived = &r, start, make(chan struct{})
	return t.arrived
}

// at is where the route has the phone at now; nil when the phone is on no route.
func (t *travelling) at(now time.Time) *mobilecore.Fix {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.r == nil {
		return nil
	}
	f, done := t.r.At(now.Sub(t.start))
	if done && t.arrived != nil {
		close(t.arrived)
		t.arrived = nil
	}
	return &f
}

// photosDir is the folder of the device's photo library axx puts a scenario's photos in.
const photosDir = "/sdcard/DCIM/axx"

// putPhotos takes the photos an earlier scenario put in the library out of it, and puts the
// registration's in, where the media store indexes them as it does a camera's.
func (d *running) putPhotos(ctx context.Context) error {
	serial := d.dev.serial
	// Out of the media store, then off the device: the store forgets a file it is told is gone,
	// not one that just disappeared. One command each, which adb hands the device's shell whole.
	// The store has the files under their real path (/storage/emulated/0/...), not /sdcard's.
	where := "\"_data LIKE '%/DCIM/axx/%'\""
	if _, err := d.sdk.shell(ctx, serial, "content delete --uri content://media/external/file --where "+where); err != nil {
		return fmt.Errorf("cannot take the photos of the scenario before out of the photo library: %w", err)
	}
	if _, err := d.sdk.shell(ctx, serial, "rm", "-rf", photosDir); err != nil {
		return err
	}
	if len(d.app.photos) == 0 {
		return nil
	}
	if _, err := d.sdk.shell(ctx, serial, "mkdir", "-p", photosDir); err != nil {
		return err
	}
	names := make([]string, len(d.app.photos))
	for i, f := range d.app.photos {
		names[i] = filepath.Base(f)
		dst := photosDir + "/" + names[i]
		if _, err := d.sdk.run(ctx, serial, "push", f, dst); err != nil {
			return fmt.Errorf("cannot put %s in the %s app's photo library: %w", f, d.app.name, err)
		}
		if _, err := d.sdk.shell(ctx, serial, "am", "broadcast", "-a", "android.intent.action.MEDIA_SCANNER_SCAN_FILE", "-d", "file://"+dst); err != nil {
			return err
		}
	}
	// The scan is the media store's own work, after the broadcast: the app is not started before
	// it has every photo.
	count := "content query --uri content://media/external/file --projection _id --where " + where
	for deadline := time.Now().Add(30 * time.Second); ; {
		out, err := d.sdk.shell(ctx, serial, count)
		if err == nil && strings.Count(out, "Row:") >= len(names) {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the photo library did not take the %s app's photos in 30s (%s)", d.app.name, strings.Join(names, ", "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	d.resets = append(d.resets, "photos: "+strings.Join(names, ", "))
	return nil
}

// defaultLocation is where an emulator says it is when nothing set it: the
// latitude and longitude it starts with.
var defaultLocation = [2]float64{37.4219983, -122.084}

// grant leaves the app the permissions its registration grants, and no
// other: clearing its data revoked those it had.
func (d *running) grant(ctx context.Context) error {
	d.resets = append(d.resets, "app data cleared")
	if d.sdk == nil {
		return nil
	}
	for _, perm := range d.app.permissions {
		if _, err := d.sdk.shell(ctx, d.dev.serial, "pm", "grant", d.pkg, perm); err != nil {
			return fmt.Errorf("cannot grant the %s app %s: %w", d.app.name, perm, err)
		}
	}
	if len(d.app.permissions) > 0 {
		d.resets = append(d.resets, "permissions: "+strings.Join(d.app.permissions, ", "))
	}
	return nil
}

func (d *running) Screen(ctx context.Context) (*mobilecore.Screen, error) {
	src, err := d.session.Source(ctx)
	// A UiAutomator2 server that Android refuses its hidden APIs fails every read for 3.5 seconds
	// after a toast (it "cannot set AccessibilityNodeInfo's field 'mSealed'", as it adds the toast
	// to the screen). The server axx starts is allowed them as it starts (instrumentation). One
	// axx did not start, a device farm's, may not be: read once the toast is over, the screen
	// reads, so it is read again for 5 seconds.
	for range 16 {
		var ae *appium.Error
		if err == nil || !errors.As(err, &ae) || !strings.Contains(ae.Message, "AccessibilityNodeInfo's field 'mSealed'") {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		src, err = d.session.Source(ctx)
	}
	if err != nil {
		if appium.IsDown(err) {
			return nil, fmt.Errorf("cannot read the %s app's screen: the UiAutomator2 server stopped answering, and again once started anew (its log, with the device's account of its end: %s): %w",
				d.app.name, filepath.Join(d.logDir, "uiautomator2-"+d.dev.serial+".log"), err)
		}
		return nil, fmt.Errorf("cannot read the %s app's screen: %w", d.app.name, err)
	}
	s, err := parseSource(src)
	if err != nil {
		return nil, err
	}
	d.under(ctx, src, s)
	return s, nil
}

// Launch brings the app to the front, as its launcher icon does: started if
// it was not running, where it was if it was.
func (d *running) Launch(ctx context.Context) error {
	if d.dev == nil {
		if _, err := d.prepareLaunch(ctx); err != nil {
			return err
		}
		return d.session.Mobile(ctx, "activateApp", map[string]any{"appId": d.pkg}, nil)
	}
	component, err := d.launcher(ctx)
	if err != nil {
		return err
	}
	args := []string{"start", "-W"}
	args = append(args, "-n", component, "-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER")
	return d.start(ctx, args)
}

// start runs a local app process with the same cold-start preparation for
// launcher and deep-link starts. A pidof failure is not evidence that the app
// is already running: prepare in that case too, rather than silently missing
// the hooks.
func (d *running) start(ctx context.Context, args []string) error {
	if d.app.camera != d.shown {
		if err := d.seeCamera(ctx); err != nil {
			return err
		}
	}
	var launch *Launch
	pid, pidErr := d.sdk.shell(ctx, d.dev.serial, "pidof", d.pkg)
	if pidErr != nil || strings.TrimSpace(pid) == "" {
		var err error
		launch, err = d.prepareLaunch(ctx)
		if err != nil {
			return err
		}
		if launch.Agent != "" {
			// am reads its options before the intent, whose last argument a
			// link's start ends with: the agent's goes first.
			args = append([]string{args[0], "--attach-agent", launch.Agent}, args[1:]...)
		}
	}
	if err := d.am(ctx, args...); err != nil {
		return err
	}
	if launch != nil {
		for _, fn := range launch.After {
			if err := fn(); err != nil {
				_, _ = d.sdk.shell(ctx, d.dev.serial, "am", "force-stop", d.pkg)
				return err
			}
		}
	}
	return nil
}

func (d *running) Restart(ctx context.Context) error {
	if d.dev == nil {
		if err := d.session.Mobile(ctx, "terminateApp", map[string]any{"appId": d.pkg}, nil); err != nil {
			return err
		}
		return d.Launch(ctx)
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "am", "force-stop", d.pkg); err != nil {
		return err
	}
	return d.Launch(ctx)
}

func (d *running) Background(ctx context.Context) error {
	if d.dev == nil {
		return d.session.Mobile(ctx, "backgroundApp", map[string]any{"seconds": -1}, nil)
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "input", "keyevent", "KEYCODE_HOME"); err != nil {
		return err
	}
	// The key goes home in its own time: a step after this one, as bringing the app back, would
	// race it, and on a busy emulator lose (the home screen came in over the app brought back).
	for end := time.Now().Add(10 * time.Second); ; {
		out, err := d.sdk.shell(ctx, d.dev.serial, "dumpsys", "activity", "activities")
		if err != nil {
			return err
		}
		if resumedPackage(out) != d.pkg {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("the %s app is still in front after the home key", d.app.name)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// resumedPackage is the package of the activity in front, as dumpsys activity says: its
// topResumedActivity (Android 10 and later), or its mResumedActivity.
func resumedPackage(dumpsys string) string {
	for _, line := range strings.Split(dumpsys, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "topResumedActivity=") && !strings.HasPrefix(line, "mResumedActivity:") && !strings.HasPrefix(line, "ResumedActivity:") {
			continue
		}
		for _, f := range strings.Fields(line) {
			if pkg, _, ok := strings.Cut(f, "/"); ok && strings.Contains(pkg, ".") {
				return pkg
			}
		}
	}
	return ""
}

func (d *running) OpenLink(ctx context.Context, url string) error {
	if d.dev == nil {
		return d.session.Mobile(ctx, "deepLink", map[string]any{"url": url, "package": d.pkg, "waitForLaunch": true}, nil)
	}
	return d.start(ctx, []string{"start", "-W", "-a", "android.intent.action.VIEW", "-d", q(url), d.pkg})
}

// am runs the activity manager on the device: it says what went wrong in
// what it prints, and exits 0 all the same.
func (d *running) am(ctx context.Context, args ...string) error {
	out, err := d.sdk.shell(ctx, d.dev.serial, append([]string{"am"}, args...)...)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "Error") || strings.Contains(line, "Exception") {
			return fmt.Errorf("the %s app: %s", d.app.name, out)
		}
	}
	return nil
}

// launcher is the activity a launch starts: the registration's, or the one
// the device's launcher starts for the app.
func (d *running) launcher(ctx context.Context) (string, error) {
	if d.component != "" {
		return d.component, nil
	}
	if act := d.app.activity; act != "" {
		if !strings.Contains(act, "/") {
			act = d.pkg + "/" + act
		}
		d.component = act
		return act, nil
	}
	out, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "package", "resolve-activity", "--brief",
		"-a", "android.intent.action.MAIN", "-c", "android.intent.category.LAUNCHER", d.pkg)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); strings.HasPrefix(last, d.pkg+"/") {
		d.component = last
		return last, nil
	}
	return "", fmt.Errorf("the %s app (%s) has no activity the launcher starts: name one with the activity property", d.app.name, d.pkg)
}

// Swipe swipes across the middle of the screen, as a finger does.
func (d *running) Swipe(ctx context.Context, direction string) error {
	w, err := d.session.Window(ctx)
	if err != nil {
		return err
	}
	area := appium.Area{Left: w.Width * 0.1, Top: w.Height * 0.25, Width: w.Width * 0.8, Height: w.Height * 0.5}
	if d.dev != nil {
		return d.session.Swipe(ctx, area, direction, 0.75)
	}
	return d.session.Mobile(ctx, "swipeGesture", map[string]any{
		"left": int(area.Left), "top": int(area.Top), "width": int(area.Width), "height": int(area.Height),
		"direction": direction, "percent": 0.75,
	}, nil)
}

// Scroll scrolls what the screen has that scrolls a page toward direction, and reports whether
// anything moved. A screen can have one view that scrolls inside another: Android's file picker
// has its grid of files in a view that only folds its header away, and then has no more to
// scroll, while the grid has pages left. A finger on the screen moves whichever of them can
// still move; a view that is asked moves only itself. So each view the screen shows is asked in
// turn, from the outermost, until one moves. A row that scrolls sideways is neither asked nor
// swiped up or down (Screen.Row): one that knows only forward and backward would take that for
// its own way, and a finger dragged up it taps what it holds. A screen whose only scrolling view
// is a row has nothing to scroll up or down. A page as wide for its height as a row (on a phone
// held on its side) is not asked either, and is swiped.
func (d *running) Scroll(ctx context.Context, direction string) (bool, error) {
	s, err := d.Screen(ctx)
	if err != nil {
		return false, err
	}
	vertical := direction == "up" || direction == "down"
	var first *mobilecore.Node
	asked := false
	for _, n := range s.Visible() {
		if !n.Scrolling || vertical && s.Row(n) {
			continue
		}
		if first == nil {
			first = n
		}
		if vertical && n.Sideways() {
			continue
		}
		moved, ok := d.page(ctx, n, direction)
		if moved {
			return true, nil
		}
		asked = asked || ok
	}
	// None moved: the screen is at its end that way. Where none could be asked (a device
	// without the scroll service, views that offer no scroll), the first is swiped.
	if asked || first == nil {
		return false, nil
	}
	return d.swipeView(ctx, s, first, direction)
}

// ScrollRow scrolls a row that scrolls sideways (left or right) a page of its own.
func (d *running) ScrollRow(ctx context.Context, row *mobilecore.Node, direction string) (bool, error) {
	s, err := d.Screen(ctx)
	if err != nil {
		return false, err
	}
	return d.scrollView(ctx, s, row, direction)
}

// scrollView scrolls the view n of the screen s a page toward direction, and reports whether it
// moved. The view is asked to scroll (scrolls.go): nothing is touched, and it says at once when
// it is at its end. A view that cannot be asked, or a device without axx's scroll service, is
// swiped.
func (d *running) scrollView(ctx context.Context, s *mobilecore.Screen, n *mobilecore.Node, direction string) (bool, error) {
	if moved, asked := d.page(ctx, n, direction); asked {
		return moved, nil
	}
	return d.swipeView(ctx, s, n, direction)
}

// swipeView swipes the view n of the screen s, a finger across most of it, so that it scrolls
// toward direction, and reports whether it moved. A keyboard that shows is closed before a swipe
// up or down the screen, as a person closes it: the finger would land on its keys.
func (d *running) swipeView(ctx context.Context, s *mobilecore.Screen, n *mobilecore.Node, direction string) (bool, error) {
	if direction == "up" || direction == "down" {
		if hid, err := d.HideKeyboard(ctx); err != nil {
			return false, err
		} else if hid {
			// The screen as it is without the keyboard: the view is taller, and elsewhere.
			if s, err = d.Screen(ctx); err != nil {
				return false, err
			}
			again := n
			for _, m := range s.Visible() {
				if m.Scrolling && !s.Row(m) {
					again = m
					break
				}
			}
			n = again
		}
	}
	// The gesture keeps a little inside the view's edges: one that starts on its edge does
	// not scroll a Compose scroll view (DTCD's terms).
	b := n.Bounds
	in := 0.05
	area := appium.Area{Left: b.X + b.Width*in, Top: b.Y + b.Height*in, Width: b.Width * (1 - 2*in), Height: b.Height * (1 - 2*in)}
	if direction == "up" || direction == "down" {
		// An app that draws under the status bar (edge to edge, as Android 15 has apps do) has a
		// view that starts at the screen's top: a finger that starts there pulls the
		// notifications down, and the view does not move. The gesture starts below the bar.
		if bars, err := d.SystemBars(ctx); err == nil {
			for _, bar := range bars {
				if clear := bar.Y + bar.Height*1.5; bar.Y == 0 && bar.Height > 0 && area.Top < clear && clear < area.Top+area.Height {
					area.Height -= clear - area.Top
					area.Top = clear
				}
			}
		}
	}
	if direction == "left" || direction == "right" {
		// A sideways one keeps clear of the screen's sides too, where gesture navigation
		// takes a swipe for Back (32dp: a tenth of a phone's width, at most).
		margin := s.Size.Width / 8
		left := max(area.Left, s.Size.X+margin)
		right := min(area.Left+area.Width, s.Size.X+s.Size.Width-margin)
		if right > left {
			area.Left, area.Width = left, right-left
		}
	}
	var more bool
	var err error
	if d.dev != nil {
		// A finger axx moves itself, from a point to a point: down on the glass, steadily over
		// most of the view, a moment still (no flick), and up. The server's own scroll gesture
		// starts where it sees fit, and that was the screen's lowest part, from which Android
		// takes a swipe up for "go home" (a touch at 2280 of 2400, on a Pixel's screen: the
		// launcher's swipe region is its lowest 48dp), and an app's test ended on the home screen.
		// So the finger keeps above the screen's lowest twelfth as well.
		if low := s.Size.Y + s.Size.Height*11/12; area.Top+area.Height > low && low > area.Top {
			area.Height = low - area.Top
		}
		x, y := area.Left+area.Width/2, area.Top+area.Height/2
		fromX, fromY, toX, toY := x, y, x, y
		switch direction {
		case "down":
			fromY, toY = area.Top+area.Height, area.Top+area.Height*0.2
		case "up":
			fromY, toY = area.Top, area.Top+area.Height*0.8
		case "right":
			fromX, toX = area.Left+area.Width, area.Left+area.Width*0.2
		case "left":
			fromX, toX = area.Left, area.Left+area.Width*0.8
		}
		err = d.session.DragAndHold(ctx, fromX, fromY, toX, toY, 400*time.Millisecond, 150*time.Millisecond)
	} else {
		err = d.session.Mobile(ctx, "scrollGesture", map[string]any{
			"left": int(area.Left), "top": int(area.Top), "width": int(area.Width), "height": int(area.Height),
			"direction": direction, "percent": 0.8,
		}, &more)
	}
	if err != nil || more {
		return more, err
	}
	// What the screen shows says whether it moved, once the view has told accessibility (a
	// moment after the finger lifts). (A Compose scroll view also tells UiAutomator that it can
	// scroll no further after every gesture that scrolled it: DTCD's terms.)
	before := shown(s)
	for range 4 {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		after, err := d.Screen(ctx)
		if err != nil {
			return false, err
		}
		if shown(after) != before {
			return true, nil
		}
	}
	return false, nil
}

// shown is the names of what the screen shows, in order: two screens with the same are where a
// scroll left them.
func shown(s *mobilecore.Screen) string {
	var names []string
	for _, n := range s.Visible() {
		names = append(names, n.Name())
	}
	return strings.Join(names, "\n")
}

// OpenNotifications opens the notification shade, which the screen then
// shows, and Back closes.
func (d *running) OpenNotifications(ctx context.Context) (mobilecore.Notifications, error) {
	open := func() error {
		if d.dev != nil {
			_, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "statusbar", "expand-notifications")
			return err
		}
		return d.session.Mobile(ctx, "openNotifications", nil, nil)
	}
	if err := open(); err != nil {
		return nil, fmt.Errorf("cannot open the notification shade: %w", err)
	}
	hide := d.session.Back
	if d.dev != nil {
		if err := d.shadeOpened(ctx, open); err != nil {
			return nil, err
		}
		// Collapsed, not backed out of: once a notification opened the app, the shade is gone, and
		// a back would take the app back a screen. It is shut before the next step goes on, which
		// may open it again.
		hide = d.collapseShade
	}
	tap := func(ctx context.Context, x, y float64) error { return d.session.Drag(ctx, x, y, x, y, 0) }
	return mobilecore.ScreenNotifications{Read: d.Screen, Hide: hide, Tap: tap}, nil
}

// shadeOpened waits for the notification shade, opened, to have the focus, and opens it again if it
// has not taken it, up to four times: the shade slides open after the command returns, and a
// command sent as the launcher still comes in (the app just sent to the background) is lost. The
// screen read meanwhile would be the home screen's.
func (d *running) shadeOpened(ctx context.Context, open func() error) error {
	for range 4 {
		if d.shadeFocused(ctx, true) {
			return nil
		}
		if err := open(); err != nil {
			return fmt.Errorf("cannot open the notification shade: %w", err)
		}
	}
	if d.shadeFocused(ctx, true) {
		return nil
	}
	return errors.New("the notification shade did not open")
}

// collapseShade shuts the notification shade, and waits for it to let go of the focus: a tap
// before then goes to the shade, not the app. On a busy emulator the shade can keep the focus
// longer than three seconds: it is collapsed again then, up to three times.
func (d *running) collapseShade(ctx context.Context) error {
	for range 3 {
		if _, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "statusbar", "collapse"); err != nil {
			return err
		}
		if d.shadeFocused(ctx, false) {
			return nil
		}
	}
	return errors.New("the notification shade did not close")
}

// shadeFocused waits, up to three seconds, for the notification shade to have the focus (open)
// or not to (shut), and reports whether it came to that.
func (d *running) shadeFocused(ctx context.Context, open bool) bool {
	for deadline := time.Now().Add(3 * time.Second); ; {
		out, err := d.sdk.shell(ctx, d.dev.serial, "dumpsys", "window", "displays")
		if err == nil && shadeHasFocus(out) == open {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(150 * time.Millisecond):
		}
	}
}

// shadeHasFocus is whether the window with the focus, as dumpsys window says, is the
// notification shade's.
func shadeHasFocus(dumpsys string) bool {
	for _, line := range strings.Split(dumpsys, "\n") {
		if _, focus, ok := strings.Cut(line, "mCurrentFocus="); ok {
			return strings.Contains(focus, "NotificationShade")
		}
	}
	return false
}

// ScrollToShow scrolls until the control of that name shows. A control the screen lists out of
// view (n) is shown at once: its view is asked to bring it onto the screen. One the screen does
// not list (a row a list has yet to make) is left to the step, which looks for it a page at a
// time (Scroll). A device without axx's scroll service looks for the name itself, by swiping: two
// pages, then flings through a long text (DTCD's terms, which took a minute a page at a time),
// then back up a page at a time for what a fling went past.
func (d *running) ScrollToShow(ctx context.Context, n *mobilecore.Node, name string) (bool, error) {
	if d.scrollService() != nil {
		if n == nil {
			return false, nil
		}
		return d.show(ctx, n), ctx.Err()
	}
	for _, dir := range []string{"down", "up"} {
		for i := range 200 {
			s, err := d.Screen(ctx)
			if err != nil || s.Shows(name) {
				return err == nil, err
			}
			var moved bool
			if dir == "down" && i >= 2 && i < 52 {
				moved, err = d.fling(ctx, s, dir)
			} else {
				moved, err = d.Scroll(ctx, dir)
			}
			if err != nil {
				return false, err
			}
			if !moved {
				break // at the end
			}
		}
	}
	s, err := d.Screen(ctx)
	return err == nil && s.Shows(name), err
}

// fling flings the screen's first scrolling view toward direction, as a quick finger does, and
// reports whether it moved, once the view has come to rest. Up or down, a row is passed over, as
// Scroll passes it.
func (d *running) fling(ctx context.Context, s *mobilecore.Screen, direction string) (bool, error) {
	for _, n := range s.Visible() {
		if !n.Scrolling || (direction == "up" || direction == "down") && s.Row(n) {
			continue
		}
		// Inside the view's edges, as Scroll keeps.
		b, in := n.Bounds, 0.05
		area := appium.Area{Left: b.X + b.Width*in, Top: b.Y + b.Height*in, Width: b.Width * (1 - 2*in), Height: b.Height * (1 - 2*in)}
		var err error
		if d.dev != nil {
			_, err = d.session.Fling(ctx, area, direction)
		} else {
			err = d.session.Mobile(ctx, "flingGesture", map[string]any{
				"left": int(area.Left), "top": int(area.Top), "width": int(area.Width), "height": int(area.Height),
				"direction": direction,
			}, nil)
		}
		if err != nil {
			return false, err
		}
		// The view coasts after the fling (and a Compose view says it can go no further after
		// every one): it is at rest once two reads in a row agree.
		before := shown(s)
		last, still := before, 0
		for range 20 {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(150 * time.Millisecond):
			}
			after, err := d.Screen(ctx)
			if err != nil {
				return false, err
			}
			now := shown(after)
			if now != last {
				last, still = now, 0
			} else if still++; still >= 2 {
				break
			}
		}
		return last != before, nil
	}
	return false, nil
}

// HideKeyboard closes the keyboard when it shows, with Back, as a person does. While the input
// method shows, Android gives Back to it and the app does not get the key; so Back is pressed
// only then, or it would take the app a screen back.
func (d *running) HideKeyboard(ctx context.Context) (bool, error) {
	if d.dev == nil {
		shown, err := d.session.KeyboardShown(ctx)
		if err != nil || !shown {
			return false, err
		}
		if err := d.session.Mobile(ctx, "hideKeyboard", nil, nil); err != nil {
			return false, err
		}
		return true, nil
	}
	shown, err := d.keyboardShown(ctx)
	if err != nil || !shown {
		return false, err
	}
	if _, err := d.sdk.shell(ctx, d.dev.serial, "input", "keyevent", "KEYCODE_BACK"); err != nil {
		return false, err
	}
	// The keyboard slides away: what comes next (a scroll, a tap) waits until it has gone.
	for range 8 {
		if shown, err := d.keyboardShown(ctx); err != nil || !shown {
			return true, err
		}
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return true, nil
}

// keyboardShown is whether the input method shows, as the device's input method service says
// (mInputShown): the state in which Android gives Back to the keyboard. The input method's own
// mIsInputViewShown is not that: it stays true once a keyboard has shown and been closed
// (Android 13, 15 and 17), and a Back pressed for it leaves the app's screen.
func (d *running) keyboardShown(ctx context.Context) (bool, error) {
	out, err := d.sdk.shell(ctx, d.dev.serial, "dumpsys", "input_method")
	if err != nil {
		return false, err
	}
	return strings.Contains(out, "mInputShown=true"), nil
}

func (d *running) SystemBars(ctx context.Context) ([]mobilecore.Rect, error) {
	var bars map[string]json.RawMessage
	var err error
	if d.dev != nil {
		err = d.session.Command(ctx, http.MethodGet, "/appium/device/system_bars", nil, &bars)
	} else {
		err = d.session.Mobile(ctx, "getSystemBars", nil, &bars)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read where the device's system bars are: %w", err)
	}
	var width float64
	if win, err := d.session.Window(ctx); err == nil {
		width = win.Width
	}
	out, err := systemBars(bars, width)
	if err != nil {
		return nil, fmt.Errorf("cannot read where the device's system bars are: %w", err)
	}
	return out, nil
}

// systemBars are the bars a device reports, in its screen's pixels. An Appium server reports each
// as where it is ({"statusBar": {"visible": true, "x": 0, ...}}); the UiAutomator2 server, which
// axx drives directly, reports only the status bar's height ({"statusBar": 63}), a bar across the
// top of a screen width wide.
func systemBars(bars map[string]json.RawMessage, width float64) ([]mobilecore.Rect, error) {
	var out []mobilecore.Rect
	for name, raw := range bars {
		var height float64
		if json.Unmarshal(raw, &height) == nil {
			if height > 0 && name == "statusBar" {
				out = append(out, mobilecore.Rect{Width: width, Height: height})
			}
			continue
		}
		var b struct {
			Visible             bool
			X, Y, Width, Height float64
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, fmt.Errorf("the %s is %s", name, raw)
		}
		if b.Visible {
			out = append(out, mobilecore.Rect{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height})
		}
	}
	return out, nil
}

// Stream is the UiAutomator2 server's screen stream, which Appium forwards to the host; none
// for a farm's device.
func (d *running) Stream() string {
	if d.dev == nil || d.dev.mjpegPort == 0 {
		return ""
	}
	return "http://127.0.0.1:" + strconv.Itoa(d.dev.mjpegPort)
}

// ScreenKey is android- and the emulator's device (AVD), or the device's
// serial or the farm's device name.
func (d *running) ScreenKey() string {
	name := d.app.device
	if d.dev != nil && d.dev.avd != "" {
		name = d.dev.avd
	}
	if name == "" {
		name, _ = d.session.Capabilities["deviceName"].(string)
	}
	return "android-" + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, name)
}

// deviceStateName is the name of the state a device's state service says it is in: a folding
// phone's are CLOSED, HALF_OPENED and OPENED, and a phone that does not fold has one, DEFAULT.
var deviceStateName = regexp.MustCompile(`Committed state: DeviceState\{[^}]*name='([A-Z_]+)'`)

// Fold is how the device is folded, as its state service says (cmd device_state state): "closed"
// when it is shut and its outer screen shows, "half" when it is partly open, and "open" when it
// is unfolded. A device with no such service, or of another state (one that does not fold), says
// "".
func (d *running) Fold(ctx context.Context) (string, error) {
	if d.dev == nil {
		return "", nil
	}
	out, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "device_state", "state")
	if err != nil {
		return "", nil //nolint:nilerr // an Android without the service: a device that does not fold
	}
	return foldOf(out), nil
}

// Kind is what the device is, as Android says: a folding phone where its state service says it
// is folded one way or another (Fold); a tablet where its build says it is one
// (ro.build.characteristics, as a tablet's does) or where Android's own size class of its screen
// is large or extra large, which apps lay out by (its configuration: a Pixel Tablet's emulator
// says xlarge, and its build only "emulator"); a phone otherwise ("normal"). A device another
// Appium server drives says its screen's size and density, of which Android makes that class.
func (d *running) Kind(ctx context.Context) (string, error) {
	fold, err := d.Fold(ctx)
	if err != nil {
		return "", err
	}
	if fold != "" {
		return mobilecore.KindFoldable, nil
	}
	if d.dev == nil {
		var info struct {
			Size    string `json:"realDisplaySize"`
			Density int    `json:"displayDensity"`
		}
		if err := d.session.Mobile(ctx, "deviceInfo", nil, &info); err != nil {
			return "", fmt.Errorf("cannot ask the %s app's device what it is: %w", d.app.name, err)
		}
		var w, h int
		if _, err := fmt.Sscanf(info.Size, "%dx%d", &w, &h); err != nil || info.Density <= 0 {
			return "", fmt.Errorf("the %s app's device does not say what it is: its screen is %q at %d dpi", d.app.name, info.Size, info.Density)
		}
		return kindOfScreen(sizeClass(w, h, info.Density)), nil
	}
	chars, err := d.sdk.shell(ctx, d.dev.serial, "getprop", "ro.build.characteristics")
	if err == nil && slices.Contains(strings.Split(strings.TrimSpace(chars), ","), "tablet") {
		return mobilecore.KindTablet, nil
	}
	config, err := d.sdk.shell(ctx, d.dev.serial, "cmd", "activity", "get-config")
	if err != nil {
		return "", fmt.Errorf("cannot ask the %s app's device what it is: %w", d.app.name, err)
	}
	return kindOfScreen(configSizeClass(config)), nil
}

// ScreenSize is how large the device's screen is as it shows now, in metres: the frame of the
// display that is on, in pixels, over the pixels an inch of it has, as its display service says
// (the viewport it is active in: a folding phone's outer screen while it is shut, its inner one
// open). A device another Appium server drives says its screen's size and its density.
func (d *running) ScreenSize(ctx context.Context) ([2]float64, error) {
	if d.dev == nil {
		var info struct {
			Size    string `json:"realDisplaySize"`
			Density int    `json:"displayDensity"`
		}
		if err := d.session.Mobile(ctx, "deviceInfo", nil, &info); err != nil {
			return [2]float64{}, err
		}
		var w, h float64
		if _, err := fmt.Sscanf(info.Size, "%fx%f", &w, &h); err != nil || info.Density <= 0 {
			return [2]float64{}, fmt.Errorf("the %s app's device does not say how large its screen is: %q at %d dpi", d.app.name, info.Size, info.Density)
		}
		return [2]float64{w / float64(info.Density) * inch, h / float64(info.Density) * inch}, nil
	}
	out, err := d.sdk.shell(ctx, d.dev.serial, "dumpsys", "display")
	if err != nil {
		return [2]float64{}, err
	}
	return screenOf(out)
}

// inch is an inch, in metres.
const inch = 0.0254

// activeViewport is the display viewport that is on, in what `dumpsys display` prints: its
// pixels across and down (its logical frame, as the screen is turned) and its pixels an inch.
var activeViewport = regexp.MustCompile(`DisplayViewport\{type=INTERNAL, valid=true, isActive=true,[^}]*?xDpi=([0-9.]+), yDpi=([0-9.]+), logicalFrame=Rect\((-?\d+), (-?\d+) - (-?\d+), (-?\d+)\)`)

// screenOf is how large the screen that is on is, in metres, from what `dumpsys display` prints.
func screenOf(out string) ([2]float64, error) {
	m := activeViewport.FindStringSubmatch(out)
	if m == nil {
		return [2]float64{}, errors.New("the display service says no viewport is on")
	}
	n := make([]float64, 6)
	for i := range n {
		n[i], _ = strconv.ParseFloat(m[i+1], 64)
	}
	if n[0] <= 0 || n[1] <= 0 {
		return [2]float64{}, fmt.Errorf("the display service says the screen has %v by %v pixels an inch", n[0], n[1])
	}
	return [2]float64{(n[4] - n[2]) / n[0] * inch, (n[5] - n[3]) / n[1] * inch}, nil
}

// kindOfScreen is the kind of a device that does not fold, by Android's size class of its screen.
func kindOfScreen(class string) string {
	if class == "large" || class == "xlarge" {
		return mobilecore.KindTablet
	}
	return mobilecore.KindPhone
}

// configSizeClass is the size class of the screen in what `cmd activity get-config` prints: a
// qualifier of its config line, as resources name it ("config: en-rUS-ldltr-sw800dp-...-xlarge-
// notlong-..."); "" where the line has none.
func configSizeClass(out string) string {
	for line := range strings.Lines(out) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "config:")
		if !ok {
			continue
		}
		for q := range strings.SplitSeq(strings.TrimSpace(rest), "-") {
			if q == "small" || q == "normal" || q == "large" || q == "xlarge" {
				return q
			}
		}
	}
	return ""
}

// sizeClass is Android's size class of a screen of w by h pixels at dpi, as Android makes it of
// the screen's sides in density-independent pixels: extra large from 960 by 720, large from 640 by
// 480 (Configuration.screenLayout, which WindowManager sets).
func sizeClass(w, h, dpi int) string {
	long, short := max(w, h)*160/dpi, min(w, h)*160/dpi
	switch {
	case long >= 960 && short >= 720:
		return "xlarge"
	case long >= 640 && short >= 480:
		return "large"
	}
	return "normal"
}

// hinge is the angle of an emulator's hinge, in degrees, for each way a folding phone is left.
var hinge = map[string]string{"closed": "0", "half": "90", "open": "180"}

// foldWait is how long a phone has to say it is folded as its hinge was moved, and its app to
// be in front again.
const foldWait = 15 * time.Second

// FoldTo folds an emulator's folding phone, or opens it, by its hinge, as a hand does: the
// emulator's own sensor, which its state service follows. A phone that is shut locks, so the
// lock screen is dismissed (an emulator's has no code), and FoldTo returns once what was in
// front is in front again.
func (d *running) FoldTo(ctx context.Context, fold string) error {
	if d.dev == nil || !strings.HasPrefix(d.dev.serial, "emulator-") {
		return fmt.Errorf("the %s app's phone is no emulator's: axx folds the phone of an emulator of a folding phone, and a phone in the hand is folded by hand", d.app.name)
	}
	now, err := d.Fold(ctx)
	if err != nil {
		return err
	}
	switch now {
	case "":
		return fmt.Errorf("the %s app's phone does not fold: its emulator (%s) is of no folding phone. An AVD of one does, the Pixel Fold's say", d.app.name, d.dev.serial)
	case fold:
		return nil
	}
	return d.moveHinge(ctx, fold)
}

// moveHinge moves the emulator's hinge and waits for the phone to be as it was moved to.
func (d *running) moveHinge(ctx context.Context, fold string) error {
	serial := d.dev.serial
	front := ""
	if out, err := d.sdk.shell(ctx, serial, "dumpsys", "activity", "activities"); err == nil {
		front = resumedPackage(out)
	}
	if _, err := d.sdk.run(ctx, serial, "emu", "sensor", "set", "hinge-angle0", hinge[fold]); err != nil {
		return fmt.Errorf("the emulator's hinge: %w", err)
	}
	end := time.Now().Add(foldWait)
	wait := func(what string, ok func() bool) error {
		for !ok() {
			if time.Now().After(end) {
				return fmt.Errorf("the %s app's phone: %s, %s after its hinge was moved", d.app.name, what, foldWait)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
		return nil
	}
	got := ""
	if err := wait("it does not say it is "+fold, func() bool {
		got, _ = d.Fold(ctx)
		return got == fold
	}); err != nil {
		return fmt.Errorf("%w (it says %q)", err, got)
	}
	if _, err := d.sdk.shell(ctx, serial, "wm", "dismiss-keyguard"); err != nil {
		return err
	}
	if front == "" {
		return nil
	}
	return wait("what it had in front ("+front+") is not in front again", func() bool {
		out, err := d.sdk.shell(ctx, serial, "dumpsys", "activity", "activities")
		return err == nil && resumedPackage(out) == front
	})
}

// foldBack leaves a folding phone's emulator as the run found it: a scenario that folded it,
// or opened it, does not leave it so for the next.
func (d *running) foldBack(ctx context.Context) error {
	if d.dev == nil || !strings.HasPrefix(d.dev.serial, "emulator-") {
		return nil
	}
	if !d.dev.foldKnown {
		d.dev.fold, _ = d.Fold(ctx)
		d.dev.foldKnown = true
		return nil
	}
	if d.dev.fold == "" {
		return nil
	}
	if now, _ := d.Fold(ctx); now == d.dev.fold {
		return nil
	}
	if err := d.moveHinge(ctx, d.dev.fold); err != nil {
		return err
	}
	d.resets = append(d.resets, "fold "+d.dev.fold)
	return nil
}

// foldOf is how a device is folded, from what its state service printed.
func foldOf(printed string) string {
	m := deviceStateName.FindStringSubmatch(printed)
	if m == nil {
		return ""
	}
	switch m[1] {
	case "CLOSED":
		return "closed"
	case "HALF_OPENED":
		return "half"
	case "OPENED":
		return "open"
	}
	return ""
}

func (d *running) Describe() map[string]any {
	out := map[string]any{"app": d.pkg, "resets": d.resets}
	if d.dev != nil {
		out["device"] = d.dev.serial
		if d.dev.avd != "" {
			out["avd"] = d.dev.avd
		}
		out["lease"] = "this scenario's own"
	} else {
		out["appium"] = d.app.server
	}
	return out
}

// Stop ends the session and gives the device back to its pool. On a device of
// the pool, the session stays: ending one stops the UiAutomator2 server with
// it, and the next scenario's session replaces it.
func (d *running) Stop(bool) error {
	var err error
	if d.session != nil && d.dev == nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		err = d.session.Delete(ctx)
	}
	// The app ends with its scenario: left running, it goes on with what it was doing until the
	// next scenario on its emulator starts it afresh, and takes the machine's processors from the
	// scenarios running beside it.
	if d.dev != nil && d.pkg != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_, _ = d.sdk.shell(ctx, d.dev.serial, "am", "force-stop", d.pkg)
		cancel()
	}
	d.releaseDevice()
	return err
}

func (d *running) releaseDevice() {
	d.hideCamera()
	if d.stopFeed != nil {
		d.stopFeed()
		d.stopFeed = nil
	}
	if d.pool != nil && d.dev != nil {
		d.pool.release(d.dev)
		d.dev = nil
	}
}

// locationTags are the system's log tags of where the phone is: the location service, and the
// GNSS behind it, which an app's location fixes come through.
var locationTags = []string{"LocationManagerService", "LocationManager", "GnssLocationProvider", "GnssManager", "GnssHal", "Gnss", "gnss", "FusedLocation", "LocationProvider"}

var packageUID = regexp.MustCompile(`uid:(\d+)`)

// AppLog is what the device logged of the app since the scenario reset it: the app's own lines
// (its user id's), then the system's lines that name it or are of where the phone is.
func (d *running) AppLog(ctx context.Context) string {
	if d.resetAt.IsZero() || d.pkg == "" {
		return ""
	}
	since := strconv.FormatInt(d.resetAt.Unix(), 10) + ".000"
	var b strings.Builder
	if out, err := d.sdk.shell(ctx, d.dev.serial, "pm", "list", "packages", "-U", d.pkg); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if m := packageUID.FindStringSubmatch(l); m != nil && strings.HasPrefix(strings.TrimSpace(l), "package:"+d.pkg+" ") {
				if app, err := d.sdk.run(ctx, d.dev.serial, "logcat", "-d", "-v", "threadtime", "-T", since, "--uid="+m[1]); err == nil {
					fmt.Fprintf(&b, "--- the %s app's own log (%s, uid %s):\n%s\n", d.app.name, d.pkg, m[1], tail(app, 1500))
				}
				break
			}
		}
	}
	tags, of := locationTags, "and of where the phone is"
	if len(d.app.documents) > 0 {
		tags, of = append(slices.Clone(locationTags), mediaTags...), "of where the phone is, and of the media store"
	}
	sys, err := d.sdk.run(ctx, d.dev.serial, "logcat", "-d", "-v", "threadtime", "-b", "main,system,crash", "-T", since)
	if err == nil {
		var kept []string
		for _, l := range strings.Split(sys, "\n") {
			if strings.Contains(l, d.pkg) || slices.ContainsFunc(tags, func(t string) bool { return strings.Contains(l, " "+t) }) {
				kept = append(kept, l)
			}
		}
		fmt.Fprintf(&b, "--- the system's log of it, %s:\n%s\n", of, tail(strings.Join(kept, "\n"), 1500))
	}
	if len(d.app.documents) > 0 {
		b.WriteString(d.downloadsNow(ctx))
	}
	return b.String()
}

// mediaTags are the system's log tags of the media store, which the system's file picker lists
// Downloads from: its provider, and its scanner.
var mediaTags = []string{"MediaProvider", "ModernMediaScanner", "MediaServiceV2", "MediaScanner"}

// downloadsNow is what the device has in Downloads, on its storage and in the media store: of a
// scenario that picks documents there, which failed. The file picker lists what the media store
// has, and a document it lacks (the first ones pushed to a fresh emulator, now and then) shows
// which of the two lost it.
func (d *running) downloadsNow(ctx context.Context) string {
	var b strings.Builder
	say := func(title, out string, err error) {
		if err != nil {
			out = err.Error()
		}
		fmt.Fprintf(&b, "--- %s:\n%s\n", title, out)
	}
	out, err := d.sdk.shell(ctx, d.dev.serial, "ls -la "+q(downloadsDir))
	say("the files in the device's Downloads ("+downloadsDir+")", out, err)
	where := q("_data LIKE '%/Download/%'")
	for _, uri := range []string{"content://media/external/file", "content://media/external/downloads"} {
		out, err := d.sdk.shell(ctx, d.dev.serial, "content query --uri "+uri+" --projection _id:_display_name:_data:_size:date_modified --where "+where)
		say("the media store's rows of Downloads ("+uri+")", out, err)
	}
	return b.String()
}

// tail is a log's last n lines.
func tail(log string, n int) string {
	lines := strings.Split(strings.TrimRight(log, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
