package demo

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mxschmitt/playwright-go"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/internal/video"
	webcore "github.com/nimbusxr/axx/packs/web/core"
)

// The video is the stage, moment after moment. The stage is a page that draws
// the picture of any moment of a timeline (stage/stage.js: seek); the video
// asks it for each frame's, takes a picture of the page, and encodes the
// pictures. Nothing depends on how fast the page or the machine is: the
// video's clock is the timeline's.

//go:embed stage
var stageFiles embed.FS

// Staged is what the stage plays: a take, its timeline and the project's look.
type Staged struct {
	Take     *Take     `json:"take"`
	Timeline *Timeline `json:"timeline"`
	Theme    Theme     `json:"theme"`
	// Mark is a word the stage shows in a corner: "recorded", where a live
	// show plays a take.
	Mark string `json:"mark,omitempty"`
	// Live is the state of a show before an audience; nil for a video.
	Live *Live `json:"live,omitempty"`
	// Diagrams are the project's diagrams, the first the one a demo starts
	// on. With none, the diagram is of what the scenario talked to.
	Diagrams []Diagram `json:"diagrams,omitempty"`
	// Modules is what the modules add for their scripts, by module.
	Modules map[string]any `json:"modules,omitempty"`
	// Sizes are the sizes of the take's pictures, by file, where a stage
	// that films loads a picture only as a frame asks for it (asked): it
	// knows how each is laid out before it has it.
	Sizes map[string][2]int `json:"sizes,omitempty"`
}

// asked is a stage that loads its take's pictures only as its frames ask
// for them, and lets go of those it has not used for a while: a browser
// that films a stretch has the few its stretch shows, not every picture
// of the run. A stage before an audience or in the studio plays as it
// goes, and has them all before it starts.
func (s *Staged) asked(footage string) *Staged {
	out := *s
	out.Sizes = map[string][2]int{}
	for _, shot := range s.Take.Footage {
		if _, ok := out.Sizes[shot.File]; ok {
			continue
		}
		f, err := os.Open(filepath.Join(footage, shot.File))
		if err != nil {
			continue
		}
		c, _, err := image.DecodeConfig(f)
		_ = f.Close()
		if err == nil {
			out.Sizes[shot.File] = [2]int{c.Width, c.Height}
		}
	}
	return &out
}

// stageServer serves the stage to a page, on this machine only: the pack's
// files, what the stage plays, and the project's own scenes and styles.
type stageServer struct {
	URL   string
	close func()
}

func (s *stageServer) Close() { s.close() }

// serveStage starts the stage's server. What it plays comes from staged each
// time the page asks, so a show can change it.
func serveStage(projectDir string, st Settings, staged func() *Staged, sh *show) (*stageServer, error) {
	mux, prefix := stageMux(projectDir, st, staged, sh)
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("cannot serve the demo's stage on this machine: %w", err)
	}
	var handler http.Handler = mux
	if prefix != "" {
		handler = http.StripPrefix(prefix, mux)
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	return &stageServer{
		URL:   "http://" + l.Addr().String() + prefix + "/",
		close: func() { _ = srv.Close() },
	}, nil
}

