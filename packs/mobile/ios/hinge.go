package mobileios

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// A folding iPhone's simulator has two screens of its own, an outer one and an inner one, and
// XCTest lists both as on whichever shows, with the outer one its main screen: WebDriverAgent
// films, screenshots and measures that one unless told another (its currentDisplayId), and it is
// black while the phone is open. How the phone is folded is said by iOS to an app that asks
// (UIHingeInteraction, iOS 27.1); axx's library asks in the simulator's SpringBoard
// (library/hinge.m), and says it in a file, with the number of the screen SpringBoard has on then,
// once it is done switching them: the outer one while the phone is shut, the inner one while it
// is partly or wholly open.

// hingeOf is how the simulator's folding iPhone is folded, as the SpringBoard that runs now said
// last: "closed", "half" or "open"; "" while it has said nothing.
func hingeOf(udid string) string {
	fold, _ := hingeAndScreen(udid)
	return fold
}

// hingeAndScreen is hingeOf, with the number of the screen SpringBoard said it has on then, as
// WebDriverAgent numbers them: 0 where it did not say (a library of an earlier axx).
func hingeAndScreen(udid string) (string, int64) {
	data, err := os.ReadFile(filepath.Join(springboardStatuses(), udid+".hinge"))
	if err != nil {
		return "", 0
	}
	f := strings.Fields(string(data))
	if len(f) < 2 {
		return "", 0
	}
	pid, err := strconv.Atoi(f[0])
	if err != nil || !alive(pid) {
		return "", 0 // a SpringBoard of an earlier boot, or one started again since
	}
	var screen int64
	if len(f) > 2 {
		screen, _ = strconv.ParseInt(f[2], 10, 64)
	}
	return f[1], screen
}

// alive is whether a process runs: a simulator's processes are the Mac's.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// hingeWait is how long a folding iPhone's SpringBoard is waited for to say how the phone is
// folded: started again with axx's library as the simulator is leased, it hears the hinge
// seconds after. A variable, for tests.
var hingeWait = 15 * time.Second

