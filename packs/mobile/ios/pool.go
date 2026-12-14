package mobileios

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/filelock"
	"github.com/nimbusxr/axx/internal/npm"
	"github.com/nimbusxr/axx/internal/proc"
)

// device is a simulator of a pool: a clone axx made for the run, or one the
// registration names by its UDID. One scenario at a time has it.
type device struct {
	set       simSet // the set it is in
	udid      string
	name      string // the simulator's name
	source    string // the simulator it is a clone of
	version   string // its iOS version, like 18.1
	made      bool   // axx made it for the run, and deletes it at the end
	booted    bool   // axx booted it, and shuts it down at the end
	kept      bool   // kept booted for the next run (packs.mobile-ios.keep)
	unlock    func() // gives up the kept simulator to other runs
	wdaPort   int    // WebDriverAgent's port on the Mac
	mjpegPort int    // WebDriverAgent's screen stream's port
	media     bool   // a scenario put photos in its library, which nothing takes out

	foldsMu    sync.Mutex
	twoScreens *bool // whether it is a folding iPhone, once asked (folds)
	// fold is how a folding iPhone was folded when the run's first scenario had it, which each
	// scenario's reset leaves it as again (foldBack); foldKnown once that was asked.
	fold      string
	foldKnown bool
}

// pool is the simulators of one kind the run has: a clone for each worker,
// deleted when the run ends. For a device type, like iPhone 16, it clones
// axx's own simulator of it: made and booted once to set it up, then kept in
// axx's cache for the runs after, as no scenario ever runs on it. For a
// simulator the project set up, it clones that one. A UDID names a simulator
// the pool uses as it is. A scenario leases a simulator for its whole run,
// and gives it back at its end.
type pool struct {
	suite *core.Suite
	name  string // as the registration names it
	key   string // for screenshots: the device type and iOS version, or the simulator
	max   int
	boot  time.Duration

	// What the pool's simulators are: clones of a simulator in set (axx's
	// own of a device type and runtime, or the project's), or one simulator
	// to use as it is.
	set                      simSet
	typeID, runtime, version string
	template                 string // the name of axx's simulator of the device type
	source                   *simDevice
	own                      *simDevice
	prepare                  sync.Mutex // one worker at a time makes the template
	// watch: a person watches the run, so its simulators are shown in Device
	// Hub. keep: they are kept booted, in Xcode's set, for the next run.
	watch, keep bool

	mu      sync.Mutex
	free    []*device
	all     []*device
	starts  int
	changed chan struct{}
	closed  bool
}

// madeRE names the simulators axx makes for a run: axx-<pid>-<n> <what>, so
// that a run that was killed leaves simulators the next run can tell are its
// own.
var (
	madeRE = regexp.MustCompile(`^axx-(\d+)-\d+ `)
	made   atomic.Int64
)

// poolFor is the run's pool of the simulators device names.
func poolFor(sc *core.Scenario, device string) (*pool, error) {
	s := sc.Suite()
	return core.Cached(s, Name+"/pool/"+device, func() (*pool, error) {
		cfg, err := settingsFor(s)
		if err != nil {
			return nil, err
		}
		ctx := sc.Context()
		sims, err := simulators(ctx, "")
		if err != nil {
			return nil, err
		}
		own, err := axxSet()
		if err != nil {
			return nil, err
		}
		sweep(ctx, s, own)
		watching, _ := s.Watching()
		p := &pool{suite: s, name: device, max: cfg.devices, boot: cfg.bootTimeout, watch: watching, keep: watching || cfg.keep, changed: make(chan struct{})}
		if err := p.resolve(ctx, sims); err != nil {
			return nil, err
		}
		s.OnClose(func(context.Context) error { return p.close() })
		return p, nil
	})
}

