package mobilecore

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

func testJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The streams send each frame as a part of a multipart response: by its
// Content-Length (WebDriverAgent's, UiAutomator2's), or with none, from the
// JPEG's start to its end.
func TestReadMJPEG(t *testing.T) {
	a, b := testJPEG(t, 8, 16, color.RGBA{200, 0, 0, 255}), testJPEG(t, 8, 16, color.RGBA{0, 200, 0, 255})
	var stream bytes.Buffer
	fmt.Fprintf(&stream, "--BoundaryString\r\nContent-type: image/jpg\r\nContent-Length: %d\r\n\r\n", len(a))
	stream.Write(a)
	fmt.Fprintf(&stream, "\r\n--BoundaryString\r\nContent-type: image/jpg\r\n\r\n")
	stream.Write(b)
	stream.WriteString("\r\n")
	var got [][]byte
	_ = readMJPEG(&stream, func(f []byte) { got = append(got, f) })
	if len(got) != 2 || !bytes.Equal(got[0], a) || !bytes.Equal(got[1], b) {
		t.Fatalf("frames %d, want the 2 JPEGs as sent", len(got))
	}
}

// A phone's screen is in its place, as big as fits, and a tap shows where
// it was, in the window's coordinates.
// A step that ends before the stream sent a frame (WebDriverAgent's starts seconds late on a busy
// machine) gets the screen all the same: a screenshot, half its size, as the stream's frames are.
func TestAStepBeforeTheStreamsFirstFrameHasItsScreen(t *testing.T) {
	f := &feed{}
	if b, _ := f.after(time.Now(), 50*time.Millisecond); b != nil {
		t.Fatal("a frame from a stream that sent none")
	}
	f.shoot = func(context.Context) ([]byte, error) {
		img := image.NewRGBA(image.Rect(0, 0, 400, 800))
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, err
		}
		return b.Bytes(), nil
	}
	b, w := f.shot(context.Background())
	if b == nil || w != 200 {
		t.Fatalf("the step's screen is %d bytes, %d wide; want a screenshot 200 wide", len(b), w)
	}
	if _, err := jpeg.Decode(bytes.NewReader(b)); err != nil {
		t.Errorf("the step's screen is not a JPEG, as the stream's frames are: %v", err)
	}
}

func TestFeedDrawsTheScreenAndItsTouches(t *testing.T) {
	f := &feed{window: appium.Rect{Width: 400, Height: 800}}
	f.add(testJPEG(t, 200, 400, color.RGBA{250, 250, 250, 255}))
	now := time.Now()
	f.touch(appium.Touch{From: appium.Point{X: 100, Y: 200}, To: appium.Point{X: 100, Y: 200}, At: now})
	out := image.NewRGBA(image.Rect(0, 0, slotWidth*2, slotHeight))
	if !f.draw(out, image.Rect(slotWidth, 0, 2*slotWidth, slotHeight), now, true) {
		t.Fatal("no screen drawn")
	}
	// 200x400 fits a 592x1280 place as 592x1184, 48 from the top.
	if c := out.RGBAAt(slotWidth+296, 640); c.R < 200 || c.B < 200 {
		t.Errorf("the screen is not in its place: %v", c)
	}
	if c := out.RGBAAt(10, 640); c != (color.RGBA{}) {
		t.Errorf("the other place is drawn on: %v", c)
	}
	// (100, 200) of a 400x800 window is a quarter across, a quarter down.
	tap := out.RGBAAt(slotWidth+148, 48+296)
	if tap.B < 200 || tap.R > 200 {
		t.Errorf("no tap where the finger was: %v", tap)
	}
	later := image.NewRGBA(out.Bounds())
	f.draw(later, image.Rect(slotWidth, 0, 2*slotWidth, slotHeight), now.Add(time.Second), true)
	if c := later.RGBAAt(slotWidth+148, 48+296); c.B < 200 || c.R < 200 {
		t.Errorf("a tap still shows a second after: %v", c)
	}
}