// stageMux is what the stage's server serves, and for a show the word its
// address has, which only its pages know.
func stageMux(projectDir string, st Settings, staged func() *Staged, sh *show) (*http.ServeMux, string) {
	files, _ := fs.Sub(stageFiles, "stage")
	mux := http.NewServeMux()
	// A show's pages follow it as it changes, and take the presenter's word.
	prefix := ""
	if sh != nil {
		// The address of a show has a word only its pages know, so that
		// nothing else on this machine moves it.
		token := make([]byte, 12)
		_, _ = rand.Read(token)
		prefix = "/" + hex.EncodeToString(token)
		mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			seen := -1
			for {
				version, changed := sh.watch()
				if version != seen {
					seen = version
					fmt.Fprintf(w, "data: %d\n\n", version)
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
					continue
				}
				select {
				case <-changed:
				case <-r.Context().Done():
					return
				case <-sh.quit:
					// The show is over: its pages close.
					fmt.Fprint(w, "event: over\ndata: over\n\n")
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
					return
				}
			}
		})
		mux.HandleFunc("POST /control/{word}", func(w http.ResponseWriter, r *http.Request) {
			sh.say(r.PathValue("word"))
			w.WriteHeader(http.StatusNoContent)
		})
		sh.recordRoutes(mux)
		mux.HandleFunc("/presenter", func(w http.ResponseWriter, _ *http.Request) {
			page, _ := fs.ReadFile(files, "presenter.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
		})
	}
	mux.HandleFunc("/demo.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(staged())
	})
	// The modules' files: the pack's own (the terminal) and other packs'.
	mux.HandleFunc("/modules/", func(w http.ResponseWriter, r *http.Request) {
		name, file, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/modules/"), "/")
		for _, m := range Modules() {
			if m.Name == name && m.Files != nil {
				http.ServeFileFS(w, r, m.Files, file)
				return
			}
		}
		http.NotFound(w, r)
	})
	// Mermaid's library, which reads the project's diagrams.
	mux.HandleFunc("/mermaid.min.js", func(w http.ResponseWriter, r *http.Request) {
		if st.mermaid == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, st.mermaid)
	})
	// What draws the hand that works a phone: three.js's library and the
	// hand's model, from axx's cache (hand.go).
	for _, name := range []string{"three.module.js", "three.core.js", "hand.glb"} {
		mux.HandleFunc("/"+name, func(w http.ResponseWriter, r *http.Request) {
			if st.hand == "" {
				http.NotFound(w, r)
				return
			}
			http.ServeFile(w, r, filepath.Join(st.hand, name))
		})
	}
	// The pictures of the take's screens, from the demo's folder.
	mux.HandleFunc("/footage/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/footage/")
		// The file served is the take's own name for it, within the demo's
		// folder: what the request says only picks which.
		for _, shot := range staged().Take.Footage {
			if shot.File == rel {
				http.ServeFileFS(w, r, os.DirFS(st.footage), shot.File)
				return
			}
		}
		http.NotFound(w, r)
	})
	// What a module keeps for the demo, from its folder in the demo's.
	mux.HandleFunc("/kept/{module}/{file...}", func(w http.ResponseWriter, r *http.Request) {
		for _, m := range Modules() {
			if m.Name == r.PathValue("module") && m.Data != nil && st.footage != "" {
				w.Header().Set("Cache-Control", "no-store")
				http.ServeFileFS(w, r, os.DirFS(filepath.Join(st.footage, m.Name)), r.PathValue("file"))
				return
			}
		}
		http.NotFound(w, r)
	})
	// The project's own files, by the paths axx.yaml names them with.
	mux.HandleFunc("/project/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/project/")
		// The file served is one axx.yaml names, within the project: what the
		// request says only picks which.
		for _, allowed := range append(append([]string{}, st.Scenes...), st.Styles...) {
			if name := filepath.ToSlash(filepath.Clean(allowed)); name == rel {
				http.ServeFileFS(w, r, os.DirFS(projectDir), name)
				return
			}
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/stage.html" {
			http.FileServerFS(files).ServeHTTP(w, r)
			return
		}
		page, _ := fs.ReadFile(files, "stage.html")
		var styles, scenes strings.Builder
		// The modules' first, then the project's own, which can replace theirs.
		for _, m := range Modules() {
			for _, s := range m.Styles {
				fmt.Fprintf(&styles, `<link rel="stylesheet" href="modules/%s/%s">`+"\n", m.Name, s)
			}
			for _, s := range m.Scripts {
				fmt.Fprintf(&scenes, `<script src="modules/%s/%s"></script>`+"\n", m.Name, s)
			}
		}
		for _, s := range st.Styles {
			fmt.Fprintf(&styles, `<link rel="stylesheet" href="project/%s">`+"\n", filepath.ToSlash(filepath.Clean(s)))
		}
		for _, s := range st.Scenes {
			fmt.Fprintf(&scenes, `<script src="project/%s"></script>`+"\n", filepath.ToSlash(filepath.Clean(s)))
		}
		out := strings.Replace(string(page), "<!--theme-->", styles.String(), 1)
		if st.mermaid != "" {
			out = strings.Replace(out, "<!--mermaid-->", `<script src="mermaid.min.js"></script>`, 1)
		}
		if st.hand != "" {
			// The stage waits for the hand before its first picture (the
			// phone's scene asks for axxHand): the script that draws it is a
			// module, which a page runs after its other scripts. A script
			// that cannot be loaded or read leaves the stage without it,
			// with the pointer: it does not leave the stage waiting.
			out = strings.Replace(out, "<!--hand-->", `<script>window.axxHand = new Promise((done) => { window.axxHandIs = done; });
addEventListener('error', (e) => { if (/hand\.js|three\.(module|core)\.js/.test((e.filename || '') + ((e.target && e.target.src) || ''))) { axxStage.handProblem = e.message || 'the hand\'s script did not load'; window.axxHandIs(null); } }, true);</script>`+"\n"+`<script type="module" src="hand.js"></script>`, 1)
		}
		out = strings.Replace(out, "<!--scenes-->", scenes.String(), 1)
		if sh != nil {
			// A show's page is in the person's own browser, which drops what is
			// on its way when the machine's networks change (Docker starting
			// the demo's services as the show opens): it loads itself again.
			out = strings.Replace(out, "<!--again-->", showLoadsAgain, 1)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(out))
	})
	return mux, prefix
}

