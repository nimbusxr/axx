package demostudio

import (
	"bytes"
	"context"
	"math"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nimbusxr/axx/packs/demo"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// tone is a recording as a microphone might give it: a tone, of two
// channels, at another rate than the video's.
func tone(seconds float64) []byte {
	s := &video.Sound{Rate: 44100, Channels: 2}
	for i := range int(seconds * 44100) {
		v := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/44100))
		s.Samples = append(s.Samples, v, v)
	}
	return s.WAV()
}

// soundOf is the sound of the studio's video: its voices where they are in
// it, and how loud it is from one moment to another.
func soundOf(t *testing.T, w *workshop) (bool, func(from, to float64) int) {
	t.Helper()
	cut := w.demo.Cut(w.takes[0], 0)
	out := filepath.Join(t.TempDir(), "sound.wav")
	has, err := laid(context.Background(), demo.Voiced{Dir: w.demo.Dir, Seconds: cut.Timeline.Duration, Parts: []demo.VoicedPart{{Take: w.takes[0].Line, Starts: cut.Timeline.Starts}}}, out)
	if err != nil {
		t.Fatal(err)
	}
	if !has {
		return false, nil
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	sound, err := video.ReadWAV(data)
	if err != nil {
		t.Fatal(err)
	}
	return true, func(from, to float64) int {
		peak := 0
		for _, v := range sound.Samples[max(0, int(from*rate)):min(len(sound.Samples), int(to*rate))] {
			peak = max(peak, int(math.Abs(float64(v))))
		}
		return peak
	}
}

// A voice is recorded from any moment of the video, for as long as it goes
// on: a take of its own, which the feature file knows nothing of. It stays
// with the step it starts in as the demo is told otherwise, and it is moved,
// trimmed and removed.
func TestAVoiceAnywhere(t *testing.T) {
	w := open(t)
	starts := w.state().Timeline.Starts
	at := starts[1] + 0.5
	if err := w.addVoice(at, tone(1)); err != nil {
		t.Fatal(err)
	}
	if got := w.file(t); got != holdFeature {
		t.Fatalf("the file, with a recording made:\n%s", got)
	}
	st := w.state()
	if len(st.Recordings) != 1 {
		t.Fatalf("the recordings: %+v", st.Recordings)
	}
	r := st.Recordings[0]
	if r.Track != trackVoice || math.Abs(r.Start-at) > 0.001 || math.Abs(r.End-at-1) > 0.01 || r.File == "" {
		t.Fatalf("the voice: %+v, want from %.2f for a second", r, at)
	}
	// It is in the demo's folder in .axx, of one channel at the video's rate,
	// tied to its step.
	kept := readTakes(w.demo.Dir)
	if len(kept) != 1 || kept[0].Step != 1 || math.Abs(kept[0].Offset-0.5) > 0.001 || kept[0].Of != w.takes[0].Line {
		t.Fatalf("the take kept: %+v", kept)
	}
	if data, err := os.ReadFile(takeVoice(w.demo.Dir, r.ID)); err != nil {
		t.Fatal(err)
	} else if sound, err := video.ReadWAV(data); err != nil || sound.Rate != rate || sound.Channels != 1 {
		t.Fatalf("the recording kept: %+v, %v", sound, err)
	}
	// The video's sound has the voice where it is, and silence round it.
	has, loud := soundOf(t, w)
	if !has || loud(0, at-0.01) != 0 || loud(at, at+1) < 7000 || loud(at+1.05, at+2) != 0 {
		t.Fatalf("the video's sound: %v; %d before the voice, %d in it, %d after", has, loud(0, at-0.01), loud(at, at+1), loud(at+1.05, at+2))
	}
	// The step before holds two seconds more: the voice goes with its step.
	if err := w.edit(edit{Line: 12, Directions: "[2s] [pause 2s]", Text: "The depot's database has the hold at once."}); err != nil {
		t.Fatal(err)
	}
	moved := w.state()
	if got := moved.Recordings[0].Start; math.Abs(got-(moved.Timeline.Starts[1]+0.5)) > 0.001 {
		t.Fatalf("the voice at %.2f, its step at %.2f", got, moved.Timeline.Starts[1])
	}
	// Moved to another moment, it is tied to the step that moment is in.
	if err := w.moveTake(r.ID, 1.25); err != nil {
		t.Fatal(err)
	}
	if got := w.state().Recordings[0].Start; math.Abs(got-1.25) > 0.001 {
		t.Fatalf("the voice moved to %.2f, want 1.25", got)
	}
	// Trimmed, it plays the part kept, from where that part starts.
	if err := w.trimTake(r.ID, 0.2, 0.7); err != nil {
		t.Fatal(err)
	}
	if got := w.state().Recordings[0]; math.Abs(got.Start-1.45) > 0.001 || math.Abs(got.End-got.Start-0.5) > 0.001 || got.From != 0.2 || got.To != 0.7 {
		t.Fatalf("the voice trimmed: %+v", got)
	}
	if _, loud := soundOf(t, w); loud(1.0, 1.44) != 0 || loud(1.46, 1.94) < 7000 || loud(1.96, 3) != 0 {
		t.Fatalf("the trimmed voice's sound: %d before, %d in it, %d after", loud(1.0, 1.44), loud(1.46, 1.94), loud(1.96, 3))
	}
	if err := w.trimTake(r.ID, 0.5, 0.55); err == nil {
		t.Fatal("a take trimmed to nothing")
	}
	// Removed, nothing is left of it.
	if err := w.removeTake(r.ID); err != nil {
		t.Fatal(err)
	}
	if st := w.state(); len(st.Recordings) != 0 {
		t.Fatalf("the recordings left: %+v", st.Recordings)
	}
	if _, err := os.Stat(takeVoice(w.demo.Dir, r.ID)); !os.IsNotExist(err) {
		t.Fatalf("the recording's file is still there: %v", err)
	}
	if has, _ := soundOf(t, w); has {
		t.Fatal("the sound of a video nothing is recorded for")
	}
	// A recording with nothing in it is not kept.
	if err := w.addVoice(1, tone(0.05)); err == nil || !strings.Contains(err.Error(), "microphone") {
		t.Fatalf("a recording of no sound: %v", err)
	}
}

// A take that goes on past the step it starts in says by how much, and the
// picture holds after the step for that long: a [pause] on the step's cue,
// which moves everything after it later.
func TestATakeLongerThanItsStepHolds(t *testing.T) {
	w := open(t)
	st := w.state()
	if err := w.addVoice(st.Timeline.Starts[1], tone(10)); err != nil {
		t.Fatal(err)
	}
	r := w.state().Recordings[0]
	if r.Past < 1 {
		t.Fatalf("how far the voice goes past its step: %+v", r)
	}
	if err := w.holdFor(r.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.file(t); !strings.Contains(got, "[pause ") {
		t.Fatalf("the file, held for the voice:\n%s", got)
	}
	if got := w.state().Recordings[0]; got.Past > 0.05 {
		t.Fatalf("the voice, held for: %+v", got)
	}
	if err := w.holdFor(r.ID); err == nil {
		t.Fatal("held again for a voice that ends with its step")
	}
}

// A face, a pen and a pointer are each a track of their own: kept in the
// demo's folder, and given to the stage where each is in the video.
func TestAFaceAPenAndAPointer(t *testing.T) {
	w := open(t)
	at := w.state().Timeline.Starts[1] + 0.2
	// What the page sends: the camera's pictures, each with its time.
	pictures := func(data ...[]byte) []*multipart.FileHeader {
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		for _, d := range data {
			part, _ := form.CreateFormFile("frame", "face.jpg")
			_, _ = part.Write(d)
		}
		_ = form.Close()
		read, err := multipart.NewReader(body, form.Boundary()).ReadForm(1 << 20)
		if err != nil {
			t.Fatal(err)
		}
		return read.File["frame"]
	}
	jpeg := []byte{0xFF, 0xD8, 0xFF, 0xD9}
	if err := w.addFace(at, []float64{0, 0.08, 0.17}, pictures(jpeg, jpeg, jpeg)); err != nil {
		t.Fatal(err)
	}
	if err := w.addStrokes(at+1, trackPen, []stroke{{Points: [][3]float64{{0.1, 0.2, 0.3}, {0.2, 0.25, 0.3}}}}); err != nil {
		t.Fatal(err)
	}
	if err := w.addStrokes(at+2, trackPoint, []stroke{{Points: [][3]float64{{0.3, 0.5, 0.5}}}}); err != nil {
		t.Fatal(err)
	}
	if got := w.file(t); got != holdFeature {
		t.Fatalf("the file:\n%s", got)
	}
	tracks := map[string]int{}
	for _, r := range w.state().Recordings {
		tracks[r.Track] = r.Count
	}
	if tracks[trackFace] != 3 || tracks[trackPen] != 1 || tracks[trackPoint] != 1 || len(tracks) != 3 {
		t.Fatalf("the takes: %+v, want 3 pictures of a face, a stroke of a pen and one of a pointer, each on its track", tracks)
	}
	// The stage is given them, where each is in the video.
	cut := w.demo.Cut(w.takes[0], 0)
	lines, _ := cut.Modules[kept].(map[string]any)["lines"].([]over)
	if len(lines) != 3 || math.Abs(lines[0].Start-at) > 0.001 || len(lines[0].Face) != 3 || lines[0].Face[2].At != 0.17 || !strings.HasPrefix(lines[0].Face[2].File, "takes/") || lines[1].Pen[0].Tool != "pen" || lines[2].Pen[0].Tool != "point" {
		t.Fatalf("what the stage draws over the cut: %+v", lines)
	}
	if _, err := os.Stat(filepath.Join(w.demo.Dir, kept, filepath.FromSlash(lines[0].Face[2].File))); err != nil {
		t.Fatal(err)
	}
	// What is not a take of these is not kept.
	if err := w.addFace(at, []float64{0}, pictures([]byte("<svg/>"))); err == nil || !strings.Contains(err.Error(), "JPEG") {
		t.Fatalf("a picture that is no JPEG: %v", err)
	}
	if err := w.addStrokes(at, "eraser", []stroke{{Points: [][3]float64{{0, 0, 0}}}}); err == nil {
		t.Fatal("strokes of an eraser")
	}
	if err := w.addStrokes(at, trackPen, nil); err == nil {
		t.Fatal("a pen that drew nothing")
	}
}

// What was recorded over a demo's lines before takes were kept is carried
// over as the studio opens: a take on each track, where the line starts.
func TestRecordingsOfLinesCarryOver(t *testing.T) {
	w := open(t)
	var line said
	for _, s := range w.state().Said {
		if s.Line == 12 {
			line = s
		}
	}
	file := voiceFile(w.demo.Dir, line.Text)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, tone(1), 0o644); err != nil {
		t.Fatal(err)
	}
	pen := penFile(w.demo.Dir, line.Text)
	if err := os.MkdirAll(filepath.Dir(pen), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pen, []byte(`[{"tool":"pen","points":[[0.1,0.2,0.3]]},{"tool":"point","points":[[0.2,0.5,0.5]]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	w.carryOver()
	got := map[string]float64{}
	for _, r := range w.state().Recordings {
		got[r.Track] = r.Start
	}
	if len(got) != 3 || math.Abs(got[trackVoice]-line.Start) > 0.001 || math.Abs(got[trackPen]-line.Start) > 0.001 || math.Abs(got[trackPoint]-line.Start) > 0.001 {
		t.Fatalf("the takes carried over: %+v, want a voice, a pen and a pointer at %.2f", got, line.Start)
	}
	for _, sub := range []string{"voice", "pen"} {
		if _, err := os.Stat(filepath.Join(w.demo.Dir, kept, sub)); !os.IsNotExist(err) {
			t.Fatalf("the lines' %s is still there: %v", sub, err)
		}
	}
}