// What draws the finger itself (a demo's stage) gets the screen without the
// touches, and where the finger is: at a tap, and as far as it has got along
// a swipe, with how many touches there were.
func TestAFeedSaysWhereTheFingerIs(t *testing.T) {
	f := &feed{window: appium.Rect{Width: 400, Height: 800}}
	f.add(testJPEG(t, 200, 400, color.RGBA{250, 250, 250, 255}))
	place := image.Rect(slotWidth, 0, 2*slotWidth, slotHeight)
	now := time.Now()
	if _, _, n := f.finger(place, now); n != 0 {
		t.Errorf("%d touches before any", n)
	}
	f.touch(appium.Touch{From: appium.Point{X: 100, Y: 200}, To: appium.Point{X: 100, Y: 200}, At: now})
	out := image.NewRGBA(image.Rect(0, 0, slotWidth*2, slotHeight))
	if !f.draw(out, place, now, false) {
		t.Fatal("no screen drawn")
	}
	if tap := out.RGBAAt(slotWidth+148, 48+296); tap.R < 200 || tap.B < 200 {
		t.Errorf("a tap is drawn in the picture without touches: %v", tap)
	}
	// (100, 200) of a 400x800 window is a quarter across, a quarter down
	// its screen, which is 592x1184, 48 from the place's top.
	if at, when, n := f.finger(place, now); at != image.Pt(slotWidth+148, 48+296) || !when.Equal(now) || n != 1 {
		t.Errorf("the finger at %v since %v after %d touches, want %v and 1", at, when, n, image.Pt(slotWidth+148, 48+296))
	}
	// A swipe down the screen, half done.
	f.touch(appium.Touch{From: appium.Point{X: 200, Y: 200}, To: appium.Point{X: 200, Y: 600}, At: now, Length: time.Second})
	if at, _, n := f.finger(place, now.Add(500*time.Millisecond)); at != image.Pt(slotWidth+296, 48+592) || n != 2 {
		t.Errorf("half along the swipe: the finger at %v after %d touches, want %v and 2", at, n, image.Pt(slotWidth+296, 48+592))
	}
	if at, _, _ := f.finger(place, now.Add(3*time.Second)); at != image.Pt(slotWidth+296, 48+888) {
		t.Errorf("after the swipe: the finger at %v, want its end, %v", at, image.Pt(slotWidth+296, 48+888))
	}
}

// iPadOS shows an app whose window does not fill the screen as big as fits, in the screen's
// middle (an iPad mini (A20 Pro): a window of 768 by 1024 points on a screen of 756 by 1158): the
// window's points are placed in the picture of the screen there, for a finger and for what a
// control looks like; a window that fills the screen fills the picture.
func TestAWindowSmallerThanTheScreenShowsInItsMiddle(t *testing.T) {
	boxed := appium.Rect{Width: 768, Height: 1024}
	screen := image.Rect(0, 0, 1512, 2316) // the iPad mini's screen, in pixels
	in := inWindow(boxed, screen)
	for _, c := range []struct{ x, y, wantX, wantY float64 }{
		{0, 0, 0, 150},                 // the window's corner, under a band 75 points tall
		{384, 512, 756, 1158},          // its middle, the screen's
		{768, 1024, 1512, 2166},        // its other corner, over the band below
		{723, 36, 1423.40625, 220.875}, // a button in its navigation bar
	} {
		if x, y := in(c.x, c.y); x != c.wantX || y != c.wantY {
			t.Errorf("(%v, %v) of the window is at (%v, %v) of the screen, want (%v, %v)", c.x, c.y, x, y, c.wantX, c.wantY)
		}
	}
	if x, y := inWindow(appium.Rect{Width: 820, Height: 1180}, image.Rect(0, 0, 1640, 2360))(410, 590); x != 820 || y != 1180 {
		t.Errorf("a window that fills the screen: its middle at (%v, %v), want (820, 1180)", x, y)
	}

	f := &feed{window: boxed}
	f.add(testJPEG(t, 756, 1158, color.RGBA{250, 250, 250, 255}))
	now := time.Now()
	f.touch(appium.Touch{From: appium.Point{X: 384, Y: 0}, To: appium.Point{X: 384, Y: 0}, At: now})
	if at, _, _ := f.finger(image.Rect(0, 0, 756, 1158), now); at != image.Pt(378, 75) {
		t.Errorf("a tap on the window's top edge is drawn at %v, want %v, under the band", at, image.Pt(378, 75))
	}
}