// showLoadsAgain is what has a show's stage page load itself again, where
// one of its scripts or stylesheets did not load and the show's server has it
// now (the network lost it on its way): three times at the most, counted in
// its address (again=), whose other words it keeps (the presenter's mirror).
const showLoadsAgain = `<script>
addEventListener('load', async () => {
	const lost = window.__axxLost || [];
	const url = new URL(location.href), tries = +url.searchParams.get('again') || 0;
	if (!lost.length || tries >= 3) return;
	const there = await Promise.all(lost.map((u) => fetch(u, { method: 'HEAD', cache: 'no-store' }).then((r) => r.ok, () => false)));
	if (!there.some(Boolean)) return;
	url.searchParams.set('again', String(tries + 1));
	location.replace(url.href);
});
</script>`

// studio is the stage open in a page of a browser of its own, to take
// pictures of.
type studio struct {
	page playwright.Page
	// devtools is the page's DevTools session, which takes its pictures.
	devtools      playwright.CDPSession
	width, height int
	scale         float64
	close         func()
}

// openStudio opens the stage with what it plays.
func openStudio(ctx context.Context, projectDir string, st Settings, staged *Staged) (*studio, error) {
	return openStudioOf(ctx, projectDir, st, func() *Staged { return staged })
}

// openStudioOf opens the stage with what it plays, which may change: the
// stage's server serves what staged gives as the page asks.
func openStudioOf(ctx context.Context, projectDir string, st Settings, staged func() *Staged) (*studio, error) {
	srv, err := serveStage(projectDir, st, staged, nil)
	if err != nil {
		return nil, err
	}
	// A browser of its own, for the stage's page: it ends with the studio.
	suite := core.NewSuite(core.SuiteOptions{ProjectDir: projectDir})
	s := &studio{}
	s.close = func() {
		if s.page != nil {
			// A show's page opens the presenter's in a window of its own: left
			// open, it keeps the browser from closing for half a minute.
			for _, other := range s.page.Context().Pages() {
				if other != s.page {
					_ = other.Close()
				}
			}
			_ = s.page.Close()
		}
		_ = suite.Close(context.WithoutCancel(ctx))
		srv.Close()
	}
	s.width, s.height, s.scale = st.size()
	if s.page, err = webcore.OwnPage(suite, s.width, s.height, s.scale); err != nil {
		s.close()
		return nil, fmt.Errorf("the video is made in a browser, which did not start: %w", err)
	}
	if s.devtools, err = s.page.Context().NewCDPSession(s.page); err != nil {
		s.close()
		return nil, fmt.Errorf("the video is made in a browser, which did not start: %w", err)
	}
	// The session the pictures are taken through sees the page as Playwright
	// lays it out, at the video's pixels: a picture taken through a session
	// that does not leaves the page at a pixel a point after it, and what the
	// stage draws by the page's pixels (a phone, the hand, the wind) is
	// drawn that coarsely from then on.
	if _, err := s.devtools.Send("Emulation.setDeviceMetricsOverride", map[string]any{
		"width": s.width, "height": s.height, "deviceScaleFactor": s.scale, "mobile": false,
	}); err != nil {
		s.close()
		return nil, fmt.Errorf("the video is made in a browser, which did not start: %w", err)
	}
	// The requests of the stage's page that failed, until it started: what a
	// stage that does not start says of its files, with the browser's reason;
	// and whether one was lost to the network (passing reaches whether to
	// load the page again).
	var lost struct {
		sync.Mutex
		said    []string
		passing bool
	}
	note := func(url, why string) {
		lost.Lock()
		defer lost.Unlock()
		if len(lost.said) < 8 {
			lost.said = append(lost.said, path.Base(strings.SplitN(url, "?", 2)[0])+": "+why)
		}
		lost.passing = lost.passing || passingFailure(why)
	}
	s.page.OnRequestFailed(func(r playwright.Request) {
		why := "failed"
		if err := r.Failure(); err != nil {
			why = err.Error()
		}
		note(r.URL(), why)
	})
	s.page.OnResponse(func(r playwright.Response) {
		if r.Status() >= 400 {
			note(r.URL(), fmt.Sprint(r.Status()))
		}
	})
	if beforeStage != nil {
		beforeStage(s.page)
	}
	// The stage is ready with its first picture. One of its scripts that
	// fails before that (a mistake in a project's own scene) leaves it
	// without one: it says what failed then, and is not waited for. A page
	// whose files the network lost on their way (Chromium drops what is on
	// its way when the machine's networks change, as a container starts) is
	// loaded again: the stage's server is on this machine, and has them.
	const ready, failed = "() => window.axxReady === true", "() => window.axxReady === true || (window.__axxErrors || []).length > 0"
	for tries := 1; ; tries++ {
		lost.Lock()
		lost.said, lost.passing = nil, false
		lost.Unlock()
		if _, err := s.page.Goto(srv.URL); err != nil {
			s.close()
			return nil, fmt.Errorf("the demo's stage did not open: %w", err)
		}
		_, err = s.page.WaitForFunction(failed, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(float64(stageStart.Milliseconds()))})
		if err == nil {
			// What failed may be none of what the first picture needs.
			_, err = s.page.WaitForFunction(ready, nil, playwright.PageWaitForFunctionOptions{Timeout: playwright.Float(3000)})
		}
		// The browser says what failed on its own: give it a moment.
		lost.Lock()
		said := len(lost.said) > 0
		lost.Unlock()
		if err != nil && !said {
			time.Sleep(300 * time.Millisecond)
		}
		// A stage that started without a file the network lost is no better:
		// it would play without that file's part.
		lost.Lock()
		passing := lost.passing
		lost.Unlock()
		if err == nil && !passing {
			break
		}
		if passing && tries < stageTries {
			continue
		}
		lost.Lock()
		files := ""
		if len(lost.said) > 0 {
			files = " (of its files, " + strings.Join(lost.said, "; ") + ")"
		}
		lost.Unlock()
		if tries > 1 {
			files += fmt.Sprintf(" (loaded %d times)", tries)
		}
		if err == nil {
			err = fmt.Errorf("the demo's stage did not have all its files: the network lost some on their way each time%s", files)
		} else {
			err = fmt.Errorf("the demo's stage did not start%s%s: %w", whereStarting(s.page), files, stageError(s.page, err))
		}
		s.close()
		return nil, err
	}
	// What the stage could not make sense of: a diagram that is no Mermaid
	// flowchart, a cue that names a box or a line its diagram has not.
	if said, err := s.page.Evaluate(`() => (axxStage.problems || []).join("\n")`); err == nil {
		if problems, _ := said.(string); problems != "" {
			s.close()
			return nil, fmt.Errorf("the demo's diagrams have mistakes:\n  %s", strings.ReplaceAll(problems, "\n", "\n  "))
		}
	}
	return s, nil
}

