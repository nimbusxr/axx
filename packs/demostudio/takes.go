package demostudio

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"

	"github.com/nimbusxr/axx/packs/demo"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// What is recorded over a demo is takes, on four tracks: a voice, a face,
// what a pen draws and where a pointer points. Each is made at any moment of
// the video, for as long as it goes on, and each track apart from the others.
// They are the studio's, kept in the demo's folder in .axx, and never in the
// feature file: a take is tied to the step it starts in, by the step's place
// in the run, and to how far after that step begins, so that the video moves
// it with its step however the demo is told.

// The tracks.
const (
	trackVoice = "voice"
	trackFace  = "face"
	trackPen   = "pen"
	trackPoint = "point"
)

// recTake is one take. Of is the line of the scenario it is a take of (a
// run's take of it, demo.Take.Line); Step the step it starts in, by its place
// in the run (-1: before any step, from the video's start), and Offset how
// far after that step begins in the video. Seconds is how long it was
// recorded, and From and To the part of it that plays.
type recTake struct {
	ID      string   `json:"id"`
	Of      int      `json:"of"`
	Track   string   `json:"track"`
	Step    int      `json:"step"`
	Offset  float64  `json:"offset"`
	Seconds float64  `json:"seconds"`
	From    float64  `json:"from"`
	To      float64  `json:"to"`
	File    string   `json:"file,omitempty"`
	Frames  []frame  `json:"frames,omitempty"`
	Strokes []stroke `json:"strokes,omitempty"`
}

// takeID is what a take's name is: what the studio gave it, and nothing else
// is read or served.
var takeID = regexp.MustCompile(`^[0-9a-f]{12}$`)

func takesFile(dir string) string     { return filepath.Join(dir, kept, "takes.json") }
func takeDir(dir string) string       { return filepath.Join(dir, kept, "takes") }
func takeVoice(dir, id string) string { return filepath.Join(takeDir(dir), id+".wav") }

func readTakes(dir string) []recTake {
	var out []recTake
	data, err := os.ReadFile(takesFile(dir))
	if err != nil || json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

func writeTakes(dir string, ts []recTake) error {
	if err := os.MkdirAll(filepath.Join(dir, kept), 0o755); err != nil {
		return err
	}
	if ts == nil {
		ts = []recTake{}
	}
	data, _ := json.MarshalIndent(ts, "", "\t")
	return os.WriteFile(takesFile(dir), data, 0o644)
}

func newTakeID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// start is where a take starts in a video whose steps begin at starts.
func (t recTake) start(starts []float64) float64 {
	if t.Step >= 0 && t.Step < len(starts) && starts[t.Step] >= 0 {
		return starts[t.Step] + t.Offset
	}
	return t.Offset
}

// plays is how long the part of a take that plays is.
func (t recTake) plays() float64 { return max(0, t.To-t.From) }

// anchor is the step a moment of a video is in, by the steps' starts: the
// last to begin at or before it, and how far after it began.
func anchor(at float64, starts []float64) (int, float64) {
	step, from := -1, 0.0
	for i, s := range starts {
		if s >= 0 && s <= at+1e-6 && (step < 0 || s >= from) {
			step, from = i, s
		}
	}
	return step, max(0, at-from)
}

// cutNow is the video the studio shows: its timeline and the run it is of.
// The caller holds mu.
func (w *workshop) cutNow() (*demo.Timeline, *demo.Take) {
	take := w.takes[w.at]
	return w.demo.Cut(take, w.row()).Timeline, take
}

// keep adds a take made at a moment of the video, or sets one anew. The
// caller holds mu.
func (w *workshop) keep(t recTake, at float64) error {
	tl, take := w.cutNow()
	t.Of = take.Line
	t.Step, t.Offset = anchor(at, tl.Starts)
	all := slices.DeleteFunc(readTakes(w.demo.Dir), func(x recTake) bool { return x.ID == t.ID })
	all = append(all, t)
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].Of < all[j].Of || all[i].Of == all[j].Of && all[i].start(tl.Starts) < all[j].start(tl.Starts)
	})
	w.version++
	return writeTakes(w.demo.Dir, all)
}

