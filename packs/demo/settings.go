package demo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Settings are the pack's section of axx.yaml, packs.demo.
type Settings struct {
	// Directions are the project's own directions, which its stage acts on.
	Directions []string `json:"directions,omitempty"`
	// Surfaces are the project's own surfaces, which its scenes draw:
	// [show terminal] shows the scene its script registers under that name.
	Surfaces []string `json:"surfaces,omitempty"`
	Theme    Theme    `json:"theme,omitzero"`
	// Scenes and Styles are the project's own scripts and stylesheets for
	// the stage, loaded after the pack's.
	Scenes []string `json:"scenes,omitempty"`
	Styles []string `json:"styles,omitempty"`
	// Diagrams are the project's diagrams of its system, by name: files of
	// Mermaid flowcharts or sequence diagrams. A demo starts on the first, and a cue goes to
	// another ([diagram name]).
	Diagrams Diagrams `json:"diagrams,omitzero"`
	// Soundtrack is how a video's sound is made: nothing, without it.
	Soundtrack Soundtrack `json:"soundtrack,omitzero"`
	// Size is the video's, like 1920x1080, and FPS its frames a second.
	Size string `json:"size,omitempty"`
	FPS  int    `json:"fps,omitempty"`
	// Look is the look of the project's demos: "set" (the default),
	// "layers", "flat", or one of the project's own (Own.Look).
	Look string `json:"look,omitempty"`
	// Auto is whether the video adds animations of its own where its cues
	// say nothing: false, the default, has everything that moves be a cue
	// of the file; true has the video pick how a scene changes, have the
	// camera come in on a step that failed and draw back as it ends, and
	// cards blur in and out. Card is how a card comes and goes where its cue
	// says nothing: no way, unless the project says one here (with auto,
	// blur).
	Auto *bool  `json:"auto,omitempty"`
	Card string `json:"card,omitempty"`
	// Own are the project's own motions and looks, which its scripts register
	// on the stage, as a cue names them: the camera's moves
	// (axxStage.cameraMove), the animations (axxStage.animation) and the
	// looks (axxStage.look).
	Own struct {
		Camera  []string `json:"camera,omitempty"`
		Animate []string `json:"animate,omitempty"`
		Look    []string `json:"look,omitempty"`
	} `json:"own,omitzero"`
	// Defaults are the project's own defaults of the motions, by who (camera,
	// animate), motion and option, each as a cue writes it:
	// {camera: {rotate: {angle: 45deg, for: 3s}}}. A cue's own win.
	Defaults Defaults `json:"defaults,omitempty"`
	// Backs is how a surface shows that is turned away from the camera:
	// "plain" (the default: its back, with nothing drawn on it), "hidden" or
	// "mirrored" (what is drawn on it, seen through).
	Backs string `json:"backs,omitempty"`
	// Screens is how the scenarios' screens are taken: "full" (the default:
	// a phone's and a desktop's every pixel, and a page finer than its own
	// where it stands still) or "half".
	Screens string `json:"screens,omitempty"`
	// Pace is how fast the project's demo videos go, where it differs from
	// the pack's: seconds, each 0 where the project says nothing.
	Pace struct {
		Read     float64 `json:"read,omitempty"`
		Word     float64 `json:"word,omitempty"`
		Exchange float64 `json:"exchange,omitempty"`
		Check    float64 `json:"check,omitempty"`
		Screen   float64 `json:"screen,omitempty"`
		Card     float64 `json:"card,omitempty"`
		End      float64 `json:"end,omitempty"`
		Page     float64 `json:"page,omitempty"`
	} `json:"pace,omitzero"`

	// footage is the folder a take's pictures are in: its own.
	footage string
	// mermaid is Mermaid's library on this machine, for a project with
	// diagrams.
	mermaid string
	// hand is the folder with what draws the hand that works a phone
	// (handFiles), on this machine: "" draws it flat.
	hand string
}

// Diagrams are a project's diagrams: each one's file by its name, and the
// names in the order axx.yaml has them.
type Diagrams struct {
	Names []string
	Files map[string]string
}

