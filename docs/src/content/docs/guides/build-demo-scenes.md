---
title: Build a demo's scenes
description: Add your own pictures to a demo - a surface of your own beside the diagram, a new look for a part of the stage, or your own directions - with a few files of JavaScript and CSS, in a project or in a pack. With the reference of what a scene is given.
---

A demo's picture is a web page, called the stage. Each part of it is drawn by a scene: a small piece of JavaScript that is given what is happening at a moment of the demo, and draws it. The diagram is a scene. So are the subtitle, the card, and the terminal that types a request as a curl command.

You can add scenes of your own. This guide shows how, and lists everything a scene is given. It follows [Make a demo](/guides/make-a-demo/), which you should read first.

The demo pack is experimental: what this page describes may change in any release.

## What you can add

| You want | You write | Where it is named |
| --- | --- | --- |
| A new picture, shown by `[show ledger]` | A scene under a name of your own | `packs.demo.surfaces` and `packs.demo.scenes` |
| Another look for a part the pack draws | A scene under the pack's name for it | `packs.demo.scenes` |
| Other colors, fonts and sizes | A stylesheet | `packs.demo.styles` |
| A direction of your own, like `[confetti]` | A handler of the `direction` event | `packs.demo.directions` and `packs.demo.scenes` |
| A move of the camera, like `[camera lift]` | `axxStage.cameraMove('lift', ...)` | `packs.demo.own.camera` and `packs.demo.scenes` |
| An animation, like `[animate lean phone]` | `axxStage.animation('lean', ...)` | `packs.demo.own.animate` and `packs.demo.scenes` |
| A look, like `[look studio]` | `axxStage.look('studio', ...)` | `packs.demo.own.look` and `packs.demo.scenes` |
| Colors for a language the stage does not know | `axxStage.language('ini', ...)` | `packs.demo.scenes` |

A surface is a picture a cue can put on the stage with `[show ...]`. The pack has `diagram`, `browser`, `phone`, `tablet`, `foldable`, `desktop`, `sent`, `seen`, `table`, `queue`, `logs`, `trace`, `api`, `terminal` and `editor`. The other parts the pack draws are `card`, `subtitle` and `ticker` (the line at the top that names the step).

## Add a surface, step by step

This example adds a surface named `ledger`, which lists what each step sent.

1. Name the surface and its script in `axx.yaml`:

   ```yaml
   packs:
     demo:
       surfaces: [ledger]
       scenes: [demo/ledger.js]
       styles: [demo/ledger.css]
   ```

2. Write the scene in `demo/ledger.js`:

   ```js
   axxStage.scene('ledger', {
     // mount runs once: put the scene's elements in el.
     mount(el, state) {
       el.innerHTML = '<ol class="ledger"></ol>';
     },
     // render runs for every picture of the demo: draw the moment in state.
     render(el, state) {
       const rows = [];
       for (const step of state.take.steps.slice(0, state.done)) {
         for (const x of axxStage.acts(step)) {
           rows.push('<li>' + axxStage.escape(x.peer + ': ' + (x.sent || x.seen).title) + '</li>');
         }
       }
       if (state.now.sent) rows.push('<li class="now">' + axxStage.escape(state.now.sent.title) + '</li>');
       el.querySelector('.ledger').innerHTML = rows.join('');
     },
   });
   ```

3. Style it in `demo/ledger.css`. The stage's colors are CSS variables, so your scene follows the project's theme:

   ```css
   .ledger { font-family: var(--font); color: var(--text); }
   .ledger .now { color: var(--sent); }
   ```

4. Show it in a demo, alone or beside another surface. The picture shows two things at the most.

   ```text
   # demo: [show ledger + diagram] The shop registers a parcel.
   ```

5. Run `axx demo --recut <file>` to see it without running the scenario again. `axx demo` refuses a `[show ...]` that no scene draws, and says which.

## The one rule

Draw from the state you are given, never from a clock of your own. The demo asks the stage for the picture of each moment, in any order, and a presenter can go back. So a scene has no timers and no animations that run by themselves: an animation is a position you compute from `state.progress`.