func TestOutlineShowsTheShownControls(t *testing.T) {
	root := &Node{Class: "XCUIElementTypeApplication", Label: "Couriers", Displayed: true, Enabled: true}
	button := &Node{Role: RoleButton, Label: "Deliver", Displayed: true, Parent: root}
	hidden := &Node{Role: RoleText, Text: "behind the keyboard", Parent: root}
	box := &Node{Role: RoleCheckbox, Label: "Signed for", Displayed: true, Enabled: true, Checkable: true, Parent: root}
	// A field with nothing in it is known by the hint it shows: the outline says it, so that a
	// field a step did not find by name is not one with no name at all.
	field := &Node{Role: RoleField, Hint: "Who did you speak to? For example: a neighbour", ID: "q19", Displayed: true, Enabled: true, Parent: root}
	root.Children = []*Node{button, hidden, box, field}
	got := outline(&Screen{Nodes: []*Node{root, button, hidden, box, field}})
	want := "XCUIElementTypeApplication name=\"Couriers\"\n  button name=\"Deliver\" enabled=\"false\"\n  checkbox name=\"Signed for\" checked=\"false\"\n" +
		"  field hint=\"Who did you speak to? For example: a neighbour\" id=\"q19\"\n"
	if got != want {
		t.Errorf("outline:\n%s\nwant:\n%s", got, want)
	}
}

func TestPhonesKeepTheirOrder(t *testing.T) {
	p := &phones{}
	for _, n := range []string{"courier", "depot", "courier"} {
		p.add(n)
	}
	if got := strings.Join(p.list(), ","); got != "courier,depot" {
		t.Errorf("phones %s", got)
	}
}

// A screen stream that sends no frames says what went wrong with it, for the scenario's log.
func TestAStreamWithoutFramesSaysWhy(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	f := &feed{cancel: cancel, done: make(chan struct{})}
	go f.run(ctx, srv.URL)
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mu.Lock()
		broke := f.broke
		f.mu.Unlock()
		if broke != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.stop()
	if f.frames != 0 || !strings.Contains(f.broke, "404") {
		t.Errorf("frames %d, broke %q", f.frames, f.broke)
	}
}

// A phone held upright has the place it always had; a tablet, and a device on
// its side, has one of its screen's shape, as long as a phone's is tall: a
// tablet on its side once had a third of a phone's place, its letters too
// small to read.
func TestADevicesPlaceHasItsScreensShape(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h int
		want image.Point
	}{
		{"an iPhone", 590, 1278, image.Pt(slotWidth, slotHeight)},
		{"an Android phone", 540, 1200, image.Pt(slotWidth, slotHeight)},
		{"a phone on its side", 1278, 590, image.Pt(slotHeight, slotWidth)},
		{"an iPad", 834, 1210, image.Pt(882, slotHeight)},
		{"an iPad on its side", 1210, 834, image.Pt(slotHeight, 882)},
		{"an Android tablet on its side", 1280, 800, image.Pt(slotHeight, 800)},
		{"no screen yet", 0, 0, image.Pt(slotWidth, slotHeight)},
	} {
		if got := slotOf(c.w, c.h); got != c.want {
			t.Errorf("%s (%dx%d): a place of %v, want %v", c.name, c.w, c.h, got, c.want)
		}
	}
}

