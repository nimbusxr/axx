//go:build integration

package mobileandroid

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/courierapi"
)

// The integration tests run the parcels example's couriers' app on an
// emulator axx starts: AXX_ANDROID_AVD, or parcels-pixel
// (../../../examples/parcels/courier/android/create-emulator.sh), with the
// app built (./gradlew assembleDebug there). The fold step's test folds the
// phone of parcels-fold (create-emulator.sh parcels-fold), a folding phone.

var courierAPK = filepath.Join("..", "..", "..", "examples", "parcels", "courier", "android", "app", "build", "outputs", "apk", "debug", "app-debug.apk")

func avd(t *testing.T) string {
	t.Helper()
	if _, err := findSDK(); err != nil {
		t.Skipf("no Android SDK: %v", err)
	}
	if name := os.Getenv("AXX_ANDROID_AVD"); name != "" {
		return name
	}
	return "parcels-pixel"
}

func apk(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(courierAPK)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the couriers' app is not built: run ./gradlew assembleDebug in examples/parcels/courier/android (%v)", err)
	}
	return p
}

// logsOnFailure prints, when the test fails, the end of the logs the pack keeps: the
// UiAutomator2 server's and the emulator's, which say why a device stopped answering.
func logsOnFailure(t *testing.T, h *cloudtest.Harness) {
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		logs, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "*.log"))
		for _, l := range logs {
			b, _ := os.ReadFile(l)
			lines := strings.Split(string(b), "\n")
			t.Logf("the end of %s:\n%s", filepath.Base(l), strings.Join(lines[max(0, len(lines)-80):], "\n"))
		}
		// What crashed on the devices: a process that died, the server's among them.
		s, err := findSDK()
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		serials, _ := s.devices(ctx)
		for _, serial := range serials {
			out, _ := s.run(ctx, serial, "logcat", "-d", "-b", "crash")
			t.Logf("%s's crash log:\n%s", serial, out)
			// What each process that crashed logged before it did: its crash's log has how it
			// ended, not what led there (which of an app's models was loading, say).
			for _, pid := range crashed(out) {
				before, _ := s.run(ctx, serial, "logcat", "-d", "-v", "threadtime", "-b", "main,system", "--pid="+pid)
				lines := strings.Split(strings.TrimSpace(before), "\n")
				t.Logf("%s: the last lines of process %s before it crashed:\n%s", serial, pid, strings.Join(lines[max(0, len(lines)-200):], "\n"))
			}
			// What axx's scroll service was asked and answered: which view, whether it took the
			// scroll, whether it moved, and how many milliseconds after.
			out, _ = s.run(ctx, serial, "logcat", "-d", "-v", "time", "-s", "axx-scroll")
			asked := strings.Split(strings.TrimSpace(out), "\n")
			t.Logf("%s's scroll service's log:\n%s", serial, strings.Join(asked[max(0, len(asked)-60):], "\n"))
			// Which window has the focus, where a tap goes: the app's, or the notification shade's.
			out, _ = s.shell(ctx, serial, "dumpsys", "window", "displays")
			for _, line := range strings.Split(out, "\n") {
				if strings.Contains(line, "mCurrentFocus=") || strings.Contains(line, "mFocusedApp=") {
					t.Logf("%s: %s", serial, strings.TrimSpace(line))
				}
			}
		}
	})
}

// crashedPID is a crashed process's ID in a device's crash log: a native crash's ("pid: 4449,
// tid: 4866") or an app's exception's ("Process: example.parcels.courier, PID: 4449").
var crashedPID = regexp.MustCompile(`(?:\bpid: |, PID: )(\d+)`)

// crashed is the IDs of the processes a device's crash log has, each once, in its order.
func crashed(log string) []string {
	var pids []string
	for _, m := range crashedPID.FindAllStringSubmatch(log, -1) {
		if !slices.Contains(pids, m[1]) {
			pids = append(pids, m[1])
		}
	}
	return pids
}

