package demo

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What moves in a video, and how a cue says it. Two things move, apart:
//
//   - The camera ([camera ...]): one camera over the whole stage. It zooms
//     nearer, moves across, rotates round an anchor, and has a lens (fov) and
//     a depth of field (focus). It never turns a surface: every surface looks
//     different from where the camera is.
//   - Animations ([animate ...]): what a surface does, the card's and every
//     other, several together (browser + diagram), or the whole stage
//     (everything), at any moment: forward, from how it is to the
//     animation's end, or in reverse, played back. A phone spins, the stage
//     dissolves away, the browser dissolves in (reverse); a surface turns
//     into another.
//
// A cue of either has one shape:
//
//	[camera  <move>      <anchor>                                  <options> at <time> for <time>]
//	[animate <animation> <target> [+ target] <forward|reverse|into surface> <options> at <time> for <time>]
//
// Its first word is camera or animate, so a surface's name never starts a
// cue. The motion's name comes next, then what it is of: the camera's anchor
// (a surface, step for where the step acts, everything, or a place as 40% 30%)
// or an animation's target (a surface, card or everything), and for an
// animation the way it goes. Then its options, each known by its shape: an
// angle (25deg), how near (2x), how far (10%), a place in the picture (40%
// 30%), a side (left, right, up, down) and how it gets there (one of Eases).
// A value is where the motion leaves what it moved: zoom 1x and rotate 0deg
// are home. A camera move stays until the next, across changes of scene;
// what an animation leaves stays until another changes it.
//
// Each motion says which options it takes and their defaults (Motion). A
// project sets its own defaults in packs.demo.defaults, by who, motion and
// option ({camera: {rotate: {angle: 45deg}}}), and a cue's own win over both.
// A pack adds motions as the pack has its own (RegisterMotion), and a
// project's scripts add theirs (packs.demo.own): each takes every option.

// The two that move.
const (
	WhoCamera  = "camera"
	WhoAnimate = "animate"
)

// The ways an animation goes: forward, from how a surface is to the
// animation's end (it dissolves away, turns to the angle, goes to a place),
// or reverse, the same played back (it dissolves in, turns back to face you,
// comes back from the place); or into another surface. Without a way, it goes
// forward; on everything where the scene changes, it is how the scene
// changes (WayScene): what goes goes forward as what comes comes in reverse.
const (
	WayForward = "forward"
	WayReverse = "reverse"
	WayInto    = "into"
	WayScene   = "scene"
)

// fr are the two ways every animation of a surface goes.
var fr = []string{WayForward, WayReverse}

// Option is something a motion takes, by its name: angle, near, by, place,
// side, ease or for. Default is its value as a cue writes it ("30deg",
// "1.6x", "right"), "" where it has none.
type Option struct {
	Name    string `json:"name"`
	Default string `json:"default,omitempty"`
}

// Motion is a move of the camera, or an animation.
type Motion struct {
	Name string `json:"name"`
	// Doc says what it does, in a few words.
	Doc string `json:"doc"`
	// Anchor is whether a move of the camera names an anchor (it may), and
	// Ways the ways an animation can go: forward and reverse, into, and
	// "scene" where it can be how the scene changes.
	Anchor bool     `json:"anchor,omitempty"`
	Ways   []string `json:"ways,omitempty"`
	// Pose is an animation that leaves a surface somewhere (turned, moved,
	// larger), where the others leave it gone: reverse, it goes back from
	// there to how it plainly stands.
	Pose bool `json:"pose,omitempty"`
	// Each is an animation that goes as the scene changes on the surfaces
	// it names too, not only on everything: those go so, and the others as
	// the scene changes.
	Each bool `json:"each,omitempty"`
	// Takes are its options.
	Takes []Option `json:"takes"`
}

// takes reports the option of a motion by its name.
func (m Motion) takes(name string) (Option, bool) {
	for _, o := range m.Takes {
		if o.Name == name {
			return o, true
		}
	}
	return Option{}, false
}

// goes reports whether an animation can go a way.
func (m Motion) goes(way string) bool { return slices.Contains(m.Ways, way) }

