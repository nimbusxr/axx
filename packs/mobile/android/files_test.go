package mobileandroid

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// cutADB is a stand-in for adb with a device whose "app's folder" is one of
// this machine, and which it loses in the middle of the first cuts of the
// commands that match what: as adb does, exec-out ends then without an error
// and with half of the file, and shell with the status 255.
func cutADB(t *testing.T, what string, cuts int) (files adbFiles, folder, asked string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	grace := offlineGrace
	offlineGrace = time.Second
	t.Cleanup(func() { offlineGrace = grace })
	dir := t.TempDir()
	folder, asked = filepath.Join(dir, "app"), filepath.Join(dir, "asked")
	if err := os.MkdirAll(filepath.Join(folder, "axx-models"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
shift 2 # -s <serial>
how=$1; shift
[ "$how" = get-state ] && { echo get-state >> '` + asked + `'; echo device; exit 0; }
[ "$1" = -T ] && shift
PATH="$(dirname "$0"):$PATH"
cd '` + folder + `' || exit 1
echo "$how $*" >> '` + asked + `'
case "$how $*" in *'` + what + `'*)
  n=$(cat ../cuts 2>/dev/null || echo 0)
  if [ "$n" -lt ` + strconv.Itoa(cuts) + ` ]; then
    echo $((n+1)) > ../cuts
    if [ "$how" = exec-out ]; then eval "$*" | head -c 7; exit 0; fi
    exit 255
  fi ;;
esac
eval "$*"
`
	adb := filepath.Join(dir, "adb")
	for name, does := range map[string]string{"adb": script, "run-as": "#!/bin/sh\nshift\nexec \"$@\"\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(does), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return adbFiles{sdk: &sdk{adb: adb}, serial: "emulator-5554", pkg: "example.parcels.courier", dir: "axx-models", app: "courier"}, folder, asked
}

// A file of an app is read whole or not at all: adb that loses the device in
// the middle of it says nothing of that, and what it had by then is no file.
func TestAnAppsFileIsNeverReadCutShort(t *testing.T) {
	// Its bytes come as they are, whatever they are.
	const body = "\x00\r\n{\"reference\": \"PX-MOB-9487\"}\n%s \xff"
	for _, c := range []struct {
		name, what string
		cuts       int
		fails      bool
	}{
		{"never lost", "nothing", 0, false},
		{"lost in the middle of the file", "cat ", 1, false},
		{"lost before the file", "echo yes", 1, false},
		{"lost each time", "cat ", 9, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, folder, asked := cutADB(t, c.what, c.cuts)
			if err := os.WriteFile(filepath.Join(folder, "axx-models", "it's a stub.axxmodel"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			got, there, err := f.Read(t.Context(), "it's a stub.axxmodel")
			if c.fails {
				if err == nil || there || len(got) > 0 || !strings.Contains(err.Error(), "adb lost the device before the end of the file") {
					t.Errorf("read %q, there: %v, %v: want no file, and why", got, there, err)
				}
				return
			}
			if err != nil || !there || string(got) != body {
				log, _ := os.ReadFile(asked)
				t.Errorf("read %q, there: %v, %v; adb was asked:\n%s", got, there, err, log)
			}
		})
	}
	f, _, _ := cutADB(t, "nothing", 0)
	if got, there, err := f.Read(t.Context(), "none.axxmodel"); got != nil || there || err != nil {
		t.Errorf("a file that is not there is read as %q, there: %v, %v", got, there, err)
	}
}

// A file written and a folder listed or emptied as adb loses the device are
// done again. A folder it could not list is no empty folder: an app would
// start on its real models, as if it had no stubs.
func TestAnAppsFilesAreWrittenAndListedAgain(t *testing.T) {
	f, folder, _ := cutADB(t, "cat > ", 1)
	if err := f.Write(t.Context(), "notes/a.txt", []byte("four parcels\n")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(folder, "axx-models", "notes", "a.txt")); err != nil || string(b) != "four parcels\n" {
		t.Errorf("wrote %q, %v", b, err)
	}

	f, folder, _ = cutADB(t, "-type f", 1)
	if err := os.WriteFile(filepath.Join(folder, "axx-models", "a.axxmodel"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if names, err := f.List(t.Context(), 10); err != nil || !slices.Equal(names, []string{"a.axxmodel"}) {
		t.Errorf("listed %v, %v", names, err)
	}
	f, _, _ = cutADB(t, "-type f", 9)
	if names, err := f.List(t.Context(), 10); err == nil {
		t.Errorf("a folder adb could not list is listed as %v", names)
	}
	f, folder, _ = cutADB(t, "nothing", 0)
	if err := os.RemoveAll(filepath.Join(folder, "axx-models")); err != nil {
		t.Fatal(err)
	}
	if names, err := f.List(t.Context(), 10); err != nil || len(names) > 0 {
		t.Errorf("a folder that is not there is listed as %v, %v", names, err)
	}

	f, folder, _ = cutADB(t, "rm -rf", 1)
	if err := os.WriteFile(filepath.Join(folder, "axx-models", "a.axxmodel"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Empty(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(folder, "axx-models")); len(left) > 0 {
		t.Errorf("the emptied folder has %v", left)
	}
}
