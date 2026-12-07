package demostudio

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/packs/demo"
)

//go:embed page
var pageFiles embed.FS

// workshop is a demo open in the studio: the demo, the take it shows, and
// what the file was before each change, for taking a change back.
type workshop struct {
	mu      sync.Mutex
	demo    *demo.Opened
	takes   []*demo.Take
	at      int
	version int
	// read is what the file held when it was last read: a change made in an
	// editor meanwhile is read too. A change is told by what the file holds
	// and not by its time, which a change in the same tick of the file
	// system's clock leaves as it was.
	read   []byte
	before [][]byte
	// opened is the feature file as it was when the studio opened, for what
	// has changed since.
	opened     []byte
	openedRead sync.Once
	// video is the video the studio is making, or made last.
	video made
}

// state is what the studio's page shows.
type state struct {
	Feature string `json:"feature"`
	// FeatureLine is the line of the file's Feature, which a cue for the
	// whole video ([auto]) goes above.
	FeatureLine int `json:"featureLine"`
	// Size is the video\'s size, as the project says it ("1920x1080"), or "".
	Size     string         `json:"size,omitempty"`
	Version  int            `json:"version"`
	Takes    []takeName     `json:"takes"`
	Take     int            `json:"take"`
	Timeline *demo.Timeline `json:"timeline"`
	Steps    []step         `json:"steps"`
	Cues     []cue          `json:"cues"`
	// Said is what the video says, and Recordings the takes recorded over
	// it.
	Said       []said     `json:"said"`
	Recordings []takeView `json:"recordings"`
	Problems   []problem  `json:"problems"`
	Names      demo.Names `json:"names"`
	Undo       int        `json:"undo"`
	// Video is the video the studio is making, or made last.
	Video made `json:"video"`
	// Run is the whole run, as the video would be if it left out no step.
	Run wholeRun `json:"run"`
}

// wholeRun is the whole run laid out as the video would show it if its calls
// left out no step: where each step would be, by the step, and its cards.
// A step the take has no time for (the run did not get to it) is at the
// end, with no length.
type wholeRun struct {
	Duration float64   `json:"duration"`
	Steps    []runSpan `json:"steps"`
	Cards    []runSpan `json:"cards"`
}

type runSpan struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Line is a card's line in the file.
	Line int `json:"line,omitempty"`
}

// runOf lays out the whole run from the uncut timeline.
func runOf(tl *demo.Timeline, steps int) wholeRun {
	r := wholeRun{Duration: tl.Duration, Steps: make([]runSpan, steps), Cards: []runSpan{}}
	for i := range r.Steps {
		r.Steps[i] = runSpan{Start: tl.Duration, End: tl.Duration}
		if i < len(tl.Starts) && tl.Starts[i] >= 0 {
			r.Steps[i] = runSpan{Start: tl.Starts[i], End: tl.Starts[i]}
		}
	}
	for _, sg := range tl.Segments {
		switch {
		case sg.Kind == "card":
			r.Cards = append(r.Cards, runSpan{Start: sg.Start, End: sg.End, Line: sg.Line})
		case sg.Step >= 0 && sg.Step < steps:
			r.Steps[sg.Step].End = max(r.Steps[sg.Step].End, sg.End)
		}
	}
	return r
}

type takeName struct {
	Scenario string `json:"scenario"`
	Line     int    `json:"line"`
}

// step is a step of the take, where it is in the file now.
type step struct {
	Keyword string `json:"keyword"`
	Text    string `json:"text"`
	Line    int    `json:"line"`
	Status  string `json:"status"`
	// Kind is what the step talked to, in a word ("service", "database"):
	// what the window with the diagram is of. "" for a step that talked to
	// nothing.
	Kind string `json:"kind,omitempty"`
}

// cue is a cue of the file, and the step of the take it plays at: -1 for one
// that plays at the end.
type cue struct {
	demo.Cue
	Step int `json:"step"`
}

type problem struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