// resolve finds what the pool's simulators are: a UDID's simulator, a
// device type, or a simulator of that name.
func (p *pool) resolve(ctx context.Context, sims []simDevice) error {
	if isUDID(p.name) {
		d, ok := findUDID(sims, p.name)
		if !ok {
			return fmt.Errorf("no simulator of Xcode's is %s (xcrun simctl list devices lists them)", p.name)
		}
		p.own, p.max, p.key = &d, 1, d.Name
		p.version = versionOf(d.runtime)
		return nil
	}
	name, ios := splitDevice(p.name)
	rts, err := iosRuntimes(ctx)
	if err != nil {
		return err
	}
	types, err := deviceTypes(ctx)
	if err != nil {
		return err
	}
	for _, t := range types {
		if !strings.EqualFold(t.Name, name) {
			continue
		}
		rt, ok := pickRuntime(rts, ios, t.Identifier)
		if !ok {
			return fmt.Errorf("no %s runtime for %s simulators is in Xcode; it has: %s", cmp.Or(ios, "iOS"), t.Name, runtimeNames(rts))
		}
		p.typeID, p.runtime, p.version = t.Identifier, rt.Identifier, rt.Version
		p.key = t.Name + "-" + rt.Name
		p.set, p.template = axxSetOf(), t.Name+", "+rt.Name
		return nil
	}
	// A simulator the project set up: the pool clones it.
	var found []simDevice
	for _, d := range sims {
		if d.Name == name && !madeRE.MatchString(d.Name) && (ios == "" || strings.EqualFold(runtimeName(d.runtime), ios)) {
			found = append(found, d)
		}
	}
	switch len(found) {
	case 0:
		var names []string
		for _, t := range types {
			names = append(names, t.Name)
		}
		return fmt.Errorf("%q is no simulator and no device type of Xcode's: name a device type, like iPhone 16 or iPhone 16, iOS 18.1 (Xcode has %s), a simulator's name, or its UDID", p.name, strings.Join(names, ", "))
	case 1:
		p.source, p.version, p.key = &found[0], versionOf(found[0].runtime), found[0].Name
		return nil
	}
	return fmt.Errorf("%d simulators of Xcode's are named %q: name its iOS version too, like %s, iOS %s, or its UDID", len(found), name, name, versionOf(found[0].runtime))
}

// deviceType is the device type of the pool's simulators, like
// com.apple.CoreSimulator.SimDeviceType.iPad-Pro-11-inch-M5-12GB: the one it
// makes them of, or that of the simulator it runs on or clones.
func (p *pool) deviceType() string {
	switch {
	case p.own != nil:
		return p.own.DeviceType
	case p.source != nil:
		return p.source.DeviceType
	}
	return p.typeID
}

// isPad reports whether a device type is an iPad's.
func isPad(typeID string) bool {
	return strings.HasPrefix(typeID[strings.LastIndexByte(typeID, '.')+1:], "iPad")
}

// windowedApps are the settings of an iPad's home screen that Settings
// turns off for Full Screen Apps (Multitasking & Gestures): apps beside each
// other, and apps in windows.
var windowedApps = []string{"SBMedusaMultitaskingEnabled", "SBChamoisWindowingEnabled"}

// fullScreenApps sets an iPad to show each app full screen, as Settings'
// Full Screen Apps does. A new iPad shows apps in windows (iPadOS 26 and
// later), where Home leaves an app on the screen, at the home screen's edge.
// XCTest presses Home to put WebDriverAgent in the background as it starts,
// and waits for it to get there: in windows it never does, so after 30
// seconds XCTest gives up ("Failed to background test runner") and
// WebDriverAgent ends without ever answering. And a window stands in from
// the screen's corner, while the app's controls say where they are in the
// window: a tap on a small one landed beside it.
func (d *device) fullScreenApps(ctx context.Context) error {
	for _, setting := range windowedApps {
		if _, err := d.set.simctl(ctx, "spawn", d.udid, "defaults", "write", "com.apple.springboard", setting, "-bool", "false"); err != nil {
			return err
		}
	}
	return nil
}

// axxSetOf is where axx keeps its simulators: the simulators it sets up to
// clone, and the clones of a run. It is axx's own, apart from Xcode's.
func axxSetOf() simSet { return simSet(filepath.Join(npm.CacheDir("mobile"), "simulators")) }

func axxSet() (simSet, error) {
	set := axxSetOf()
	return set, os.MkdirAll(string(set), 0o755)
}

// sweep deletes the simulators a run that was killed made and left, in
// Xcode's set and in axx's: those named axx-<pid>-<n> whose axx is gone; and
// axx's simulators of iOS versions Xcode no longer has.
func sweep(ctx context.Context, s *core.Suite, own simSet) {
	_, _ = core.Cached(s, Name+"/sweep", func() (bool, error) {
		for _, set := range []simSet{"", own} {
			sims, err := simulators(ctx, set)
			if err != nil {
				continue
			}
			for _, d := range sims {
				m := madeRE.FindStringSubmatch(d.Name)
				if m == nil {
					continue
				}
				pid, _ := strconv.Atoi(m[1])
				if pid == os.Getpid() || proc.ProcessAlive(pid) {
					continue
				}
				s.Logger().Info("deleting a simulator a run that ended early left", "simulator", d.Name, "udid", d.UDID)
				_, _ = set.simctl(ctx, "shutdown", d.UDID)
				_, _ = set.simctl(ctx, "delete", d.UDID)
			}
		}
		_, _ = own.simctl(ctx, "delete", "unavailable")
		return true, nil
	})
}

