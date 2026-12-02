package demo

import (
	"slices"
)

// The direction of a video, in a look that has a camera. The cut decides it
// where a demo's cues say nothing: a demo with no cue about it already moves.
//
// A video is scenes, one after another: a scene is a stretch whose picture is
// of the same things (the diagram; a browser; a phone beside the diagram),
// and a card is one too. What moves in it is apart (motion.go): a transition
// is how the video gets from one scene to the next, how one surface comes,
// goes or turns into another, and how a card comes and goes; the camera's
// moves and the surfaces' are what each does within a scene, at any moment.
// Where no cue says how the video gets to a scene, the cut picks: glide,
// where the camera goes straight across the set, or swing, where it swings
// round; in and out where only how near a scene is framed changes. Looks are
// the stage's looks.
//
// A pack that builds on this one adds its own motions (RegisterMotion) and
// draws them on the stage (axxStage.cameraMove, axxStage.surfaceMove,
// axxStage.move, axxStage.transition), and a project its own in packs.demo.
var (
	Sides = []string{"left", "right", "up", "down"}
	Looks = []string{LookSet, LookLayers, LookFlat}
)

// Framings are how near the cut frames a scene by itself: nearer than the
// plain picture (a step that failed), the whole set from afar (as a video
// ends), and the plain picture again.
var Framings = []string{"close", "set", "plain"}

// Style is how a project's demos look and move, where a demo's cues say
// nothing.
type Style struct {
	// Look is the stage's look: "" is flat, which has no camera.
	Look string
	// Cues is whether the video moves only where a cue says so, as it does
	// unless the project has auto: it picks moves of its own otherwise.
	// Gentle is [auto]'s: a glide where the scene changes and a blur for
	// cards, and no more.
	Cues, Gentle bool
	// Card is how a card comes and goes that says nothing of it: nothing,
	// unless the project has auto or says how.
	Card string
	// Move and Transition are how long a move and a card's coming take, in
	// seconds, that say no time.
	Move, Transition float64
	// Defaults are the project's defaults of the motions, Own the names of
	// the motions its scripts add, by who, and Backs how a surface turned
	// away from the camera shows. Move and Transition are what forOf falls
	// back on.
	Defaults Defaults
	Own      map[string][]string
	Backs    string
	// Mapped is whether the project has a diagram of its own: a map that is
	// whole before any step has played, where the map of what a scenario
	// talked to has nothing yet.
	Mapped bool
}

// forOf is how long a transition takes where its cue says no time: the
// project's default for it, or its own (motion.go); in and out, the cut's
// own, take as long as a glide.
func (s Style) forOf(kind string) float64 {
	if kind == "in" || kind == "out" {
		kind = "glide"
	}
	if m, ok := motionNamed(WhoAnimate, kind, s.Own[WhoAnimate]); ok {
		if t, err := parseDuration(s.Defaults.value(WhoAnimate, m, Cued{Options: map[string]string{}}, "for")); err == nil && t > 0 {
			return t.Seconds()
		}
	}
	if kind == "glide" || kind == "swing" {
		return s.Move
	}
	return s.Transition
}

// camera reports whether the look has a camera: every look but the flat one.
func (s Style) camera() bool { return s.Look != "" && s.Look != LookFlat }