// The scenario's picture is its devices side by side, each in a place of its
// own shape, set when a screen first shows and kept, as a video has one size.
func TestThePictureHasAPlaceForEachDevice(t *testing.T) {
	screen := func(w, h int) *feed {
		f := &feed{}
		f.add(testJPEG(t, w, h, color.RGBA{250, 250, 250, 255}))
		return f
	}
	t.Run("a tablet on its side", func(t *testing.T) {
		rs := &recordings{feeds: map[string]*feed{"courier": screen(1280, 800)}}
		places, size := rs.layout([]string{"courier"})
		if want := image.Rect(0, 0, 1280, 800); places[0] != want || size != want.Size() {
			t.Errorf("the place %v in a picture of %v, want %v, the whole picture", places[0], size, want)
		}
		if at := placed(image.Rect(0, 0, 1280, 800), places[0]); at != places[0] {
			t.Errorf("the screen is at %v, want the whole of its place %v", at, places[0])
		}
	})
	t.Run("a phone, as it always was", func(t *testing.T) {
		rs := &recordings{feeds: map[string]*feed{"courier": screen(590, 1278)}}
		places, size := rs.layout([]string{"courier"})
		if want := image.Rect(0, 0, slotWidth, slotHeight); places[0] != want || size != want.Size() {
			t.Errorf("the place %v in a picture of %v, want %v", places[0], size, want)
		}
	})
	t.Run("as fine as the screen, for a demo", func(t *testing.T) {
		rs := &recordings{fine: true, feeds: map[string]*feed{"courier": screen(1668, 2420)}}
		_, size := rs.layout([]string{"courier"})
		if want := image.Pt(1764, 2560); size != want {
			t.Errorf("a picture of %v, want %v: no smaller than the iPad's screen", size, want)
		}
	})
	t.Run("a phone on its side has room for the steps", func(t *testing.T) {
		rs := &recordings{feeds: map[string]*feed{"courier": screen(1278, 590)}}
		places, size := rs.layout([]string{"courier"})
		if want := image.Pt(slotHeight, leastHeight); size != want || places[0].Size() != want {
			t.Errorf("a picture of %v with a place of %v, want both %v", size, places[0].Size(), want)
		}
	})
	t.Run("a place is kept", func(t *testing.T) {
		rs := &recordings{feeds: map[string]*feed{"courier": screen(834, 1210)}}
		names := []string{"courier", "depot"}
		// The depot's app has no screen yet: its place is like the courier's.
		before, size := rs.layout(names)
		if want := image.Pt(2*882, slotHeight); size != want {
			t.Fatalf("a picture of %v, want %v: two places of an iPad's shape", size, want)
		}
		// Its screen shows, on its side, and the courier's turns: the picture stays as it is.
		rs.feeds["depot"] = screen(1210, 834)
		rs.feeds["courier"] = screen(1210, 834)
		after, sizeAfter := rs.layout(names)
		if sizeAfter != size || after[0] != before[0] || after[1] != before[1] {
			t.Errorf("the places changed from %v (%v) to %v (%v): a video has one size", before, size, after, sizeAfter)
		}
	})
	t.Run("before any screen shows", func(t *testing.T) {
		rs := &recordings{feeds: map[string]*feed{}}
		if _, size := rs.layout([]string{"courier"}); size != image.Pt(slotWidth, slotHeight) {
			t.Errorf("a picture of %v, want a phone's", size)
		}
		// Nothing was kept: the first screen still sets the place.
		rs.feeds["courier"] = screen(1280, 800)
		if _, size := rs.layout([]string{"courier"}); size != image.Pt(1280, 800) {
			t.Errorf("once its screen shows, a picture of %v, want 1280 by 800", size)
		}
	})
}

