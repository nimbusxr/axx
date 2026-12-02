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
	"testing"
	"time"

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