// near checks that the scenario's device was put at a latitude and longitude
// (emu geo fix), as its resets say.
func near(t *testing.T, h *cloudtest.Harness, lat, lon float64) {
	t.Helper()
	want := "location " + strconv.FormatFloat(lat, 'f', -1, 64) + ", " + strconv.FormatFloat(lon, 'f', -1, 64)
	_ = mobilecore.OnDevice(h.SC, "courier", func(_ context.Context, d mobilecore.Device) error {
		if resets := resetsOf(d); !slices.Contains(resets, want) {
			t.Errorf("the device's resets are %v, want %q among them", resets, want)
		}
		return nil
	})
}

// resetsOf are what the scenario's device says it reset: the device may be
// one the axx host runs, which says it over the wire.
func resetsOf(d mobilecore.Device) []string {
	switch r := d.Describe()["resets"].(type) {
	case []string:
		return r
	case []any:
		out := make([]string, 0, len(r))
		for _, v := range r {
			out = append(out, fmt.Sprint(v))
		}
		return out
	}
	return nil
}

// adbOf is the SDK and the serial of the scenario's device, for what a test
// does to it behind the pack's back.
func adbOf(t *testing.T, d mobilecore.Device) (*sdk, string) {
	t.Helper()
	s, err := findSDK()
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := d.Describe()["device"].(string)
	if serial == "" {
		t.Fatalf("the courier app's device names no serial: %v", d.Describe())
	}
	return s, serial
}

func signIn(h *cloudtest.Harness) {
	h.OK(`the courier app is launched`)
	h.OK(`the "Sign in" button is disabled in the courier app`)
	h.OK(`the "Courier ID" field in the courier app is filled with "CR-LEJ-12"`)
	h.OK(`the "PIN" field in the courier app is filled with "${env:COURIER_PIN}"`)
	h.OK(`the "Sign in" button is tapped in the courier app`)
}

// A courier finds a parcel far down a long round. The round is a list that makes its rows as it
// scrolls (a LazyColumn), so the screen has nothing of a row further on: the step asks the list
// for a page at a time until the row shows. A row that went off the top on the way is looked for
// up first, with no trip to the round's end.
func TestACourierFindsAParcelFarDownTheRoundOnAnEmulator(t *testing.T) {
	courierapi.LongRound(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"},
	})
	signIn(h)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "PX-MOB-9401" list item is shown in the courier app`)
	h.OK(`the "PX-MOB-9436" list item is scrolled into view in the courier app`)
	h.OK(`the "PX-MOB-9436" list item is shown in the courier app`)
	// Back up the round, by a tap: the step scrolls to its row itself.
	h.OK(`the "PX-MOB-9403" list item is tapped in the courier app`)
	h.OK(`the "Mark delivered" button is disabled in the courier app`)
	h.OK(`the courier app shows "PX-MOB-9403"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier corrects what a field holds: filled with another text, the field holds that text