// direct gives the timeline's segments their camera and their cards their
// transitions: what the cues said, and, where they said nothing, what the
// pictures before and after call for. A move has time of its own: a step it
// comes to begins once the camera is there (Segment.Lead), so everything
// after it is that much later. Before an audience (live) time is the
// presenter's, and a move plays as its step begins.
func direct(tl *Timeline, take *Take, st Style, live bool) {
	tl.Look, tl.Backs, tl.Auto = st.Look, st.Backs, !st.Cues && !st.Gentle
	if !st.camera() {
		// Without a camera there is nothing to direct: what the cues said of
		// it, and of the surfaces' moves, does nothing.
		tl.Look, tl.Camera, tl.Animations, tl.Backs = "", nil, nil, ""
		for i := range tl.Segments {
			tl.Segments[i].Camera, tl.Segments[i].Transition, tl.Segments[i].Things = nil, nil, nil
		}
		return
	}
	// added is how much longer each segment got, by its place.
	added := make([]float64, len(tl.Segments))
	var before *Segment // the last segment that is a picture, not a card
	framed := ""
	shown := map[string]bool{}
	for i := range tl.Segments {
		seg := &tl.Segments[i]
		if seg.Kind == "card" {
			if seg.Background == "" {
				seg.Background = "blur"
			}
			// What a card does is its animations, at their moments.
			seg.Transition = nil
			continue
		}
		seg.Transition = nil
		show := showOf(seg)
		for _, s := range show {
			shown[s] = true
		}
		asked := seg.Camera
		framing, move, over, side := "", "", st.Move, ""
		var cue *Ref
		if asked != nil {
			framing, move, side, cue = asked.Framing, asked.Move, asked.Side, asked.Cue
			if asked.Over > 0 {
				over = asked.Over
			}
		}
		// A transition is from one scene to the next: where the picture is of
		// the same things as before there is none. What a cue says of one
		// there is of what changes in the scene: the window under the diagram.
		same := before != nil && slices.Equal(showOf(before), show)
		if same {
			if move != "" && cue != nil {
				if seg.Things == nil {
					seg.Things = map[string]*Transition{}
				}
				if seg.Things["window"] == nil {
					t := &Transition{Kind: move, Side: side, Ease: asked.Ease, Cue: cue}
					if asked.Over > 0 {
						t.Over = asked.Over
					}
					seg.Things["window"] = t
				}
			}
			move, over, cue = "", st.Move, nil
		}
		// What a cue says of how a surface comes or goes here, where it neither
		// comes nor goes, is what it does as the step begins: forward.
		for name, t := range seg.Things {
			if name == "window" || before == nil || !slices.Contains(showOf(before), name) || !slices.Contains(show, name) {
				continue
			}
			// One that goes to where it stands in the next scene does so.
			if m, ok := motionNamed(WhoAnimate, t.Kind, st.Own[WhoAnimate]); ok && m.Each {
				continue
			}
			m := Move{Kind: t.Kind, Surface: name, Way: WayForward, Start: seg.Start, Over: t.Over, Side: t.Side, Ease: t.Ease}
			if m.Over <= 0 {
				m.Over = st.forOf(t.Kind)
			}
			if t.Cue != nil {
				m.Cue = *t.Cue
			}
			tl.Animations = append(tl.Animations, m)
			delete(seg.Things, name)
		}
		// What one thing in the picture does takes the project's time for a
		// transition where its cue says none.
		for _, t := range seg.Things {
			if t.Over <= 0 {
				t.Over = st.forOf(t.Kind)
			}
		}
		// A step that failed is looked at closely, where the project has the
		// video move by itself.
		if asked == nil && !st.Cues && !st.Gentle && seg.Kind == "step" && take != nil && seg.Step >= 0 && seg.Step < len(take.Steps) && take.Steps[seg.Step].Status != "passed" && take.Steps[seg.Step].Status != "" {
			framing = "close"
		}
		if framing == "plain" {
			framing = ""
		}
		// A hold keeps the framing of the step it holds.
		if asked == nil && seg.Kind == "hold" && before != nil && slices.Equal(showOf(before), show) {
			framing = framed
		}
		// Where no cue says how, the cut does: unless the project has the
		// camera move only where a cue says, and no cue says so here.
		if move == "" && before != nil && (!st.Cues || (asked != nil && same)) {
			move = moveBetween(showOf(before), show, framed, framing, st.Look)
			// [auto]'s are gentle: a glide.
			if st.Gentle && move == "swing" {
				move = "glide"
			}
			over = st.forOf(move)
		}
		seg.Camera = nil
		switch {
		case before == nil:
			// The first picture is there as the video begins.
			if framing != "" {
				seg.Camera = &Camera{Move: "cut", Framing: framing}
			}
		case move != "" && move != "cut":
			seg.Camera = &Camera{Move: move, Over: over, Framing: framing, Side: side, Cue: cue}
			if asked != nil && cue != nil {
				seg.Camera.Ease, seg.Camera.From, seg.Camera.To = asked.Ease, asked.From, asked.To
			}
			switch {
			case live:
			case seg.Kind == "step":
				seg.Lead = over
				added[i] = over
			case seg.End-seg.Start < over+0.4:
				// A picture that only holds stays until the camera is there,
				// and a moment more.
				added[i] = over + 0.4 - (seg.End - seg.Start)
			}
		case framing != "" || move == "cut":
			seg.Camera = &Camera{Move: "cut", Framing: framing, Cue: cue}
		}
		before, framed = seg, framing
	}
	// A video ends on the whole set, where it showed more than one surface
	// and its last picture only holds: unless that picture is of them all
	// already, and stays as it is.
	if n := len(tl.Segments); n > 0 && !live && !st.Cues && !st.Gentle && len(shown) > 1 {
		last := &tl.Segments[n-1]
		if last.Kind == "hold" && last.Camera == nil && framed != "set" && len(showOf(last)) < len(shown) {
			over := st.forOf("out") * 1.4
			last.Camera = &Camera{Move: "out", Over: over, Framing: "set"}
			if need := over + 1.6 - (last.End - last.Start); need > added[n-1] {
				added[n-1] = need
			}
		}
	}
	shift(tl, added)
	// Before an audience the show waits at the end of each beat until the
	// presenter goes on: a move plays within the beat it starts in, so that
	// it is seen to its end, and not halfway and then all at once.
	if live {
		fitBeats(tl.Camera, tl.Beats)
		fitBeats(tl.Animations, tl.Beats)
	}
}

