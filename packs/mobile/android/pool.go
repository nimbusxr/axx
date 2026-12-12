package mobileandroid

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/proc"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// device is a device of a pool: an emulator axx started, or a device adb
// lists. One scenario at a time has it.
type device struct {
	serial     string
	port       int         // the console port of an emulator axx started, which it holds
	avd        string      // the emulator's AVD; "" for a device axx did not start
	systemPort int         // the UiAutomator2 server's port on the host
	mjpegPort  int         // its screen stream's port on the host
	server     *uia2Server // the UiAutomator2 server on it, while it runs
	served     bool        // whether a server ran on it this run: one started again adds to its log
	scrolls    *scrolls    // axx's scroll service on it, while it runs; nil when the device has none
	scrollPort int         // the scroll service's port on the host
	swipes     bool        // whether the run was told that the device scrolls by swiping
	emulator   *exec.Cmd
	group      *proc.Group
	exited     chan struct{}
	installed  map[string]bool  // the APKs installed on it this run
	fold       string           // how a folding phone's emulator was folded when the run got it, which each scenario starts from
	foldKnown  bool             // whether fold was read
	control    *emulatorControl // the emulator's control service: its GPS (with a speed and bearing), its camera; nil when it cannot
	// environment is whether the emulator's back camera renders its AVD's environment, which axx
	// sets (camera.go): an emulator started from a snapshot saved with another camera keeps that.
	environment bool
	// shows is the environment the emulator's camera renders (envKey), as axx last set it.
	shows string
}

// pool is the devices of one kind the run has: emulators of one AVD, which
// it starts as scenarios need them (up to max at once), or one device adb
// lists. A scenario leases a device for its whole run, and gives it back at
// its end.
type pool struct {
	suite *core.Suite
	sdk   *sdk
	name  string // the AVD or the device's serial
	avd   bool   // name is an AVD: the pool starts emulators of it
	max   int
	boot  time.Duration
	args  []string // more arguments for the emulators
	// window shows the emulators' windows: a person watches the run.
	window bool

	// afresh warns once that the AVD's snapshot has another camera (bootAfresh).
	afresh sync.Once
	// frontCamera warns once that the AVD has no front camera (noFrontCamera).
	frontCamera sync.Once
	// newDevice makes a device ready for the pool: start, but for the tests.
	newDevice func(ctx context.Context, logDir string) (*device, error)

	mu      sync.Mutex
	free    []*device
	all     []*device
	starts  int // emulators being started
	changed chan struct{}
	closed  bool
}

// poolFor is the run's pool of devices named name.
func poolFor(sc *core.Scenario, name string) (*pool, error) {
	s := sc.Suite()
	return core.Cached(s, Name+"/pool/"+name, func() (*pool, error) {
		cfg, err := settingsFor(s)
		if err != nil {
			return nil, err
		}
		tools, err := findSDK()
		if err != nil {
			return nil, err
		}
		watching, _ := s.Watching()
		p := &pool{suite: s, sdk: tools, name: name, max: cfg.devices, boot: cfg.bootTimeout, args: cfg.emulatorArgs, window: watching, changed: make(chan struct{})}
		p.newDevice = p.start
		ctx := sc.Context()
		serials, err := tools.devices(ctx)
		if err != nil {
			return nil, err
		}
		if slices.Contains(serials, name) {
			// A device already there: the pool is that device.
			p.max = 1
		} else {
			avds, err := tools.avds(ctx)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(avds, name) {
				return nil, fmt.Errorf("no Android device or emulator is named %q: the emulator's devices (AVDs, in %s) are %v, and adb lists %v", name, avdHome(), avds, serials)
			}
			p.avd = true
		}
		s.OnClose(func(context.Context) error { return p.close() })
		return p, nil
	})
}

// avdHome is where the emulator finds its devices.
func avdHome() string {
	if d := os.Getenv("ANDROID_AVD_HOME"); d != "" {
		return d
	}
	if d := os.Getenv("ANDROID_EMULATOR_HOME"); d != "" {
		return filepath.Join(d, "avd")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".android", "avd")
}