// seek moves the stage to a moment, and reports whether its picture changed.
func (s *studio) seek(at time.Duration) (bool, error) {
	// A frame is a picture only where the stage changed: a still stretch is
	// one frame that lasts.
	// A picture of a screen it did not have yet is loaded, and the moment
	// drawn again with it.
	const seek = `async (t) => {
		axxStage.seek(t);
		if (axxStage.loading && axxStage.loading()) {
			await axxStage.loaded();
			axxStage.seek(t);
		}
		return axxStage.changed();
	}`
	changed, err := s.page.Evaluate(seek, at.Seconds())
	if err != nil {
		return false, fmt.Errorf("the demo's stage failed at %s: %w", at.Round(time.Millisecond), err)
	}
	c, _ := changed.(bool)
	return c, nil
}

// shot is the picture of the stage as it stands, in the page's own pixels.
// Chromium makes it a PNG that is quick to make rather than small (the
// picture is the same, pixel for pixel): it is decoded at once, and a 4K
// video's frames took twice as long to make small.
func (s *studio) shot() (image.Image, error) {
	shot, err := s.picture()
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(shot))
}

// picture is the PNG shot decodes.
func (s *studio) picture() ([]byte, error) {
	said, err := s.devtools.Send("Page.captureScreenshot", map[string]any{"format": "png", "optimizeForSpeed": true})
	if err != nil {
		return nil, fmt.Errorf("no picture of the stage: %w", err)
	}
	data, _ := said.(map[string]any)["data"].(string)
	shot, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("no picture of the stage: %w", err)
	}
	return shot, nil
}

