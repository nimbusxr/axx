package webcore

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// sharpOf is a finer picture, all of one colour, of a frame.
func sharpOf(t *testing.T, fr playwright.OnFrame, c color.Color, scale int) *sharpPicture {
	t.Helper()
	frame, err := frameIn(fr.Data)
	if err != nil {
		t.Fatal(err)
	}
	b := frame.Bounds()
	img := image.NewRGBA(image.Rect(0, 0, b.Dx()*scale, b.Dy()*scale))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return &sharpPicture{img: img, jpeg: fr.Data, frame: frame, scale: float64(scale)}
}

func TestAFinerPictureHasUpToThreePixelsForEachOfThePages(t *testing.T) {
	for _, c := range []struct {
		page image.Point
		want float64
	}{
		{image.Pt(1280, 720), 3},
		{image.Pt(660, 560), 3},
		{image.Pt(390, 844), 3},
		{image.Pt(1920, 1080), 2},
		{image.Pt(3840, 2160), 1},
		// By its shorter side: a square page's finer picture is no larger than 2160 by 2160.
		{image.Pt(1080, 1080), 2},
	} {
		if got := sharpness(c.page); got != c.want {
			t.Errorf("%v: %v pixels for each of the page's, want %v", c.page, got, c.want)
		}
	}
}