// A folding phone's screen says how the phone is folded, for what watches the scenario (a
// demo draws it shut or open): asked when its screen first shows, and again when the screen is
// of another shape, as it is once the phone is opened, with where the app's window is then; and
// each second, as a phone partly opened and opened shows the same screen.
func TestAFoldingPhoneSaysHowItIsFolded(t *testing.T) {
	sc := core.NewScenario(t.Context(), core.ScenarioInfo{}, core.NewSuite(core.SuiteOptions{}), nil)
	scenarioPhones.Of(sc).add("courier")
	var asked atomic.Int32
	fold := atomic.Value{}
	fold.Store("closed")
	// The app's window, in points: on the outer screen of an iPhone Duo, then on its inner one.
	window := atomic.Value{}
	window.Store(appium.Rect{Width: 466, Height: 678})
	// While gate is set, the phone has not answered yet.
	var gate atomic.Value
	gate.Store(make(chan struct{}))
	close(gate.Load().(chan struct{}))
	f := &feed{ctx: context.Background(), folds: func(context.Context) (string, error) {
		asked.Add(1)
		<-gate.Load().(chan struct{})
		return fold.Load().(string), nil
	}, windowOf: func(context.Context) (appium.Rect, error) { return window.Load().(appium.Rect), nil }}
	rs := scenarioRecordings.Of(sc)
	rs.feeds["courier"] = f
	// The stream goes on sending frame, and the screen says it is folded as wanted.
	said := func(frame []byte, want string) recording.About {
		t.Helper()
		var a recording.About
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			f.add(frame)
			if a = rs.about(sc, ""); len(a.Folds) == 1 && a.Folds[0] == want {
				return a
			}
		}
		t.Fatalf("the screen says it is folded %v, want %q", a.Folds, want)
		return a
	}
	shut := testJPEG(t, 540, 1212, color.RGBA{250, 250, 250, 255})
	said(shut, "closed")
	// The same screen again asks nothing.
	f.add(testJPEG(t, 540, 1212, color.RGBA{20, 20, 20, 255}))
	if n := asked.Load(); n != 1 {
		t.Errorf("the phone was asked %d times for a screen of one shape, want once", n)
	}
	// Opened: its inner screen, of another shape, where the app's window is now. Its frames show
	// once the phone said how it is folded: until then, the outer screen's frame, shut.
	fold.Store("open")
	window.Store(appium.Rect{Width: 669, Height: 951})
	inner := testJPEG(t, 1004, 1427, color.RGBA{250, 250, 250, 255})
	open := make(chan struct{})
	gate.Store(open)
	f.add(inner)
	f.add(inner)
	f.mu.Lock()
	still := f.frame.Bounds().Size()
	f.mu.Unlock()
	if a := rs.about(sc, ""); len(a.Folds) != 1 || a.Folds[0] != "closed" || still != image.Pt(540, 1212) {
		t.Errorf("before the phone said it is open, the screen shows a frame of %v, folded %v; want the outer screen's, closed", still, a.Folds)
	}
	close(open)
	said(inner, "open")
	f.mu.Lock()
	w := f.window
	f.mu.Unlock()
	if w != (appium.Rect{Width: 669, Height: 951}) {
		t.Errorf("the app's window is at %+v, want the inner screen's 669 by 951", w)
	}
	// Partly closed: the same screen, which the phone is asked of each second.
	every := foldEvery
	foldEvery = 10 * time.Millisecond
	t.Cleanup(func() { foldEvery = every })
	ctx, stop := context.WithCancel(t.Context())
	go f.followFold(ctx)
	fold.Store("half")
	said(inner, "half")
	stop()

	// A phone that does not fold says nothing.
	plain := &feed{ctx: context.Background(), folds: func(context.Context) (string, error) { return "", nil }}
	rs.feeds["courier"] = plain
	plain.add(testJPEG(t, 590, 1278, color.RGBA{250, 250, 250, 255}))
	time.Sleep(50 * time.Millisecond)
	if a := rs.about(sc, ""); a.Folds != nil {
		t.Errorf("a phone that does not fold says %v", a.Folds)
	}
}