// Still is the picture of a demo at a moment of its timeline.
func Still(ctx context.Context, projectDir string, st Settings, staged *Staged, at time.Duration) (image.Image, error) {
	s, err := openStudio(ctx, projectDir, st, staged)
	if err != nil {
		return nil, err
	}
	defer s.close()
	if _, err := s.seek(at); err != nil {
		return nil, err
	}
	return s.shot()
}

// Video makes the video of a take with its timeline, into the file at out.
// Progress is told how far it is, from 0 to 1.
func Film(ctx context.Context, projectDir string, st Settings, staged *Staged, out string, progress func(float64)) error {
	return FilmOf(ctx, projectDir, st, []*Staged{staged}, nil, out, progress)
}

// FilmOf makes one video of several takes, one after another: the rows of a
// Scenario Outline, each a chapter of the video, with its title. A video of
// one take has a chapter for each of its subtitles.
func FilmOf(ctx context.Context, projectDir string, st Settings, parts []*Staged, titles []string, out string, progress func(float64)) error {
	clips, chapters, err := shoot(ctx, projectDir, st, parts, titles, progress)
	if err != nil {
		return err
	}
	return writeFilm(out, clips, nil, chapters)
}

// writeFilm writes a video's picture, with its sound when it has one.
func writeFilm(out string, clips []video.Clip, sound *video.Sound, chapters []video.Chapter) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := video.WriteMP4Sound(&buf, clips, sound, chapters...); err != nil {
		return err
	}
	return os.WriteFile(out, buf.Bytes(), 0o644)
}

// lengthOf is how long a video of clips lasts.
func lengthOf(clips []video.Clip) time.Duration {
	var d time.Duration
	for _, c := range clips {
		d += c.Length()
	}
	return d
}

// stretch is a part of a video that one browser films and one encoder
// encodes, apart from the others: frames from to to (not to) of a take's
// timeline, which starts at offset in the video. The video's stretches are
// filmed at once, each by a browser of its own, and are its clips one after
// another: each starts with a key frame, which a video has every 10 seconds
// anyway, so the video is as large as one encoder makes it. Where they start
// is the video's own (every stretchSeconds of each take), never the
// machine's, so that every machine makes the same video.
type stretch struct {
	part     int
	from, to int
	offset   time.Duration
	end      time.Duration
}