// Eases are how a motion gets where it goes: smooth (it sets off and arrives
// gently), linear (at one pace) and snap (fast, and settling).
var Eases = []string{"smooth", "linear", "snap"}

// Targets are what the camera can be anchored on beside the surfaces: where
// the step acts, and the whole stage.
var Targets = []string{"step", "everything"}

// Everything is the target of an animation of the whole stage.
const Everything = "everything"

// Every option there is, in the order a cue writes them.
var optionOrder = []string{"angle", "near", "by", "place", "side", "ease", "for"}

func opts(defaults ...string) []Option {
	var out []Option
	for i := 0; i+1 < len(defaults); i += 2 {
		out = append(out, Option{defaults[i], defaults[i+1]})
	}
	return out
}

// motions are the motions of each of the two, in the order the docs and the
// studio list them.
var motions = map[string][]Motion{
	WhoCamera: {
		{Name: "zoom", Anchor: true, Doc: "comes nearer to its anchor: as near as near says, or as fills the picture with it; zoom everything is back to the whole stage", Takes: opts("near", "", "place", "", "ease", "smooth", "for", "1s")},
		{Name: "move", Anchor: true, Doc: "moves across, looking the same way: to its anchor, or by how far to a side of where it plainly stands", Takes: opts("by", "", "place", "", "side", "", "ease", "smooth", "for", "1.5s")},
		{Name: "rotate", Anchor: true, Doc: "goes round its anchor, or the stage's middle, to the angle: left and right round it, up and down over it", Takes: opts("angle", "30deg", "place", "", "side", "right", "ease", "smooth", "for", "2.5s")},
		{Name: "fov", Doc: "the lens: a narrower field of view has things nearer without the camera moving; with a zoom, it changes how deep the stage looks", Takes: opts("angle", "37deg", "ease", "smooth", "for", "1s")},
		{Name: "focus", Anchor: true, Doc: "has its anchor sharp and the rest soft, the farther the softer; focus everything has everything sharp", Takes: opts("place", "", "ease", "smooth", "for", "0.8s")},
	},
	WhoAnimate: {
		{Name: "dissolve", Ways: []string{WayForward, WayReverse, WayInto, WayScene}, Doc: "fades away, or in where it is not showing; into another, the one fades as the other comes", Takes: opts("ease", "smooth", "for", "0.5s")},
		{Name: "slide", Ways: []string{WayForward, WayReverse, WayScene}, Doc: "slides off to a side, or in going that way where it is not showing; reverse, the other way", Takes: opts("side", "left", "ease", "smooth", "for", "0.5s")},
		{Name: "wipe", Ways: []string{WayForward, WayReverse, WayScene}, Doc: "a line goes across, and it is gone behind it, or there behind it where it is not showing; reverse, the other way", Takes: opts("side", "left", "ease", "smooth", "for", "0.6s")},
		{Name: "iris", Ways: []string{WayForward, WayReverse, WayScene}, Doc: "closes into a circle at its middle, or opens from there where it is not showing", Takes: opts("ease", "smooth", "for", "0.6s")},
		{Name: "blur", Ways: []string{WayForward, WayReverse, WayInto, WayScene}, Doc: "goes out of focus, and away, or into focus where it is not showing", Takes: opts("ease", "smooth", "for", "0.5s")},
		{Name: "scale", Pose: true, Ways: []string{WayForward, WayReverse, WayScene}, Doc: "grows or shrinks to how near says, and stays so; reverse, from there back to its size", Takes: opts("near", "1.2x", "ease", "smooth", "for", "0.6s")},
		{Name: "spin", Pose: true, Ways: []string{WayForward, WayReverse, WayInto, WayScene}, Doc: "spins round on itself, a whole turn, and is as it was; reverse, the other way; into another, as it is edge on it is the other, which spins on to face", Takes: opts("angle", "360deg", "side", "right", "ease", "smooth", "for", "1s")},
		{Name: "flip", Pose: true, Ways: []string{WayForward, WayReverse, WayScene}, Doc: "turns over on its edge, top over bottom (up, down) or side over side (left, right), and is as it was; reverse, the other way", Takes: opts("angle", "360deg", "side", "up", "ease", "smooth", "for", "1s")},
		{Name: "turn", Pose: true, Ways: fr, Doc: "turns to face a side, as far as the angle, and stays so; reverse, to the other side", Takes: opts("angle", "30deg", "side", "right", "ease", "smooth", "for", "0.8s")},
		{Name: "move", Pose: true, Ways: fr, Doc: "goes to a place in the picture, its middle there, and stays; reverse, from there back to where it stands", Takes: opts("place", "50% 50%", "ease", "smooth", "for", "1s")},
		{Name: "morph", Ways: []string{WayInto}, Doc: "its frame goes to where the other stands and takes its shape, the one fading into the other", Takes: opts("ease", "smooth", "for", "0.8s")},
		{Name: "merge", Ways: []string{WayScene}, Each: true, Doc: "what is in both scenes goes from where it stands to where it stands in the next, and makes room; what comes fades in where it will be, and what goes fades away where it was", Takes: opts("ease", "smooth", "for", "0.9s")},
		{Name: "glide", Ways: []string{WayScene}, Doc: "the camera goes straight across the stage to the next scene; what the video picks where the project has auto and one scene has the other's surfaces, and in the layers look", Takes: opts("ease", "smooth", "for", "0.9s")},
		{Name: "swing", Ways: []string{WayScene}, Doc: "the camera swings round to the next scene, drawing back on the way; what the video picks where the project has auto, in the set look", Takes: opts("ease", "smooth", "for", "0.9s")},
	},
}