// A phone, a tablet and a folding phone are each a screen of their own for what watches the
// scenario (a demo shows each in its own surface): the picture of a kind has its devices alone,
// and a step on an app says the screen of its device's kind is the one it acts on.
func TestEachKindOfDeviceIsAScreenOfItsOwn(t *testing.T) {
	sc := core.NewScenario(t.Context(), core.ScenarioInfo{}, core.NewSuite(core.SuiteOptions{}), nil)
	for _, app := range []string{"courier", "depot"} {
		scenarioPhones.Of(sc).add(app)
	}
	rs := scenarioRecordings.Of(sc)
	rs.feeds["courier"], rs.feeds["depot"] = &feed{ctx: context.Background()}, &feed{ctx: context.Background()}
	rs.feeds["courier"].add(testJPEG(t, 590, 1278, color.RGBA{250, 250, 250, 255}))
	rs.feeds["depot"].add(testJPEG(t, 1180, 820, color.RGBA{20, 20, 20, 255}))
	rs.kinds["courier"], rs.kinds["depot"] = KindPhone, KindTablet
	for kind, want := range map[string]int{KindPhone: 1, KindTablet: 1, "": 2} {
		if got := len(rs.about(sc, kind).Screens); got != want {
			t.Errorf("the %q screen has %d devices, want %d", kind, got, want)
		}
	}
	// A device that says how large its screen is has it said with its picture.
	rs.feeds["depot"].size = [2]float64{0.2271, 0.1578}
	if got := rs.about(sc, KindTablet).Sizes; len(got) != 1 || got[0] != [2]float64{0.2271, 0.1578} {
		t.Errorf("the tablet's screen says it is %v, want 22.71 by 15.78 cm", got)
	}
	if got := rs.about(sc, KindPhone).Sizes; got != nil {
		t.Errorf("the phone, which did not say, says %v", got)
	}
	// And how round its screen's corners are.
	rs.feeds["depot"].corners = [4]float64{0.0013, 0.0098, 0.0098, 0.0013}
	if got := rs.about(sc, KindTablet).Corners; len(got) != 1 || got[0] != [4]float64{0.0013, 0.0098, 0.0098, 0.0013} {
		t.Errorf("the tablet's screen's corners are %v", got)
	}
	if got := rs.about(sc, KindPhone).Corners; got != nil {
		t.Errorf("the phone, which did not say, has corners %v", got)
	}
	if pic := rs.pictureOf(sc, KindTablet, false); pic == nil || pic.Bounds().Dx() <= pic.Bounds().Dy() {
		t.Errorf("the tablet's picture is not the tablet's, on its side: %v", pic)
	}
	recording.Watch(func(*core.Scenario) bool { return true }, func(*core.Scenario, string, recording.Look, func() recording.About) {})
	t.Cleanup(func() { recording.Watch(nil, nil) })
	actedOn(sc, "depot")
	if got := recording.ActedOn(sc); got != KindTablet {
		t.Errorf("a step on the depot app acted on %q, want the tablet", got)
	}
	if got := recording.ActedOn(sc); got != "" {
		t.Errorf("the next step acted on %q before it said so", got)
	}
}

