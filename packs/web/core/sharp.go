package webcore

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"time"

	"github.com/mxschmitt/playwright-go"
	xdraw "golang.org/x/image/draw"
)

// A tab's frames have a pixel for each of the page's own, whatever scale the
// page is drawn at: a browser's screencast is no finer. What watches a
// scenario for a demo shows the page a few times larger than that. So the tab
// is also photographed, finer, once a step has left it standing still
// (refine), and what the frames after it say has changed is drawn over that
// picture (sharpPicture): what stands still stays sharp, and what moves is as
// the frames have it, until it stands still too.
//
// The picture is one command to Chromium, which draws the page finer for it
// and puts it back. Nothing of that reaches the page: its size, its pixel
// ratio and its layout stay as they are, and it gets no event. It is taken
// between steps only, never while one acts. A page kept finer while steps act
// misses their clicks where it holds another site's frame, and a browser
// started at a finer scale lays text out a little otherwise, which a step
// that compares a screenshot sees.
//
// A page that holds a frame another process draws (another site's, a
// sandboxed one) is not photographed at all (drawnAlone), and shows as its
// frames have it: now and then, on a busy machine, the next click in such a
// frame never reached it.

// sharpest is how many pixels a tab's finer picture has for each of the
// page's, at the most: about two are what a page takes in a 4K video as it
// stands, and the rest is for a camera that goes nearer.
const sharpest = 3

// sharpLong and sharpShort are the most a finer picture is, the longer side
// and the shorter: a 4K video's.
const (
	sharpLong  = 3840
	sharpShort = 2160
)

// sharpWait is how long a finer picture is waited for: a page that is busy
// gives none, and the run goes on with its frames.
const sharpWait = 2 * time.Second

// sharpness is how many pixels a page's finer picture has for each of the
// page's.
func sharpness(page image.Point) float64 {
	return min(sharpest, sharpLong/float64(max(page.X, page.Y)), sharpShort/float64(min(page.X, page.Y)))
}

// sharpPicture is a tab's finer picture, and the frame it is a picture of.
type sharpPicture struct {
	img *image.RGBA
	// frame is the tab's frame when the picture was taken, as it came and as
	// it is.
	jpeg  []byte
	frame *image.YCbCr
	// scale is how many of the picture's pixels a pixel of the page is.
	scale float64
}

// frameBlock is the side of the squares two frames are compared by: a JPEG's
// own, each of which is the same in two frames where the page is.
const frameBlock = 16

// frameNoise is how far apart two frames' pixels are, at the most, where the
// page is the same in both: drawn anew, a letter's edge can be a shade off.
const frameNoise = 10

// changed are the parts of a frame that are not as they were when the finer
// picture was taken, in the frame's pixels. It reports false for a frame that
// is mostly another one, or of another size: there is little to keep then.
func (s *sharpPicture) changed(frame *image.YCbCr) ([]image.Rectangle, bool) {
	b := frame.Bounds()
	if b != s.frame.Bounds() || frame.SubsampleRatio != s.frame.SubsampleRatio {
		return nil, false
	}
	var parts []image.Rectangle
	blocks, all := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += frameBlock {
		run := image.Rectangle{}
		for x := b.Min.X; x < b.Max.X; x += frameBlock {
			at := image.Rect(x, y, x+frameBlock, y+frameBlock).Intersect(b)
			all++
			if alike(s.frame, frame, at) {
				continue
			}
			blocks++
			if run.Max.X == at.Min.X && !run.Empty() {
				run.Max.X = at.Max.X
				parts[len(parts)-1] = run
				continue
			}
			run = at
			parts = append(parts, run)
		}
	}
	return parts, blocks*3 <= all
}

// alike reports whether two frames are the same in a part of them, but for
// frameNoise.
func alike(a, b *image.YCbCr, at image.Rectangle) bool {
	near := func(p, q []uint8) bool {
		for i, v := range p {
			if d := int(v) - int(q[i]); d > frameNoise || d < -frameNoise {
				return false
			}
		}
		return true
	}
	for y := at.Min.Y; y < at.Max.Y; y++ {
		i, j, n := a.YOffset(at.Min.X, y), b.YOffset(at.Min.X, y), at.Dx()
		if !near(a.Y[i:i+n], b.Y[j:j+n]) {
			return false
		}
		i, j = a.COffset(at.Min.X, y), b.COffset(at.Min.X, y)
		n = a.COffset(at.Max.X-1, y) - i + 1
		if !near(a.Cb[i:i+n], b.Cb[j:j+n]) || !near(a.Cr[i:i+n], b.Cr[j:j+n]) {
			return false
		}
	}
	return true
}

