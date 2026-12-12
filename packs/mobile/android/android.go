// Package mobileandroid is the mobile-android pack: Android apps on
// emulators and devices, which Appium's UiAutomator2 driver runs. Each
// scenario leases a device of its own and starts from a clean app.
package mobileandroid

import (
	"context"

	"github.com/nimbusxr/axx/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
)

// Name is the pack's name.
const Name = "mobile-android"

const since = "0.1.5"

// Pack returns the mobile-android pack.
func Pack() core.Pack { return pack{} }

type pack struct{}

const packDoc = `Android apps, on emulators axx starts or on devices adb lists, driven by the UiAutomator2 server ([Appium](https://appium.io)'s), which axx downloads on first use, installs on each device and keeps running while the device is in use. It needs the Android SDK (ANDROID_HOME): its emulator and its devices (AVDs), and adb.

**Each scenario has a device to itself.** axx starts emulators of a device (AVD) as scenarios need them, read-only so that several run at once and nothing a scenario changes outlives it, up to ` + "`devices`" + ` at once (1 by default: Android scenarios then take turns). A scenario leases a device for its whole run.

**Each scenario starts from a clean app.** Before the app starts, its data is cleared (and with it what it stored, its permissions and its notifications), the permissions the registration names are granted, the photos axx put in the library before are taken out (and the registration's put in), so are the documents in Downloads, the system's file picker starts afresh (on an emulator axx started), and the device's language, time zone and location are set. There is no switch that skips it: a scenario is one journey, and that journey is its own.

**Scrolling.** A step that brings a control into view asks its view to scroll, as a screen reader does, and touches nothing: through a small accessibility service of axx's own, which axx downloads with its release (checked against the release's checksums; an axx built from a commit builds it, with the SDK's build-tools and a JDK), installs on the device, and names in the device's accessibility settings for the run. Other accessibility services that are on keep running during a run. Where axx has no service (` + "`axx doctor`" + ` says), and on a device another Appium server drives, the step swipes instead, which is slower.

**What the camera sees.** On an emulator axx starts, the back camera renders the AVD's environment, which axx sets for each scenario: what ` + "`the <app> app's camera sees <file>`" + ` gives it (a picture, a video or a glTF scene, seen from where the phone is in it), or else the emulator's own room. In a debuggable app that has ARCore, an agent axx attaches as the app starts answers ARCore from the scene. An emulator started from a quick-boot snapshot saved with another camera starts afresh the first time a scenario's camera sees something.`

func (pack) Manifest() core.Manifest {
	return core.Manifest{
		Name:         Name,
		Namespace:    Name,
		Doc:          packDoc,
		Requires:     []string{mobilecore.Name},
		ConfigSchema: []byte(configSchema),
		Steps:        steps(),
		Checks:       checks(),
	}
}

func steps() []core.StepDef {
	return []core.StepDef{
		{
			ID: "mobile-android.app", Keyword: "Given", Arg: core.ArgTable, Since: since,
			Expr: "the {word} android app with the following properties:",
			Doc:  "Register an Android app, and the device it runs on. The app starts when a step launches it or opens a link in it.",
			Table: &core.TableDoc{
				Columns: []string{"property", "value"},
				Rows: []core.TableRow{
					{Name: "apk", Takes: "the app: an APK, a file of the project"},
					{Name: "package", Takes: "the app's package; with no `apk`, an app the device has"},
					{Name: "activity", Takes: "the activity the app starts with", Default: "the APK's launcher activity"},
					{Name: "device", Takes: "an emulator's device (AVD) axx starts, like `Pixel_9`, or a device adb lists, by its serial", Required: true},
					{Name: "permissions", Takes: "the permissions the app has from the start, like `POST_NOTIFICATIONS, ACCESS_FINE_LOCATION`"},
					{Name: "locale", Takes: "the device's language and region, like `de-DE`", Default: "en-US"},
					{Name: "timezone", Takes: "the device's time zone, like `Europe/Berlin`", Default: "UTC"},
					{Name: "host ports", Takes: "ports of the machine axx runs on that the app reaches as `localhost` on the device, like `5500, 8090`: the app calls `http://localhost:5500` as it does on a developer's device, and gets the service there"},
					{Name: "location", Takes: "where an emulator says it is, every second as a phone's GPS does: a latitude and a longitude, like `51.3397, 12.3731`. An emulator whose device has no GPS (`hw.gps = no` in its AVD's config.ini, as a tablet's has it) tells its apps nothing: a scenario that names a location, or moves the phone, stops there and says so", Default: "where an emulator starts (37.4219983, -122.084), whatever the scenario before set"},
					{Name: "photos", Takes: "image or video files put in the device's photo library before the app starts, for it to pick, like `photos/begin.jpg, photos/end.jpg` (found as a step finds a file: next to the feature file first; put in DCIM/axx): the library shows each by the time it was taken, from the file's own metadata. The next scenario's reset takes them out again", Default: "none"},
					{Name: "documents", Takes: "files put in the device's Downloads before the app starts, where the system's file picker shows them, for the app to pick, like `documents/safe-place-authorization.pdf` (found as a step finds a file: next to the feature file first; the phone has them by their names). The picker opens at Recent: tap Show roots, then Downloads, then the file. The next scenario's reset takes them out again: on an emulator axx started, Downloads is emptied, whatever an app saved there too", Default: "none"},
					{Name: "appium", Takes: "an Appium server of the project's own or a device farm's, which then runs the device, in place of `device`"},
					{Name: "capability.<name>", Takes: "an Appium capability for that server, like a device farm's options, as text or JSON"},
				},
			},
			Examples: []string{"Given the courier android app with the following properties:\n  | apk         | ../courier/android/app/build/outputs/apk/debug/app-debug.apk |\n  | device      | Pixel_9                                                      |\n  | permissions | POST_NOTIFICATIONS                                           |"},
			Run: func(sc *core.Scenario, a core.Args) error {
				return registerApp(sc, a.String(0), a.Table)
			},
		},
		{
			ID: "mobile-android.back", Keyword: "When", Since: since,
			Expr:     "the {word} app's back button is pressed",
			Doc:      "Press Android's back button: back to the previous screen, or out of the app from its first.",
			Examples: []string{"When the courier app's back button is pressed"},
			Run: func(sc *core.Scenario, a core.Args) error {
				return mobilecore.OnDevice(sc, a.String(0), func(ctx context.Context, d mobilecore.Device) error {
					return d.Session().Back(ctx)
				})
			},
		},
	}
}

// registerApp registers an Android app in a scenario from its
// registration's table: the step does, in a run, and the pack's side in the
// axx host, in the scenario it has for a run's (host.go), from the same
// rows. In a run that an axx host serves, the app's device is the host's to
// run (mobilecore.Hosted); a device of an Appium server's is that server's.
func registerApp(sc *core.Scenario, name string, t *core.Table) error {
	rows, err := mobilecore.Properties(t, func(v string) string { return v })
	if err != nil {
		return err
	}
	app, err := parseApp(sc, name, mobilecore.Table(rows))
	if err != nil {
		return err
	}
	var platform mobilecore.Platform = runner{app: app}
	if app.server == "" {
		platform = mobilecore.Hosted(sc, Name, app.name, rows, platform)
	}
	return mobilecore.Register(sc, &mobilecore.App{Name: app.name, Platform: platform})
}