// While a step folds a phone, or opens it, the picture keeps the phone as it was: as a folding
// phone switches screens, neither shows the app. Once the step is done, the picture takes up the
// screen that shows it, from its first frame, the frames of the screen before left out.
func TestAFoldStepLeavesTheSwitchingScreensOut(t *testing.T) {
	sc := core.NewScenario(t.Context(), core.ScenarioInfo{}, core.NewSuite(core.SuiteOptions{}), nil)
	scenarioPhones.Of(sc).add("courier")
	fold := atomic.Value{}
	fold.Store("closed")
	f := &feed{ctx: context.Background(), folds: func(context.Context) (string, error) { return fold.Load().(string), nil }}
	// How large each screen is and how round its corners, which the phone says of the inner one
	// once the test lets it.
	outerSize, innerSize := [2]float64{0.072, 0.105}, [2]float64{0.152, 0.107}
	outerCorners, innerCorners := [4]float64{0.0013, 0.0098, 0.0098, 0.0013}, [4]float64{0.0091, 0.0091, 0.0091, 0.0091}
	gate := make(chan struct{})
	f.measures = func(context.Context) ([2]float64, error) {
		if fold.Load() == "open" {
			<-gate
			return innerSize, nil
		}
		return outerSize, nil
	}
	f.rounds = func(context.Context) ([4]float64, error) {
		if fold.Load() == "open" {
			<-gate
			return innerCorners, nil
		}
		return outerCorners, nil
	}
	rs := scenarioRecordings.Of(sc)
	rs.feeds["courier"] = f
	shown := func() (image.Point, []string) {
		f.mu.Lock()
		var size image.Point
		if f.frame != nil {
			size = f.frame.Bounds().Size()
		}
		f.mu.Unlock()
		return size, rs.about(sc, "").Folds
	}
	outer := testJPEG(t, 540, 1212, color.RGBA{250, 250, 250, 255})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		f.add(outer)
		if about := rs.about(sc, ""); len(about.Folds) == 1 && about.Folds[0] == "closed" && len(about.Corners) == 1 {
			break
		}
	}
	if about := rs.about(sc, ""); len(about.Sizes) != 1 || about.Sizes[0] != outerSize || len(about.Corners) != 1 || about.Corners[0] != outerCorners {
		t.Fatalf("shut, the picture says the screen is %v, its corners %v; want the outer screen's", about.Sizes, about.Corners)
	}
	resume := foldingScreen(sc, "courier")
	// The outer screen going dark, turned with the app; the inner one lighting with the home screen.
	f.add(testJPEG(t, 1212, 540, color.RGBA{0, 0, 0, 255}))
	f.add(testJPEG(t, 1004, 1427, color.RGBA{0, 0, 0, 255}))
	if size, folds := shown(); size != image.Pt(540, 1212) || len(folds) != 1 || folds[0] != "closed" {
		t.Errorf("as the step folds the phone, the picture shows a frame of %v, folded %v; want the outer screen's, closed", size, folds)
	}
	fold.Store("open")
	// Times the test sets, as a slow machine takes its time between the frames.
	lag, wait := streamLag, resumeWait
	streamLag, resumeWait = time.Hour, time.Hour
	t.Cleanup(func() { streamLag, resumeWait = lag, wait })
	// The step ends once the picture has the screen that shows.
	done := make(chan struct{})
	go func() {
		resume()
		close(done)
	}()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		f.mu.Lock()
		awaiting := f.awaiting
		f.mu.Unlock()
		if awaiting {
			break
		}
	}
	// Until the first frame taken up, the phone shows as it was; the frames the stream sends just
	// after the step, and those of the outer screen, are left out; the inner screen's shows.
	if size, folds := shown(); size != image.Pt(540, 1212) || len(folds) != 1 || folds[0] != "closed" {
		t.Errorf("as the step is done, the picture shows a frame of %v, folded %v; want the outer screen's, closed", size, folds)
	}
	inner := testJPEG(t, 1004, 1427, color.RGBA{250, 250, 250, 255})
	f.add(inner)
	if size, _ := shown(); size != image.Pt(540, 1212) {
		t.Errorf("a frame the stream sent just after the step shows: %v", size)
	}
	// The stream's lag over.
	f.mu.Lock()
	f.resumed = time.Now().Add(-2 * time.Hour)
	f.mu.Unlock()
	f.add(outer)
	if size, _ := shown(); size != image.Pt(540, 1212) {
		t.Errorf("after the step, the picture shows a frame of %v before the inner screen's", size)
	}
	select {
	case <-done:
		t.Error("the step ended before the picture had the screen that shows")
	default:
	}
	f.add(inner)
	if size, folds := shown(); size != image.Pt(1004, 1427) || len(folds) != 1 || folds[0] != "open" {
		t.Errorf("after the step, the picture shows a frame of %v, folded %v; want the inner screen's, open", size, folds)
	}
	// What the phone said of its outer screen is not said of the inner one's frames: until it
	// says how large the inner screen is, and how round its corners, they say neither.
	if about := rs.about(sc, ""); about.Sizes != nil || about.Corners != nil {
		t.Errorf("the inner screen's frame says the screen is %v, its corners %v: the outer screen's", about.Sizes, about.Corners)
	}
	close(gate)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if about := rs.about(sc, ""); len(about.Corners) == 1 {
			break
		}
	}
	if about := rs.about(sc, ""); len(about.Sizes) != 1 || about.Sizes[0] != innerSize || len(about.Corners) != 1 || about.Corners[0] != innerCorners {
		t.Errorf("open, the picture says the screen is %v, its corners %v; want the inner screen's", about.Sizes, about.Corners)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Error("the step did not end once the picture had the screen that shows")
	}
}