// with is the finer picture as of a later frame: the parts that changed are
// the frame's, drawn over it.
func (s *sharpPicture) with(frame *image.YCbCr, parts []image.Rectangle) *image.RGBA {
	if len(parts) == 0 {
		return s.img
	}
	out := image.NewRGBA(s.img.Bounds())
	copy(out.Pix, s.img.Pix)
	k := float64(out.Bounds().Dx()) / float64(frame.Bounds().Dx())
	at := func(p image.Point) image.Point {
		return image.Pt(int(math.Round(float64(p.X)*k)), int(math.Round(float64(p.Y)*k)))
	}
	for _, r := range parts {
		xdraw.CatmullRom.Scale(out, image.Rectangle{Min: at(r.Min), Max: at(r.Max)}, frame, r, xdraw.Src, nil)
	}
	return out
}

// refine takes a finer picture of the tab the video shows, and reports
// whether the video's picture is finer for it: not in a browser that gives
// none (Firefox and WebKit), nor while a dialog holds the page, nor where the
// tab is as it was when its last one was taken, nor of a page that is not
// drawnAlone.
func (v *webVideo) refine() bool {
	s := v.shown.Load()
	if s == nil || !chromiumFamily(s.app.Engine) || s.openDialog() != nil {
		return false
	}
	p, err := s.page()
	if err != nil {
		return false
	}
	v.mu.Lock()
	f := v.feeds[p]
	v.mu.Unlock()
	if f == nil {
		return false
	}
	f.mu.Lock()
	data, last, taking := f.jpeg, f.sharp, f.taking
	if data == nil || taking || last != nil && bytes.Equal(last.jpeg, data) {
		f.mu.Unlock()
		return false
	}
	f.taking = true
	f.mu.Unlock()
	frame, err := frameIn(data)
	if err != nil {
		f.took(nil)
		return false
	}
	done := make(chan bool, 1)
	go func() {
		img, scale, err := s.photograph(p, f)
		if err != nil {
			f.took(nil)
			done <- false
			return
		}
		f.took(&sharpPicture{img: img, jpeg: data, frame: frame, scale: scale})
		done <- true
	}()
	select {
	case ok := <-done:
		return ok
	case <-time.After(sharpWait):
		return false
	}
}

// took ends a finer picture's taking, with the picture, or nil where there is
// none: the last one stays then.
func (f *tabFeed) took(s *sharpPicture) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.taking = false
	if s != nil {
		f.sharp = s
	}
}

// frameIn is a tab's frame.
func frameIn(data []byte) (*image.YCbCr, error) {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	frame, ok := img.(*image.YCbCr)
	if !ok {
		return nil, fmt.Errorf("a frame of %T", img)
	}
	return frame, nil
}

// photographer is a tab's DevTools session for its finer pictures, which sees
// the page at size.
type photographer struct {
	cdp  playwright.CDPSession
	size playwright.Size
}

// drawnAlone reports whether one process draws all of a tab's page: what the
// browser says of the page's own frames leaves out those that another draws.
func drawnAlone(cdp playwright.CDPSession, p playwright.Page) (bool, error) {
	said, err := cdp.Send("Page.getFrameTree", nil)
	if err != nil {
		return false, err
	}
	var count func(tree any) int
	count = func(tree any) int {
		of, _ := tree.(map[string]any)
		within, _ := of["childFrames"].([]any)
		n := 1
		for _, f := range within {
			n += count(f)
		}
		return n
	}
	tree, _ := said.(map[string]any)
	return count(tree["frameTree"]) >= len(p.Frames()), nil
}

