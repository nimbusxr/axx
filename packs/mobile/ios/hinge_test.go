package mobileios

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// How a folding iPhone is folded is what the SpringBoard that runs now said (library/hinge.m):
// a SpringBoard of an earlier boot, or one started again since, says nothing.
func TestAFoldingIPhoneIsFoldedAsItsSpringBoardSays(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("iOS simulators run on macOS only")
	}
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(springboardStatuses(), 0o755); err != nil {
		t.Fatal(err)
	}
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	for udid, said := range map[string]string{
		"OPEN":     strconv.Itoa(os.Getpid()) + " open\n",
		"HALF":     strconv.Itoa(os.Getpid()) + " half\n",
		"SHUT":     strconv.Itoa(os.Getpid()) + " closed\n",
		"REBOOTED": strconv.Itoa(gone.Process.Pid) + " open\n",
		"GARBLED":  "open\n",
	} {
		if err := os.WriteFile(filepath.Join(springboardStatuses(), udid+".hinge"), []byte(said), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for udid, want := range map[string]string{"OPEN": "open", "HALF": "half", "SHUT": "closed", "REBOOTED": "", "GARBLED": "", "NEVER": ""} {
		if got := hingeOf(udid); got != want {
			t.Errorf("%s: folded %q, want %q", udid, got, want)
		}
	}
	// With the screen SpringBoard has on, where it says (its library since it does).
	if err := os.WriteFile(filepath.Join(springboardStatuses(), "ON.hinge"), []byte(strconv.Itoa(os.Getpid())+" open 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fold, screen := hingeAndScreen("ON"); fold != "open" || screen != 3 {
		t.Errorf("SpringBoard said open on screen 3: %q on %d", fold, screen)
	}
	if fold, screen := hingeAndScreen("OPEN"); fold != "open" || screen != 0 {
		t.Errorf("SpringBoard said open, and no screen: %q on %d", fold, screen)
	}
	// One that has not said is waited for, and then says why.
	wait := hingeWait
	hingeWait = 0
	t.Cleanup(func() { hingeWait = wait })
	if _, err := (&device{udid: "NEVER", name: "iPhone Duo"}).hinge(t.Context()); err == nil {
		t.Error("a SpringBoard that said nothing gave no error")
	}
	if got, err := (&device{udid: "HALF"}).hinge(t.Context()); err != nil || got != "half" {
		t.Errorf("a SpringBoard that said half folded gives %q (%v)", got, err)
	}
}

// A folding iPhone shows its outer screen, WebDriverAgent's main one, while it is shut, and its
// inner one while it is partly or wholly open, as an iPhone Duo's simulator lists them.
func TestTheScreenThatShowsIsTheOuterOneOnlyWhileThePhoneIsShut(t *testing.T) {
	duo := []wdaScreen{{DisplayID: 1, IsMain: true}, {DisplayID: 3}}
	for fold, want := range map[string]int64{"closed": 1, "half": 3, "open": 3} {
		if got, err := screenFor(duo, fold); err != nil || got.DisplayID != want {
			t.Errorf("%s: screen %d (%v), want %d", fold, got.DisplayID, err, want)
		}
	}
	if _, err := screenFor([]wdaScreen{{DisplayID: 1, IsMain: true}}, "open"); err == nil {
		t.Error("a phone with one screen gave a screen to show open")
	}
}

// axx asks the simulator's SpringBoard to move the hinge (library/hinge.m): a request file and a
// notification, and SpringBoard's answer. The fold step returns once the phone says it is folded
// as asked, and says why when SpringBoard cannot move the hinge or does not answer.
func TestAFoldingIPhonesHingeIsMovedBySpringBoard(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("iOS simulators run on macOS only")
	}
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(springboardStatuses(), 0o755); err != nil {
		t.Fatal(err)
	}
	// xcrun simctl spawn UDID notifyutil -p NAME, answered as SpringBoard does.
	tools := t.TempDir()
	script := `#!/bin/sh
dir="$AXX_TEST_STATUS"; udid="$3"
read nonce fold < "$dir/$udid.fold"
case "$AXX_TEST_SPRINGBOARD" in
moves) printf '%s ok\n' "$nonce" > "$dir/$udid.fold-done"; printf '%s %s\n' "$AXX_TEST_PID" "$fold" > "$dir/$udid.hinge" ;;
refuses) printf '%s this iOS has no hinge tool\n' "$nonce" > "$dir/$udid.fold-done" ;;
esac
`
	if err := os.WriteFile(filepath.Join(tools, "xcrun"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AXX_TEST_STATUS", springboardStatuses())
	t.Setenv("AXX_TEST_PID", strconv.Itoa(os.Getpid()))
	wait := foldWait
	foldWait = 500 * time.Millisecond
	t.Cleanup(func() { foldWait = wait })
	d := &device{udid: "DUO", name: "iPhone Duo"}

	t.Setenv("AXX_TEST_SPRINGBOARD", "moves")
	for _, fold := range []string{"open", "half", "closed"} {
		if err := d.moveHinge(t.Context(), fold); err != nil || hingeOf("DUO") != fold {
			t.Errorf("moved to %s: the phone says %q (%v)", fold, hingeOf("DUO"), err)
		}
	}
	t.Setenv("AXX_TEST_SPRINGBOARD", "refuses")
	if err := d.moveHinge(t.Context(), "open"); err == nil || !strings.Contains(err.Error(), "this iOS has no hinge tool") {
		t.Errorf("a SpringBoard that cannot move the hinge: %v", err)
	}
	t.Setenv("AXX_TEST_SPRINGBOARD", "silent")
	if err := d.moveHinge(t.Context(), "open"); err == nil || !strings.Contains(err.Error(), "did not move the phone's hinge") {
		t.Errorf("a SpringBoard that does not answer: %v", err)
	}
}

// How round a screen's corners are is what Xcode has for the device type, per screen: an iPhone
// Duo's outer screen round at its free side and nearly square at its spine, its inner one round
// all round, turned as the screen stands in the device.
func TestAScreensCornersAreAsXcodeHasThem(t *testing.T) {
	duo := []byte(`{"capabilities":{"displays":[
		{"screenID":1,"cornerRadiusUL":8,"cornerRadiusUR":59,"cornerRadiusLR":59,"cornerRadiusLL":8,"scale":3,"hdpi":460,"nativeOrientation":0},
		{"screenID":3,"cornerRadiusUL":10,"cornerRadiusUR":20,"cornerRadiusLR":30,"cornerRadiusLL":40,"scale":3,"hdpi":460,"nativeOrientation":270}]}}`)
	m := func(points float64) float64 { return points * 3 / 460 * 0.0254 }
	for _, c := range []struct {
		screen int64
		want   [4]float64
	}{
		{0, [4]float64{m(8), m(59), m(59), m(8)}},
		{1, [4]float64{m(8), m(59), m(59), m(8)}},
		// Turned three quarters clockwise: its upper left is what was its upper right.
		{3, [4]float64{m(20), m(30), m(40), m(10)}},
	} {
		got, err := cornersOf(duo, c.screen)
		if err != nil || got != c.want {
			t.Errorf("screen %d: %v (%v), want %v", c.screen, got, err, c.want)
		}
	}
	if _, err := cornersOf(duo, 2); err == nil {
		t.Error("a screen the device type does not list has corners")
	}
}
