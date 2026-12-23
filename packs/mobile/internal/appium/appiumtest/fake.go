// Package appiumtest is a fake Appium server for the mobile packs' tests:
// an app of screens, each a page source, which taps move between.
package appiumtest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// App is the fake app: its screens, and where taps go.
type App struct {
	// Screens are page sources by name; Start is the one the app starts on.
	Screens map[string]string
	Start   string
	// Taps moves to a screen when an element is tapped: by the XPath the
	// packs find it with, or by the text it shows; on "tap <screen>"
	// when a finger taps a point of the screen; on "drag left <screen>"
	// or "drag right <screen>" when a finger drags across it; and on
	// "scroll down <screen>" or "scroll up <screen>" when the screen is
	// scrolled (Android's scroll gesture).
	Taps map[string]string
	// Links moves to a screen when a deep link opens.
	Links map[string]string
	// Alerts are the texts of the dialogs the system shows over screens; Taps
	// moves on "accept <screen>" and "dismiss <screen>".
	Alerts map[string]string
	// AlertButtons are the buttons of a screen's dialog, in order, as WebDriverAgent lists them; a
	// screen without is a dialog the server lists no buttons of, as the UiAutomator2 server.
	AlertButtons map[string][]string
	// Unplaced are controls XCTest cannot place a tap on, by the XPath the packs find them with
	// (a web page's radio button past its first screen): WebDriverAgent says they are not
	// hittable, and its tap of one taps nothing and answers that it tapped.
	Unplaced []string
	// Ranged are fields UiAutomator2 takes for controls with a range, by the XPath the packs find
	// them with (a web page's number field, as Chrome presents it): it will not set their text.
	Ranged []string
	// Notifications is the screen of the device's notifications: opened over
	// the app (Android's shade, or a finger from iOS's top edge), and closed
	// by back or by activating the app.
	Notifications string
	// Device is what the device says of itself (mobile: deviceInfo): an iOS
	// device its interface's idiom (1, an iPad's), an Android device its
	// screen's size in pixels and its density.
	Device DeviceInfo
}

// DeviceInfo is what a device says of itself, as the drivers' deviceInfo
// command answers.
type DeviceInfo struct {
	Idiom   int    `json:"userInterfaceIdiom"`
	Size    string `json:"realDisplaySize,omitempty"`
	Density int    `json:"displayDensity,omitempty"`
}