The terminal is the example to copy: how much of the command is typed is computed from how far the step has played. Its source is in the pack, in `packs/demo/modules/terminal`, beside the editor's, the table's and the others'.

Every window on the stage has one design: the editor, the terminal, the browser and the windows under the diagram are all the same frame, with the same bar, dots and tab. Give a window of your own the same classes and it matches them:

```html
<div class="pane">
  <div class="pane-bar"><i></i><i></i><i></i><span class="pane-tab">ledger</span><span class="pane-path">accounts</span><b class="pane-note">3 rows</b></div>
  <div>what your scene draws</div>
</div>
```

| Class | What it is |
| --- | --- |
| `pane` | The window: its frame, its ground and its shadow. |
| `pane-bar` | The bar at its top. Three empty `<i>` elements in it are its dots. |
| `pane-tab` | The tab, which names what the window shows. |
| `pane-path` | What that is of, beside the tab: a folder, a kind. |
| `pane-note` | A note at the bar's end, like a count. With `failed` it is in the color of a failure. |

Size what a scene draws in `vmin`, not in `vh`: the page's short side is always 720 CSS pixels, in a wide video and in an upright one, so a size in `vmin` is the same in both. A stylesheet tells the two apart with `@media (orientation: portrait)`.

A scene that draws on a canvas tells the stage when it has drawn something new, with `axxStage.touch()`. The stage makes a frame of the video for each picture that differs from the last, and it cannot see into a canvas.

## What a scene is

```js
axxStage.scene(name, { prepare, mount, render });
```

| Function | When it runs | What it is for |
| --- | --- | --- |
| `prepare(data)` | Once, before the first picture. It may be `async`. | Reading what the scene needs. Report what is wrong with `axxStage.problems.push('...')`: `axx demo` then stops with your message and makes no demo. |
| `mount(el, state)` | Once, when the stage is built. | Putting the scene's elements in `el`. |
| `render(el, state)` | For every picture. | Drawing the moment. |

All three are optional. A scene registered under a name the pack already has replaces the pack's.

In a look with a camera, a scene can also say where it stands and how it is turned:

| Field | What it says |
| --- | --- |
| `standsWith: 'diagram'` | The scene stands under that surface whenever it shows, in a window of its own, without a cue. The API call, the table, the queue, the logs and the trace do this. |
| `there(state)` | Whether a scene that stands with another has something to show at this moment. Without it, the scene is always there. |
| `alone: true` | When this scene is there, the others that stand with the same surface are not. Without it, those that are there share the room side by side. The table is alone, so at a selection it takes the API call's place. |
| `with: ['notes']` | The other way round: a surface names the scenes that stand under it. |
| `solid: true` | The scene is a solid thing, like the phone. The camera does not turn its picture: it gives the scene the angle as the CSS variable `--turn`, and the scene turns itself. |

## The state of a moment

| Field | What it is |
| --- | --- |
| `state.t`, `state.duration` | The demo's time at this moment and its length, in seconds. |
| `state.step` | The step that plays, or was last played: its `keyword`, `text`, `status` and `exchanges`. |
| `state.playing` | Whether that step plays now. It is `false` while the picture holds after it. |
| `state.progress` | How far through the step the demo is, from 0 to 1. |
| `state.done` | How many of the take's steps are over. |
| `state.now` | What is happening now. See below. |
| `state.subtitle`, `state.card` | The subtitle's text and the card's text, when there is one. |
| `state.show` | The surfaces on the stage. |
| `state.take` | The whole run: `steps`, `peers` (what the scenario talked to) and `footage` (the pictures of its screens, each with when it was taken, and where the pointer and the windows were). |
| `state.timeline` | The demo's cut: `segments`, `subtitles`, `marks`, and its `look`. |
| `state.runTime` | The moment of the run the picture is of, in seconds from the scenario's start. A screen shows its picture of that moment. |
| `state.theme` | The project's `packs.demo.theme`. |

### What is happening now