// addVoice keeps a voice recorded from a moment of the video.
func (w *workshop) addVoice(at float64, wav []byte) error {
	sound, err := video.ReadWAV(wav)
	if err != nil {
		return fmt.Errorf("the recording is no sound the studio can read: %w", err)
	}
	if sound.Length().Seconds() < 0.2 {
		return errors.New("the recording has no sound in it: check the microphone, and record it again")
	}
	id := newTakeID()
	if err := os.MkdirAll(takeDir(w.demo.Dir), 0o755); err != nil {
		return err
	}
	// One channel, at the video's rate: what the video's sound is made of.
	one := &video.Sound{Rate: rate, Channels: 1, Samples: mono(sound)}
	if err := os.WriteFile(takeVoice(w.demo.Dir, id), one.WAV(), 0o644); err != nil {
		return err
	}
	seconds := one.Length().Seconds()
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.keep(recTake{ID: id, Track: trackVoice, Seconds: seconds, To: seconds, File: id + ".wav"}, at)
}

// addFace keeps the pictures of a face recorded from a moment of the video:
// each a JPEG, with when it was taken, from that moment.
func (w *workshop) addFace(at float64, times []float64, pictures []*multipart.FileHeader) error {
	if len(times) != len(pictures) || len(pictures) == 0 {
		return errors.New("the camera gave no pictures: check it, and record again")
	}
	id := newTakeID()
	dir := filepath.Join(takeDir(w.demo.Dir), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var frames []frame
	for i, p := range pictures {
		in, err := p.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(in, 4<<20))
		_ = in.Close()
		// A picture is a JPEG, as the studio's page makes them: nothing else
		// is kept, or served.
		if err != nil || len(data) < 3 || data[0] != 0xFF || data[1] != 0xD8 {
			_ = os.RemoveAll(dir)
			return errors.New("a picture the camera gave is no JPEG")
		}
		name := fmt.Sprintf("%04d.jpg", i)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
		frames = append(frames, frame{At: times[i], File: filepath.ToSlash(filepath.Join("takes", id, name))})
	}
	seconds := frames[len(frames)-1].At + 1.0/12
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.keep(recTake{ID: id, Track: trackFace, Seconds: seconds, To: seconds, Frames: frames}, at)
}

// addStrokes keeps what a pen drew, or where a pointer pointed, from a
// moment of the video.
func (w *workshop) addStrokes(at float64, track string, strokes []stroke) error {
	if track != trackPen && track != trackPoint {
		return fmt.Errorf("no track %q: a take of strokes is the pen's or the pointer's", track)
	}
	var good []stroke
	seconds := 0.0
	for _, st := range strokes {
		if len(st.Points) == 0 {
			continue
		}
		st.Tool = map[string]string{trackPen: "pen", trackPoint: "point"}[track]
		good = append(good, st)
		seconds = max(seconds, st.Points[len(st.Points)-1][0])
	}
	if len(good) == 0 {
		return fmt.Errorf("nothing was %s on the picture", map[string]string{trackPen: "drawn", trackPoint: "pointed at"}[track])
	}
	seconds = max(seconds, 0.2)
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.keep(recTake{ID: newTakeID(), Track: track, Seconds: seconds, To: seconds, Strokes: good}, at)
}

// takeOf is a take by its name. The caller holds mu.
func (w *workshop) takeOf(id string) (recTake, bool) {
	for _, t := range readTakes(w.demo.Dir) {
		if t.ID == id {
			return t, true
		}
	}
	return recTake{}, false
}

// moveTake has a take start at another moment of the video.
func (w *workshop) moveTake(id string, at float64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	t, ok := w.takeOf(id)
	if !ok {
		return errors.New("that recording is no longer there")
	}
	return w.keep(t, max(0, at))
}

// trimTake has the part of a take from one moment of it to another play.
func (w *workshop) trimTake(id string, from, to float64) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	t, ok := w.takeOf(id)
	if !ok {
		return errors.New("that recording is no longer there")
	}
	from, to = math.Max(0, from), math.Min(t.Seconds, to)
	if to-from < 0.1 {
		return errors.New("a recording plays a tenth of a second at the least")
	}
	tl, _ := w.cutNow()
	// Its start in the video moves with where it starts to play.
	at := t.start(tl.Starts) + (from - t.From)
	t.From, t.To = from, to
	return w.keep(t, at)
}

// removeTake takes a take out, and what it recorded.
func (w *workshop) removeTake(id string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	all := readTakes(w.demo.Dir)
	n := len(all)
	all = slices.DeleteFunc(all, func(t recTake) bool { return t.ID == id })
	if len(all) == n || !takeID.MatchString(id) {
		return errors.New("that recording is no longer there")
	}
	_ = os.Remove(takeVoice(w.demo.Dir, id))
	_ = os.RemoveAll(filepath.Join(takeDir(w.demo.Dir), id))
	w.version++
	return writeTakes(w.demo.Dir, all)
}