// Server is a running fake.
type Server struct {
	URL string
	app App

	mu       sync.Mutex
	screen   string
	sessions int
	elements map[string]string // element ID -> the XPath it was found by
	typed    map[string]string // XPath -> what was typed
	// held is, for a field that was emptied, what it held before, while a read of it still finds
	// that (LateClears): Android's driver reads what a field holds before it types into it.
	held       map[string]string
	lateClears int
	// dropping is how many more times a field typed into loses its keys (DropTyping), all but
	// the last keeping of them.
	dropping, keeping int
	commands          []string // mobile: commands and other actions, in order
	drags             []Drag   // the fingers moved over the glass (W3C actions), in order
	caps              map[string]any
	shots             int
	state             int    // the app's state, as XCUITest reports it: 1 not running, 4 in front
	under             string // the screen under the notifications, while they are open
	moving            map[string]int
	// arriving are the next reads of a dialog's text that find it still
	// coming in, with no text; blank is whether the last read did, when an
	// answer is lost.
	arriving int
	blank    bool
	// stale are the next finds that lose what they found as it moves, as a notification
	// sliding away does under WebDriverAgent.
	stale int
	// staleAlerts are the next reads of a dialog that lose it as it changes, as UiAutomator2's do
	// when a dialog is drawn again while it comes in.
	staleAlerts int
	// expiring are the next taps of a found control that the server no longer has, the app
	// having drawn it again, as the UiAutomator2 server answers a dialog's button coming in.
	expiring int
	// staleFields are the next fills of a found field that find it gone, the app having drawn it
	// again, as the UiAutomator2 server answers a field of a page drawn anew for a phone just
	// unfolded.
	staleFields int
	// launchTimeouts are the next launches XCTest gives up on, as on a busy Mac; up is whether
	// the app came up all the same.
	launchTimeouts int
	launchUp       bool
	// launchesUnknown are the next launches SpringBoard refuses, not knowing the app yet: it
	// learns of an app a moment after it is installed.
	launchesUnknown int
	// sliding are the next screenshots that find the screen still moving, as a sheet sliding
	// away does; a swipe meanwhile is lost, as UIKit drops touches while a sheet moves.
	sliding int
	// keyboardMisses are the next closings of the keyboard WebDriverAgent fails, not knowing how:
	// as it does while the keyboard is still coming in, before its keys are on the screen.
	keyboardMisses int
	// unsealed are the next reads of the screen UiAutomator2 fails, the screen changing under it.
	unsealed int
	// keyboardSlow is how long the keyboard takes to go after a key closes it; WebDriverAgent,
	// which waits less, says it did not know how to close it. keyboardClosings counts closings.
	keyboardSlow     time.Duration
	keyboardClosings int
	// statusBarStale are the next reads of the screen's sizes that find the status bar gone, as
	// WebDriverAgent does when iOS draws it anew between its finding and its measuring it.
	statusBarStale int
	// landing is the screen the app lands on right after the next read of the screen, as a list
	// still scrolling as it is read does.
	landing string
	// landingAfter are the reads of the screen before the one it lands after.
	landingAfter int
	// driftUntil is when the app's controls stop moving, as a drawer sliding in or a list
	// settling after a scroll moves them; a tap meanwhile is lost.
	driftUntil time.Time
	// losing are the next taps the app takes no notice of, as a drawer that has slid in takes a
	// touch for a drag until it has told itself it is open.
	losing int
	// lighting is how many screenshots a tap the app takes no notice of lights its control up
	// for (LightUp), and lit how many of them are still to come.
	lighting, lit int

	// misdirecting is how many more times the keys typed into a field go to the field typed into
	// before it (MisdirectTyping), where the keyboard stayed; keyboard is that field's XPath.
	misdirecting int
	keyboard     string
}

// Start runs the fake for a test.
func Start(t *testing.T, app App) *Server {
	t.Helper()
	s := &Server{app: app, screen: app.Start, elements: map[string]string{}, typed: map[string]string{}, state: 1}
	srv := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Screen is the screen the app shows.
func (s *Server) Screen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.screen
}

// Arriving has the next reads of the dialog's text find it still coming in:
// it has no text yet, and an answer right after such a read is lost, as
// UiAutomator2's is.
func (s *Server) Arriving(reads int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.arriving = reads
}

// StaleAlerts has the next reads of a dialog lose it, as it is drawn again under them.
func (s *Server) StaleAlerts(reads int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staleAlerts = reads
}

// Moving has the next finds of a control miss it, as they do while it
// moves in, like a dialog's button: by the XPath the packs find it with.
func (s *Server) Moving(xpath string, misses int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.moving == nil {
		s.moving = map[string]int{}
	}
	s.moving[xpath] = misses
}

// Sliding has the next screenshots find the screen still moving, as a sheet slides away after
// its button is tapped; a swipe while it moves is lost.
func (s *Server) Sliding(shots int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sliding = shots
}

// Stale has the next finds of elements lose what they found, as the screen changes under them.
func (s *Server) Stale(finds int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stale = finds
}

// Expiring has the next taps of found controls find them gone from the server's cache.
func (s *Server) Expiring(taps int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expiring = taps
}

// StaleFields has the next fills of found fields (a replace, an emptying, typing) find them gone:
// the app drew them again after they were found.
func (s *Server) StaleFields(fills int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.staleFields = fills
}

