package mobileandroid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nimbusxr/axx/internal/cloudstep/cloudtest"
	appcore "github.com/nimbusxr/axx/packs/app/core"
	mobilecore "github.com/nimbusxr/axx/packs/mobile/core"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium/appiumtest"
)

// shopBag is a shop's bag, short enough to fit the screen, under the shop's row of departments,
// which scrolls sideways (Compose's horizontalScroll): nothing on the page scrolls up or down.
const shopBag = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="0" width="1080" height="2400">
<android.widget.FrameLayout index="0" package="example.shop" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][1080,2400]" displayed="true">
<android.view.View index="0" package="example.shop" class="android.view.View" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,220][1080,352]" displayed="true">
<android.widget.TextView index="0" package="example.shop" class="android.widget.TextView" text="Home &amp; kitchen" clickable="true" enabled="true" scrollable="false" bounds="[32,236][380,336]" displayed="true"/>
<android.widget.TextView index="1" package="example.shop" class="android.widget.TextView" text="Garden" clickable="true" enabled="true" scrollable="false" bounds="[412,236][700,336]" displayed="true"/>
<android.widget.TextView index="2" package="example.shop" class="android.widget.TextView" text="Toys" clickable="true" enabled="true" scrollable="false" bounds="[732,236][1048,336]" displayed="true"/>
</android.view.View>
<android.widget.TextView index="1" package="example.shop" class="android.widget.TextView" text="Your bag" clickable="false" enabled="true" scrollable="false" bounds="[32,400][1048,480]" displayed="true"/>
<android.widget.Button index="2" package="example.shop" class="android.widget.Button" text="Check out" clickable="true" enabled="true" scrollable="false" bounds="[32,520][1048,640]" displayed="true"/>
</android.widget.FrameLayout></hierarchy>`

// shopAisle is the same row of departments over a page that scrolls up and down.
const shopAisle = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="0" width="1080" height="2400">
<android.widget.FrameLayout index="0" package="example.shop" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][1080,2400]" displayed="true">
<android.view.View index="0" package="example.shop" class="android.view.View" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,220][1080,352]" displayed="true">
<android.widget.TextView index="0" package="example.shop" class="android.widget.TextView" text="Garden" clickable="true" enabled="true" scrollable="false" bounds="[412,236][700,336]" displayed="true"/>
</android.view.View>
<android.view.View index="1" package="example.shop" class="android.view.View" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,352][1080,2400]" displayed="true">
<android.widget.TextView index="0" package="example.shop" class="android.widget.TextView" text="Parcel scales" clickable="true" enabled="true" scrollable="false" bounds="[32,400][1048,480]" displayed="true"/>
</android.view.View>
</android.widget.FrameLayout></hierarchy>`