// stepEnd is where the picture of a step ends in a video: its last segment,
// a hold after it included. 0 for a step the video leaves out.
func stepEnd(tl *demo.Timeline, step int) float64 {
	end := 0.0
	for _, s := range tl.Segments {
		if s.Step == step && s.Kind != "card" {
			end = max(end, s.End)
		}
	}
	return end
}

// holdFor has the picture hold after the step a take is in for as long as
// the take goes on past it: a [pause] on the step's cue, which moves
// everything after it later.
func (w *workshop) holdFor(id string) error {
	w.mu.Lock()
	t, ok := w.takeOf(id)
	tl, _ := w.cutNow()
	w.mu.Unlock()
	if !ok {
		return errors.New("that recording is no longer there")
	}
	end := stepEnd(tl, t.Step)
	takeEnd := t.start(tl.Starts) + t.plays()
	if t.Step < 0 || end == 0 || takeEnd-end < 0.05 {
		return errors.New("the recording ends with its step: there is nothing to hold for")
	}
	// A hold counts from where the step's own picture ends, and the picture
	// already waits past that while its line is read: the hold is as long as
	// it takes from there to the recording's end.
	played := 0.0
	for _, s := range tl.Segments {
		if s.Step == t.Step && s.Kind == "step" {
			played = max(played, s.End)
		}
	}
	// The step's cue that holds already, or says something, or any of its
	// cues; where it has none, a cue of its own.
	w.mu.Lock()
	var cues []demo.Cue
	for _, c := range w.demo.Script.Cues {
		if w.stepOfCue(c) == t.Step && !hasCard(c) {
			cues = append(cues, c)
		}
	}
	lines := w.demo.StepLines(w.takes[w.at], w.row())
	w.mu.Unlock()
	var on *demo.Cue
	for i := range cues {
		if hasPause(cues[i]) {
			on = &cues[i]
		}
	}
	for i := range cues {
		if on == nil && cues[i].Text != "" {
			on = &cues[i]
		}
	}
	if on == nil && len(cues) > 0 {
		on = &cues[0]
	}
	held := 0.0
	if on != nil {
		for _, d := range on.Directions {
			if d.Name == "pause" && len(d.Args) == 1 {
				if v, err := parseSeconds(d.Args[0]); err == nil {
					held = v
				}
			}
		}
	}
	to := "[pause " + tenths(max(held, takeEnd-played)) + "]"
	if on == nil {
		return w.edit(edit{Above: lines[t.Step], Directions: to})
	}
	return w.edit(edit{Line: on.Line, Directions: directed(*on, "pause", to), Text: on.Text})
}

func hasCard(c demo.Cue) bool {
	return slices.ContainsFunc(c.Directions, func(d demo.Direction) bool { return d.Name == "card" })
}

func hasPause(c demo.Cue) bool {
	return slices.ContainsFunc(c.Directions, func(d demo.Direction) bool { return d.Name == "pause" })
}

func parseSeconds(word string) (float64, error) {
	var v float64
	var unit string
	if _, err := fmt.Sscanf(word, "%f%s", &v, &unit); err != nil {
		return 0, err
	}
	switch unit {
	case "s":
		return v, nil
	case "ms":
		return v / 1000, nil
	}
	return 0, fmt.Errorf("no time: %s", word)
}

// stepOfCue is the step of the run a cue plays at: the first step at or
// below what it belongs to; -1 where it plays at the end. The caller holds
// mu.
func (w *workshop) stepOfCue(c demo.Cue) int {
	if c.Anchor == 0 {
		return -1
	}
	for i, line := range w.demo.StepLines(w.takes[w.at], w.row()) {
		if line >= c.Anchor {
			return i
		}
	}
	return -1
}