// and nothing of what it held. The couriers' "Courier ID" is a Compose text field, which
// applies what it is given on its next recomposition. The UiAutomator2 server types into a
// field by reading what it holds and setting that and the text, so a field that was emptied
// and then typed into held both texts whenever the server read it before the app had emptied
// it: one time in two, on a busy machine. It is told to replace what the field holds.
func TestACourierCorrectsAFieldOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"host ports", "8400"},
	})
	h.OK(`the courier app is launched`)
	for range 5 {
		for _, id := range []string{"CR-LEJ-99", "CR-LEJ-12", "CR"} {
			h.OK(`the "Courier ID" field in the courier app is filled with "` + id + `"`)
			h.OK(`the "Courier ID" field in the courier app has the value "` + id + `"`)
		}
	}
	// With no text at all, it holds none.
	h.OK(`the "Courier ID" field in the courier app is filled with '""'`)
	h.OK(`the "Courier ID" field in the courier app has the value '""'`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier delivers a parcel on an emulator, with every step of the packs;
// the next scenario, on the same emulator, starts signed out, without the
// permission the first had, and Android asks for it. One emulator for both,
// as a run's worker has.
func TestCouriersOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)},
		{"device", avd(t)},
		{"permissions", "POST_NOTIFICATIONS"},
		{"timezone", "Europe/Berlin"},
		{"locale", "en-GB"},
		{"location", "51.3397, 12.3731"},
		{"host ports", "8400"}, // the courier app calls localhost:8400, the stand-in on this machine
	})
	signIn(h)
	near(t, h, 51.3397, 12.3731)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	// The UiAutomator2 server crashes now and then, its own process: the scenario goes on, on
	// a server started again.
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		s, serial := adbOf(t, d)
		_, err := s.shell(ctx, serial, "am", "force-stop", uia2Package)
		return err
	})
	h.OK(`the "PX-MOB-9401" list item is shown in the courier app`)
	_ = mobilecore.OnDevice(h.SC, "courier", func(_ context.Context, d mobilecore.Device) error {
		if resets := resetsOf(d); !slices.Contains(resets, "the UiAutomator2 server started again after it crashed") {
			t.Errorf("the server was not started again: the device's resets are %v", resets)
		}
		return nil
	})
	// adb loses an emulator for a moment now and then (one that stalls), and the server and what
	// the app reached as localhost go with it: the scenario goes on, and the app reaches this
	// machine again (it delivers the parcel below through localhost:8400).
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		s, serial := adbOf(t, d)
		_, err := s.run(ctx, serial, "reconnect")
		return err
	})
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		s, serial := adbOf(t, d)
		if out, err := s.run(ctx, serial, "reverse", "--list"); err != nil || !strings.Contains(out, "tcp:8400") {
			t.Errorf("the app does not reach localhost:8400 after adb lost the device: %q, %v", out, err)
		}
		return nil
	})
	h.OK(`the "Mark delivered" button is disabled in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the courier app shows "Mark PX-MOB-9401 delivered?"`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK(`the courier app shows a notification "PX-MOB-9401 delivered"`)
	h.OK(`the "Back to deliveries" button is tapped in the courier app`)
	h.OK(`the courier app does not show "PX-MOB-9401"`)
	h.OK("the courier app is swiped down")
	h.OK(`the courier app is opened with the "parcels-courier://deliveries/PX-MOB-9402" link`)
	h.OK(`the courier app shows "Prager Str. 3, 04103 Leipzig"`)
	h.OK("the courier app's back button is pressed")
	h.OK(`the courier app shows "Today's deliveries"`)
	h.OK("the courier app is sent to the background")
	h.OK("the courier app is brought back")
	h.OK("the courier app is restarted")
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	for _, l := range h.Sink.Logs {
		if strings.Contains(l, "4711") {
			t.Errorf("the PIN is in the logs: %s", l)
		}
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	h.NewScenario()
	// What the app reached as localhost went with the scenario before: this
	// one names its own.
	h.OK("the courier android app with the following properties:", [][]string{{"apk", apk(t)}, {"device", avd(t)}, {"host ports", "8400"}})
	h.OK(`the courier app is launched`)
	// Not where the scenario before left it: where an emulator starts.
	near(t, h, defaultLocation[0], defaultLocation[1])
	h.OK(`the courier app shows "Sign in"`)
	h.OK(`the "Courier ID" field in the courier app has the value '""'`)
	signIn(h)
	h.OK(`the courier app's dialog shows "send you notifications"`)
	h.OK(`the courier app's dialog is dismissed`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// recordingsKept checks that the scenario kept a trace of the courier app,
// its screen after each step, and a video of its phone as it ran, with a
// chapter for each step; and that the run kept one more, of its scenarios.
func recordingsKept(t *testing.T, h *cloudtest.Harness) {
	t.Helper()
	traces, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "traces", "*-courier-*.html"))
	videos, _ := filepath.Glob(filepath.Join(h.Dir, ".axx", "mobile", "videos", "test-*.mp4"))
	if len(traces) != 1 || len(videos) != 1 {
		t.Fatalf("traces %v, videos %v; the scenario's logs:\n%s", traces, videos, strings.Join(h.Sink.Logs, "\n"))
	}
	page, _ := os.ReadFile(traces[0])
	if n := strings.Count(string(page), "data:image/jpeg;base64,"); n < 5 {
		t.Errorf("the trace has %d screens, not one for each step from the app's start", n)
	}
	movie, _ := os.ReadFile(videos[0])
	if len(movie) < 8 || string(movie[4:8]) != "ftyp" || !bytes.Contains(movie, []byte("avcC")) {
		t.Errorf("the video is not H.264 in an MP4 file: %q", movie[:min(len(movie), 16)])
	}
	// The first step's chapter opens every video; steps that start in the same moment share one.
	for _, want := range []string{"chpl", "* the courier android app with the following properties:"} {
		if !bytes.Contains(movie, []byte(want)) {
			t.Errorf("the video's chapters lack %q", want)
		}
	}
	if err := h.Suite.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("AXX_KEEP_RECORDINGS"); dir != "" {
		_ = os.CopyFS(dir, os.DirFS(filepath.Join(h.Dir, ".axx", "mobile")))
	}
	run, err := os.ReadFile(filepath.Join(h.Dir, ".axx", "mobile", "videos", "run.mp4"))
	if err != nil || len(run) <= len(movie) || !bytes.Contains(run, []byte("✓ "+h.SC.Name)) {
		t.Errorf("the run's video is not the scenario's after cards: %d bytes, the scenario's %d (%v)", len(run), len(movie), err)
	}
}

// A scenario keeps what the settings ask: a trace and a video of its phone.
func TestRecordingsOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.NewWith(t, map[string]any{"mobile-core": map[string]any{"traces": "always", "videos": "always"}}, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"},
	})
	signIn(h)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK("the courier app is swiped down")
	// How the device is folded, which a demo draws it by: a folding phone's emulator (one whose
	// AVD has a hinge) says it is shut, partly open or unfolded, and a phone's says nothing.
	_ = mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		fold, err := d.(mobilecore.Folding).Fold(ctx)
		if err != nil {
			t.Errorf("how the device is folded: %v", err)
		}
		config, _ := os.ReadFile(filepath.Join(avdDir(avd(t)), "config.ini"))
		hinge := strings.Contains(string(config), "hw.sensor.hinge=yes")
		if folds := slices.Contains([]string{"closed", "half", "open"}, fold); folds != hinge {
			t.Errorf("the device says it is folded %q, and its AVD's hinge is %v", fold, hinge)
		}
		t.Logf("the device is folded %q", fold)
		return nil
	})
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
	recordingsKept(t, h)
}