// lease gives the scenario a device of its own, starting an emulator when
// none is free and the pool may have one more; otherwise it waits for one.
// A free emulator that went down is stopped, and another started in its place.
func (p *pool) lease(ctx context.Context, logDir string) (*device, error) {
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
			if err := p.alive(ctx, d); err != nil {
				if ctx.Err() != nil {
					p.release(d)
					return nil, fmt.Errorf("no %s device was free: %w", p.name, ctx.Err())
				}
				p.drop(d, logDir, err)
				continue
			}
			return d, nil
		}
		if len(p.all)+p.starts < p.max {
			p.starts++
			p.mu.Unlock()
			d, err := p.newDevice(ctx, logDir)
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
			return nil, fmt.Errorf("no %s device was free: %w", p.name, ctx.Err())
		case <-wait:
		}
	}
}

// offlineGrace is how long an emulator adb no longer has gets to come back before the pool
// takes it for gone: adb drops a device for a moment now and then.
var offlineGrace = 5 * time.Second

// alive is nil for a device that can take a scenario: an emulator axx started that still runs,
// and that adb has. One that went down would fail every scenario that got it: CI's emulator shut
// itself down now and then ("bad color buffer handle"), adb said it was offline for the twenty
// seconds it took to stop, and each waiting scenario got it and failed at once. A device adb
// lists that axx did not start is not axx's to replace: it is leased as it is.
func (p *pool) alive(ctx context.Context, d *device) error {
	if d.emulator == nil {
		return nil
	}
	select {
	case <-d.exited:
		return fmt.Errorf("its emulator stopped (%s)", d.emulator.ProcessState)
	default:
	}
	return p.sdk.waitOnline(ctx, d.serial, offlineGrace)
}

// drop stops an emulator that went down and takes it out of the pool: the next scenario that
// needs one starts another, and only the scenario it went down under fails.
func (p *pool) drop(d *device, logDir string, why error) {
	p.suite.Logger().Warn("an Android emulator went down: the next scenario gets another", "avd", p.name, "serial", d.serial,
		"err", why, "log", filepath.Join(logDir, d.serial+".log"))
	d.stop(p.sdk)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.all = slices.DeleteFunc(p.all, func(o *device) bool { return o == d })
	p.signal()
}

// release gives a device back to the pool.
func (p *pool) release(d *device) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free = append(p.free, d)
	p.signal()
}

// signal wakes the leases that wait. The caller holds p.mu.
func (p *pool) signal() {
	close(p.changed)
	p.changed = make(chan struct{})
}

// start makes a device ready: boots an emulator of the pool's AVD (or takes
// the device adb lists), and starts its UiAutomator2 server.
func (p *pool) start(ctx context.Context, logDir string) (*device, error) {
	// Its ports on the host are adb's to pick, as it forwards them to the server (startServer).
	d := &device{serial: p.name, installed: map[string]bool{}}
	if p.avd {
		err := p.boot1(ctx, d, logDir, false)
		// An emulator that stops as it starts (one of CI's, now and then, as it set up its
		// graphics) is started once more, as a person starts a phone again that went off.
		if errors.Is(err, errStoppedStarting) {
			p.suite.Logger().Warn("the Android emulator stopped as it started: starting it again", "avd", p.name, "err", err)
			err = p.boot1(ctx, d, logDir, false)
		}
		if err != nil {
			return nil, err
		}
	}
	if err := settle(ctx, p.sdk, d.serial); err != nil {
		d.stop(p.sdk)
		return nil, err
	}
	if err := p.ensureServer(ctx, d, logDir); err != nil {
		d.stop(p.sdk)
		return nil, err
	}
	return d, nil
}

// settle sets a device up to answer a scenario's steps the same way every time. Animations off: a
// screen settles at once, and screenshots compare. And a touch is a long press only once held for
// a second and a half (Android's longest touch-and-hold delay; 400 ms by default): a busy emulator
// can take that long between a tap's touch and its lift, and the system's file picker took a tap
// on a file for a long press, which selected the file rather than picking it.
func settle(ctx context.Context, s *sdk, serial string) error {
	for _, key := range []string{"window_animation_scale", "transition_animation_scale", "animator_duration_scale"} {
		if _, err := s.shell(ctx, serial, "settings", "put", "global", key, "0"); err != nil {
			return err
		}
	}
	_, err := s.shell(ctx, serial, "settings", "put", "secure", "long_press_timeout", "1500")
	return err
}

// errStoppedStarting is an emulator that stopped before it booted.
var errStoppedStarting = errors.New("stopped as it started")

