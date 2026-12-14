package mobilecore

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/recording"
	"github.com/nimbusxr/axx/packs/internal/video"
	"github.com/nimbusxr/axx/packs/mobile/internal/appium"
)

// A scenario's apps can be kept as the desktop and web packs keep theirs
// (packs.mobile-core.traces and .videos): a trace, one HTML page with each
// app's screen after each step, and its controls where the scenario failed;
// a video, the scenario's phones as they ran, each touch drawn where it was,
// with its steps beside them. Package recording keeps them, as it keeps the
// desktop packs'. The screens come from Appium's streams of them (MJPEG):
// WebDriverAgent's on iOS, the UiAutomator2 server's on Android.

// A device's place in a video: its screen, as big as fits, in the middle.
// Every phone held upright has the same place, so a run's video has its iOS
// and Android scenarios alike. A tablet, and a device on its side, has a
// place of its screen's shape, as long as a phone's is tall (slotOf).
const (
	slotWidth  = 592
	slotHeight = 1280
)

// tabletShape is how wide a screen is for its length, from which it is a
// tablet's: nearer square than any phone's. A demo's stage tells the two
// apart by the same number (deviceOf in packs/demo/stage/footage.js).
const tabletShape = 0.6

// leastHeight is the least a scenario's picture is high: the steps beside it
// in a video are drawn for its height, and are too small to read under it (a
// phone on its side alone is 592 high).
const leastHeight = 800

// slotOf is the place of a device whose screen's picture is w by h: a
// phone's, upright or on its side, or one of a tablet's shape, its sides
// even, as a video's are.
func slotOf(w, h int) image.Point {
	if w <= 0 || h <= 0 {
		return image.Pt(slotWidth, slotHeight)
	}
	short, long := min(w, h), max(w, h)
	across := slotWidth
	if float64(short)/float64(long) >= tabletShape {
		across = (slotHeight*short/long + 1) &^ 1
	}
	if w > h {
		return image.Pt(slotHeight, across)
	}
	return image.Pt(across, slotHeight)
}

// tapLength is how long a tap shows; a finger that moved shows a little
// after it lifts.
const (
	tapLength  = 450 * time.Millisecond
	liftLength = 300 * time.Millisecond
)

var slotColor = color.RGBA{14, 16, 20, 255}

// phones are the mobile apps a scenario registered, in order: its video has
// a place for each, from its start.
type phones struct {
	mu    sync.Mutex
	names []string
}

var scenarioPhones = core.NewStateKey(Name+"/phones", func(*core.Scenario) *phones { return &phones{} }, nil)

func (p *phones) add(name string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, n := range p.names {
		if n == name {
			return
		}
	}
	p.names = append(p.names, name)
}

func (p *phones) list() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.names...)
}

// recordings are what a scenario keeps of its apps as it runs.
type recordings struct {
	mu       sync.Mutex
	feeds    map[string]*feed
	recorder *recording.Recorder
	// kinds are what each app's device is (Kinded), where what watches the
	// scenario's screens was shown them: each kind is a screen of its own.
	// shown are the kinds it was shown.
	kinds map[string]string
	shown map[string]bool
	// fine is whether the phones' picture is as fine as their screens are.
	fine bool
	// slots are the places the scenario's phones have in its picture, each
	// kept from when it is first set: a video has one size (layout).
	slots  map[string]image.Point
	traces map[string][]recording.TraceStep
}

var scenarioRecordings = core.NewStateKey(Name+"/recordings", func(*core.Scenario) *recordings {
	return &recordings{feeds: map[string]*feed{}, traces: map[string][]recording.TraceStep{}, kinds: map[string]string{}, shown: map[string]bool{}}
}, nil)