// A courier shares the van's location and drives east along Grimmaische Straße at 50 km/h: the
// app hears the phone move, with its speed and course, and reports it; the scenario goes on while
// the phone travels, and waits for it to arrive.
func TestACourierSharesTheVanOnAnEmulator(t *testing.T) {
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)},
		{"device", avd(t)},
		{"permissions", "POST_NOTIFICATIONS, ACCESS_FINE_LOCATION"},
		{"timezone", "Europe/Berlin"},
		{"location", "51.3397, 12.3731"},
		{"host ports", "8400"},
	})
	signIn(h)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "Share van location" switch is tapped in the courier app`)
	h.OK("the courier app's phone starts traveling at 50 km/h through:", [][]string{{"51.3397", "12.3731"}, {"51.3397", "12.3760"}})
	h.OK("within 1m the courier app's phone reaches the end of its route")
	api.TheVanTravelled(t, [2]float64{51.3397, 12.3731}, [2]float64{51.3397, 12.3760}, 50/3.6, true)
}

// A courier delivers with the app in the background: the delivered notification's Next delivery
// action opens the next parcel, and the notification of that one, tapped, today's deliveries.
func TestACourierFollowsNotificationsOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"timezone", "Europe/Berlin"}, {"host ports", "8400"},
	})
	signIn(h)
	deliver := func(ref, signedBy string) {
		h.OK(`the "` + ref + `" list item is tapped in the courier app`)
		h.OK(`the "Signed by" field in the courier app is filled with "` + signedBy + `"`)
		h.OK(`the "Mark delivered" button is tapped in the courier app`)
		h.OK(`the "Confirm" button is tapped in the courier app`)
		h.OK(`the courier app shows "Delivered"`)
	}
	deliver("PX-MOB-9401", "Jonas Weber")
	h.OK("the courier app is sent to the background")
	h.OK(`the "Next delivery" action of the "PX-MOB-9401 delivered" notification is tapped in the courier app`)
	h.OK(`the courier app shows "Prager Str. 3, 04103 Leipzig"`)
	h.OK(`the "Signed by" field in the courier app is filled with "Lena Vogel"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK("the courier app is sent to the background")
	h.OK(`the "PX-MOB-9402 delivered" notification is tapped in the courier app`)
	h.OK(`the courier app shows "No deliveries left today."`)
}