// shopSideways is a page on a phone held on its side: as wide for its height as a row, and the
// screen's height under the app's bar.
const shopSideways = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy index="0" class="hierarchy" rotation="1" width="2400" height="1080">
<android.widget.FrameLayout index="0" package="example.shop" class="android.widget.FrameLayout" text="" clickable="false" enabled="true" scrollable="false" bounds="[0,0][2400,1080]" displayed="true">
<android.view.View index="0" package="example.shop" class="android.view.View" text="" clickable="false" enabled="true" scrollable="true" bounds="[0,160][2400,1080]" displayed="true">
<android.widget.TextView index="0" package="example.shop" class="android.widget.TextView" text="Parcel scales" clickable="true" enabled="true" scrollable="false" bounds="[32,200][1048,280]" displayed="true"/>
</android.view.View>
</android.widget.FrameLayout></hierarchy>`

// upOrDown is what of the server's commands moved a finger up or down, or a view: drags (the
// tests' devices swipe nothing sideways), flings and the driver's gestures up or down. A row is
// still looked along, left and right.
func upOrDown(srv *appiumtest.Server) []string {
	var out []string
	for _, c := range srv.Commands() {
		if c == "drag" || strings.HasPrefix(c, "fling ") || strings.Contains(c, `"direction":"down"`) || strings.Contains(c, `"direction":"up"`) {
			out = append(out, c)
		}
	}
	return out
}

// A row that scrolls sideways is never scrolled up or down: on a page that has nothing else that
// scrolls, a step that scrolls down for a control finds nothing moved, and touches nothing. A
// finger dragged down the row stayed on its middle department, which took it for a tap.
func TestARowThatScrollsSidewaysIsNeverScrolledUpOrDown(t *testing.T) {
	sv, in := standInScrolls(t, func(int, map[string]any) map[string]any {
		return map[string]any{"found": true, "scrolls": true, "offered": true, "performed": true, "moved": true}
	})
	for name, sv := range map[string]*scrolls{"with the scroll service": sv, "without it": nil} {
		for _, way := range []string{"down", "up"} {
			d, srv := deviceServing(t, sv, "", shopBag)
			moved, err := d.Scroll(t.Context(), way)
			if err != nil {
				t.Fatal(err)
			}
			if moved {
				t.Errorf("%s, a scroll %s moved something", name, way)
			}
			if got := upOrDown(srv); len(got) > 0 {
				t.Errorf("%s, a scroll %s touched the screen: %q", name, way, got)
			}
		}
	}
	if asks := in.asked(); len(asks) > 0 {
		t.Errorf("the row was asked to scroll: %v", asks)
	}
}

// A page on a phone held on its side is as wide for its height as a row, but it is no row: where
// it cannot be asked, it is still swiped.
func TestAPageOnAPhoneOnItsSideIsStillSwiped(t *testing.T) {
	d, srv := deviceServing(t, nil, "", shopSideways)
	if _, err := d.Scroll(t.Context(), "down"); err != nil {
		t.Fatal(err)
	}
	drags := srv.Drags()
	if len(drags) != 1 {
		t.Fatalf("the page was swiped %d times, want once: %q", len(drags), srv.Commands())
	}
	if f := drags[0]; f.From.Y <= f.To.Y || f.To.Y < 160 || f.From.Y > 1080 {
		t.Errorf("the finger went from %v to %v: want up the page, from 160 to 1080", f.From, f.To)
	}
}

// A page under a row of departments is what is swiped and flung, not the row, which comes first
// in the screen's tree.
func TestThePageUnderARowIsSwipedAndFlungNotTheRow(t *testing.T) {
	d, srv := deviceServing(t, nil, "", shopAisle)
	if _, err := d.Scroll(t.Context(), "down"); err != nil {
		t.Fatal(err)
	}
	s, err := d.Screen(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.fling(t.Context(), s, "down"); err != nil {
		t.Fatal(err)
	}
	for _, f := range srv.Drags() {
		if f.From.Y < 352 || f.To.Y < 352 {
			t.Errorf("a finger went from %v to %v: on the row, above 352", f.From, f.To)
		}
	}
	flung := false
	for _, c := range srv.Commands() {
		if area, ok := strings.CutPrefix(c, "fling "); ok {
			flung = true
			if !strings.Contains(area, `"top":`) || strings.Contains(area, `"top":226`) {
				t.Errorf("flung %s: the row", area)
			}
		}
	}
	if !flung || len(srv.Drags()) != 1 {
		t.Errorf("want one swipe and one fling of the page: %q", srv.Commands())
	}
}

// With the keyboard up, a swipe closes it first and finds the page again on the screen without
// it: the page, not the row above it.
func TestAPageFoundAgainOnceTheKeyboardIsClosedIsNoRow(t *testing.T) {
	d, srv := deviceServing(t, nil, "", shopAisle)
	// adb says the keyboard shows until it is closed with Back.
	dir := t.TempDir()
	adb := filepath.Join(dir, "adb")
	script := "#!/bin/sh\ncase \"$*\" in\n*KEYCODE_BACK*) touch " + filepath.Join(dir, "closed") + " ;;\n*'dumpsys input_method'*) [ -e " + filepath.Join(dir, "closed") + " ] && echo mInputShown=false || echo mInputShown=true ;;\nesac\n"
	if err := os.WriteFile(adb, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	d.sdk = &sdk{adb: adb}
	if _, err := d.Scroll(t.Context(), "down"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "closed")); err != nil {
		t.Fatal("the keyboard was not closed")
	}
	drags := srv.Drags()
	if len(drags) != 1 || drags[0].From.Y < 352 || drags[0].To.Y < 352 {
		t.Errorf("want one swipe of the page, below 352: %v", drags)
	}
}

// The step of the report: on the shop's bag, which has nothing that scrolls up or down, a control
// that is not there is not scrolled into view, and the app is still on the bag. A device on a
// farm's Appium server is scrolled with UiAutomator2's own gesture, which here, on the row, is a
// tap on its middle department.
func TestAControlNotOnAPageOfARowIsNotScrolledTo(t *testing.T) {
	app := appiumtest.Start(t, appiumtest.App{
		Screens: map[string]string{"bag": shopBag, "garden": shopAisle},
		Start:   "bag",
		Taps:    map[string]string{"scroll down bag": "garden", "scroll up bag": "garden"},
	})
	h := cloudtest.New(t, appcore.Pack(), mobilecore.Pack(), Pack())
	register(h, app.URL)
	h.OK("the courier app is launched")
	t.Cleanup(mobilecore.SetActionTimeout(300 * time.Millisecond))
	_ = h.Fails(`the "Nowhere on this page" button is scrolled into view in the courier app`, `"Nowhere on this page"`)
	if got := app.Screen(); got != "bag" {
		t.Errorf("the app is on %s, not the bag", got)
	}
	if got := upOrDown(app); len(got) > 0 {
		t.Errorf("the step touched the screen: %q", got)
	}
}
