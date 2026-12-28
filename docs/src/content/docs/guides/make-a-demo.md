---
title: Make a demo
description: Turn a scenario into a demo - a video with subtitles of what the scenario did, with a diagram for what has no screen, or a live show you click through in front of an audience. What it shows ran against the real system, and passed.
---

A demo of software is a promise that it works. A demo made from a scenario keeps the promise: every step in it ran against the real system, and passed.

<video controls preload="metadata" playsinline src="../../demos/make-a-demo.mp4" style="width: 100%; border-radius: 0.5rem;">
A demo of Axx making a demo: a terminal runs `axx demo` on a scenario, and the video it made plays.
</video>

That video is itself a demo: a scenario ran Axx's command line, and `axx demo` made the video of it (`examples/parcels/showcase`). Its voice was added by a text-to-speech model, as [below](#add-a-soundtrack).

With the demo pack, a feature file becomes a demo. You write what the audience reads as comments in the file, and Axx makes a video of the scenario, or lets you present it live.

:::caution[Experimental]
The demo pack is [experimental](/explanations/stability/): it may change in any release. Nothing about it affects a project that does not add it.
:::

## Set it up

1. Add the pack. It brings `web-core`, because the video is made in a browser on your machine.

   ```sh
   axx pack add demo
   ```

2. Write a feature file whose name ends in `.demo.feature`, like `features/demos/register-a-parcel.demo.feature`. It uses the steps of your project's other packs: the demo pack has no steps of its own.

3. Make the video.

   ```sh
   axx demo features/demos/register-a-parcel.demo.feature
   ```

   Axx starts your services, runs the scenario and writes the video to `.axx/demo/register-a-parcel/register-a-parcel.mp4`. A scenario that does not pass makes no video.

## Write the demo

A demo tells a story from its start to its end, so its scenario is longer than a test's, on purpose. The rule of one behavior per scenario, which `axx lint` holds every other feature to, is not applied to a file named `.demo.feature`.

A comment that starts with `demo:` is a **cue**. Its text is the subtitle the audience reads while the step below it plays. Any other comment stays your own.

```gherkin
# demo: [card 3s] Registering a parcel
Feature: Register a parcel, as a demo

  Scenario: A shop registers a parcel, and everyone who has to know of it does
    # demo: [cut]
    Given the parcels service with the following properties:
      | url | http://localhost:8400 |
    And a parcels-db database with the following properties:
      | url      | postgres://localhost:5432/parcels |
      | user     | parcels                           |
      | password | parcels                           |
    And a POST request to /api/parcels
    And a request payload using an application/json content example

    # demo: [action] A shop registers a parcel with us.
    When the request is executed

    # demo: We answer that it is registered,
    Then the response status code is 201

    # demo: [pause 2s] and the depots' database has the parcel.
    And a selection of rows is retrieved from the parcels.parcels table where:
      | reference | PX-REG-1001 |
```

A cue belongs to the line below it. A comment line right below a cue, indented to the cue's text, continues the subtitle:

```gherkin
    # demo: [action] Ms Okafor is away until Friday.
    #       Her shop asks us to hold her parcel.
    When the request is executed
```

In a Scenario Outline, a cue's `<name>` is the row's value, as a step's is. The rows become one video, with a chapter for each row.

## Direct the video

What a cue has in square brackets directs the video. The video's time is its own: a step that took the system 20 milliseconds gets the time a person needs to see what it did, and a subtitle stays as long as it takes to read. The directions change that.