// startRecording watches the app's screen from its start, when the settings
// keep a trace or a video.
func startRecording(sc *core.Scenario, app string, d Device) {
	cfg, err := settingsFor(sc.Suite())
	// What watches the scenario's screens (a demo) is shown the phones
	// whatever the settings keep.
	watched := recording.Watched(sc)
	// Whether it wants them as fine as they are is asked once, here: what
	// watches asks for the phones' picture while it holds what answering
	// takes.
	fine := recording.Fine(sc)
	if err != nil || cfg.traces == "never" && cfg.videos == "never" && !watched {
		return
	}
	url := d.Stream()
	if url == "" {
		sc.Log("the %s app's device streams no screen: no trace or video shows it", app)
		return
	}
	// What the device is, asked once, for what watches: a phone, a tablet and a
	// folding phone are each a screen of its own there.
	kind := ""
	if watched {
		kind = kindOf(sc.Context(), d)
	}
	f := watch(sc, d, url, watched)
	rs := scenarioRecordings.Of(sc)
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if old := rs.feeds[app]; old != nil {
		old.stop()
	}
	rs.feeds[app] = f
	if cfg.videos != "never" && rs.recorder == nil {
		rs.recorder = recording.Record(sc, func() *image.RGBA { return rs.look(sc) }, video.StreamQuality)
	}
	if watched {
		rs.kinds[app] = kind
	}
	if watched && !rs.shown[kind] {
		rs.shown[kind] = true
		rs.fine = fine
		// What watches is shown the devices of each kind without the touches
		// drawn, and told where the finger is: it draws that itself.
		recording.ScreenOf(sc, kind, func() *image.RGBA { return rs.pictureOf(sc, kind, false) }, func() recording.About { return rs.about(sc, kind) })
	}
}

// actedOn tells what watches the scenario's screens which of them the step
// running acts on: the screen of its app's device's kind.
func actedOn(sc *core.Scenario, app string) {
	rs, ok := scenarioRecordings.Peek(sc)
	if !ok {
		return
	}
	rs.mu.Lock()
	kind := rs.kinds[app]
	rs.mu.Unlock()
	if kind != "" {
		recording.Acted(sc, kind)
	}
}

// named are the names of the scenario's apps whose devices are of kind, in
// the order the scenario registered them; all of them for "". rs.mu is held.
func (rs *recordings) named(names []string, kind string) []string {
	if kind == "" {
		return names
	}
	var out []string
	for _, n := range names {
		if rs.kinds[n] == kind {
			out = append(out, n)
		}
	}
	return out
}

// about is where each of the scenario's devices of kind is in the picture
// pictureOf gives: its screen, within its place. And where the finger is, on
// the device that was touched last, with how many touches there were: a
// finger that moves is where it has got to.
func (rs *recordings) about(sc *core.Scenario, kind string) recording.About {
	all := scenarioPhones.Of(sc).list()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	names := rs.named(all, kind)
	var out recording.About
	var latest time.Time
	var folds []string
	var sizes [][2]float64
	var rounds [][4]float64
	folding, sized, rounded := false, false, false
	now := time.Now()
	places, _ := rs.layout(names)
	for i, n := range names {
		f := rs.feeds[n]
		if f == nil {
			continue
		}
		f.mu.Lock()
		l := f.lookedAt()
		f.mu.Unlock()
		img, fold, size, corners := l.img, l.fold, l.size, l.corners
		if img == nil {
			continue
		}
		place := places[i]
		out.Screens = append(out.Screens, placed(img.Bounds(), place))
		folds, folding = append(folds, fold), folding || fold != ""
		sizes, sized = append(sizes, size), sized || size != [2]float64{}
		rounds, rounded = append(rounds, corners), rounded || corners != [4]float64{}
		at, when, touches := f.finger(place, now)
		out.Presses += touches
		if touches > 0 && when.After(latest) {
			latest, out.Pointer = when, &at
		}
	}
	if folding {
		out.Folds = folds
	}
	if rounded {
		out.Corners = rounds
	}
	if sized {
		out.Sizes = sizes
	}
	return out
}

// layout is where each of the scenario's phones is in its picture, side by
// side in the order the scenario registered them, and how large the picture
// is; rs.mu is held. A phone's place is set from its screen the first time
// one shows, and kept: a video has one size from its first frame. A phone
// with no screen yet has a place like the first that has one (a scenario's
// devices are mostly alike), and a phone's until then. Everything is twice as
// large where what watches the scenario wants its screens as fine as they are
// (a demo), which is as large as a phone's screen is.
func (rs *recordings) layout(names []string) ([]image.Rectangle, image.Point) {
	if rs.slots == nil {
		rs.slots = map[string]image.Point{}
	}
	like, known := image.Pt(slotWidth, slotHeight), false
	for _, n := range names {
		if s, ok := rs.slots[n]; ok {
			like, known = s, true
			break
		}
	}
	for _, n := range names {
		if _, ok := rs.slots[n]; ok {
			continue
		}
		f := rs.feeds[n]
		if f == nil {
			continue
		}
		f.mu.Lock()
		img := f.frame
		f.mu.Unlock()
		if img == nil {
			continue
		}
		rs.slots[n] = slotOf(img.Bounds().Dx(), img.Bounds().Dy())
		if !known {
			like, known = rs.slots[n], true
		}
	}
	k := 1
	if rs.fine {
		k = 2
	}
	places := make([]image.Rectangle, len(names))
	width, height := 0, 0
	for i, n := range names {
		s, ok := rs.slots[n]
		if !ok {
			// Kept once any screen has shown: until then nothing is drawn.
			if s = like; known {
				rs.slots[n] = s
			}
		}
		places[i] = image.Rect(width, 0, width+s.X*k, s.Y*k)
		width += s.X * k
		height = max(height, s.Y*k)
	}
	height = max(height, leastHeight*k)
	for i := range places {
		places[i].Max.Y = height
	}
	return places, image.Pt(width, height)
}

