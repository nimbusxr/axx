package demostudio

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/nimbusxr/axx/packs/demo"
)

// A change the studio makes is a cue of the feature file, written anew: what
// its square brackets direct, and what it says. The file is written only
// when what it then says is a demo with no mistake in its cues: a change
// that would leave one is refused, and said.

// edit is one change: a cue as it is to be.
type edit struct {
	// Line is the line of the cue to change, as the file has it now, or 0
	// for a new cue, which goes above the line Above.
	Line  int `json:"line"`
	Above int `json:"above"`
	// Directions is what the cue directs, as it is written: "[show diagram]
	// [pause 2s]". Text is what it says. A cue with neither is taken out.
	Directions string `json:"directions"`
	Text       string `json:"text"`
}

// width is how long a line of a cue is at the most, before what it says
// goes on in the next.
const width = 100

func (w *workshop) edit(e edit) error { return w.edits([]edit{e}) }

// edits makes several changes as one, which one undo takes back: a direction
// that goes from one cue to another is taken out of the one and written in
// the other. Each names a line of the file as it is before them all.
func (w *workshop) edits(es []edit) error {
	if len(es) == 0 {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	src, err := os.ReadFile(w.demo.File)
	if err != nil {
		return err
	}
	// From the bottom of the file up: a change below another leaves the
	// lines above it where they were.
	at := func(e edit) int {
		if e.Line > 0 {
			return e.Line
		}
		return e.Above
	}
	ordered := slices.Clone(es)
	sort.SliceStable(ordered, func(i, j int) bool { return at(ordered[i]) > at(ordered[j]) })
	next := string(src)
	for _, one := range ordered {
		if next, err = rewrite(next, w.demo.Script.Cues, one); err != nil {
			return err
		}
	}
	if next == string(src) {
		return nil
	}
	// What the file would say: a mistake in a cue is said, and nothing is
	// written.
	script, err := w.demo.Read([]byte(next))
	if err != nil {
		return fmt.Errorf("the file would no longer be a feature: %w", err)
	}
	if len(script.Problems) > len(w.demo.Script.Problems) {
		var said []string
		for _, p := range script.Problems {
			said = append(said, p.Message)
		}
		return errors.New(strings.Join(said, "; "))
	}
	if err := os.WriteFile(w.demo.File, []byte(next), 0o644); err != nil {
		return err
	}
	w.before = append(w.before, src)
	if len(w.before) > 200 {
		w.before = w.before[1:]
	}
	return w.reload()
}

// rewrite is the file with a cue changed, added or taken out.
func rewrite(src string, cues []demo.Cue, e edit) (string, error) {
	lines := strings.Split(src, "\n")
	from, to := 0, 0 // the lines the cue has now: [from, to), from 0
	switch {
	case e.Line > 0:
		at := -1
		for i, c := range cues {
			if c.Line == e.Line {
				at = i
			}
		}
		if at < 0 || cues[at].Last > len(lines) {
			return "", fmt.Errorf("line %d is no cue of the file as it is now: it changed since the studio read it", e.Line)
		}
		from, to = cues[at].Line-1, cues[at].Last
	case e.Above > 0 && e.Above <= len(lines):
		from, to = e.Above-1, e.Above-1
	default:
		return "", errors.New("a new cue goes above a line of the file")
	}
	// As far in as what it stands with: the cue it was, or the line under it.
	like := lines[min(from, len(lines)-1)]
	indent := like[:len(like)-len(strings.TrimLeft(like, " \t"))]
	var cue []string
	directions, text := strings.Join(strings.Fields(e.Directions), " "), strings.Join(strings.Fields(e.Text), " ")
	if directions != "" || text != "" {
		const start, more = "# demo: ", "#       "
		line := indent + start + directions
		words := strings.Fields(text)
		// Many directions and words that do not fit beside them: the words
		// start on a line of their own, so that they read as a sentence.
		if whole := len([]rune(line)) + 1 + len([]rune(strings.Join(words, " "))); directions != "" && len(words) > 0 && whole > width && len([]rune(directions)) > width/2 {
			cue = append(cue, line)
			line = indent + more
		} else if directions != "" && len(words) > 0 {
			line += " "
		}
		for i, word := range words {
			// A word that would make the line too long starts the next, which
			// is as far in as what the cue says.
			if i > 0 && len([]rune(line))+1+len([]rune(word)) > width {
				cue = append(cue, line)
				line = indent + more + word
				continue
			}
			if i > 0 {
				line += " "
			}
			line += word
		}
		cue = append(cue, line)
	}
	out := append(append(append([]string{}, lines[:from]...), cue...), lines[to:]...)
	return strings.Join(out, "\n"), nil
}
