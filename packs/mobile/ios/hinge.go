package mobileios

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// A folding iPhone's simulator has two screens of its own, an outer one and an inner one, and
// XCTest lists both as on whichever shows, with the outer one its main screen: WebDriverAgent
// films, screenshots and measures that one unless told another (its currentDisplayId), and it is
// black while the phone is open. How the phone is folded is said by iOS to an app that asks
// (UIHingeInteraction, iOS 27.1); axx's library asks in the simulator's SpringBoard
// (library/hinge.m), and says it in a file. The screen that shows follows: the outer one while the
// phone is shut, the inner one while it is partly or wholly open.

// hingeOf is how the simulator's folding iPhone is folded, as the SpringBoard that runs now said
// last: "closed", "half" or "open"; "" while it has said nothing.
func hingeOf(udid string) string {
	data, err := os.ReadFile(filepath.Join(springboardStatuses(), udid+".hinge"))
	if err != nil {
		return ""
	}
	id, fold, _ := strings.Cut(strings.TrimSpace(string(data)), " ")
	pid, err := strconv.Atoi(id)
	if err != nil || !alive(pid) {
		return "" // a SpringBoard of an earlier boot, or one started again since
	}
	return fold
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
}

// screenFor is the screen of a folding iPhone that shows while it is folded so: its main screen,
// the outer one, while it is shut; the other while it is partly or wholly open.
func screenFor(screens []wdaScreen, fold string) (int64, error) {
	for _, s := range screens {
		if s.IsMain == (fold == "closed") {
			return s.DisplayID, nil
		}
	}
	return 0, fmt.Errorf("WebDriverAgent lists no screen that shows while the phone is %s: %+v", fold, screens)
}

// show has WebDriverAgent film, screenshot and measure the screen that shows while the phone is
// folded so. A session starts on the main screen.
func (d *running) show(ctx context.Context, fold string) error {
	d.screenMu.Lock()
	defer d.screenMu.Unlock()
	var screens []wdaScreen
	if err := d.session.ServerCommand(ctx, http.MethodGet, "/wda/screens", nil, &screens); err != nil {
		return fmt.Errorf("cannot list the phone's screens: %w", err)
	}
	id, err := screenFor(screens, fold)
	if err != nil {
		return err
	}
	if d.screen == id {
		return nil
	}
	if err := d.session.Settings(ctx, map[string]any{"currentDisplayId": id}); err != nil {
		return fmt.Errorf("cannot have WebDriverAgent show the phone's screen %d: %w", id, err)
	}
	d.screen = id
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
		t := time.NewTicker(250 * time.Millisecond)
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