// placed is where a frame is in its place: as large as fits, in its middle.
func placed(fb, place image.Rectangle) image.Rectangle {
	k := min(float64(place.Dx())/float64(fb.Dx()), float64(place.Dy())/float64(fb.Dy()))
	w, h := int(float64(fb.Dx())*k), int(float64(fb.Dy())*k)
	corner := image.Pt(place.Min.X+(place.Dx()-w)/2, place.Min.Y+(place.Dy()-h)/2)
	return image.Rectangle{Min: corner, Max: corner.Add(image.Pt(w, h))}
}

// inWindow places a point of an app's window, in the window's points, in a picture of the whole
// screen drawn at at: the window shows as big as fits the screen, in its middle, as placed places a
// frame. A window that fills the screen fills the picture. iPadOS shows the window of an app that
// does not fill the screen that way, smaller, with bands either side of it (every app but Apple's
// on an iPad mini (A20 Pro), iPadOS 27.2: a window of 768 by 1024 points, at 0.984, on a screen
// of 756 by 1158, with bands of 75 points above and below), so a point of the window is not the
// point of the screen with the same numbers.
func inWindow(window appium.Rect, at image.Rectangle) func(x, y float64) (float64, float64) {
	k := min(float64(at.Dx())/window.Width, float64(at.Dy())/window.Height)
	left := float64(at.Min.X) + (float64(at.Dx())-window.Width*k)/2
	top := float64(at.Min.Y) + (float64(at.Dy())-window.Height*k)/2
	return func(x, y float64) (float64, float64) {
		return left + (x-window.X)*k, top + (y-window.Y)*k
	}
}

// look is the scenario's phones as they are now, each touch drawn where it
// is: each phone in its place, in the order the scenario registered them;
// nil before any shows.
func (rs *recordings) look(sc *core.Scenario) *image.RGBA { return rs.picture(sc, true) }

// picture is look, with the touches drawn or without them.
func (rs *recordings) picture(sc *core.Scenario, touches bool) *image.RGBA {
	return rs.pictureOf(sc, "", touches)
}

