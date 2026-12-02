package demo

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/nimbusxr/axx/internal/proc"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// A video's sound is made after its picture, by whatever the project says:
// a model that speaks, a person who records. The picture's time is the
// video's, and the sound follows it. Beside each video axx writes what it says
// with when (a .srt file: its subtitles, and its cards' texts), which is what
// a soundtrack is made from; a project's soundtrack command is given that file and writes one
// sound file as long as the video, which axx puts under the picture. Axx
// itself makes no sound and has no voice.

// Soundtrack is the project's way of making a video's sound.
type Soundtrack struct {
	// Command is a command of the project's, run through the shell in
	// axx.yaml's folder once the picture is made. It reads the video's
	// subtitles and writes the video's sound, a WAV file:
	//
	//	AXX_DEMO_SUBTITLES   the subtitles with their times, a .srt file
	//	AXX_DEMO_SOUNDTRACK  the file to write: a WAV file, as long as the video
	//	AXX_DEMO_SECONDS     how long the video is
	//	AXX_DEMO_VIDEO        the video, without sound
	Command string `json:"command,omitempty"`
}

// srtOf is what a video says, with when: its subtitles and the texts of its
// cards, as an SRT file, of each of its takes, one after another. A card's
// text is there so that a soundtrack says it too.
func srtOf(parts []*Staged) string {
	var b strings.Builder
	for i, s := range Said(parts) {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, srtTime(s.Start), srtTime(s.End), s.Text)
	}
	return b.String()
}

// Said is what a video says, with when, in the video's own time: the
// subtitles and the cards' texts of each of its takes, one after another.
func Said(parts []*Staged) []Subtitle {
	var said []Subtitle
	offset := 0.0
	for _, part := range parts {
		for _, seg := range part.Timeline.Segments {
			if seg.Kind == "card" && seg.Text != "" {
				said = append(said, Subtitle{Start: offset + seg.Start, End: offset + seg.End, Text: seg.Text, Lines: []int{seg.Line}})
			}
		}
		for _, s := range part.Timeline.Subtitles {
			said = append(said, Subtitle{Start: offset + s.Start, End: offset + s.End, Text: s.Text, Lines: s.Lines, Voice: s.Voice})
		}
		offset += part.Timeline.Duration
	}
	sort.SliceStable(said, func(i, j int) bool { return said[i].Start < said[j].Start })
	return said
}

// A pack can give a video its sound too: the studio lays the voice a person
// recorded over a demo's lines under its picture. A video takes the sound of
// the first source that has one for it, and the project's soundtrack command
// where none has.

// Voice is a pack's way of giving a video its sound.
type Voice struct {
	// Name says whose it is, for what axx says while it makes the sound.
	Name string
	// Sound writes the sound of a video as a WAV file at out and reports
	// true, or reports false where it has none for this video.
	Sound func(ctx context.Context, v Voiced, out string) (bool, error)
}

// Voiced is a video a sound is made for.
type Voiced struct {
	// ProjectDir is the project's folder, Dir the demo's folder in .axx and
	// Video the video's file.
	ProjectDir, Dir, Video string
	// Seconds is how long the video is, and Said what it says, with when.
	Seconds float64
	Said    []Subtitle
	// Parts are the runs the video is of, one after another: where each
	// starts in it, and where its steps begin, from there.
	Parts []VoicedPart
}

// VoicedPart is one run a video is of.
type VoicedPart struct {
	// Take is the line of the scenario it is a run of (Take.Line), Offset
	// where it starts in the video, and Starts where its steps begin, from
	// there (Timeline.Starts).
	Take   int
	Offset float64
	Starts []float64
}

// voicedParts are a video's parts, as a voice is given them.
func voicedParts(parts []*Staged) []VoicedPart {
	var out []VoicedPart
	offset := 0.0
	for _, p := range parts {
		out = append(out, VoicedPart{Take: p.Take.Line, Offset: offset, Starts: p.Timeline.Starts})
		offset += p.Timeline.Duration
	}
	return out
}

var voices []Voice

// RegisterVoice adds a pack's way of giving a video its sound. A pack
// registers it from its init.
func RegisterVoice(v Voice) { voices = append(voices, v) }

// voiceOf is the sound a pack has for a video, as long as the video; nil
// where none has any.
func voiceOf(ctx context.Context, v Voiced, length time.Duration, said io.Writer) (*video.Sound, error) {
	out := strings.TrimSuffix(v.Video, filepath.Ext(v.Video)) + ".wav"
	for _, voice := range voices {
		_ = os.Remove(out)
		has, err := voice.Sound(ctx, v, out)
		if err != nil {
			return nil, fmt.Errorf("the video's sound, from %s: %w", voice.Name, err)
		}
		if !has {
			continue
		}
		fmt.Fprintf(said, "axx: the video's sound is %s\n", voice.Name)
		data, err := os.ReadFile(out)
		if err != nil {
			return nil, fmt.Errorf("the video's sound, from %s: %w", voice.Name, err)
		}
		sound, err := video.ReadWAV(data)
		if err != nil {
			return nil, fmt.Errorf("the video's sound, from %s (%s): %w", voice.Name, out, err)
		}
		sound.Fit(length)
		return sound, nil
	}
	return nil, nil
}

// srtTime is a moment as SRT writes it: 00:00:03,500.
func srtTime(seconds float64) string {
	d := time.Duration(seconds * float64(time.Second)).Round(time.Millisecond)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60, d.Milliseconds()%1000)
}

// soundtrackOf runs the project's soundtrack command for a video, and returns
// the sound it wrote, made as long as the video.
func soundtrackOf(ctx context.Context, projectDir string, st Soundtrack, film, subtitles string, length time.Duration, said io.Writer) (*video.Sound, error) {
	out := strings.TrimSuffix(film, filepath.Ext(film)) + ".wav"
	_ = os.Remove(out)
	argv := proc.ShellArgv(st.Command)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = projectDir
	cmd.Stdout, cmd.Stderr = said, said
	cmd.Env = append(os.Environ(),
		"AXX_DEMO_SUBTITLES="+subtitles,
		"AXX_DEMO_SOUNDTRACK="+out,
		fmt.Sprintf("AXX_DEMO_SECONDS=%.3f", length.Seconds()),
		"AXX_DEMO_VIDEO="+film,
	)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("the soundtrack command (packs.demo.soundtrack.command) failed: %w", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("the soundtrack command wrote no sound: it is to write a WAV file to $AXX_DEMO_SOUNDTRACK (%s)", out)
	}
	sound, err := video.ReadWAV(data)
	if err != nil {
		return nil, fmt.Errorf("the soundtrack the command wrote (%s): %w", out, err)
	}
	// As long as the video: cut where it runs over, silent where it ends early.
	sound.Fit(length)
	return sound, nil
}
