package mobilecore

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/secrets"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// App is a mobile app a scenario registered: an Android or an iOS app, which
// its platform's pack runs.
type App struct {
	Name     string
	Platform Platform
}

// Platform runs an app: the Android or iOS pack.
type Platform interface {
	// Kind is the platform, as registrations name it: android or ios.
	Kind() string
	// RunsHere is whether this machine can run the app: an iOS simulator
	// needs a Mac, a device farm does not.
	RunsHere() bool
	// Start leases a device for the scenario, resets the app and what it can
	// see on it, and starts a session of the app, which the scenario then has
	// until it ends.
	Start(sc *core.Scenario) (Device, error)
}

// Device is an app running on the device its scenario leased.
type Device interface {
	Session() *appium.Session
	// Screen reads what the app shows.
	Screen(ctx context.Context) (*Screen, error)
	// Launch brings the app to the front, started afresh if it was not
	// running; Restart stops and starts it; Background sends it to the
	// background.
	Launch(ctx context.Context) error
	Restart(ctx context.Context) error
	Background(ctx context.Context) error
	// OpenLink opens a link in the app, as tapping it elsewhere would.
	OpenLink(ctx context.Context, url string) error
	// HideKeyboard closes the on-screen keyboard when it shows, as a person does to reach what
	// it covers, and reports whether it did.
	HideKeyboard(ctx context.Context) (bool, error)
	// ScrollToShow scrolls until the control of that name shows: n is the node the screen has
	// for it, out of view, or nil when the screen does not list what it does not show. It reports
	// whether it could.
	ScrollToShow(ctx context.Context, n *Node, name string) (bool, error)
	// Swipe swipes the whole screen in a direction: up, down, left or right.
	Swipe(ctx context.Context, direction string) error
	// Scroll scrolls the screen's scrollable content one screenful toward
	// direction, and reports whether it moved.
	Scroll(ctx context.Context, direction string) (bool, error)
	// ScrollRow scrolls a row that scrolls sideways (chips, a carousel) toward direction, left
	// or right, by about its width, and reports whether it moved.
	ScrollRow(ctx context.Context, row *Node, direction string) (bool, error)
	// OpenNotifications shows the device's notifications over the app, until
	// they are closed again.
	OpenNotifications(ctx context.Context) (Notifications, error)
	// SystemBars are where the device's own bars are, which its screenshots
	// leave out: the status bar with its clock, the navigation bar.
	SystemBars(ctx context.Context) ([]Rect, error)
	// ScreenKey tells screenshots of this device apart from others', like
	// android-parcels-pixel.
	ScreenKey() string
	// Stream is the device's screen as Appium streams it (MJPEG: WebDriverAgent's on iOS, the
	// UiAutomator2 server's on Android), which traces and videos show; "" when it has none.
	Stream() string
	// Files are the app's files at a path in its sandbox, on the device.
	Files(ctx context.Context, path string) (core.Files, error)
	// Describe is the device and app for a failed scenario's context.
	Describe() map[string]any
	// Stop ends the session and gives the device back; failed tells whether
	// the scenario failed.
	Stop(failed bool) error
}

// Folding is a device that says whether it folds: a folding phone has two
// screens, an outer one that shows while it is shut and an inner one across
// its two halves.
type Folding interface {
	// Fold is how the device is folded now: "closed" (its outer screen
	// shows), "half" (partly open, its inner screen showing) or "open"
	// (unfolded flat), and "" for a device that does not fold.
	Fold(ctx context.Context) (string, error)
}

// The kinds of device, as a device says what it is (Kinded), each a surface
// of its own in a demo: a phone, a tablet, a phone that folds.
const (
	KindPhone    = "phone"
	KindTablet   = "tablet"
	KindFoldable = "foldable"
)

// Kinded is a device that says what it is, as its platform tells it: never
// from the shape of its screenshots.
type Kinded interface {
	// Kind is KindPhone, KindTablet or KindFoldable.
	Kind(ctx context.Context) (string, error)
}

// Measured is a device that says how large its screen is, which a demo draws
// the hand beside it by: a wide folding phone is shorter than a phone.
type Measured interface {
	// ScreenSize is its screen's width and height as it shows now, in
	// metres: its pixels, over how many of them make an inch on it.
	ScreenSize(ctx context.Context) ([2]float64, error)
}

// Cornered is a device that says how round its screen's corners are, which a
// demo draws its screen by: an iPhone Duo's outer screen is nearly square at
// its spine.
type Cornered interface {
	// ScreenCorners is the radii of the corners of the screen that shows now,
	// in metres: upper left, upper right, lower right, lower left, as the
	// device stands upright.
	ScreenCorners(ctx context.Context) ([4]float64, error)
}

// kindOf is what a device says it is, a phone where it says nothing.
func kindOf(ctx context.Context, d Device) string {
	if k, ok := d.(Kinded); ok {
		if kind, err := k.Kind(ctx); err == nil && kind != "" {
			return kind
		}
	}
	return KindPhone
}