// RegisterMotion adds a move of the camera or an animation, as the pack has
// its own: a pack that builds on this one adds its own from its init, and its
// stage's scripts draw it (axxStage.cameraMove, axxStage.animation).
func RegisterMotion(who string, m Motion) {
	list := motions[who]
	if i := slices.IndexFunc(list, func(o Motion) bool { return o.Name == m.Name }); i >= 0 {
		list[i] = m
		return
	}
	motions[who] = append(list, m)
}

// Motions are the motions of one of the two, the pack's and the packs' that
// build on it.
func Motions(who string) []Motion { return slices.Clone(motions[who]) }

// motionNamed is a motion of one of the two by its name: the pack's, or, for
// a name the project's scripts add, one that can be anchored and go every
// way, and takes every option.
func motionNamed(who, name string, own []string) (Motion, bool) {
	for _, m := range motions[who] {
		if m.Name == name {
			return m, true
		}
	}
	if slices.Contains(own, name) {
		m := Motion{Name: name, Anchor: who == WhoCamera}
		if who == WhoAnimate {
			m.Ways = []string{WayForward, WayReverse, WayInto, WayScene}
		}
		for _, o := range optionOrder {
			m.Takes = append(m.Takes, Option{Name: o})
		}
		return m, true
	}
	return Motion{}, false
}

// motionNames are the names of the motions of one of the two, and a
// project's.
func motionNames(who string, own []string) []string {
	var out []string
	for _, m := range motions[who] {
		out = append(out, m.Name)
	}
	return append(out, own...)
}

var (
	angleWord   = regexp.MustCompile(`^(-?\d+(\.\d+)?)deg$`)
	nearWord    = regexp.MustCompile(`^(\d+(\.\d+)?)x$`)
	percentWord = regexp.MustCompile(`^(-?\d+(\.\d+)?)%$`)
)

// Cued is what a cue of one of the two says, word by word: the motion, what
// it is of (the camera's anchor, an animation's target), the way an animation
// goes and the surface it turns into, and the options it sets, as the cue
// writes them.
type Cued struct {
	Motion string
	Of     string
	// Also are the surfaces it animates beside Of, each after a +.
	Also []string
	Way  string
	Into string
	// Options are the options the cue sets, by name, as it writes them.
	Options map[string]string
	// At is when it starts after its step begins.
	At float64
}

