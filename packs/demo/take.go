package demo

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nimbusxr/axx/core"
	"github.com/nimbusxr/axx/internal/secrets"
)

// A take is the record of one run of a demo's scenario: every step with
// when it ran and how it ended, and what it sent to and saw of what the
// scenario talks to. The video is made from it, and can be made again from it
// without another run; before an audience, the last good take is what the
// show falls back on.

// TakeVersion is the version of the take's format.
const TakeVersion = 1

// Take is one run of a scenario, as the pack recorded it.
type Take struct {
	Version int `json:"version"`
	// Feature is the feature file, relative to the project, and Scenario
	// and Line the scenario that ran: of an outline, the row's line.
	Feature  string `json:"feature"`
	Scenario string `json:"scenario"`
	Line     int    `json:"line"`
	// At is when the scenario started, and Passed whether every step passed.
	At     time.Time `json:"at"`
	Passed bool      `json:"passed"`
	// Peers are what the scenario talked to, in the order it first did.
	Peers []Peer     `json:"peers"`
	Steps []TakeStep `json:"steps"`
	// Footage are the pictures of the scenario's screens, in the order they
	// were taken: a screen's picture shows until its next.
	Footage []Shot `json:"footage,omitempty"`
}

// Shot is a picture of a screen, at a moment of the run.
type Shot struct {
	// Surface is the screen: "browser", "phone", "tablet", "foldable",
	// "desktop".
	Surface string `json:"surface"`
	// File is the picture, a file beside the take.
	File string `json:"file"`
	// At is when it was taken, in seconds from the scenario's start.
	At float64 `json:"at"`
	// Title and Address are the page's the screen showed then, where it is a
	// browser's; Screens where each screen is in the picture (x, y, width,
	// height), where the picture has a ground round it or several screens:
	// the stage frames each as what it is, a window or a phone.
	Title   string   `json:"title,omitempty"`
	Address string   `json:"address,omitempty"`
	Screens [][4]int `json:"screens,omitempty"`
	// Pointer is where the pointer was in the picture then (x, y), where the
	// picture is without it: the stage draws it, and moves it from where it
	// was to where it is. Presses is how many times it had pressed.
	Pointer []int `json:"pointer,omitempty"`
	Presses int   `json:"presses,omitempty"`
	// Scale is how many of the picture's pixels a point of its screen is,
	// where that is more than one.
	Scale float64 `json:"scale,omitempty"`
	// Folds is how each screen's device is folded, where it is a folding
	// phone: "closed" (its outer screen), "half" (partly open) or "open"
	// (unfolded flat).
	Folds []string `json:"folds,omitempty"`
	// Sizes is how large each screen's device's screen is, as it shows then,
	// its width and its height in metres, where the device says: a hand is
	// drawn beside it as large as a hand is.
	Sizes [][2]float64 `json:"sizes,omitempty"`
	// Corners is how round the corners of each screen's device's screen are,
	// their radii in metres (upper left, upper right, lower right, lower
	// left, as the device stands upright), where the device says: its screen
	// is drawn so.
	Corners [][4]float64 `json:"corners,omitempty"`
}

// saysAs reports whether the two shots' screens say the same of themselves.
func (s Shot) saysAs(o Shot) bool {
	return s.Title == o.Title && s.Address == o.Address && slices.Equal(s.Screens, o.Screens) && slices.Equal(s.Pointer, o.Pointer) && s.Presses == o.Presses && s.Scale == o.Scale && slices.Equal(s.Folds, o.Folds) && slices.Equal(s.Sizes, o.Sizes) && slices.Equal(s.Corners, o.Corners)
}

// finer is the shot with a finer picture of the same in its place, which has k
// pixels for each of its own and scale for each point of the screen.
func (s Shot) finer(file string, k, scale float64) Shot {
	at := func(n int) int { return int(math.Round(float64(n) * k)) }
	s.File, s.Scale = file, scale
	s.Screens = slices.Clone(s.Screens)
	for i, r := range s.Screens {
		s.Screens[i] = [4]int{at(r[0]), at(r[1]), at(r[0]+r[2]) - at(r[0]), at(r[1]+r[3]) - at(r[1])}
	}
	if len(s.Pointer) == 2 {
		s.Pointer = []int{at(s.Pointer[0]), at(s.Pointer[1])}
	}
	return s
}