// fitBeats has each move end by the end of the beat it starts in: it starts
// sooner, and where the beat is shorter than the move, it takes the beat.
func fitBeats(moves []Move, beats []float64) {
	for i := range moves {
		m := &moves[i]
		from, to := 0.0, -1.0
		for _, b := range beats {
			if b <= m.Start+1e-9 {
				from = b
			} else {
				to = b
				break
			}
		}
		if to < 0 || m.Start+m.Over <= to {
			continue
		}
		if m.Over > to-from {
			m.Over = round(to - from)
		}
		m.Start = round(to - m.Over)
	}
}

// showOf is what a segment's picture is of: the diagram, where it names none.
func showOf(seg *Segment) []string {
	if len(seg.Show) == 0 {
		return []string{"diagram"}
	}
	return seg.Show
}

// moveBetween is how the video gets from one picture to the next by itself:
// within a scene the camera's move to another framing (in: nearer; out:
// farther), or "" where it frames the same; from one scene to another the
// transition (swing, where the surfaces stand in one space and the camera
// swings round; glide otherwise, and where the one scene has the other's
// surfaces in it, or the whole set does).
func moveBetween(from, to []string, framed, framing, look string) string {
	if slices.Equal(from, to) {
		switch {
		case framed == framing:
			return ""
		case framing == "close" || framed == "set":
			return "in"
		default:
			return "out"
		}
	}
	within := func(a, b []string) bool {
		for _, s := range a {
			if !slices.Contains(b, s) {
				return false
			}
		}
		return true
	}
	if framing == "set" || framed == "set" || within(from, to) || within(to, from) || look == LookLayers {
		return "glide"
	}
	return "swing"
}

// shift makes each segment as much longer as added says, and everything
// after it as much later: the segments, the subtitles, the beats and the
// marks.
func shift(tl *Timeline, added []float64) {
	type span struct{ start, by float64 }
	var spans []span
	total := 0.0
	for i := range tl.Segments {
		seg := &tl.Segments[i]
		if added[i] > 0 {
			spans = append(spans, span{seg.Start, added[i]})
		}
		seg.Start = round(seg.Start + total)
		total += added[i]
		seg.End = round(seg.End + total)
	}
	if total == 0 {
		return
	}
	// A moment is later by what was added to the segments that began before it.
	later := func(at float64) float64 {
		by := 0.0
		for _, s := range spans {
			if s.start < at-1e-9 {
				by += s.by
			}
		}
		return round(at + by)
	}
	// A step's own time, from which its cues count, begins once the camera
	// has come to it: where the step begins, and what its cues have happen
	// from then, at its start too, are after what was added there.
	own := func(at float64) float64 {
		by := 0.0
		for _, s := range spans {
			if s.start < at+1e-9 {
				by += s.by
			}
		}
		return round(at + by)
	}
	for i := range tl.Subtitles {
		tl.Subtitles[i].Start, tl.Subtitles[i].End = later(tl.Subtitles[i].Start), later(tl.Subtitles[i].End)
	}
	for i := range tl.Beats {
		tl.Beats[i] = later(tl.Beats[i])
	}
	for i := range tl.Marks {
		tl.Marks[i].At = later(tl.Marks[i].At)
	}
	for i := range tl.Camera {
		tl.Camera[i].Start = own(tl.Camera[i].Start)
	}
	for i := range tl.Animations {
		tl.Animations[i].Start = own(tl.Animations[i].Start)
	}
	for i := range tl.Starts {
		if tl.Starts[i] >= 0 {
			tl.Starts[i] = own(tl.Starts[i])
		}
	}
	tl.Duration = round(tl.Duration + total)
}