// stretchSeconds is how long a stretch is: the time from one key frame to
// the next, as the encoder makes them.
const stretchSeconds = 10

// filmers is how many browsers film a video at once: no more than its
// stretches, one for each two of the processors axx may use (a browser takes
// about one, and its encoder another), and as many as a quarter of the
// machine's memory holds (a browser filming takes about 1.5 GB, at 1080p as
// at 4K), up to filmersMost. A machine of 8 GB films with one, as axx did
// before; one of 16 GB with two.
func filmers(stretches int) int {
	n := min(stretches, runtime.GOMAXPROCS(0)/2, filmersMost)
	if memory := machineMemory(); memory > 0 {
		n = min(n, int(memory/4/filmerMemory))
	}
	return max(1, n)
}

// filmerMemory is the memory a browser filming takes, about: as measured on
// a Mac, filming a demo at 1080p and at 4K.
const filmerMemory = 1536 << 20

// filmersMost is the most browsers that film a video at once: more than 8
// made a video no sooner, even on a machine of 16 processors.
var filmersMost = 8

// shoot videos the stage for each take, one after another, and returns the
// picture and its chapters.
func shoot(ctx context.Context, projectDir string, st Settings, parts []*Staged, titles []string, progress func(float64)) ([]video.Clip, []video.Chapter, error) {
	total := 0.0
	for _, p := range parts {
		total += p.Timeline.Duration
	}
	if total <= 0 {
		return nil, nil, errors.New("the demo shows nothing: its camera is off for every step ([cut] with no [action] after it)")
	}
	width, height, scale := st.size()
	fps := st.fps()
	var chapters []video.Chapter
	var stretches []stretch
	frames := 0
	offset := time.Duration(0)
	for i, part := range parts {
		tl := part.Timeline
		if tl.Duration <= 0 {
			continue
		}
		if len(parts) > 1 {
			chapters = append(chapters, video.Chapter{Title: titles[i], At: offset})
		} else {
			for _, s := range tl.Subtitles {
				chapters = append(chapters, video.Chapter{Title: s.Text, At: time.Duration(s.Start * float64(time.Second))})
			}
		}
		length := time.Duration(tl.Duration * float64(time.Second))
		n := int(tl.Duration*float64(fps)) + 1
		for from := 0; from < n; from += stretchSeconds * fps {
			to := min(n, from+stretchSeconds*fps)
			end := offset + length
			if to < n {
				end = offset + frameAt(to, fps)
			}
			stretches = append(stretches, stretch{part: i, from: from, to: to, offset: offset, end: end})
		}
		frames += n
		offset += length
	}
	clips := make([]video.Clip, len(stretches))
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	next := make(chan int)
	var done atomic.Int64
	asked := make([]*Staged, len(parts))
	for i, p := range parts {
		asked[i] = p.asked(st.footage)
	}
	var wg sync.WaitGroup
	for range filmers(len(stretches)) {
		wg.Go(func() {
			// A browser films stretch after stretch, with a stage for the take
			// of each: the next stretch is most often of the same take.
			var s *studio
			on := -1
			defer func() {
				if s != nil {
					s.close()
				}
			}()
			for i := range next {
				r := stretches[i]
				if on != r.part {
					if s != nil {
						s.close()
						s = nil
					}
					var err error
					if s, err = openStudio(ctx, projectDir, st, asked[r.part]); err != nil {
						cancel(err)
						return
					}
					on = r.part
				}
				clip, err := s.film(ctx, r, int(float64(width)*scale), int(float64(height)*scale), fps, func() {
					if progress != nil {
						progress(float64(done.Add(1)) / float64(frames))
					}
				})
				if err != nil {
					cancel(err)
					return
				}
				clips[i] = clip
			}
		})
	}
	for i := range stretches {
		select {
		case next <- i:
			continue
		case <-ctx.Done():
		}
		break
	}
	close(next)
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, nil, err
	}
	return clips, chapters, nil
}

