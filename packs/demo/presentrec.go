package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mxschmitt/playwright-go"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"

	"github.com/nimbusxr/axx/packs/internal/video"
)

// A recording of a show, from the presenter's page: what the presenter says
// (voice), their face, what they draw on the picture (pen) and point at
// (pointer), and where the show was at each moment (its time, the time
// around it, its row and its beat), all on one clock, which starts at
// Record. It is kept beside the demo's takes, in presentations/<stamp>, and
// never in the feature file. Its video is the show as it went, at the
// presenter's pace, drawn frame by frame as a demo's video is, with the
// voice as its sound and the face, the pen and the pointer over it.

// Tracks a show records.
const (
	recVoice   = "voice"
	recFace    = "face"
	recPen     = "pen"
	recPointer = "point"
)

// LiveRecording is a recording of the show that goes on: what it records,
// and when it began, in milliseconds since 1970, for the pages' clocks.
type LiveRecording struct {
	Stamp  string   `json:"stamp"`
	Tracks []string `json:"tracks"`
	Since  int64    `json:"since"`
}

// LiveMade is the last recording of the show and its video: being made
// (Progress, from 0 to 1), made (Video, its address on the show's server)
// or not (Error).
type LiveMade struct {
	Stamp    string  `json:"stamp"`
	Seconds  float64 `json:"seconds"`
	Making   bool    `json:"making,omitempty"`
	Progress float64 `json:"progress,omitempty"`
	// Left is about how long the video takes to make yet, in seconds.
	Left     float64 `json:"left,omitempty"`
	Canceled bool    `json:"canceled,omitempty"`
	Video    string  `json:"video,omitempty"`
	File     string  `json:"file,omitempty"`
	Error    string  `json:"error,omitempty"`
	// Note is what the video lacks of what was recorded.
	Note string `json:"note,omitempty"`
}

// showSample is where the show was at a moment of a recording: At is the
// recording's clock, T the show's time, Around the time around it (the
// wind), Row its row and Beat its beat.
type showSample struct {
	At, T, Around float64
	Row, Beat     int
}

func (s showSample) MarshalJSON() ([]byte, error) {
	return json.Marshal([5]float64{s.At, s.T, s.Around, float64(s.Row), float64(s.Beat)})
}

func (s *showSample) UnmarshalJSON(data []byte) error {
	var v [5]float64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*s = showSample{At: v[0], T: v[1], Around: v[2], Row: int(v[3]), Beat: int(v[4])}
	return nil
}

// penStroke is a line drawn on the picture (pen), or a place pointed at
// (point): its points, each [when, across, down], when on the recording's
// clock and where as parts of the picture's width and height. A page sends
// a stroke as it is drawn, again and again with more of it, by its ID.
type penStroke struct {
	ID     string       `json:"id,omitempty"`
	Tool   string       `json:"tool"`
	Points [][3]float64 `json:"points"`
}

// faceFrame is a picture of the presenter's face, and when it was taken.
type faceFrame struct {
	At   float64 `json:"at"`
	File string  `json:"file"`
}

// showRec is a recording of a show, as it is kept: show.json in its folder,
// with the face's pictures, the voice (voice.wav) and what the stage played
// in each row (staged-<row>.json).
type showRec struct {
	Stamp   string       `json:"stamp"`
	Tracks  []string     `json:"tracks"`
	Since   int64        `json:"since"`
	Seconds float64      `json:"seconds"`
	Samples []showSample `json:"samples"`
	Strokes []penStroke  `json:"strokes"`
	Face    []faceFrame  `json:"face,omitempty"`
	Voice   bool         `json:"voice,omitempty"`
	// staged is what the stage played in each row, as it last was: what
	// the video draws; stagedAs is it in JSON, and stagedV how many times
	// it changed.
	staged   map[int]*Staged
	stagedAs map[int][]byte
	stagedV  map[int]int
	dir      string
	// The video is made as the recording goes, a few seconds behind it:
	// filmed is the moment it has come to, and late says that a page sent
	// something of a moment before it, which the video then lacks.
	filmed float64
	late   bool
	saved  time.Time
}

// clock is a moment of the pages' clocks (milliseconds since 1970) on the
// recording's.
func (r *showRec) clock(ms float64) float64 { return math.Max(0, (ms-float64(r.Since))/1000) }

