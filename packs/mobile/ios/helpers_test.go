package mobileios

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
)

func TestRegistrationErrors(t *testing.T) {
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	h.File("Courier.app/Info.plist", "")
	document, err := filepath.Abs("helpers_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rows [][]string
		want string
	}{
		{[][]string{{"device", "iPhone 16"}}, "needs its app, or the bundle id of an app the device has"},
		{[][]string{{"bundle id", "example.parcels.courier"}}, "needs a device"},
		{[][]string{{"app", "Courier.ipa"}, {"device", "iPhone 16"}}, "is for devices: simulators run a simulator build"},
		{[][]string{{"bundle id", "courier"}, {"device", "iPhone 16"}}, "is not a bundle identifier"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"locale", "German"}}, "is not a language and region"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"timezone", "Berlin/Mitte"}}, "is not a time zone"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"location", "Leipzig"}}, "is not a latitude and a longitude"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"permissions", "notifications"}}, "iOS simulators cannot grant notifications"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"permissions", "all"}}, "name each service"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"permissions", "Photo Library"}}, "is not a service the simulator grants"},
		{[][]string{{"bundle id", "a.b"}, {"appium", "farm.example"}}, "is not an http(s) URL"},
		{[][]string{{"app", "Courier.app"}, {"appium", "https://farm.example"}}, "needs its bundle id with an appium server"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"capability.bstack:options", "{}"}}, "are for its appium server"},
		{[][]string{{"bundle id", "a.b"}, {"appium", "https://farm.example"}, {"permissions", "location"}}, "its capabilities grant them"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"photos", "fixtures/no-such-photo.jpg"}}, `the courier ios app's photo "fixtures/no-such-photo.jpg"`},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"documents", "fixtures/no-such-document.pdf"}}, `the courier ios app's documents: "fixtures/no-such-document.pdf"`},
		{[][]string{{"bundle id", "a.b"}, {"appium", "https://farm.example"}, {"documents", document}}, "documents are put on simulators axx runs"},
		{[][]string{{"bundle id", "a.b"}, {"device", "d"}, {"screen", "big"}}, `unknown ios app property "screen"`},
	} {
		_ = h.Fails("the courier ios app with the following properties:", c.want, c.rows)
	}
}

// A farm's session: its Appium server installs the app afresh, with the
// farm's own options.
func TestCapabilities(t *testing.T) {
	farm := &app{locale: "en-US", caps: map[string]any{"bstack:options": capabilityValue(`{"deviceName": "iPhone 16"}`)}}
	caps := farm.capabilities("example.parcels.courier")
	b, _ := json.Marshal(caps["bstack:options"])
	if string(b) != `{"deviceName":"iPhone 16"}` || caps["appium:bundleId"] != "example.parcels.courier" || caps["appium:noReset"] != false {
		t.Errorf("a farm's caps: %v", caps)
	}
}