// What moves on a page that stands still otherwise (a text cursor, a bar that
// grows) is drawn over its finer picture, and the rest of it stays fine.
func TestAFinerPictureStaysUnderWhatMoves(t *testing.T) {
	page := image.Pt(160, 96)
	still := frameOf(t, page.X, page.Y, color.White, page)
	sharp := sharpOf(t, still, green, 3)

	if img, scale := whole(sharp.frame, sharp); scale != 3 || img != sharp.img {
		t.Errorf("a page that did not change shows at a scale of %v, want its finer picture as it is", scale)
	}

	moved := image.NewRGBA(image.Rectangle{Max: page})
	draw.Draw(moved, moved.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(moved, image.Rect(36, 36, 38, 44), image.NewUniform(rust), image.Point{}, draw.Src)
	now, err := frameIn(jpegOf(t, moved))
	if err != nil {
		t.Fatal(err)
	}
	img, scale := whole(now, sharp)
	if scale != 3 || img.Bounds().Size() != page.Mul(3) {
		t.Fatalf("a page a cursor blinks on shows as %v at a scale of %v, want %v at 3", img.Bounds().Size(), scale, page.Mul(3))
	}
	// The cursor's own square of the page, 32 to 48, is the frame's; the ones beside it are not.
	if !near(img.At(37*3+1, 40*3), rust, 60) {
		t.Errorf("the cursor shows as %v, want the frame's %v", img.At(37*3+1, 40*3), rust)
	}
	for _, p := range []image.Point{{31, 40}, {48, 40}, {37, 31}, {37, 48}, {5, 5}, {155, 90}} {
		if got := img.At(p.X*3+1, p.Y*3+1); !near(got, green, 0) {
			t.Errorf("the page at %v shows as %v, want the finer picture's %v", p, got, green)
		}
	}
	if !near(sharp.img.At(37*3+1, 40*3), green, 0) {
		t.Error("the finer picture itself was drawn on")
	}
}

// A page that is another one, or mostly, shows as its frame has it.
func TestAFinerPictureGoesWithItsPage(t *testing.T) {
	page := image.Pt(160, 96)
	sharp := sharpOf(t, frameOf(t, page.X, page.Y, color.White, page), green, 3)
	half := image.NewRGBA(image.Rectangle{Max: page})
	draw.Draw(half, half.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(half, image.Rect(0, 0, 80, 96), image.NewUniform(rust), image.Point{}, draw.Src)
	for name, data := range map[string][]byte{
		"half of it another":   jpegOf(t, half),
		"a page of a new size": frameOf(t, 144, 96, color.White, page).Data,
	} {
		now, err := frameIn(data)
		if err != nil {
			t.Fatal(err)
		}
		if img, scale := whole(now, sharp); scale != 0 || img.Bounds().Size() != now.Bounds().Size() {
			t.Errorf("%s: %v at a scale of %v, want the frame as it is", name, img.Bounds().Size(), scale)
		}
	}
}

// While the browser takes a finer picture, its frames are of the page as it is
// drawn for that, larger: they are not the tab's, whichever size the browser
// says the tab has as it sends them.
func TestAVideoLeavesOutThePageAsItIsDrawnForItsFinerPicture(t *testing.T) {
	v, sessions, feeds := videoOf("portal")
	v.fine = true
	v.shown.Store(sessions["portal"])
	f, page, photo := feeds["portal"], image.Pt(1280, 720), image.Pt(3840, 2160)
	f.frame(frameOf(t, 1280, 720, green, page))
	f.photo = photo
	for _, viewport := range []image.Point{photo, page} {
		f.frame(frameOf(t, 2560, 1440, rust, viewport))
	}
	if got := v.look(); got == nil || got.Bounds().Size() != page || !near(got.At(640, 360), green, 6) {
		t.Fatal("the video shows the page as it was drawn for its finer picture")
	}
	// The page's own next frame can come with the other size too.
	f.frame(frameOf(t, 1280, 720, rust, photo))
	if got := v.look(); got.Bounds().Size() != page || !near(got.At(640, 360), rust, 6) {
		t.Error("the video lacks the page's own frame")
	}
	if f.viewport != page {
		t.Errorf("the tab is %v, want %v", f.viewport, page)
	}
	// So can one of a tab whose frames a trace has small.
	f.frame(frameOf(t, 800, 450, green, page))
	if got := v.look(); !near(got.At(400, 225), green, 6) {
		t.Error("the video lacks a small frame of the page")
	}
}

// A picture taken through a session that lays the page out otherwise than
// Playwright does would tell the page that its window changed.
func TestAFinerPictureIsOfThePageAsItIsLaidOut(t *testing.T) {
	size := func(w, h int) *playwright.Size { return &playwright.Size{Width: w, Height: h} }
	for name, c := range map[string]struct {
		opts   playwright.BrowserNewContextOptions
		tab    *playwright.Size
		screen *playwright.Size
		ratio  float64
		mobile bool
		angle  int
		kind   string
	}{
		"a desktop's":            {tab: size(1280, 720), screen: size(1280, 720), ratio: 1, kind: "landscapePrimary"},
		"a fine desktop's":       {opts: playwright.BrowserNewContextOptions{Viewport: size(1280, 720), Screen: size(1792, 1120), DeviceScaleFactor: playwright.Float(2)}, tab: size(1280, 720), screen: size(1792, 1120), ratio: 2, kind: "landscapePrimary"},
		"a window it opened":     {opts: playwright.BrowserNewContextOptions{Viewport: size(1280, 720), Screen: size(1792, 1120)}, tab: size(420, 300), screen: size(420, 300), ratio: 1, kind: "landscapePrimary"},
		"a phone's":              {opts: playwright.BrowserNewContextOptions{Viewport: size(390, 664), Screen: size(390, 844), DeviceScaleFactor: playwright.Float(3), IsMobile: playwright.Bool(true)}, tab: size(390, 664), screen: size(390, 844), ratio: 3, mobile: true, kind: "portraitPrimary"},
		"a phone's, on its side": {opts: playwright.BrowserNewContextOptions{Viewport: size(750, 342), Screen: size(844, 390), DeviceScaleFactor: playwright.Float(3), IsMobile: playwright.Bool(true)}, tab: size(750, 342), screen: size(844, 390), ratio: 3, mobile: true, angle: 90, kind: "landscapePrimary"},
	} {
		got := (&session{opts: c.opts}).metrics(*c.tab)
		o := got["screenOrientation"].(map[string]any)
		if got["width"] != c.tab.Width || got["height"] != c.tab.Height || got["screenWidth"] != c.screen.Width || got["screenHeight"] != c.screen.Height ||
			got["deviceScaleFactor"] != c.ratio || got["mobile"] != c.mobile || o["angle"] != c.angle || o["type"] != c.kind {
			t.Errorf("%s: %v", name, got)
		}
	}
}
