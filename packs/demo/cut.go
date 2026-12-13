package demo

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/nimbusxr/axx/core"
)

// The cut is the video's timeline: what the picture shows at each moment, made
// from a take and the script's cues. The video's time is its own. A step that
// took the system 20 milliseconds gets the time a person needs to see what it
// did; a subtitle stays as long as it takes to read; and the directions
// change both: how long a step lasts, how fast it plays, where the camera
// stops and starts.

// Timeline is a video's cut.
type Timeline struct {
	// Duration is the video's length, in seconds.
	Duration  float64    `json:"duration"`
	Segments  []Segment  `json:"segments"`
	Subtitles []Subtitle `json:"subtitles"`
	// Beats are where a presenter stops: the start of each subtitle and
	// each card.
	Beats []float64 `json:"beats"`
	// Page is how long each page of a long file or command output stays in
	// the editor and the terminal, which then page instead of scrolling (the
	// pace's page): 0 scrolls.
	Page float64 `json:"page,omitempty"`
	// Marks are what cues write in the diagram's boxes, each from its
	// moment on.
	Marks []Mark `json:"marks,omitempty"`
	// Auto is whether the video adds animations of its own where its cues
	// say nothing (the project's auto): how one thing in the picture comes
	// and goes, in the stage. AutoBy says what has it add any: "file" (its
	// [auto], gentle ones only), "project" (axx.yaml's auto) or "".
	Auto   bool   `json:"auto,omitempty"`
	AutoBy string `json:"autoBy,omitempty"`
	// Look is how the stage draws depth: "" or "flat" (surfaces side by
	// side, one cut after another), "set" (the surfaces stand in one space,
	// and a camera moves between them) or "layers" (they face the viewer,
	// one behind another).
	Look string `json:"look,omitempty"`
	// Camera is what the camera does within the scenes, move by move, each at
	// its moment of the video: a move goes where it says over its time, and
	// the camera stays there until the next move, across changes of scene.
	// Animations are what the surfaces do at their moments, but for how a
	// scene changes (a segment's Camera and Things): forward or reverse.
	// What one leaves stays until another changes it, across changes of
	// scene. Neither adds time to the video.
	Camera     []Move `json:"camera,omitempty"`
	Animations []Move `json:"animations,omitempty"`
	// Backs is how a surface that is turned away from the camera shows:
	// "plain" (its back, with nothing drawn on it), "hidden" or "mirrored"
	// (what is drawn on it, seen through).
	Backs string `json:"backs,omitempty"`
	// Starts are when each step of the take begins in the video, which the
	// times a cue gives (at 1.5s) are counted from: the moment what is said
	// at it shows, and its picture starts. The one after the last is the
	// moment what is written below the last step begins.
	Starts []float64 `json:"starts,omitempty"`
}

// Ref is where something of the cut comes from in the demo's file: the line
// of the cue, and which of its directions it is, from 0. A tool that changes
// the file changes that direction.
type Ref struct {
	Line  int `json:"line"`
	Index int `json:"index"`
}

// The looks of a stage.
const (
	LookFlat   = "flat"
	LookSet    = "set"
	LookLayers = "layers"
)

// Camera is how the video comes to a segment's picture, in a look that has a
// camera, and what the camera does there: the move from the picture before,
// over the segment's first seconds, and how it frames what the segment shows.
type Camera struct {
	// Move is how it gets there. From another scene it is the transition,
	// one of Crossings: "cut" (the scene is there at once), "glide" (the
	// camera goes straight across the set to it), "swing" (it swings round,
	// drawing back on the way), "fade", "slide" and the others, by which the
	// one scene goes as the other comes. In the same scene, where only how
	// it is framed changes, it is "in" (nearer) or "out" (farther). Side is
	// the way a slide, a push or a wipe goes.
	Move string `json:"move,omitempty"`
	Side string `json:"side,omitempty"`
	// Over is how long the move takes, in seconds.
	Over float64 `json:"over,omitempty"`
	// Framing is "" (what the segment shows fills the picture), "close"
	// (nearer than that) or "set" (every surface of the video, from afar).
	Framing string `json:"framing,omitempty"`
	// Cue is the direction that says the transition, where one does. Ease
	// is how it gets there, and From and To what the cue names of what goes
	// and what comes: one surface turns into the other.
	Cue  *Ref   `json:"cue,omitempty"`
	Ease string `json:"ease,omitempty"`
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
}

// Transition is how a card comes over the picture, on the card's segment,
// and how it goes, on the segment after it: "cut", "fade", "rise" (it comes
// up from below) or "blur" (the picture behind it goes out of focus, and
// stays there, dimmed, while the card shows).
type Transition struct {
	Kind string `json:"kind"`
	// Over is how long it takes, in seconds.
	Over float64 `json:"over,omitempty"`
	// Side is the way a slide goes, and Ease how it gets there.
	Side string `json:"side,omitempty"`
	Ease string `json:"ease,omitempty"`
	// From and To are what a cue names: the surface that goes, and the one
	// that comes (of one surface, From alone).
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Angle and Point are how far it turns, and the place it goes to or
	// comes from (parts of the picture), for the animations that take them.
	Angle float64     `json:"angle,omitempty"`
	Point *[2]float64 `json:"point,omitempty"`
	// Cue is the direction that says it, where one does.
	Cue *Ref `json:"cue,omitempty"`
}

// Mark is something a cue writes in a box of the diagram ([mark billing ✓]),
// from the moment the cue's step is over.
type Mark struct {
	At   float64 `json:"at"`
	Box  string  `json:"box"`
	Text string  `json:"text"`
}

