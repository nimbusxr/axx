package webcore

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mxschmitt/playwright-go"
	xdraw "golang.org/x/image/draw"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// A scenario's video is the tab its steps act on, as it ran, the pointer
// drawn where a step acted, with the scenario's steps beside it (package
// recording): one MP4 file a scenario, and the run's, run.mp4.
//
// The tabs' pictures are Playwright's screencast of each: frames of the
// page as the browser paints it, in every engine, which a browser the axx
// host started sends the run as any other. Nothing is added to the page:
// the pointer is drawn on the video's frames, where the step's element is.

// The video's picture of the tab: every frame has this size, whatever the
// tabs' own, each drawn as large as fits.
const (
	videoWidth  = 1280
	videoHeight = 720
)

// videoRate is how often a tab sends a frame, at most: the video's own
// rate. A tab that sent faster would fill the trace it shares its
// screencast with.
const videoRate = time.Second / recording.FrameRate

// pressLength is how long the mark of a press shows where the pointer is.
const pressLength = 600 * time.Millisecond

var videoBackdrop = color.RGBA{14, 16, 20, 255}

// webVideo is a scenario's video: its tabs' frames, and which app's tab
// shows.
type webVideo struct {
	recorder *recording.Recorder
	// shown is the session whose current tab the video shows: the one the
	// scenario acted on last.
	shown atomic.Pointer[session]

	mu    sync.Mutex
	feeds map[playwright.Page]*tabFeed
	// drawn is the picture last made of a tab's frame, and of which, over
	// which finer one.
	drawn      *image.RGBA
	drawnOf    *tabFeed
	drawnSeq   int
	drawnSharp *sharpPicture
	area       image.Rectangle // where the frame is in the picture
	scale      float64         // how many of the picture's pixels one of the page's is, where it is finer
	// fine is whether what watches the scenario wants the tab's every pixel
	// (a demo): its picture is then the tab's frame as it is, as large as the
	// page is, or finer where the tab stands still (refine), and no video of
	// the scenario's own is made of it.
	fine bool
	// refines is whether its tabs' finer pictures are taken (refine).
	refines bool
}

// fineWidth and fineHeight are the most a tab's frame is, when it is wanted
// as fine as it is: a page twice 1280 by 720.
const (
	fineWidth  = 2560
	fineHeight = 1440
)

// tabFeed is a tab's frames as its screencast sends them: the latest, and
// where the pointer was put on it.
type tabFeed struct {
	// coming is closed once the browser was asked for the tab's frames.
	coming  chan struct{}
	mu      sync.Mutex
	jpeg    []byte
	seq     int
	arrived time.Time
	// viewport is the tab's size in the page's own pixels, as of the frame.
	viewport image.Point
	// pointer is where a step last acted, in the page's pixels; pressed,
	// when it pressed there.
	pointer *image.Point
	pressed time.Time
	// presses is how many times it pressed.
	presses int
	// sharp is the tab's finer picture, taken when it last stood still
	// (refine); taking, whether one is being taken; and photo, how large the
	// frames are that the browser sends of the page as it takes one.
	sharp  *sharpPicture
	taking bool
	photo  image.Point
	// title and address are the page's, as last asked (learn); asked is
	// when, and asking whether an answer is on its way.
	title, address string
	asked          time.Time
	asking         bool
}

// learn asks the tab for its page's title and address. It is its own
// goroutine's: the title is the browser's to give.
func (f *tabFeed) learn(p playwright.Page) {
	f.mu.Lock()
	if f.asking {
		f.mu.Unlock()
		return
	}
	f.asking, f.asked = true, time.Now()
	f.mu.Unlock()
	title, err := p.Title()
	address := recording.AddressOf(p.URL())
	f.mu.Lock()
	f.asking = false
	if err == nil {
		f.title, f.address = title, address
	}
	f.mu.Unlock()
}

// newVideo starts the scenario's video, of the session's tabs first.
// The video itself is recorded when the settings keep one (record); what
// watches the scenario's screens (a demo) is shown the same picture.
func newVideo(sc *core.Scenario, record bool) *webVideo {
	v := &webVideo{feeds: map[playwright.Page]*tabFeed{}, fine: !record && recording.Fine(sc)}
	if record {
		v.recorder = recording.Record(sc, v.look, video.StreamQuality)
	}
	// What watches is shown the tab without the pointer, and told where it
	// is: it draws the pointer itself.
	recording.ScreenOf(sc, "browser", v.bare, v.about)
	// A browser in a window of the screen is a person's to look at, and a
	// finer picture would show in it.
	if st, err := settingsFor(sc.Suite()); v.fine && err == nil && !st.watch && !st.pause && !sc.Suite().Pausing() {
		v.refines = true
		recording.Refinable(sc, "browser", v.refine)
	}
	return v
}

