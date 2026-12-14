package mobileios

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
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
		if got, err := screenFor(duo, fold); err != nil || got != want {
			t.Errorf("%s: screen %d (%v), want %d", fold, got, err, want)
		}
	}
	if _, err := screenFor([]wdaScreen{{DisplayID: 1, IsMain: true}}, "open"); err == nil {
		t.Error("a phone with one screen gave a screen to show open")
	}
}