// boot1 starts an emulator of the pool's AVD, read-only so that several run
// at once and what a scenario changes is gone when it stops; cold, without
// its quick-boot snapshot.
func (p *pool) boot1(ctx context.Context, d *device, logDir string, cold bool) error {
	port, err := consolePort()
	if err != nil {
		return err
	}
	d.serial, d.avd, d.port = "emulator-"+strconv.Itoa(port), p.name, port
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		releasePort(port)
		return err
	}
	log, err := os.Create(filepath.Join(logDir, "emulator-"+strconv.Itoa(port)+".log"))
	if err != nil {
		releasePort(port)
		return err
	}
	// The emulator outlives this step: it runs until the run ends. It shows
	// its window only while a person watches the run.
	// The emulator's own control service, on 127.0.0.1 and with a token: axx sets its GPS there,
	// with the speed and bearing a console geo fix cannot give.
	grpcPort, err := appium.FreePort()
	if err != nil {
		releasePort(port)
		return err
	}
	args := []string{
		"-avd", p.name, "-port", strconv.Itoa(port), "-read-only", "-no-snapshot-save", "-no-audio", "-no-boot-anim",
		"-grpc", strconv.Itoa(grpcPort), "-grpc-use-token",
	}
	if !p.window {
		args = append(args, "-no-window")
	}
	if cold {
		args = append(args, "-no-snapshot-load")
	}
	// The back camera renders the AVD's environment, which axx sets for what an app's camera
	// sees (camera.go): the emulator reads its environment.ini as it starts, and can be set
	// only if it did.
	environment := !slices.Contains(p.args, "-camera-back")
	if environment {
		args = append(args, "-camera-back", "environment")
		environments.Lock()
		err := writeEnvironment(p.name)
		environments.Unlock()
		if err != nil {
			p.suite.Logger().Warn("the emulator's camera will see nothing a scenario gives it", "avd", p.name, "err", err)
			environment = false
		}
	}
	args = append(args, p.args...)
	if runtime.GOOS == "linux" && !slices.Contains(p.args, "-gpu") {
		// Linux machines that run tests rarely have a GPU the emulator can use.
		args = append(args, "-gpu", "swiftshader_indirect")
	}
	cmd := exec.CommandContext(context.Background(), p.sdk.emulator, args...) //nolint:gosec // the SDK's emulator
	cmd.Stdout, cmd.Stderr = log, log
	cmd.WaitDelay = time.Second
	proc.Setup(cmd)
	if err := cmd.Start(); err != nil {
		_ = log.Close()
		releasePort(port)
		return fmt.Errorf("cannot start the %s emulator: %w", p.name, err)
	}
	d.emulator, d.exited = cmd, make(chan struct{})
	if g, err := proc.NewGroup(cmd); err == nil {
		d.group = g
	}
	go func() {
		_ = cmd.Wait()
		_ = log.Close()
		releasePort(port)
		close(d.exited)
	}()
	p.suite.Logger().Info("starting an Android emulator", "avd", p.name, "serial", d.serial)
	booted := make(chan error, 1)
	go func() { booted <- p.sdk.waitBooted(ctx, d.serial, p.boot) }()
	select {
	case err := <-booted:
		if err != nil {
			d.stop(p.sdk)
			return fmt.Errorf("%w; its log: %s", err, log.Name())
		}
	case <-d.exited:
		return fmt.Errorf("the %s emulator %w (%s); its log: %s", p.name, errStoppedStarting, cmd.ProcessState, log.Name())
	}
	// The system says nothing over the app of another app that hangs or
	// crashes, like its Messages on a slow machine ("isn't responding").
	_, _ = p.sdk.shell(ctx, d.serial, "settings", "put", "global", "hide_error_dialogs", "1")
	skipBrowserWelcome(ctx, p.sdk, d.serial)
	// The emulator's GPS, which takes a route's speed and bearing; without it, the location axx
	// reports has neither.
	gctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if g, err := dialEmulator(gctx, grpcPort); err == nil {
		d.control = g
	} else {
		p.suite.Logger().Warn("the emulator's location will have no speed or bearing", "serial", d.serial, "err", err)
	}
	d.shows = ""
	d.environment = environment && p.cameraReady(ctx, d)
	return nil
}