// save writes the recording into its folder.
func (r *showRec) save() error {
	r.saved = time.Now()
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(r.dir, "show.json"), data, 0o644); err != nil {
		return err
	}
	for row, st := range r.staged {
		data := r.stagedAs[row]
		if data == nil {
			if data, err = json.Marshal(st); err != nil {
				return err
			}
		}
		if err := os.WriteFile(filepath.Join(r.dir, "staged-"+strconv.Itoa(row)+".json"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// stage keeps what the stage plays in a row, when it is another than it
// was.
func (r *showRec) stage(row int, st *Staged) {
	data, err := json.Marshal(st)
	if err != nil || bytes.Equal(data, r.stagedAs[row]) {
		return
	}
	if r.stagedAs == nil {
		r.stagedAs, r.stagedV = map[int][]byte{}, map[int]int{}
	}
	r.staged[row], r.stagedAs[row] = st, data
	r.stagedV[row]++
}

// came notes what a page sent of a moment of the recording: one the video
// has drawn already lacks it.
func (r *showRec) came(at float64) {
	if at < r.filmed {
		r.late = true
	}
}

// at is where the show was at a moment of the recording: the last sample at
// or before it, with the time around it gone on since.
func (r *showRec) at(w float64) showSample {
	if len(r.Samples) == 0 {
		return showSample{At: w}
	}
	i := sort.Search(len(r.Samples), func(i int) bool { return r.Samples[i].At > w }) - 1
	if i < 0 {
		i = 0
	}
	s := r.Samples[i]
	s.Around += math.Max(0, w-s.At)
	return s
}

// filmed is a show's stage as a video draws it: no show of its own to
// follow, and what it marks.
func filmed(st *Staged) *Staged {
	out := *st
	out.Live = nil
	return &out
}

// recordRoutes serves what the show's pages record.
func (sh *show) recordRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /record/start", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Tracks []string `json:"tracks"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tracks) == 0 {
			http.Error(w, "say what to record: voice, face, pen or point", http.StatusBadRequest)
			return
		}
		rec, err := sh.startRecording(body.Tracks)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		writeJSON(w, map[string]any{"stamp": rec.Stamp, "since": rec.Since})
	})
	// The presenter's face on the show, recorded or not.
	mux.HandleFunc("POST /face/{on}", func(w http.ResponseWriter, r *http.Request) {
		on := r.PathValue("on") == "on"
		sh.mu.Lock()
		if sh.face != on {
			sh.face = on
			sh.changed() // under mu, as changed asks
		}
		sh.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /record/stop", func(w http.ResponseWriter, _ *http.Request) {
		rec := sh.stopRecording()
		if rec == nil {
			http.Error(w, "nothing is recording", http.StatusConflict)
			return
		}
		writeJSON(w, map[string]any{"stamp": rec.Stamp, "seconds": rec.Seconds})
	})
	// Where the show was, from the audience's page, many times a second:
	// [ms, t, around, row, beat].
	mux.HandleFunc("POST /record/show", func(w http.ResponseWriter, r *http.Request) {
		var samples [][5]float64
		if err := json.NewDecoder(r.Body).Decode(&samples); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(samples) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// What is kept is never changed, only replaced: the video's making
		// reads it as it was.
		sh.recorded(r.URL.Query().Get("stamp"), func(rec *showRec) {
			next := slices.Clip(rec.Samples)
			for _, s := range samples {
				at := rec.clock(s[0])
				rec.came(at)
				next = append(next, showSample{At: at, T: s[1], Around: s[2], Row: int(s[3]), Beat: int(s[4])})
			}
			sort.SliceStable(next, func(i, j int) bool { return next[i].At < next[j].At })
			rec.Samples = next
		})
		w.WriteHeader(http.StatusNoContent)
	})
	// What was drawn or pointed at, with its points' times on the pages'
	// clocks: a stroke as it is drawn, by its ID, and once it is done.
	mux.HandleFunc("POST /record/strokes", func(w http.ResponseWriter, r *http.Request) {
		var strokes []penStroke
		if err := json.NewDecoder(r.Body).Decode(&strokes); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sh.recorded(r.URL.Query().Get("stamp"), func(rec *showRec) {
			next := slices.Clone(rec.Strokes)
			for _, s := range strokes {
				if (s.Tool != recPen && s.Tool != recPointer) || len(s.Points) == 0 {
					continue
				}
				for i := range s.Points {
					s.Points[i][0] = rec.clock(s.Points[i][0])
				}
				k := -1
				if s.ID != "" {
					k = slices.IndexFunc(next, func(o penStroke) bool { return o.ID == s.ID })
				}
				had := 0
				if k >= 0 {
					had = min(len(next[k].Points), len(s.Points))
				}
				for _, p := range s.Points[had:] {
					rec.came(p[0])
				}
				if k >= 0 {
					next[k] = s
				} else {
					next = append(next, s)
				}
			}
			rec.Strokes = next
		})
		w.WriteHeader(http.StatusNoContent)
	})
	// The voice, as a WAV file that began at begin (ms): what was before it
	// is silence.
	mux.HandleFunc("POST /record/voice", func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 2<<30))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		sound, err := video.ReadWAV(data)
		if err != nil {
			http.Error(w, "the voice is no WAV file: "+err.Error(), http.StatusBadRequest)
			return
		}
		begin, _ := strconv.ParseFloat(r.URL.Query().Get("begin"), 64)
		var failed error
		sh.recorded(r.URL.Query().Get("stamp"), func(rec *showRec) {
			lead := int(rec.clock(begin)*float64(sound.Rate)) * sound.Channels
			sound.Samples = append(make([]int16, lead), sound.Samples...)
			failed = os.WriteFile(filepath.Join(rec.dir, "voice.wav"), sound.WAV(), 0o644)
			rec.Voice = failed == nil
		})
		if failed != nil {
			http.Error(w, failed.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// The face: pictures, and when each was taken (ms).
	mux.HandleFunc("POST /record/face", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var times []float64
		if err := json.Unmarshal([]byte(r.FormValue("times")), &times); err != nil {
			http.Error(w, "the face's times: "+err.Error(), http.StatusBadRequest)
			return
		}
		files := r.MultipartForm.File["frame"]
		var failed error
		sh.recorded(r.URL.Query().Get("stamp"), func(rec *showRec) {
			face := filepath.Join(rec.dir, "face")
			if failed = os.MkdirAll(face, 0o755); failed != nil {
				return
			}
			// Kept in the order they were taken: two pages may take them.
			next := slices.Clip(rec.Face)
			defer func() {
				if len(next) > len(rec.Face) {
					sort.SliceStable(next, func(i, j int) bool { return next[i].At < next[j].At })
					rec.Face = next
				}
			}()
			for i, fh := range files {
				if i >= len(times) {
					break
				}
				f, err := fh.Open()
				if err != nil {
					failed = err
					return
				}
				data, err := io.ReadAll(f)
				_ = f.Close()
				if err != nil {
					failed = err
					return
				}
				name := fmt.Sprintf("%05d.jpg", len(next))
				if failed = os.WriteFile(filepath.Join(face, name), data, 0o644); failed != nil {
					return
				}
				at := rec.clock(times[i])
				rec.came(at)
				next = append(next, faceFrame{At: at, File: name})
			}
		})
		if failed != nil {
			http.Error(w, failed.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// Its video, made from what was recorded, and then served.
	mux.HandleFunc("POST /record/video", func(w http.ResponseWriter, r *http.Request) {
		if err := sh.makeVideo(r.URL.Query().Get("stamp")); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	// How the video goes, for the presenter's page once the show is over
	// and tells it no more; cancel stops it, and close says the page is done.
	mux.HandleFunc("GET /record/made", func(w http.ResponseWriter, _ *http.Request) {
		sh.mu.Lock()
		sh.looked = time.Now()
		var made *LiveMade
		if sh.made != nil && sh.recording == nil {
			m := *sh.made
			made = &m
		}
		sh.mu.Unlock()
		writeJSON(w, made)
	})
	mux.HandleFunc("POST /record/cancel", func(w http.ResponseWriter, _ *http.Request) {
		sh.mu.Lock()
		if sh.cancelMaking != nil {
			sh.cancelMaking()
		}
		sh.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /record/close", func(w http.ResponseWriter, _ *http.Request) {
		sh.closeOnce.Do(func() { close(sh.closed) })
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /record/video/{stamp}", func(w http.ResponseWriter, r *http.Request) {
		file := sh.videoOf(r.PathValue("stamp"))
		if file == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeFile(w, r, file)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// startRecording begins a recording of the show.
func (sh *show) startRecording(tracks []string) (*showRec, error) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.recording != nil {
		return nil, errors.New("the show is recording already")
	}
	if sh.made != nil && sh.made.Making {
		return nil, errors.New("the last recording's video is being made")
	}
	var keep []string
	for _, t := range tracks {
		if slices.Contains([]string{recVoice, recFace, recPen, recPointer}, t) && !slices.Contains(keep, t) {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		return nil, errors.New("say what to record: voice, face, pen or point")
	}
	at := stamp()
	rec := &showRec{
		Stamp: at, Tracks: keep, Since: time.Now().UnixMilli(), Samples: []showSample{}, Strokes: []penStroke{},
		staged: map[int]*Staged{}, stagedAs: map[int][]byte{}, stagedV: map[int]int{}, dir: filepath.Join(sh.dir, "presentations", at),
	}
	if err := os.MkdirAll(rec.dir, 0o755); err != nil {
		return nil, err
	}
	sh.recording = rec
	sh.recs = append(sh.recs, rec)
	// Its video is made as it records, a few seconds behind it: once it
	// stops, only those seconds are left to make.
	sh.film(rec, true)
	sh.changed()
	return rec, nil
}

// stopRecording ends the recording, and keeps it: what the pages send of it
// after (the voice, the face, the last samples) is kept with it too.
func (sh *show) stopRecording() *showRec {
	sh.mu.Lock()
	rec := sh.recording
	if rec == nil {
		sh.mu.Unlock()
		return nil
	}
	rec.Seconds = rec.clock(float64(time.Now().UnixMilli()))
	sh.recording = nil
	if sh.made == nil || sh.made.Stamp != rec.Stamp {
		sh.made = &LiveMade{Stamp: rec.Stamp}
	}
	sh.made.Seconds = rec.Seconds
	making := sh.made.Making
	_ = rec.save()
	sh.changed()
	sh.mu.Unlock()
	if making && sh.said != nil {
		fmt.Fprintf(sh.said, "axx: the recording is kept (%.0f seconds of it); its video, made as it recorded, is being finished: the presenter's page shows how far it is, and can cancel it\n", rec.Seconds)
	}
	return rec
}

// recorded changes the recording stamp names (the one that goes on where
// it names none), what the stage plays in the row the show is in with it,
// and keeps it.
func (sh *show) recorded(at string, change func(*showRec)) {
	st := sh.staged()
	sh.mu.Lock()
	defer sh.mu.Unlock()
	var rec *showRec
	for _, r := range sh.recs {
		if r.Stamp == at || at == "" && r == sh.recording {
			rec = r
		}
	}
	if rec == nil {
		return
	}
	change(rec)
	if rec == sh.recording && st.Live != nil {
		rec.stage(st.Live.Row, filmed(st))
	}
	// Kept every few seconds as it goes, and each time after it stopped.
	if rec != sh.recording || time.Since(rec.saved) > 5*time.Second {
		_ = rec.save()
	}
}

// videoOf is the file of a recording's video, once it is made.
func (sh *show) videoOf(at string) string {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if sh.made == nil || sh.made.Stamp != at || sh.made.File == "" {
		return ""
	}
	return sh.made.File
}

// makeVideo makes a recording's video again, from all that was recorded:
// one that was canceled, or that the show did not make as it recorded.
func (sh *show) makeVideo(at string) error {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	var rec *showRec
	for _, r := range sh.recs {
		if r.Stamp == at && r != sh.recording {
			rec = r
		}
	}
	switch {
	case rec == nil:
		return fmt.Errorf("there is no recording %q to make a video of: stop the recording first", at)
	case sh.made != nil && sh.made.Making:
		return errors.New("a video is being made already")
	case sh.made != nil && sh.made.Stamp == at && sh.made.File != "":
		return nil
	case len(rec.Samples) == 0 || len(rec.staged) == 0:
		return errNothingOfTheShow
	}
	sh.film(rec, false)
	return nil
}

var errNothingOfTheShow = errors.New("the recording has nothing of the show: the audience's page was not open while it recorded")

// film makes a recording's video, in the background, with sh.mu held: as
// it records (live), a few seconds behind it, or of all that was recorded.
// The show's pages follow how far it is once the recording is over.
func (sh *show) film(rec *showRec, live bool) {
	out := filepath.Join(sh.dir, "presentation-"+rec.Stamp+".mp4")
	made := &LiveMade{Stamp: rec.Stamp, Seconds: rec.Seconds, Making: true}
	sh.made = made
	base := sh.ctx
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithCancel(base)
	sh.cancelMaking = cancel
	sh.making.Add(1)
	sh.changed()
	if !live && sh.said != nil {
		fmt.Fprintf(sh.said, "axx: making the video of the presentation (%.0f seconds of it); the presenter's page shows how far it is, and can cancel it\n", rec.Seconds)
	}
	go func() {
		defer sh.making.Done()
		defer cancel()
		// How far it is, and how long it takes yet, once the recording is
		// over: for as long as it took for as far as it came since.
		var began, last time.Time
		from := 0.0
		progress := func(at float64) {
			sh.mu.Lock()
			defer sh.mu.Unlock()
			if rec.Seconds <= 0 {
				return
			}
			p := at / rec.Seconds
			if began.IsZero() {
				began, from = time.Now(), p
			}
			if time.Since(last) < 250*time.Millisecond {
				return
			}
			last = time.Now()
			made.Progress = p
			if p-from > 0.02 {
				made.Left = math.Round(time.Since(began).Seconds() * (1 - p) / (p - from))
			}
			sh.changed()
		}
		opt := filmOptions{lock: &sh.mu, live: live, progress: progress}
		err := filmPresentation(ctx, sh.projectDir, sh.st, rec, out, opt)
		sh.mu.Lock()
		late := rec.late
		rec.late = false
		if err == nil && late {
			made.Progress, made.Left = 0, 0
			began = time.Time{}
		}
		sh.mu.Unlock()
		if err == nil && late {
			// A page sent something of a moment the video had drawn: it is
			// made again, from all that was recorded.
			if sh.said != nil {
				fmt.Fprintln(sh.said, "axx: some of what was recorded came after the video had passed it: the video is made again from the start, with all of it")
			}
			opt.live = false
			err = filmPresentation(ctx, sh.projectDir, sh.st, rec, out, opt)
		}
		canceled := err != nil && ctx.Err() != nil && base.Err() == nil
		sh.mu.Lock()
		made.Making, made.Progress, made.Left = false, 1, 0
		if sh.made == made {
			sh.cancelMaking = nil
		}
		switch {
		case canceled:
			made.Progress, made.Canceled = 0, true
			_ = os.Remove(out)
		case err != nil:
			made.Error = err.Error()
		default:
			made.File, made.Video = out, "record/video/"+rec.Stamp
			if slices.Contains(rec.Tracks, recVoice) && !rec.Voice {
				made.Note = "The voice did not come from the presenter's page: the video has no sound."
			}
		}
		_ = rec.save()
		note := made.Note
		sh.changed()
		sh.mu.Unlock()
		if sh.said != nil {
			switch {
			case canceled:
				fmt.Fprintf(sh.said, "axx: the presentation's video is canceled; what was recorded is kept in %s\n", rec.dir)
			case err != nil:
				fmt.Fprintf(sh.said, "axx: the presentation's video was not made: %v\n", err)
			default:
				if note != "" {
					fmt.Fprintf(sh.said, "axx: %s\n", note)
				}
				fmt.Fprintf(sh.said, "axx: the presentation's video: %s\n", out)
			}
		}
	}()
}

// filmOptions are how a recording's video is made.
type filmOptions struct {
	// lock keeps the recording while the show's pages add to it.
	lock sync.Locker
	// live follows a recording as it goes, behind it by as long as what
	// the pages send of a moment takes to come (behind).
	live bool
	// progress is told the moments the video has come to, on the
	// recording's clock.
	progress func(at float64)
	// pages is how many pages of the stage draw its frames, each in a
	// browser of its own: a picture takes a page longer than a frame lasts.
	pages int
}

// behind is how far a video made as it records follows the recording: by
// then, what the pages send of a moment (where the show was, the face, a
// stroke) has come.
const behind = 2.0

// afterStop is how far a video made as it records stays behind the
// recording once it stops, and stopWait how long at most it waits then for
// the last of where the show was: the pages send what they have at once.
const (
	afterStop = 0.5
	stopWait  = 1.5
)

// voiceWait is how long a video made as it records waits, once the
// recording is over, for the voice, which the presenter's page sends then.
const voiceWait = 30.0

// filmPresentation makes a recording's video: the show as it went, a frame
// at a time at the video's rate, with the face, the pen and the pointer
// drawn over it, and the voice as its sound. Several pages of the stage
// draw the frames at once, and the video takes them in their order.
func filmPresentation(ctx context.Context, projectDir string, st Settings, rec *showRec, out string, opt filmOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	lock := opt.lock
	if lock == nil {
		lock = &sync.Mutex{}
	}
	pages := opt.pages
	if pages <= 0 {
		pages = min(3, max(1, runtime.NumCPU()/3))
	}
	width, height, scale := st.size()
	w, h := int(float64(width)*scale), int(float64(height)*scale)
	fps := float64(st.fps())
	enc, err := video.NewEncoderOf(w, h, fps, video.ScreenQuality)
	if err != nil {
		return err
	}
	defer enc.Close()

	// The recording as it stood when last looked at: what the pages added
	// since is in the next look. What the stage played in each row, in a
	// copy of its own for the pages, which follow it as it changes.
	view := &showRec{dir: rec.dir}
	type rowStage struct {
		staged  *Staged
		version int
	}
	stages := map[int]rowStage{}
	var seconds float64
	look := func() (ready float64, over bool) {
		lock.Lock()
		defer lock.Unlock()
		view.Since, view.Tracks, view.Samples, view.Strokes, view.Face, view.Voice = rec.Since, rec.Tracks, rec.Samples, rec.Strokes, rec.Face, rec.Voice
		for row, s := range rec.staged {
			version := rec.stagedV[row]
			if had, ok := stages[row]; ok && had.version == version {
				continue
			}
			data := rec.stagedAs[row]
			if data == nil {
				data, _ = json.Marshal(s)
			}
			var own Staged
			if json.Unmarshal(data, &own) == nil {
				stages[row] = rowStage{&own, version}
			}
		}
		seconds = rec.Seconds
		if !opt.live {
			return seconds, true
		}
		now := rec.clock(float64(time.Now().UnixMilli()))
		if seconds <= 0 {
			// Where the show was is known up to the last sample.
			if n := len(rec.Samples); n > 0 {
				return min(now-behind, rec.Samples[n-1].At), false
			}
			return -1, false
		}
		// Once it is over, the pages send what they had at once: the last
		// of where the show was, which the video waits for (a page that is
		// gone sends nothing), and the face's last pictures and strokes.
		ready = min(seconds, now-afterStop)
		if n := len(rec.Samples); now-seconds < stopWait && (n == 0 || rec.Samples[n-1].At < seconds-0.05) {
			if n == 0 {
				return -1, false
			}
			ready = min(ready, rec.Samples[n-1].At)
		}
		return ready, ready >= seconds
	}
	stageOf := func(row int) (rowStage, int, bool) {
		if s, ok := stages[row]; ok {
			return s, row, true
		}
		// A row the pages said nothing of: the first that is.
		rows := slices.Sorted(maps.Keys(stages))
		if len(rows) == 0 {
			return rowStage{}, 0, false
		}
		return stages[rows[0]], rows[0], true
	}

	// The pages: each draws the frames it is given, and says what it drew,
	// with a sum of its picture, so that a frame of the picture before is
	// known as one.
	type job struct {
		n, row int
		t      float64
		around float64
		stage  rowStage
	}
	type shot struct {
		n   int
		img image.Image
		sum uint64
		err error
	}
	jobs := make(chan job)
	shots := make(chan shot, 2*pages)
	pctx, stopPages := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		stopPages()
		close(jobs)
		wg.Wait()
	}()
	seed := maphash.MakeSeed()
	for range pages {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var s *studio
			defer func() {
				if s != nil {
					s.close()
				}
			}()
			var cur atomic.Pointer[Staged]
			row, version := -1, -1
			var last image.Image
			var sum uint64
			say := func(x shot) {
				select {
				case shots <- x:
				case <-pctx.Done():
				}
			}
			for j := range jobs {
				if pctx.Err() != nil {
					continue
				}
				var err error
				switch {
				case s == nil || j.row != row:
					if s != nil {
						s.close()
						s = nil
					}
					cur.Store(j.stage.staged)
					if s, err = openStudioOf(pctx, projectDir, st, cur.Load); err != nil {
						s = nil
						say(shot{n: j.n, err: err})
						continue
					}
					row, version, last = j.row, j.stage.version, nil
				case j.stage.version != version:
					// The show's run went on: the stage plays what it has now.
					cur.Store(j.stage.staged)
					if _, err = s.page.Evaluate(`async () => { await axxStage.update(await (await fetch('demo.json')).json()); }`); err != nil {
						say(shot{n: j.n, err: fmt.Errorf("the show's stage did not take what the run did since: %w", err)})
						continue
					}
					version = j.stage.version
				}
				changed, err := s.page.Evaluate(`([t, around]) => { axxStage.seek(t, around); return axxStage.changed(); }`, []any{j.t, j.around})
				if err != nil {
					say(shot{n: j.n, err: fmt.Errorf("the show's stage failed at %.1fs of the recording: %w", float64(j.n)/fps, err)})
					continue
				}
				if c, _ := changed.(bool); c || last == nil {
					raw, err := s.page.Screenshot(playwright.PageScreenshotOptions{Type: playwright.ScreenshotTypePng})
					if err != nil {
						say(shot{n: j.n, err: fmt.Errorf("no picture of the stage: %w", err)})
						continue
					}
					sum = maphash.Bytes(seed, raw)
					if last, err = png.Decode(bytes.NewReader(raw)); err != nil {
						say(shot{n: j.n, err: fmt.Errorf("no picture of the stage: %w", err)})
						continue
					}
				}
				say(shot{n: j.n, img: last, sum: sum})
			}
		}()
	}

	over := newPresenter(view, w, h)
	next, want, inflight := 0, 0, 0
	pending := map[int]shot{}
	frames := -1
	var sum uint64
	seen := ""
	for {
		ready, all := look()
		if all && frames < 0 {
			if len(view.Samples) == 0 || len(stages) == 0 {
				return errNothingOfTheShow
			}
			frames = int(seconds*fps) + 1
		}
		// The frames whose moment has all it shows: to the pages.
		for inflight < 2*pages && (frames < 0 || next < frames) && float64(next)/fps <= ready {
			at := float64(next) / fps
			where := view.at(at)
			stage, row, ok := stageOf(where.Row)
			if !ok {
				break
			}
			select {
			case jobs <- job{n: next, row: row, t: where.T, around: where.Around, stage: stage}:
			case <-ctx.Done():
				return ctx.Err()
			}
			inflight++
			next++
			lock.Lock()
			rec.filmed = at
			lock.Unlock()
		}
		if frames >= 0 && want >= frames {
			break
		}
		select {
		case s := <-shots:
			inflight--
			if s.err != nil {
				return s.err
			}
			pending[s.n] = s
		case <-time.After(40 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
		// Into the video in their order. A frame where nothing changed, of
		// the show or of the presenter, is the frame before, again.
		for {
			s, ok := pending[want]
			if !ok {
				break
			}
			delete(pending, want)
			at := float64(want) / fps
			where := view.at(at)
			key := over.seen(at, where)
			if want == 0 || s.sum != sum || key != seen {
				if err := enc.Encode(over.draw(s.img, at, where), time.Duration(at*float64(time.Second))); err != nil {
					return err
				}
			}
			sum, seen = s.sum, key
			want++
			if opt.progress != nil {
				opt.progress(at)
			}
		}
	}
	// The voice comes from the presenter's page once the recording is over.
	if opt.live && slices.Contains(view.Tracks, recVoice) {
		for !view.Voice && view.clock(float64(time.Now().UnixMilli()))-seconds < voiceWait {
			select {
			case <-time.After(100 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
			look()
		}
	}
	length := time.Duration(seconds * float64(time.Second))
	clip := enc.Finish(length)
	var sound *video.Sound
	if view.Voice {
		data, err := os.ReadFile(filepath.Join(rec.dir, "voice.wav"))
		if err == nil {
			if sound, err = video.ReadWAV(data); err != nil {
				return fmt.Errorf("the recording's voice: %w", err)
			}
			sound.Fit(length)
		}
	}
	return writeFilm(out, clip, sound, nil)
}

// presenter draws what was recorded of the presenter over the show's
// picture: their face in a circle at the bottom right, what they drew, and
// where they pointed. What it draws is kept from frame to frame: the pen's
// strokes as a layer that grows as they are drawn, each face picture in its
// circle once.
type presenter struct {
	rec  *showRec
	w, h int
	ink  color.NRGBA
	// The pen's layer, of the beat it is of (row, beat), how many points of
	// each stroke are on it, and where on it there is anything.
	layer      *image.RGBA
	layerOf    [2]int
	layerDrawn map[int]int
	layerBox   image.Rectangle
	// The face's circles, by picture, and where they stand.
	circles map[string]*image.RGBA
	ring    *image.RGBA
	place   image.Rectangle
}

func newPresenter(rec *showRec, w, h int) *presenter {
	return &presenter{rec: rec, w: w, h: h, ink: color.NRGBA{R: 0xc0, G: 0x4a, B: 0x3d, A: 0xff}, circles: map[string]*image.RGBA{}, layerOf: [2]int{-1, -1}}
}

// seen is what of the presenter shows at a moment: the face's picture, how
// many of the pen's points, and where the pointer is. A frame where the
// show's picture and this are as they were is the frame before, again.
func (p *presenter) seen(at float64, where showSample) string {
	var b []byte
	if f := p.faceFrameAt(at); f != "" {
		b = append(b, f...)
	}
	for k, s := range p.rec.Strokes {
		if len(s.Points) == 0 || s.Points[0][0] > at {
			continue
		}
		n := sort.Search(len(s.Points), func(i int) bool { return s.Points[i][0] > at })
		switch s.Tool {
		case recPen:
			if from := p.rec.at(s.Points[0][0]); from.Row == where.Row && from.Beat == where.Beat {
				b = fmt.Appendf(b, "|p%d:%d", k, n)
			}
		case recPointer:
			if at <= s.Points[len(s.Points)-1][0]+0.3 {
				b = fmt.Appendf(b, "|o%d:%d", k, n)
			}
		}
	}
	return string(b)
}

// draw is the picture at a moment of the recording, with what was recorded
// over it then.
func (p *presenter) draw(base image.Image, at float64, where showSample) image.Image {
	bb := base.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bb.Dx(), bb.Dy()))
	draw.Draw(out, out.Bounds(), base, bb.Min, draw.Src)
	unit := math.Min(float64(out.Bounds().Dx()), float64(out.Bounds().Dy()))
	// What was drawn stays while the show is at the beat it was drawn at.
	if p.layer == nil || p.layer.Bounds() != out.Bounds() || p.layerOf != [2]int{where.Row, where.Beat} {
		p.layer = image.NewRGBA(out.Bounds())
		p.layerOf, p.layerDrawn, p.layerBox = [2]int{where.Row, where.Beat}, map[int]int{}, image.Rectangle{}
	}
	for k, s := range p.rec.Strokes {
		if s.Tool != recPen || len(s.Points) == 0 || s.Points[0][0] > at {
			continue
		}
		if from := p.rec.at(s.Points[0][0]); from.Row != where.Row || from.Beat != where.Beat {
			continue
		}
		n := sort.Search(len(s.Points), func(i int) bool { return s.Points[i][0] > at })
		if done := p.layerDrawn[k]; n > done {
			// Only what is new of it, from the point before.
			p.layerBox = p.layerBox.Union(p.line(p.layer, s.Points[max(0, done-1):n], unit*0.0055))
			p.layerDrawn[k] = n
		}
	}
	if !p.layerBox.Empty() {
		draw.Draw(out, p.layerBox, p.layer, p.layerBox.Min, draw.Over)
	}
	// A place pointed at shows while it is pointed at, and a moment after.
	for _, s := range p.rec.Strokes {
		if s.Tool != recPointer || len(s.Points) == 0 || s.Points[0][0] > at || at > s.Points[len(s.Points)-1][0]+0.3 {
			continue
		}
		n := sort.Search(len(s.Points), func(i int) bool { return s.Points[i][0] > at })
		last := s.Points[max(0, n-1)]
		x, y := last[1]*float64(out.Bounds().Dx()), last[2]*float64(out.Bounds().Dy())
		halo := p.ink
		halo.A = 0x55
		dot(out, x, y, unit*0.022, halo)
		dot(out, x, y, unit*0.009, p.ink)
	}
	// The face, in a circle at the bottom right, as it was then.
	if name := p.faceFrameAt(at); name != "" {
		if c := p.circleOf(name, out.Bounds(), unit); c != nil {
			draw.Draw(out, p.place.Inset(-p.ringWidth(unit)), p.ring, image.Point{}, draw.Over)
			draw.Draw(out, p.place, c, image.Point{}, draw.Over)
		}
	}
	return out
}

func (p *presenter) ringWidth(unit float64) int { return max(1, int(math.Round(unit*0.004))) }

// faceFrameAt is the face's picture at a moment: the last taken before it,
// where the camera was recording then.
func (p *presenter) faceFrameAt(at float64) string {
	frames := p.rec.Face
	i := sort.Search(len(frames), func(i int) bool { return frames[i].At > at }) - 1
	if i < 0 || at-frames[i].At > 1 {
		return ""
	}
	return frames[i].File
}

// circleOf is a face's picture in its circle, as large as it shows: made
// once for each picture.
func (p *presenter) circleOf(name string, frame image.Rectangle, unit float64) *image.RGBA {
	if c, ok := p.circles[name]; ok {
		return c
	}
	d, margin := int(unit*0.22), int(unit*0.035)
	p.place = image.Rect(frame.Dx()-d-margin, frame.Dy()-d-margin, frame.Dx()-margin, frame.Dy()-margin)
	if p.ring == nil {
		rw := p.ringWidth(unit)
		p.ring = image.NewRGBA(image.Rect(0, 0, d+2*rw, d+2*rw))
		dot(p.ring, float64(d+2*rw)/2, float64(d+2*rw)/2, float64(d)/2+float64(rw), color.NRGBA{R: 0x1a, G: 0x1a, B: 0x1c, A: 0xff})
	}
	f, err := os.Open(filepath.Join(p.rec.dir, "face", name))
	if err != nil {
		p.circles[name] = nil
		return nil
	}
	face, err := jpeg.Decode(f)
	_ = f.Close()
	if err != nil {
		p.circles[name] = nil
		return nil
	}
	fb := face.Bounds()
	side := min(fb.Dx(), fb.Dy())
	src := image.Rect(fb.Min.X+(fb.Dx()-side)/2, fb.Min.Y+(fb.Dy()-side)/2, fb.Min.X+(fb.Dx()-side)/2+side, fb.Min.Y+(fb.Dy()-side)/2+side)
	scaled := image.NewRGBA(image.Rect(0, 0, d, d))
	xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), face, src, xdraw.Src, nil)
	mask := image.NewAlpha(image.Rect(0, 0, d, d))
	z := vector.NewRasterizer(d, d)
	circle(z, float32(d)/2, float32(d)/2, float32(d)/2)
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	c := image.NewRGBA(image.Rect(0, 0, d, d))
	draw.DrawMask(c, c.Bounds(), scaled, image.Point{}, mask, image.Point{}, draw.Src)
	// Only the last few are kept: a face goes on, picture after picture.
	if len(p.circles) > 24 {
		clear(p.circles)
	}
	p.circles[name] = c
	return c
}

// line draws a stroke through points, each [when, across, down], as thick
// as width, with round ends and joins, and says where it drew.
func (p *presenter) line(dst *image.RGBA, points [][3]float64, width float64) image.Rectangle {
	var box image.Rectangle
	b := dst.Bounds()
	xy := func(pt [3]float64) (float64, float64) { return pt[1] * float64(b.Dx()), pt[2] * float64(b.Dy()) }
	r := width / 2
	for i, pt := range points {
		x, y := xy(pt)
		box = box.Union(dot(dst, x, y, r, p.ink))
		if i == 0 {
			continue
		}
		x0, y0 := xy(points[i-1])
		dx, dy := x-x0, y-y0
		l := math.Hypot(dx, dy)
		if l < 0.01 {
			continue
		}
		nx, ny := -dy/l*r, dx/l*r
		quad := [][2]float64{{x0 + nx, y0 + ny}, {x + nx, y + ny}, {x - nx, y - ny}, {x0 - nx, y0 - ny}}
		box = box.Union(paint(dst, p.ink, quad, nil))
	}
	return box
}

// dot draws a filled circle, and says where it drew.
func dot(dst *image.RGBA, x, y, r float64, c color.Color) image.Rectangle {
	return paint(dst, c, nil, &[3]float64{x, y, r})
}

// paint draws a polygon, or a circle ([x, y, r]), over only the part of dst
// it covers, and says which.
func paint(dst *image.RGBA, c color.Color, poly [][2]float64, round *[3]float64) image.Rectangle {
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	if round != nil {
		minX, minY, maxX, maxY = round[0]-round[2], round[1]-round[2], round[0]+round[2], round[1]+round[2]
	}
	for _, q := range poly {
		minX, minY, maxX, maxY = math.Min(minX, q[0]), math.Min(minY, q[1]), math.Max(maxX, q[0]), math.Max(maxY, q[1])
	}
	box := image.Rect(int(math.Floor(minX))-1, int(math.Floor(minY))-1, int(math.Ceil(maxX))+1, int(math.Ceil(maxY))+1).Intersect(dst.Bounds())
	if box.Empty() {
		return image.Rectangle{}
	}
	ox, oy := float64(box.Min.X), float64(box.Min.Y)
	z := vector.NewRasterizer(box.Dx(), box.Dy())
	if round != nil {
		circle(z, float32(round[0]-ox), float32(round[1]-oy), float32(round[2]))
	} else {
		for i, q := range poly {
			if i == 0 {
				z.MoveTo(float32(q[0]-ox), float32(q[1]-oy))
			} else {
				z.LineTo(float32(q[0]-ox), float32(q[1]-oy))
			}
		}
		z.ClosePath()
	}
	z.Draw(dst, box, image.NewUniform(c), image.Point{})
	return box
}

// circle adds a circle to a rasterizer's path, of four cubic curves.
func circle(z *vector.Rasterizer, cx, cy, r float32) {
	const k = 0.5522848
	z.MoveTo(cx+r, cy)
	z.CubeTo(cx+r, cy+k*r, cx+k*r, cy+r, cx, cy+r)
	z.CubeTo(cx-k*r, cy+r, cx-r, cy+k*r, cx-r, cy)
	z.CubeTo(cx-r, cy-k*r, cx-k*r, cy-r, cx, cy-r)
	z.CubeTo(cx+k*r, cy-r, cx+r, cy-k*r, cx+r, cy)
	z.ClosePath()
}