// A courier attaches a file that is further down Android's file picker than its first screen.
// The picker has its grid of files in a view that scrolls too: asked for a page, that view only
// folds the picker's header away, and has no more to scroll, while the grid has pages left. The
// step asks each of them in turn (a look that asked the outer view alone stopped a page short of
// the file, on CI).
func TestACourierAttachesADocumentFurtherDownThePickerOnAnEmulator(t *testing.T) {
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	// The parcels example's documents: nine, more than the picker's grid shows at once.
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "examples", "parcels", "acceptance", "features", "courier-app-documents", "documents"))
	if err != nil {
		t.Fatal(err)
	}
	var documents []string
	for _, name := range []string{
		"safe-place-PX-MOB-9481.pdf", "parcel-at-door.jpg", "house-number.jpg", "label-PX-MOB-9489.jpg", "parcel-and-dog.jpg",
		"parcel-and-person.jpg", "safe-place-PX-MOB-9487.jpg", "parcel-cut-off.jpg", "crushed-parcel.jpg",
	} {
		documents = append(documents, filepath.Join(dir, name))
	}
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"}, {"documents", strings.Join(documents, ", ")},
	})
	signIn(h)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Attach document" button is tapped in the courier app`)
	h.OK(`the "Show roots" button is tapped in the courier app`)
	h.OK(`the "Downloads" text is tapped in the courier app`)
	h.OK(`the "crushed-parcel.jpg" text is scrolled into view in the courier app`)
	h.OK(`the "crushed-parcel.jpg" text is tapped in the courier app`)
	h.OK(`within 30s the courier app shows "crushed-parcel.jpg attached"`)
	if docs := api.Documents(); len(docs) != 1 || docs[0].Name != "crushed-parcel.jpg" {
		t.Errorf("the service has %+v, want crushed-parcel.jpg", docs)
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A courier attaches a document from the phone's files to a delivery: the recipient's leave to
// put the parcel in his garage, which the documents property put in Downloads, picked in the
// system's file picker as a courier picks it.
func TestACourierAttachesADocumentOnAnEmulator(t *testing.T) {
	api := courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	pdf := courierapi.SafePlaceAuthorization(t)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"}, {"documents", pdf},
	})
	signIn(h)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Attach document" button is tapped in the courier app`)
	h.OK(`the "Show roots" button is tapped in the courier app`)
	h.OK(`the "Downloads" text is tapped in the courier app`)
	h.OK(`the "safe-place-PX-MOB-9401.pdf" text is tapped in the courier app`)
	h.OK(`the courier app shows "safe-place-PX-MOB-9401.pdf attached"`)
	want, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	docs := api.Documents()
	if len(docs) != 1 || docs[0].Reference != "PX-MOB-9401" || docs[0].Name != "safe-place-PX-MOB-9401.pdf" ||
		docs[0].ContentType != "application/pdf" || !bytes.Equal(docs[0].Content, want) {
		t.Errorf("the service has %+v, want PX-MOB-9401's safe-place-PX-MOB-9401.pdf (application/pdf, %d bytes)", docs, len(want))
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	// The next scenario on the emulator finds nothing a scenario before put in its Downloads.
	h.NewScenario()
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"},
	})
	signIn(h)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Attach document" button is tapped in the courier app`)
	h.OK(`the "Show roots" button is tapped in the courier app`)
	h.OK(`the "Downloads" text is tapped in the courier app`)
	h.OK(`the courier app does not show "safe-place-PX-MOB-9401.pdf"`)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// The round reminder, background work Android runs hourly, runs now: the courier, in another app,