// photograph takes a tab's finer picture, of what of the page its window
// shows.
func (s *session) photograph(p playwright.Page, f *tabFeed) (*image.RGBA, float64, error) {
	cdp, size, err := s.photographer(p)
	if err != nil {
		return nil, 0, err
	}
	if alone, err := drawnAlone(cdp, p); err != nil {
		return nil, 0, err
	} else if !alone {
		return nil, 0, errors.New("another process draws a part of the page")
	}
	said, err := cdp.Send("Page.getLayoutMetrics", nil)
	if err != nil {
		return nil, 0, err
	}
	// Where the window is on the page, which a scroll moves and a phone's
	// page may be zoomed in.
	window, _ := said.(map[string]any)["cssVisualViewport"].(map[string]any)
	num := func(name string) float64 {
		switch n := window[name].(type) {
		case float64:
			return n
		case int:
			return float64(n)
		}
		return 0
	}
	if num("clientWidth") <= 0 || num("clientHeight") <= 0 || num("scale") <= 0 {
		return nil, 0, errors.New("the browser did not say where the tab's window is on its page")
	}
	k := sharpness(image.Pt(size.Width, size.Height))
	// The screencast sends the page as it is drawn for the picture too: those
	// frames are none of the tab's (frame).
	f.mu.Lock()
	f.photo = image.Pt(int(math.Round(float64(size.Width)*k)), int(math.Round(float64(size.Height)*k)))
	f.mu.Unlock()
	said, err = cdp.Send("Page.captureScreenshot", map[string]any{
		"format": "jpeg", "quality": 95,
		"clip": map[string]any{
			"x": num("pageX"), "y": num("pageY"), "width": num("clientWidth"), "height": num("clientHeight"),
			// The browser counts from the pixels the page has already.
			"scale": k / s.pixelRatio() * num("scale"),
		},
	})
	if err != nil {
		return nil, 0, err
	}
	data, _ := said.(map[string]any)["data"].(string)
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, 0, err
	}
	shot, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, err
	}
	b := shot.Bounds()
	img := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(img, img.Bounds(), shot, b.Min, xdraw.Src)
	return img, k, nil
}

// photographer is the DevTools session a tab's finer pictures are taken
// through, and the tab's size. The session sees the page as Playwright's own
// lays it out: a picture taken through one that does not lays the page out
// anew, and the page gets a resize event for it.
func (s *session) photographer(p playwright.Page) (playwright.CDPSession, playwright.Size, error) {
	s.photoMu.Lock()
	defer s.photoMu.Unlock()
	ph := s.photographers[p]
	opened := ph == nil
	if opened {
		cdp, err := s.ctx.NewCDPSession(p)
		if err != nil {
			return nil, playwright.Size{}, err
		}
		ph = &photographer{cdp: cdp}
	}
	size := p.ViewportSize()
	if size == nil || size.Width <= 0 || size.Height <= 0 {
		return nil, playwright.Size{}, errors.New("the tab has no size of its own")
	}
	if ph.size != *size {
		if _, err := ph.cdp.Send("Emulation.setDeviceMetricsOverride", s.metrics(*size)); err != nil {
			return nil, playwright.Size{}, err
		}
		ph.size = *size
	}
	if opened {
		if s.photographers == nil {
			s.photographers = map[playwright.Page]*photographer{}
		}
		s.photographers[p] = ph
		// The page's media are those of the last session opened on it.
		if err := s.present(p); err != nil {
			return nil, playwright.Size{}, err
		}
	}
	return ph.cdp, ph.size, nil
}

// pixelRatio is how many pixels each of the page's is drawn with, as the
// app's device says.
func (s *session) pixelRatio() float64 {
	if r := s.opts.DeviceScaleFactor; r != nil && *r > 0 {
		return *r
	}
	return 1
}

// metrics are a tab's, as Playwright gives them to Chromium: the app's
// device, and the tab's own size.
func (s *session) metrics(size playwright.Size) map[string]any {
	screen := size
	if own := s.opts.Screen; own != nil && s.opts.Viewport != nil && *s.opts.Viewport == size {
		screen = *own
	}
	mobile := s.opts.IsMobile != nil && *s.opts.IsMobile
	angle, kind := 0, "landscapePrimary"
	switch {
	case mobile && screen.Width > screen.Height:
		angle = 90
	case mobile:
		kind = "portraitPrimary"
	}
	return map[string]any{
		"width": size.Width, "height": size.Height, "screenWidth": screen.Width, "screenHeight": screen.Height,
		"deviceScaleFactor": s.pixelRatio(), "mobile": mobile,
		"screenOrientation": map[string]any{"angle": angle, "type": kind},
	}
}