// lease gives the scenario a simulator of its own, making one when none is
// free and the pool may have one more; otherwise it waits for one.
func (p *pool) lease(ctx context.Context) (*device, error) {
	for {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return nil, errors.New("the run is ending")
		}
		if n := len(p.free); n > 0 {
			d := p.free[n-1]
			p.free = p.free[:n-1]
			p.mu.Unlock()
			return d, nil
		}
		if len(p.all)+p.starts < p.max {
			p.starts++
			p.mu.Unlock()
			d, err := p.start(ctx)
			p.mu.Lock()
			p.starts--
			if err == nil {
				p.all = append(p.all, d)
			}
			p.signal()
			p.mu.Unlock()
			return d, err
		}
		wait := p.changed
		p.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("no %s simulator was free: %w", p.name, ctx.Err())
		case <-wait:
		}
	}
}

// release gives a simulator back to the pool. One a scenario put photos in is not given to the
// next: its library cannot be emptied, so axx deletes it and the next lease makes another, kept
// for runs again if it was. A simulator axx did not make keeps them.
func (p *pool) release(d *device) {
	p.mu.Lock()
	if d.media && (d.made || d.kept) {
		p.all = slices.DeleteFunc(p.all, func(o *device) bool { return o == d })
		p.signal()
		p.mu.Unlock()
		d.stop()
		return
	}
	p.free = append(p.free, d)
	p.signal()
	p.mu.Unlock()
}

// signal wakes the leases that wait. The caller holds p.mu.
func (p *pool) signal() {
	close(p.changed)
	p.changed = make(chan struct{})
}

// start makes a simulator ready: cloned (or the one the registration names),
// booted, motion reduced (a screen settles at once, and screenshots compare),
// and WebDriverAgent installed and running, which axx talks to.
func (p *pool) start(ctx context.Context) (*device, error) {
	d := &device{version: p.version, set: p.set}
	var err error
	switch {
	case p.own != nil:
		d.udid, d.name = p.own.UDID, p.own.Name
	case p.keep && p.typeID != "":
		if err := p.kept(ctx, d); err != nil {
			return nil, err
		}
	default:
		if err := p.clone(ctx, d); err != nil {
			return nil, err
		}
	}
	if err := p.bootDevice(ctx, d); err != nil {
		d.stop()
		return nil, err
	}
	started := time.Now()
	wda, err := wdaFor(ctx, p.suite)
	reused := err == nil && d.kept && d.reuseWDA(ctx, wda)
	if err == nil && !reused {
		_, err = d.set.simctl(ctx, "install", d.udid, wda)
	}
	if err != nil {
		d.stop()
		return nil, fmt.Errorf("cannot install WebDriverAgent on the %s simulator: %w", p.name, err)
	}
	if _, err := d.set.simctl(ctx, "spawn", d.udid, "defaults", "write", "com.apple.Accessibility", "ReduceMotionEnabled", "-int", "1"); err != nil {
		d.stop()
		return nil, fmt.Errorf("cannot reduce motion on the %s simulator: %w", p.name, err)
	}
	// A new simulator's keyboard teaches sliding a finger over its letters, the
	// first time it shows: a sheet over the lower half of the app, which takes
	// the taps meant for what it covers. The simulator is told it was shown.
	if _, err := d.set.simctl(ctx, "spawn", d.udid, "defaults", "write", "com.apple.keyboard.preferences", "DidShowContinuousPathIntroduction", "-bool", "true"); err != nil {
		d.stop()
		return nil, fmt.Errorf("cannot set the keyboard's preferences on the %s simulator: %w", p.name, err)
	}
	if isPad(p.deviceType()) {
		if err := d.fullScreenApps(ctx); err != nil {
			d.stop()
			return nil, fmt.Errorf("cannot set the %s simulator to full screen apps: %w", p.name, err)
		}
	}
	if reused {
		p.suite.Logger().Info("WebDriverAgent answers on the iOS simulator, as the run before left it", "simulator", d.name)
	} else {
		// Its ports are taken now, not before the simulator booted: a booting simulator starts
		// a hundred programs, and one of them can take a port that was free a minute ago.
		if err := d.takePorts(); err != nil {
			d.stop()
			return nil, err
		}
		if err := d.ensureWDA(ctx, p.suite.Logger().Warn); err != nil {
			d.stop()
			return nil, err
		}
		if d.kept {
			d.keepWDA(wda)
		}
		p.suite.Logger().Info("WebDriverAgent answers on the iOS simulator", "simulator", d.name, "took", time.Since(started).Round(time.Second))
	}
	if p.watch {
		if err := showDevice(ctx, d.udid); err != nil {
			p.suite.Logger().Warn("the simulator runs without a window", "simulator", d.name, "error", err)
		}
	}
	return d, nil
}