// hinge is how the simulator's folding iPhone is folded, waiting for its SpringBoard to say it.
func (d *device) hinge(ctx context.Context) (string, error) {
	for deadline := time.Now().Add(hingeWait); ; {
		if fold := hingeOf(d.udid); fold != "" {
			return fold, nil
		}
		if !time.Now().Before(deadline) {
			why := springboardStatus(d.udid)
			if why == "" {
				why = "axx's library is not in it"
			}
			return "", fmt.Errorf("the %s simulator's SpringBoard did not say how its phone is folded in %s (%s)", d.name, hingeWait, why)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// wdaScreen is a screen as WebDriverAgent lists it (/wda/screens).
type wdaScreen struct {
	DisplayID int64 `json:"displayId"`
	IsMain    bool  `json:"isMain"`
	// Bounds is how large it is, in pixels, and Scale how many pixels a point is.
	Bounds struct{ Width, Height float64 } `json:"bounds"`
	Scale  float64                         `json:"scale"`
}

// screenFor is the screen of a folding iPhone that shows while it is folded so: its main screen,
// the outer one, while it is shut; the other while it is partly or wholly open.
func screenFor(screens []wdaScreen, fold string) (wdaScreen, error) {
	for _, s := range screens {
		if s.IsMain == (fold == "closed") {
			return s, nil
		}
	}
	return wdaScreen{}, fmt.Errorf("WebDriverAgent lists no screen that shows while the phone is %s: %+v", fold, screens)
}

// show has WebDriverAgent film, screenshot and measure the screen that shows while the phone is
// folded so, once the app in front is laid out on it (laidOut): iOS lights a folding iPhone's
// other screen a moment after the hinge got there (0.2 seconds after it said the phone is open, on
// iOS 27.2), and a screen filmed before is black. A session starts on the main screen.
func (d *running) show(ctx context.Context, fold string) error {
	d.screenMu.Lock()
	defer d.screenMu.Unlock()
	screen, err := d.screenOf(ctx, fold)
	if err != nil {
		return err
	}
	if d.screen == screen.DisplayID {
		return nil
	}
	if err := d.laidOut(ctx, screen); err != nil {
		return err
	}
	return d.switchTo(ctx, screen)
}

// screenOf is the screen that shows while the phone is folded so: the one SpringBoard said it has
// on, as it said the phone is folded so, or else the one that goes with the fold (screenFor);
// d.screenMu is held.
func (d *running) screenOf(ctx context.Context, fold string) (wdaScreen, error) {
	// A phone's screens are what they are for as long as the session lasts: listed once.
	if d.screens == nil {
		var screens []wdaScreen
		if err := d.session.ServerCommand(ctx, http.MethodGet, "/wda/screens", nil, &screens); err != nil {
			return wdaScreen{}, fmt.Errorf("cannot list the phone's screens: %w", err)
		}
		d.screens = screens
	}
	screen, err := screenFor(d.screens, fold)
	if err != nil {
		return wdaScreen{}, err
	}
	if said, on := hingeAndScreen(d.dev.udid); said == fold && on != 0 {
		for _, s := range d.screens {
			if s.DisplayID == on {
				screen = s
			}
		}
	}
	return screen, nil
}

// switchTo has WebDriverAgent film, screenshot and measure a screen; d.screenMu is held.
func (d *running) switchTo(ctx context.Context, screen wdaScreen) error {
	if d.screen == screen.DisplayID {
		return nil
	}
	if err := d.session.Settings(ctx, map[string]any{"currentDisplayId": screen.DisplayID}); err != nil {
		return fmt.Errorf("cannot have WebDriverAgent show the phone's screen %d: %w", screen.DisplayID, err)
	}
	d.screen = screen.DisplayID
	return nil
}

// folds is whether the simulator's device is a folding iPhone: one with two screens of its own.
// Asked of simctl once, as a simulator's device does not change.
func (d *device) folds(ctx context.Context) (bool, error) {
	d.foldsMu.Lock()
	defer d.foldsMu.Unlock()
	if d.twoScreens != nil {
		return *d.twoScreens, nil
	}
	out, err := d.set.simctl(ctx, "io", d.udid, "enumerate")
	if err != nil {
		return false, err
	}
	two := len(ownScreens(out)) >= 2
	d.twoScreens = &two
	return two, nil
}

// followHinge has WebDriverAgent show the screen that shows, from the scenario's start and as the
// phone is folded in Device Hub while it runs, until the scenario's device stops; on a folding
// iPhone, and nothing on any other device.
func (d *running) followHinge(ctx context.Context) error {
	if d.dev == nil {
		return nil
	}
	folds, err := d.dev.folds(ctx)
	if err != nil || !folds {
		return err
	}
	fold, err := d.dev.hinge(ctx)
	if err == nil {
		err = d.show(ctx, fold)
	}
	follow, stop := context.WithCancel(context.WithoutCancel(ctx))
	d.stopFollow = stop
	go func() {
		// Soon after the hinge moved: the screen that showed before is dark meanwhile.
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-follow.Done():
				return
			case <-t.C:
			}
			// Tried once for each change: what fails is tried again as the fold is asked (Fold).
			if now := hingeOf(d.dev.udid); now != "" && now != fold {
				fold = now
				_ = d.show(follow, now)
			}
		}
	}()
	return err
}

// foldNotification asks the simulator's SpringBoard to move the hinge as its request file says
// (library/hinge.m).
const foldNotification = "com.nimbusxr.axx.fold"

// foldWait is how long a folding iPhone has to say it is folded as its hinge was moved, and its
// app to be laid out on the screen that shows then; a variable, for tests.
var foldWait = 15 * time.Second

// moveHinge folds the simulator's folding iPhone, or opens it, as Device Hub does: axx's library
// in SpringBoard moves its hinge (library/hinge.m), and iOS shows the screen that goes with it and
// tells the apps. It returns once the phone says it is folded so.
func (d *device) moveHinge(ctx context.Context, fold string) error {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	nonce := hex.EncodeToString(b)
	dir := springboardStatuses()
	done := filepath.Join(dir, d.udid+".fold-done")
	_ = os.Remove(done)
	if err := os.WriteFile(filepath.Join(dir, d.udid+".fold"), []byte(nonce+" "+fold+"\n"), 0o644); err != nil {
		return err
	}
	if _, err := d.set.simctl(ctx, "spawn", d.udid, "notifyutil", "-p", foldNotification); err != nil {
		return fmt.Errorf("cannot notify the simulator: %w", err)
	}
	how, ok, err := waitLibrary(ctx, done, nonce, foldWait)
	switch {
	case err != nil:
		return err
	case !ok:
		why := springboardStatus(d.udid)
		if why == "" {
			why = "axx's library is not in it"
		}
		return fmt.Errorf("the %s simulator's SpringBoard did not move the phone's hinge in %s (%s)", d.name, foldWait, why)
	case how != "ok":
		return fmt.Errorf("the %s simulator's phone cannot be folded: %s", d.name, how)
	}
	for deadline := time.Now().Add(foldWait); hingeOf(d.udid) != fold; {
		if time.Now().After(deadline) {
			return fmt.Errorf("the %s simulator's phone does not say it is %s, %s after its hinge was moved (it says %q)", d.name, fold, foldWait, hingeOf(d.udid))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// FoldTo folds the simulator's folding iPhone, or opens it, by its hinge (moveHinge), and
// returns once WebDriverAgent shows the screen that shows then and the app in front is laid out
// on it. Neither a phone that does not fold, nor a farm's, is folded by a step.
func (d *running) FoldTo(ctx context.Context, fold string) error {
	if d.dev == nil {
		return fmt.Errorf("the %s app's phone is a device farm's: axx folds the folding iPhone of an iOS Simulator, and a phone in the hand is folded by hand", d.app.name)
	}
	folds, err := d.dev.folds(ctx)
	if err != nil {
		return err
	}
	if !folds {
		return fmt.Errorf("the %s app's phone does not fold: its simulator (%s) is of no folding iPhone. An iPhone Duo's does", d.app.name, d.dev.name)
	}
	now, err := d.dev.hinge(ctx)
	if err != nil {
		return err
	}
	d.screenMu.Lock()
	screen, err := d.screenOf(ctx, fold)
	// What films the phone is on the screen it moves to from before the hinge moves: the step
	// leaves the frames out of the picture meanwhile (foldingScreen, in mobile-core), and none of
	// the screen before comes after it, late, as WebDriverAgent sends a frame a moment after it
	// took it.
	if err == nil && now != fold {
		err = d.switchTo(ctx, screen)
	}
	d.screenMu.Unlock()
	if err != nil {
		return err
	}
	if now != fold {
		if err := d.dev.moveHinge(ctx, fold); err != nil {
			return err
		}
	}
	if err := d.laidOut(ctx, screen); err != nil {
		return err
	}
	return d.show(ctx, fold)
}

// laidOut waits for the app in front, where it is, to be laid out on a screen: its window as
// large as the screen, in points, which a folding iPhone's app is once iOS moved it to the screen
// that shows as the phone was opened or shut.
func (d *running) laidOut(ctx context.Context, screen wdaScreen) error {
	if state, err := d.state(ctx); err != nil || state != runningForeground {
		return nil //nolint:nilerr // an app not in front is laid out as it comes to the front
	}
	scale := max(screen.Scale, 1)
	sw, sh := screen.Bounds.Width/scale, screen.Bounds.Height/scale
	same := func(a, b float64) bool { return a-b < 1 && b-a < 1 }
	var w appium.Rect
	for deadline := time.Now().Add(foldWait); ; {
		var err error
		w, err = d.session.Window(ctx)
		if err == nil && (same(w.Width, sw) && same(w.Height, sh) || same(w.Width, sh) && same(w.Height, sw)) {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return fmt.Errorf("the %s app's window, %s after its phone was folded: %w", d.app.name, foldWait, err)
			}
			return fmt.Errorf("the %s app is not laid out on the screen that shows, %s after its phone was folded so: its window is %vx%v, the screen %vx%v", d.app.name, foldWait, w.Width, w.Height, sw, sh)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// foldBack leaves a folding iPhone's simulator as the run found it: a scenario that folded it, or
// opened it, does not leave it so for the next (Stop folds it back as the scenario ends, and this,
// as the next starts, after one that did not end). What the run found is what SpringBoard said the
// first time a scenario had the simulator; one that said nothing (axx's library not in it) is
// left as it is.
func (d *running) foldBack(ctx context.Context) error {
	folds, err := d.dev.folds(ctx)
	if err != nil || !folds {
		return err
	}
	if !d.dev.foldKnown {
		d.dev.fold, _ = d.dev.hinge(ctx)
		d.dev.foldKnown = true
		return nil
	}
	if d.dev.fold == "" || hingeOf(d.dev.udid) == d.dev.fold {
		return nil
	}
	if err := d.dev.moveHinge(ctx, d.dev.fold); err != nil {
		return err
	}
	d.resets = append(d.resets, "fold "+d.dev.fold)
	return nil
}
