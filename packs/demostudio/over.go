package demostudio

import (
	"embed"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/nimbusxr/axx/packs/demo"
)

// What is recorded over a line beside the voice: the person's face, as
// pictures with their times, and what they drew or pointed at on the
// picture, as strokes. Both are on the voice's clock, which starts where the
// line does, and both are kept as the voice is: in the demo's folder in
// .axx, named after the words of the line. The stage draws them over the
// picture (stage/over.js, a module of the stage as any pack's is), so a
// video has them, and the studio's own preview.

//go:embed stage
var stageFiles embed.FS

func init() {
	files, _ := fs.Sub(stageFiles, "stage")
	demo.RegisterModule(demo.Module{
		Name: kept, Files: files, Scripts: []string{"over.js"}, Styles: []string{"over.css"},
		Data: overOf,
	})
}

// frame is a picture of the person's face, and when it was taken, in
// seconds from where the line starts.
type frame struct {
	At   float64 `json:"at"`
	File string  `json:"file"`
}

// stroke is a line drawn on the picture ("pen"), or a place pointed at
// ("point"): its points, each with when the pen was there, in seconds from
// where the line starts, and where, as parts of the picture's width and
// height.
type stroke struct {
	Tool   string       `json:"tool"`
	Points [][3]float64 `json:"points"`
}

func faceDir(dir, text string) string { return filepath.Join(dir, kept, "face", named(text)) }
func penFile(dir, text string) string { return filepath.Join(dir, kept, "pen", named(text)+".json") }

// faceOf is the pictures of a face kept for some words, in their order, each
// named as the stage asks for it.
func faceOf(dir, text string) []frame {
	var frames []frame
	data, err := os.ReadFile(filepath.Join(faceDir(dir, text), "times.json"))
	if err != nil || json.Unmarshal(data, &frames) != nil {
		return nil
	}
	return frames
}

func penOf(dir, text string) []stroke {
	var strokes []stroke
	data, err := os.ReadFile(penFile(dir, text))
	if err != nil || json.Unmarshal(data, &strokes) != nil {
		return nil
	}
	return strokes
}

// over is what the stage draws over a part of the video: from when to when,
// and what was recorded then.
type over struct {
	Start float64  `json:"start"`
	End   float64  `json:"end"`
	Face  []frame  `json:"face,omitempty"`
	Pen   []stroke `json:"pen,omitempty"`
}

// overOf is what the stage draws over a run's video: its takes of a face, a
// pen and a pointer, each where it is in the video; nil where it has none.
func overOf(p demo.Playing) any {
	if p.Timeline == nil || p.Take == nil {
		return nil
	}
	var out []over
	for _, t := range readTakes(p.Dir) {
		if t.Of != p.Take.Line || t.Track == trackVoice {
			continue
		}
		frames, strokes := t.played()
		if len(frames) == 0 && len(strokes) == 0 {
			continue
		}
		start := t.start(p.Timeline.Starts)
		out = append(out, over{Start: start, End: start + t.plays(), Face: frames, Pen: strokes})
	}
	if out == nil {
		return nil
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return map[string]any{"lines": out}
}
