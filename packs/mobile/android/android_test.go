package mobileandroid

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium/appiumtest"
)

// screens are the courier app's screens, as Appium's UiAutomator2 driver
// reads them (captured from the app on an emulator).
func screens(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	files, _ := filepath.Glob("testdata/courier/*.xml")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".xml")] = string(b)
	}
	return out
}

// at is the locator the pack finds the control named name on a screen by:
// the outermost control whose texts include it.
func at(t *testing.T, screens map[string]string, screen, name string) string {
	t.Helper()
	s, err := parseSource(screens[screen])
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range s.Visible() {
		if n.Clickable && slices.Contains(n.Texts(), name) {
			return n.Value
		}
	}
	t.Fatalf("no control %q on %s", name, screen)
	return ""
}

// named is the locator of the control whose own name is name.
func named(t *testing.T, screen, name string) string {
	t.Helper()
	s, err := parseSource(screens(t)[screen])
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range s.Visible() {
		if n.Name() == name {
			return n.Value
		}
	}
	t.Fatalf("no control %q on %s", name, screen)
	return ""
}

// courier is the fake courier app: its screens, and where taps lead.
func courier(t *testing.T) *appiumtest.Server {
	t.Helper()
	sc := screens(t)
	return appiumtest.Start(t, appiumtest.App{
		Screens: sc,
		Start:   "sign-in",
		Taps: map[string]string{
			at(t, sc, "sign-in-filled", "Sign in"):  "permission",
			"accept permission":                     "deliveries",
			"dismiss permission":                    "deliveries",
			at(t, sc, "deliveries", "PX-MOB-9401"):  "delivery",
			at(t, sc, "delivery", "Mark delivered"): "confirm",
			at(t, sc, "confirm", "Confirm"):         "delivered",
			at(t, sc, "confirm", "Cancel"):          "delivery",
		},
		Links:         map[string]string{"parcels-courier://deliveries/PX-MOB-9401": "delivery"},
		Alerts:        map[string]string{"permission": "Allow Parcels Courier to send you notifications?"},
		Notifications: "notifications",
	})
}

// A screen UiAutomator2 fails to read as it changes ("cannot set AccessibilityNodeInfo's field
// 'mSealed'") is read again a moment later.
func TestAScreenReadAsItChangesIsReadAgain(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	app.Unsealed(2)
	err := mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
		_, err := d.Screen(ctx)
		return err
	})
	if err != nil {
		t.Fatalf("a screen read twice as it changed: %v", err)
	}
}

func register(h *cloudtest.Harness, url string, rows ...[]string) {
	h.OK("the courier android app with the following properties:", append([][]string{{"package", "example.parcels.courier"}, {"appium", url}}, rows...))
}

// A courier signs in, allows notifications and marks a parcel delivered:
// every step of the pack, on the app's own screens.
func TestACourierDelivers(t *testing.T) {
	app := courier(t)
	// The dialog's button moves in: the screen read shows it before it is there.
	app.Moving(at(t, screens(t), "confirm", "Confirm"), 2)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL, []string{"locale", "de-DE"})
	h.OK("the courier app is launched")
	h.OK(`the courier app shows "Sign in"`)
	h.OK(`the "Sign in" button is disabled in the courier app`)
	h.OK(`the "Courier ID" field in the courier app has the value '""'`)
	h.OK(`the "Courier ID" field in the courier app is filled with "CR-LEJ-12"`)
	h.OK(`the "PIN" field in the courier app is filled with '"4711"'`)
	app.Show("sign-in-filled")
	h.OK(`the "Courier ID" field in the courier app has the value "CR-LEJ-12"`)
	h.OK(`the "Sign in" button is enabled in the courier app`)
	h.OK(`the "Sign in" button is tapped in the courier app`)
	h.OK(`the courier app's dialog shows "send you notifications"`)
	h.OK(`the courier app's dialog is accepted`)
	h.OK(`the courier app shows "Hello, Hanna Wolf"`)
	h.OK(`the "PX-MOB-9401" list item is shown in the courier app`)
	h.OK(`the "PX-MOB-9401" list item is tapped in the courier app`)
	h.OK(`the "Signed by" field in the courier app is filled with "Jonas Weber"`)
	h.OK(`the "Mark delivered" button is tapped in the courier app`)
	h.OK(`the courier app shows "Mark PX-MOB-9401 delivered?"`)
	// The dialog's button drawn again between finding it and tapping it, as on a slow machine: the
	// server no longer has it, and the step finds it again.
	app.Expiring(1)
	h.OK(`the "Confirm" button is tapped in the courier app`)
	h.OK(`the courier app shows "Delivered"`)
	h.OK(`the courier app shows a notification "PX-MOB-9401 delivered"`)
	// A value in a step's own text follows the rule (ADR 0014).
	h.ValueFails(`the courier app shows a notification "9401"`, `9401 reads as an integer, and only text fits here: write '"9401"' for the text`)
	h.ValueFails(`within 1s the courier app's dialog shows "9401"`, `9401 reads as an integer, and only text fits here: write '"9401"' for the text`)
	h.OK(`the courier app shows a notification '"9401"'`)
	h.OK(`the courier app does not show "Mark delivered"`)
	h.OK("the courier app's back button is pressed")
	h.OK(`the courier app is opened with the "parcels-courier://deliveries/PX-MOB-9401" link`)
	h.OK(`the courier app shows "Karl-Liebknecht-Str. 12, 04107 Leipzig"`)
	h.OK("the courier app is swiped down")
	h.OK("the courier app is sent to the background")
	h.OK("the courier app is brought back")
	h.OK("the courier app is restarted")
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}

	caps := app.Capabilities()
	for key, want := range map[string]any{
		"platformName": "Android", "appium:automationName": "UiAutomator2", "appium:appPackage": "example.parcels.courier",
		"appium:noReset": false, "appium:autoLaunch": false, "appium:autoGrantPermissions": false,
		"appium:language": "de", "appium:locale": "DE",
	} {
		if caps[key] != want {
			t.Errorf("capability %s: %v, want %v", key, caps[key], want)
		}
	}
	cmds := strings.Join(app.Commands(), "\n")
	for _, want := range []string{
		`mobile: activateApp [{"appId":"example.parcels.courier"}]`,
		"mobile: replaceElementValue", `"text":"CR-LEJ-12"`, `"text":"4711"`, "accept alert", `"text":"Jonas Weber"`, "mobile: openNotifications", "back",
		`mobile: deepLink [{"package":"example.parcels.courier","url":"parcels-courier://deliveries/PX-MOB-9401","waitForLaunch":true}]`,
		`"direction":"down"`, `mobile: backgroundApp [{"seconds":-1}]`, `mobile: terminateApp`, "end session",
	} {
		if !strings.Contains(cmds, want) {
			t.Errorf("no %s in:\n%s", want, cmds)
		}
	}
}

// A dialog still coming in has no text yet, and an answer then is lost: the
// dialog is answered once its text shows.
func TestADialogComingIn(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	app.Show("permission")
	app.Arriving(1)
	h.OK("the courier app's dialog is dismissed")
	if app.Screen() != "deliveries" {
		t.Errorf("the dialog is still shown: the app is on %s", app.Screen())
	}
	_ = h.End("passed")
}

// A dialog drawn again as it is read (UiAutomator2's stale element, on a busy runner) is read
// again, and answered.
func TestADialogDrawnAgain(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	app.Show("permission")
	app.StaleAlerts(2)
	h.OK("the courier app's dialog is accepted")
	if app.Screen() != "deliveries" {
		t.Errorf("the dialog is still shown: the app is on %s", app.Screen())
	}
	_ = h.End("passed")
}

// What a failed step says: the controls there are, a value, a dialog there
// is not. Each attaches what the app showed.
func TestFailures(t *testing.T) {
	app := courier(t)
	t.Setenv("COURIER_PIN", "4711")
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	_ = h.Fails(`the "Sign in" button is tapped in the courier app`, "the courier app is not running: launch it")
	h.OK("the courier app is launched")
	withShortWaits(t)
	_ = h.Fails(`the "Log in" button is tapped in the courier app`, `No button named "Log in" in the courier app; 1 buttons:`)
	_ = h.Fails(`the "Courier" field in the courier app is filled with "x"`, "Courier ID")
	_ = h.Fails(`within 1s the courier app shows "Today's deliveries"`, `The courier app does not show "Today's deliveries"`)
	// What the screen shows, which says where the text is.
	if err := h.Fails(`within 1s the courier app does not show "Sign in"`, `The courier app shows "Sign in"`); !strings.Contains(err.Error(), "Courier ID") {
		t.Errorf("the failure does not say what the screen shows: %v", err)
	}
	_ = h.Fails(`within 1s the "Sign in" button is enabled in the courier app`, `The "Sign in" button in the courier app is not enabled`)
	_ = h.Fails(`the courier app's dialog is accepted`, "The courier app shows no dialog")
	_ = h.Fails(`within 1s the courier app shows a notification "PX-MOB-9402 delivered"`, `The device of the courier app shows no notification "PX-MOB-9402 delivered"`)
	if app.Screen() != "sign-in" {
		t.Errorf("the notifications stayed open over the app: %s", app.Screen())
	}
	app.Show("sign-in-filled")
	err := h.Fails(`within 1s the "Courier ID" field in the courier app has the value "${env:COURIER_PIN}"`, "does not have the value")
	if strings.Contains(err.Error(), "4711") {
		t.Errorf("the secret is in the failure: %v", err)
	}
	app.Show("permission")
	h.OK(`the "Don't allow" button is shown in the courier app`) // a typographic apostrophe on the screen
	var shots int
	for _, a := range h.Sink.Attachments {
		if a.MediaType == "image/png" && a.Name == "the courier app" {
			shots++
		}
	}
	if shots == 0 {
		t.Error("a failed step attaches what the app showed")
	}
	_ = h.End("failed")
}