`state.now` is the exchange the demo is showing, worked out once for every scene. Use it, and your scene follows the demo's rules without knowing them. For example, a step with `[hold response]` has no `state.now.seen` until the step after it.

| Field | What it is |
| --- | --- |
| `now.exchange` | The exchange that plays, or the last one when the step sent nothing. `null` before the first. |
| `now.sent` | What went out, once the demo shows it: `title`, `mediaType`, `body`. |
| `now.seen` | What came back, once the demo shows it. |
| `now.phase` | How far along the exchange is, from 0 to 1. |
| `now.failed` | Whether its step failed. |
| `now.found` | Whether the scenario looked at this rather than asked for it: rows of a database, an event on a topic, a call a mock received, an entry of a log, a trace. |
| `now.over` | Whether the exchange is finished and only stays to be read. |
| `now.sentIn`, `now.seenIn` | How far what went out, and what came back, has come into the picture, from 0 to 1. Use them to have a window come in over a moment, not all at once. |

An exchange is what a step sent and saw: `peer` (the name the steps use), `kind` (`service`, `database`, `topic`, `mock`, `log`, `trace`, or a pack's own), `address` (where a service was reached, when the step knows it), `from` (who sent, when that was not the scenario), `sent` and `seen`.

## What the stage gives you

| Function | What it does |
| --- | --- |
| `axxStage.scene(name, scene)` | Registers a scene. |
| `axxStage.on(event, fn)` | Listens to the demo: `segment`, `step`, `direction` (your own directions, with `name` and `args`), `frame`; and `scroll`, when someone scrolled a part of a window (with its `part`). |
| `axxStage.acts(step)` | The step's exchanges that sent or saw something. |
| `axxStage.pretty(message, lines, width)` | A message's body as a few lines to read: JSON laid out, long bodies cut. |
| `axxStage.escape(text)` | The text, safe to put in HTML. |
| `axxStage.colour(text, language)` | The text as HTML, with the colors of its language. `axxStage.colourLines` gives its lines, one each. |
| `axxStage.languageOf(file, mediaType, text)` | The language of a text: by its file's name, its media type, or how it begins. `''` when the stage knows none. |
| `axxStage.touch()` | Says that a canvas of yours has a new picture. |
| `axxStage.upright()` | Whether the video is an upright one, for a phone: a scene has more room down the page there, and less across. |
| `axxStage.tall(el)` | Whether a window that stands with a surface has room down the page: under it in an upright video, or at its side where a cue says `[window right]` or `[window left]` (its element then has `data-side`). |
| `axxStage.lines(el, window, taken, each, least, most)` | How many lines a window has room for in its surface `el`: `taken` is the height of what the window always has, and `each` a line's, both in `vmin`. |
| `axxStage.whole(el)` | Whether your surface is to show everything it has, in a part that scrolls: in a show before an audience, and where it is pulled forward. See "Before an audience" below. |
| `axxStage.scrolls(part, lines, from)` | Says that `part`, an element of your window, scrolls. Where the window stands, the part is as high as `lines` of its lines (a number, or a CSS length), which is what a video shows of it. It shows from its start, from one of its lines (`from`, an element in it), or from its end (`'end'`). |
| `axxStage.forward(el)` | Whether your surface is the one the presenter pulled forward. Its element then has `data-forward`, for your stylesheet. |
| `axxStage.problems` | What is wrong, as `prepare` found it. |

The colors are the CSS variables `--background`, `--surface`, `--text`, `--muted`, `--rule`, `--line`, `--accent`, `--mark`, `--sent`, `--seen` and `--failed`. The colors of code are `--code-keyword`, `--code-string`, `--code-number`, `--code-value`, `--code-comment`, `--code-name`, `--code-call`, `--code-type`, `--code-sign` and `--code-meta`. The fonts are `--font` (the diagram's, of one width) and `--text-font` (the subtitle's).

## Before an audience

In a show (`axx demo --present`), the presenter can look into the picture: scroll a window where it stands, and click a surface to pull it forward, as large as the picture. Your scene gets both without doing anything: a click pulls it forward, larger.

To let the presenter read what your window has no room for, show everything in a show, in a part that scrolls:

```js
render(el, state) {
  const list = el.querySelector('.ledger-lines');
  const all = entriesOf(state);
  // Only when the entries are others than the last time.
  if (list.dataset.key === String(all.length)) return;
  list.dataset.key = String(all.length);
  // A video shows the eight lines it has room for. A show has them all.
  const whole = axxStage.whole(el);
  list.innerHTML = (whole ? all : all.slice(0, 8)).map(line).join('');
  if (whole) axxStage.scrolls(list, 8);
}
```

1. Ask `axxStage.whole(el)`. It is true in a show and where the surface is pulled forward, and false in a video.
2. When it is true, put everything into the part, and call `axxStage.scrolls(part, lines)` each time you fill it. Where the window stands, the part stays as high as those lines, so the picture is the video's until someone scrolls. Pulled forward, the part has the room your window gives it.
3. Call `axxStage.scrolls` only when what the part holds changes, not for every picture: it puts the part back at its start.

Two things to know:

- A surface that is pulled forward is drawn a second time, in an element of its own: the stage calls your `mount` and `render` with that element. Keep what your scene remembers on `el`, not in a variable of the script, so that the two do not share it.
- That element has `data-forward`, and `data-slot="solo"`. A window with the class `pane` that is the surface's only child fills the room by itself. Give a part that should take the rest of the window's height `flex: 1 1 auto; min-height: 0` under `[data-forward]`.

The stage keeps where each part is scrolled to, and puts it there for every picture. Do not set `scrollTop` yourself.

## Moves, transitions, looks and languages

Each of these is a table the pack fills as you can. Register yours in a script, and name it in `axx.yaml` so that `axx validate` knows the word in a cue. A move or a transition of your own takes every option a cue can write (`angle`, `near`, `by`, `place`, `side`, `ease`, `for`), and `at`: the stage gives it what the cue said, or your project's default (`packs.demo.defaults`).

```yaml
packs:
  demo:
    scenes: [demo/motion.js]
    own:
      camera: [lift]
      animate: [lean, curtain]
      look: [studio]
```

```js
// A move of the camera, for [camera lift 15%]: given the move (m, with its
// options: m.by, m.side, m.angle, m.over...), where the camera was (was) and
// the picture (geo.area, its width and height), it returns where the camera
// goes: x, y (pixels across and down), z (how near, 1 being where it plainly
// stands), yaw, pitch, roll and orbit (degrees), lens. The stage takes it
// there over the move, as the move's ease says, and it stays.
axxStage.cameraMove('lift', (m, was, { geo }) => ({ y: was.y - (m.by || 0.1) * geo.area.h, pitch: was.pitch - 4 }));

// An animation that goes to a pose, for [animate lean phone left]: given
// the animation, where the surface was and how far it is, place returns where
// the surface goes: x, y, z (parts of the picture), yaw, pitch, roll (degrees)
// and scale. Forward, it goes there and stays; [animate lean phone reverse]
// goes from there back to how it stands.
axxStage.animation('lean', { place: (m, was) => ({ roll: (m.side === 'left' ? -1 : 1) * (m.angle || 8), y: was.y - 0.02 }) });

// An animation that takes a surface away, for [animate curtain browser],
// and of a card, which is a surface too: cross is what it does to the surface
// as it goes (on.e, from 0 to 1). Where the surface is not showing (at its
// first moment, or after another took it away), it brings it in, and on.comes
// says so. In reverse ([animate curtain card reverse]), on.side is the other
// side.
axxStage.animation('curtain', {
  cross: (pose, on) => { pose.clip = 'inset(0 ' + ((on.comes ? 1 - on.e : on.e) * 100).toFixed(2) + '% 0 0)'; },
});

// A look: the numbers that differ from the set's.
axxStage.look('studio', { turn: 25, blur: 4, dim: 0.65 });

// A language: the names of its files, and what its texts are made of.
// Each rule is what a piece is (its color) and the pattern that finds one.
axxStage.language('ini', {
  files: /\.ini$/,
  rules: [['comment', /;.*/], ['keyword', /^\[[^\]]*\]/m], ['name', /^[\w.-]+(?==)/m]],
});
```

An animation with `pairs: true` is given, in `on.partner`, where the surface it turns into stands, to turn the one into the other as `spin` and `morph` do. The pack's own moves, animations and looks are in `packs/demo/stage/camera.js`, and its languages in `packs/demo/stage/colour.js`.

A pack that builds on the demo pack can declare its motions' options and their defaults in Go (`demo.RegisterMotion`), so that `axx validate` checks them, the guide's tables and the studio list them, and a project's defaults reach them.

## Share it as a pack

A project's scenes live in the project. To share them, put the same files in a pack, which registers them as a module. Every project that adds the pack then has its surfaces and directions, with nothing in `axx.yaml`.

```go
//go:embed stage
var files embed.FS

func init() {
	stage, _ := fs.Sub(files, "stage")
	demo.RegisterModule(demo.Module{
		Name:       "ledger",
		Surfaces:   []string{"ledger"},
		Directions: []string{"stamp"},
		// What its scripts register: CameraMoves, Animations and Looks, as a
		// project names them in own.
		Files:      stage,
		Scripts:    []string{"ledger.js"},
		Styles:     []string{"ledger.css"},
	})
}
```

A module names the moves, transitions and looks its scripts register too (`Moves`, `Transitions`, `Looks`), so that a cue can use them.

A surface that shows what a step sent, read or found has nothing to show before a step has played. Name such surfaces in `Windows` as well. A video whose first step shows only such surfaces then opens on the project's diagram, where it has one, and the camera comes to them with that step.

The pack lists `demo` in its manifest's `Requires`. The pack's own terminal, editor, table, queue, logs, trace and API call are registered this way and no other. A project's scripts load after every module's, so a project can still replace a module's scene.

A module can also give its scripts data of its own for each take (`Data`), such as what it recorded over a demo. The stage's data has it under `modules`, by the module's name, and a scene reads it in `prepare(d)`. What a module keeps for a demo, it keeps in a folder of its name in the demo's folder in `.axx`, and the stage serves that folder's files to its scripts under `kept/` and its name. The studio's face and pen are drawn this way.

A pack whose steps talk to something says what each step sent and saw (`Scenario.Exchanged` in the public `core` package). That is all it takes for its steps to show on the diagram, in the terminal and in every scene built on `state.now`. The pack's own windows go by the exchange's `kind`: `database` for the table, `topic`, `queue`, `stream`, `subject` or `exchange` for the queue, `log` for the logs, and `trace` for the trace.

## Add a tool to `axx demo`

A pack can also add something to do with a demo in place of making its video, as the pack's own `--present` is. The studio (`demo-studio`) is one, and is built on nothing but this.

```go
func init() {
	demo.RegisterTool(demo.Tool{
		Name:  "review",
		Usage: "open the demo for a review",
		Run:   func(call *core.CommandCall, opened *demo.Opened) error { /* ... */ },
	})
}
```

1. The tool's name is a flag of the command: `axx demo --review features/demos/hold.demo.feature`.
2. `Run` is given the demo, opened: its file, its script (`Script`, with what is wrong in its cues), the project's settings, and its last takes (`Takes`).
3. `Cut` gives what the stage plays for a take, with the script as it stands. `Stage` serves the stage, so that a page of yours can have it in a frame, with `?embed` at the end of its address.
4. Your page tells the frame what to show by sending it a message: `{axxStage: 'seek', t: 12.5}`, `'play'`, `'pause'`, or `'reload'` after what it plays changed. The frame sends back `{axxStage: 'at', t, playing, duration, beats}` ten times a second.
5. A tool that changes the file reads its change first (`Read`), and writes only what has no mistake.

## For agents

An agent builds a scene the same way: the five steps above, then `axx demo --recut <file> --json` to check it. A mistake in a cue is reported by `axx validate` with the surfaces and directions the project has, and a scene's own problem stops `axx demo` with the scene's message.