// frameAt is when frame n of a timeline shows.
func frameAt(n, fps int) time.Duration {
	return time.Duration(float64(n) / float64(fps) * float64(time.Second))
}

// film films a stretch of the stage's take, as a clip of its own: its first
// frame always, as it starts the clip, and after it each frame where the
// stage changed (a still stretch is one frame that lasts). Each frame is
// told to frame.
func (s *studio) film(ctx context.Context, r stretch, width, height, fps int, frame func()) (video.Clip, error) {
	enc, err := video.NewEncoderOf(width, height, float64(fps), video.ScreenQuality)
	if err != nil {
		return video.Clip{}, err
	}
	defer enc.Close()
	for n := r.from; n < r.to; n++ {
		if err := ctx.Err(); err != nil {
			return video.Clip{}, err
		}
		at := frameAt(n, fps)
		changed, err := s.seek(at)
		if err != nil {
			return video.Clip{}, err
		}
		if changed || n == r.from {
			img, err := s.shot()
			if err != nil {
				return video.Clip{}, err
			}
			if err := enc.Encode(opaque(img), r.offset+at); err != nil {
				return video.Clip{}, err
			}
		}
		frame()
	}
	return enc.Finish(r.end), nil
}

// opaque is a picture as the encoder takes it quickest.
func opaque(img image.Image) image.Image {
	if n, ok := img.(*image.NRGBA); ok {
		return &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}
	}
	return img
}

// stageStart is how long a stage has to start: to draw its first picture.
var stageStart = 30 * time.Second

// beforeStage is given the stage's page before it is loaded: a test's,
// which routes its requests.
var beforeStage func(playwright.Page)

// stageTries is how many times a stage's page is loaded, where the network
// lost its files on their way.
const stageTries = 3

// passingFailure is whether a request's failure, as the browser says it, is
// the network's of the moment, which loading again gets past: the machine's
// networks changed (a container started or stopped), or the connection was
// dropped. A file the server did not have is not.
func passingFailure(why string) bool {
	for _, passing := range []string{"ERR_NETWORK_CHANGED", "ERR_CONNECTION_RESET", "ERR_CONNECTION_CLOSED", "ERR_EMPTY_RESPONSE", "ERR_NETWORK_IO_SUSPENDED"} {
		if strings.Contains(why, passing) {
			return true
		}
	}
	return false
}

// whereStarting is where a stage that did not start had got to, as its page
// says (axxStage.starting), or that the page did not answer in 3 seconds: its
// script busy, or the page gone.
func whereStarting(page playwright.Page) string {
	said := make(chan string, 1)
	go func() {
		v, err := page.Evaluate(`() => ({ at: (window.axxStage && axxStage.starting) || 'loading its scripts', ready: window.axxReady === true, page: document.readyState })`)
		if err != nil {
			said <- ""
			return
		}
		m, _ := v.(map[string]any)
		at, _ := m["at"].(string)
		if ready, _ := m["ready"].(bool); ready {
			said <- " (it was ready, but the wait for it did not see so)"
			return
		}
		state, _ := m["page"].(string)
		said <- fmt.Sprintf(" (it was %s; the page %s)", at, map[bool]string{true: "had loaded", false: "was " + state}[state == "complete"])
	}()
	select {
	case s := <-said:
		return s
	case <-time.After(3 * time.Second):
		return " (its page did not answer in 3 seconds: its script was busy)"
	}
}

// stageError adds what the page said to an error of the stage: a mistake in
// a project's own scene shows there.
func stageError(page playwright.Page, err error) error {
	said, eerr := page.Evaluate(`() => window.__axxErrors ? window.__axxErrors.join("; ") : ""`)
	if s, _ := said.(string); eerr == nil && s != "" {
		// What the page said is the reason; that the wait ended is not.
		return errors.New(s)
	}
	return err
}