// Segment is a stretch of the video.
type Segment struct {
	// Kind is "step" (a step plays), "hold" (the picture stays as the step
	// left it) or "card" (a card fills the picture).
	Kind  string  `json:"kind"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Step is the take's step that plays or is held: -1 on a card before
	// the first.
	Step int `json:"step"`
	// Line is the line of the cue a card is, in the demo's file.
	Line int `json:"line,omitempty"`
	// From and To are the stretch of the run the segment shows, in the
	// take's seconds: a step's own time, less what of it nothing happened
	// in on a screen; a hold's and a card's are the moment they stay at.
	From float64 `json:"from"`
	To   float64 `json:"to"`
	// Text is a card's.
	Text string `json:"text,omitempty"`
	// Show is what the picture shows: one surface, or two side by side.
	Show []string `json:"show,omitempty"`
	// Diagrams are the project's diagrams the picture shows, by name: one,
	// or two side by side; none is the first of the project's. As is who
	// the scenario is in them. Flows are the lines a cue lights while the
	// step plays: each a pair of boxes.
	Diagrams []string    `json:"diagrams,omitempty"`
	As       string      `json:"as,omitempty"`
	Flows    [][2]string `json:"flows,omitempty"`
	// Window is where the window of what a step sent and found stands with
	// the diagram: at its "right", its "left" or its "top", or "" for under
	// it, at its bottom.
	Window string `json:"window,omitempty"`
	// Things are the transitions of one thing in the picture where it comes,
	// goes or changes as the segment begins, by its name: a surface
	// ("browser"), or "window", what stands with the diagram. What has none
	// goes by the segment's own transition (its camera's move).
	Things map[string]*Transition `json:"things,omitempty"`
	// HoldResponse is whether the step shows only what it sent, what came
	// back being shown with the step after it.
	HoldResponse bool `json:"holdResponse,omitempty"`
	// Directions are the project's own directions on the step's cues, which
	// its stage acts on.
	Directions []Direction `json:"directions,omitempty"`
	// Camera is how the camera comes to the segment's picture: nil is a cut.
	// Background is what is behind a card's words: "blur" (the stage, out of
	// focus and dimmed), "solid" (the card's own ground) or "clear" (the stage
	// as it is). Lead is how long a step waits, at its start, for the camera
	// to come to it: the step plays from then.
	Camera     *Camera     `json:"camera,omitempty"`
	Transition *Transition `json:"transition,omitempty"`
	Background string      `json:"background,omitempty"`
	Lead       float64     `json:"lead,omitempty"`
	// Until is when a card's last animation ends, where that is after its
	// end: the card stays until then, over what comes after it, which plays
	// under it. The video's time is the same.
	Until float64 `json:"until,omitempty"`
	// Card is a card smaller than the picture that the segment's picture
	// has beside what it shows: Show has "card" among its surfaces.
	Card *Laid `json:"card,omitempty"`
	// moves are a card's animations, at their times from its start, and said
	// whether its cue says them.
	moves []Move
	said  bool
}

// Laid is a card smaller than the picture, laid out beside the surfaces the
// picture shows, as one of them: its text and cue's line, what is behind
// its words, how large it is (a part of the picture) and where it stands.
type Laid struct {
	Text       string  `json:"text"`
	Line       int     `json:"line"`
	Background string  `json:"background,omitempty"`
	Scale      float64 `json:"scale"`
	Place      string  `json:"place"`
}

// midCard is a card as large as the picture partway through its step, at
// its time from the step's start.
type midCard struct {
	card Segment
	at   float64
}

// laidCard is a card smaller than the picture, as its cue says: at its step,
// a while after it begins, for how long, with its animations.
type laidCard struct {
	step      int
	at, lasts float64
	laid      Laid
	moves     []Move
	said      bool
}

// Subtitle is a subtitle and when it shows.
type Subtitle struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
	// At is how long after its step begins it shows ([at 1.5s]), and For
	// how long it stays ([for 4s]), where its cue says.
	At  float64 `json:"at,omitempty"`
	For float64 `json:"for,omitempty"`
	// Lines are the lines of the cues that say it, in the demo's file.
	Lines []int `json:"lines,omitempty"`
	// Voice is how long it takes to say, where a cue says so ([voice 4s]):
	// it stays that long, where that is longer than it takes to read.
	Voice float64 `json:"voice,omitempty"`
}

// Pace says how long things last in a video that no direction speaks of.
type Pace struct {
	// Exchange is how long a step lasts for each thing it sent or saw, and
	// Most the most a step lasts for them all.
	Exchange, Most float64
	// Meet is a step that only names what the scenario talks to, Check any
	// other step with nothing to send, and Failed a step that failed.
	Meet, Check, Failed float64
	// Card is a card that says no time.
	Card float64
	// Read is how long a subtitle of no words stays, and Word what each of
	// its words adds; End is how long the last picture stays.
	Read, Word, End float64
	// Screen is the least a step on a screen lasts: what it did stays that
	// long to be seen.
	Screen float64
	// Page is how long each page of a long file (the editor) or a command's
	// long output (the terminal) stays, which then show a page at a time: a
	// step whose text takes more than a page is held long enough for each.
	// 0 scrolls a file as its step plays, and shows a command's last lines.
	Page float64
	// Live cuts a show before an audience, whose time is the presenter's:
	// the directions that set a video's time do nothing, nothing is held to
	// be read, and the timeline goes as far as the run has come. Entered is
	// how many beats (cards and subtitles) the presenter has gone on to; a
	// timeline made again as the run goes on only grows.
	Live    bool
	Entered int
	// Row is which row of a Scenario Outline the take is, from 0, in a video
	// of them all.
	Row int
}

// DefaultPace is the pace of a video whose project sets none: slow enough to
// follow for someone who sees the system for the first time. What a step
// sent has time to be read before its answer comes, and the answer before
// the next step.
var DefaultPace = Pace{Exchange: 3.4, Most: 8, Meet: 0.9, Check: 1.8, Failed: 4, Card: 3, Read: 2, Word: 0.42, End: 2.5, Screen: 1.8}

// Cut makes the timeline of a take with a script's cues, in the flat look,
// which has no camera.
func Cut(take *Take, script *Script, pace Pace) *Timeline {
	return CutWith(take, script, pace, Style{})
}

// CutWith makes the timeline of a take with a script's cues, in a project's
// style: its look, and how its camera moves where the cues say nothing.
func CutWith(take *Take, script *Script, pace Pace, style Style) *Timeline {
	tl := &Timeline{Segments: []Segment{}, Subtitles: []Subtitle{}, Beats: []float64{}}
	if !pace.Live {
		tl.Page = pace.Page
	}
	// [auto] in the file has the video add gentle animations of its own: a
	// glide where the scene changes, and a blur as each card comes and goes.
	switch {
	case !style.Cues:
		tl.AutoBy = "project"
	case script != nil && slices.ContainsFunc(script.Cues, func(c Cue) bool {
		return slices.ContainsFunc(c.Directions, func(d Direction) bool { return d.Name == "auto" })
	}):
		style.Cues, style.Gentle, tl.AutoBy = false, true, "file"
		if style.Card == "" {
			style.Card = "blur"
		}
	}
	// The cues of each step: a cue belongs to the first step at or below
	// its anchor, and one below the last step to the end.
	cues := make([][]Cue, len(take.Steps)+1)
	if script != nil {
		// Where the take's steps are in the file as it is now: a video is cut
		// again after the file was edited, and its lines moved.
		lines, row, placed := script.Placed(take, pace.Row)
		if !placed {
			lines, row = nil, script.Rows[take.Line]
			for _, st := range take.Steps {
				lines = append(lines, st.Line)
			}
		}
		for _, c := range script.Cues {
			// What belongs to the Feature is the whole video's: of the rows
			// of a Scenario Outline, the first plays it.
			if pace.Row > 0 && c.Anchor == script.FeatureLine {
				continue
			}
			if row != nil {
				c.Text = fill(c.Text, row)
			}
			i := len(take.Steps)
			if c.Anchor != 0 {
				for j, line := range lines {
					if line >= c.Anchor {
						i = j
						break
					}
				}
			}
			cues[i] = append(cues[i], c)
		}
	}
	// Where the camera first comes on, and what the picture is of there:
	// before an audience, an introduction is read over that picture.
	opening := struct {
		step          int
		show, diagram []string
		as            string
	}{step: -1}
	for i, on := 0, true; i < len(take.Steps) && opening.step < 0; i++ {
		for _, c := range cues[i] {
			for _, d := range c.Directions {
				switch d.Name {
				case "cut":
					on = false
				case "action":
					on = true
				case "show":
					if opening.show = showSurfaces(d.Args); len(opening.show) == 1 && opening.show[0] == "auto" {
						opening.show = nil
					}
				case "diagram":
					opening.diagram, opening.as = showSurfaces(d.Args), ""
				case "as":
					opening.as = d.Args[0]
				}
			}
		}
		if on {
			opening.step = i
		}
	}
	t, camera := 0.0, true
	// When each step begins in the video: the moment its cue's times are
	// counted from.
	starts := make([]float64, len(take.Steps)+1)
	for i := range starts {
		starts[i] = -1
	}
	var laids []laidCard // cards smaller than the picture, laid beside the others
	var show []string    // what a direction says to show; nil follows the steps
	var diagram []string // the diagrams a cue went to
	as := ""             // who the scenario is in them
	window := ""         // where a cue has the window stand with the diagram
	open := -1           // the subtitle that shows, in tl.Subtitles
	last := -1           // the last step that ran so far
	played := false      // whether a step has played to the camera
	// before is what a picture that only holds shows: what the cues and the
	// steps say, but for windows of what a step said where no step has played
	// yet, which have nothing to show. An introduction is read over the
	// project's diagram there, where it has one, and the camera comes to the
	// windows with their step.
	// An introduction's own cue can say what it is read over ([show ...]):
	// opening is that, kept until the first step plays, whose cues say what
	// the step shows.
	var opened []string
	before := func(shows []string) []string {
		if !played && len(opened) > 0 {
			return slices.Clone(opened)
		}
		if !played && style.Mapped && onlyWindows(shows) {
			return []string{"diagram"}
		}
		return shows
	}
	// over is set where a live show's timeline ends for now: at a beat the
	// presenter has not gone on to, or a step that has not ended.
	over := false
	hold := func(d float64) {
		if d <= 0 || pace.Live {
			return
		}
		// The picture stays as the step left it: a screen's picture of what
		// a step did is taken after the step, up to where the next began.
		at := 0.0
		if last >= 0 {
			at = take.Steps[last].End
			if last+1 < len(take.Steps) && take.Steps[last+1].Start > at {
				at = take.Steps[last+1].Start
			}
		}
		tl.Segments = append(tl.Segments, Segment{Kind: "hold", Start: t, End: t + d, Step: last, From: at, To: at, Show: before(surfaces(show, take, last)), Diagrams: slices.Clone(diagram), As: as, Window: window})
		t += d
	}
	// was is the picture as it stood before the cues of the step that is
	// about to play were read: what they ask for starts with their step.
	var was *struct {
		show, diagram []string
		as, window    string
	}
	// closeSubtitle ends the subtitle that shows, once it had its time. What
	// waits for it meanwhile is the picture it was said over, not the one the
	// next step's cues ask for. An introduction, said before any step has
	// played, is read over the picture its first step begins on.
	closeSubtitle := func() {
		if open < 0 {
			return
		}
		s := &tl.Subtitles[open]
		stays := max(readingTime(s.Text, pace), s.Voice)
		// A cue that says how long it stays has it stay that long.
		if s.For > 0 {
			stays = s.For
		}
		if was != nil && played {
			now := *was
			now.show, now.diagram, now.as, now.window = show, diagram, as, window
			show, diagram, as, window = was.show, was.diagram, was.as, was.window
			hold(s.Start + stays - t)
			show, diagram, as, window = now.show, now.diagram, now.as, now.window
		} else {
			hold(s.Start + stays - t)
		}
		s.End = t
		if s.For > 0 && s.Start+s.For < t {
			s.End = s.Start + s.For
		}
		open = -1
	}
	play := func(i int, cs []Cue) {
		was = &struct {
			show, diagram []string
			as, window    string
		}{slices.Clone(show), slices.Clone(diagram), as, window}
		defer func() { was = nil }()
		lasts, speed, pause := -1.0, 1.0, 0.0
		var cards []Segment
		var mid []midCard // cards partway through the step
		var own []Direction
		var flows [][2]string
		var marks []Mark
		holdResponse := false
		subtitle := ""
		var said []int
		voice := 0.0
		// What the cues say of the camera for the step, of what it frames,
		// and of how the step's cards come and go; the camera's moves within
		// the scene, at their times from the step's start; the transitions of
		// one thing in the picture; and when what is said shows, and for how
		// long, where a cue says.
		var cam *Camera
		var moves, moved []Move
		things := map[string]*Transition{}
		sayAt, sayFor := 0.0, 0.0
		asked := func() *Camera {
			if cam == nil {
				cam = &Camera{}
			}
			return cam
		}
		saidFirst, any := false, false // whether what is said comes before the first card
		for _, c := range cs {
			text := false
			made := -1 // the card this cue makes
			isLaid, isMid := false, false
			var cardMoves []Move
			cardSaid := false // whether the cue says what the card does
			for k, d := range c.Directions {
				switch d.Name {
				case "cut":
					camera = false
				case "action":
					camera = true
				case "show":
					show = showSurfaces(d.Args)
					if len(show) == 1 && show[0] == "auto" {
						show = nil
					}
				case "diagram":
					// Another map: who the scenario is on it is said again.
					diagram, as = showSurfaces(d.Args), ""
				case "as":
					as = d.Args[0]
				case "window":
					if window = d.Args[0]; window == "bottom" {
						window = ""
					}
				case "hold":
					holdResponse = true
				case "mark":
					marks = append(marks, Mark{Box: d.Args[0], Text: strings.Join(d.Args[1:], " ")})
				case "flow":
					for k := 0; k+1 < len(d.Args); k++ {
						flows = append(flows, [2]string{d.Args[k], d.Args[k+1]})
					}
				case "lasts":
					v, _ := parseDuration(d.Args[0])
					lasts = v.Seconds()
				case "speed":
					speed, _ = parseSpeed(d.Args[0])
				case "voice":
					v, _ := parseDuration(d.Args[0])
					voice += v.Seconds()
				case "pause":
					pause = pace.Read
					if len(d.Args) == 1 {
						v, _ := parseDuration(d.Args[0])
						pause = v.Seconds()
					}
				case "look":
					style.Look = d.Args[0]
				case WhoCamera:
					// What the camera does, at its moment.
					said, motion, problem := readMotion(d.Name, d.Args, nil, style.Own[d.Name])
					if problem != "" {
						continue
					}
					m := style.Defaults.move(d.Name, said, motion)
					m.Cue = Ref{c.Line, k}
					moves = append(moves, m)
				case "at":
					v, _ := parseDuration(d.Args[0])
					sayAt = v.Seconds()
				case "for":
					v, _ := parseDuration(d.Args[0])
					sayFor = v.Seconds()
				case WhoAnimate:
					// An animation at its moment: of the card, from the card's
					// start, on its cue; of a surface, several or everything, from
					// the step's. On everything where the scene changes, with no
					// way, it is how the scene changes; on a surface with no way,
					// how it comes or goes there; one into another, so.
					said, motion, problem := readMotion(WhoAnimate, d.Args, nil, style.Own[WhoAnimate])
					if problem != "" {
						continue
					}
					isCard := slices.ContainsFunc(c.Directions, func(o Direction) bool { return o.Name == "card" })
					switch {
					case isCard || said.Of == "card":
						cardSaid = true
						m := style.Defaults.move(WhoAnimate, said, motion)
						m.Cue = Ref{c.Line, k}
						cardMoves = append(cardMoves, m)
					case said.Into != "" || said.Of == Everything && said.Way == "" && said.At == 0 && motion.goes(WayScene):
						x := style.Defaults.transition(said, motion)
						x.Cue = &Ref{c.Line, k}
						a := asked()
						a.Move, a.Over, a.Side, a.Ease, a.Cue, a.From, a.To = x.Kind, x.Over, x.Side, x.Ease, x.Cue, x.From, x.To
					case said.Of != Everything && (len(said.Also) == 0 || motion.Each) && said.Way == "" && said.At == 0 && motion.goes(WayScene) && !motion.Pose:
						// How a surface comes or goes there; one that goes as the
						// scene changes on the surfaces it names, of each.
						for _, of := range append([]string{said.Of}, said.Also...) {
							x := style.Defaults.transition(said, motion)
							x.Cue = &Ref{c.Line, k}
							things[of] = &x
						}
					default:
						m := style.Defaults.move(WhoAnimate, said, motion)
						m.Cue = Ref{c.Line, k}
						moved = append(moved, m)
					}
				case "card":
					said, _ := readCard(d.Args)
					dur := pace.Card
					if said.For > 0 {
						dur = said.For
					}
					card := Segment{Kind: "card", End: dur, Text: c.Text, Line: c.Line, Background: said.Background}
					switch {
					case said.Scale < 1 && !pace.Live:
						// Smaller than the picture: a surface beside the others,
						// as the step plays.
						place := said.Place
						if place == "" {
							place = "right"
						}
						laids = append(laids, laidCard{step: i, at: said.At, lasts: dur, laid: Laid{Text: c.Text, Line: c.Line, Background: said.Background, Scale: said.Scale, Place: place}})
						made, isLaid = len(laids)-1, true
					case said.At > 0 && !pace.Live:
						// Partway through the step: the step waits for it there.
						mid = append(mid, midCard{card: card, at: said.At})
						made, isMid = len(mid)-1, true
					default:
						cards = append(cards, card)
						made = len(cards) - 1
					}
					text = true
				default:
					own = append(own, d)
				}
			}
			switch {
			case made < 0:
			case isLaid:
				laids[made].moves = append(laids[made].moves, cardMoves...)
				laids[made].said = cardSaid
			case isMid:
				mid[made].card.moves = append(mid[made].card.moves, cardMoves...)
				mid[made].card.said = cardSaid
			default:
				cards[made].moves = append(cards[made].moves, cardMoves...)
				cards[made].said = cardSaid
			}
			if !any && (text || c.Text != "") {
				saidFirst, any = !text, true
			}
			if !text && c.Text != "" {
				subtitle = strings.TrimSpace(subtitle + " " + c.Text)
				said = append(said, c.Line)
			}
		}
		// putCard has a card take its time in the video here: its picture is
		// of the run at that moment of it (run).
		putCard := func(c Segment, step int, run float64) {
			// Where its cue says nothing of what the card does, it comes and
			// goes as the project's cards do (Style.Card): in reverse at its
			// start, but where the video opens on it, and forward to its end.
			if !c.said {
				c.moves = append(c.moves, cardDefault(style, len(tl.Segments) == 0, c.End)...)
			}
			c.Start, c.End, c.Step = t, t+c.End, step
			c.From, c.To = run, run
			for _, m := range c.moves {
				m.Start = t + m.At
				tl.Animations = append(tl.Animations, m)
			}
			c.moves = nil
			tl.Beats = append(tl.Beats, t)
			tl.Segments = append(tl.Segments, c)
			t = c.End
		}
		playCards := func() bool {
			for _, c := range cards {
				if pace.Live && len(tl.Beats) >= pace.Entered {
					over = true
					return false
				}
				closeSubtitle()
				if pace.Live {
					c.End = pace.Card
				}
				run := 0.0
				if last >= 0 {
					run = take.Steps[last].End
				}
				putCard(c, last, run)
			}
			return true
		}
		// later is what is said where its cue has it show a while after its
		// step begins ([at 1.5s]): it shows then, over the step as it plays.
		later := false
		playSubtitle := func() bool {
			if subtitle != "" {
				if pace.Live && len(tl.Beats) >= pace.Entered {
					over = true
					return false
				}
				if sayAt > 0 && !pace.Live {
					later = true
					return true
				}
				closeSubtitle()
				tl.Subtitles = append(tl.Subtitles, Subtitle{Start: t, End: t, Text: subtitle, Lines: said, Voice: voice, For: sayFor})
				tl.Beats = append(tl.Beats, t)
				open = len(tl.Subtitles) - 1
				// What is said before the camera comes on, with what to show.
				if !played && !camera && len(show) > 0 {
					opened = slices.Clone(show)
				}
				if n := len(tl.Segments); pace.Live && (n == 0 || tl.Segments[n-1].Kind == "card") {
					// Before an audience a subtitle shows before its steps ran, over
					// the picture as it stands. Where that is a card, or nothing yet
					// (a demo's introduction), it is the picture its step begins on.
					// It lasts as long as a card before it takes to go: before an
					// audience time stops at a beat's end, and a card that had not
					// gone by then would stay over the picture.
					stays := 0.1
					if n > 0 && style.camera() {
						stays += style.Transition
					}
					seg := Segment{Kind: "hold", Start: t, End: t + stays, Step: last, Show: before(surfaces(show, take, last)), Diagrams: slices.Clone(diagram), As: as, Window: window}
					if last >= 0 {
						seg.From = shownUntil(take, last, true)
					}
					// Where the camera has not come on yet and the steps before it
					// ran (a show runs what a demo sets up before its first beat),
					// the picture is the one the camera comes on to.
					if k := opening.step; k > last && k > 0 && take.Steps[k-1].Status == "passed" {
						seg.Step, seg.From = k-1, shownUntil(take, k-1, true)
						seg.Show, seg.Diagrams, seg.As = before(surfaces(opening.show, take, k)), slices.Clone(opening.diagram), opening.as
					}
					seg.To = seg.From
					tl.Segments = append(tl.Segments, seg)
					t += stays
				}
			}
			return true
		}
		// The cards of a step come before what is said at it. Below the last
		// step there is no step to wait for: its cues play in the order they
		// are written, so that a demo can end on a card.
		order := []func() bool{playCards, playSubtitle}
		if i >= len(take.Steps) && saidFirst {
			order = []func() bool{playSubtitle, playCards}
		}
		for _, part := range order {
			if !part() {
				return
			}
		}
		// The step begins here: its cues' times are counted from now. A card
		// as large as the picture partway through it stops the step's time
		// while it shows: what is at or after it in the step is later by it.
		starts[i] = t
		paused := func(at float64) float64 {
			by := 0.0
			for _, mc := range mid {
				if mc.at <= at+1e-9 {
					by += mc.card.End
				}
			}
			return by
		}
		for _, m := range moves {
			m.Start = t + m.At + paused(m.At)
			tl.Camera = append(tl.Camera, m)
		}
		for _, m := range moved {
			m.Start = t + m.At + paused(m.At)
			tl.Animations = append(tl.Animations, m)
		}
		for k := range laids {
			if laids[k].step == i {
				laids[k].at += paused(laids[k].at)
			}
		}
		// What is said a while after the step begins shows then: over the
		// step as it plays, or after it, the picture waiting for it.
		sayLater := func() {
			if !later {
				return
			}
			at := starts[i] + sayAt + paused(sayAt)
			if at >= t {
				hold(at - t)
				closeSubtitle()
				at = t
			} else if open >= 0 {
				// What was said before goes as this begins.
				tl.Subtitles[open].End = max(tl.Subtitles[open].Start, at)
				open = -1
			}
			tl.Subtitles = append(tl.Subtitles, Subtitle{Start: at, End: at, Text: subtitle, Lines: said, Voice: voice, At: sayAt, For: sayFor})
			k := sort.SearchFloat64s(tl.Beats, at)
			tl.Beats = slices.Insert(tl.Beats, k, at)
			open = len(tl.Subtitles) - 1
		}
		if i >= len(take.Steps) {
			sayLater()
			return
		}
		st := take.Steps[i]
		// A step that failed before an audience is not shown: the presenter
		// decides what the show does next.
		if pace.Live && st.Status != "passed" {
			over = true
			return
		}
		if pace.Live {
			lasts, speed, pause = -1, 1, 0
		}
		last = i
		shows := surfaces(show, take, i)
		from, to, dur := st.Start, st.End, 0.0
		if camera {
			dur = stepTime(st, pace)
			// A step on a screen lasts as long as it took, to where its
			// screen last changed: the video plays what happened.
			if on := onScreen(shows); len(on) > 0 && surfaceOf(st.Pack, st.Surface, filmedOf(take)) != "" && st.Status == "passed" {
				// What the screen showed until the next step began is this
				// step's doing.
				to = lastChange(take, on, st.Start, shownUntil(take, i, pace.Live))
				dur = max(to-from, pace.Screen)
			}
			dur /= speed
			if lasts >= 0 {
				dur = lasts
			}
			// A text of several pages stays for each: past the step, the
			// picture holds as long as its last pages need.
			if pace.Page > 0 && !pace.Live {
				pause += pagesHeld(st, dur, pause, pace.Page)
			}
		}
		if dur > 0 {
			seg := Segment{Kind: "step", Start: t, End: t + dur, Step: i, From: from, To: to, Show: shows, Directions: own, Diagrams: slices.Clone(diagram), As: as, Flows: flows, HoldResponse: holdResponse, Camera: cam, Window: window}
			if len(things) > 0 {
				seg.Things = things
			}
			// A card partway through the step: the step plays to there, the
			// card has its time, and the step goes on from where it was.
			slices.SortStableFunc(mid, func(a, b midCard) int { return cmp.Compare(a.at, b.at) })
			runAt := func(p float64) float64 { return from + (to-from)*p/dur }
			p := 0.0
			for _, mc := range mid {
				a := min(mc.at, dur)
				if a > p {
					part := seg
					part.Start, part.End, part.From, part.To = t, t+(a-p), runAt(p), runAt(a)
					if p > 0 {
						part.Camera, part.Things = nil, nil
					}
					tl.Segments = append(tl.Segments, part)
					t += a - p
					p = a
				}
				putCard(mc.card, i, runAt(p))
			}
			if p < dur {
				part := seg
				part.Start, part.End, part.From = t, t+(dur-p), runAt(p)
				if p > 0 {
					part.Camera, part.Things = nil, nil
				}
				tl.Segments = append(tl.Segments, part)
				t += dur - p
			}
			played = true
		}
		sayLater()
		// What the step's cues write in the boxes is there once the step is over.
		for _, m := range marks {
			m.At = t
			tl.Marks = append(tl.Marks, m)
		}
		if camera {
			hold(pause)
		}
	}
	for i := range take.Steps {
		if play(i, cues[i]); over {
			break
		}
	}
	if !over {
		play(len(take.Steps), cues[len(take.Steps)])
	}
	// The last subtitle stays to the end of the video, and the last picture a
	// moment longer. A demo that ends on a card ends on it: the card had its
	// time, and the picture before it does not come back.
	ending := open
	closeSubtitle()
	if n := len(tl.Segments); t > 0 && tl.Segments[n-1].Kind != "card" {
		hold(pace.End)
	}
	if ending >= 0 {
		if s := &tl.Subtitles[ending]; s.For <= 0 || s.Start+s.For > t {
			s.End = t
		}
	}
	tl.Starts = starts
	tl.Duration = round(t)
	for i := range tl.Segments {
		tl.Segments[i].Start, tl.Segments[i].End = round(tl.Segments[i].Start), round(tl.Segments[i].End)
	}
	for i := range tl.Subtitles {
		tl.Subtitles[i].Start, tl.Subtitles[i].End = round(tl.Subtitles[i].Start), round(tl.Subtitles[i].End)
	}
	for i := range tl.Camera {
		tl.Camera[i].Start = round(tl.Camera[i].Start)
	}
	for i := range tl.Animations {
		tl.Animations[i].Start = round(tl.Animations[i].Start)
	}
	for i := range tl.Starts {
		tl.Starts[i] = round(tl.Starts[i])
	}
	for i := range tl.Beats {
		tl.Beats[i] = round(tl.Beats[i])
	}
	for i := range tl.Marks {
		tl.Marks[i].At = round(tl.Marks[i].At)
	}
	direct(tl, take, style, pace.Live)
	layCards(tl, laids, style)
	untilOf(tl)
	return tl
}

// round keeps a time to the millisecond, so that a timeline reads the same
// wherever it is made.
func round(v float64) float64 { return math.Round(v*1000) / 1000 }

// stepTime is how long a step lasts in a video that says nothing of it.
func stepTime(st TakeStep, pace Pace) float64 {
	if st.Status != "passed" {
		return pace.Failed
	}
	said := 0
	for _, x := range st.Exchanges {
		if x.Sent != nil || x.Seen != nil {
			said++
		}
	}
	switch {
	case said > 0:
		return min(float64(said)*pace.Exchange, pace.Most)
	case len(st.Exchanges) > 0:
		return pace.Meet
	}
	return pace.Check
}

// shownUntil is how long a screen showed what a step did: until the camera had
// its picture, and in a video until the next step began. Before an audience
// the next step begins when the presenter says, and what a screen did while
// it waited (a clock, a cursor) is no part of the step.
func shownUntil(take *Take, i int, live bool) float64 {
	st := take.Steps[i]
	until := max(st.End, st.Settled)
	if !live && i+1 < len(take.Steps) && take.Steps[i+1].Start > until {
		until = take.Steps[i+1].Start
	}
	return until
}

// onScreen are the screens among the surfaces a step shows.
func onScreen(shows []string) []string {
	var out []string
	for _, s := range shows {
		if s == "browser" || s == "desktop" || slices.Contains(devices, s) {
			out = append(out, s)
		}
	}
	return out
}

// lastChange is when the screens a step shows last changed between two
// moments of the run: where the video leaves the step. With no change it is
// the first of the two.
func lastChange(take *Take, on []string, from, until float64) float64 {
	last := -1.0
	for _, shot := range take.Footage {
		if shot.At >= from && shot.At <= until && slices.Contains(on, shot.Surface) {
			last = shot.At
		}
	}
	if last < 0 {
		return from
	}
	return last
}

// readingTime is how long a subtitle stays at the least.
func readingTime(text string, pace Pace) float64 {
	return pace.Read + float64(len(strings.Fields(text)))*pace.Word
}

// devices are the surfaces of the mobile packs' devices, each a surface of
// its own, as each device says what it is: a phone, a tablet, a folding
// phone.
var devices = []string{"phone", "tablet", "foldable"}

// surfaces is what the picture shows at a step: what a direction said, or
// what the step's pack works on.
func surfaces(show []string, take *Take, step int) []string {
	if len(show) > 0 {
		return slices.Clone(show)
	}
	if step >= 0 && step < len(take.Steps) {
		if s := surfaceOf(take.Steps[step].Pack, take.Steps[step].Surface, filmedOf(take)); s != "" {
			return []string{s}
		}
	}
	return []string{"diagram"}
}

// surfaceOf is the screen a pack's step happens on, or "" for a pack with
// none: the one the step said it acted on, where the run filmed it (of a
// scenario with a phone and a tablet). A phone's app is on the device the
// run filmed. The steps of apps (app-core) are the same on a phone and on a
// desktop: they happen on the one that is recorded, a phone's device before
// a desktop.
func surfaceOf(pack, acted string, filmed []string) string {
	if acted != "" && slices.Contains(filmed, acted) {
		return acted
	}
	of := func(prefix string) bool { return pack == prefix || strings.HasPrefix(pack, prefix+"-") }
	first := func(of []string) string {
		for _, surface := range of {
			if slices.Contains(filmed, surface) {
				return surface
			}
		}
		return ""
	}
	switch {
	case of("web"):
		return "browser"
	case of("desktop"):
		return "desktop"
	case of("mobile"):
		if s := first(devices); s != "" {
			return s
		}
		return devices[0]
	case of("app"):
		return first(append(slices.Clone(devices), "desktop"))
	}
	return ""
}

// filmedOf are the screens a take has pictures of.
func filmedOf(take *Take) []string {
	var out []string
	for _, shot := range take.Footage {
		if !slices.Contains(out, shot.Surface) {
			out = append(out, shot.Surface)
		}
	}
	return out
}

// cardDefault is what a card does where its cue says nothing of it: it comes
// in reverse by the project's cards' animation (Style.Card) as it starts,
// unless the video opens on it, and goes forward by it to its end.
func cardDefault(style Style, opens bool, lasts float64) []Move {
	m, ok := motionNamed(WhoAnimate, style.Card, style.Own[WhoAnimate])
	if !ok || style.Card == "" || style.Card == "cut" || style.Card == "none" {
		return nil
	}
	var out []Move
	if !opens {
		out = append(out, style.Defaults.move(WhoAnimate, Cued{Motion: m.Name, Of: "card", Way: WayReverse, Options: map[string]string{}}, m))
	}
	gone := style.Defaults.move(WhoAnimate, Cued{Motion: m.Name, Of: "card", Way: WayForward, Options: map[string]string{}}, m)
	gone.At = max(0, lasts-gone.Over)
	return append(out, gone)
}

// untilOf has each card stay until its last animation ends, where that is
// after its end (Until): over what comes after it. A card at the video's end
// has the video as long.
func untilOf(tl *Timeline) {
	for i := range tl.Segments {
		c := &tl.Segments[i]
		if c.Kind != "card" {
			continue
		}
		c.Until = 0
		for _, m := range tl.Animations {
			if m.Surface == "card" && m.Cue.Line == c.Line && m.Start+m.Over > c.End+1e-6 {
				c.Until = max(c.Until, round(m.Start+m.Over))
			}
		}
		tl.Duration = max(tl.Duration, c.Until)
	}
}

// layCards lays each card smaller than the picture beside what the picture
// shows, from when it shows to when it goes: the segments there have it
// among their surfaces (split where it comes and goes), and its animations
// are of it. What the picture shows makes room for it as its own animation
// at its start has it come, and gives the room back as the one at its end
// has it go; at once where it has none.
func layCards(tl *Timeline, laids []laidCard, style Style) {
	for _, lc := range laids {
		if lc.step >= len(tl.Starts) || tl.Starts[lc.step] < 0 {
			continue
		}
		start := round(tl.Starts[lc.step] + lc.at)
		end := round(min(start+lc.lasts, tl.Duration))
		if end <= start {
			continue
		}
		moves := lc.moves
		if !lc.said {
			moves = append(moves, cardDefault(style, false, lc.lasts)...)
		}
		var comes, goes float64
		for _, m := range moves {
			m.Start = round(start + m.At)
			if m.Cue.Line == 0 {
				m.Cue.Line = lc.laid.Line
			}
			tl.Animations = append(tl.Animations, m)
			if math.Abs(m.Start-start) < 0.05 {
				comes = max(comes, m.Over)
			}
			if math.Abs(m.Start+m.Over-end) < 0.05 {
				goes = max(goes, m.Over)
			}
		}
		splitAt(tl, start)
		splitAt(tl, end)
		laid := lc.laid
		for i := range tl.Segments {
			seg := &tl.Segments[i]
			if seg.Kind == "card" || seg.Start < start-1e-6 || seg.End > end+1e-6 {
				continue
			}
			if !slices.Contains(seg.Show, "card") {
				seg.Show = append(slices.Clone(seg.Show), "card")
			}
			seg.Card = &laid
			if math.Abs(seg.Start-start) < 1e-6 && comes > 0 {
				seg.Camera = &Camera{Move: "merge", Over: comes}
			}
		}
		for i := range tl.Segments {
			if seg := &tl.Segments[i]; seg.Kind != "card" && math.Abs(seg.Start-end) < 1e-6 && goes > 0 {
				seg.Camera = &Camera{Move: "merge", Over: goes}
			}
		}
	}
}

// splitAt splits the segment that goes on across a moment in two there:
// the second plays on from where the first is, with no change of scene of
// its own.
func splitAt(tl *Timeline, at float64) {
	for i, seg := range tl.Segments {
		if seg.Kind == "card" || seg.Start >= at-1e-3 || seg.End <= at+1e-3 {
			continue
		}
		first, second := seg, seg
		first.End, second.Start = at, at
		if seg.Kind == "step" {
			// The run's moment there, as the step plays it: from once the
			// camera is there.
			from := seg.Start + seg.Lead
			k := 0.0
			if seg.End > from {
				k = math.Max(0, math.Min(1, (at-from)/(seg.End-from)))
			}
			first.To = seg.From + (seg.To-seg.From)*k
			second.From = first.To
		}
		second.Lead, second.Camera, second.Things = 0, nil, nil
		// Where the camera is still on its way to the step, the second waits
		// for it too.
		if seg.Kind == "step" && at < seg.Start+seg.Lead {
			first.Lead, second.Lead = at-seg.Start, seg.Start+seg.Lead-at
		}
		tl.Segments = slices.Insert(slices.Delete(tl.Segments, i, i+1), i, first, second)
		return
	}
}

// pageLines is how many lines a page of the editor or of the terminal shows
// (modules/editor, modules/terminal).
const pageLines = 34

// holdsFiles says an exchange is a file a step read, which the editor shows:
// a folder's, a bucket's, a container's.
var holdsFiles = regexp.MustCompile(`folder|bucket|container`)

// pagedText is the longest text of a step that the editor or the terminal
// shows, in lines, and how much of the step is left once it shows: a file
// shows as the step begins, and a command's output once the command is typed
// and has answered, as the stage plays it (stage.js, happening).
func pagedText(st TakeStep) (lines int, left float64) {
	var acts []core.Exchange
	for _, x := range st.Exchanges {
		if x.Sent != nil || x.Seen != nil {
			acts = append(acts, x)
		}
	}
	for k, x := range acts {
		if x.Seen == nil || x.Seen.Body == "" {
			continue
		}
		n, from := strings.Count(strings.TrimRight(x.Seen.Body, "\n"), "\n")+1, 0.0
		switch {
		case x.Kind == "command":
			// The command's line over what it printed, and how it ended
			// where that was not well.
			n++
			if x.Seen.Title != "exit code 0" {
				n++
			}
			back := 0.36
			if x.Sent != nil {
				back = 0.62
			}
			from = (float64(k) + back) / float64(len(acts))
		case holdsFiles.MatchString(x.Kind):
		default:
			continue
		}
		if n > lines {
			lines, left = n, 1-from
		}
	}
	return lines, left
}

// pagesHeld is how much longer than its pause the picture holds after a step
// whose text takes pages, so that each page shows for page seconds.
func pagesHeld(st TakeStep, dur, pause, page float64) float64 {
	lines, left := pagedText(st)
	pages := (lines + pageLines - 1) / pageLines
	if pages < 2 {
		return 0
	}
	return max(0, float64(pages)*page-(dur*left+pause))
}