// pictureOf is picture of the scenario's devices of kind alone ("" for all).
func (rs *recordings) pictureOf(sc *core.Scenario, kind string, touches bool) *image.RGBA {
	all := scenarioPhones.Of(sc).list()
	rs.mu.Lock()
	names := rs.named(all, kind)
	feeds := make([]*feed, len(names))
	for i, n := range names {
		feeds[i] = rs.feeds[n]
	}
	places, size := rs.layout(names)
	rs.mu.Unlock()
	if len(names) == 0 {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	xdraw.Draw(out, out.Bounds(), image.NewUniform(slotColor), image.Point{}, xdraw.Src)
	now, shown := time.Now(), false
	for i, f := range feeds {
		if f != nil && f.draw(out, places[i], now, touches) {
			shown = true
		}
	}
	if !shown {
		return nil
	}
	return out
}

// traceStepHook adds each running app's screen to its trace, after each
// step: the first frame its stream sends after the step ended.
func traceStepHook(sc *core.Scenario) error {
	cfg, err := settingsFor(sc.Suite())
	if err != nil || cfg.traces == "never" {
		return nil //nolint:nilerr // a setting the scenario fails on elsewhere
	}
	rs, ok := scenarioRecordings.Peek(sc)
	step := sc.Step()
	if !ok || step == nil {
		return nil
	}
	ended := time.Now()
	rs.mu.Lock()
	feeds := make(map[string]*feed, len(rs.feeds))
	for name, f := range rs.feeds {
		feeds[name] = f
	}
	rs.mu.Unlock()
	for name, f := range feeds {
		st := recording.TraceStep{Keyword: step.Keyword, Text: step.Text, Line: step.Line, At: time.Since(sc.Started()), MIME: "image/jpeg", Scale: 1}
		b, w := f.after(ended, time.Second)
		if b == nil {
			b, w = f.shot(sc.Context())
		}
		if b != nil {
			st.Image = b
			if w > traceWidth {
				st.Scale = float64(w) / traceWidth
			}
		}
		rs.mu.Lock()
		rs.traces[name] = append(rs.traces[name], st)
		rs.mu.Unlock()
	}
	return nil
}

// traceWidth is how wide a trace shows a phone's screen, in the page's
// points: about as wide as a phone is.
const traceWidth = 390

// finishRecordings keeps or drops what the scenario recorded of its apps,
// as it ends and before their devices go back.
func finishRecordings(sc *core.Scenario, r *running) {
	rs, ok := scenarioRecordings.Peek(sc)
	if !ok {
		return
	}
	cfg, err := settingsFor(sc.Suite())
	if err != nil {
		return
	}
	failed := sc.Status() == "failed"
	rs.mu.Lock()
	rec := rs.recorder
	rs.recorder = nil
	for name, f := range rs.feeds {
		f.mu.Lock()
		frames, broke := f.frames, f.broke
		f.mu.Unlock()
		if frames == 0 {
			if broke == "" {
				broke = "it sent nothing"
			}
			sc.Log("the %s app's screen stream sent no frames (%s): no picture of it in the trace or the video", name, broke)
		}
	}
	rs.mu.Unlock()
	if rec != nil {
		recording.Keep(sc, "mobile", rec, cfg.videos, failed)
	}
	r.mu.Lock()
	devices := make(map[string]Device, len(r.devices))
	for name, d := range r.devices {
		devices[name] = d
	}
	r.mu.Unlock()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	for _, name := range scenarioPhones.Of(sc).list() {
		steps := rs.traces[name]
		if len(steps) > 0 && recording.Keeps(cfg.traces, failed) {
			var controls string
			if d, ok := devices[name]; ok && failed {
				if s, err := d.Screen(context.WithoutCancel(sc.Context())); err == nil {
					controls = outline(s)
				}
			}
			recording.WriteTrace(sc, "mobile", name, steps, failed, controls)
		}
	}
	for _, f := range rs.feeds {
		f.stop()
	}
	rs.feeds, rs.traces = map[string]*feed{}, map[string][]recording.TraceStep{}
}

// outline is the screen's controls, as a trace shows them where a scenario
// failed: each shown one, inside its parent, with its name and state.
func outline(s *Screen) string {
	var b strings.Builder
	for _, n := range s.Nodes {
		if !n.Displayed {
			continue
		}
		depth := 0
		for p := n.Parent; p != nil; p = p.Parent {
			depth++
		}
		fmt.Fprintf(&b, "%s%s", strings.Repeat("  ", depth), roleName(n))
		if name := n.Name(); name != "" {
			fmt.Fprintf(&b, " name=%q", name)
		}
		if hint := clean(n.Hint); n.Role == RoleField && hint != "" && hint != n.Name() {
			fmt.Fprintf(&b, " hint=%q", hint)
		}
		if n.Role == RoleField && n.Text != "" && n.Text != n.Name() && !n.Password {
			fmt.Fprintf(&b, " value=%q", clean(n.Text))
		}
		if n.ID != "" {
			fmt.Fprintf(&b, " id=%q", n.ID)
		}
		if !n.Enabled {
			b.WriteString(` enabled="false"`)
		}
		if n.Checkable {
			fmt.Fprintf(&b, " checked=%q", strconv.FormatBool(n.Checked))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func roleName(n *Node) string {
	switch n.Role {
	case RoleButton:
		return "button"
	case RoleField:
		return "field"
	case RoleCheckbox:
		return "checkbox"
	case RoleSwitch:
		return "switch"
	case RoleTab:
		return "tab"
	case RoleListItem:
		return "list_item"
	case RoleImage:
		return "image"
	case RoleText:
		return "text"
	}
	if i := strings.LastIndexAny(n.Class, ".:"); i >= 0 {
		return n.Class[i+1:]
	}
	if n.Class != "" {
		return n.Class
	}
	return "element"
}

// feed is a device's screen as its stream sends it: the latest frame, and
// the touches the session made on it.
type feed struct {
	cancel context.CancelFunc
	done   chan struct{}

	mu      sync.Mutex
	frame   image.Image
	jpeg    []byte
	at      time.Time
	window  appium.Rect
	touches []appium.Touch
	// last is the last touch the session made, and touched how many it made.
	last    appium.Touch
	touched int
	// frames is how many frames the stream sent, and broke what went wrong with it last: a
	// stream that sends none leaves no video, and says why.
	frames int
	broke  string
	// shoot takes a screenshot of the device (a PNG), for a step that ends before the stream has
	// sent a frame.
	shoot func(context.Context) ([]byte, error)
	// folds asks the device how it is folded (nil: it does not say), fold is what it said
	// last, and shape the frame's size it was asked for: a folding phone's screen is of
	// another shape once it is opened or shut, and it is asked again then, and each second
	// while what watches the scenario's screens watches it (one partly opened and opened
	// shows the same screen). windowOf asks where the app's window is, again then: on a
	// folding phone's other screen, it is of another size.
	folds    func(context.Context) (string, error)
	fold     string
	shape    image.Point
	windowOf func(context.Context) (appium.Rect, error)
	// held is the latest frame of a folding phone's screen of another shape, which shows once
	// the phone said how it is folded now (holding until then).
	held    heldFrame
	holding bool
	// paused is whether a step folds the phone, or opens it, now (pauseFold): its frames are
	// left out. awaiting is whether the screen is taken up again once the step is done
	// (resumeFold), from the first frame of a shape other than notShape, where it is not zero:
	// the screen it showed before the step, until the frames of the other come (stale, for
	// at most awaitFrames).
	paused   bool
	awaiting bool
	notShape image.Point
	stale    int
	// resumed is when the step that folded the phone was done, and awaitFold how the phone
	// said it is folded then, which holds from the first frame taken up.
	resumed   time.Time
	awaitFold string
	// watched is the frame what watches the scenario's screens was last shown (draw, without
	// the touches), with how the device was folded and how large its screen was then: what it is
	// told of its picture (about) is of that frame, whatever came since.
	watched looked
	// measures asks the device how large its screen is (nil: it does not say, or nothing
	// watches the scenario), and size is what it said last, asked as fold is.
	measures func(context.Context) ([2]float64, error)
	size     [2]float64
	// rounds asks the device how round its screen's corners are (nil: it does not say, or
	// nothing watches the scenario), and corners is what it said last, asked as size is.
	rounds  func(context.Context) ([4]float64, error)
	corners [4]float64
	ctx     context.Context
}

// looked is a frame, with how the device was folded, how large its screen was and how round its
// corners as it showed.
type looked struct {
	img     image.Image
	fold    string
	size    [2]float64
	corners [4]float64
}

// lookedAt is the frame what watches the scenario's screens was last shown, or the feed's own
// before it was shown one; f.mu is held.
func (f *feed) lookedAt() looked {
	if f.watched.img != nil {
		return f.watched
	}
	return looked{f.frame, f.fold, f.size, f.corners}
}

// heldFrame is a frame of the stream, as feed keeps one: decoded, as it came, and when.
type heldFrame struct {
	img  image.Image
	jpeg []byte
	at   time.Time
}

// watch starts reading a device's screen stream, and hears of its
// session's touches. For what watches the scenario's screens (watched), it
// asks the device how large its screen is, too.
func watch(sc *core.Scenario, d Device, url string, watched bool) *feed {
	ctx, cancel := context.WithCancel(context.WithoutCancel(sc.Context()))
	f := &feed{cancel: cancel, done: make(chan struct{}), ctx: ctx}
	if fd, ok := d.(Folding); ok {
		f.folds = fd.Fold
	}
	if m, ok := d.(Measured); ok && watched {
		f.measures = m.ScreenSize
	}
	if c, ok := d.(Cornered); ok && watched {
		f.rounds = c.ScreenCorners
	}
	s := d.Session()
	// A frame half the screen's size, ten a second: enough for a video, and
	// little work for the device. What wants the screen as fine as it is (a
	// demo) gets it whole.
	scaling, quality := 50, 70
	if recording.Fine(sc) {
		scaling, quality = 100, 92
	}
	_ = s.Settings(ctx, map[string]any{"mjpegServerFramerate": recording.FrameRate, "mjpegScalingFactor": scaling, "mjpegServerScreenshotQuality": quality})
	f.windowOf = s.Window
	if w, err := s.Window(ctx); err == nil {
		f.window = w
	}
	s.Touched = f.touch
	f.shoot = s.Screenshot
	go f.run(ctx, url)
	if f.folds != nil && watched {
		go f.followFold(ctx)
	}
	return f
}

// foldEvery is how often a feed asks the device how it is folded, for what watches the
// scenario's screens; a variable, for tests.
var foldEvery = time.Second

// followFold asks the device each foldEvery how it is folded, until the feed stops. Between
// partly open and open, a folding phone shows the same screen, and what it says holds at once; to
// or from shut, it shows its other screen, whose first frame brings what it says (add).
func (f *feed) followFold(ctx context.Context) {
	t := time.NewTicker(foldEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		ask, cancel := context.WithTimeout(ctx, 10*time.Second)
		fold, err := f.folds(ask)
		cancel()
		f.mu.Lock()
		if err == nil && fold != f.fold && fold != "closed" && f.fold != "closed" && f.fold != "" {
			f.fold = fold
		}
		f.mu.Unlock()
	}
}

func (f *feed) stop() {
	f.cancel()
	<-f.done
}

// run reads the stream until the feed stops, again when it breaks (the
// stream's server can restart with the app).
func (f *feed) run(ctx context.Context, url string) {
	defer close(f.done)
	client := &http.Client{}
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return
		}
		resp, err := client.Do(req)
		if err == nil {
			if resp.StatusCode != http.StatusOK {
				err = fmt.Errorf("it answered %s", resp.Status)
			} else if err = readMJPEG(resp.Body, f.add); errors.Is(err, io.EOF) {
				err = errors.New("it ended")
			}
			_ = resp.Body.Close()
		}
		if err != nil && ctx.Err() == nil {
			f.mu.Lock()
			f.broke = err.Error()
			f.mu.Unlock()
		}
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// add keeps a frame the stream sent.
func (f *feed) add(b []byte) {
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		f.mu.Lock()
		f.broke = "a frame that is no JPEG: " + err.Error()
		f.mu.Unlock()
		return
	}
	f.mu.Lock()
	f.frames++
	size := img.Bounds().Size()
	if f.paused {
		f.mu.Unlock()
		return
	}
	if f.awaiting {
		if time.Since(f.resumed) < streamLag || size == f.notShape && f.stale < awaitFrames {
			f.stale++
			f.mu.Unlock()
			return
		}
		f.awaiting = false
		f.held, f.holding = heldFrame{}, false
		if f.fold != f.awaitFold {
			f.unsaid()
		}
		f.fold = f.awaitFold
		f.frame, f.jpeg, f.at = img, b, time.Now()
		ask := size != f.shape
		f.shape = size
		f.mu.Unlock()
		if ask {
			go f.readPose()
		}
		return
	}
	// A screen of another shape: the device is asked how it is folded, how large
	// its screen is, and where the app's window is.
	ask := size != f.shape && (f.folds != nil || f.measures != nil || f.windowOf != nil)
	f.shape = size
	// A folding phone's screen of another shape is its other screen: the phone was
	// opened or shut. Its frames show once the phone said how it is folded now, so
	// that none shows it folded as it was (a folding iPhone's simulator streams the
	// one screen of two that shows, which it switches as the hinge moves).
	if f.folds != nil && (ask || f.holding) {
		f.held, f.holding = heldFrame{img, b, time.Now()}, true
	} else {
		f.frame, f.jpeg, f.at = img, b, time.Now()
	}
	f.mu.Unlock()
	if ask {
		go f.readPose()
	}
}

// awaitFrames is how many frames of the screen a folding phone showed before a step folded it a
// feed leaves out at most, as it waits for the frames of the other.
const awaitFrames = 40

// streamLag is how long after it took a frame a device's stream may send it: WebDriverAgent's
// sends a folding iPhone's whole screen 0.2 to 0.3 seconds after (turned the way up the app is,
// and encoded again). The frames that come that long after a step folded the phone were taken
// as it switched screens, and are left out. A variable, for tests.
var streamLag = 300 * time.Millisecond

// pauseFold leaves the device's frames out of the picture while a step folds its phone, or opens
// it: what showed before stays. As the phone switches screens, neither shows the app (a folding
// iPhone's simulator's outer screen goes dark and turns with the app, and its inner one lights
// with the home screen before the app is on it; an Android phone that is shut shows its lock
// screen until the step dismissed it).
func (f *feed) pauseFold() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused = true
}

// resumeFold takes the device's screen up again once the step that folded it is done: from the
// first frame of the screen that shows the app then, with how the phone is folded now. Folded to
// or from shut, a folding phone shows its other screen (its outer one while it is shut), and the
// frames of the one before, sent as the step ended, are left out.
func (f *feed) resumeFold() {
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()
	fold, err := f.folds(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	before := f.fold
	f.awaitFold = before
	if err == nil {
		f.awaitFold = fold
	}
	f.paused, f.awaiting, f.stale, f.notShape, f.resumed = false, true, 0, image.Point{}, time.Now()
	if err == nil && (fold == "closed") != (before == "closed") {
		f.notShape = f.shape
	}
	// The step ends once the picture has the screen that shows: what the step did is in the
	// picture of the step, as the video has it.
	f.mu.Unlock()
	for deadline := time.Now().Add(resumeWait); time.Now().Before(deadline) && ctx.Err() == nil; time.Sleep(20 * time.Millisecond) {
		f.mu.Lock()
		taken := !f.awaiting
		f.mu.Unlock()
		if taken {
			break
		}
	}
	f.mu.Lock()
}

// resumeWait is how long a step that folded a phone waits for the picture to take up the screen
// that shows then, at most: a stream that sends nothing does not hold the run. A variable, for
// tests.
var resumeWait = 2 * time.Second

// foldingScreen leaves the app's screen out of the picture while a step folds its phone
// (pauseFold), and returns what takes it up again once the step is done (resumeFold).
func foldingScreen(sc *core.Scenario, app string) func() {
	rs, ok := scenarioRecordings.Peek(sc)
	if !ok {
		return func() {}
	}
	rs.mu.Lock()
	f := rs.feeds[app]
	rs.mu.Unlock()
	if f == nil || f.folds == nil {
		return func() {}
	}
	f.pauseFold()
	return f.resumeFold
}

// readPose asks the device how it is folded, and keeps what it says with the
// frame it held meanwhile: the two show together, as soon as the device said.
// Then where the app's window is and how large its screen is, as far as it says.
func (f *feed) readPose() {
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()
	var fold string
	var said bool
	if f.folds != nil {
		got, err := f.folds(ctx)
		fold, said = got, err == nil
	}
	f.mu.Lock()
	if said {
		f.fold = fold
	}
	f.unsaid()
	if f.holding {
		f.frame, f.jpeg, f.at = f.held.img, f.held.jpeg, f.held.at
		f.held, f.holding = heldFrame{}, false
	}
	f.mu.Unlock()
	if f.windowOf != nil {
		if w, err := f.windowOf(ctx); err == nil {
			f.mu.Lock()
			f.window = w
			f.mu.Unlock()
		}
	}
	if f.measures != nil {
		if size, err := f.measures(ctx); err == nil {
			f.mu.Lock()
			f.size = size
			f.mu.Unlock()
		}
	}
	if f.rounds != nil {
		if corners, err := f.rounds(ctx); err == nil {
			f.mu.Lock()
			f.corners = corners
			f.mu.Unlock()
		}
	}
}

// unsaid forgets how large the device said its screen is, and how round its corners, as the
// screen changes: what it said is of the screen before (a folding phone's other screen), and the
// frames of this one say nothing until it says it of this one (a demo takes what the nearest frame
// of the device folded alike says); f.mu is held.
func (f *feed) unsaid() {
	f.size, f.corners = [2]float64{}, [4]float64{}
}

// touch keeps a touch the session made, for as long as it shows.
func (f *feed) touch(t appium.Touch) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touches = slices.DeleteFunc(f.touches, func(old appium.Touch) bool {
		return time.Since(old.At) >= old.Length+tapLength+liftLength
	})
	f.touches = append(f.touches, t)
	f.last = t
	f.touched++
}

// finger is where the finger of the last touch is at now, in the picture
// the screen is drawn into at place, when that touch began, and how many
// touches there were: a finger that moves is as far as it has got.
func (f *feed) finger(place image.Rectangle, now time.Time) (image.Point, time.Time, int) {
	f.mu.Lock()
	img, window, t, n := f.lookedAt().img, f.window, f.last, f.touched
	f.mu.Unlock()
	if img == nil || n == 0 || window.Width <= 0 || window.Height <= 0 {
		return image.Point{}, time.Time{}, 0
	}
	at := placed(img.Bounds(), place)
	p := t.From
	if since := now.Sub(t.At); t.Length > 0 && since > 0 {
		k := min(1, float64(since)/float64(t.Length))
		p = appium.Point{X: t.From.X + (t.To.X-t.From.X)*k, Y: t.From.Y + (t.To.Y-t.From.Y)*k}
	}
	x, y := inWindow(window, at)(p.X, p.Y)
	return image.Pt(int(x), int(y)), t.At, n
}

// shot is the device's screen now, as a frame of the stream is (a JPEG, half the screen's size),
// and how wide it is: a step's screen when the stream has sent none yet. On a busy machine (a
// small CI runner), WebDriverAgent's stream sends its first frame several steps after the app
// started.
func (f *feed) shot(ctx context.Context) ([]byte, int) {
	if f.shoot == nil {
		return nil, 0
	}
	b, err := f.shoot(ctx)
	if err != nil {
		return nil, 0
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, 0
	}
	half := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx()/2, img.Bounds().Dy()/2))
	xdraw.ApproxBiLinear.Scale(half, half.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, half, &jpeg.Options{Quality: 70}); err != nil {
		return nil, 0
	}
	return out.Bytes(), half.Bounds().Dx()
}