// kept gives a worker a simulator of its own in Xcode's set, where Device
// Hub lists it: one an earlier run kept, or a new one. It stays booted for
// the next run, which then starts at once. A lock keeps two runs, or two
// workers, from ever sharing one.
func (p *pool) kept(ctx context.Context, d *device) error {
	set := simSet("")
	sims, err := simulators(ctx, set)
	if err != nil {
		return err
	}
	for n := 1; n <= 64; n++ {
		name := fmt.Sprintf("axx %s (%d)", p.template, n)
		unlock, ok, err := filelock.TryLock(filepath.Join(npm.CacheDir("mobile"), "kept", lockName(name)))
		if err != nil {
			return err
		}
		if !ok {
			continue // another run, or worker, has it
		}
		d.set, d.name, d.kept, d.unlock = set, name, true, unlock
		for _, s := range sims {
			if s.Name == name && s.runtime == p.runtime {
				d.udid = s.UDID
				return nil
			}
		}
		out, err := set.simctl(ctx, "create", name, p.typeID, p.runtime)
		if err != nil {
			unlock()
			return fmt.Errorf("cannot make a %s simulator: %w", p.name, err)
		}
		d.udid = strings.TrimSpace(out)
		p.suite.Logger().Info("made an iOS simulator, kept for the next runs", "simulator", name, "udid", d.udid)
		return nil
	}
	return fmt.Errorf("every %s simulator kept for runs is in use", p.template)
}

// lockName is a file name for a simulator's lock.
func lockName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' {
			return r
		}
		return '-'
	}, name) + ".lock"
}

// clone makes the worker's simulator: a clone of the project's simulator, or
// of axx's own of the device type. What is cloned has to be shut down.
func (p *pool) clone(ctx context.Context, d *device) error {
	src := p.source
	if src == nil {
		t, err := p.templateOf(ctx)
		if err != nil {
			return err
		}
		src = &t
	} else {
		sims, err := simulators(ctx, p.set)
		if err != nil {
			return err
		}
		if s, ok := findUDID(sims, src.UDID); ok && s.State != "Shutdown" {
			return fmt.Errorf("the %s simulator is %s: axx clones it for each worker, which needs it shut down (xcrun simctl shutdown %s)", s.Name, strings.ToLower(s.State), s.UDID)
		}
	}
	d.name, d.source = fmt.Sprintf("axx-%d-%d %s", os.Getpid(), made.Add(1), src.Name), src.Name
	out, err := p.set.simctl(ctx, "clone", src.UDID, d.name)
	if err != nil {
		return fmt.Errorf("cannot clone the %s simulator: %w", src.Name, err)
	}
	d.udid, d.made = strings.TrimSpace(out), true
	return nil
}