// about is what the tab the scenario acts on says of itself: its page's
// title and address, and where the page is in the video's picture. The
// title is asked again when a second has passed: a page changes it without
// going anywhere.
func (v *webVideo) about() recording.About {
	s := v.shown.Load()
	if s == nil {
		return recording.About{}
	}
	p, err := s.page()
	if err != nil {
		return recording.About{}
	}
	v.mu.Lock()
	f, area, scale := v.feeds[p], v.area, v.scale
	v.mu.Unlock()
	if f == nil {
		return recording.About{}
	}
	f.mu.Lock()
	out := recording.About{Title: f.title, Address: f.address, Presses: f.presses, Scale: scale}
	if f.pointer != nil && f.viewport.X > 0 && f.viewport.Y > 0 && !area.Empty() {
		at := placed(*f.pointer, area, f.viewport)
		out.Pointer = &at
	}
	stale := !f.asking && time.Since(f.asked) > time.Second
	f.mu.Unlock()
	if stale {
		go f.learn(p)
	}
	if !area.Empty() {
		out.Screens = []image.Rectangle{area}
	}
	return out
}

// watch has a session's tab send its frames. A tab that cannot (a browser
// that closed) shows nothing: the video goes on with the others.
func (v *webVideo) watch(s *session, p playwright.Page) {
	v.mu.Lock()
	if f := v.feeds[p]; f != nil {
		v.mu.Unlock()
		// Its frames were asked for already, or are being: a session's first
		// tab comes as a page of its own too. Whoever takes the tab's frames
		// next (a trace, which asks for small ones) comes after.
		<-f.coming
		return
	}
	f := &tabFeed{coming: make(chan struct{})}
	defer close(f.coming)
	v.feeds[p] = f
	v.mu.Unlock()
	if v.refines && chromiumFamily(s.app.Engine) {
		// Before the first frame: Chromium's first ones are otherwise of its
		// window, which is a little lower than the page.
		_, _, _ = s.photographer(p)
	}
	cast, err := p.Screencast()
	if err != nil {
		return
	}
	size := &playwright.Size{Width: videoWidth, Height: videoHeight}
	if v.fine {
		size = &playwright.Size{Width: fineWidth, Height: fineHeight}
	}
	_ = cast.Start(playwright.ScreencastStartOptions{Size: size, OnFrame: f.frame})
}

// frame takes a frame of the tab. The browser sends the next once this
// one is acknowledged, which is when frame returns: no sooner than the
// video's rate.
func (f *tabFeed) frame(fr playwright.OnFrame) {
	now := time.Now()
	f.mu.Lock()
	viewport := image.Pt(fr.ViewportWidth, fr.ViewportHeight)
	if f.ofPhoto(fr.Data, viewport) {
		f.mu.Unlock()
		return // the page as it is drawn for its finer picture
	}
	since := now.Sub(f.arrived)
	f.jpeg, f.seq, f.arrived = fr.Data, f.seq+1, now
	if viewport.X > 0 && viewport.Y > 0 && !f.photoSized(viewport) {
		f.viewport = viewport
	}
	f.mu.Unlock()
	if since < videoRate {
		time.Sleep(videoRate - since)
	}
}

// ofPhoto reports whether a frame is of the page as the browser draws it for
// its finer picture, not of the tab: it is larger than the page. What the
// browser says of a frame's size can be of the moment before it or after it,
// so the frame's own size decides. The caller holds mu.
func (f *tabFeed) ofPhoto(data []byte, viewport image.Point) bool {
	if f.photo.Eq(image.Point{}) {
		return false
	}
	page := viewport
	if f.photoSized(viewport) {
		page = f.viewport
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(data))
	return err == nil && c.Width > page.X+2
}

// photoSized reports whether a size is the page's as it is drawn for its
// finer picture. The caller holds mu.
func (f *tabFeed) photoSized(size image.Point) bool {
	d := size.Sub(f.photo)
	return !f.photo.Eq(image.Point{}) && !size.Eq(f.viewport) && max(d.X, -d.X, d.Y, -d.Y) <= 2
}

// pointAt puts the pointer on the tab, at a point of the page, pressing
// there or not.
func (v *webVideo) pointAt(p playwright.Page, at image.Point, press bool) {
	v.mu.Lock()
	f := v.feeds[p]
	v.mu.Unlock()
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pointer = &at
	if press {
		f.pressed = time.Now()
		f.presses++
	}
}

// placed is a point of the page where it is in the video's picture, whose
// area the page has.
func placed(pt image.Point, area image.Rectangle, viewport image.Point) image.Point {
	return image.Pt(
		area.Min.X+int(math.Round(float64(pt.X)*float64(area.Dx())/float64(viewport.X))),
		area.Min.Y+int(math.Round(float64(pt.Y)*float64(area.Dy())/float64(viewport.Y))))
}

