package mobileios

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/npm"
	"github.com/nimbusxr/axx/packs/internal/memcheck"
)

// librarySources are a library axx loads into the simulators it boots, which gives them what an
// iPhone has and a simulator lacks, and corrects what iOS answers wrongly there:
//   - in SpringBoard, the proximity sensor (library/springboard.m): without one, iOS takes a hold on
//     a notification in Notification Center for a tap, and never shows its actions;
//   - in an app, background tasks that run (library/background.m): a simulator refuses to schedule
//     any, and SpringBoard wakes the app for one, as iOS does (background.go);
//   - in an app, a page's elements visible behind a bar that floats over the page
//     (library/visible.m): UIKit's accessibility answers Apple's test framework that a view of no
//     size in the bar is what is at every point of the screen, as on an iPhone that folds, shut;
//   - in an app, a label for a back button that floats over the page, outside its navigation bar
//     (library/backbutton.m): the bar stands in for the back button it holds with an element
//     labelled with the title of the page it goes back to, and nothing stands in for that one;
//   - in an app, the on-screen keyboard kept up while a step types (library/keyboard.m): XCTest
//     types as a keyboard plugged in does, and the app's keyboard puts the on-screen one away for
//     it and brings it back a second later, sliding what stands over it, which takes no tap then;
//   - in SpringBoard, how a folding iPhone is folded (library/hinge.m), which iOS tells an app
//     that asks and nothing outside the simulator says: the pack has WebDriverAgent film the
//     screen that shows (hinge.go);
//   - in a process axx starts with documents it put On My iPhone, their bookmarks
//     (library/springboard.m): iOS takes them in before the app picks one (documents.go).
//
// In any other process, it does nothing.
//
//go:embed library/*.m
var librarySources embed.FS