| Direction | What it does in the video | Before an audience |
| --- | --- | --- |
| `[2s]` | The step below lasts 2 seconds, however long it ran. | Nothing. |
| `[0s]` | The step runs and the video shows none of it: a cut to what comes after. Use it for a web page's blank start. | The step runs without a stop. |
| `[speed 4x]` | The step plays four times as fast. `[speed 0.5x]` plays it at half speed. | Nothing. |
| `[pause 2s]` | The picture holds for 2 seconds after the step. | Nothing: the presenter decides when to go on. |
| `[voice 4.2s]` | The cue's words take 4.2 seconds to say: its subtitle stays at least that long, however quickly it is read. | Nothing. |
| `[auto]` | Has the video add gentle animations of its own where no cue says: a glide where the scene changes, and a blur as each card comes and goes. Write it once, on the file's first cue. | The same. |
| `[cut]` | A call, as a director calls "Cut!": the camera stops before the step below. The steps run, and the video shows none of them until `[action]`. Use it for the steps that set things up. | The steps run straight through. |
| `[action]` | A call, as a director calls "Action!": the camera starts again with the step below. | The same. |
| `[card 3s] A title` | A card with the cue's text fills the picture for 3 seconds, on a background of its own: `blur` (the default), `solid` or `clear`, like `[card 3s solid]`. `at 1.5s` shows it a while into the step below; `0.4x` makes it smaller, beside what the picture shows (`left`, `right`, `top` or `bottom`). See [Cards](#cards). A card written below the last step ends the demo: the video ends on it. | The card stays until the presenter goes on. |
| `[mark billing ✓]` | Writes what follows the box's name in that box of the diagram, once the step is over, and it stays: a check mark, an emoji, a few words. For a box the scenario does not talk to. It is drawn in the color of what a cue tells, not of what the run saw. | The same. |
| `[hold response]` | The step below shows what it sent, and what came back shows with the step after it. Use it where a step sends a request and gets its answer, and the next cue is the one that says what the answer is. | The same. |
| `[show diagram]` | Says what the picture shows from the step below on: a surface from [the list below](#the-surfaces) or one of your own, two of them side by side like `[show browser + diagram]`, or `auto`. | The same. |
| `[window right]` | Says where the window of what a step sent and found stands with the diagram, from the step below on: `right`, `left`, `top` or `bottom`. It stands at the bottom without this. | The same. |
| `[look layers]` | Sets the video's look: `set`, `layers` or `flat`. Write it on the first cue of the file. See [Move things](#move-things). | The same. |
| `[camera rotate phone left 30deg]` | Moves the camera, as the step below begins or a while after it (`at 1s`). See [The camera](#the-camera). | The move plays within its beat. |
| `[animate dissolve browser reverse]` | Animates a surface, several (`browser + diagram`), a card or the whole stage, at any moment: forward or reverse, or into another surface. See [Animations](#animations). | The same. |
| `[diagram checkout]` | Goes to another of the project's diagrams, by its name, from the step below on. Two names show two diagrams side by side: `[diagram stored + announced]`. | The same. |
| `[as courier]` | Says who the scenario is, from the step below on: a box of the diagram, which what the scenario sends then comes from. | The same. |
| `[parcels --> addresses]` | Lights that line of the diagram while the step plays. | The same. |

`axx validate`, `axx lint` and your editor report a direction the pack does not know, with the nearest one it has.

## What the video shows

The picture follows the step:

- **A step on a screen** (a web page, a phone, a desktop app) shows the screen as the scenario used it.
- **Any other step** shows a diagram of the system, drawn in characters. When a step sends something, it travels along a line to its box, and a window under the diagram shows what the step sent or found.

Without a diagram of your own, the diagram is of what the scenario talked to: a box for each service, database, topic and mock, and what the scenario sends coming in from the edge of the picture.

What a step does while the camera is off (`[cut]`) stays out of the picture too: a database a step seeded says nothing in its box.

### The surfaces

A surface is one thing the picture can show. A step picks its own, and `[show ...]` names another.

| Surface | What it shows | It shows by itself |
| --- | --- | --- |
| `diagram` | The map of your system, with what the run did playing on its lines. | At a step with no screen. |
| `browser` | The page, in a browser's window with the page's own title and address. The pointer glides to where each step acts. | At a web step. |
| `phone` | The app's screen, in a phone, upright or on its side. A hand taps where the step tapped. | At a step on a phone. |
| `tablet` | The app's screen, in a tablet, upright or on its side. A hand taps where the step tapped. | At a step on a tablet. |
| `foldable` | The app's screen, in a folding phone, shut, partly open or unfolded. A hand taps where the step tapped. | At a step on a folding phone. |
| `desktop` | The app's own windows, without the rest of the screen. The pointer glides as in a browser. | At a desktop step. |
| `api` | A request and what came back, as an API client shows them: the method and the address with the status, and what was sent beside what came back. | Under the diagram, at a request. |
| `table` | The rows a step found in a database, with what it asked. | Under the diagram, at a selection. |
| `queue` | The records of a topic or a queue: what a step published, and what it found there. | Under the diagram, at such a step. |
| `logs` | The entry a step found in a log, marked among the log's lines round it. | Under the diagram, at such a step. |
| `trace` | The spans of the scenario's trace as bars, with the span a step is about marked. | Under the diagram, at such a step. |
| `sent`, `seen` | What a step sent, and what came back, a window each: for beside another surface, like `[show terminal + seen]`. | Only where a cue shows it. |
| `terminal` | The steps as someone would type them. See [below](#show-the-steps-in-a-terminal). | Only where a cue shows it. |
| `editor` | A file a step read. See [below](#show-a-file-in-an-editor). | Only where a cue shows it. |

The windows under the diagram need nothing from you: they come with the step that has something for them. Where the diagram is narrow, two or three boxes, `[window right]` has the window stand at its right instead: the room there is empty otherwise, and a payload shows more of its lines. `[window left]` has it at the diagram's left, `[window top]` over it, and `[window bottom]` under it again. An upright video keeps the window at the bottom. A demo whose first step shows such a window by itself (`[show api]`) opens on your diagram, where the project has one, as the window has nothing in it until that step. An introduction can also say what it is read over, with a `[show ...]` of its own on the cue above the scenario, like `[show terminal]`.

The parcels example has a demo that shows each of these windows in turn, following one request through the API, the database, a topic, the service's log and its trace (`examples/parcels/acceptance/features/demos/follow-a-registration.demo.feature`). The terminal, the editor and the windows that show a payload color the text by its language.

Another shows everything a demo can at once: one parcel's day, door to door, from its recipient's tracking page in a browser, through a topic, a phone in a 3D scene and the database, to the trace of the shop's request, with the camera's moves, animations and cards of both sizes (`examples/parcels/acceptance/features/demos/door-to-door.demo.feature`).

### On a phone

A scenario that drives a phone's app is recorded the same way: the video shows the phone at each of its steps, as the simulator or the emulator showed it. Beside a diagram (`[show phone + diagram]`), the phone takes the width it needs and the diagram has the rest.

A phone, a tablet and a folding phone are each a surface of their own: `phone`, `tablet` and `foldable`, so a cue names the one it means, like `[camera zoom tablet 1.5x]`. The device says which it is, never the shape of its screen:

- An iOS device says whether it is an iPad or an iPhone (its interface's idiom), and a simulator with two screens of its own is a folding iPhone.
- An Android device that has fold states is a folding phone. Otherwise it is a tablet when its build says it is one, or when Android puts its screen in the large or extra large size class, which apps lay out by. An emulator's build never says it is a tablet: a Pixel Tablet's emulator is in the extra large class, a phone's in the normal one.

A scenario that uses a phone and a tablet shows each in its own surface, and each step on the device it used.

A screen that is wider than it is tall shows the device on its side, turned to its right so that its buttons face the camera. A device on its side is as large as it is upright. When its screen turns during the run, the device turns in the video, as a hand turns it, in under a second: the screen shows what the run's showed until the moment it turned, and the picture after it from then, the two showing through each other around that moment. Nothing in the feature file says which way a device stands: the screenshots of the run do.

A folding phone is shown as it is folded at each moment of the run. Shut, it is its two halves one on the other, with its outer screen on the outside. Partly open, its inner screen lies across its two halves, which stand a little toward each other. Unfolded, the two halves lie flat, one screen across them. The run says which of the three it is: an Android emulator reports all three, and so does an iOS simulator, as iOS tells apps. The video shows the screen that is on: the outer one while the phone is shut, the inner one while it is partly or wholly open. When it is folded or unfolded during the run, the video shows it as a hand does it: the half with the outer screen swings about the hinge, over the other half to shut it and back out to open it. Shut, it turns on its side as a phone does. An iOS simulator also says which corners of each screen are round, and how round each is beside the others, and the video draws the screen so: an iPhone Duo's outer screen is nearly square at its hinge.

A hand works the phone. It comes up for each tap, touches where the step touched, follows a swipe, and leaves when nothing is touched for a while. It is drawn from a 3D model of a hand, which Axx downloads once with the library that draws it ([Use mirrors](/guides/use-mirrors/) lists both). A machine that cannot download them shows a pointer instead, the small hand a browser shows over a link, and says so.

What the phone's camera sees is the scenario's too. A step gives it a picture, a video or a 3D scene, and other steps carry the phone through the scene, so a demo can show a courier walking up to a door and measuring a parcel with the camera. The parcels example has two such demos for each of iOS and Android (`features/demos/deliver-on-*.demo.feature` and `at-the-door-*.demo.feature`).

### On a desktop

A scenario that drives a desktop app shows the app's own windows, where they were on the screen, and nothing else of the screen. A dialog that opens is another window in the same picture. The parcels example has one such demo, of its depot desk (`examples/parcels/depot-desk/acceptance/features/depot-desk/register-at-the-desk.demo.feature`).

## Move things

A video has a look, and in two of the three looks it has a camera. In those two, each window stands in from the picture's edges with a soft shadow, and behind it goes the wind of Axx's own landing page: faint streams of characters that go by toward a point far behind the picture. The wind is in the same space as the windows, seen through the same camera: where the camera turns, the wind turns with what it sees, and where it comes in, it goes through the wind. A gust goes through it when a step passes. The wind is drawn in your theme's own colors (`text` on `background`), so changing those changes it.

| Look | What it is |
| --- | --- |
| `set` (the default) | Every surface of the video stands in one space. What the step shows is in front, sharp. The others stand to the sides, turned and out of focus. |
| `layers` | The surfaces face you, one behind another. |
| `flat` | The surfaces stand side by side, and the picture cuts from one to the next. Nothing moves: there is no camera. |

Set the look for a project in `axx.yaml` (`look: layers`), or for one demo with `[look layers]` on the file's first cue.

A video is scenes, one after another. A scene is a stretch whose picture is of the same things: the diagram, a browser, a phone beside the diagram. Two things move in a video, and they are apart:

| What moves | What it is | The cue |
| --- | --- | --- |
| The camera | One camera, over the whole stage. It moves, and every surface looks different from where it is. | `[camera ...]` |
| An animation | What a surface does, several together, a card or the whole stage, at any moment: forward, or reverse, the same motion the other way. | `[animate ...]` |

Nothing moves unless a cue says so: where no cue says how, the picture changes at once. Every move of the camera and every animation is a cue in the file, and the studio shows each one. `[auto]` on the file's first cue has the video add gentle ones of its own where no cue says: a glide where the scene changes, and a blur as each card comes and goes. The studio shows them dashed: adopt one, and it is a cue of its own, to change like any; "Adopt all" writes them all and turns auto off. (A whole project can have the video add its own, with `auto` in `axx.yaml`: see [Your project's defaults](#your-projects-defaults).)

### How a cue that moves something is written

Every cue that moves something is written the same way, in this order:

```text
[camera   rotate    phone                       left 30deg   at 1s   for 3s]
[animate  spin      phone  into browser                      for 1s]
[animate  dissolve  browser + diagram  reverse               at 2s]
 who      what      what it is of, the way it goes, options, when, how long
```

1. **Who moves**: `camera` or `animate`. A cue always starts with one of these two.
2. **What it does**: a move or an animation from the tables below, like `rotate` or `spin`.
3. **What it is of**, right after it. For the camera, its anchor: a surface, `step` for where the step acts, `everything` for the whole stage, or a place in the picture (`40% 30%`). For an animation, what it animates: a surface, several joined by `+` (`browser + diagram`), `card` or `everything`.
4. **The way an animation goes**: `forward`, or `reverse`, the same motion the other way; or `into` and another surface. Without one, it goes forward. `[animate slide phone]` slides the phone off to the left, and `[animate slide phone reverse]` off to the right; `[animate turn phone]` turns it to the right, and `[animate turn phone reverse]` to the left. An animation takes a surface away where it is showing, and brings it in where it is not: at the first moment the phone is in the picture, or after an animation took it away, the same slide brings it in.
5. **Its options**, each known by its shape, in any order:

   | Option | Written like | What it is |
   | --- | --- | --- |
   | `angle` | `25deg` | How far it turns, in degrees. |
   | `near` | `2x` | How near: `1x` is the plain picture, or the surface as it stands. |
   | `by` | `10%` | How far it goes, as a part of the picture. |
   | `place` | `40% 30%` | A place in the picture: across, then down. |
   | `side` | `left`, `right`, `up`, `down` | The way it goes. |
   | `ease` | `smooth`, `linear`, `snap` | How it gets there: gently, at one pace, or fast and settling. |

6. **When**: `at 1s` starts it a second after the step below begins. Without it, it starts as the step begins.
7. **How long**: `for 1.5s`.

A value is where the move leaves what it moved, not how far it goes from where it is: `rotate 30deg` is 30 degrees round, and `rotate 0deg`, `zoom 1x` or `zoom everything` is back home. The camera stays where a move leaves it until its next move, scene after scene: a move goes on across a change of scene. What an animation leaves stays the same way: a surface turned stays turned, and one an animation took away is gone until another brings it in. A move adds no time to the video: write a `[pause 2s]` where the picture should wait for one.

Every option has a default. What a cue leaves out is your project's default (below), or the motion's own, which the tables list.

### The camera

<!-- motions:camera -->
| Move | What it does | Its options, and their defaults |
| --- | --- | --- |
| `zoom` | Comes nearer to its anchor: as near as near says, or as fills the picture with it; zoom everything is back to the whole stage. | `near` `place` `ease smooth` `for 1s` |
| `move` | Moves across, looking the same way: to its anchor, or by how far to a side of where it plainly stands. | `by` `place` `side` `ease smooth` `for 1.5s` |
| `rotate` | Goes round its anchor, or the stage's middle, to the angle: left and right round it, up and down over it. | `angle 30deg` `place` `side right` `ease smooth` `for 2.5s` |
| `fov` | The lens: a narrower field of view has things nearer without the camera moving; with a zoom, it changes how deep the stage looks. | `angle 37deg` `ease smooth` `for 1s` |
| `focus` | Has its anchor sharp and the rest soft, the farther the softer; focus everything has everything sharp. | `place` `ease smooth` `for 0.8s` |
<!-- /motions -->

```gherkin
    # demo: [camera zoom phone 2x snap] The courier opens the app.
    When the "PX-DEMO-9104" list item is tapped in the courier app
    # demo: [camera rotate phone left 30deg at 1s for 3s] and walks up the garden path.
    And the courier app's phone reaches the end of its route
```

Moves combine. `zoom` brings the camera nearer, and `fov` changes its lens: a zoom in with a wider lens keeps what is near the same size while what is behind it falls away, the effect known as a dolly zoom. `focus` keeps one surface sharp and softens the rest.

### Animations

<!-- motions:animate -->
| Animation | What it does | It goes | Its options, and their defaults |
| --- | --- | --- | --- |
| `dissolve` | Fades away, or in where it is not showing; into another, the one fades as the other comes. | forward, reverse, into another surface, as the scene changes (on everything, no way) | `ease smooth` `for 0.5s` |
| `slide` | Slides off to a side, or in going that way where it is not showing; reverse, the other way. | forward, reverse, as the scene changes (on everything, no way) | `side left` `ease smooth` `for 0.5s` |
| `wipe` | A line goes across, and it is gone behind it, or there behind it where it is not showing; reverse, the other way. | forward, reverse, as the scene changes (on everything, no way) | `side left` `ease smooth` `for 0.6s` |
| `iris` | Closes into a circle at its middle, or opens from there where it is not showing. | forward, reverse, as the scene changes (on everything, no way) | `ease smooth` `for 0.6s` |
| `blur` | Goes out of focus, and away, or into focus where it is not showing. | forward, reverse, into another surface, as the scene changes (on everything, no way) | `ease smooth` `for 0.5s` |
| `scale` | Grows or shrinks to how near says, and stays so; reverse, from there back to its size. | forward, reverse, as the scene changes (on everything, no way) | `near 1.2x` `ease smooth` `for 0.6s` |
| `spin` | Spins round on itself, a whole turn, and is as it was; reverse, the other way; into another, as it is edge on it is the other, which spins on to face. | forward, reverse, into another surface, as the scene changes (on everything, no way) | `angle 360deg` `side right` `ease smooth` `for 1s` |
| `flip` | Turns over on its edge, top over bottom (up, down) or side over side (left, right), and is as it was; reverse, the other way. | forward, reverse, as the scene changes (on everything, no way) | `angle 360deg` `side up` `ease smooth` `for 1s` |
| `turn` | Turns to face a side, as far as the angle, and stays so; reverse, to the other side. | forward, reverse | `angle 30deg` `side right` `ease smooth` `for 0.8s` |
| `move` | Goes to a place in the picture, its middle there, and stays; reverse, from there back to where it stands. | forward, reverse | `place 50% 50%` `ease smooth` `for 1s` |
| `morph` | Its frame goes to where the other stands and takes its shape, the one fading into the other. | into another surface | `ease smooth` `for 0.8s` |
| `merge` | What is in both scenes goes from where it stands to where it stands in the next, and makes room; what comes fades in where it will be, and what goes fades away where it was. | as the scene changes (on everything, no way) | `ease smooth` `for 0.9s` |
| `glide` | The camera goes straight across the stage to the next scene; what the video picks where the project has auto and one scene has the other's surfaces, and in the layers look. | as the scene changes (on everything, no way) | `ease smooth` `for 0.9s` |
| `swing` | The camera swings round to the next scene, drawing back on the way; what the video picks where the project has auto, in the set look. | as the scene changes (on everything, no way) | `ease smooth` `for 0.9s` |
<!-- /motions -->

```gherkin
    # demo: [animate dissolve everything at 2s] And then it is all gone.
    When the "Photo at the door" button is tapped in the courier app
    # demo: [show browser] [animate dissolve browser reverse] Until the portal comes up.
    Then the "/parcels/new" page is opened
```

To turn one surface into another, write the animation on the step where the picture goes from the one to the other, and name the two: `[animate spin phone into browser]` has the phone spin, and as it is edge on it is the browser, which spins on to face you. `morph` has the phone's frame take the browser's shape instead.

An animation is at any moment you put it: it is not tied to where a scene or a card begins or ends. Put one where it is to happen, and the way it goes:

- `[animate dissolve everything forward]` on the first step fades the video's first picture in: it is not showing yet.
- `[animate dissolve diagram at 1s]` fades the diagram away a second after the step begins, and `[animate dissolve diagram at 3s]` fades it in again.
- `[animate iris everything at 2.5s]` closes the picture into a circle.

Where the scene changes, an animation of everything with no way is how the one scene turns into the next: `[animate dissolve everything]` has the one dissolve as the next comes, and `glide` or `swing` has the camera go from the one to the next. `[animate merge everything]` has what is in both scenes go to where it stands in the next, making room, and what comes fade in where it will be; `[animate merge browser]` has only the browser do so. With no cue, the scene changes at once. On one surface, an animation with no way where that surface comes or goes is how it does: `[animate wipe window]` for the window under the diagram. With no cue, it is there at once.

<a id="cards"></a>A card is a surface too, with a background of its own. Its own cue says when it shows, how large it is, what is behind its words, and what it does, at moments from its start:

```gherkin
    # demo: [card 3s solid] [animate scale card reverse 0.5x] [animate slide card up at 2.5s] One hour later
```

1. `blur`, the default, has the stage behind the card out of focus and dimmed; `solid` gives the card a ground of its own; `clear` has the words over the stage as it is.
2. It shows as the step below begins, or a while into it: `[card 2s at 1.5s]`.
3. As large as the picture, the default, the video waits for it: the step stops where the card comes, and goes on from there once it is gone. What the step's cues have happen after that moment is later by the card.
4. Smaller, it is one of the surfaces in the picture, beside the others, and the video goes on as it shows: `[card 4s at 0.5s 0.4x left]` takes four tenths of the picture at the left of what it shows. `right`, the default, `left`, `top` or `bottom` says where. What the picture shows makes room for it as its own animation at its start brings it in, and takes the room back as the one at its end takes it away; at once where it has none.
5. Its animations are any surface's, forward or reverse, and move the whole card, its words and its background together.
6. A card does nothing that its cue does not say: it is there as it starts, and gone as it ends. An animation at its start brings it in, and one later takes it away.
7. A card stays until its last animation ends. An animation that ends after the card does keeps the card over the step after it, which plays under it: `[animate slide card at 3s for 1s]` on a 3-second card slides it off over the first second of the next step, while that step's page loads under it. The video does not get longer for it.

A surface turned away from the camera shows its back: by default a plain back with nothing drawn on it. `backs: hidden` in `axx.yaml` has it not seen, and `backs: mirrored` shows what is drawn on it, seen through. A phone is a solid thing, and shows its own back.

### Your project's defaults

Set your own defaults in `axx.yaml`, by who, motion and option, written as a cue writes them. A cue's own options win over them.

```yaml
packs:
  demo:
    look: set
    defaults:
      camera:
        rotate: {angle: 45deg, for: 3s}
        zoom: {ease: snap}
      animate:
        spin: {for: 1.5s}
        slide: {for: 0.8s}
    auto: true     # the video adds moves of its own where no cue says: it glides between scenes, blurs cards in and out, comes in close on a step that failed and draws back as it ends (default false)
    card: dissolve # what a card does where its cue says nothing: comes in as it starts, and goes as it ends (default nothing; with auto, blur)
    backs: plain   # how a surface turned away shows: plain (the default), hidden or mirrored
```

`axx demo` refuses a default that names a motion or an option there is not, and says which.

## Draw your system

A demo is better on a map of your system. Write the map as a [Mermaid](https://mermaid.js.org/syntax/flowchart.html) flowchart (or a sequence diagram, [below](#a-sequence-diagram)), the same file a README or a docs site draws, and name it in `axx.yaml`.

1. Write the flowchart. Give each box the name your scenarios give what they talk to (`parcels`, `parcels-db`), and add the boxes no scenario talks to, so the audience sees the whole system. Draw a call that is answered as a solid line (`-->`) and an event as a dotted one (`-.->`): Axx draws them so.

   ```text
   flowchart LR
     shop([shop]) --> portal --> parcels
     shop --> parcels
     parcels --> parcels-db[(parcels-db)]
     parcels --> addresses
     parcels -.-> parcel-events{{parcel-events}} -.-> billing
   ```

2. Name it in `axx.yaml`. The first diagram is the one a demo starts on.

   ```yaml
   packs:
     demo:
       diagrams:
         system: demo/system.mmd
         checkout: demo/checkout.mmd
   ```

3. Make the video again. Axx reads the file with Mermaid's own parser, which it downloads once, and draws the map itself, in characters, from left to right.

What a run did plays on the map by these rules:

| What the run did | What the video shows |
| --- | --- |
| The scenario sent a request to a service | It travels along the line from who the scenario is (`[as shop]`) to the service, and the answer comes back along it. |
| The scenario found something in a database or a topic, or a mock received a call | The map's line that leads there lights up, then what was found shows. The run saw it there; the map says how it got there. |
| A cue has an arrow, `[parcel-events --> billing]` | That line lights up, in another color and with nothing shown under the diagram: the scenario cannot see it, and you are telling the audience. |

A cue that names a box or a line its diagram has not makes no video: `axx demo` says which.

A cue shows two things at the most: a screen and a diagram (`[show browser + diagram]`), or two diagrams (`[diagram stored + announced]`). Two diagrams beside a screen make no video. The windows that come under the diagram by themselves do not count.

### A sequence diagram

A diagram can also be a Mermaid [sequence diagram](https://mermaid.js.org/syntax/sequenceDiagram.html): who takes part, and the messages between them in their order.

```text
sequenceDiagram
  participant shop
  participant parcels
  shop->>parcels: what does this parcel cost?
  parcels-->>shop: its price
```

Axx draws each participant with a line down the picture and each message as an arrow across, a dotted one where the diagram's is. As the video plays, a step lights the next message that fits what it sent or found, and the answer it got lights the message that answers it. A message the video has shown stays, and one it has not come to is dim, so the diagram never shows more than the run did. Notes, loops and the like are not drawn.

To change the diagram during a demo, name the other one in a cue:

```gherkin
    # demo: [diagram checkout] Now the same parcel, from the payment's side.
    Then the response status code is 201
```

To make the video again after changing the subtitles, the directions or the look, without running the scenario again:

```sh
axx demo --recut features/demos/register-a-parcel.demo.feature
```

A recut uses what the last run saved. After you upgrade Axx, run the demo once more: a run saves what the newer stage needs, such as where the pointer was.

## Add a soundtrack

Axx makes no sound and has no voice of its own. It makes the picture, and writes what the video says, with when, beside it as a `.srt` file: its subtitles, and the texts of its cards, so that a soundtrack says those too. That file is what a soundtrack is made from, and what a video site takes as captions.

```text
.axx/demo/register-a-parcel/
  register-a-parcel.mp4
  register-a-parcel.srt
```

To have `axx demo` make the soundtrack too, name a command of yours. A model that speaks, a service, anything that makes sound:

```yaml
packs:
  demo:
    soundtrack:
      command: python3 demo/soundtrack.py
```

1. Axx makes the video, as it does without the setting. The picture's timing is set by then, and the sound follows it.
2. Axx runs your command, in the folder of `axx.yaml`, and tells it where things are:

   | Variable | What it is |
   | --- | --- |
   | `AXX_DEMO_SUBTITLES` | the subtitles with their times, a `.srt` file |
   | `AXX_DEMO_SOUNDTRACK` | the file to write: one WAV file, as long as the video |
   | `AXX_DEMO_SECONDS` | how long the video is |
   | `AXX_DEMO_VIDEO` | the video, without sound |

3. Your command writes the WAV file, with each line said at its time.
4. Axx puts the sound under the picture. A soundtrack shorter than the video is silent to its end, and a longer one is cut.

A sentence often runs over several subtitles, each beside its own step. Write it as one sentence, with a comma where a subtitle ends and the next goes on. A soundtrack command can then speak the lines as one sentence, which sounds like a person, and still start each part at its own time.

If a line takes longer to say than its subtitle shows, say how long it takes with `[voice 6s]` on its cue, and run `axx demo` again. The subtitle then stays 6 seconds, and the next line waits for it.

A voice you record in the studio (see "Change it in the studio" below) is used in place of the soundtrack command: a video with recorded voices has their sound.

## Write a guide to go with it

A video shows what happened at the pace of someone watching. Some people want to read more: what each request sent, what came back, and what the database held. A guide is a document that goes with the video and has all of that.

1. Make the video with `axx demo`, as above. The guide is written from the same run.
2. Write the guide:

   ```sh
   axx demo --guide features/demos/register-a-parcel.demo.feature
   ```

   Axx runs nothing. It writes the guide from the last run in a few seconds, beside the video:

   ```text
   .axx/demo/register-a-parcel/
     register-a-parcel.mp4
     register-a-parcel.md
     register-a-parcel-pictures/
   ```

The guide is Markdown. For a web page or a PDF instead, name the file with `--out`, ending in `.html` or `.pdf`:

```sh
axx demo --guide --out docs/register-a-parcel.pdf features/demos/register-a-parcel.demo.feature
```

What the guide has:

| Part | Where it comes from |
| --- | --- |
| Its title and introduction | the name of the file's `Feature`, and the text you write under it |
| The scenario | the scenario's name, and the text you write under its `Scenario` line |
| What the scenario talks to | the services, databases and the like its steps reached |
| A section for each subtitle | the subtitle: its first sentence is the heading, the rest is the text |
| A picture of each section | the video's own picture at the end of the subtitle, without the subtitle |
| A link to that moment | the video, at the time the picture is from |
| The steps of each section | each step as the file has it, with its table or doc string, and everything it sent and got back |

A card in the video is a heading in the guide, with the sections after it under it.

The HTML and the PDF look like the video: its colors and fonts, dark or light as `packs.demo.theme` sets them, each request and what came back in a window like the video's, and code colored as the video colors it. A language your project adds to the video colors the guide's code too. In the HTML, each code block has a Copy button. The Markdown names each code block's language, so a site that shows Markdown colors it.

The text under `Feature` and `Scenario` is Gherkin's own description: lines of plain text between the keyword's line and the first step. Axx runs nothing from it, so it is the place for what a reader of the guide should know first:

```gherkin
Feature: Register a parcel
  A shop registers a parcel before a courier collects it. The parcel gets a
  tracking number, and the shop is charged for its size.

  Scenario: A shop registers a parcel
    The shop's own system does this through the API.

    # demo: A shop asks what a parcel costs.
    Given a POST request to /api/quotes
    When the request is executed
```

## Present it live

```sh
axx demo --present features/demos/register-a-parcel.demo.feature
```

1. Axx opens a page in your browser. Put that page on the screen the audience sees. It shows the demo's first card while your services start and what the demo sets up runs: the steps under `[cut]` at its start, such as launching a phone's app. The presenter's page says "Getting ready" until that is done, and "Waiting for you" after.
2. The presenter's page is for your own screen. It lists the subtitles and shows where you are. Press `p` on the audience's page and it opens in a small window of its own; a browser that lets a page open windows opens it by itself. Axx prints its address too.
3. A thin line moves across the top of the audience's page whenever the picture is waiting for the run: while the demo sets up, and while a step takes its time.
4. Press the right arrow, or the forward button of a clicker. The next subtitle shows and its steps run against the real system, in front of the audience.
5. Press the left arrow to go back. Back shows again what was shown. It does not undo anything in the system.
6. To end the show, press `q` or Esc on either page, "End the show" on the presenter's page, or Ctrl+C in the terminal. While a surface is pulled forward (see "Look into a window" below), Esc puts it back first. The show's pages close. A browser that does not let a page close itself shows "The show is over" instead. After a show you recorded, the presenter's page stays open until the video is made.

A subtitle with the steps under it is one **beat**: forward moves a beat at a time. A move of the camera or of a surface plays within the beat it starts in: one that would go on past the beat's end starts sooner, so that the audience sees it to its end.

A Scenario Outline plays a row at a time. When a row's last beat has played, forward goes to the next row, which begins on a card with its name. Back moves within the row that shows.

### Look into a window

In a show, a window holds everything of what it shows: the whole body of a response, every row a selection found, all of a log's lines, the whole file. The picture is the same as the video's until you touch it.

| To | Do this |
| --- | --- |
| Scroll a window where it stands | Turn the wheel, or move two fingers, over it. A window fades out at an edge where it has more than it shows. |
| Pull a surface forward | Click it. It comes to the front as large as the picture, with larger letters, and the rest of the picture is dimmed. It scrolls there too, with a thin bar, and its text can be selected. |
| Pull forward what the step is about | Press `f`: the window under the diagram, or the surface in front. |
| Scroll what is forward | The wheel, or the up and down arrows. |
| Put it back | Press Esc or `f`, click beside it, or click the × at the top right. Going on to the next beat puts it back too. |

Any surface can come forward: a window, the diagram, a browser's page, a phone, a surface that stands aside. This works on the audience's page and on the picture of the show on the presenter's page, and each shows what you do on the other.

While the pen records, a click draws, so use `f`. With the pointer, a click on a surface still pulls it forward.

### Show your face

Click "face" on the presenter's page and your face shows in a circle at the bottom right of the show, from the camera of the computer the show is on: the browser asks for it once. It shows whether or not you record, and clicking "face" again takes it away. The presenter's page remembers the choice, so your next presentation in that browser starts with your face on.

### Record the presentation

The presenter's page can record the presentation as you give it, for a video of it afterwards.

1. On the presenter's page, choose what to record: your voice, your face, and a pen or a pointer.
2. Press "Record". The browser asks once for the microphone and the camera.
3. Present as you would. With your face on, the audience sees it in a circle at the bottom right of the show, where the video will have it. With the pen, draw on the picture of the show on the presenter's page, or on the audience's page: the audience sees it as you draw, and it goes when the show goes on to the next beat. With the pointer, press and move to point.
4. Press "Stop", or end the show, which stops the recording too. The video is made while you present, a couple of seconds behind you, so it is done a few seconds after you stop. Until then the presenter's page shows how far it is, with "Cancel the video". Then it links the video. After the show ends, the presenter's page stays open for this, and "Close" on it ends the command.

A canceled video can be made again with "Make the video". That makes it from the start, in about half as long as the recording.

The video is the show as you presented it, at your pace, drawn frame by frame as a demo's video is: your voice is its sound, your face is in a circle at the bottom right, and the pen and the pointer are over the picture. What you scrolled or pulled forward is not in the video: it shows each window as it stood. It is written beside the demo's other files, as `presentation-<time>.mp4` in its folder in `.axx`, and what was recorded is kept in `presentations/` there. Nothing goes into the feature file.

### When a step fails

A step that fails is not shown to the audience. The presenter's page shows the step and its error, and you choose:

| Choice | Key | What happens |
| --- | --- | --- |
| Try the step once more | `r` | The step runs again. |
| Play on from the last take | `t` | The show continues from the last run of the demo that passed. The stage says "recorded" in a corner. |
| Start again from the top | `0` | The scenario runs again from its first step to where the show was. The stage says "One moment" until it is there. |

The last take is what `axx demo` kept the last time it made the video, so make the video before you present. To show only that take and run nothing, where nothing may go wrong:

```sh
axx demo --present --recorded features/demos/register-a-parcel.demo.feature
```

## Change it in the studio

The studio is a page where you watch a demo and change how it is told, until it is right. It is a pack of its own, `demo-studio`, and experimental as the demo pack is.

```sh
axx pack add demo-studio
axx demo features/demos/register-a-parcel.demo.feature
axx demo --studio features/demos/register-a-parcel.demo.feature
```

1. The second command runs the demo once. The studio shows that run: it starts no services and runs no scenario.
2. The third command opens the studio in your browser. The demo plays in the middle. Under it is the video's time, from left to right, as tracks. On the left is the library, and on the right the one thing you picked.
3. Click a block on a track. The picture goes there, and the right side shows that one thing and nothing else.
4. Change it. It plays again by itself, so that you see the change. A button under the picture turns that off.
5. When the demo is right, press "Make the video". The studio makes it from the same run, and gives you a link to watch it.

"Auto" at the top turns `[auto]` on and off. With it on, what it adds is dashed on the timeline: pick one, and the arrow at the side adopts it, writing it into the file; "Adopt all" adopts them all and turns auto off.

To add a card, right-click a row under Picture where it is to show, and pick "Add a card here": it shows at that moment. Drag a card's block to any other moment. Its side has how long it stays, its size (100% fills the picture; less puts it beside the others, and then where it stands), and what is behind its words.

| Track | What its blocks are | Click one, and the side has |
| --- | --- | --- |
| Steps | The cards and the steps the video shows. | A step: how long it plays, and how long the picture holds after it. A card: its words, and how long it stays. |
| Narration | The subtitles: what the video says. | The words, when they show after their step begins, and how long they stay. |
| Picture | A row for each surface: the card, the diagram, its window, a browser, a phone. On each row, what it shows and its animations, in a colour of their own; one the video adds by itself, where the project has `auto`, is dashed. How the scene changes stands across all the rows. | What the picture shows, the window's place, or an animation. A change of scene: how the one turns into the next. A card: what is behind its words. |
| Camera | The camera's moves, each as long as it takes, and striped after it for as long as the camera stays there. | The move. |
| Recordings | A row each for your voice, your face, a pen and a pointer, with a block for each take. Click a row to record from there. | The take: when it starts, and holding the step for it. Or what to record, and "Record". |

### The run, and its calls

"Video | Run" at the top left of the tracks switches the timeline between the video and the whole run. The run lays out every step as the video would show it if it left nothing out:

| Track | What its blocks are |
| --- | --- |
| Calls | `cut`, where the video stops showing the steps, and `action`, where it shows them again. |
| Steps | Every step, and the cards. A step the video leaves out is striped; one the run did not get to is dashed, at the end. |
| In the video | Which stretches of the run the video shows, and where they are in it. |

1. Drag a call to another step. The steps it passes are left out, or brought back, and the calls move in the file.
2. Right-click a step to leave it out or bring it back, alone or with the steps after it: "Cut here", "Action here".
3. Click a call, then the bin or Delete, to remove it: the steps it left out are back.
4. On the video's Steps track, a mark shows where steps are left out: click it to see them in the run.

The last run has every step it ran, the left-out ones too, so a step comes back at once. A step the run did not get to needs another run.

### A move, an animation, and their options

The side of a move or an animation has its name at the top, with what it does on hover, and its actions as icons beside it: play it, duplicate it, or remove it. Under it: what it is of (press several surfaces to animate them together, or everything), the way it goes, forward or reverse, and when it starts. A change of scene has how the one scene turns into the next.

Its options are folded under "Options", with their values in a line; "In the file" has the cue that says it. A section stays open or folded as you leave it. An option the cue sets has ↺ beside it, which takes it out of the cue, back to the default; one from your project's `axx.yaml` says "project".

Drag a move's block to start it sooner or later: it moves to the cue of the step it then starts in, as one change. A picked move has its two ends just outside it: drag the left one to start it sooner and take longer, the right one to take longer or shorter.

### The library

On the left is the library, with two tabs: the camera's moves and the animations, each with a small picture and what it does. Those marked ⇄ (`merge`, `glide`, `swing`) go where the scene changes: click one to put it at the change of scene nearest the playhead, or right-click a row where the scene changes and pick "Merge into the next scene", or "Merge the browser into the next scene".

| You click a picture in the library | And |
| --- | --- |
| With a move or an animation picked | It is that one instead. |
| A camera move, with no move picked | It is added where the video is. |
| An animation, with a surface's row picked | It is added to that surface, where the video is. |
| Anything else | The studio says what to click first, and the places light up. Nothing is written. |

You can also drag a picture from the library onto the timeline: a camera move onto the Camera track, an animation onto a surface's row, or onto how something comes and goes, which it replaces.

### Right-click

Right-click a place on a track, or press and hold it, for what can be done there: on the Steps track, add a card; on Narration, add a line; on the Camera track, add a camera move; on a surface's row, animate that surface, or everything; near where the scene changes, how it changes; on a block, play it, change it, copy, paste, duplicate it or remove it. A line with › opens the pictures to pick from, with which way it goes at the top: forward or reverse. Right-click the picture to have the camera zoom in on that place, move to it, or go back to the whole stage.

### The file

"File", at the top, shows the feature file: what changed in it since the studio opened, with a few lines round each change, or the whole of it. What was put in is green, and what was taken out is red. The button says how many lines changed.

| Key | Does |
| --- | --- |
| Space | Plays, and stops. |
| ← → | Goes to the line before or after. |
| Delete | Removes the picked move, card or animation. |
| Esc | Picks nothing. |
| Cmd+C, Cmd+V, Cmd+D | Copies, pastes and duplicates the picked move or animation. |
| Cmd+Z | Takes the last change back. |

### Times

Click a step on the Steps track. Its block has two edges to drag: where the step ends, and where the hold after it ends. The tracks go on a little past the video's end, so that the last hold can be dragged longer. The studio says when a hold would add nothing, because the picture already waits for the line to be read.

A choice that is filled is what the line says. A choice with a lighter edge is what the video does by itself. When you choose what the video already did by itself, the studio says that the video looks the same, so that you do not look for a change.

Every change is written into the feature file as you make it, as the `# demo:` line you would have typed. The side shows the part of that line it wrote, and the top of the page says that it was saved. So the file stays the demo: you commit it as before, and there is nothing else to keep. "Undo" puts the file back as it was before a change, and Cmd+Z or Ctrl+Z does the same; a change that moved a direction from one line to another is taken back at once.

| The studio | Does |
| --- | --- |
| Changes | The `# demo:` lines of the feature file. |
| Never changes | The scenario's steps, their tables, or anything else in the file. |
| Refuses | A change that would leave a mistake in a cue. It says what is wrong, and the file stays as it was. |
| Reads | The file again when you change it in an editor meanwhile. |

### Record

The Recordings track has four rows: your voice, your face, a pen and a pointer. Each is recorded on its own, from any moment of the video, for as long as you go on.

1. Click a row where you want to start, or right-click it and choose "Record ... here". The side is that row's recording, with what to record ticked: "voice", "face", and "pen" or "pointer". Tick more to record them together.
2. Press "Record". The browser asks once for the microphone, and for the camera when "face" is ticked. The video plays from that moment while you record.
3. Speak. A bar shows that the microphone hears you. With a pen, press and draw on the picture. With a pointer, press and move to point.
4. Press "Stop". The silence before your first word is cut off. Each thing you recorded is a take on its own row.

A take is a block you can move: drag it, or type when it starts. Drag its ends to trim it. "Remove" takes it away.

| You record | The video has |
| --- | --- |
| Your voice | Its sound, where the take is. |
| Your face | Your picture in a round frame in the bottom right corner, while the take goes on. |
| A pen | What you drew, drawn as you drew it. |
| A pointer | A dot where you pointed, while you pointed. |

A take stays with the step it starts in: when the demo is told otherwise and the step moves, the take moves with it. Where a take goes on past the end of its step, its side says by how much, and "Hold the step for it" has the picture wait after the step until the take ends: a `[pause]` on the step's cue, which moves everything after it later.

The recordings are kept in the demo's folder in `.axx`, beside its runs. They are not a part of the project, and nothing of them is in the feature file or committed.

`axx demo` and `axx demo --recut` then make the video with what you recorded: your voice under the picture, and your face, your pen and your pointer over it.

## Show the steps in a terminal

`[show terminal]` shows the steps as someone would type them. A command a step ran (the cli pack's steps) is that command, typed out, with what it printed under it. A request to a service is the curl command that makes it, typed out as the step plays, and what came back is printed under it. What the scenario found in a database or on a topic is a line that says where, with what was there.

```text
# demo: [show terminal] A shop asks what a parcel costs.
```

Use the terminal where the command line is the point: a demo of a command-line tool, or an audience that would type the request themselves. Beside a diagram it says the same thing twice, as the window under the diagram already shows the request and what came back.

A demo of a command-line tool is made of these: the parcels example has one of axx itself (`examples/parcels/showcase`), whose scenario shows a demo's file, runs `axx demo` on it, and watches the video it made play in a browser.

A curl command is what the step sent: its method, its address and its body. It has no headers but the body's type, as headers carry credentials.

The same call shows under the diagram by itself, as an API client has it: the method and the address in a line with the status, and under it what was sent beside what came back. `[show api]` gives that window the picture to itself, where a payload needs the room.

## Show a file in an editor

`[show editor]` shows a file a step read, as an editor has it: a window with a tab for the file and its line numbers. A feature file has the colors of what it is made of, and a demo's cues stand out in it, their directions apart from what the audience reads. A file too long to show whole scrolls as its step plays.

A step shows a file by reading it: the files pack's check that a file contains a text, or a cloud storage pack's of an object.

```text
# demo: [show editor] This is the test we already have.
```

## Set the pace

A demo video is paced for someone who reads its subtitles and sees the system for the first time. A video with a voice can be tighter, as a line is heard faster than it is read. `pace` in `axx.yaml` says how long things stay, in seconds:

```yaml
packs:
  demo:
    pace:
      read: 1.5   # how long a subtitle stays before its words are counted (default 2)
      word: 0.33  # what each of its words adds (default 0.42)
```

`exchange`, `check`, `screen`, `card` and `end` set how long a step that sent something lasts, a step that only checked, the least a step on a screen lasts, a card that says no time, and the last picture.

A file too long for the editor scrolls as its step plays, and the terminal shows the last lines of a command's long output. To show them a page at a time instead, set `page`, the seconds each page stays. The video then holds a step long enough for each of its pages:

```yaml
packs:
  demo:
    pace:
      page: 3   # each page of a long file or output stays 3 seconds
``` How long a move or an animation takes is its option `for`, which [your project's defaults](#your-projects-defaults) set. The pace is the video's: before an audience the presenter sets it.

## Give it your own look

The stage is a web page, and its look is yours to change in `axx.yaml`.

```yaml
packs:
  demo:
    theme:
      caller: shop            # with no diagram of your own: a box for whoever uses the system
      colors:
        background: "#101418"
        sent: "#ffb000"
    styles: [demo/stage.css]  # your own stylesheet, loaded after the pack's
    scenes: [demo/scenes.js]  # your own scripts, loaded after the pack's
    surfaces: [ledger]        # your own surfaces, for [show ledger]
    directions: [confetti]    # your own directions, like [confetti]
```

To make your demos on a light ground, set the mode. The pack then uses the light colors of Axx's own site, for its windows, its text, its code and the wind behind them:

```yaml
packs:
  demo:
    theme:
      mode: light   # dark (the default) or light
```

A color you set yourself is yours in either mode. What a screen shows is not changed: a dark web page stays dark in a light demo.

Without any of that, the stage has Axx's own look: near-black grays, green and red for how a step went, and two accents, `accent` (a walnut brown, for small type) and `mark` (an oxblood red, for marks such as the terminal's prompt). The colors you can set are `background`, `surface`, `rule`, `text`, `muted`, `line`, `sent`, `seen`, `failed`, `accent` and `mark`.

## Set the video's size and sharpness

```yaml
packs:
  demo:
    size: 3840x2160   # the video's size (default 1920x1080)
    fps: 60           # frames a second (default 30)
    screens: full     # how a screen is captured: full (the default) or half
```

With `screens: full`, a phone's screen and a desktop are captured at their every pixel, and a browser's page with up to three pixels for each of its own, so they stay sharp in a large video. `half` captures them smaller, which is less work for a slow machine or device. A larger video takes longer to make: each of its frames is a larger picture.

A page is sharp wherever it stands still. A part of it that moves, such as a progress bar, is softer until it stops. This needs Chromium, Chrome or Edge, and a page with no frame of another site in it, such as an embedded map or a payment form. Any other page is captured at one pixel for each of its own, so its text is softer in a 4K video.

### A video for a phone

A video is for a regular screen, which is wide, or for a phone, which is upright. For a phone, give a size that is taller than it is wide:

```yaml
packs:
  demo:
    size: 1080x1920
```

The same run makes either one, so `axx demo --recut` with the other size gives you both from one run. In an upright video:

- The letters are as large as in a wide one.
- Two surfaces stand one over the other, where a wide video has them side by side.
- A map of the system is drawn from top to bottom where that leaves its letters larger. Beside a screen a small map often stays left to right.
- The window under a map has all the room below it, and larger letters. A request's window has what came back under what was sent.
- A phone's screen fits as it is.

A web page or a desktop app keeps the shape it had in the run, so a wide page is small in an upright video. For a demo that is meant for phones, run the page at a phone's width: give the web app a `viewport` (like `430x800`) or a `device` in the step that names it.

The diagram itself is a scene too, so a project that wants another drawing of its map than characters replaces it.

A scene draws one part of the stage: a surface from [the list above](#the-surfaces), or `card`, `subtitle` or `ticker` (the line that names the step). A scene your script registers replaces the pack's of that name. It is given the state of the moment and draws it:

```js
axxStage.scene('diagram', {
  mount(el, state) { el.innerHTML = '<div class="our-map"></div>'; },
  render(el, state) {
    // state.step is the step that plays, with what it sent and saw (state.step.exchanges);
    // state.progress is how far through it the video is, from 0 to 1.
  },
});

// Your own directions reach your script as the video comes to them.
axxStage.on('direction', (d) => { if (d.name === 'confetti') throwConfetti(); });
```

Draw from the state you are given, not from a clock of your own: the video asks the stage for the picture of each moment, in any order.

A project can add pictures of its own too, shown with `[show ...]` beside the pack's, and moves of the camera, animations, looks and languages of its own, named in `own` in `axx.yaml` (`own: {camera: [lift], animate: [lean]}`). Each takes every option. A pack can share them. [Build a demo's scenes](/guides/build-demo-scenes/) has the steps and the reference of what a scene is given.

## For agents

An agent makes a demo of what it built with the same commands. `axx demo <file> --json` reports the videos it made and where they are, so the agent can hand the video in with its work. `axx demo <file> --guide --json` reports the guide it wrote, and its pictures.