// readMotion reads a cue's words after who. surfaces are what it can name
// (nil, where they are not known: the cut, which reads what the script has
// checked, takes any word there). own are the project's motions of who. It
// returns what is wrong, for a cue's problem.
func readMotion(who string, args []string, surfaces, own []string) (Cued, Motion, string) {
	s := Cued{Options: map[string]string{}}
	if len(args) == 0 {
		return s, Motion{}, fmt.Sprintf("%s takes what it does first, like [%s %s]", who, who, usageOf(who))
	}
	m, ok := motionNamed(who, args[0], own)
	if !ok && who == WhoAnimate && args[0] == "cut" {
		return s, m, "cut is a call, [cut], not an animation: where nothing is to animate, write no [animate] cue"
	}
	if !ok && who == WhoAnimate && args[0] == "none" {
		return s, m, "there is no animation none: the video animates only where a cue says, so where nothing is to animate, take the cue out"
	}
	if !ok {
		all := motionNames(who, own)
		msg := fmt.Sprintf("%s has no %q", who, args[0])
		if near := closest(args[0], all); near != "" {
			msg += fmt.Sprintf(": did you mean %s?", near)
		}
		return s, m, msg + ". It has " + strings.Join(all, ", ")
	}
	s.Motion = m.Name
	named := func(a string) bool {
		return surfaces == nil || slices.Contains(surfaces, a) || a == Everything || who == WhoCamera && slices.Contains(Targets, a) || who == WhoAnimate && a == "card"
	}
	i := 1
	// What it is of comes right after its name; an animation's way after
	// that.
	if i < len(args) && (m.Anchor || who == WhoAnimate) && !isOption(args[i]) && named(args[i]) {
		s.Of = args[i]
		i++
	}
	// An animation of several surfaces names each, joined by +.
	for who == WhoAnimate && i+1 < len(args) && args[i] == "+" {
		next := args[i+1]
		if !named(next) || next == Everything || next == "card" || s.Of == Everything || s.Of == "card" {
			return s, m, fmt.Sprintf("+ joins two surfaces an animation animates together, like [animate %s browser + diagram]; card and everything stand alone", m.Name)
		}
		s.Also = append(s.Also, next)
		i += 2
	}
	if who == WhoAnimate && i < len(args) {
		switch args[i] {
		case "in", "out", "place":
			of := strings.Join(append([]string{s.Of}, s.Also...), " + ")
			return s, m, fmt.Sprintf("an animation goes forward or reverse, not %s: [animate %s %s] goes forward, from how it is to the animation's end, and [animate %s %s reverse] is it played back", args[i], m.Name, of, m.Name, of)
		case WayForward, WayReverse:
			s.Way = args[i]
			i++
		case WayInto:
			if i+1 >= len(args) || !named(args[i+1]) || args[i+1] == Everything {
				return s, m, fmt.Sprintf("into names the surface it turns into, like [animate %s phone into browser]", m.Name)
			}
			s.Way, s.Into = WayInto, args[i+1]
			i += 2
		}
	}
	var place []string
	set := func(name, word string) string {
		if _, ok := m.takes(name); !ok {
			return fmt.Sprintf("%s %s does not take %s (%s): it takes %s", who, m.Name, optionName[name], word, takesOf(m))
		}
		if _, twice := s.Options[name]; twice {
			return fmt.Sprintf("%s %s says %s twice", who, m.Name, name)
		}
		s.Options[name] = word
		return ""
	}
	for ; i < len(args); i++ {
		a := args[i]
		var problem string
		switch {
		case (a == "at" || a == "for") && i+1 < len(args):
			v, err := parseDuration(args[i+1])
			if err != nil {
				return s, m, fmt.Sprintf("%s takes a time, like %s 1.5s", a, a)
			}
			if a == "at" {
				s.At = v.Seconds()
			} else {
				problem = set("for", args[i+1])
			}
			i++
		case isTime(a):
			problem = set("for", a)
		case angleWord.MatchString(a):
			problem = set("angle", a)
		case strings.HasSuffix(a, "°"):
			return s, m, fmt.Sprintf("write degrees as %sdeg, not %s", strings.TrimSuffix(a, "°"), a)
		case nearWord.MatchString(a):
			v, _ := strconv.ParseFloat(nearWord.FindStringSubmatch(a)[1], 64)
			if v < 0.2 || v > 8 {
				return s, m, fmt.Sprintf("how near is from 0.2x to 8x, not %s", a)
			}
			problem = set("near", a)
		case percentWord.MatchString(a):
			place = append(place, a)
		case slices.Contains(Sides, a):
			problem = set("side", a)
		case slices.Contains(Eases, a):
			problem = set("ease", a)
		default:
			return s, m, unknownWord(who, m, s, a, surfaces)
		}
		if problem != "" {
			return s, m, problem
		}
	}
	switch len(place) {
	case 0:
	case 1:
		if problem := set("by", place[0]); problem != "" {
			return s, m, problem
		}
	case 2:
		if problem := set("place", place[0]+" "+place[1]); problem != "" {
			return s, m, problem
		}
	default:
		return s, m, "a place in the picture is two percentages, across and down, like 40% 30%; one is how far, like 10%"
	}
	if who == WhoAnimate {
		if s.Of == "" {
			return s, m, fmt.Sprintf("animate %s names what it animates right after it: a surface, card or everything, like [animate %s phone]", m.Name, m.Name)
		}
		if s.Of == "card" && s.Way == WayInto {
			return s, m, "a card turns into no surface: its animations go forward or reverse"
		}
		way := s.Way
		if way == "" {
			// Without a way: forward, where it goes so; or else, on everything,
			// how the scene changes.
			if m.goes(WayForward) {
				way = WayForward
			} else {
				way = WayScene
			}
		}
		if !m.goes(way) || way == WayScene && s.Of != Everything && !m.Each {
			said := map[string]string{WayScene: "as the scene changes, on everything", WayInto: "into another surface"}[way]
			if said == "" {
				said = way
			}
			return s, m, fmt.Sprintf("animate %s does not go %s: it goes %s", m.Name, said, waysOf(m))
		}
		// How the scene changes is as the step begins: it has no moment of
		// its own.
		if way == WayScene && s.At != 0 {
			return s, m, fmt.Sprintf("animate %s goes as the scene changes, as the step begins: it takes no at", m.Name)
		}
	}
	return s, m, ""
}