// simulatorLibrary is the library, built once for the Mac's simulators with Xcode's compiler into
// axx's cache.
func simulatorLibrary(ctx context.Context, s *core.Suite) (string, error) {
	return memcheck.Record(core.Cached(s, Name+"/library", func() (string, error) {
		arch := SimulatorArch(ctx)
		sources, err := fs.Glob(librarySources, "library/*.m")
		if err != nil {
			return "", err
		}
		hash := sha256.New()
		for _, name := range sources {
			b, err := librarySources.ReadFile(name)
			if err != nil {
				return "", err
			}
			hash.Write([]byte(name))
			hash.Write(b)
		}
		hash.Write(memcheck.Key())
		sum := hash.Sum(nil)
		cache := npm.CacheDir("mobile")
		if err := os.MkdirAll(springboardStatuses(), 0o755); err != nil {
			return "", err
		}
		dir := filepath.Join(cache, "library-"+hex.EncodeToString(sum[:6])+"-"+arch)
		lib := filepath.Join(dir, "axx-simulator.dylib")
		if _, err := os.Stat(lib); err == nil {
			return lib, nil
		}
		if err := os.MkdirAll(cache, 0o755); err != nil {
			return "", err
		}
		tmp, err := os.MkdirTemp(cache, "prepare-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		built := filepath.Join(tmp, "axx-simulator.dylib")
		compile := []string{"-sdk", "iphonesimulator", "clang", "-arch", arch, "-mios-simulator-version-min=15.0", "-dynamiclib", "-fobjc-arc", "-framework", "Foundation", "-o", built}
		for _, name := range sources {
			b, err := librarySources.ReadFile(name)
			if err != nil {
				return "", err
			}
			src := filepath.Join(tmp, path.Base(name))
			if err := os.WriteFile(src, b, 0o644); err != nil {
				return "", err
			}
			compile = append(compile, src)
		}
		// axx's own tests build it under a memory checker (memcheck).
		if memcheck.Enabled() {
			options := filepath.Join(tmp, memcheck.SourceName)
			if err := os.WriteFile(options, memcheck.Source(), 0o644); err != nil {
				return "", err
			}
			compile = append(append(compile, memcheck.Clang()...), options)
		}
		for _, args := range [][]string{compile, {"codesign", "--sign", "-", "--force", built}} {
			if out, err := exec.CommandContext(ctx, "xcrun", args...).CombinedOutput(); err != nil { //nolint:gosec // Xcode's tools, with arguments axx builds
				return "", fmt.Errorf("cannot build axx's library for the simulators (xcrun %s): %w: %s", args[0], err, strings.TrimSpace(string(out)))
			}
		}
		// Another axx may have built it meanwhile: keep the first.
		if err := os.Rename(tmp, dir); err != nil {
			if _, statErr := os.Stat(lib); statErr == nil {
				return lib, nil
			}
			return "", err
		}
		return lib, nil
	}))
}

// springboardStatuses is where the library tells, a file for each simulator, how it went in
// SpringBoard.
func springboardStatuses() string { return filepath.Join(npm.CacheDir("mobile"), "springboard") }

// springboardStatus is what the library reported in the simulator's SpringBoard
// as it runs now: "" when the library has not been loaded there.
func springboardStatus(udid string) string {
	status, _ := springboardReport(udid)
	return status
}

// springboardReport is what the library reported in the simulator's SpringBoard as it runs now,
// and the library that reported it: "" from an earlier axx's, which names none.
func springboardReport(udid string) (status, lib string) {
	_, status, lib = springboardProcess(udid)
	return status, lib
}

// springboardProcess is springboardReport, with the process id of the SpringBoard that reported
// (a simulator's processes are the Mac's): 0 when none that runs now did.
func springboardProcess(udid string) (pid int, status, lib string) {
	data, err := os.ReadFile(filepath.Join(springboardStatuses(), udid))
	if err != nil {
		return 0, "", ""
	}
	first, rest, _ := strings.Cut(string(data), "\n")
	id, status, _ := strings.Cut(strings.TrimSpace(first), " ")
	n, err := strconv.Atoi(id)
	if err != nil {
		return 0, "", ""
	}
	if !alive(n) {
		return 0, "", "" // a SpringBoard of an earlier boot
	}
	return n, status, strings.TrimSpace(rest)
}

// springboardBootedWithLibrary detects earlier axx versions' boot-time library:
// SpringBoard has it, but launchd has no default set by loadSpringboard. Boot-time
// libraries override app launch environments until the simulator boots again.
func springboardBootedWithLibrary(ctx context.Context, d *device) bool {
	status, _ := springboardReport(d.udid)
	if status == "" {
		return false
	}
	set, err := d.set.simctl(ctx, "spawn", d.udid, "launchctl", "getenv", "DYLD_INSERT_LIBRARIES")
	return err == nil && strings.TrimSpace(set) == ""
}

// loadSpringboard sets launchd's default libraries and starts SpringBoard again
// before WebDriverAgent launches. Unlike a simulator boot environment, this default
// lets each app supply its own initial DYLD_INSERT_LIBRARIES. A library that
// cannot help this iOS only costs the actions of
// notifications in Notification Center, and apps' background tasks: the run goes on.
func (p *pool) loadSpringboard(ctx context.Context, d *device, lib string) {
	started := time.Now()
	if status, loaded := springboardReport(d.udid); status == "" || loaded != lib {
		err := errors.Join(
			setenv(ctx, d, "DYLD_INSERT_LIBRARIES", lib),
			setenv(ctx, d, "AXX_SPRINGBOARD_STATUS", springboardStatuses()),
		)
		since := time.Now().Add(-time.Second)
		if err == nil {
			_, err = d.set.simctl(ctx, "spawn", d.udid, "launchctl", "kickstart", "-k", "user/foreground/com.apple.SpringBoard")
		}
		for deadline := time.Now().Add(30 * time.Second); err == nil && !springboardRuns(d.udid, lib) && time.Now().Before(deadline); {
			select {
			case <-ctx.Done():
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
		if err != nil {
			p.suite.Logger().Warn("cannot load axx's library into the simulator: Notification Center will not show notifications' actions, and apps' background tasks will not run", "simulator", d.name, "error", err)
			return
		}
		// SpringBoard, started again, serves apps' requests for notifications a while later, as
		// after a boot.
		by, served := d.set.notificationsServedBy(ctx, d.udid, since, min(p.boot, notificationsWait))
		if !served {
			p.suite.Logger().Warn("the iOS simulator does not serve notifications yet; an app that asks for them may get no dialog", "simulator", d.name, "waited", min(p.boot, notificationsWait), "log", d.set.notificationsUnserved(ctx, d.udid, since))
		}
		said := []any{"simulator", d.name, "took", time.Since(started).Round(time.Second)}
		// The log is read from a second before SpringBoard was started again, and a SpringBoard
		// that had booted seconds before may have logged its notification server in that second:
		// the entry is then the replaced SpringBoard's, and says nothing of the one started
		// again, which is taken for ready a moment into its start. WebDriverAgent, launched
		// next, once never answered on a simulator whose SpringBoard was started again five
		// seconds after its boot, in three seconds; whether it was launched too early is not
		// known. The line says when the entry was the replaced SpringBoard's.
		if now, _, _ := springboardProcess(d.udid); served && now != 0 && len(by) > 0 && !slices.Contains(by, now) {
			said = append(said, "notifications", fmt.Sprintf("the log has them served by the SpringBoard that was replaced (pid %d), not yet by the one started again (pid %d)", by[0], now))
		}
		p.suite.Logger().Info("started the simulator's SpringBoard again, with axx's library", said...)
	}
	switch status := springboardStatus(d.udid); status {
	case "ok":
	case "":
		p.suite.Logger().Warn("the simulator runs without axx's library: Notification Center will not show notifications' actions, and apps' background tasks will not run", "simulator", d.name)
	default:
		p.suite.Logger().Warn("Notification Center will not show notifications' actions on this simulator", "simulator", d.name, "springboard", status)
	}
}

// springboardRuns is whether the library lib reported from the simulator's SpringBoard.
func springboardRuns(udid, lib string) bool {
	status, loaded := springboardReport(udid)
	return status != "" && loaded == lib
}

// setenv sets a variable for the processes the simulator starts from now on.
func setenv(ctx context.Context, d *device, name, value string) error {
	_, err := d.set.simctl(ctx, "spawn", d.udid, "launchctl", "setenv", name, value)
	return err
}
