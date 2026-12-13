package demo

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Kind is a direction the pack knows: what it is written like, what it does,
// and what is wrong with a use of it.
type Kind struct {
	// Name is its first word. "lasts" is the one written as a time alone.
	Name string
	// Usage shows it as an author writes it; Doc says what it does, in a
	// video and before an audience.
	Usage string
	Doc   string
	// Text marks a direction that takes the cue's text for itself (a card's
	// title), so that it is no subtitle.
	Text bool
	// Check returns what is wrong with its arguments, or "".
	Check func(args []string) string
}

// Surfaces are what a video can show, of the pack's own: the diagram of what
// the scenario talks to, the screens the scenario drives, and what the step
// that plays sent and what came back, each in a window. Modules add
// theirs (RegisterModule), and a project its own (packs.demo.surfaces).
var Surfaces = []string{"diagram", "browser", "phone", "tablet", "foldable", "desktop", "sent", "seen"}

// CardBackgrounds are what can be behind a card's words: the stage out of
// focus and dimmed, a ground of the card's own, or the stage as it is.
var CardBackgrounds = []string{"blur", "solid", "clear"}

// CardPlaces are where a card smaller than the picture stands beside what
// the picture shows.
var CardPlaces = []string{"right", "left", "top", "bottom"}

// cardSaid is what a card's direction says: how long it stays (For, 0 where
// it says no time), when it shows (At, from its step's start), what is
// behind its words, how large it is (Scale: 1 is the whole picture, and
// less a surface beside the others) and where it stands then.
type cardSaid struct {
	For, At    float64
	Background string
	Scale      float64
	Place      string
}

// readCard reads a card's direction, or says what is wrong with it.
func readCard(args []string) (cardSaid, string) {
	c, times := cardSaid{Scale: 1}, 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "at":
			if i+1 >= len(args) {
				return c, "at takes a time from the step's start, like [card 3s at 1.5s]"
			}
			d, err := parseDuration(args[i+1])
			if err != nil {
				return c, fmt.Sprintf("at takes a time from the step's start, like [card 3s at 1.5s], not %q", args[i+1])
			}
			c.At = d.Seconds()
			i++
		case nearWord.MatchString(a):
			v, _ := strconv.ParseFloat(strings.TrimSuffix(a, "x"), 64)
			if v <= 0 || v > 1 {
				return c, fmt.Sprintf("a card is as large as the picture (1x) or smaller, like 0.5x, not %s", a)
			}
			c.Scale = v
		case slices.Contains(CardPlaces, a):
			c.Place = a
		case slices.Contains(CardBackgrounds, a):
			if c.Background != "" {
				return c, "card takes one background, like [card 3s solid]"
			}
			c.Background = a
		default:
			d, err := parseDuration(a)
			if err != nil {
				return c, fmt.Sprintf("card takes how long it stays (3s), when (at 1s), how large (0.5x), where it stands (%s) and what is behind its words (%s), like [card 3s at 1s 0.5x right solid], not %q", strings.Join(CardPlaces, ", "), strings.Join(CardBackgrounds, ", "), a)
			}
			c.For = d.Seconds()
			times++
		}
	}
	if times > 1 {
		return c, "card takes one time for how long it stays, like [card 3s at 1s], and its title after the bracket"
	}
	if c.Place != "" && c.Scale >= 1 {
		return c, "a card as large as the picture stands beside nothing: give it a size, like [card 3s 0.5x " + c.Place + "]"
	}
	return c, ""
}

// Windows are the places the window of what a step sent and found has with
// the diagram: at its bottom, where it stands by itself, at its top, or at
// one of its sides.
var Windows = []string{"bottom", "top", "left", "right"}

// kinds are the directions, by name.
var kinds = map[string]Kind{}

// Register adds a direction, as the pack adds its own. A pack that builds on
// this one adds its directions from its init.
func Register(k Kind) { kinds[k.Name] = k }