// takeView is a take as the studio's page has it: where it is in the video
// as it is now, and how far it goes on past its step (Past, which a hold
// would make room for).
type takeView struct {
	ID      string  `json:"id"`
	Track   string  `json:"track"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Seconds float64 `json:"seconds"`
	From    float64 `json:"from"`
	To      float64 `json:"to"`
	File    string  `json:"file,omitempty"`
	Count   int     `json:"count,omitempty"`
	Past    float64 `json:"past,omitempty"`
}

// takesOf are the takes over a video, where they are in it. The caller
// holds mu.
func (w *workshop) takesOf(tl *demo.Timeline, take *demo.Take) []takeView {
	out := []takeView{}
	for _, t := range readTakes(w.demo.Dir) {
		if t.Of != take.Line {
			continue
		}
		start := t.start(tl.Starts)
		v := takeView{ID: t.ID, Track: t.Track, Start: start, End: start + t.plays(), Seconds: t.Seconds, From: t.From, To: t.To, File: t.File, Count: len(t.Frames) + len(t.Strokes)}
		if end := stepEnd(tl, t.Step); t.Step >= 0 && end > 0 && v.End-end > 0.05 {
			v.Past = v.End - end
		}
		out = append(out, v)
	}
	return out
}

// played is what of a take plays in a video: its face's pictures and its
// strokes in the part of it that plays, from where that part starts.
func (t recTake) played() ([]frame, []stroke) {
	var frames []frame
	for _, f := range t.Frames {
		if f.At >= t.From-1e-6 && f.At <= t.To+1e-6 {
			frames = append(frames, frame{At: f.At - t.From, File: f.File})
		}
	}
	var strokes []stroke
	for _, s := range t.Strokes {
		var pts [][3]float64
		for _, p := range s.Points {
			if p[0] >= t.From-1e-6 && p[0] <= t.To+1e-6 {
				pts = append(pts, [3]float64{p[0] - t.From, p[1], p[2]})
			}
		}
		if len(pts) > 0 {
			strokes = append(strokes, stroke{Tool: s.Tool, Points: pts})
		}
	}
	return frames, strokes
}

// carryOver makes takes of what was recorded over a demo's lines before
// takes were kept: each line's voice, face and pen, where the line starts,
// as tracks of their own. The lines' files go once they are takes.
func (w *workshop) carryOver() {
	w.mu.Lock()
	defer w.mu.Unlock()
	dir := w.demo.Dir
	if _, err := os.Stat(takesFile(dir)); err == nil {
		return
	}
	old := false
	for _, sub := range []string{"voice", "face", "pen"} {
		if _, err := os.Stat(filepath.Join(dir, kept, sub)); err == nil {
			old = true
		}
	}
	if !old {
		return
	}
	var all []recTake
	for i, take := range w.takes {
		tl := w.demo.Cut(take, 0).Timeline
		_ = i
		for _, s := range saidIn(tl) {
			step, offset := anchor(s.Start, tl.Starts)
			if data, err := os.ReadFile(voiceFile(dir, s.Text)); err == nil {
				if sound, err := video.ReadWAV(data); err == nil {
					id := newTakeID()
					if os.MkdirAll(takeDir(dir), 0o755) == nil && os.WriteFile(takeVoice(dir, id), data, 0o644) == nil {
						seconds := sound.Length().Seconds()
						all = append(all, recTake{ID: id, Of: take.Line, Track: trackVoice, Step: step, Offset: offset, Seconds: seconds, To: seconds, File: id + ".wav"})
					}
				}
			}
			if face := faceOf(dir, s.Text); len(face) > 0 {
				id := newTakeID()
				to := filepath.Join(takeDir(dir), id)
				if os.MkdirAll(takeDir(dir), 0o755) == nil && os.Rename(faceDir(dir, s.Text), to) == nil {
					for k := range face {
						face[k].File = filepath.ToSlash(filepath.Join("takes", id, filepath.Base(face[k].File)))
					}
					seconds := face[len(face)-1].At + 1.0/12
					all = append(all, recTake{ID: id, Of: take.Line, Track: trackFace, Step: step, Offset: offset, Seconds: seconds, To: seconds, Frames: face})
				}
			}
			for _, tool := range []string{"pen", "point"} {
				var strokes []stroke
				seconds := 0.0
				for _, st := range penOf(dir, s.Text) {
					if st.Tool == tool && len(st.Points) > 0 {
						strokes = append(strokes, st)
						seconds = max(seconds, st.Points[len(st.Points)-1][0])
					}
				}
				if len(strokes) > 0 {
					track := map[string]string{"pen": trackPen, "point": trackPoint}[tool]
					all = append(all, recTake{ID: newTakeID(), Of: take.Line, Track: track, Step: step, Offset: offset, Seconds: max(seconds, 0.2), To: max(seconds, 0.2), Strokes: strokes})
				}
			}
		}
	}
	if writeTakes(dir, all) == nil {
		for _, sub := range []string{"voice", "face", "pen"} {
			_ = os.RemoveAll(filepath.Join(dir, kept, sub))
		}
	}
}

// saidIn is what a cut says: its cards' words and its subtitles, each from
// when it shows.
func saidIn(tl *demo.Timeline) []said {
	var out []said
	for _, seg := range tl.Segments {
		if seg.Kind == "card" && seg.Text != "" {
			out = append(out, said{Line: seg.Line, Start: seg.Start, End: seg.End, Text: seg.Text, Card: true})
		}
	}
	for _, s := range tl.Subtitles {
		if len(s.Lines) > 0 {
			out = append(out, said{Line: s.Lines[0], Start: s.Start, End: s.End, Text: s.Text})
		}
	}
	return out
}