// UnmarshalJSON reads the diagrams as a mapping of name to file, keeping its
// order.
func (d *Diagrams) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return errors.New("packs.demo.diagrams is a mapping of a diagram's name to its file")
	}
	d.Files = map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return err
		}
		var file string
		if err := dec.Decode(&file); err != nil {
			return fmt.Errorf("packs.demo.diagrams.%v is a file's path: %w", key, err)
		}
		name, _ := key.(string)
		d.Names = append(d.Names, name)
		d.Files[name] = file
	}
	return nil
}

// IsZero reports whether the project has no diagrams.
func (d Diagrams) IsZero() bool { return len(d.Names) == 0 }

// MarshalJSON writes the diagrams as they are read.
func (d Diagrams) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, name := range d.Names {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(name)
		v, _ := json.Marshal(d.Files[name])
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// Theme is the look of a project's demos.
type Theme struct {
	// Caller names whoever uses the system, and gives them a box in the
	// diagram: the scenario's side of every exchange. Without it there is
	// no such box.
	Caller string `json:"caller,omitempty"`
	// Steps is whether the video says, in a line, which step it shows.
	Steps *bool `json:"steps,omitempty"`
	// Mode is "dark" (the default) or "light": the pack's colors on a dark
	// ground, or on a light one, as axx's site has the two.
	Mode string `json:"mode,omitempty"`
	// Colors are the stage's colors, by name: background, surface, rule,
	// text, muted, line, sent, seen, failed, accent, mark.
	Colors map[string]string `json:"colors,omitempty"`
	// Font is the font the diagram is drawn in.
	Font string `json:"font,omitempty"`
}

// size is the page the video is taken of, in CSS pixels, and how many of the
// video's pixels each is: the page's short side is always 720, so that a demo
// looks the same at every size, and an upright video (a phone's) has its
// letters as large as a wide one's.
func (s Settings) size() (width, height int, scale float64) {
	w, h := 1920, 1080
	if a, b, ok := strings.Cut(s.Size, "x"); ok {
		if x, err := strconv.Atoi(a); err == nil && x >= 320 {
			if y, err := strconv.Atoi(b); err == nil && y >= 240 {
				w, h = x, y
			}
		}
	}
	scale = float64(min(w, h)) / 720
	return int(float64(w)/scale + 0.5), int(float64(h)/scale + 0.5), scale
}

// pace is the pace of the project's demo videos: the pack's, with what the
// project sets of its own.
func (s Settings) pace() Pace {
	p := DefaultPace
	for _, v := range []struct {
		set float64
		to  *float64
	}{{s.Pace.Read, &p.Read}, {s.Pace.Word, &p.Word}, {s.Pace.Exchange, &p.Exchange}, {s.Pace.Check, &p.Check}, {s.Pace.Screen, &p.Screen}, {s.Pace.Card, &p.Card}, {s.Pace.End, &p.End}, {s.Pace.Page, &p.Page}} {
		if v.set > 0 {
			*v.to = v.set
		}
	}
	p.Most = max(p.Most, p.Exchange)
	return p
}

// style is how the project's demos look and move where their cues say
// nothing: in the set, with a camera that picks its own moves, and cards the
// set goes out of focus behind.
func (s Settings) style() Style {
	auto := s.Auto != nil && *s.Auto
	st := Style{Look: LookSet, Cues: !auto, Move: 0.9, Transition: 0.5, Mapped: len(s.Diagrams.Names) > 0, Defaults: s.Defaults, Own: s.known().own(), Backs: "plain"}
	if s.Backs != "" {
		st.Backs = s.Backs
	}
	if auto {
		st.Card = "blur"
	}
	if s.Card != "" {
		st.Card = s.Card
		// No animation: the card is there, and gone, at once.
		if st.Card == "none" {
			st.Card = ""
		}
	}
	if s.Look != "" {
		st.Look = s.Look
	}
	return st
}

// fine is whether the scenarios' screens are taken as fine as they are: a
// demo is made to be looked at, so they are, unless the project says half.
func (s Settings) fine() bool { return s.Screens != "half" }

func (s Settings) fps() int {
	if s.FPS >= 1 && s.FPS <= 60 {
		return s.FPS
	}
	return 30
}

// configSchema is the pack's section of axx.yaml, packs.demo.
const configSchema = `{
  "type": "object",
  "additionalProperties": false,
  "$defs": {
    "options": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "angle": {"type": ["string", "number"], "description": "An angle, like 45deg (a number is in degrees)."},
        "near": {"type": ["string", "number"], "description": "How near, like 2x, the plain picture or the surface as it stands being 1x."},
        "by": {"type": ["string", "number"], "description": "How far, as a part of the picture, like 10% (a number is a percentage)."},
        "place": {"type": "string", "pattern": "^-?[0-9.]+% -?[0-9.]+%$", "description": "A place in the picture, across and down, like 40% 30%."},
        "side": {"enum": ["left", "right", "up", "down"], "description": "The way it goes."},
        "ease": {"enum": ["smooth", "linear", "snap"], "description": "How it gets there: smooth (it sets off and arrives gently), linear (at one pace) or snap (fast, settling)."},
        "for": {"type": ["string", "number"], "description": "How long it takes, like 1.5s (a number is in seconds)."}
      }
    }
  },
  "properties": {
    "directions": {
      "type": "array", "items": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$"},
      "description": "The project's own directions, like confetti for [confetti]: the demo pack takes them as they are, and the project's scenes act on them."
    },
    "surfaces": {
      "type": "array", "items": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$"},
      "description": "The project's own surfaces, like ledger for [show ledger]: each is a scene one of the project's scripts registers under that name (axxStage.scene)."
    },
    "theme": {
      "type": "object",
      "additionalProperties": false,
      "description": "The look of the project's demos.",
      "properties": {
        "caller": {"type": "string", "description": "A name for whoever uses the system, like shop: the diagram then has a box of that name, which what the scenario sends comes from. Without it there is no such box, and what is sent comes in from the edge of the picture."},
        "steps": {"type": "boolean", "description": "Whether the video says, in a line, which step it shows. Default: true."},
        "mode": {"enum": ["dark", "light"], "description": "The pack's own colors on a dark ground (the default) or on a light one, as Axx's site has them. The colors you set yourself (colors) are yours in either."},
        "colors": {
          "type": "object",
          "additionalProperties": {"type": "string"},
          "description": "The stage's colors, by name: background, surface, rule, text, muted, line, sent, seen, failed, accent, mark. Without any, the stage has axx's own look."
        },
        "font": {"type": "string", "description": "The font the diagram is drawn in, as CSS names it."}
      }
    },
    "diagrams": {
      "type": "object",
      "additionalProperties": {"type": "string"},
      "propertyNames": {"pattern": "^[a-z][a-z0-9-]*$"},
      "description": "The project's diagrams of its system, by name: files of Mermaid flowcharts or sequence diagrams (system: docs/system.mmd), whose boxes and participants are named as the scenarios name what they talk to. A demo's diagram is the first; a cue goes to another with [diagram name]. Axx draws them itself, in characters. Without any, a demo's diagram is of what its scenario talked to."
    },
    "soundtrack": {
      "type": "object",
      "additionalProperties": false,
      "description": "How a video's sound is made, once its picture is: by a command of the project's. Axx makes no sound itself.",
      "properties": {
        "command": {"type": "string", "description": "A command of the project's, run through the shell in axx.yaml's folder for each video. It reads the video's subtitles with their times ($AXX_DEMO_SUBTITLES, a .srt file) and writes the video's sound to $AXX_DEMO_SOUNDTRACK, a WAV file as long as the video ($AXX_DEMO_SECONDS); $AXX_DEMO_VIDEO is the video without sound. A model that speaks, or anything else that makes sound."}
      }
    },
    "scenes": {
      "type": "array", "items": {"type": "string"},
      "description": "Scripts of the project's own for the stage, loaded after the pack's: a scene one registers replaces the pack's of that name."
    },
    "styles": {
      "type": "array", "items": {"type": "string"},
      "description": "Stylesheets of the project's own for the stage, loaded after the pack's."
    },
    "size": {"type": "string", "pattern": "^[0-9]+x[0-9]+$", "description": "The video's size, like 1920x1080 (the default)."},
    "fps": {"type": "integer", "minimum": 1, "maximum": 60, "description": "The video's frames a second. Default: 30."},
    "look": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$", "description": "The look of the project's demos, which a demo's own [look ...] changes. set (the default): the surfaces stand in one space, and a camera moves from one to the next. layers: they face the viewer, one behind another. flat: side by side, one cut after another. Or a look of the project's own (own.look)."},
    "auto": {"type": "boolean", "description": "false (the default): nothing moves that a cue does not say ([animate ...], [camera ...]): where no cue says how, the picture changes at once. true: where a demo's cues say nothing, the video adds moves of its own: it picks how a scene changes, blurs cards in and out, comes in close on a step that failed, and draws back as it ends."},
    "card": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$", "description": "How a card comes over the stage and goes, where its cue says nothing: nothing (the default; with auto, blur), or blur, dissolve, slide, scale or another animation, or one of the project's own animations (own.animate)."},
    "own": {
      "type": "object",
      "additionalProperties": false,
      "description": "The project's own camera moves, animations and looks, as a cue names them: each is one of the project's scripts (scenes) registers on the stage under that name, and takes every option. The guide Build a demo's scenes says how.",
      "properties": {
        "camera": {"type": "array", "items": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$"}, "description": "Moves of the camera, like lift for [camera lift] (axxStage.cameraMove)."},
        "animate": {"type": "array", "items": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$"}, "description": "Animations, like wobble for [animate wobble phone] (axxStage.animation)."},
        "look": {"type": "array", "items": {"type": "string", "pattern": "^[a-z][a-z0-9-]*$"}, "description": "Looks, like studio for [look studio] or look: studio (axxStage.look)."}
      }
    },
    "defaults": {
      "type": "object",
      "additionalProperties": false,
      "description": "The project's own defaults of what moves: by who (camera, animate), the motion's name, and the option, each written as a cue writes it, like camera: {rotate: {angle: 45deg, for: 3s}}. A cue's own options win; what neither says is the motion's own default, which the guide Make a demo lists. The options are angle (25deg), near (2x), by (10%), place (40% 30%), side (left, right, up, down), ease (smooth, linear, snap) and for (1.5s); each motion takes some of them.",
      "properties": {
        "camera": {"type": "object", "additionalProperties": {"$ref": "#/$defs/options"}, "description": "The camera's moves' defaults, like rotate: {angle: 45deg}."},
        "animate": {"type": "object", "additionalProperties": {"$ref": "#/$defs/options"}, "description": "The animations' defaults, like spin: {for: 1.5s}."}
      }
    },
    "backs": {"enum": ["plain", "hidden", "mirrored"], "description": "How a surface shows that a move has turned away from the camera. plain (the default): its back, with nothing drawn on it. hidden: it is not seen. mirrored: what is drawn on it, seen through from behind."},
    "screens": {"enum": ["full", "half"], "description": "How a scenario's screens are taken for a demo. full (the default) is a phone's screen and a desktop at their every pixel, and a browser's page with up to three pixels for each of its own where it stands still (in Chromium, Chrome and Edge), so that they stay sharp in a large video (size); half is a page of 1280 by 720 at the most, a phone's screen at half its size and a desktop at a pixel a point, which is less work for a slow machine or device."},
    "pace": {
      "type": "object",
      "additionalProperties": false,
      "description": "How fast a demo video goes, in seconds. The defaults are slow enough for someone who reads the subtitles and sees the system for the first time; a video with a voice is tighter, as a line is heard faster than it is read.",
      "properties": {
        "read": {"type": "number", "exclusiveMinimum": 0, "description": "How long a subtitle stays before its words are counted. Default: 2."},
        "word": {"type": "number", "exclusiveMinimum": 0, "description": "What each word of a subtitle adds to how long it stays. Default: 0.42."},
        "exchange": {"type": "number", "exclusiveMinimum": 0, "description": "How long a step lasts for each thing it sent or saw. Default: 3.4."},
        "check": {"type": "number", "exclusiveMinimum": 0, "description": "How long a step lasts that sent nothing: a check. Default: 1.8."},
        "screen": {"type": "number", "exclusiveMinimum": 0, "description": "The least a step on a screen lasts. Default: 1.8."},
        "card": {"type": "number", "exclusiveMinimum": 0, "description": "How long a card stays that says no time. Default: 3."},
        "end": {"type": "number", "exclusiveMinimum": 0, "description": "How long the last picture stays. Default: 2.5."},
        "page": {"type": "number", "exclusiveMinimum": 0, "description": "How long each page of a long file (the editor) or a command's long output (the terminal) stays: with it, they show a page at a time, and a step is held long enough for each of its pages. Without it, a long file scrolls as its step plays, and a terminal shows a command's last lines."}
      }
    }
  }
}`