// Kinds are the directions the pack knows, by name.
func Kinds() []Kind {
	out := make([]Kind, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func init() {
	Register(Kind{
		Name: "lasts", Usage: "[2s]",
		Doc: "The step below lasts this long in the video, however long it ran. [0s] is a cut: the step runs, and the video shows none of it. Before an audience it does nothing.",
		Check: func(args []string) string {
			if len(args) != 1 {
				return "a time alone says how long the step below lasts in the video, like [2s]: it takes nothing else"
			}
			return ""
		},
	})
	Register(Kind{
		Name: "speed", Usage: "[speed 4x]",
		Doc: "The step below plays this many times as fast: [speed 4x] faster, [speed 0.5x] slower. Before an audience it does nothing.",
		Check: func(args []string) string {
			if len(args) != 1 {
				return "speed takes how many times as fast, like [speed 4x] or [speed 0.5x]"
			}
			if _, err := parseSpeed(args[0]); err != nil {
				return err.Error()
			}
			return ""
		},
	})
	Register(Kind{
		Name: "voice", Usage: "[voice 4.2s]",
		Doc: "What the cue says takes this long to say: its subtitle stays at least that long, however quickly it is read. For a video with a voice, which a line must not be cut short for. Before an audience it does nothing.",
		Check: func(args []string) string {
			if len(args) != 1 {
				return "voice takes how long the cue's words take to say, like [voice 4.2s]"
			}
			if _, err := parseDuration(args[0]); err != nil {
				return err.Error()
			}
			return ""
		},
	})
	Register(Kind{
		Name: "at", Usage: "[at 1.5s]",
		Doc:   "What the cue says shows this long after the step below begins, over the step as it plays, in place of as it begins. Before an audience it does nothing: what is said shows as the presenter goes on.",
		Check: oneTime("at takes how long after its step begins what the cue says shows, like [at 1.5s]"),
	})
	Register(Kind{
		Name: "for", Usage: "[for 4s]",
		Doc:   "What the cue says stays this long, however long it takes to read, and however long until something else is said.",
		Check: oneTime("for takes how long what the cue says stays, like [for 4s]"),
	})
	Register(Kind{
		Name: "pause", Usage: "[pause 2s]",
		Doc: "The picture holds this long after the step below. Before an audience it does nothing: the presenter decides when to go on.",
		Check: func(args []string) string {
			if len(args) > 1 {
				return "pause takes one time, like [pause 2s]"
			}
			if len(args) == 1 {
				if _, err := parseDuration(args[0]); err != nil {
					return err.Error()
				}
			}
			return ""
		},
	})
	Register(Kind{
		Name: "auto", Usage: "[auto]",
		Doc:   "Has the video add gentle animations of its own where no cue says: a glide where the scene changes, and a blur as each card comes and goes. Write it once, on the file's first cue. The studio shows what it adds, each to adopt as a cue of its own, or turns it off.",
		Check: noArgs("auto"),
	})
	Register(Kind{
		Name: "cut", Usage: "[cut]",
		Doc:   "A call, as a director's \"Cut!\": the camera stops before the step below; the steps run, and the video shows none of them until [action].",
		Check: noArgs("cut"),
	})
	Register(Kind{
		Name: "action", Usage: "[action]",
		Doc:   "A call, as a director's \"Action!\": the camera starts again with the step below, after a [cut].",
		Check: noArgs("action"),
	})
	Register(Kind{
		Name: "card", Usage: "[card 3s] A title", Text: true,
		Doc: "A card with the cue's text, as the step below begins or a while after (at 1.5s), for this long (3 seconds when it says no time), with what is behind its words: blur (the default: the stage, out of focus and dimmed), solid (a ground of its own) or clear (the stage as it is). As large as the picture, the video waits for it, partway through a step too; smaller (0.5x), it is a surface beside what the picture shows, at its right, left, top or bottom, and the video goes on beside it. It is a surface: [animate slide card up] on its cue has it come and go so. Before an audience it stays until the presenter goes on.",
		Check: func(args []string) string {
			_, problem := readCard(args)
			return problem
		},
	})
	Register(Kind{
		Name: "show", Usage: "[show browser + diagram]",
		Doc: "What the picture shows from the step below on: " + strings.Join(Surfaces, ", ") + ", two of them side by side with a + between, or auto, which follows the steps again.",
		Check: func(args []string) string {
			if n := len(showSurfaces(args)); n == 0 || n > 2 {
				return "show takes what to show: " + strings.Join(Surfaces, ", ") + ", two of them like [show browser + diagram], or auto"
			}
			return ""
		},
	})
}

func init() {
	Register(Kind{
		Name: "diagram", Usage: "[diagram checkout]",
		Doc: "The diagram the picture shows from the step below on: one of the project's (packs.demo.diagrams), by its name, or two side by side, like [diagram stored + announced]. The picture shows two things at the most, so two diagrams are shown by themselves, with no screen beside them.",
		Check: func(args []string) string {
			if n := len(showSurfaces(args)); n < 1 || n > 2 {
				return "diagram takes the name of one of the project's diagrams, like [diagram checkout], or of two, like [diagram stored + announced]"
			}
			return ""
		},
	})
	Register(Kind{
		Name: "mark", Usage: "[mark billing ✓]",
		Doc: "Writes something in a box of the diagram once the step below is over, where it stays: a check mark, an emoji, a few words. It is for a box the scenario does not talk to, so that the picture can still say what happened there; it is drawn as what a cue tells, apart from what the run saw.",
		Check: func(args []string) string {
			if len(args) < 2 {
				return "mark takes a box of the diagram and what to write in it, like [mark billing ✓]"
			}
			return ""
		},
	})
	Register(Kind{
		Name: "hold", Usage: "[hold response]",
		Doc: "The step below shows what it sent, and what came back shows with the step after it: for a step that sends a request and gets its answer, where the next cue is the one that says what the answer is.",
		Check: func(args []string) string {
			if len(args) != 1 || args[0] != "response" {
				return "hold takes what to hold: [hold response] keeps what came back for the next step"
			}
			return ""
		},
	})
	Register(Kind{
		Name: "as", Usage: "[as courier]",
		Doc: "Who the scenario is, from the step below on: a box of the diagram, which what the scenario sends then comes from. It holds until the cue that goes to another diagram.",
		Check: func(args []string) string {
			if len(args) != 1 {
				return "as takes the name of a box of the diagram, like [as courier]"
			}
			return ""
		},
	})
	Register(Kind{
		Name: "flow", Usage: "[parcels --> addresses]",
		Doc: "Lights a line of the diagram while the step below plays: something one part of the system sends another, which the scenario cannot see. Several in a row, like [shop --> portal --> parcels], light one after the other.",
		Check: func(args []string) string {
			if len(args) < 2 || slices.Contains(args, "") {
				return "an arrow joins two boxes of the diagram, like [parcels --> addresses]"
			}
			return ""
		},
	})
}

func init() {
	Register(Kind{
		Name: "look", Usage: "[look set]",
		Doc: "The look of the whole video, on a cue of the Feature: " + strings.Join(Looks, ", ") + ". In set the surfaces stand in one space and a camera moves between them; in layers they face the viewer, one behind another; flat is side by side, one cut after another. Without it the look is the project's (packs.demo.look).",
		Check: func(args []string) string {
			if len(args) != 1 {
				return "look takes one look, like [look set]"
			}
			return ""
		},
	})
	Register(Kind{
		Name: WhoCamera, Usage: "[camera rotate phone left 30deg at 1s for 2s]",
		Doc: "What the camera does, at a moment after the step below begins (at 1s; at once where it says none): " + motionList(WhoCamera) + ". The camera is one, over the whole stage: it moves, and every surface looks different from where it is. Its move's name comes first, then its anchor (a surface, step for where the step acts, everything, or a place as 40% 30%), then its options: an angle (25deg), how near (2x, the plain picture being 1x), how far (25%), a side, how it gets there (" + strings.Join(Eases, ", ") + ") and for how long (for 1.5s). It goes there and stays until the next move, across changes of scene. What it leaves out is the project's default (packs.demo.defaults.camera), or the move's own. In a look that has a camera; a move adds no time to the video.",
		// checkDirection checks it, with the surfaces and motions the project
		// has.
	})
	Register(Kind{
		Name: WhoAnimate, Usage: "[animate spin phone into browser for 1s]",
		Doc: "What a surface does, or the whole stage: " + motionList(WhoAnimate) + ". The animation's name comes first, then what it animates (a surface, several joined by +, card or everything), then the way it goes: forward (the default), reverse (the same motion the other way) or into another surface; on everything with no way where the scene changes, it is how the scene changes. It takes a surface away where it shows, and brings it in where it does not. Then its options, as the camera's. What an animation leaves stays until another changes it; a card's own cue says what it does ([animate slide card up at 2s]). What it leaves out is the project's default (packs.demo.defaults.animate), or its own. Nothing moves that no cue says: where none says how a scene changes, it changes at once.",
	})
	Register(Kind{
		Name: "window", Usage: "[window right]",
		Doc: "Where the window of what a step sent and found stands with the diagram, from the step below on, in a look that has a camera: right or left, at that side of the diagram, which suits a narrow diagram and shows more of a payload; top, over it; or bottom, under it, as it stands without the direction. An upright video has it at the bottom.",
		Check: func(args []string) string {
			if len(args) != 1 || !slices.Contains(Windows, args[0]) {
				return "window takes where the window stands with the diagram: " + strings.Join(Windows, ", ") + ", like [window right]"
			}
			return ""
		},
	})
}

// motionList lists the motions of who, each with what it does.
func motionList(who string) string {
	var out []string
	for _, m := range motions[who] {
		out = append(out, m.Name+" ("+m.Doc+")")
	}
	return strings.Join(out, "; ")
}

// oneTime checks a direction that takes a time, and nothing else.
func oneTime(usage string) func([]string) string {
	return func(args []string) string {
		if len(args) != 1 {
			return usage
		}
		if _, err := parseDuration(args[0]); err != nil {
			return err.Error()
		}
		return ""
	}
}

func noArgs(name string) func([]string) string {
	return func(args []string) string {
		if len(args) > 0 {
			return fmt.Sprintf("%s takes nothing: write [%s]", name, name)
		}
		return ""
	}
}

// showSurfaces are the surfaces a show direction names: "browser + diagram"
// and "browser+diagram" are two.
func showSurfaces(args []string) []string {
	return strings.FieldsFunc(strings.Join(args, " "), func(r rune) bool { return r == '+' || r == ' ' })
}

// checkDirection returns what is wrong with a direction, or "". Custom are
// the directions a project adds, which its own stage acts on: the pack takes
// them as they are.
func checkDirection(d Direction, known Known) string {
	custom := known.Directions
	if slices.Contains(custom, d.Name) {
		return ""
	}
	k, ok := kinds[d.Name]
	if !ok {
		msg := fmt.Sprintf("there is no direction %q", d.Name)
		if near := nearest(d.Name, custom); near != "" {
			msg += fmt.Sprintf(": did you mean [%s]?", near)
		}
		return msg + " The directions are " + usages(custom) + "; a project adds its own in packs.demo.directions"
	}
	if k.Check != nil {
		if msg := k.Check(d.Args); msg != "" {
			return msg
		}
	}
	// What a cue shows is a surface the pack, one of its modules or the
	// project has.
	if d.Name == "show" {
		names := showSurfaces(d.Args)
		all := append(slices.Clone(Surfaces), known.Surfaces...)
		for _, n := range names {
			if n == "auto" && len(names) == 1 || slices.Contains(all, n) {
				continue
			}
			return fmt.Sprintf("show does not know %q: it shows %s, or auto; a project adds its own in packs.demo.surfaces", n, strings.Join(all, ", "))
		}
	}
	// A look is one the pack, one of its modules or the project has.
	if d.Name == "look" && len(d.Args) > 0 {
		if all := append(slices.Clone(Looks), known.Looks...); !slices.Contains(all, d.Args[0]) {
			return fmt.Sprintf("look does not know the look %q: it has %s; a project adds its own in packs.demo.looks", d.Args[0], strings.Join(all, ", "))
		}
	}
	// What the camera and an animation name is a surface the pack, a module
	// or the project has.
	if who := d.Name; who == WhoCamera || who == WhoAnimate {
		if _, _, problem := readMotion(who, d.Args, known.surfaces(), known.own()[who]); problem != "" {
			return problem
		}
	}
	// A diagram a cue goes to is one the project has.
	if d.Name == "diagram" {
		for _, name := range showSurfaces(d.Args) {
			if slices.Contains(known.Diagrams, name) {
				continue
			}
			if len(known.Diagrams) == 0 {
				return fmt.Sprintf("the project has no diagram %q: packs.demo.diagrams names none", name)
			}
			return fmt.Sprintf("the project has no diagram %q: packs.demo.diagrams has %s", name, strings.Join(known.Diagrams, ", "))
		}
	}
	return ""
}

// usages lists the directions as an author writes them.
func usages(custom []string) string {
	var out []string
	for _, k := range Kinds() {
		out = append(out, k.Usage)
	}
	for _, c := range custom {
		out = append(out, "["+c+"]")
	}
	return strings.Join(out, ", ")
}

// nearest is the direction whose name is closest to a word, when one is
// close: a letter or two off.
func nearest(word string, custom []string) string {
	names := append([]string{}, custom...)
	for _, k := range Kinds() {
		if k.Name != "lasts" && k.Name != "flow" {
			names = append(names, k.Name)
		}
	}
	best, bestD := "", 3
	for _, n := range names {
		if d := distance(strings.ToLower(word), n); d < bestD {
			best, bestD = n, d
		}
	}
	return best
}

// distance is the number of letters to change, add or drop to make a into b.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