// Folder is a folding phone a step folds and opens: an emulator's, whose
// hinge the pack moves.
type Folder interface {
	// FoldTo leaves the device "closed", "half" (partly open) or "open", as
	// Fold names them, with the app it had in front in front again: a phone
	// that is shut locks, and a person who goes on with it unlocks it.
	FoldTo(ctx context.Context, fold string) error
}

// outOfViewer is a device whose driver finds a control a selector names when the screen has it
// out of view, and does not bring it into view to use it: OutOfView says so of a control, and a
// step that uses one scrolls to it first. A driver that has lost the control since it found it
// cannot say, and OutOfView fails: a control is never taken for in view because its driver
// could not be asked.
type outOfViewer interface {
	OutOfView(ctx context.Context, el *appium.Element) (bool, error)
}

// Register adds a platform's app to the scenario's apps, which app-core
// keeps: one app runs on one platform in a scenario. The app is known by its
// name as its registration's step got it, which is the name every other step
// gets for it too, as axx expands a feature's values before a step runs: the
// scenario's devices, routes and recordings are by that one name.
func Register(sc *core.Scenario, app *App) error {
	if err := appcore.Register(sc, &appcore.App{Name: app.Name, Platform: app.Platform.Kind(), Family: family{}, Data: app},
		app.Platform.RunsHere()); err != nil {
		return err
	}
	if app.Platform.RunsHere() {
		scenarioPhones.Of(sc).add(app.Name)
	}
	return nil
}

// mobileApp is the scenario's app of the name, which must be a mobile app.
func mobileApp(sc *core.Scenario, name string) (*App, error) {
	a, err := appcore.Get(sc, name)
	if err != nil {
		return nil, err
	}
	m, ok := a.Data.(*App)
	if !ok {
		return nil, fmt.Errorf("the %s app runs on %s: this step is for apps on phones", name, a.Platform)
	}
	return m, nil
}

// running is the scenario's apps that run, each on its device.
type running struct {
	mu      sync.Mutex
	devices map[string]Device
	order   []string
}

var scenarioRunning = core.NewStateKey(Name+"/running", func(sc *core.Scenario) *running {
	r := &running{devices: map[string]Device{}}
	sc.Describe(Name, func() any { return r.describe(sc) })
	return r
}, stopAll)

func (r *running) describe(sc *core.Scenario) any {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]any{}
	for name, d := range r.devices {
		out[name] = d.Describe()
	}
	return secrets.Mask(sc, fmt.Sprint(out))
}

func stopAll(sc *core.Scenario, r *running) error {
	if sc.Status() == "failed" {
		attachAppLogs(sc, r)
	}
	finishRecordings(sc, r)
	r.mu.Lock()
	defer r.mu.Unlock()
	var errs []error
	for _, name := range r.order {
		if err := r.devices[name].Stop(sc.Status() == "failed"); err != nil {
			errs = append(errs, fmt.Errorf("the %s app: %w", name, err))
		}
	}
	r.devices = map[string]Device{}
	r.order = nil
	if len(errs) > 0 {
		return fmt.Errorf("stopping the mobile apps: %v", errs)
	}
	return nil
}

// device is the named app's device: started if start is true and it is not
// running yet.
func device(sc *core.Scenario, name string, start bool) (Device, error) {
	app, err := mobileApp(sc, name)
	if err != nil {
		return nil, err
	}
	r := scenarioRunning.Of(sc)
	r.mu.Lock()
	d, ok := r.devices[name]
	r.mu.Unlock()
	if ok {
		return d, nil
	}
	if !start {
		return nil, fmt.Errorf("the %s app is not running: launch it with \"the %s app is launched\", or open it with a link", name, name)
	}
	d, err = app.Platform.Start(sc)
	if err != nil {
		return nil, secrets.Hide(sc, err)
	}
	r.mu.Lock()
	r.devices[name] = d
	r.order = append(r.order, name)
	r.mu.Unlock()
	startRecording(sc, name, d)
	return d, nil
}

// appLog is a device that keeps a log of its app: what the app, and the system about it, logged
// since the scenario reset it.
type appLog interface {
	AppLog(ctx context.Context) string
}

// attachAppLogs attaches what each device logged of its app, as a failed scenario ends: what
// the screen showed is in its trace and video, and what the app did behind it (a request, a
// location fix that never came) is here.
func attachAppLogs(sc *core.Scenario, r *running) {
	r.mu.Lock()
	devices := make(map[string]Device, len(r.devices))
	for name, d := range r.devices {
		devices[name] = d
	}
	order := slices.Clone(r.order)
	r.mu.Unlock()
	for _, name := range order {
		l, ok := devices[name].(appLog)
		if !ok {
			continue
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(sc.Context()), 30*time.Second)
		log := l.AppLog(ctx)
		cancel()
		if log != "" {
			sc.Attach("text/plain", []byte(secrets.Mask(sc, log)), "what the device of the "+name+" app logged of it")
		}
	}
}