func run(call *core.CommandCall, opened *demo.Opened) error {
	w := &workshop{demo: opened, takes: opened.Takes()}
	w.keepOpened()
	if len(w.takes) == 0 {
		return fmt.Errorf("there is no take of %s to open: run `axx demo %s` once, and the studio opens what it made", opened.URI, call.Args[0])
	}
	// The studio shows what the file holds now, which may be something else
	// than when the demo was opened. A file that cannot be read now is read
	// with the first look at the demo.
	_ = w.take()
	w.carryOver()
	ctx, done := context.WithCancel(call.Context)
	defer done()
	mux := w.handler(done)
	// The address has a word only the studio's page knows, so that nothing
	// else on this machine changes the file.
	token := make([]byte, 12)
	_, _ = rand.Read(token)
	prefix := "/" + hex.EncodeToString(token)
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("cannot serve the studio on this machine: %w", err)
	}
	srv := &http.Server{Handler: http.StripPrefix(prefix, mux), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()
	url := "http://" + l.Addr().String() + prefix + "/"
	fmt.Fprintf(call.Stderr, "axx: the studio of %s: %s\n", opened.URI, url)
	fmt.Fprintln(call.Stderr, "axx: what you change there is written into the feature file as you change it; Ctrl+C here, or \"Close\" there, closes the studio")
	if call.Flags["no-open"] != "true" {
		demo.OpenBrowser(ctx, url)
	}
	<-ctx.Done()
	return nil
}