// templateOf is axx's simulator of the pool's device type and runtime, which
// the workers' simulators are clones of. The first time, axx makes it and
// boots it once: a new simulator's first boot sets it up, which takes over
// ten minutes on GitHub's macOS runners, and a clone of one set up boots in
// seconds. No scenario ever runs on it.
func (p *pool) templateOf(ctx context.Context) (simDevice, error) {
	p.prepare.Lock()
	defer p.prepare.Unlock()
	sims, err := simulators(ctx, p.set)
	if err != nil {
		return simDevice{}, err
	}
	for _, d := range sims {
		if d.Name == p.template && d.runtime == p.runtime {
			if d.State != "Shutdown" {
				_, _ = p.set.simctl(ctx, "shutdown", d.UDID)
			}
			p.settleTemplate(ctx, d)
			return d, nil
		}
	}
	// Named for this axx while it is set up: a run killed meanwhile leaves
	// one the next run deletes.
	name := fmt.Sprintf("axx-%d-%d %s", os.Getpid(), made.Add(1), p.template)
	out, err := p.set.simctl(ctx, "create", name, p.typeID, p.runtime)
	if err != nil {
		return simDevice{}, fmt.Errorf("cannot make a %s simulator: %w", p.name, err)
	}
	udid := strings.TrimSpace(out)
	p.suite.Logger().Warn("setting up an iOS simulator to clone, once: its first boot takes minutes", "simulator", p.template, "udid", udid)
	started := time.Now()
	err = p.set.boot(ctx, udid, p.boot)
	if err == nil && !settle(ctx, udid) { // what iOS does once, it does here, not in each clone (settle.go)
		p.suite.Logger().Warn("the iOS simulator axx clones did not come to rest in time; it is cloned all the same", "simulator", p.template, "waited", settleWithin)
	}
	_, _ = p.set.simctl(context.WithoutCancel(ctx), "shutdown", udid)
	if err == nil {
		_, err = p.set.simctl(ctx, "rename", udid, p.template)
	}
	if err == nil {
		err = markSettled(udid)
	}
	if err != nil {
		_, _ = p.set.simctl(context.WithoutCancel(ctx), "delete", udid)
		return simDevice{}, fmt.Errorf("cannot set up the %s simulator axx clones (packs.%s.bootTimeout gives it longer): %w", p.template, Name, err)
	}
	p.suite.Logger().Info("set up an iOS simulator to clone", "simulator", p.template, "took", time.Since(started).Round(time.Second))
	return simDevice{Name: p.template, UDID: udid, State: "Shutdown", runtime: p.runtime}, nil
}

// settleTemplate leaves the simulator axx clones to settle, once, when an axx before this one set
// it up without (settle.go): booted, until it comes to rest, then shut down again. Another run
// settling it meanwhile is waited for. A simulator that cannot be booted is cloned all the same.
func (p *pool) settleTemplate(ctx context.Context, d simDevice) {
	if isSettled(d.UDID) {
		return
	}
	unlock, err := filelock.Lock(ctx, settledMark(d.UDID)+".lock", nil)
	if err != nil {
		return
	}
	defer unlock()
	if isSettled(d.UDID) {
		return
	}
	p.suite.Logger().Warn("letting the iOS simulator axx clones settle, once: its clones then boot lighter", "simulator", d.Name, "udid", d.UDID)
	started := time.Now()
	err = p.set.boot(ctx, d.UDID, p.boot)
	if err == nil && !settle(ctx, d.UDID) {
		p.suite.Logger().Warn("the iOS simulator axx clones did not come to rest in time; it is cloned all the same", "simulator", d.Name, "waited", settleWithin)
	}
	_, _ = p.set.simctl(context.WithoutCancel(ctx), "shutdown", d.UDID)
	if err != nil {
		p.suite.Logger().Warn("the iOS simulator axx clones could not settle; its clones boot heavier", "simulator", d.Name, "error", err)
		return
	}
	_ = markSettled(d.UDID)
	p.suite.Logger().Info("let the iOS simulator axx clones settle", "simulator", d.Name, "took", time.Since(started).Round(time.Second))
}