// look is the tab the scenario acts on, as it is now, with the pointer
// where a step last acted: nil before it sent a frame (the video's last
// picture shows on).
func (v *webVideo) look() *image.RGBA { return v.picture(true) }

// bare is the same without the pointer, for what draws it itself (about
// says where it is).
func (v *webVideo) bare() *image.RGBA { return v.picture(false) }

func (v *webVideo) picture(pointed bool) *image.RGBA {
	s := v.shown.Load()
	if s == nil {
		return nil
	}
	p, err := s.page()
	if err != nil {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	f := v.feeds[p]
	if f == nil {
		return nil
	}
	f.mu.Lock()
	data, seq, viewport, sharp := f.jpeg, f.seq, f.viewport, f.sharp
	pointer, pressed := f.pointer, f.pressed
	f.mu.Unlock()
	if data == nil {
		return nil
	}
	if v.drawn == nil || v.drawnOf != f || v.drawnSeq != seq || v.drawnSharp != sharp {
		frame, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		if v.fine {
			v.drawn, v.scale = whole(frame, sharp)
			v.area = v.drawn.Bounds()
		} else {
			v.drawn, v.area = fitted(frame)
		}
		v.drawnOf, v.drawnSeq, v.drawnSharp = f, seq, sharp
	}
	if !pointed || pointer == nil || viewport.X == 0 || viewport.Y == 0 {
		return v.drawn
	}
	// The pointer, on a copy: the picture of the frame is kept for the next
	// look at the same frame.
	out := image.NewRGBA(v.drawn.Bounds())
	copy(out.Pix, v.drawn.Pix)
	at := placed(*pointer, v.area, viewport)
	// As large on a larger picture.
	k := float64(v.area.Dx()) / float64(viewport.X)
	if !v.fine {
		k = 1
	}
	if since := time.Since(pressed); since < pressLength {
		video.DrawTouch(out, at, at, 14*k, float64(since)/float64(pressLength))
	}
	video.DrawPointer(out, at, 1.4*k)
	return out
}

// whole is a tab's frame as it is, which what shows it frames itself: drawn
// over the tab's finer picture where it has one of much the same, and then
// how many of the picture's pixels one of the page's is.
func whole(frame image.Image, sharp *sharpPicture) (*image.RGBA, float64) {
	if now, ok := frame.(*image.YCbCr); ok && sharp != nil {
		if parts, much := sharp.changed(now); much {
			return sharp.with(now, parts), sharp.scale
		}
	}
	b := frame.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	xdraw.Draw(out, out.Bounds(), frame, b.Min, xdraw.Src)
	return out, 0
}

// fitted is a frame as the video shows it: as large as fits its picture,
// in the middle of it, and where it is there.
func fitted(frame image.Image) (*image.RGBA, image.Rectangle) {
	out := image.NewRGBA(image.Rect(0, 0, videoWidth, videoHeight))
	xdraw.Draw(out, out.Bounds(), image.NewUniform(videoBackdrop), image.Point{}, xdraw.Src)
	b := frame.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return out, out.Bounds()
	}
	scale := math.Min(float64(videoWidth)/float64(b.Dx()), float64(videoHeight)/float64(b.Dy()))
	w, h := int(math.Round(float64(b.Dx())*scale)), int(math.Round(float64(b.Dy())*scale))
	area := image.Rect((videoWidth-w)/2, (videoHeight-h)/2, (videoWidth-w)/2+w, (videoHeight-h)/2+h)
	if w == b.Dx() && h == b.Dy() {
		xdraw.Draw(out, area, frame, b.Min, xdraw.Src)
	} else {
		xdraw.CatmullRom.Scale(out, area, frame, b, xdraw.Src, nil)
	}
	return out, area
}

// keep ends the video, and keeps it when the settings say.
func (v *webVideo) keep(sc *core.Scenario, policy string, failed bool) {
	if v.recorder != nil {
		recording.Keep(sc, "web", v.recorder, policy, failed)
	}
}

// pointAt puts the video's pointer on the element a step acts on, in the
// middle of it, when the scenario keeps a video. An element that cannot be
// measured (gone, or in a tab that closed) moves no pointer: the step goes
// on to act, and says what it could not.
func (s *session) pointAt(l playwright.Locator, verb string) {
	if s.video == nil {
		return
	}
	p, err := s.page()
	if err != nil {
		return
	}
	wait := playwright.Float(1000)
	if err := l.ScrollIntoViewIfNeeded(playwright.LocatorScrollIntoViewIfNeededOptions{Timeout: wait}); err != nil {
		return
	}
	box, err := l.BoundingBox(playwright.LocatorBoundingBoxOptions{Timeout: wait})
	if err != nil || box == nil {
		return
	}
	at := image.Pt(int(math.Round(box.X+box.Width/2)), int(math.Round(box.Y+box.Height/2)))
	s.video.pointAt(p, at, !strings.HasPrefix(verb, "move the pointer"))
}