// handler is what the studio serves: its page, the demo's stage for the
// page's frame, and what the page asks of the studio. close is what the
// page's "Close" does.
func (w *workshop) handler(done func()) http.Handler {
	pages, _ := fs.Sub(pageFiles, "page")
	mux := http.NewServeMux()
	mux.Handle("/stage/", http.StripPrefix("/stage", w.demo.Stage(w.staged)))
	mux.HandleFunc("GET /state", func(rw http.ResponseWriter, _ *http.Request) { reply(rw, w.state(), nil) })
	// The feature file as it is now, and as it was when the studio opened.
	mux.HandleFunc("GET /file", func(rw http.ResponseWriter, _ *http.Request) {
		w.mu.Lock()
		w.keepOpened()
		now, err := os.ReadFile(w.demo.File)
		was := w.opened
		w.mu.Unlock()
		if err != nil {
			http.Error(rw, err.Error(), http.StatusInternalServerError)
			return
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(struct {
			Name string `json:"name"`
			Now  string `json:"now"`
			Was  string `json:"was"`
		}{w.demo.URI, string(now), string(was)})
	})
	mux.HandleFunc("POST /edit", func(rw http.ResponseWriter, r *http.Request) {
		var e edit
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&e); err != nil {
			reply(rw, nil, err)
			return
		}
		replyAfter(rw, w, w.edit(e))
	})
	// The takes recorded over the video: a voice, a face, a pen's strokes
	// or a pointer's, each from a moment of the video (at); moved, trimmed,
	// removed, made room for, and a voice played.
	at := func(r *http.Request, name string) float64 {
		v, _ := strconv.ParseFloat(r.URL.Query().Get(name), 64)
		return v
	}
	mux.HandleFunc("POST /takes/voice", func(rw http.ResponseWriter, r *http.Request) {
		wav, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, 64<<20))
		if err == nil {
			err = w.addVoice(at(r, "at"), wav)
		}
		replyAfter(rw, w, err)
	})
	mux.HandleFunc("POST /takes/face", func(rw http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(rw, r.Body, 256<<20)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			reply(rw, nil, err)
			return
		}
		var times []float64
		_ = json.Unmarshal([]byte(r.FormValue("times")), &times)
		replyAfter(rw, w, w.addFace(at(r, "at"), times, r.MultipartForm.File["frame"]))
	})
	mux.HandleFunc("POST /takes/strokes", func(rw http.ResponseWriter, r *http.Request) {
		var strokes []stroke
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16<<20)).Decode(&strokes); err != nil {
			reply(rw, nil, err)
			return
		}
		replyAfter(rw, w, w.addStrokes(at(r, "at"), r.URL.Query().Get("track"), strokes))
	})
	mux.HandleFunc("POST /takes/move", func(rw http.ResponseWriter, r *http.Request) {
		replyAfter(rw, w, w.moveTake(r.URL.Query().Get("id"), at(r, "at")))
	})
	mux.HandleFunc("POST /takes/trim", func(rw http.ResponseWriter, r *http.Request) {
		replyAfter(rw, w, w.trimTake(r.URL.Query().Get("id"), at(r, "from"), at(r, "to")))
	})
	mux.HandleFunc("POST /takes/hold", func(rw http.ResponseWriter, r *http.Request) {
		replyAfter(rw, w, w.holdFor(r.URL.Query().Get("id")))
	})
	mux.HandleFunc("DELETE /takes", func(rw http.ResponseWriter, r *http.Request) {
		replyAfter(rw, w, w.removeTake(r.URL.Query().Get("id")))
	})
	mux.HandleFunc("GET /takes/{file}", func(rw http.ResponseWriter, r *http.Request) {
		// A take's name is what the studio gave it: nothing else is read.
		id, ok := strings.CutSuffix(r.PathValue("file"), ".wav")
		if !ok || !takeID.MatchString(id) {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		http.ServeFile(rw, r, takeVoice(w.demo.Dir, id))
	})
	// The video, made from the same run: by this axx, run again.
	mux.HandleFunc("POST /video", func(rw http.ResponseWriter, r *http.Request) {
		w.make(r.Context())
		reply(rw, w.state(), nil)
	})
	mux.HandleFunc("GET /video.mp4", func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		file := w.video.File
		w.mu.Unlock()
		if file == "" {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Cache-Control", "no-store")
		http.ServeFile(rw, r, file)
	})
	// Several changes as one: one undo takes them back.
	mux.HandleFunc("POST /edits", func(rw http.ResponseWriter, r *http.Request) {
		var es []edit
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&es); err != nil {
			reply(rw, nil, err)
			return
		}
		replyAfter(rw, w, w.edits(es))
	})
	mux.HandleFunc("POST /undo", func(rw http.ResponseWriter, _ *http.Request) { replyAfter(rw, w, w.undo()) })
	mux.HandleFunc("POST /take", func(rw http.ResponseWriter, r *http.Request) {
		var to struct {
			Take int `json:"take"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<10)).Decode(&to); err != nil {
			reply(rw, nil, err)
			return
		}
		w.mu.Lock()
		if to.Take >= 0 && to.Take < len(w.takes) {
			w.at = to.Take
			w.version++
		}
		w.mu.Unlock()
		reply(rw, w.state(), nil)
	})
	mux.HandleFunc("POST /close", func(rw http.ResponseWriter, _ *http.Request) {
		rw.WriteHeader(http.StatusNoContent)
		done()
	})
	mux.Handle("/", http.FileServerFS(pages))
	return mux
}

// staged is what the stage plays: the take, cut with the file's cues as they
// are now.
func (w *workshop) staged() *demo.Staged {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reread()
	return w.demo.Cut(w.takes[w.at], w.row())
}

// row is which row of a Scenario Outline the take that shows is: how many of
// the takes before it ran the same steps.
func (w *workshop) row() int {
	row := 0
	lines := func(t *demo.Take) []int {
		out := make([]int, len(t.Steps))
		for i, s := range t.Steps {
			out[i] = s.Line
		}
		return out
	}
	mine := lines(w.takes[w.at])
	for _, t := range w.takes[:w.at] {
		if slices.Equal(lines(t), mine) {
			row++
		}
	}
	return row
}

// reread reads the file again where it holds something else than when it
// was read: someone may have it open in an editor too. The caller holds mu.
func (w *workshop) reread() {
	src, err := os.ReadFile(w.demo.File)
	if err != nil || bytes.Equal(src, w.read) {
		return
	}
	if script, err := w.demo.Read(src); err == nil {
		w.demo.Script, w.read = script, src
		w.version++
	}
}

// take reads the file as it is now: the demo's script is what it says, and
// the studio keeps what it holds, to tell a change by. The caller holds mu,
// or is the only one there is yet.
func (w *workshop) take() error {
	src, err := os.ReadFile(w.demo.File)
	if err != nil {
		return fmt.Errorf("cannot read the demo's feature file: %w", err)
	}
	script, err := w.demo.Read(src)
	if err != nil {
		return err
	}
	w.demo.Script, w.read = script, src
	return nil
}

func (w *workshop) state() *state {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reread()
	take, row := w.takes[w.at], w.row()
	st := &state{Feature: w.demo.URI, Size: w.demo.Settings.Size, Version: w.version, Take: w.at, Timeline: w.demo.Cut(take, row).Timeline, Names: w.demo.Names(), Undo: len(w.before), Cues: []cue{}, Problems: []problem{}}
	st.FeatureLine = w.demo.Script.FeatureLine
	st.Said = w.saidOf(st.Timeline)
	st.Run = runOf(w.demo.Uncut(take, row), len(take.Steps))
	st.Recordings = w.takesOf(st.Timeline, take)
	st.Video = w.video
	for _, t := range w.takes {
		st.Takes = append(st.Takes, takeName{Scenario: t.Scenario, Line: t.Line})
	}
	lines := w.demo.StepLines(take, row)
	for i, s := range take.Steps {
		kind := ""
		for _, x := range s.Exchanges {
			if x.Sent != nil || x.Seen != nil {
				kind = x.Kind
				break
			}
		}
		st.Steps = append(st.Steps, step{Keyword: s.Keyword, Text: s.Text, Line: lines[i], Status: s.Status, Kind: kind})
	}
	for _, c := range w.demo.Script.Cues {
		// A cue plays at the first step at or below what it belongs to.
		at := -1
		if c.Anchor != 0 {
			for i, line := range lines {
				if line >= c.Anchor {
					at = i
					break
				}
			}
		}
		st.Cues = append(st.Cues, cue{Cue: c, Step: at})
	}
	for _, p := range w.demo.Script.Problems {
		st.Problems = append(st.Problems, problem{Line: p.Line, Column: p.Column, Message: p.Message})
	}
	return st
}

// undo takes the last change back: the file is what it was before it.
func (w *workshop) undo() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.before) == 0 {
		return errors.New("there is no change to take back")
	}
	last := w.before[len(w.before)-1]
	if err := os.WriteFile(w.demo.File, last, 0o644); err != nil {
		return err
	}
	w.before = w.before[:len(w.before)-1]
	return w.reload()
}

// reload reads the file the studio just wrote. The caller holds mu.
func (w *workshop) reload() error {
	if err := w.take(); err != nil {
		return err
	}
	w.version++
	return nil
}

// replyAfter answers the studio's page after a change: with the demo as it is
// once the change is made, which is why the change comes first.
func replyAfter(rw http.ResponseWriter, w *workshop, err error) { reply(rw, w.state(), err) }

// reply answers the studio's page: what it shows now, and what went wrong
// with what it asked for, in words for the person.
func reply(rw http.ResponseWriter, st *state, err error) {
	rw.Header().Set("Content-Type", "application/json")
	out := struct {
		State *state `json:"state,omitempty"`
		Error string `json:"error,omitempty"`
	}{State: st}
	if err != nil {
		out.Error = err.Error()
		rw.WriteHeader(http.StatusUnprocessableEntity)
	}
	_ = json.NewEncoder(rw).Encode(out)
}

// keepOpened keeps the feature file as it is when it is first asked for: the
// studio asks as it opens, before anything is changed.
func (w *workshop) keepOpened() {
	w.openedRead.Do(func() { w.opened, _ = os.ReadFile(w.demo.File) })
}