// bootDevice boots the simulator, unless it runs already.
func (p *pool) bootDevice(ctx context.Context, d *device) error {
	sims, err := simulators(ctx, d.set)
	if err != nil {
		return err
	}
	// The simulator runs axx's library, which shows notifications' actions in Notification
	// Center and runs apps' background tasks (springboard.go): without it, the rest still works.
	lib, err := simulatorLibrary(ctx, p.suite)
	if err != nil {
		p.suite.Logger().Warn("Notification Center will not show notifications' actions, and apps' background tasks will not run", "error", err)
	}
	if s, ok := findUDID(sims, d.udid); ok && s.State == "Booted" {
		if lib == "" || !springboardBootedWithLibrary(ctx, d) {
			if lib != "" {
				p.loadSpringboard(ctx, d, lib)
			}
			return nil
		}
		// Earlier versions passed the library at boot. That overrides apps'
		// initial library lists, even when they launch through simctl. Boot
		// without it and let loadSpringboard set launchd's default instead.
		p.suite.Logger().Info("booting an iOS simulator again: its boot-time library overrides app launch libraries", "simulator", d.name, "udid", d.udid)
		if _, err := d.set.simctl(ctx, "shutdown", d.udid); err != nil {
			return fmt.Errorf("cannot boot the simulator %s again: %w", d.name, err)
		}
	}
	p.suite.Logger().Info("booting an iOS simulator", "simulator", d.name, "udid", d.udid)
	d.booted = true
	since := time.Now().Add(-time.Second)
	if err := d.set.boot(ctx, d.udid, p.boot); err != nil {
		return fmt.Errorf("the simulator %s did not boot (packs.%s.bootTimeout gives it longer): %w", d.name, Name, err)
	}
	p.suite.Logger().Info("booted an iOS simulator", "simulator", d.name, "took", time.Since(since).Round(time.Second))
	if lib != "" {
		p.loadSpringboard(ctx, d, lib)
	}
	// Booted is not yet ready for an app that asks for notifications as it
	// starts: its scenario would wait for a dialog that never comes.
	waited := time.Now()
	if d.set.notificationsServed(ctx, d.udid, since, min(p.boot, notificationsFirstWait)) {
		p.suite.Logger().Info("the iOS simulator serves notifications", "simulator", d.name, "waited", time.Since(waited).Round(time.Second))
		return nil
	}
	// One that never starts serving them (several simulators booting at once on a busy Mac) is
	// started again, once, as a person restarts a phone that is stuck: its scenarios would fail
	// waiting for the dialog an app asks for.
	p.suite.Logger().Warn("the iOS simulator does not serve notifications; starting it again", "simulator", d.name, "waited", time.Since(waited).Round(time.Second), "log", d.set.notificationsUnserved(ctx, d.udid, since))
	if _, err := d.set.simctl(ctx, "shutdown", d.udid); err != nil {
		return fmt.Errorf("the simulator %s served no notifications, and did not shut down to start again: %w", d.name, err)
	}
	since = time.Now().Add(-time.Second)
	if err := d.set.boot(ctx, d.udid, p.boot); err != nil {
		return fmt.Errorf("the simulator %s served no notifications, and did not boot again (packs.%s.bootTimeout gives it longer): %w", d.name, Name, err)
	}
	if lib != "" {
		p.loadSpringboard(ctx, d, lib)
	}
	waited = time.Now()
	if wait := min(p.boot, notificationsWait); !d.set.notificationsServed(ctx, d.udid, since, wait) {
		p.suite.Logger().Warn("the iOS simulator does not serve notifications, even started again; an app that asks for them may get no dialog", "simulator", d.name, "waited", wait, "log", d.set.notificationsUnserved(ctx, d.udid, since))
		return nil
	}
	p.suite.Logger().Info("the iOS simulator serves notifications, started again", "simulator", d.name, "waited", time.Since(waited).Round(time.Second))
	return nil
}

// notificationsWait is how long a simulator axx booted may take to serve
// notifications before its scenario starts all the same.
const notificationsWait = 3 * time.Minute

// notificationsFirstWait is how long a simulator axx boots has to serve notifications before it is
// started again: one serves them a few seconds after it boots, and one that has not in a minute,
// with several booting at once on a Mac, does not start to.
const notificationsFirstWait = time.Minute

// stop shuts down a simulator axx booted and deletes one it made. A kept simulator stays booted
// for the next run, unless a scenario put photos in it: it goes as one axx made does, and the
// next run that keeps one makes it again.
func (d *device) stop() {
	if d.unlock != nil {
		defer d.unlock()
	}
	if d.kept && !d.media {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if d.booted || d.made || d.kept {
		_, _ = d.set.simctl(ctx, "shutdown", d.udid)
		_ = os.Remove(filepath.Join(springboardStatuses(), d.udid))
	}
	if d.made || d.kept {
		_, _ = d.set.simctl(ctx, "delete", d.udid)
	}
}

func (p *pool) close() error {
	p.mu.Lock()
	p.closed = true
	all := p.all
	p.all, p.free = nil, nil
	p.signal()
	p.mu.Unlock()
	var wg sync.WaitGroup
	for _, d := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.stop()
		}()
	}
	wg.Wait()
	return nil
}

// versionOf is a runtime identifier's iOS version:
// com.apple.CoreSimulator.SimRuntime.iOS-18-1 is 18.1.
func versionOf(runtime string) string {
	_, v, ok := strings.Cut(runtime, ".SimRuntime.iOS-")
	if !ok {
		return ""
	}
	return strings.ReplaceAll(v, "-", ".")
}

// runtimeName is a runtime identifier's name, like iOS 18.1.
func runtimeName(runtime string) string { return "iOS " + versionOf(runtime) }