// isOption reports whether a word is an option, a way or a time, and so not
// what a motion is of.
func isOption(a string) bool {
	return a == "at" || a == "for" || a == WayForward || a == WayReverse || a == WayInto || a == "+" || isTime(a) || angleWord.MatchString(a) || nearWord.MatchString(a) || percentWord.MatchString(a) || slices.Contains(Sides, a) || slices.Contains(Eases, a) || strings.HasSuffix(a, "°")
}

// waysOf lists the ways an animation goes, as a cue writes them.
func waysOf(m Motion) string {
	var out []string
	for _, w := range m.Ways {
		switch w {
		case WayInto:
			out = append(out, "into another surface")
		case WayScene:
			out = append(out, "as the scene changes (on everything, no way)")
		default:
			out = append(out, w)
		}
	}
	return strings.Join(out, ", ")
}

// unknownWord says what is wrong with a word a motion does not know.
func unknownWord(who string, m Motion, s Cued, word string, surfaces []string) string {
	if word == "on" {
		return fmt.Sprintf("%s %s names what it is of right after its name, like [%s %s phone]", who, m.Name, who, m.Name)
	}
	if surfaces != nil && (slices.Contains(surfaces, word) || word == Everything || slices.Contains(Targets, word)) {
		if who == WhoCamera && !m.Anchor {
			return fmt.Sprintf("camera %s has no anchor: it takes %s", m.Name, takesOf(m))
		}
		return fmt.Sprintf("%s %s names what it is of right after its name, like [%s %s %s]", who, m.Name, who, m.Name, word)
	}
	msg := fmt.Sprintf("%s %s does not know %q", who, m.Name, word)
	if surfaces != nil && (m.Anchor || who == WhoAnimate) && s.Of == "" {
		if near := closest(word, surfaces); near != "" {
			msg += fmt.Sprintf(": did you mean %s?", near)
		}
		msg += ". It names a surface (" + strings.Join(surfaces, ", ") + ")"
		if who == WhoCamera {
			msg += ", step, everything or a place"
		} else {
			msg += ", card or everything"
		}
		msg += ", and takes"
	} else {
		msg += ": it takes"
	}
	return msg + " " + takesOf(m)
}