// A control no name tells apart is found by its id or by an XPath.
func TestSelectors(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	app.Show("permission")
	h.OK(`the "id=com.android.permissioncontroller:id/permission_deny_button" button is tapped in the courier app`)
	h.OK(`the "xpath=` + strings.ReplaceAll(named(t, "permission", "Allow"), `"`, `'`) + `" element is shown in the courier app`)
	withShortWaits(t)
	_ = h.Fails(`the "id=nothing" button is tapped in the courier app`, `No button in the courier app matches "id=nothing"`)
	_ = h.End("passed")
}

func withShortWaits(t *testing.T) {
	t.Helper()
	t.Cleanup(mobilecore.SetActionTimeout(300 * time.Millisecond))
}

func TestRegistrationErrors(t *testing.T) {
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	document, err := filepath.Abs("android_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rows [][]string
		want string
	}{
		{[][]string{{"device", "Pixel_9"}}, "needs its apk, or the package of an app the device has"},
		{[][]string{{"package", "p"}}, "needs a device"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"locale", "German"}}, "is not a language and region"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"timezone", "Berlin/Mitte"}}, "is not a time zone"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"location", "Leipzig"}}, "is not a latitude and a longitude"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"permissions", "notify me"}}, "is not a permission"},
		{[][]string{{"package", "p"}, {"appium", "farm.example"}}, "is not an http(s) URL"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"capability.bstack:options", "{}"}}, "are for its appium server"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"photos", "fixtures/no-such-photo.jpg"}}, `the courier android app's photo "fixtures/no-such-photo.jpg"`},
		{[][]string{{"package", "p"}, {"device", "d"}, {"documents", "fixtures/no-such-document.pdf"}}, `the courier android app's documents: "fixtures/no-such-document.pdf"`},
		{[][]string{{"package", "p"}, {"appium", "http://farm.example"}, {"documents", document}}, "documents are put on devices axx runs"},
		{[][]string{{"package", "p"}, {"device", "d"}, {"screen", "big"}}, `unknown android app property "screen"`},
		{[][]string{{"package", "p"}, {"device", "d"}, {"host ports", "5500, web"}}, `host port "web" is not a port`},
		{[][]string{{"package", "p"}, {"appium", "http://farm.example"}, {"host ports", "5500"}}, "host ports are for a device axx runs"},
	} {
		_ = h.Fails("the courier android app with the following properties:", c.want, c.rows)
	}
}