// after is the first frame the stream sent after t, waiting for it as long
// as within, or else the last it sent; and how wide it is.
func (f *feed) after(t time.Time, within time.Duration) ([]byte, int) {
	deadline := time.Now().Add(within)
	for {
		f.mu.Lock()
		b, at, img := f.jpeg, f.at, f.frame
		f.mu.Unlock()
		if b != nil && at.After(t) || !time.Now().Before(deadline) {
			if img == nil {
				return nil, 0
			}
			return b, img.Bounds().Dx()
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// draw draws the device's screen in place, as big as fits, with the touches
// showing at now, where they are asked for; it reports whether there was a
// screen to draw.
func (f *feed) draw(dst *image.RGBA, place image.Rectangle, now time.Time, shown bool) bool {
	f.mu.Lock()
	img, window := f.frame, f.window
	touches := append([]appium.Touch(nil), f.touches...)
	if !shown {
		f.watched = looked{f.frame, f.fold, f.size, f.corners}
	}
	f.mu.Unlock()
	if img == nil {
		return false
	}
	fb := img.Bounds()
	at := placed(fb, place)
	xdraw.ApproxBiLinear.Scale(dst, at, img, fb, xdraw.Src, nil)
	if !shown || window.Width <= 0 || window.Height <= 0 {
		return true
	}
	// A touch is in the window's points; the frame is the whole screen, where the window shows.
	in := inWindow(window, at)
	pt := func(p appium.Point) image.Point {
		x, y := in(p.X, p.Y)
		return image.Pt(int(x), int(y))
	}
	radius := float64(min(place.Dx(), place.Dy())) * 0.034
	for _, t := range touches {
		since := now.Sub(t.At)
		switch {
		case since < 0:
		case t.From == t.To:
			if since < tapLength {
				video.DrawTouch(dst, pt(t.From), pt(t.To), radius, float64(since)/float64(tapLength))
			}
		case since < t.Length:
			p := float64(since) / float64(t.Length)
			mid := appium.Point{X: t.From.X + (t.To.X-t.From.X)*p, Y: t.From.Y + (t.To.Y-t.From.Y)*p}
			video.DrawTouch(dst, pt(t.From), pt(mid), radius, 0)
		case since < t.Length+liftLength:
			video.DrawTouch(dst, pt(t.From), pt(t.To), radius, float64(since-t.Length)/float64(liftLength))
		}
	}
	return true
}

// readMJPEG reads an MJPEG stream's frames, each a JPEG, until it ends: by
// each part's Content-Length, or else from the JPEG's start to its end.
func readMJPEG(r io.Reader, frame func([]byte)) error {
	br := bufio.NewReaderSize(r, 1<<16)
	tp := textproto.NewReader(br)
	for {
		// A part: its boundary line, its headers, a blank line, the JPEG.
		line, err := tp.ReadLine()
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, "--") {
			continue
		}
		h, err := tp.ReadMIMEHeader()
		if err != nil && len(h) == 0 {
			return err
		}
		if n, err := strconv.Atoi(strings.TrimSpace(h.Get("Content-Length"))); err == nil && n > 0 {
			b := make([]byte, n)
			if _, err := io.ReadFull(br, b); err != nil {
				return err
			}
			frame(b)
			continue
		}
		b, err := readJPEG(br)
		if err != nil {
			return err
		}
		frame(b)
	}
}

// readJPEG reads a JPEG from its start (FF D8) to its end (FF D9).
func readJPEG(br *bufio.Reader) ([]byte, error) {
	var out []byte
	var prev byte
	started := false
	for {
		c, err := br.ReadByte()
		if err != nil {
			return nil, err
		}
		if !started {
			if prev == 0xff && c == 0xd8 {
				started, out = true, []byte{0xff, 0xd8}
			}
			prev = c
			continue
		}
		out = append(out, c)
		if prev == 0xff && c == 0xd9 {
			return out, nil
		}
		prev = c
	}
}