// takesOf lists a motion's options as a cue writes them.
func takesOf(m Motion) string {
	var out []string
	for _, o := range m.Takes {
		out = append(out, optionUsage[o.Name])
	}
	out = append(out, "at 1s")
	return strings.Join(out, ", ")
}

// closest is the name of a list nearest a word, where one is near enough:
// what a cue may have meant.
func closest(word string, names []string) string {
	best, bestD := "", 3
	for _, n := range names {
		if d := distance(strings.ToLower(word), n); d < bestD {
			best, bestD = n, d
		}
	}
	return best
}

var optionName = map[string]string{
	"angle": "an angle", "near": "how near", "by": "how far", "place": "a place", "side": "a side", "ease": "how it gets there", "for": "a time",
}

var optionUsage = map[string]string{
	"angle": "an angle (25deg)", "near": "how near (2x)", "by": "how far (10%)", "place": "a place (40% 30%)",
	"side": "a side (left, right, up, down)", "ease": "how (" + strings.Join(Eases, ", ") + ")", "for": "for 1.5s",
}

func usageOf(who string) string {
	if who == WhoCamera {
		return "rotate phone left 30deg for 2s"
	}
	return "spin phone into browser"
}

// Move is a move of the camera, or an animation that is not how a scene
// changes, as the video plays it: from Start it goes, over Over seconds, to
// where it says, and stays there until the next (or, for the camera and what
// an animation leaves, the next scene). Every option has its value: the
// cue's, the project's default or the motion's.
type Move struct {
	Start float64 `json:"start"`
	Over  float64 `json:"over"`
	// Kind is its motion: of Motions(WhoCamera) or Motions(WhoAnimate).
	Kind string `json:"kind"`
	// Surface is the camera's anchor (a surface, step or everything; "" is
	// where it looks already), or what an animation animates (a surface or
	// everything). Way is how an animation goes: "" in place, "in" or "out".
	Surface string `json:"surface,omitempty"`
	Way     string `json:"way,omitempty"`
	// Angle is in degrees, Near how near (1 being the plain picture, or the
	// surface as it stands), By a part of the picture, Point a place in it
	// (parts of its width and height), Side a way and Ease how it gets
	// there.
	Angle float64     `json:"angle,omitempty"`
	Near  float64     `json:"near,omitempty"`
	By    float64     `json:"by,omitempty"`
	Point *[2]float64 `json:"point,omitempty"`
	Side  string      `json:"side,omitempty"`
	Ease  string      `json:"ease,omitempty"`
	// At is when it starts after its step begins, as the cue says, and Cue
	// the direction it is.
	At  float64 `json:"at,omitempty"`
	Cue Ref     `json:"cue"`
}

// Defaults are a project's defaults of the motions, by who, motion and
// option: packs.demo.defaults.
type Defaults map[string]map[string]map[string]any

// value is an option's value for a motion: the cue's, the project's, or the
// motion's own, as a cue writes it.
func (d Defaults) value(who string, m Motion, s Cued, name string) string {
	if v, ok := s.Options[name]; ok {
		return v
	}
	if v, ok := d[who][m.Name][name]; ok {
		return written(name, v)
	}
	o, _ := m.takes(name)
	return o.Default
}

// written is a project's default as a cue writes it: 45 is 45deg, 2 is 2x,
// 10 is 10%, 1.5 is 1.5s.
func written(name string, v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		n := strconv.FormatFloat(x, 'f', -1, 64)
		switch name {
		case "angle":
			return n + "deg"
		case "near":
			return n + "x"
		case "by":
			return n + "%"
		case "for":
			return n + "s"
		}
		return n
	}
	return fmt.Sprint(v)
}