// Peer is something the scenario talked to: a service, a database, a topic,
// a mock.
type Peer struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// TakeStep is one step of a take.
type TakeStep struct {
	Keyword    string `json:"keyword"`
	Text       string `json:"text"`
	Line       int    `json:"line"`
	Pack       string `json:"pack,omitempty"`
	Definition string `json:"definition,omitempty"`
	Background bool   `json:"background,omitempty"`
	Status     string `json:"status"`
	Error      string `json:"error,omitempty"`
	// Start and End are when it ran, in seconds from the scenario's start.
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Settled is when the camera had the picture of what it did on a
	// screen, after it ended: what the screen showed until then is the
	// step's doing. 0 for a step on no screen.
	Settled float64 `json:"settled,omitempty"`
	// Surface is the screen it acted on, where its pack said: of a scenario
	// with a phone and a tablet, the tablet's.
	Surface string `json:"surface,omitempty"`
	// Exchanges are what it sent and saw.
	Exchanges []core.Exchange `json:"exchanges,omitempty"`
}

// takeOf is the take of a scenario that ran, from what it kept of its steps.
func takeOf(sc *core.Scenario) *Take {
	t := &Take{
		Version: TakeVersion, Feature: filepath.ToSlash(sc.URI), Scenario: sc.Name, Line: sc.Line,
		At: sc.Started(), Passed: true, Peers: []Peer{},
	}
	interpolate := sc.Suite().Interpolate
	steps := sc.Progress()
	byLine := map[int]int{}
	for i, sp := range steps {
		st := TakeStep{
			Keyword: sp.Keyword, Text: sysRef.ReplaceAllStringFunc(sp.Text, interpolate), Line: sp.Line,
			Pack: sp.Pack, Definition: sp.Definition, Background: sp.Background,
			Status: sp.Status, Error: sp.Error,
		}
		if !sp.Started.IsZero() {
			st.Start = sp.Started.Sub(t.At).Seconds()
			st.End = st.Start
			if !sp.Ended.IsZero() {
				st.End = sp.Ended.Sub(t.At).Seconds()
			}
		}
		st.Settled, st.Surface = settledAt(sc, sp.Line), actedAt(sc, sp.Line)
		// A step of a show waits for the presenter before it runs: its time
		// begins when it goes on.
		if began := beganAt(sc, sp.Line); began > st.Start {
			st.Start = began
			st.End = max(st.End, st.Start)
		}
		if sp.Status != "passed" {
			t.Passed = false
		}
		t.Steps = append(t.Steps, st)
		byLine[sp.Line] = i
	}
	seen := map[string]bool{}
	for _, x := range sc.Exchanges() {
		if x.Peer != "" && !seen[x.Peer] {
			seen[x.Peer] = true
			t.Peers = append(t.Peers, Peer{Name: x.Peer, Kind: x.Kind})
		}
		if i, ok := byLine[x.Line]; ok {
			t.Steps[i].Exchanges = append(t.Steps[i].Exchanges, masked(sc, x))
		}
	}
	return t
}

// masked is an exchange with what ${env:..} gave the step's values masked:
// a take is what a video shows people (ADR 0023).
func masked(sc *core.Scenario, x core.Exchange) core.Exchange {
	for _, m := range []**core.Message{&x.Sent, &x.Seen} {
		if *m != nil {
			c := **m
			c.Title, c.Body = secrets.Mask(sc, c.Title), secrets.Mask(sc, c.Body)
			*m = &c
		}
	}
	return x
}

// sysRef is a reference to a property in a step's text, which the take
// fills in: what a step said is what the video shows. An environment
// variable's stays as written, as it may be a secret.
var sysRef = regexp.MustCompile(`\$\{sys:[^}]+\}`)

// takeDir is where a demo's take and video are kept: a folder of the
// project's .axx/demo, named after the feature file.
func takeDir(projectDir, featureURI string) string {
	name := strings.TrimSuffix(filepath.Base(featureURI), ".feature")
	name = strings.TrimSuffix(name, ".demo")
	return filepath.Join(projectDir, ".axx", "demo", slug(name))
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		return "demo"
	}
	return s
}

func writeTake(path string, t *Take) error {
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func readTake(path string) (*Take, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t Take
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("%s is no take: %w", path, err)
	}
	if t.Version != TakeVersion {
		return nil, fmt.Errorf("%s is a take of version %d, and this axx reads version %d: run the demo again", path, t.Version, TakeVersion)
	}
	return &t, nil
}
