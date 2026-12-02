package demostudio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nimbusxr/axx/packs/demo"
	"github.com/nimbusxr/axx/packs/internal/video"
)

// A voice over a demo is a recording for each thing the video says: a
// subtitle, or a card's text. A recording is a WAV file in the demo's folder
// in .axx, named after the words it says, so that it is found again wherever
// the words are in the file, and is nobody's to commit. `axx demo` lays the
// recordings under the picture, each where its words show: a video whose
// lines have recordings has their sound, and no other.

// rate is the video's sound: samples a second, of one channel.
const rate = 48000

// kept is the folder of a demo's folder the studio keeps its recordings in:
// the name of its module of the stage, which serves them from there.
const kept = "studio"

// named is the name the recordings of some words go by.
func named(text string) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(text), " ")))
	return hex.EncodeToString(sum[:8])
}

// voiceFile is where the recording of some words is, in a demo's folder.
func voiceFile(dir, text string) string {
	return filepath.Join(dir, kept, "voice", named(text)+".wav")
}

func init() {
	demo.RegisterVoice(demo.Voice{Name: "the voice recorded in the studio", Sound: laid})
}

// laid writes a video's sound from the voices recorded in the studio: each
// take where it is in the video, the part of it that plays.
func laid(_ context.Context, v demo.Voiced, out string) (bool, error) {
	mix := make([]int32, int(v.Seconds*rate+0.5))
	any := false
	takes := readTakes(v.Dir)
	for _, part := range v.Parts {
		for _, t := range takes {
			if t.Of != part.Take || t.Track != trackVoice || !takeID.MatchString(t.ID) {
				continue
			}
			file := takeVoice(v.Dir, t.ID)
			data, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			sound, err := video.ReadWAV(data)
			if err != nil {
				return false, fmt.Errorf("the recording %s: %w", file, err)
			}
			samples := mono(sound)
			from, to := int(t.From*rate+0.5), min(len(samples), int(t.To*rate+0.5))
			at := int((part.Offset+t.start(part.Starts))*rate + 0.5)
			for i := from; i < to; i++ {
				if k := at + i - from; k >= 0 && k < len(mix) {
					mix[k] += int32(samples[i])
				}
			}
			any = true
		}
	}
	if !any {
		return false, nil
	}
	sound := &video.Sound{Rate: rate, Channels: 1, Samples: make([]int16, len(mix))}
	for i, x := range mix {
		sound.Samples[i] = int16(max(math.MinInt16, min(math.MaxInt16, x)))
	}
	return true, os.WriteFile(out, sound.WAV(), 0o644)
}

// mono is a sound as one channel at the video's rate.
func mono(s *video.Sound) []int16 {
	n := len(s.Samples) / s.Channels
	one := make([]float64, n)
	for i := range n {
		for c := range s.Channels {
			one[i] += float64(s.Samples[i*s.Channels+c]) / float64(s.Channels)
		}
	}
	if s.Rate == rate {
		out := make([]int16, n)
		for i, x := range one {
			out[i] = int16(x)
		}
		return out
	}
	// Another rate: each sample of the video's is between two of its own.
	out := make([]int16, int(float64(n)*rate/float64(s.Rate)))
	for i := range out {
		at := float64(i) * float64(s.Rate) / rate
		k := int(at)
		x := one[min(k, n-1)]
		if k+1 < n {
			x += (one[k+1] - x) * (at - float64(k))
		}
		out[i] = int16(x)
	}
	return out
}

// said is something the video says.
type said struct {
	// Line is the line of the cue that says it: of a subtitle several cues
	// say, the first.
	Line  int     `json:"line"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
	Card  bool    `json:"card,omitempty"`
	// Reads is how long it takes to read: it stays that long at the least.
	Reads float64 `json:"reads"`
}

// saidOf is what a cut says.
func (w *workshop) saidOf(tl *demo.Timeline) []said {
	out := []said{}
	for _, s := range saidIn(tl) {
		if s.Line == 0 || s.Text == "" {
			continue
		}
		s.Reads = w.demo.ReadingTime(s.Text)
		out = append(out, s)
	}
	return out
}

// written is a direction as a cue has it written.
func written(d demo.Direction) string {
	switch d.Name {
	case "lasts":
		return "[" + strings.Join(d.Args, " ") + "]"
	case "flow":
		return "[" + strings.Join(d.Args, " --> ") + "]"
	}
	return "[" + strings.Join(append([]string{d.Name}, d.Args...), " ") + "]"
}

// directed is a cue's directions as written, with one of them set anew, or
// taken out where it is set to "".
func directed(c demo.Cue, name, to string) string {
	var out []string
	done := false
	for _, d := range c.Directions {
		if d.Name != name {
			out = append(out, written(d))
			continue
		}
		if !done && to != "" {
			out = append(out, to)
		}
		done = true
	}
	if !done && to != "" {
		out = append(out, to)
	}
	return strings.Join(out, " ")
}

// tenths is a time in seconds as a cue writes it, to a tenth of a second.
func tenths(seconds float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", math.Ceil(seconds*10)/10), ".0") + "s"
}