// check reports what is wrong with a project's defaults: a motion or an
// option there is not, or a value of the wrong shape.
func (d Defaults) check(own map[string][]string) string {
	for _, who := range slices.Sorted(func(yield func(string) bool) {
		for k := range d {
			if !yield(k) {
				return
			}
		}
	}) {
		if who != WhoCamera && who != WhoAnimate {
			return fmt.Sprintf("packs.demo.defaults has camera and animate, not %q", who)
		}
		for name, options := range d[who] {
			m, ok := motionNamed(who, name, own[who])
			if !ok {
				return fmt.Sprintf("packs.demo.defaults.%s has no %q: it has %s", who, name, strings.Join(motionNames(who, own[who]), ", "))
			}
			for o, v := range options {
				if _, ok := m.takes(o); !ok {
					return fmt.Sprintf("packs.demo.defaults.%s.%s does not take %s: it takes %s", who, name, o, takesOf(m))
				}
				words := append([]string{name}, strings.Fields(written(o, v))...)
				if who == WhoAnimate {
					// An animation's default is of any of what it animates.
					words = append([]string{name, Everything}, strings.Fields(written(o, v))...)
					if !m.goes(WayForward) && !m.goes(WayScene) {
						words = append(words[:2], append([]string{WayInto, "card"}, words[2:]...)...)
					}
				}
				if _, _, problem := readMotion(who, words, nil, own[who]); problem != "" {
					return fmt.Sprintf("packs.demo.defaults.%s.%s.%s: %s", who, name, o, problem)
				}
			}
		}
	}
	return ""
}

// move is what a cue of the camera or an animation says, with every
// option's value.
func (d Defaults) move(who string, s Cued, m Motion) Move {
	mv := Move{Kind: kindOf(m), At: s.At, Surface: strings.Join(append([]string{s.Of}, s.Also...), " + "), Way: s.Way}
	for _, o := range m.Takes {
		v := d.value(who, m, s, o.Name)
		if v == "" {
			continue
		}
		switch o.Name {
		case "angle":
			mv.Angle, _ = strconv.ParseFloat(angleWord.FindStringSubmatch(v)[1], 64)
		case "near":
			mv.Near, _ = strconv.ParseFloat(nearWord.FindStringSubmatch(v)[1], 64)
		case "by":
			p, _ := strconv.ParseFloat(percentWord.FindStringSubmatch(v)[1], 64)
			mv.By = p / 100
		case "place":
			if a, b, ok := strings.Cut(v, " "); ok {
				x, _ := strconv.ParseFloat(strings.TrimSuffix(a, "%"), 64)
				y, _ := strconv.ParseFloat(strings.TrimSuffix(b, "%"), 64)
				mv.Point = &[2]float64{x / 100, y / 100}
			}
		case "side":
			mv.Side = v
		case "ease":
			mv.Ease = v
		case "for":
			t, _ := parseDuration(v)
			mv.Over = t.Seconds()
		}
	}
	return mv
}

// transition is what a cue of an animation that is how something changes
// says, with every option's value: how the scene changes, how a surface comes
// or goes as it does, how a card comes and goes.
func (d Defaults) transition(s Cued, m Motion) Transition {
	t := Transition{Kind: kindOf(m)}
	if s.Of != Everything && s.Of != "card" {
		t.From = s.Of
	}
	t.To = s.Into
	for _, o := range m.Takes {
		v := d.value(WhoAnimate, m, s, o.Name)
		if v == "" {
			continue
		}
		switch o.Name {
		case "angle":
			if a := angleWord.FindStringSubmatch(v); a != nil {
				t.Angle, _ = strconv.ParseFloat(a[1], 64)
			}
		case "place":
			if a, b, ok := strings.Cut(v, " "); ok {
				x, _ := strconv.ParseFloat(strings.TrimSuffix(a, "%"), 64)
				y, _ := strconv.ParseFloat(strings.TrimSuffix(b, "%"), 64)
				t.Point = &[2]float64{x / 100, y / 100}
			}
		case "side":
			t.Side = v
		case "ease":
			t.Ease = v
		case "for":
			if v != "" {
				x, _ := parseDuration(v)
				t.Over = x.Seconds()
			}
		}
	}
	return t
}

// isTime reports whether a word is a time, like 1.5s.
func isTime(word string) bool {
	_, err := parseDuration(word)
	return err == nil
}

// kindOf is what a motion is on the timeline: its name.
func kindOf(m Motion) string { return m.Name }