// The window apps are found by bundle id, beside Xcode's Developer folder
// (Xcode 27's Device Hub) or inside it (Simulator before).
func TestFindWindowApps(t *testing.T) {
	xcode := t.TempDir()
	dev := filepath.Join(xcode, "Developer")
	ids := map[string]string{
		filepath.Join(xcode, "Applications", "DeviceHub.app"):             "com.apple.dt.Devices",
		filepath.Join(xcode, "Applications", "Instruments.app"):           "com.apple.dt.Instruments",
		filepath.Join(dev, "Applications", "Simulator.app"):               "com.apple.iphonesimulator",
		filepath.Join(dev, "Applications", "Accessibility Inspector.app"): "com.apple.AccessibilityInspector",
	}
	for app := range ids {
		if err := os.MkdirAll(app, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := findWindowApps(t.Context(), dev, func(_ context.Context, app string) string { return ids[filepath.Clean(app)] })
	want := []windowApp{
		{filepath.Join(xcode, "Applications", "DeviceHub.app"), "com.apple.dt.Devices"},
		{filepath.Join(dev, "Applications", "Simulator.app"), "com.apple.iphonesimulator"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := findWindowApps(t.Context(), "", nil); got != nil {
		t.Errorf("without Xcode: %q", got)
	}
}

// The app starts in the registration's language and region.
func TestLaunchArguments(t *testing.T) {
	for locale, want := range map[string]string{
		"de-DE": "-AppleLanguages (de-DE) -AppleLocale de_DE",
		"en":    "-AppleLanguages (en) -AppleLocale en",
	} {
		a := &app{locale: locale}
		if got := strings.Join(a.launchArguments(), " "); got != want {
			t.Errorf("%s: %q, want %q", locale, got, want)
		}
	}
}

func TestConfig(t *testing.T) {
	s, err := parseConfig(Config{Devices: 2, BootTimeout: "90s"})
	if err != nil || s.devices != 2 || s.bootTimeout.Seconds() != 90 {
		t.Errorf("settings %+v, %v", s, err)
	}
	if _, err := parseConfig(Config{BootTimeout: "soon"}); err == nil || !strings.Contains(err.Error(), "not a duration") {
		t.Errorf("err %v", err)
	}
	if s, _ := parseConfig(Config{}); s.devices != 1 || s.bootTimeout.Minutes() != 20 {
		t.Errorf("one device and 20 minutes by default: %+v", s)
	}
}

// A registration's device: a device type with an iOS version or not, the
// newest runtime by default, and a runtime's version.
func TestDevices(t *testing.T) {
	for device, want := range map[string][2]string{
		"iPhone 16":              {"iPhone 16", ""},
		"iPhone 16, iOS 18.1":    {"iPhone 16", "iOS 18.1"},
		"iPhone 16 ,  iOS  17.5": {"iPhone 16", "iOS 17.5"},
		"parcels-iphone":         {"parcels-iphone", ""},
	} {
		if name, ios := splitDevice(device); name != want[0] || ios != want[1] {
			t.Errorf("%q: %q %q, want %q", device, name, ios, want)
		}
	}
	rts := []simRuntime{{Identifier: "r17", Name: "iOS 17.5", Version: "17.5"}, {Identifier: "r18", Name: "iOS 18.1", Version: "18.1"}, {Identifier: "r9", Name: "iOS 18.0", Version: "18.0"}}
	if r, _ := pickRuntime(rts, "", "iPhone-16"); r.Identifier != "r18" {
		t.Errorf("the newest: %s", r.Identifier)
	}
	if r, _ := pickRuntime(rts, "iOS 17.5", "iPhone-16"); r.Identifier != "r17" {
		t.Errorf("the one named: %s", r.Identifier)
	}
	if _, ok := pickRuntime(rts, "iOS 16.4", "iPhone-16"); ok {
		t.Error("a runtime Xcode lacks")
	}
	// A newer runtime that does not run the device type is passed over.
	rts = append(rts, simRuntime{Identifier: "r28", Name: "iOS 28.0", Version: "28.0", SupportedDeviceTypes: []simDeviceType{{Identifier: "iPhone-18"}}})
	if r, _ := pickRuntime(rts, "", "iPhone-16"); r.Identifier != "r18" {
		t.Errorf("the newest that runs an iPhone 16: %s", r.Identifier)
	}
	if r, _ := pickRuntime(rts, "", "iPhone-18"); r.Identifier != "r28" {
		t.Errorf("the newest that runs an iPhone 18: %s", r.Identifier)
	}
	if _, ok := pickRuntime(rts, "iOS 28.0", "iPhone-16"); ok {
		t.Error("a runtime named that does not run the device type")
	}
	if !newer("18.10", "18.9") || newer("18", "18.0") || !newer("26.0", "18.1") {
		t.Error("versions compare by their numbers")
	}
	if v := versionOf("com.apple.CoreSimulator.SimRuntime.iOS-18-1"); v != "18.1" {
		t.Errorf("version %q", v)
	}
	for _, s := range []string{"737939DC-9FBF-4AB5-9795-ED9A5D998D6B", "00008120-001A2B3C4D5E6F70"} {
		if !isUDID(s) {
			t.Errorf("%s is a UDID", s)
		}
	}
	if isUDID("iPhone 16") {
		t.Error("a device type is not a UDID")
	}
	sims := []simDevice{{Name: "iPhone 16", UDID: "737939DC-9FBF-4AB5-9795-ED9A5D998D6B"}}
	if d, ok := findUDID(sims, strings.ToLower(sims[0].UDID)); !ok || d.Name != "iPhone 16" {
		t.Errorf("found %v %v", d, ok)
	}
}

// A text in a predicate is a string of its own, whatever quotes it has.
func TestPredicateStrings(t *testing.T) {
	for text, want := range map[string]string{
		"PX-MOB-9401 delivered": `'PX-MOB-9401 delivered'`,
		"Don't allow":           `'Don\'t allow'`,
		`a\b`:                   `'a\\b'`,
	} {
		if got := predicateString(text); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

// A set's simulators are its own: simctl is told which set.
func TestSimulatorSets(t *testing.T) {
	if got := strings.Join(simSet("").args("boot", "U"), " "); got != "boot U" {
		t.Errorf("Xcode's set: %q", got)
	}
	if got := strings.Join(simSet("/cache/simulators").args("boot", "U"), " "); got != "--set /cache/simulators boot U" {
		t.Errorf("axx's set: %q", got)
	}
}

// An iPad is told by its device type, whichever way the pool has its
// simulators: of a device type, on a simulator of Xcode's, or as clones of
// one the project set up. Only an iPad is set to full screen apps.
func TestWhichSimulatorsAreIPads(t *testing.T) {
	for typeID, want := range map[string]bool{
		"com.apple.CoreSimulator.SimDeviceType.iPad-Pro-11-inch-M5-12GB": true,
		"com.apple.CoreSimulator.SimDeviceType.iPad-mini-A17-Pro":        true,
		"com.apple.CoreSimulator.SimDeviceType.iPad-A16":                 true,
		"com.apple.CoreSimulator.SimDeviceType.iPhone-16":                false,
		"com.apple.CoreSimulator.SimDeviceType.iPhone-Duo":               false,
		"": false,
	} {
		if got := isPad(typeID); got != want {
			t.Errorf("isPad(%q) = %v, want %v", typeID, got, want)
		}
	}
	pad, phone := "com.apple.CoreSimulator.SimDeviceType.iPad-A16", "com.apple.CoreSimulator.SimDeviceType.iPhone-16"
	for name, p := range map[string]*pool{
		"of a device type":      {typeID: pad},
		"a simulator's own":     {own: &simDevice{DeviceType: pad}, typeID: phone},
		"clones of a simulator": {source: &simDevice{DeviceType: pad}},
	} {
		if got := p.deviceType(); got != pad {
			t.Errorf("%s: the device type %q, want %q", name, got, pad)
		}
	}
}

// Simulators axx made are named for the axx that made them, so that one a
// killed run left is known as such.
func TestMadeNames(t *testing.T) {
	m := madeRE.FindStringSubmatch("axx-4242-1 iPhone 16-iOS 18.1")
	if m == nil || m[1] != "4242" {
		t.Errorf("match %v", m)
	}
	if slices.ContainsFunc([]string{"iPhone 16", "axx iPhone", "parcels-iphone"}, madeRE.MatchString) {
		t.Error("only axx's own names match")
	}
}

// A simulator a scenario put photos in is not the next scenario's: its library cannot be emptied,
// so axx deletes it, and the next lease makes another. One without photos goes back to the pool.
func TestASimulatorWithPhotosIsNotLeasedAgain(t *testing.T) {
	set := simSet(t.TempDir()) // simctl finds neither simulator in it
	clean := &device{set: set, udid: "clean", made: true}
	withPhotos := &device{set: set, udid: "with-photos", made: true, media: true}
	// A simulator axx keeps for runs is axx's as well: its photos go with it.
	unlocked := false
	keptWithPhotos := &device{set: set, udid: "kept-with-photos", kept: true, media: true, unlock: func() { unlocked = true }}
	p := &pool{all: []*device{clean, withPhotos, keptWithPhotos}, changed: make(chan struct{})}
	p.release(clean)
	p.release(withPhotos)
	p.release(keptWithPhotos)
	if !slices.Equal(p.free, []*device{clean}) || !slices.Equal(p.all, []*device{clean}) {
		t.Errorf("free %v, all %v: want only the simulator without photos", p.free, p.all)
	}
	if !unlocked {
		t.Error("the kept simulator with photos is still taken: the next run cannot make it again")
	}
}

// A scenario's documents go On My iPhone, as files of the simulator's Files app. On a simulator
// axx made, every reset first empties On My iPhone, files an app saved there included; on a
// simulator of the project's, it takes out only the documents axx put there, which it lists.
func TestDocumentsGoOnMyIPhoneAndOutAgain(t *testing.T) {
	group := t.TempDir()
	dir := filepath.Join(group, onMyIPhone)
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	names := func() []string {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	src := filepath.Join(t.TempDir(), "safe-place-PX-MOB-9401.pdf")
	write(src, "%PDF-1.4")
	// What a scenario before left: a document axx put, and a scan the app saved there itself.
	write(filepath.Join(dir, "pod-PX-MOB-9402.jpg"), "jpeg")
	write(filepath.Join(dir, "Exports", "deliveries.csv"), "csv")

	d := &running{app: &app{name: "courier", documents: []string{src}}, dev: &device{made: true}}
	if err := d.putDocumentsIn(group); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"safe-place-PX-MOB-9401.pdf"}) {
		t.Errorf("On My iPhone of a simulator axx made has %v, want only the scenario's document", got)
	}
	if !slices.Contains(d.resets, "documents On My iPhone: safe-place-PX-MOB-9401.pdf") {
		t.Errorf("resets %v", d.resets)
	}

	// A simulator of the project's keeps its own files: only the document axx put goes.
	write(filepath.Join(dir, "Rota October.pdf"), "%PDF-1.4")
	d = &running{app: &app{name: "courier"}, dev: &device{}}
	if err := d.putDocumentsIn(group); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, []string{"Rota October.pdf"}) {
		t.Errorf("On My iPhone of a simulator of the project's has %v, want its own file only", got)
	}
	if _, err := os.Stat(filepath.Join(group, documentsList)); !os.IsNotExist(err) {
		t.Errorf("the list of axx's documents outlives a scenario that put none: %v", err)
	}
}

// A simulator axx clones names its original's folders as its own (simctl get_app_container): its
// own On My iPhone is the folder of that name in its own data.
func TestAClonesFilesAreItsOwn(t *testing.T) {
	set := "/cache/axx/mobile/simulators"
	original := set + "/5262C1E9/data/Containers/Shared/AppGroup/F621ECE2"
	clone := set + "/E626FE31/data"
	if got, want := inDataOf(clone, original), clone+"/Containers/Shared/AppGroup/F621ECE2"; got != want {
		t.Errorf("the clone's files are at %s, want %s", got, want)
	}
	own := "/Users/someone/Library/Developer/CoreSimulator/Devices/0D13CB34/data/Containers/Shared/AppGroup/C9B3D3CD"
	if got := inDataOf("/Users/someone/Library/Developer/CoreSimulator/Devices/0D13CB34/data", own); got != own {
		t.Errorf("a simulator's own files moved to %s", got)
	}
	if got := inDataOf(clone, "/somewhere/else"); got != "/somewhere/else" {
		t.Errorf("a folder outside a simulator's data moved to %s", got)
	}
}

// A failure shows the last lines of the simulator's log, without its header, each cut short.
func TestLastLinesOfALog(t *testing.T) {
	log := "getpwuid_r did not find a match for uid 501\nFiltering the log data using \"process == x\"\nTimestamp               Ty Process[PID:TID]\n" +
		"2026-10-14 12:41:43.1 Df Courier[1:2] [example.parcels.courier:app] one\n\n" +
		"2026-10-14 12:41:43.2 Df usernotificationsd[3:4] Saving notification for example.parcels.courier\n" +
		"2026-10-14 12:41:43.3 Df Courier[1:2] [example.parcels.courier:app] three, rather longer than the rest\n"
	got := lastLines(log, 2, 60)
	want := "2026-10-14 12:41:43.2 Df usernotificationsd[3:4] Saving noti…\n2026-10-14 12:41:43.3 Df Courier[1:2] [example.parcels.couri…"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A folding iPhone's simulator has two screens of its own, the outer one the smaller; any other
// has one.
func TestASimulatorsOwnScreens(t *testing.T) {
	duo := `    Connected Screens:
    (1) LCD:
        Screen ID: 1
        Device Name: primary
        Screen Type: Integrated
        Pixel Size: {1398, 2034}
        Dot Pitch: 460
    (2) TVOut:
        Screen Type: TVOut
        Pixel Size: {720, 480}
    (3) LCD-1:
        Device Name: primary-1
        Screen Type: Integrated
        Pixel Size: {2007, 2853}
`
	if got, want := ownScreens(duo), []int{1398 * 2034, 2007 * 2853}; !slices.Equal(got, want) {
		t.Errorf("a folding iPhone's screens: %v, want %v", got, want)
	}
	phone := `    (1) LCD:
        Screen Type: Integrated
        Pixel Size: {1179, 2556}
    (2) TVOut:
        Screen Type: TVOut
        Pixel Size: {720, 480}
`
	if got := ownScreens(phone); len(got) != 1 {
		t.Errorf("an iPhone's screens: %v, want one", got)
	}
}