// staleField reports whether this fill of a found field finds it gone, and answers so.
func (s *Server) staleField(fail func(code, message string)) bool {
	if s.staleFields <= 0 {
		return false
	}
	s.staleFields--
	s.commands = append(s.commands, "fill of a stale field")
	fail("stale element reference", "The element does not exist in DOM anymore")
	return true
}

// LaunchTimeouts has the next launches answer that XCTest timed out launching the app, as it
// does on a busy Mac: with the app up all the same, or not.
func (s *Server) LaunchTimeouts(launches int, up bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.launchTimeouts, s.launchUp = launches, up
}

// LaunchesUnknown has the next launches refused, as SpringBoard refuses an app installed a
// moment before, which it does not know yet.
func (s *Server) LaunchesUnknown(launches int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.launchesUnknown = launches
}

// KeyboardComingIn has the next closings of the keyboard fail, as WebDriverAgent's do while the
// keyboard is still coming in: it finds no key it knows to close it with.
func (s *Server) KeyboardComingIn(closings int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyboardMisses = closings
}

// Unsealed has the next reads of the screen fail as UiAutomator2's do now and then while the
// screen changes under them.
func (s *Server) Unsealed(reads int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsealed = reads
}

// KeyboardSlowToGo has the keyboard take a while to go after a key closes it, as on a busy Mac:
// WebDriverAgent, which waits three seconds for it, says it did not know how to close it.
func (s *Server) KeyboardSlowToGo(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keyboardSlow = d
}

// StatusBarStale has the next reads of the screen's sizes fail on a status bar that went stale:
// iOS drew it anew (as a dialog went) between WebDriverAgent's finding it and its measuring it.
func (s *Server) StatusBarStale(reads int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statusBarStale = reads
}

// KeyboardClosings are how many times a key was tapped to close the keyboard.
func (s *Server) KeyboardClosings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keyboardClosings
}

// Lands has the app move on to a screen right after the next read of the screen, as a list still
// scrolling as the screen is read lands a row further on: the read shows a row where another one
// is by the time it is found.
func (s *Server) Lands(screen string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.landing, s.landingAfter = screen, 0
}

// LandsAfter has the app move on to a screen right after a later read of the screen, reads of it
// from now: a list that comes in while a step is at work on the screen before it, which the
// step read and has not acted on yet.
func (s *Server) LandsAfter(reads int, screen string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.landing, s.landingAfter = screen, reads
}

// Drifting has the app's controls move for a while, as a drawer sliding in or a list settling
// after a scroll moves them: where a control is changes as it is read, and a tap meanwhile is lost,
// as a drawer or a list takes it to stop instead.
func (s *Server) Drifting(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.driftUntil = time.Now().Add(d)
}

// LoseTaps has the app take no notice of the next taps, as a drawer that has just slid in, on a
// busy device, takes a touch for the start of a drag: the screen stays as it was.
func (s *Server) LoseTaps(taps int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.losing = taps
}

// LightUp has a tap the app takes no notice of light its control up all the same, for the next
// screenshots, as a row does under a finger whether or not the app acts on the tap: the screen
// changes, and is then as it was.
func (s *Server) LightUp(shots int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lighting = shots
}

// Show moves the app to a screen, as the app would by itself.
func (s *Server) Show(screen string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.screen = screen
}

// Found is the selector the packs found the element of id by.
func (s *Server) Found(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.elements[id]
}

// Commands are the mobile: commands and actions the packs sent.
func (s *Server) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.commands...)
}

// Drag is a finger moved over the glass: where it went down, and where it came up (the same
// point for a tap).
type Drag struct {
	From, To image.Point
}

// Drags are the fingers the packs moved over the glass with actions, in order.
func (s *Server) Drags() []Drag {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Drag(nil), s.drags...)
}

// DropTyping has the next times a field is typed into lose their keys, all of them or all but
// the last keep, as a keyboard that is not ready yet drops the keys it is sent: the driver has
// typed, and the field holds less.
func (s *Server) DropTyping(times, keep int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropping, s.keeping = times, keep
}