// is told how many deliveries are left today. Once the courier delivers one, it runs again, though
// its hour has not passed (axx tells WorkManager it has), and tells of the one left. A name the
// app's work does not have fails, naming the work it has.
func TestACourierIsRemindedOfTheRoundOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	h.OK("the courier android app with the following properties:", [][]string{
		{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"timezone", "Europe/Berlin"}, {"host ports", "8400"},
	})
	signIn(h)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK("the courier app is sent to the background")
	_ = h.Fails(`the "round-reminders" background task is run in the courier app`, `its background tasks are "round-reminder"`)
	h.OK(`the "round-reminder" background task is run in the courier app`)
	h.OK(`within 30s the courier app shows a notification "2 deliveries left today"`)
	h.OK(`the courier app shows a notification "Next: PX-MOB-9401"`)
	h.OK("the courier app is brought back")
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK("the courier app is sent to the background")
	// Its worker's class names it too.
	h.OK(`the "RoundReminderWorker" background task is run in the courier app`)
	h.OK(`within 30s the courier app shows a notification "1 delivery left today"`)
}

// A courier folds the phone and opens it again: the app goes on where it was, on the screen
// that shows, and a tap lands on it there. The next scenario finds the phone as the run found
// it, whatever the one before left. On a folding phone's emulator (AXX_ANDROID_AVD names one,
// whose AVD has a hinge); a phone that does not fold says so.
func TestACourierFoldsThePhoneOnAnEmulator(t *testing.T) {
	courierapi.Start(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	logsOnFailure(t, h)
	register := func() {
		h.OK("the courier android app with the following properties:", [][]string{
			{"apk", apk(t)}, {"device", avd(t)}, {"permissions", "POST_NOTIFICATIONS"}, {"host ports", "8400"},
		})
	}
	folded := func() string {
		var fold string
		if err := mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
			var err error
			fold, err = d.(mobilecore.Folding).Fold(ctx)
			return err
		}); err != nil {
			t.Fatalf("how the device is folded: %v", err)
		}
		return fold
	}
	register()
	config, _ := os.ReadFile(filepath.Join(avdDir(avd(t)), "config.ini"))
	if !strings.Contains(string(config), "hw.sensor.hinge=yes") {
		h.OK(`the courier app is launched`)
		_ = h.Fails(`the courier app's phone is folded`, "does not fold")
		if err := h.End("passed"); err != nil {
			t.Fatal(err)
		}
		return
	}
	signIn(h)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	found := folded()
	t.Logf("the run found the phone %q", found)
	// Each way it is left, ending on another than the run found it.
	ways := []struct{ step, fold string }{{"folded", "closed"}, {"half folded", "half"}, {"unfolded", "open"}, {"folded", "closed"}}
	if found == "closed" {
		ways = append(ways, struct{ step, fold string }{"unfolded", "open"})
	}
	for i, w := range ways {
		h.OK(`the courier app's phone is ` + w.step)
		// A field filled at once: the app draws its page anew for the screen it shows on now, and
		// the field the step found can be gone as it types (CI's folding emulator, once).
		if i > 0 {
			h.OK(`the "Signed by" field in the courier app is filled with "A. Scholz"`)
		}
		if got := folded(); got != w.fold {
			t.Fatalf("after %q the phone says it is %q, want %q", w.step, got, w.fold)
		}
		// The app is in front, where it was.
		if i == 0 {
			h.OK(`the courier app shows "Hello, Hanna Wolf"`)
			h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
		}
		h.OK(`the courier app shows "PX-MOB-9401"`)
		h.OK(`the "Mark delivered" button is shown in the courier app`)
	}
	// As it is already: nothing to do.
	h.OK(`the courier app's phone is ` + ways[len(ways)-1].step)
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	h.NewScenario()
	register()
	h.OK(`the courier app is launched`)
	if got := folded(); got != found {
		t.Errorf("the next scenario starts with the phone %q; the run found it %q", got, found)
	}
	// Before the app is launched in a scenario, too: the phone it starts on.
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
	h.NewScenario()
	register()
	h.OK(`the courier app's phone is half folded`)
	h.OK(`the courier app is launched`)
	h.OK(`the courier app shows "Sign in"`)
	if got := folded(); got != "half" {
		t.Errorf("the app was launched on a phone that says it is %q, want half", got)
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}