// cameraReady is whether the emulator's back camera renders its AVD's environment, which axx
// sets: the emulator's own camera (not the system image's fake one) that takes its environment.
// An emulator started from a quick-boot snapshot keeps the camera the snapshot was saved with.
func (p *pool) cameraReady(ctx context.Context, d *device) bool {
	if d.control == nil {
		return false
	}
	for _, prop := range []string{"vendor.qemu.sf.fake_camera", "qemu.sf.fake_camera"} {
		if out, err := p.sdk.shell(ctx, d.serial, "getprop", prop); err == nil {
			if v := strings.TrimSpace(out); v == "back" || v == "both" {
				return false
			}
		}
	}
	environments.Lock()
	defer environments.Unlock()
	if d.control.setEnvironment(ctx, defaultEnvironment) != nil {
		return false
	}
	d.shows = envKey(defaultEnvironment)
	return true
}

// bootAfresh starts the device's emulator again, cold, for what an app's camera sees: its
// quick-boot snapshot was saved with another camera, which it keeps.
func (p *pool) bootAfresh(ctx context.Context, d *device, logDir string) error {
	p.afresh.Do(func() {
		p.suite.Logger().Warn("the "+p.name+" AVD's quick-boot snapshot was saved with another camera: its emulators start afresh (cold) for the scenarios whose camera sees something; "+
			"a snapshot saved with hw.camera.back=environment in its config.ini skips that", "avd", p.name)
	})
	d.stop(p.sdk)
	d.installed, d.served = map[string]bool{}, false
	if err := p.boot1(ctx, d, logDir, true); err != nil {
		return err
	}
	if !d.environment {
		return fmt.Errorf("the %s emulator's camera does not render its environment, even started afresh", p.name)
	}
	return settle(ctx, p.sdk, d.serial)
}

// skipBrowserWelcome has Chrome open a page at once, without its first-run
// screens or its prompt to allow notifications: an emulator starts afresh at
// each run, and an app that opens a browser tab (to sign in, say) means the
// page, not Chrome's welcome. On an emulator without Chrome it does nothing.
func skipBrowserWelcome(ctx context.Context, s *sdk, serial string) {
	// Chrome reads its command line from the file as the debug app.
	_, _ = s.shell(ctx, serial, "am", "set-debug-app", "--persistent", "com.android.chrome")
	// One argument: adb joins a command's arguments with spaces, which would
	// lose a quoted sh -c script's quotes.
	_, _ = s.shell(ctx, serial, "echo '_ --disable-fre --no-default-browser-check --no-first-run' > /data/local/tmp/chrome-command-line")
	_, _ = s.shell(ctx, serial, "pm", "grant", "com.android.chrome", "android.permission.POST_NOTIFICATIONS")
}

// consolePorts are the console ports the run's emulators hold: emulators
// that start at once each take one of their own, before any has bound it.
var consolePorts = struct {
	sync.Mutex
	taken map[int]bool
}{taken: map[int]bool{}}

// consolePort takes a free even port for an emulator's console; adb uses the
// odd one after it. releasePort gives it back.
func consolePort() (int, error) {
	consolePorts.Lock()
	defer consolePorts.Unlock()
	for port := 5554; port <= 5680; port += 2 {
		if !consolePorts.taken[port] && free(port) && free(port+1) {
			consolePorts.taken[port] = true
			return port, nil
		}
	}
	return 0, errors.New("no emulator console port from 5554 to 5680 is free")
}

func releasePort(port int) {
	consolePorts.Lock()
	defer consolePorts.Unlock()
	delete(consolePorts.taken, port)
}

func free(port int) bool {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// stop stops the device's Appium server and, for an emulator axx started,
// the emulator.
func (d *device) stop(tools *sdk) {
	if d.server != nil {
		d.server.stop()
		d.server = nil
	}
	if d.control != nil {
		d.control.close()
		d.control = nil
	}
	if d.emulator == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = tools.run(ctx, d.serial, "emu", "kill")
	select {
	case <-d.exited:
	case <-time.After(10 * time.Second):
	}
	if d.group != nil {
		_ = d.group.KillAndWait(5 * time.Second)
		d.group.Release()
	}
	<-d.exited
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
			d.stop(p.sdk)
		}()
	}
	wg.Wait()
	return nil
}