// MisdirectTyping has the next times a field is typed into send its keys to the field typed into
// before it, as a tap on the field that the system cancels leaves the keyboard where it was: the
// driver has typed, the field holds nothing, and the other field holds its text and the keys.
func (s *Server) MisdirectTyping(times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.misdirecting = times
}

// LateClears has the next times a field is emptied show what it held to the read that follows, as
// an app that applies a change on its next frame does (a Compose field, on its next
// recomposition): the driver has emptied the field, and reads it before the app has.
func (s *Server) LateClears(times int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lateClears = times
}

// Typed is what was typed into the element an XPath finds.
func (s *Server) Typed(xpath string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.typed[xpath]
}

// Capabilities are the last session's capabilities.
func (s *Server) Capabilities() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.caps
}

var (
	sessionRE   = regexp.MustCompile(`^/session/([^/]+)(/.*)?$`)
	elementRE   = regexp.MustCompile(`^/element/([^/]+)/([a-z]+)$`)
	attributeRE = regexp.MustCompile(`^/element/([^/]+)/attribute/([A-Za-z]+)$`)
	// The iOS pack finds an element by its type and where it is.
	containsRE = regexp.MustCompile(`^label CONTAINS\[c\] '((?:[^'\\]|\\.)*)'`)
	nameRE     = regexp.MustCompile(`^name == '([^']*)'$`)
)

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	s.mu.Lock()
	defer s.mu.Unlock()
	reply := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"value": v}) }
	fail := func(code, msg string) {
		w.WriteHeader(http.StatusNotFound)
		reply(map[string]string{"error": code, "message": msg})
	}
	if r.URL.Path == "/status" {
		reply(map[string]any{"ready": true})
		return
	}
	if r.URL.Path == "/session" && r.Method == http.MethodPost {
		s.sessions++
		s.caps, _ = body["capabilities"].(map[string]any)["alwaysMatch"].(map[string]any)
		s.screen = s.app.Start
		reply(map[string]any{"sessionId": fmt.Sprintf("s%d", s.sessions), "capabilities": map[string]any{"appPackage": "example.parcels.courier"}})
		return
	}
	m := sessionRE.FindStringSubmatch(r.URL.Path)
	if m == nil {
		fail("unknown command", r.URL.Path)
		return
	}
	path := m[2]
	switch {
	case r.Method == http.MethodDelete && path == "":
		s.commands = append(s.commands, "end session")
		reply(nil)
	case path == "/source":
		if s.unsealed > 0 {
			s.unsealed--
			fail("unknown error", "Cannot set AccessibilityNodeInfo's field 'mSealed' to 'true'")
			return
		}
		reply(s.app.Screens[s.screen])
		if s.landing != "" && s.landingAfter > 0 {
			s.landingAfter--
		} else if s.landing != "" {
			s.screen, s.landing = s.landing, ""
		}
	case path == "/screenshot":
		reply(base64.StdEncoding.EncodeToString(s.shot()))
	case path == "/window/rect":
		reply(map[string]float64{"x": 0, "y": 0, "width": 1080, "height": 2400})
	case path == "/alert/text":
		text, ok := s.app.Alerts[s.screen]
		if !ok {
			fail("no such alert", "No alert is present on the screen")
			return
		}
		if s.staleAlerts > 0 {
			s.staleAlerts--
			fail("stale element reference", "androidx.test.uiautomator.StaleObjectException")
			return
		}
		if s.blank = s.arriving > 0; s.blank {
			s.arriving--
			text = ""
		}
		reply(text)
	case path == "/wda/alert/buttons":
		buttons, ok := s.app.AlertButtons[s.screen]
		if !ok {
			fail("unknown command", "The requested resource could not be found")
			return
		}
		reply(buttons)
	case path == "/alert/accept" || path == "/alert/dismiss":
		if _, ok := s.app.Alerts[s.screen]; !ok {
			fail("no such alert", "No alert is present on the screen")
			return
		}
		verb := strings.TrimPrefix(path, "/alert/")
		if name, _ := body["name"].(string); name != "" {
			verb += " with " + name
		}
		if s.blank {
			s.blank = false
			s.commands = append(s.commands, verb+" alert, lost")
			reply(nil)
			return
		}
		s.commands = append(s.commands, verb+" alert")
		if next, ok := s.app.Taps[verb+" "+s.screen]; ok {
			s.screen = next
		}
		reply(nil)
	case path == "/back":
		s.commands = append(s.commands, "back")
		s.closeNotifications()
		reply(nil)
	case path == "/actions" && keys(body) != "":
		// Keys go to whatever has the focus: the field tapped last.
		s.commands = append(s.commands, "keys "+keys(body))
		reply(nil)
	case path == "/appium/gestures/fling":
		// A quick finger, which the device's own driver moves: "fling" and where, in the order
		// of the commands.
		area, _ := json.Marshal(body["area"])
		s.commands = append(s.commands, "fling "+string(area))
		reply(false)
	case path == "/actions":
		s.commands = append(s.commands, "drag")
		from, to, held := finger(body)
		s.drags = append(s.drags, Drag{From: from, To: to})
		switch {
		case from.Y == 0: // from the top edge, as Notification Center is pulled down
			s.openNotifications()
		case from == to:
			if next, ok := s.app.Taps["tap "+s.screen]; ok {
				s.screen = next
			}
		case abs(to.X-from.X) > abs(to.Y-from.Y):
			way := "right"
			if to.X < from.X {
				way = "left"
			}
			if next, ok := s.app.Taps["drag "+way+" "+s.screen]; ok {
				s.screen = next
			}
		case s.sliding > 0:
			s.commands = append(s.commands, "the swipe was lost: the screen was still moving")
		}
		if held > 0 {
			s.commands = append(s.commands, fmt.Sprintf("held %dms", held))
		}
		reply(nil)
	case path == "/appium/device/is_keyboard_shown":
		reply(strings.Contains(s.app.Screens[s.screen], "<XCUIElementTypeKeyboard"))
	case path == "/appium/settings":
		settings, _ := json.Marshal(body["settings"])
		s.commands = append(s.commands, "settings "+string(settings))
		reply(nil)
	case path == "/element" || path == "/elements":
		using, _ := body["using"].(string)
		value, _ := body["value"].(string)
		if s.stale > 0 {
			s.stale--
			fail("stale element reference", "The previously found element is not present in the current view anymore.")
			return
		}
		if s.moving[value] > 0 {
			s.moving[value]--
			fail("no such element", "An element could not be located on the page using the given search parameters.")
			return
		}
		if !s.has(using, value) {
			if path == "/elements" {
				reply([]any{}) // none: as WebDriver says it
				return
			}
			fail("no such element", "An element could not be located on the page using the given search parameters.")
			return
		}
		id := fmt.Sprintf("e%d", len(s.elements)+1)
		s.elements[id] = value
		ref := map[string]string{"element-6066-11e4-a52e-4f735466cecf": id}
		if path == "/elements" {
			reply([]any{ref})
			return
		}
		reply(ref)
	case path == "/execute/sync":
		script, _ := body["script"].(string)
		args, _ := body["args"].([]any)
		arg, _ := json.Marshal(args)
		s.commands = append(s.commands, script+" "+string(arg))
		if script == "mobile: deepLink" && len(args) > 0 {
			url, _ := args[0].(map[string]any)["url"].(string)
			if next, ok := s.app.Links[url]; ok {
				s.screen = next
			}
		}
		switch script {
		case "mobile: replaceElementValue":
			// Appium's command for the UiAutomator2 server's send of keys that replaces.
			if len(args) > 0 {
				arg, _ := args[0].(map[string]any)
				id, _ := arg["elementId"].(string)
				text, _ := arg["text"].(string)
				xpath, known := s.elements[id]
				if !known {
					fail("no such element", "The element identified by '"+id+"' is not present in the cache or has expired. Try to find it again")
					return
				}
				if s.staleField(fail) {
					return
				}
				if slices.Contains(s.app.Ranged, xpath) {
					fail("invalid element state", "ACTION_SET_PROGRESS has failed on the element 'android.view.accessibility.AccessibilityNodeInfo'")
					return
				}
				delete(s.held, xpath)
				s.keyboard, s.typed[xpath] = xpath, text
			}
		case "mobile: openNotifications":
			s.openNotifications()
		case "mobile: hideKeyboard":
			if s.keyboardMisses > 0 {
				s.keyboardMisses--
				fail("invalid element state", "Did not know how to dismiss the keyboard. Try to dismiss it in the way supported by your application under test.")
				return
			}
			s.keyboardClosings++
			next, ok := s.app.Taps["hide keyboard "+s.screen]
			if ok && s.keyboardSlow > 0 {
				from := s.screen
				time.AfterFunc(s.keyboardSlow, func() {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.screen == from {
						s.screen = next
					}
				})
				fail("invalid element state", "Did not know how to dismiss the keyboard. Try to dismiss it in the way supported by your application under test.")
				return
			}
			if ok {
				s.screen = next
			}
		case "mobile: activateApp":
			s.closeNotifications()
			s.state = 4
		case "mobile: launchApp":
			if s.launchesUnknown > 0 {
				s.launchesUnknown--
				fail("invalid argument", `Error Domain=FBSOpenApplicationServiceErrorDomain Code=1 "The request to open \"example.parcels.courier\" failed." UserInfo={NSLocalizedFailureReason=The request was denied by service delegate (SBMainWorkspace) for reason: NotFound ("Application \"example.parcels.courier\" is unknown to FrontBoard").}`)
				return
			}
			if s.launchTimeouts > 0 {
				s.launchTimeouts--
				if s.launchUp {
					s.state = 4
				}
				fail("invalid argument", `Error Domain=XCTDaemonErrorDomain Code=5 "Timed out attempting to launch app." UserInfo={NSLocalizedDescription=Timed out attempting to launch app.}`)
				return
			}
			s.state = 4
		case "mobile: terminateApp":
			s.state = 1
		case "mobile: backgroundApp":
			s.state = 3
		case "mobile: queryAppState":
			reply(s.state)
			return
		case "mobile: deviceInfo":
			reply(s.app.Device)
			return
		case "mobile: deviceScreenInfo":
			if s.statusBarStale > 0 {
				s.statusBarStale--
				fail("stale element reference", `The previously found element "StatusBar" is not present in the current view anymore.`)
				return
			}
			reply(map[string]any{"statusBarSize": map[string]any{"width": 54, "height": 5}, "scale": 2})
			return
		case "mobile: scrollGesture":
			// "scroll down <screen>" in Taps is a screen that scrolls, to the screen it shows
			// next; UiAutomator2 answers whether the view can scroll further.
			if len(args) > 0 {
				way, _ := args[0].(map[string]any)["direction"].(string)
				if next, ok := s.app.Taps["scroll "+way+" "+s.screen]; ok {
					s.screen = next
					reply(true)
					return
				}
			}
			reply(false)
			return
		case "mobile: swipe":
			if s.sliding > 0 {
				s.commands = append(s.commands, "the swipe was lost: the screen was still moving")
			}
		}
		if script == "mobile: getSystemBars" {
			reply(map[string]any{"statusBar": map[string]any{"visible": true, "x": 0, "y": 0, "width": 108, "height": 10}})
			return
		}
		reply(nil)
	default:
		if am := attributeRE.FindStringSubmatch(path); am != nil {
			xpath := s.elements[am[1]]
			e := first(s.app.Screens[s.screen], xpath)
			if e == nil {
				fail("stale element reference", "The element '"+am[1]+"' does not exist in DOM anymore")
				return
			}
			switch am[2] {
			case "hittable":
				shown, _ := e.attr("visible")
				reply(shown != "false" && !slices.Contains(s.app.Unplaced, xpath))
			case "value":
				// A field's text, as iOS's driver gives it: what was typed into it, a dot for each
				// character of a password; its placeholder (the screen's own value) while empty.
				v, _ := e.attr("value")
				if typed := s.typed[xpath]; typed != "" {
					v = typed
					if kind, _ := e.attr("type"); kind == "XCUIElementTypeSecureTextField" {
						v = strings.Repeat("•", len([]rune(typed)))
					}
				}
				reply(v)
			default:
				v, _ := e.attr(am[2])
				reply(v)
			}
			return
		}
		em := elementRE.FindStringSubmatch(path)
		if em == nil {
			fail("unknown command", path)
			return
		}
		xpath := s.elements[em[1]]
		switch em[2] {
		case "click":
			if slices.Contains(s.app.Unplaced, xpath) {
				// XCTest finds no point to tap, and WebDriverAgent keeps that to itself.
				s.commands = append(s.commands, "lost tap "+xpath)
				reply(nil)
				return
			}
			if s.expiring > 0 {
				s.expiring--
				fail("no such element", "The element identified by '"+em[1]+"' is not present in the cache or has expired. Try to find it again")
				return
			}
			if s.losing > 0 {
				s.losing--
				s.lit = s.lighting
				s.commands = append(s.commands, "lost tap "+xpath)
				reply(nil)
				return
			}
			if time.Now().Before(s.driftUntil) {
				s.commands = append(s.commands, "lost tap "+xpath)
				reply(nil)
				return
			}
			s.commands = append(s.commands, "tap "+xpath)
			if next, ok := s.app.Taps[xpath]; ok {
				s.screen = next
			}
			reply(nil)
		case "rect":
			e := first(s.app.Screens[s.screen], xpath)
			if e == nil {
				fail("stale element reference", "The element '"+em[1]+"' does not exist in DOM anymore")
				return
			}
			r := e.rect()
			if left := time.Until(s.driftUntil); left > 0 {
				r["y"] += float64(left / (10 * time.Millisecond)) // still moving: further along each read
			}
			reply(r)
		case "clear":
			if s.staleField(fail) {
				return
			}
			if s.lateClears > 0 && s.typed[xpath] != "" {
				s.lateClears--
				if s.held == nil {
					s.held = map[string]string{}
				}
				s.held[xpath] = s.typed[xpath]
			}
			s.typed[xpath] = ""
			reply(nil)
		case "value":
			if s.staleField(fail) {
				return
			}
			if slices.Contains(s.app.Ranged, xpath) {
				fail("invalid element state", "ACTION_SET_PROGRESS has failed on the element 'android.view.accessibility.AccessibilityNodeInfo'")
				return
			}
			text, _ := body["text"].(string)
			// The UiAutomator2 server's own: told to replace, it sets the field's text and
			// reads nothing.
			if replace, _ := body["replace"].(bool); replace {
				s.commands = append(s.commands, "fill "+text)
				delete(s.held, xpath)
				s.keyboard, s.typed[xpath] = xpath, text
				reply(nil)
				return
			}
			s.commands = append(s.commands, "type "+text)
			// Not told to, it reads what the field holds and sets that and the text: what an
			// app has not emptied yet, it still reads.
			if was, late := s.held[xpath]; late {
				delete(s.held, xpath)
				s.typed[xpath] = was
			}
			if s.dropping > 0 {
				s.dropping--
				r := []rune(text)
				text = string(r[max(0, len(r)-s.keeping):])
			}
			if s.misdirecting > 0 && s.keyboard != "" && s.keyboard != xpath {
				s.misdirecting--
				s.typed[s.keyboard] += text
				reply(nil)
				return
			}
			s.keyboard = xpath
			s.typed[xpath] += text
			reply(nil)
		default:
			fail("unknown command", path)
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// keys is the text a keyboard's actions type, the keys that are no characters (End, Backspace)
// left out; "" for actions of no keyboard.
func keys(body map[string]any) string {
	sources, _ := body["actions"].([]any)
	var b strings.Builder
	for _, src := range sources {
		k, _ := src.(map[string]any)
		if k["type"] != "key" {
			continue
		}
		actions, _ := k["actions"].([]any)
		for _, a := range actions {
			act, _ := a.(map[string]any)
			if v, _ := act["value"].(string); act["type"] == "keyDown" {
				if r := []rune(v); len(r) == 1 && (r[0] < 0xE000 || r[0] > 0xF8FF) {
					b.WriteString(v)
				}
			}
		}
		if b.Len() == 0 {
			return " " // a keyboard that typed no character
		}
	}
	return b.String()
}

// finger is where a finger's actions put it down and lift it, and how long it rests there before
// lifting.
func finger(body map[string]any) (from, to image.Point, held int) {
	pointers, _ := body["actions"].([]any)
	if len(pointers) == 0 {
		return
	}
	p, _ := pointers[0].(map[string]any)
	actions, _ := p["actions"].([]any)
	moves := 0
	for _, a := range actions {
		a, _ := a.(map[string]any)
		n := func(k string) int { f, _ := a[k].(float64); return int(f) }
		switch a["type"] {
		case "pointerMove":
			to = image.Pt(n("x"), n("y"))
			if moves == 0 {
				from = to
			}
			moves++
			held = 0
		case "pause":
			if moves > 1 {
				held = n("duration")
			}
		}
	}
	return from, to, held
}

func (s *Server) openNotifications() {
	if s.app.Notifications != "" && s.under == "" {
		s.under, s.screen = s.screen, s.app.Notifications
	}
}

func (s *Server) closeNotifications() {
	if s.under != "" {
		s.screen, s.under = s.under, ""
	}
}

// Shots are the screenshots of screens, 108x240 PNGs: each screen a colour
// of its own unless set here.
var Shots = map[string]color.Color{}

// shot is a PNG of the screen: a colour per screen, the status bar a colour
// of its own that changes with each shot, as a clock does.
func (s *Server) shot() []byte {
	c, ok := Shots[s.screen]
	if !ok {
		sum := 0
		for _, r := range s.screen {
			sum = sum*31 + int(r)
		}
		c = color.RGBA{uint8(sum), uint8(sum >> 8), uint8(sum >> 16), 0xff}
	}
	if s.lit > 0 {
		s.lit--
		c = color.RGBA{0xd0, 0xd0, 0xd0, 0xff}
	}
	if s.sliding > 0 {
		s.sliding--
		c = color.RGBA{uint8(0xff * (s.sliding % 2)), uint8(0xff * (s.sliding % 2)), 0x80, 0xff}
	}
	s.shots++
	img := image.NewRGBA(image.Rect(0, 0, 108, 240))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 108, 10), image.NewUniform(color.RGBA{uint8(s.shots), 0, 0, 0xff}), image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// has reports whether the screen has what a locator finds: an XPath by
// bounds, or by type and place, as the packs find elements, or an id.
func (s *Server) has(using, value string) bool {
	src := s.app.Screens[s.screen]
	switch using {
	case "xpath":
		return first(src, value) != nil
	case "id":
		return strings.Contains(src, `resource-id="`+value+`"`) || strings.Contains(src, ` name="`+value+`"`)
	case "-ios predicate string":
		// What the iOS pack asks for: a label or value that contains a text, or a name; or either
		// of two names.
		for _, part := range strings.Split(value, " OR ") {
			if m := containsRE.FindStringSubmatch(part); m != nil {
				return strings.Contains(strings.ToLower(src), strings.ToLower(strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(m[1])))
			}
			if m := nameRE.FindStringSubmatch(part); m != nil && strings.Contains(src, ` name="`+m[1]+`"`) {
				return true
			}
		}
	}
	return false
}