func TestHostPorts(t *testing.T) {
	sc := core.NewScenario(t.Context(), core.ScenarioInfo{}, nil, nil)
	a, err := parseApp(sc, "wallet", &core.Table{Rows: [][]string{{"package", "p"}, {"device", "d"}, {"host ports", "5500, 8090,8089"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.hostPorts, []int{5500, 8090, 8089}) {
		t.Errorf("host ports: %v", a.hostPorts)
	}
}

// Chrome's command line reaches the device whole: adb joins a command's
// arguments with spaces, so the shell script is one argument.
func TestSkipBrowserWelcome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	adb := filepath.Join(dir, "adb")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s|' \"$a\"; done >> " + log + "\necho >> " + log + "\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	skipBrowserWelcome(t.Context(), &sdk{adb: adb}, "emulator-5554")
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "-s|emulator-5554|shell|echo '_ --disable-fre --no-default-browser-check --no-first-run' > /data/local/tmp/chrome-command-line|"
	if !slices.Contains(strings.Split(string(b), "\n"), want) {
		t.Errorf("adb calls:\n%s\nwant the line %s", b, want)
	}
}

// An emulator reports where it is every second while its scenario runs, as a phone's GPS does,
// and stops when the scenario gives it back: the next scenario gets no fix of this one's.
func TestTheEmulatorKeepsReportingWhereItIs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	adb := filepath.Join(dir, "adb")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s|' \"$a\"; done >> " + log + "\necho >> " + log + "\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	fixes := func() int {
		b, _ := os.ReadFile(log)
		return strings.Count(string(b), "-s|emulator-5554|emu|geo|fix|12.3731|51.3397|\n")
	}
	d := &running{sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	d.feedLocation("12.3731", "51.3397")
	time.Sleep(2500 * time.Millisecond)
	d.releaseDevice()
	sent := fixes()
	if sent < 2 {
		t.Errorf("%d fixes in 2.5 seconds, want one a second", sent)
	}
	time.Sleep(1500 * time.Millisecond)
	if after := fixes(); after != sent {
		t.Errorf("%d fixes after the scenario gave the emulator back", after-sent)
	}
}

// A scenario's photos go in the library's DCIM/axx folder, indexed before the app starts; and
// every reset first takes the photos an earlier scenario put there out of the media store and
// off the device.
func TestPhotosGoInTheLibraryAndOutAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	adb := filepath.Join(dir, "adb")
	// The media store has both photos once they are pushed.
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s|' \"$a\"; done >> " + log + "\necho >> " + log +
		"\ncase \"$*\" in *'content query'*) printf 'Row: 0 _id=1\\nRow: 1 _id=2\\n';; esac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	begin := filepath.Join(dir, "begin.jpg")
	end := filepath.Join(dir, "end.jpg")
	for _, f := range []string{begin, end} {
		if err := os.WriteFile(f, []byte("jpeg"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := &running{app: &app{name: "dtcd", photos: []string{begin, end}}, sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	if err := d.putPhotos(t.Context()); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(b)), "\n")
	want := []string{
		`-s|emulator-5554|shell|content delete --uri content://media/external/file --where "_data LIKE '%/DCIM/axx/%'"|`,
		"-s|emulator-5554|shell|rm|-rf|/sdcard/DCIM/axx|",
		"-s|emulator-5554|shell|mkdir|-p|/sdcard/DCIM/axx|",
		"-s|emulator-5554|push|" + begin + "|/sdcard/DCIM/axx/begin.jpg|",
		"-s|emulator-5554|shell|am|broadcast|-a|android.intent.action.MEDIA_SCANNER_SCAN_FILE|-d|file:///sdcard/DCIM/axx/begin.jpg|",
		"-s|emulator-5554|push|" + end + "|/sdcard/DCIM/axx/end.jpg|",
		"-s|emulator-5554|shell|am|broadcast|-a|android.intent.action.MEDIA_SCANNER_SCAN_FILE|-d|file:///sdcard/DCIM/axx/end.jpg|",
	}
	if len(calls) < len(want) || !slices.Equal(calls[:len(want)], want) {
		t.Errorf("adb calls:\n%s\nwant them to start:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Contains(d.resets, "photos: begin.jpg, end.jpg") {
		t.Errorf("resets %v", d.resets)
	}
}

// A scenario's documents go in the device's Downloads, indexed before the app starts. On an
// emulator axx started, every reset first empties Downloads (out of the media store, then off the
// device) and starts the system's file picker afresh; on a device of the project's, it takes out
// only the documents axx put there, which it lists on the device.
func TestDocumentsGoInDownloadsAndOutAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	adb := filepath.Join(dir, "adb")
	// Downloads has a document of a scenario before (a photo, "jpeg"), which the media store lets
	// go of once it is taken out, the device has Google's file picker, and the media store has
	// the documents once they are there.
	jpeg := sha256.Sum256([]byte("jpeg"))
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s|' \"$a\"; done >> " + log + "\necho >> " + log +
		"\ncase \"$*\" in *'ls -1A'*|*'cat '*) printf 'pod-PX-MOB-9402.jpg\\n';; *sha256sum*) printf '" + hex.EncodeToString(jpeg[:]) + "  ./pod-PX-MOB-9402.jpg\\n';; " +
		"*'pm list packages'*) printf 'package:com.google.android.documentsui\\n';; *'content query'*'_data LIKE'*pod-PX-MOB-9402*) ;; " +
		"*'content query'*) printf 'Row: 0 _display_name=safe-place PX-MOB-9401.pdf\\nRow: 1 _display_name=pod-PX-MOB-9402.jpg\\n';; esac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	pdf := filepath.Join(dir, "safe-place PX-MOB-9401.pdf")
	if err := os.WriteFile(pdf, []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls := func() []string {
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(log)
		return strings.Split(strings.TrimSpace(string(b)), "\n")
	}
	takeOut := `content delete --uri content://media/external/file --where '_data LIKE '\''%/Download/pod-PX-MOB-9402.jpg'\'' OR _data LIKE '\''%/Download/pod-PX-MOB-9402.jpg/%'\'''`
	gone := `content query --uri content://media/external/file --projection _id --where '_data LIKE '\''%/Download/pod-PX-MOB-9402.jpg'\'' OR _data LIKE '\''%/Download/pod-PX-MOB-9402.jpg/%'\'''`

	d := &running{app: &app{name: "courier", documents: []string{pdf}}, sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554", avd: "parcels-pixel"}}
	if err := d.putDocuments(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"-s|emulator-5554|shell|ls -1A '/sdcard/Download' 2>/dev/null || true|",
		"-s|emulator-5554|shell|pm list packages documentsui|",
		"-s|emulator-5554|shell|pm clear 'com.google.android.documentsui'|",
		"-s|emulator-5554|shell|" + takeOut + "|",
		"-s|emulator-5554|shell|rm -rf '/sdcard/Download/pod-PX-MOB-9402.jpg'|",
		"-s|emulator-5554|shell|" + gone + "|",
		"-s|emulator-5554|shell|mkdir -p '/sdcard/Download'|",
		"-s|emulator-5554|shell|cd '/sdcard/Download' 2>/dev/null && sha256sum './safe-place PX-MOB-9401.pdf' 2>/dev/null; true|",
		"-s|emulator-5554|push|" + pdf + "|/sdcard/Download/safe-place PX-MOB-9401.pdf|",
		"-s|emulator-5554|shell|am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d 'file:///sdcard/Download/safe-place PX-MOB-9401.pdf'|",
		`-s|emulator-5554|shell|content query --uri content://media/external/file --projection _display_name --where '_display_name IN ('\''safe-place PX-MOB-9401.pdf'\'') AND _data LIKE '\''%/Download/%'\'''|`,
	}
	if got := calls(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("adb calls on an emulator axx started:\n%s\nwant them to start:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Contains(d.resets, "documents in Downloads: safe-place PX-MOB-9401.pdf") {
		t.Errorf("resets %v", d.resets)
	}

	// A document of the scenario before's that this one puts there again stays as it is: a push
	// takes the file off the device first, and the media store, which forgets a file taken off
	// the device by its path a while after, would forget the new one too.
	again := filepath.Join(dir, "pod-PX-MOB-9402.jpg")
	if err := os.WriteFile(again, []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	d = &running{app: &app{name: "courier", documents: []string{again}}, sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554", avd: "parcels-pixel"}}
	if err := d.putDocuments(t.Context()); err != nil {
		t.Fatal(err)
	}
	want = []string{
		"-s|emulator-5554|shell|ls -1A '/sdcard/Download' 2>/dev/null || true|",
		"-s|emulator-5554|shell|pm list packages documentsui|",
		"-s|emulator-5554|shell|pm clear 'com.google.android.documentsui'|",
		"-s|emulator-5554|shell|mkdir -p '/sdcard/Download'|",
		"-s|emulator-5554|shell|cd '/sdcard/Download' 2>/dev/null && sha256sum './pod-PX-MOB-9402.jpg' 2>/dev/null; true|",
		"-s|emulator-5554|shell|am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d 'file:///sdcard/Download/pod-PX-MOB-9402.jpg'|",
	}
	if got := calls(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("adb calls of a document put there again:\n%s\nwant them to start:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Another document of its name is written over it where it is.
	if err := os.WriteFile(again, []byte("JPEG"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.putDocuments(t.Context()); err != nil {
		t.Fatal(err)
	}
	want = []string{
		"-s|emulator-5554|shell|ls -1A '/sdcard/Download' 2>/dev/null || true|",
		"-s|emulator-5554|shell|pm list packages documentsui|",
		"-s|emulator-5554|shell|pm clear 'com.google.android.documentsui'|",
		"-s|emulator-5554|shell|mkdir -p '/sdcard/Download'|",
		"-s|emulator-5554|shell|cd '/sdcard/Download' 2>/dev/null && sha256sum './pod-PX-MOB-9402.jpg' 2>/dev/null; true|",
		"-s|emulator-5554|push|" + again + "|/data/local/tmp/axx-document|",
		"-s|emulator-5554|shell|cat '/data/local/tmp/axx-document' > '/sdcard/Download/pod-PX-MOB-9402.jpg' && rm -f '/data/local/tmp/axx-document'|",
		"-s|emulator-5554|shell|am broadcast -a android.intent.action.MEDIA_SCANNER_SCAN_FILE -d 'file:///sdcard/Download/pod-PX-MOB-9402.jpg'|",
	}
	if got := calls(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("adb calls of another document of a name put there again:\n%s\nwant them to start:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// A device of the project's: only what axx listed goes, and its file picker is left as it is.
	d = &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: &device{serial: "R5CT1234"}}
	if err := d.putDocuments(t.Context()); err != nil {
		t.Fatal(err)
	}
	want = []string{
		"-s|R5CT1234|shell|cat '/data/local/tmp/axx-documents' 2>/dev/null || true|",
		"-s|R5CT1234|shell|" + takeOut + "|",
		"-s|R5CT1234|shell|rm -rf '/sdcard/Download/pod-PX-MOB-9402.jpg'|",
		"-s|R5CT1234|shell|" + gone + "|",
		"-s|R5CT1234|shell|rm -f '/data/local/tmp/axx-documents'|",
	}
	if got := calls(); !slices.Equal(got, want) {
		t.Errorf("adb calls on a device of the project's:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The media store has a scenario's documents once each has a row of its own: two rows of one
// name are not another document's.
func TestDocumentsAreListedEachOfItsOwnRow(t *testing.T) {
	names := []string{"safe-place PX-MOB-9401.pdf", "pod-PX-MOB-9402.jpg"}
	rows := "Row: 0 _display_name=safe-place PX-MOB-9401.pdf\nRow: 1 _display_name=safe-place PX-MOB-9401.pdf\n"
	if listed(rows, names) {
		t.Errorf("listed with no row of %s", names[1])
	}
	if !listed(rows+"Row: 2 _display_name=pod-PX-MOB-9402.jpg\n", names) {
		t.Error("not listed with a row of each")
	}
}

// adb can lose a device for a moment (as a crashing UiAutomator2 server takes it down): axx waits
// for it to be back before starting the server again, and gives up after a while.
func TestWaitingForADeviceAdbLostForAMoment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	adb := filepath.Join(dir, "adb")
	// Offline for the first two asks, then back.
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0); echo $((n+1)) > " + count +
		"\nif [ $n -lt 2 ]; then echo 'error: device offline' >&2; exit 1; fi\necho device\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &sdk{adb: adb}
	if err := s.waitOnline(t.Context(), "emulator-5554", 10*time.Second); err != nil {
		t.Fatalf("a device back after two asks: %v", err)
	}
	if b, _ := os.ReadFile(count); strings.TrimSpace(string(b)) != "3" {
		t.Errorf("asked %s times, want 3", strings.TrimSpace(string(b)))
	}
	if err := os.WriteFile(count, []byte("-100"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.waitOnline(t.Context(), "emulator-5554", time.Second); err == nil {
		t.Error("a device still offline after the wait: no error")
	}
}

// A device farm's options are JSON; other capabilities text or numbers.
func TestCapabilityValues(t *testing.T) {
	a := &app{locale: "en-US", caps: map[string]any{"bstack:options": capabilityValue(`{"deviceName": "Pixel 8"}`), "appium:newCommandTimeout": capabilityValue("120")}}
	caps := a.capabilities(nil)
	b, _ := json.Marshal(caps["bstack:options"])
	if string(b) != `{"deviceName":"Pixel 8"}` || caps["appium:newCommandTimeout"] != float64(120) {
		t.Errorf("caps: %v", caps)
	}
	if _, ok := caps["appium:locale"]; !ok {
		t.Error("the locale's region is a capability")
	}
}

// Emulators that start at once each get a console port of their own, and a
// port an emulator no longer holds is free again.
func TestConsolePorts(t *testing.T) {
	var mu sync.Mutex
	seen := map[int]bool{}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			port, err := consolePort()
			mu.Lock()
			defer mu.Unlock()
			if err != nil || seen[port] || port%2 != 0 {
				t.Errorf("port %d: %v (taken: %v)", port, err, seen)
			}
			seen[port] = true
		}()
	}
	wg.Wait()
	for port := range seen {
		releasePort(port)
	}
	port, err := consolePort()
	if err != nil || !seen[port] {
		t.Errorf("a released port is free again: %d %v", port, err)
	}
	releasePort(port)
}

func TestConfig(t *testing.T) {
	s, err := parseConfig(Config{Devices: 2, BootTimeout: "90s", EmulatorArgs: []string{"-gpu", "swiftshader_indirect"}})
	if err != nil || s.devices != 2 || s.bootTimeout.Seconds() != 90 || len(s.emulatorArgs) != 2 {
		t.Errorf("settings %+v, %v", s, err)
	}
	if _, err := parseConfig(Config{BootTimeout: "soon"}); err == nil || !strings.Contains(err.Error(), "not a duration") {
		t.Errorf("err %v", err)
	}
	if s, _ := parseConfig(Config{}); s.devices != 1 {
		t.Errorf("one device by default: %d", s.devices)
	}
}

// Compose marks a control's role by a child of its class; a tappable row is
// a list item; Android's own views say it by their class.
func TestRoles(t *testing.T) {
	sc := screens(t)
	for screen, want := range map[string]map[string]mobilecore.Role{
		"sign-in":    {"Sign in": mobilecore.RoleButton, "Courier ID": mobilecore.RoleField, "PIN": mobilecore.RoleField},
		"deliveries": {"Sign out": mobilecore.RoleButton, "PX-MOB-9401": mobilecore.RoleListItem},
		"permission": {"Allow": mobilecore.RoleButton},
	} {
		s, err := parseSource(sc[screen])
		if err != nil {
			t.Fatal(err)
		}
		for name, role := range want {
			found := false
			for _, n := range s.Visible() {
				if n.Role == role && (n.Name() == name || slices.Contains(n.Texts(), name)) {
					found = true
				}
			}
			if !found {
				t.Errorf("%s: no %q of role %d", screen, name, role)
			}
		}
	}
	_ = core.Failf
}

// A screenshot is taken the first time, and compared after: the status bar,
// whose clock changes, is left out.
func TestScreenshots(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL, []string{"device", "Pixel_9"})
	h.OK("the courier app is launched")
	_ = h.Fails(`the courier app looks like the "sign in" screenshot`, `There was no "sign in.android-Pixel_9" screenshot to compare with, so it was taken`)
	if _, err := os.Stat(filepath.Join(h.Dir, "screenshots", "sign in.android-Pixel_9.png")); err != nil {
		t.Fatal(err)
	}
	h.OK(`the courier app looks like the "sign in" screenshot`)
	app.Show("deliveries")
	_ = h.Fails(`within 1s the courier app looks like the "sign in" screenshot`, `The courier app does not look like its "sign in" screenshot`)
	var names []string
	for _, a := range h.Sink.Attachments {
		names = append(names, a.Name)
	}
	for _, want := range []string{"screenshot taken", "expected screenshot", "difference"} {
		if !slices.Contains(names, want) {
			t.Errorf("no %q attachment in %v", want, names)
		}
	}
	_ = h.Fails(`the courier app looks like the "../elsewhere" screenshot`, "a screenshot's name is letters")
	_ = h.End("failed")

	u := cloudtest.NewWith(t, map[string]any{mobilecore.Name: map[string]any{"screenshots": map[string]any{"update": true}}}, appcore.Pack(), mobilecore.Pack(), Pack())
	register(u, app.URL, []string{"device", "Pixel_9"})
	u.OK("the courier app is launched")
	u.OK(`the courier app looks like the "deliveries" screenshot`)
	_ = u.End("passed")
}

// The activity in front, as dumpsys activity says it on Android 10 and later, and before.
func TestResumedPackage(t *testing.T) {
	for out, want := range map[string]string{
		"  topResumedActivity=ActivityRecord{8a3c1f2 u0 example.parcels.courier/.MainActivity t42}":                     "example.parcels.courier",
		"    mResumedActivity: ActivityRecord{5d2e u0 com.google.android.apps.nexuslauncher/.NexusLauncherActivity t1}": "com.google.android.apps.nexuslauncher",
		"  ResumedActivity: ActivityRecord{1 u0 com.android.settings/.Settings t9}":                                     "com.android.settings",
		"nothing in front": "",
	} {
		if got := resumedPackage(out); got != want {
			t.Errorf("%q: %q, want %q", out, got, want)
		}
	}
}

// An adb takes --no-incremental from 30.0.1, by what adb version prints.
func TestKnowsNoIncremental(t *testing.T) {
	for out, want := range map[string]bool{
		"Android Debug Bridge version 1.0.41\nVersion 37.0.1-15733141\nInstalled as /sdk/platform-tools/adb": true,
		"Android Debug Bridge version 1.0.41\nVersion 30.0.1-6435776\n":                                      true,
		"Android Debug Bridge version 1.0.41\nVersion 30.0.0-6374843\n":                                      false,
		"Android Debug Bridge version 1.0.40\nVersion 4986621\n":                                             false,
	} {
		if got := knowsNoIncremental(out); got != want {
			t.Errorf("%q: %v, want %v", out, got, want)
		}
	}
}

// Jetpack Compose says a switch only in its role description, which the UiAutomator2 server
// leaves out: the courier app's "Share van location" row (Modifier.toggleable, Role.Switch), as
// the server reads it, is a switch.
func TestAComposeSwitchRowIsASwitch(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "compose", "switch-row.xml"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseSource(string(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range s.Visible() {
		if slices.Contains(n.Texts(), "Share van location") && n.Clickable {
			if n.Role != mobilecore.RoleSwitch {
				t.Errorf("the row's role is %d, want a switch", n.Role)
			}
			return
		}
	}
	t.Error("no tappable row shows Share van location")
}

// Android folds an app's notifications into a group, whose rows are not tappable until it is
// opened out (as two delivered parcels' notifications are, read from an emulator): opening one
// taps the group's expand button first, then the notification.
func TestANotificationFoldedInAGroupIsOpenedOutFirst(t *testing.T) {
	var reads []*mobilecore.Screen
	for _, f := range []string{"grouped.xml", "opened.xml"} {
		b, err := os.ReadFile(filepath.Join("testdata", "shade", f))
		if err != nil {
			t.Fatal(err)
		}
		s, err := parseSource(string(b))
		if err != nil {
			t.Fatal(err)
		}
		reads = append(reads, s)
	}
	var taps [][2]float64
	n := mobilecore.ScreenNotifications{
		Read: func(context.Context) (*mobilecore.Screen, error) {
			s := reads[min(len(taps), len(reads)-1)]
			return s, nil
		},
		Tap: func(_ context.Context, x, y float64) error { taps = append(taps, [2]float64{x, y}); return nil },
	}
	if err := n.Open(context.Background(), "PX-MOB-9402 delivered"); err != nil {
		t.Fatal(err)
	}
	if len(taps) != 2 || taps[0] != [2]float64{945, 647.5} {
		t.Fatalf("taps %v: want the group's expand button (945, 647.5), then the notification", taps)
	}
	var row *mobilecore.Node
	for _, nd := range reads[1].Nodes {
		if nd.Text == "PX-MOB-9402 delivered" {
			for p := nd; p != nil; p = p.Parent {
				if strings.HasSuffix(p.ID, ":id/expandableNotificationRow") {
					row = p
					break
				}
			}
		}
	}
	if x, y := row.Bounds.Center(); row == nil || !row.Clickable || taps[1] != [2]float64{x, y} {
		t.Errorf("the notification was tapped at %v, want its row in the opened group", taps[1])
	}
}

// adb runs with mDNS discovery off, so a server it starts has it off (on some networks adb's
// mDNS bridge aborts the server); an ADB_MDNS the user sets wins.
func TestAdbRunsWithMDNSOff(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	adb := filepath.Join(t.TempDir(), "adb")
	if err := os.WriteFile(adb, []byte("#!/bin/sh\necho \"mdns=${ADB_MDNS-unset}\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &sdk{adb: adb}
	if out, err := s.run(t.Context(), "", "devices"); err != nil || out != "mdns=0" {
		t.Errorf("by default: %q %v", out, err)
	}
	t.Setenv("ADB_MDNS", "1")
	if out, err := s.run(t.Context(), "", "devices"); err != nil || out != "mdns=1" {
		t.Errorf("the user's ADB_MDNS: %q %v", out, err)
	}
}

// A command that failed because adb's server had stopped says so, and how to keep it up.
func TestAnAdbServerThatStoppedIsExplained(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	adb := filepath.Join(t.TempDir(), "adb")
	script := "#!/bin/sh\necho '* daemon not running; starting now at tcp:5037'\necho 'adb: device offline'\nexit 1\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := (&sdk{adb: adb}).run(t.Context(), "emulator-5554", "install", "x.apk")
	if err == nil || !strings.Contains(err.Error(), "adb's server had stopped and was started again") || !strings.Contains(err.Error(), "ADB_MDNS=0") {
		t.Errorf("err = %v", err)
	}
	if serverRestarted("Success") != "" {
		t.Error("an output without the server starting again adds nothing")
	}
}

// The bars a device reports: an Appium server says where each is; the UiAutomator2 server, which
// axx drives directly, says only the status bar's height, a bar across the top.
func TestSystemBars(t *testing.T) {
	for _, c := range []struct {
		name string
		bars string
		want []mobilecore.Rect
	}{
		{"the UiAutomator2 server", `{"statusBar": 63}`, []mobilecore.Rect{{Width: 1080, Height: 63}}},
		{"an Appium server", `{"statusBar": {"visible": true, "x": 0, "y": 0, "width": 1080, "height": 63}, "navigationBar": {"visible": false, "x": 0, "y": 2337, "width": 1080, "height": 63}}`, []mobilecore.Rect{{Width: 1080, Height: 63}}},
	} {
		var bars map[string]json.RawMessage
		if err := json.Unmarshal([]byte(c.bars), &bars); err != nil {
			t.Fatal(err)
		}
		got, err := systemBars(bars, 1080)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

// adb prints the host port it picked for a forward to tcp:0; anything else is not a port.
func TestForwardedPort(t *testing.T) {
	if port, err := forwardedPort("43119\n"); err != nil || port != 43119 {
		t.Errorf("forwardedPort(43119) = %d, %v", port, err)
	}
	for _, out := range []string{"", "error: cannot bind listener", "0", "70000"} {
		if _, err := forwardedPort(out); err == nil {
			t.Errorf("forwardedPort(%q) took it for a port", out)
		}
	}
}

// The notification shade is open when its window has the focus, as dumpsys window says (API 35).
func TestTheShadeIsOpenWhenItHasTheFocus(t *testing.T) {
	open := "  mCurrentFocus=Window{caffb71 u0 NotificationShade}\n  mFocusedApp=ActivityRecord{ef499bf u0 com.google.android.apps.nexuslauncher/.NexusLauncherActivity t7}\n"
	shut := "  mCurrentFocus=Window{1013a10 u0 com.google.android.apps.nexuslauncher/com.google.android.apps.nexuslauncher.NexusLauncherActivity}\n"
	if !shadeHasFocus(open) {
		t.Error("the shade's window has the focus, and the shade is not taken for open")
	}
	if shadeHasFocus(shut) || shadeHasFocus("") {
		t.Error("the launcher has the focus, and the shade is taken for open")
	}
}

// A shade that does not open, as the launcher comes in after the app went to the background, is
// opened again: the screen read is then the shade's, not the home screen's.
func TestAShadeThatDoesNotOpenIsOpenedAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "expands")
	adb := filepath.Join(dir, "adb")
	// The first three expands are lost: the shade has the focus after the fourth.
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"*'statusbar expand-notifications'*) n=$(cat " + count + " 2>/dev/null || echo 0); echo $((n+1)) > " + count + " ;;\n" +
		"*'dumpsys window displays'*) if [ \"$(cat " + count + " 2>/dev/null || echo 0)\" -ge 4 ]; then echo '  mCurrentFocus=Window{caffb71 u0 NotificationShade}'; " +
		"else echo '  mCurrentFocus=Window{1013a10 u0 com.google.android.apps.nexuslauncher/com.google.android.apps.nexuslauncher.NexusLauncherActivity}'; fi ;;\n" +
		"esac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &running{sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	open := func() error {
		_, err := d.sdk.shell(t.Context(), d.dev.serial, "cmd", "statusbar", "expand-notifications")
		return err
	}
	if err := open(); err != nil {
		t.Fatal(err)
	}
	if err := d.shadeOpened(t.Context(), open); err != nil {
		t.Fatalf("a shade open on the fourth try: %v", err)
	}
	if b, _ := os.ReadFile(count); strings.TrimSpace(string(b)) != "4" {
		t.Errorf("opened %s times, want 4", strings.TrimSpace(string(b)))
	}
}

// A device is set up to settle at once and to take a slow tap for a tap: animations off, and a
// long press only once a touch is held for a second and a half.
func TestADeviceSettles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "adb.log")
	adb := filepath.Join(dir, "adb")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s ' \"$a\"; done >> " + log + "\necho >> " + log + "\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := settle(t.Context(), &sdk{adb: adb}, "emulator-5554"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(log)
	for _, want := range []string{
		"-s emulator-5554 shell settings put global animator_duration_scale 0",
		"-s emulator-5554 shell settings put secure long_press_timeout 1500",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("adb was not asked %q; it was asked:\n%s", want, b)
		}
	}
}

// A shade that keeps the focus after it is collapsed, as on a busy emulator, is collapsed again:
// the next step's tap goes to the app, not the shade.
func TestAShadeSlowToCloseIsCollapsedAgain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "collapses")
	adb := filepath.Join(dir, "adb")
	// The shade has the focus until it is collapsed a second time.
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"*'statusbar collapse'*) n=$(cat " + count + " 2>/dev/null || echo 0); echo $((n+1)) > " + count + " ;;\n" +
		"*'dumpsys window displays'*) if [ \"$(cat " + count + " 2>/dev/null || echo 0)\" -lt 2 ]; then echo '  mCurrentFocus=Window{caffb71 u0 NotificationShade}'; " +
		"else echo '  mCurrentFocus=Window{1013a10 u0 example.parcels.courier/example.parcels.courier.MainActivity}'; fi ;;\n" +
		"esac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &running{sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	if err := d.collapseShade(t.Context()); err != nil {
		t.Fatalf("a shade shut by its second collapse: %v", err)
	}
	if b, _ := os.ReadFile(count); strings.TrimSpace(string(b)) != "2" {
		t.Errorf("collapsed %s times, want 2", strings.TrimSpace(string(b)))
	}
}

// A UiAutomator2 server that ended by itself leaves in its log what the device says of its end:
// here the low-memory killer took it, which its crash log does not show but its process events
// and its system log do; the rest of the device's log stays out.
func TestTheServersEndIsInItsLog(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	adb := filepath.Join(dir, "adb")
	// adb's server's log, where adb keeps it: it lost the device, which is why the server ended.
	t.Setenv("TMPDIR", dir)
	// (Another device's line and one of an hour ago stay out.)
	const stamp = "01-02 15:04:05.000"
	now := time.Now()
	if err := os.WriteFile(adbLog(), []byte(
		now.Add(-time.Hour).Format(stamp)+" 1 2 I adb : transport.cpp:1116 resetting transport 0x75 emulator-5554\n"+
			now.Add(-time.Second).Format(stamp)+" 1 2 I adb : transport.cpp:1222 emulator-5554: connection terminated: read failed\n"+
			now.Add(-time.Second).Format(stamp)+" 1 2 I adb : transport.cpp:1222 emulator-5556: connection terminated: read failed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// adb does not have the device when it is first asked, and has it when asked again.
	script := `#!/bin/sh
case "$*" in
*get-state*) if [ -e "` + dir + `/asked" ]; then echo device; else touch "` + dir + `/asked"; echo "error: device offline" >&2; exit 1; fi;;
*"ps -A"*) printf '%s\n' '  PID     ELAPSED NAME' '  412       00:03 adbd' ' 12:35:23 up 9 min,  0 users';;
*"-b kernel"*) printf '%s\n' \
  "10-14 22:50:38.000 0 0 I init    : starting service 'adbd'..." \
  '10-14 22:50:38.100 0 0 I binder  : release 4211';;
*"-b crash"*) ;;
*"-b events"*) printf '%s\n' \
  '10-14 22:50:41.100  1 2 I am_kill : [0,4211,io.appium.uiautomator2.server,-800,lmk]' \
  '10-14 22:50:41.200  1 2 I am_proc_start: [0,4300,10123,com.google.android.gms]' \
  '10-14 22:50:41.300  1 2 I am_proc_died: [0,4211,io.appium.uiautomator2.server,915,3]';;
*"main,system"*) printf '%s\n' \
  '10-14 22:50:40.900 500 500 I lowmemorykiller: Kill io.appium.uiautomator2.server (4211), rss 412MB' \
  '10-14 22:50:40.950 600 600 D WifiService: scan done' \
  '10-14 22:50:38.200 412 412 I adbd    : host-15: connection terminated: read failed' \
  '10-14 22:50:38.300 412 412 I adbd    : adbd service requested shell,v2,raw:getprop' \
  '10-14 22:50:41.000 300 300 I ActivityManager: Process io.appium.uiautomator2.server (pid 4211) has died';;
esac
`
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &pool{sdk: &sdk{adb: adb}}
	end := p.endOf(t.Context(), "emulator-5554")
	for _, want := range []string{
		"adb did not have the device when the server ended, and had it again ",
		"emulator-5554: connection terminated: read failed",
		"  412       00:03 adbd",
		"up 9 min",
		"I adbd    : host-15: connection terminated: read failed",
		"init    : starting service 'adbd'",
		"the device's crash log: nothing",
		"am_kill : [0,4211,io.appium.uiautomator2.server,-800,lmk]",
		"am_proc_died: [0,4211,io.appium.uiautomator2.server,915,3]",
		"lowmemorykiller: Kill io.appium.uiautomator2.server (4211), rss 412MB",
		"Process io.appium.uiautomator2.server (pid 4211) has died",
	} {
		if !strings.Contains(end, want) {
			t.Errorf("the server's end:\n%s\nwants %q", end, want)
		}
	}
	for _, noise := range []string{"com.google.android.gms", "WifiService", "emulator-5556", "binder  : release", "service requested", "resetting transport"} {
		if strings.Contains(end, noise) {
			t.Errorf("the server's end:\n%s\nhas %q", end, noise)
		}
	}
}

// A failed scenario's app log: the app's own lines, by its user id, since the scenario reset it,
// then the system's lines that name the app or are of where the phone is (here, a location
// request that GNSS never answered); the rest of the device's log stays out.
func TestTheAppsLogSinceItsReset(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	adb := filepath.Join(dir, "adb")
	calls := filepath.Join(dir, "calls")
	script := `#!/bin/sh
echo "$*" >> ` + calls + `
case "$*" in
*"pm list packages -U"*) printf 'package:com.purposebuilt.dtcd uid:10190\npackage:com.purposebuilt.dtcd.test uid:10191\n';;
*"--uid=10190"*) printf '%s\n' '10-14 19:20:40.100  4211  4211 I CrewSafety: intrusion logged, waiting for a fix';;
*"main,system,crash"*) printf '%s\n' \
  '10-14 19:20:40.200   600   700 I LocationManagerService: request from com.purposebuilt.dtcd: gps, interval 1000' \
  '10-14 19:20:40.300   600   700 D WifiService: scan done' \
  '10-14 19:20:41.000   500   500 W GnssLocationProvider: no fix in 1000ms';;
esac
`
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	reset := time.Unix(1792023640, 0)
	d := &running{app: &app{name: "dtcd"}, pkg: "com.purposebuilt.dtcd", sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}, resetAt: reset}
	log := d.AppLog(t.Context())
	for _, want := range []string{
		"the dtcd app's own log (com.purposebuilt.dtcd, uid 10190)",
		"CrewSafety: intrusion logged, waiting for a fix",
		"LocationManagerService: request from com.purposebuilt.dtcd",
		"GnssLocationProvider: no fix in 1000ms",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the app's log:\n%s\nwants %q", log, want)
		}
	}
	if strings.Contains(log, "WifiService") {
		t.Errorf("the app's log has the rest of the device's:\n%s", log)
	}
	b, _ := os.ReadFile(calls)
	if !strings.Contains(string(b), "-T 1792023640.000") {
		t.Errorf("the log is not read from the reset on: %s", b)
	}
}

// The app ends with its scenario: left running, it would go on with what it was doing, and take
// the machine from the scenarios running beside it, until the next scenario on its emulator.
func TestTheAppEndsWithItsScenario(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	adb := filepath.Join(dir, "adb")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s|' \"$a\"; done >> " + log + "\necho >> " + log + "\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &running{app: &app{name: "courier"}, pkg: "example.parcels.courier", sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	if err := d.Stop(false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "-s|emulator-5554|shell|am|force-stop|example.parcels.courier|") {
		t.Errorf("adb calls:\n%s\nwant the app stopped", b)
	}
}

// reportScreen is a screen of a form longer than the screen, as UiAutomator2 lists it: what
// shows, and nothing of what is further down.
func reportScreen(shown string) string {
	return `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="0" width="1080" height="2400">
<android.widget.FrameLayout index="0" package="example.parcels.courier" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][1080,2400]" displayed="true">
<android.widget.ScrollView index="0" package="example.parcels.courier" class="android.widget.ScrollView" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,200][1080,2400]" displayed="true">
` + shown + `
</android.widget.ScrollView></android.widget.FrameLayout></hierarchy>`
}

// A tap or a fill scrolls for a control the screen does not list, as the scroll step does:
// UiAutomator2 lists nothing of a screen past what shows, so a field or a button further down a
// form is found by scrolling until its name shows. A check does not scroll: it asks what shows.
func TestATapAndAFillScrollForAControlFurtherDown(t *testing.T) {
	top := reportScreen(`<android.widget.TextView index="0" package="example.parcels.courier" class="android.widget.TextView" text="Did you ring the bell?" clickable="false" enabled="true" scrollable="false" bounds="[48,260][1032,340]" displayed="true"/>`)
	bottom := reportScreen(`<android.widget.EditText index="0" package="example.parcels.courier" class="android.widget.EditText" text="" hint="Who did you speak to?" clickable="true" enabled="true" scrollable="false" bounds="[48,900][1032,1040]" displayed="true"/>
<android.widget.Button index="1" package="example.parcels.courier" class="android.widget.Button" text="Send report" clickable="true" enabled="true" scrollable="false" bounds="[48,1200][1032,1340]" displayed="true"/>`)
	sent := reportScreen(`<android.widget.TextView index="0" package="example.parcels.courier" class="android.widget.TextView" text="Report sent" clickable="false" enabled="true" scrollable="false" bounds="[48,260][1032,340]" displayed="true"/>`)
	button := at(t, map[string]string{"bottom": bottom}, "bottom", "Send report")
	scrolls := func(app *appiumtest.Server) int {
		n := 0
		for _, c := range app.Commands() {
			if strings.HasPrefix(c, "mobile: scrollGesture") {
				n++
			}
		}
		return n
	}
	for _, c := range []struct{ name, step string }{
		{"a fill", `the "Who did you speak to?" field in the courier app is filled with "Mara Lindqvist"`},
		{"a tap", `the "Send report" button is tapped in the courier app`},
	} {
		app := appiumtest.Start(t, appiumtest.App{
			Screens: map[string]string{"top": top, "bottom": bottom, "sent": sent},
			Start:   "top",
			Taps:    map[string]string{"scroll down top": "bottom", button: "sent"},
		})
		h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
		register(h, app.URL)
		h.OK("the courier app is launched")
		// A check asks what shows, and scrolls nothing.
		_ = h.Fails(`within 1s the "Send report" button is shown in the courier app`, "No button named")
		if app.Screen() != "top" || scrolls(app) != 0 {
			t.Fatalf("%s: a check scrolled the screen to %s (%d scrolls)", c.name, app.Screen(), scrolls(app))
		}
		h.OK(c.step)
		if scrolls(app) == 0 || app.Screen() == "top" {
			t.Errorf("%s did not scroll for its control: the app shows %s after %v", c.name, app.Screen(), app.Commands())
		}
		if c.name == "a tap" && app.Screen() != "sent" {
			t.Errorf("the button further down was not tapped: the app shows %s", app.Screen())
		}
	}

	// The search takes what time it takes: a control it brings onto the screen after the step's
	// own time is up (a slow device, a long list) is still the one the step uses. The step's time
	// here ends just after the search starts.
	late := appiumtest.Start(t, appiumtest.App{
		Screens: map[string]string{"top": top, "bottom": bottom, "sent": sent},
		Start:   "top",
		Taps:    map[string]string{"scroll down top": "bottom", button: "sent"},
	})
	short := mobilecore.SetActionTimeout(1600 * time.Millisecond)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, late.URL)
	h.OK("the courier app is launched")
	h.OK(`the "Send report" button is tapped in the courier app`)
	short()
	if late.Screen() != "sent" {
		t.Errorf("the button the search reached late was not tapped: the app shows %s", late.Screen())
	}

	// A field that is there under another name is listed by the hint it shows, not left out: a
	// step that called it otherwise reads what it is called.
	named := appiumtest.Start(t, appiumtest.App{Screens: map[string]string{"bottom": bottom}, Start: "bottom"})
	listed := mobilecore.SetActionTimeout(time.Second)
	h = cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, named.URL)
	h.OK("the courier app is launched")
	err := h.Fails(`the "Who did you see?" field in the courier app is filled with "Mara Lindqvist"`, `No field named "Who did you see?" in the courier app; 1 fields:`)
	listed()
	if !strings.Contains(err.Error(), "Who did you speak to?") {
		t.Errorf("the failure does not list the field by its hint: %v", err)
	}

	// A control that is nowhere is still a failure that says so, the screen scrolled back.
	app := appiumtest.Start(t, appiumtest.App{
		Screens: map[string]string{"top": top, "bottom": bottom},
		Start:   "top",
		Taps:    map[string]string{"scroll down top": "bottom", "scroll up bottom": "top"},
	})
	restore := mobilecore.SetActionTimeout(time.Second)
	defer restore()
	h = cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	_ = h.Fails(`the "Cancel report" button is tapped in the courier app`, `No button named "Cancel report"`)
	if app.Screen() != "top" {
		t.Errorf("a control that is nowhere leaves the screen on %s", app.Screen())
	}
}

// A web page's text field with a placeholder: a web view gives its label for a hint while no
// accessibility service runs on the device, and its label and then its placeholder once one does,
// as axx's scroll service does. The field is called by its label either way: the page's own label,
// just before the field, says where the name ends. A field with no label before it keeps the
// hint it came with, and so does a field of the app's own.
func TestAWebPagesFieldWithAPlaceholderIsNamedByItsLabel(t *testing.T) {
	page := func(inside string) string {
		return `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="0" width="1080" height="2400">
<android.widget.FrameLayout index="0" package="example.parcels.courier" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][1080,2400]" displayed="true">
` + inside + `
</android.widget.FrameLayout></hierarchy>`
	}
	web := func(inside string) string {
		return page(`<android.webkit.WebView index="0" package="example.parcels.courier" class="android.webkit.WebView" text="Report a delivery problem" clickable="false" enabled="true" scrollable="true" bounds="[0,0][1080,2400]" displayed="true"><android.view.View index="0" package="example.parcels.courier" class="android.view.View" text="" clickable="false" enabled="true" scrollable="false" bounds="[42,1400][1039,1700]" displayed="true">` + inside + `</android.view.View></android.webkit.WebView>`)
	}
	label := func(text, desc string) string {
		return `<android.view.View index="0" package="example.parcels.courier" class="android.view.View" text="` + text + `" content-desc="` + desc + `" clickable="false" enabled="true" scrollable="false" bounds="[42,1454][1039,1519]" displayed="true"/>`
	}
	field := func(hint string) string {
		return `<android.widget.EditText index="1" package="example.parcels.courier" class="android.widget.EditText" text="" resource-id="q19" clickable="true" enabled="true" scrollable="false" bounds="[42,1533][1039,1651]" displayed="true" hint="` + hint + `" input-type="1" showing-hint="false"/>`
	}
	const name, both = "Who did you speak to?", "Who did you speak to? For example: a neighbour"
	for _, c := range []struct{ what, src, want string }{
		{"the label and the placeholder, a service running", web(label(name, "") + field(both)), name},
		{"the label alone, no service running", web(label(name, "") + field(name)), name},
		{"a label the page describes and does not write", web(label("", name) + field(both)), name},
		{"another text before the field", web(label("Step 3 of 4", "") + field(both)), both},
		{"nothing before the field", web(field(both)), both},
		{"a field of the app's own", page(label(name, "") + field(both)), both},
	} {
		s, err := parseSource(c.src)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, n := range s.Visible() {
			if n.Role == mobilecore.RoleField {
				got = append(got, n.Hint)
			}
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: the field is called %q, want %q", c.what, got, c.want)
		}
	}
}

// A web page's number field comes from Chrome as a control with a range: its label is its text,
// empty or not, it has no hint, and UiAutomator2 will not set its text. It is a field named by
// that label all the same, and filled as a person fills it: tapped, and typed into. A text
// field beside it holds what its text says, and a number field of the app's own too.
func TestAWebPagesNumberFieldIsNamedByItsLabelAndTypedInto(t *testing.T) {
	page := func(inside string) string {
		return `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="0" width="1080" height="2400">
<android.widget.FrameLayout index="0" package="example.parcels.courier" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][1080,2400]" displayed="true">
` + inside + `
</android.widget.FrameLayout></hierarchy>`
	}
	number := `<android.widget.EditText index="1" package="example.parcels.courier" class="android.widget.EditText" text="How many parcels are still in the van?" resource-id="q20" clickable="true" enabled="true" scrollable="false" bounds="[42,1777][1039,1897]" displayed="true" hint="" input-type="2" showing-hint="false"/>`
	text := `<android.widget.EditText index="0" package="example.parcels.courier" class="android.widget.EditText" text="Mara Lindqvist" resource-id="q19" clickable="true" enabled="true" scrollable="false" bounds="[42,1500][1039,1620]" displayed="true" hint="Who did you speak to?" input-type="1" showing-hint="false"/>`
	web := page(`<android.webkit.WebView index="0" package="example.parcels.courier" class="android.webkit.WebView" text="Report a delivery problem" clickable="false" enabled="true" scrollable="true" bounds="[0,0][1080,2400]" displayed="true">` + text + number + `</android.webkit.WebView>`)
	s, err := parseSource(web)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range s.Visible() {
		if n.Role == mobilecore.RoleField {
			names = append(names, n.Hint+"="+n.Text)
		}
	}
	if got := strings.Join(names, "; "); got != "Who did you speak to?=Mara Lindqvist; How many parcels are still in the van?=" {
		t.Errorf("the page's fields, by their labels and what they hold: %s", got)
	}
	// Android 15's web view says nothing of a field's input type: the label the page shows just
	// before the field says which part of the field's text is its name. Filled, the field's
	// text is what it holds, then its label. A field whose text is not the text before it holds
	// what was typed.
	label := `<android.view.View index="0" package="example.parcels.courier" class="android.view.View" text="How many parcels are still in the van?" clickable="false" enabled="true" scrollable="false" bounds="[42,1700][1039,1765]" displayed="true"/>`
	untyped := strings.Replace(number, ` input-type="2"`, "", 1)
	if untyped == number {
		t.Fatal("the number field's source has no input type to take out")
	}
	as := func(text string) string {
		return strings.Replace(untyped, `text="How many parcels are still in the van?"`, `text="`+text+`"`, 1)
	}
	for _, c := range []struct{ src, want string }{
		{untyped, "How many parcels are still in the van?="},
		{as("3, How many parcels are still in the van?"), "How many parcels are still in the van?=3"},
		{as("3"), "=3"},
	} {
		s, err := parseSource(page(`<android.webkit.WebView index="0" package="example.parcels.courier" class="android.webkit.WebView" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,0][1080,2400]" displayed="true">` + label + c.src + `</android.webkit.WebView>`))
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range s.Visible() {
			if n.Role == mobilecore.RoleField && n.Hint+"="+n.Text != c.want {
				t.Errorf("a field after its label, with no input type: hint %q, text %q, want %s", n.Hint, n.Text, c.want)
			}
		}
	}
	// A number field of the app's own holds what its text says.
	own, err := parseSource(page(number))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range own.Visible() {
		if n.Role == mobilecore.RoleField && (n.Hint != "" || n.Text != "How many parcels are still in the van?") {
			t.Errorf("a number field outside a web view: hint %q, text %q", n.Hint, n.Text)
		}
	}

	field := `//android.widget.EditText[@bounds="[42,1777][1039,1897]" and @text="How many parcels are still in the van?"]`
	app := appiumtest.Start(t, appiumtest.App{Screens: map[string]string{"report": web}, Start: "report", Ranged: []string{field}})
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	h.OK(`the "How many parcels are still in the van?" field in the courier app is filled with '"3"'`)
	var did []string
	for _, c := range app.Commands() {
		if strings.HasPrefix(c, "tap ") || strings.HasPrefix(c, "keys ") {
			did = append(did, c)
		}
	}
	if got := strings.Join(did, "; "); got != "tap "+field+"; keys 3" {
		t.Errorf("the number field was filled with: %s", got)
	}
}

// A field that holds a text is filled with another: it then holds the other and nothing of the
// first. Android's driver types by reading what a field holds and setting that and the text, so
// a field emptied first and then typed into holds both texts whenever the driver reads it before
// the app has emptied it, as a Compose field empties on its next recomposition ("7890", then
// "7811": "78907811"). The driver is told to replace what the field holds, which reads nothing.
func TestAFieldThatHoldsATextIsFilledWithAnother(t *testing.T) {
	app := courier(t)
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	field := at(t, screens(t), "sign-in", "Courier ID")
	h.OK(`the "Courier ID" field in the courier app is filled with '"7890"'`)
	if got := app.Typed(field); got != "7890" {
		t.Fatalf("the field was filled with 7890 and holds %q", got)
	}
	// Every emptying of the field from here on is one the app applies late.
	app.LateClears(10)
	for _, text := range []string{"7811", "CR-LEJ-12", ""} {
		h.OK(`the "Courier ID" field in the courier app is filled with '"` + text + `"'`)
		if got := app.Typed(field); got != text {
			t.Fatalf("the field was filled with %q and holds %q", text, got)
		}
	}
	// One command of the driver's for each, which replaces: nothing is emptied first and
	// nothing typed after what is there.
	var did []string
	for _, c := range app.Commands() {
		if strings.HasPrefix(c, "type ") || strings.HasPrefix(c, "fill ") || strings.HasPrefix(c, "mobile: replaceElementValue") {
			did = append(did, strings.SplitN(c, " [", 2)[0])
		}
	}
	if got := strings.Join(did, "; "); got != strings.Repeat("mobile: replaceElementValue; ", 3)+"mobile: replaceElementValue" {
		t.Errorf("the field was filled by: %s", got)
	}
	if err := h.End("passed"); err != nil {
		t.Fatal(err)
	}
}

// A field the app drew again between the step finding it and filling it (a page drawn anew for
// the larger screen of a phone just unfolded) is gone from the driver: the step finds it again
// and fills that, twice at most, as a tap finds its control again. One that keeps going fails.
func TestAFieldDrawnAgainAsItIsFilledIsFoundAgain(t *testing.T) {
	for _, c := range []struct {
		stale int
		fails bool
	}{{1, false}, {2, false}, {3, true}} {
		app := courier(t)
		h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
		register(h, app.URL)
		h.OK("the courier app is launched")
		app.StaleFields(c.stale)
		fill := `the "Courier ID" field in the courier app is filled with "CR-LEJ-12"`
		if c.fails {
			_ = h.Fails(fill, "stale element reference")
			continue
		}
		h.OK(fill)
		if got := app.Typed(at(t, screens(t), "sign-in", "Courier ID")); got != "CR-LEJ-12" {
			t.Errorf("%d stale: the field holds %q, want CR-LEJ-12", c.stale, got)
		}
	}
}

// Back closes a keyboard, and is pressed for nothing else: once the keyboard has closed, the
// input method still says its input view shows (Android 13, 15 and 17), and a Back pressed for
// that takes the app a screen back, out of a web page. The input method service says whether the
// keyboard shows.
func TestBackIsPressedOnlyForAKeyboardThatShows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	keys, closed := filepath.Join(dir, "keys"), filepath.Join(dir, "closed")
	adb := filepath.Join(dir, "adb")
	// What dumpsys input_method says on Android 15 with a keyboard up, and after Back closed it.
	script := "#!/bin/sh\ncase \"$*\" in\n" +
		"*'input keyevent KEYCODE_BACK'*) echo KEYCODE_BACK >> " + keys + "; touch " + closed + " ;;\n" +
		"*'input keyevent'*) echo \"$*\" >> " + keys + " ;;\n" +
		"*'dumpsys input_method'*) if [ -e " + closed + " ]; then echo '  mInputShown=false'; else echo '  mInputShown=true'; fi; " +
		"echo '  mDecorViewVisible=false mDecorViewWasVisible=false mWindowVisible=false mInShowWindow=false'; echo '  mIsInputViewShown=true mStatusIcon=0' ;;\n" +
		"esac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &running{sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	if hid, err := d.HideKeyboard(t.Context()); err != nil || !hid {
		t.Fatalf("a keyboard that shows is closed: %v, %v", hid, err)
	}
	// A scroll closes the keyboard before each page: the second finds none to close.
	if hid, err := d.HideKeyboard(t.Context()); err != nil || hid {
		t.Fatalf("no keyboard shows, and one was closed: %v, %v", hid, err)
	}
	pressed, _ := os.ReadFile(keys)
	if string(pressed) != "KEYCODE_BACK\n" {
		t.Errorf("the keys pressed for a keyboard that showed once: %q, want one Back", pressed)
	}
}

// A folding phone says how it is folded through its state service: shut, partly open, or
// unfolded. A phone that does not fold has the one state, and says nothing.
func TestHowADeviceIsFolded(t *testing.T) {
	for printed, want := range map[string]string{
		"Committed state: DeviceState{identifier=0, name='CLOSED', app_accessible=true, cancel_when_requester_not_on_top=false}\n":      "closed",
		"Committed state: DeviceState{identifier=2, name='OPENED', app_accessible=true, cancel_when_requester_not_on_top=false}\n":      "open",
		"Committed state: DeviceState{identifier=1, name='HALF_OPENED', app_accessible=true, cancel_when_requester_not_on_top=false}\n": "half",
		"Committed state: DeviceState{identifier=0, name='DEFAULT', app_accessible=true, cancel_when_requester_not_on_top=false}\n":     "",
		"Committed state: DeviceState{identifier=3, name='REAR_DISPLAY_MODE', app_accessible=true}\n":                                   "",
		"cmd: Can't find service: device_state\n": "",
		"": "",
	} {
		if got := foldOf(printed); got != want {
			t.Errorf("%q: folded %q, want %q", printed, got, want)
		}
	}
}

// foldingADB is a stand-in adb of an emulator's folding phone: its state service says how the
// hinge was last moved, the lock screen shows once it is shut until it is dismissed, and what
// was in front is in front again then. It logs its calls.
func foldingADB(t *testing.T, state string) (adb, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in adb is a shell script")
	}
	dir := t.TempDir()
	log, adb = filepath.Join(dir, "calls"), filepath.Join(dir, "adb")
	hinge, locked := filepath.Join(dir, "hinge"), filepath.Join(dir, "locked")
	if err := os.WriteFile(hinge, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
echo "$*" >> ` + log + `
case "$*" in
*"emu sensor set hinge-angle0 0") echo CLOSED > ` + hinge + `; touch ` + locked + `; echo OK;;
*"emu sensor set hinge-angle0 90") echo HALF_OPENED > ` + hinge + `; echo OK;;
*"emu sensor set hinge-angle0 180") echo OPENED > ` + hinge + `; echo OK;;
*"cmd device_state state") echo "Committed state: DeviceState{identifier=1, name='$(cat ` + hinge + `)', app_accessible=true}";;
*"wm dismiss-keyguard") rm -f ` + locked + `;;
*"dumpsys activity activities") if [ -e ` + locked + ` ]; then echo "  topResumedActivity=null"; else echo "  topResumedActivity=ActivityRecord{1 u0 example.parcels.courier/.MainActivity t12}"; fi;;
esac
`
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return adb, log
}

// A step folds an emulator's folding phone by its hinge, waits for the phone to say it is as
// it was left, dismisses the lock screen a shut phone shows, and returns with what was in
// front in front again. A phone that is as the step leaves it already is left alone.
func TestAnEmulatorsPhoneIsFoldedByItsHinge(t *testing.T) {
	adb, log := foldingADB(t, "OPENED")
	d := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	for _, c := range []struct{ fold, angle string }{{"closed", "0"}, {"half", "90"}, {"open", "180"}} {
		if err := os.Truncate(log, 0); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err := d.FoldTo(t.Context(), c.fold); err != nil {
			t.Fatalf("%s: %v", c.fold, err)
		}
		if got, _ := d.Fold(t.Context()); got != c.fold {
			t.Errorf("the phone says it is %q, want %q", got, c.fold)
		}
		b, _ := os.ReadFile(log)
		calls := strings.Split(strings.TrimSpace(string(b)), "\n")
		hinge := slices.Index(calls, "-s emulator-5554 emu sensor set hinge-angle0 "+c.angle)
		unlock := slices.Index(calls, "-s emulator-5554 shell wm dismiss-keyguard")
		if hinge < 0 || unlock < hinge {
			t.Errorf("%s: adb was called\n%s\nwant the hinge at %s, then the lock screen dismissed", c.fold, strings.Join(calls, "\n"), c.angle)
		}
		// What was in front is looked at before the hinge moves and until it is back.
		if front := "-s emulator-5554 shell dumpsys activity activities"; slices.Index(calls, front) > hinge || calls[len(calls)-2] != front {
			t.Errorf("%s: adb was called\n%s\nwant what is in front read before the hinge moves, and after", c.fold, strings.Join(calls, "\n"))
		}
	}
	// As it is already.
	if err := os.Truncate(log, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.FoldTo(t.Context(), "open"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "hinge-angle0") {
		t.Errorf("a phone that is open already had its hinge moved:\n%s", b)
	}
}

// A phone that does not fold, and a phone that is no emulator's, say why a step cannot fold
// them, and adb moves nothing.
func TestAPhoneThatCannotBeFoldedSaysWhy(t *testing.T) {
	adb, log := foldingADB(t, "DEFAULT")
	d := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: &device{serial: "emulator-5554"}}
	if err := d.FoldTo(t.Context(), "closed"); err == nil || !strings.Contains(err.Error(), "the courier app's phone does not fold: its emulator (emulator-5554) is of no folding phone") {
		t.Errorf("an emulator of a phone that does not fold: %v", err)
	}
	d = &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: &device{serial: "R5CT1234"}}
	if err := d.FoldTo(t.Context(), "closed"); err == nil || !strings.Contains(err.Error(), "a phone in the hand is folded by hand") {
		t.Errorf("a phone in the hand: %v", err)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "hinge-angle0") {
		t.Errorf("a phone that cannot be folded had its hinge moved:\n%s", b)
	}
}

// A scenario starts with a folding phone as the run found it: what the scenario before left
// folded, or opened, is put back as the device is reset, and the reset says so. A phone that
// does not fold is asked once.
func TestAFoldingPhoneIsAsTheRunFoundItForTheNextScenario(t *testing.T) {
	adb, log := foldingADB(t, "OPENED")
	dev := &device{serial: "emulator-5554"}
	d := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: dev}
	if err := d.foldBack(t.Context()); err != nil || dev.fold != "open" || len(d.resets) != 0 {
		t.Fatalf("the first reset: %v, found %q, resets %v", err, dev.fold, d.resets)
	}
	if err := d.FoldTo(t.Context(), "closed"); err != nil {
		t.Fatal(err)
	}
	next := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: dev}
	if err := next.foldBack(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := next.Fold(t.Context()); got != "open" || !slices.Contains(next.resets, "fold open") {
		t.Errorf("the next scenario's phone says it is %q (resets %v), want open, as the run found it", got, next.resets)
	}
	// Left as the run found it: nothing to put back.
	if err := os.Truncate(log, 0); err != nil {
		t.Fatal(err)
	}
	third := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: dev}
	if err := third.foldBack(t.Context()); err != nil || len(third.resets) != 0 {
		t.Errorf("a phone left as it was: %v, resets %v", err, third.resets)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "hinge-angle0") {
		t.Errorf("a phone left as the run found it had its hinge moved:\n%s", b)
	}

	// A phone that does not fold: asked once in a run.
	adb, log = foldingADB(t, "DEFAULT")
	dev = &device{serial: "emulator-5556"}
	for range 3 {
		d := &running{app: &app{name: "courier"}, sdk: &sdk{adb: adb}, dev: dev}
		if err := d.foldBack(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(log); strings.Count(string(b), "device_state") != 1 {
		t.Errorf("a phone that does not fold was asked how it is folded:\n%s", b)
	}
}

// A device that does not fold says whether it is a tablet as Android does: by its screen's size
// class, as its configuration says (what emulators of a Pixel Tablet, a Pixel 9 Pro Fold unfolded
// and shut printed), and, for a device another Appium server drives, as Android makes that class
// of the screen's size and density it reports. Never the shape of its screenshots.
func TestADeviceSaysWhetherItIsATablet(t *testing.T) {
	for config, want := range map[string]string{
		"config: en-rUS-ldltr-sw800dp-w1280dp-h800dp-xlarge-notlong-notround-nowidecg-lowdr-land-xhdpi-finger-keyshidden-nokeys-navhidden-nonav-2560x1600-v37\n":                      "xlarge",
		"config: en-rUS-ldltr-sw852dp-w852dp-h883dp-large-notlong-notround-nowidecg-lowdr-port-390dpi-finger-keyshidden-nokeys-navhidden-nonav-2152x2076-v37\n":                       "large",
		"config: mcc310-mnc260-en-rUS-ldltr-sw443dp-w443dp-h994dp-normal-long-notround-nowidecg-lowdr-port-notnight-390dpi-finger-keysexposed-nokeys-navhidden-nonav-2424x1080-v37\n": "normal",
		"no config here": "",
	} {
		if got := configSizeClass(config); got != want {
			t.Errorf("the size class of %q is %q, want %q", config, got, want)
		}
	}
	for _, c := range []struct {
		size    string
		density int
		want    string
	}{{"2560x1600", 320, mobilecore.KindTablet}, {"1080x2400", 420, mobilecore.KindPhone}, {"1600x2560", 320, mobilecore.KindTablet}} {
		app := appiumtest.Start(t, appiumtest.App{Screens: screens(t), Start: "sign-in", Device: appiumtest.DeviceInfo{Size: c.size, Density: c.density}})
		h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
		register(h, app.URL)
		h.OK("the courier app is launched")
		var got string
		if err := mobilecore.OnDevice(h.SC, "courier", func(ctx context.Context, d mobilecore.Device) error {
			var err error
			got, err = d.(mobilecore.Kinded).Kind(ctx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("a screen of %s at %d dpi is a %s's, want a %s's", c.size, c.density, got, c.want)
		}
	}
}

// A device says how large its screen is as Android's display service does: the display that is
// on (a folding phone's outer screen shut, its inner one open), its pixels over its pixels an
// inch, as a Pixel 9 Pro Fold's emulator printed it.
func TestADeviceSaysHowLargeItsScreenIs(t *testing.T) {
	for _, c := range []struct {
		name, out string
		want      [2]float64
	}{
		{"open", "  mViewports=[DisplayViewport{type=INTERNAL, valid=true, isActive=true, displayId=0, uniqueId='local:4619827259835644672', physicalPort=0, orientation=0, densityDpi=390, xDpi=390.0, yDpi=390.0, logicalFrame=Rect(0, 0 - 2076, 2152), physicalFrame=Rect(0, 0 - 2076, 2152), deviceWidth=2076, deviceHeight=2152}]\n", [2]float64{2076.0 / 390 * 0.0254, 2152.0 / 390 * 0.0254}},
		{"shut", "  mViewports=[DisplayViewport{type=INTERNAL, valid=true, isActive=false, displayId=0, uniqueId='local:4619827259835644672', physicalPort=0, orientation=0, densityDpi=390, xDpi=390.0, yDpi=390.0, logicalFrame=Rect(0, 0 - 2076, 2152), physicalFrame=Rect(0, 0 - 2076, 2152), deviceWidth=2076, deviceHeight=2152}, DisplayViewport{type=INTERNAL, valid=true, isActive=true, displayId=0, uniqueId='local:4619827551948147201', physicalPort=1, orientation=0, densityDpi=390, xDpi=390.0, yDpi=390.0, logicalFrame=Rect(0, 0 - 1080, 2424), physicalFrame=Rect(0, 0 - 1080, 2424), deviceWidth=1080, deviceHeight=2424}]\n", [2]float64{1080.0 / 390 * 0.0254, 2424.0 / 390 * 0.0254}},
	} {
		got, err := screenOf(c.out)
		if err != nil || math.Abs(got[0]-c.want[0]) > 1e-9 || math.Abs(got[1]-c.want[1]) > 1e-9 {
			t.Errorf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
	if _, err := screenOf("nothing on"); err == nil {
		t.Error("a display service that says no viewport is on gives a size")
	}
}
