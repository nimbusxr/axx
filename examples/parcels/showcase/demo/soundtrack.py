#!/usr/bin/env python3
"""The voice of axx's own demo video: each subtitle, spoken by ElevenLabs, at its time.

It is this project's soundtrack command (packs.demo.soundtrack.command in
axx.yaml): axx makes no sound and ships no voice, and runs a project's command
for one. axx runs it once per video with

  AXX_DEMO_SUBTITLES   the video's subtitles with their times, a .srt file
  AXX_DEMO_SOUNDTRACK  where to write the sound: a WAV file as long as the video
  AXX_DEMO_SECONDS     how long the video is

It speaks only when asked to, with SHOWCASE_SPEAK=1: without it nothing is sent
anywhere, a video keeps the narration it already has, or is silent. A test run
and CI never set it. Only the subtitles' text is sent.

It needs an ElevenLabs API key with the text-to-speech permission in
ELEVEN_LABS_TOKEN (or ELEVENLABS_API_KEY). Without a key the video stays silent
and this says so.

  SHOWCASE_VOICE      an ElevenLabs voice id (default: tnSpp4vdxKPjI9w0GnoV)
  SHOWCASE_MODEL      an ElevenLabs model id (default: eleven_v3)
  SHOWCASE_STABILITY  0 lively, 0.5 natural, 1 steady (default: 0.5)
  SHOWCASE_SPEED      how fast it speaks, 0.7 to 1.2 (default: 1.0)

It asks ElevenLabs only when it has to, and says on stderr which it did:

  - The subtitles and their times are what they were: the soundtrack made
    last time is reused as it is.
  - Only the times changed (a recut, a different pace): the narration kept
    from last time is placed at the new times.
  - A few lines changed: only those lines are fetched, each with the line
    before it so the voice says it as what comes next. The rest is taken from
    the narration kept from last time. SHOWCASE_WHOLE=1 fetches the whole
    narration again instead, as one reading.
  - Most of it changed, or it is new: the whole narration is fetched.

What it keeps is in .axx/demo/voice, or the folder SHOWCASE_VOICE_CACHE names:
keep that folder between runs and nothing is fetched twice. SHOWCASE_OFFLINE=1
forbids fetching: a narration that is not kept is then an error.

A video's narration is read in one piece, so it sounds like one person telling
one story, and is then placed line by line at the subtitles' times. What is
kept is keyed by the text, the voice, the model and the settings.
SHOWCASE_TIMES=1 says how much time each line had to spare.

Run it by hand on any .srt to hear a take:
  demo/soundtrack.py subtitles.srt out.wav [seconds]

Standard library only.
"""

import array
import base64
import bisect
import hashlib
import json
import os
import re
import shutil
import sys
import urllib.error
import urllib.request
import wave
from pathlib import Path

RATE = 24_000  # ElevenLabs' pcm_24000: 16-bit mono

VOICE = os.environ.get("SHOWCASE_VOICE", "tnSpp4vdxKPjI9w0GnoV")
MODEL = os.environ.get("SHOWCASE_MODEL", "eleven_v3")
# How the voice reads. Stability is the one that matters most: lower is livelier
# and less even, higher is steadier and flatter (v3 takes 0, 0.5 or 1).
SETTINGS = {
    "stability": float(os.environ.get("SHOWCASE_STABILITY", "0.5")),
    "similarity_boost": 0.75,
    "style": 0.0,
    "use_speaker_boost": True,
    "speed": float(os.environ.get("SHOWCASE_SPEED", "1.0")),
}
CACHE = Path(os.environ.get("SHOWCASE_VOICE_CACHE", ".axx/demo/voice"))
# Text-to-speech is off unless this is set: nothing is sent to ElevenLabs, a
# narration already kept is still used, and one that is not kept is silence.
SPEAK = os.environ.get("SHOWCASE_SPEAK", "") not in ("", "0")
# Set to forbid any request to ElevenLabs: a narration that is not kept already is an error.
OFFLINE = os.environ.get("SHOWCASE_OFFLINE", "") not in ("", "0")
# A line starts a moment after its subtitle shows, and stops short of the next one.
LEAD = 0.3
GAP = 0.15
# What is kept of the quiet before and after a line.
BREATH = 0.12
# A line is cut from a take where the voice pauses: below QUIET (16-bit RMS,
# about -40 dB) for PAUSE seconds or more, measured in steps of STEP.
QUIET = 300
PAUSE = 0.15
STEP = 0.02
# Which pause ends a line is told by ElevenLabs' times for the take's
# characters. They say how far apart things are said better than when: from
# one line's end on they can all be early or late, by a second and never by
# more than REACH. So the pauses that end the lines are found for all the
# lines at once (`breaks`), as the ones that cost least by these:
#
#   GIVE, SLIP, JUMP  the times are as far off at one line's end as at the
#                     line's before it, give or take GIVE: SLIP for each
#                     second of difference past that, and JUMP at most
#   STOP, NO_STOP     a full stop in a line is a pause too, as long before the
#                     line's end as the times say: STOP off for one whose
#                     pause starts just there, NO_STOP on for one with no
#                     pause within NEAR, and in between by how near it is
#   COMMA             the same for a comma, which has a pause half the time:
#                     COMMA off for one whose pause is there
#   THROUGH, SPOKEN   no pause starts where the times put the line's end: the
#                     voice goes on into the next line, and the line is cut
#                     in the gap between two words that is there (quiet for
#                     GAP seconds, no farther than BETWEEN from where the
#                     times say). SPOKEN more where there is no gap either:
#                     the voice is in the middle of a word there, and the cut
#                     is the quietest moment within AROUND
REACH = 2.5
NEAR = 0.3
GIVE, SLIP, JUMP = 0.15, 2.0, 1.0
STOP, NO_STOP, COMMA = 0.5, 0.25, 0.15
THROUGH, SPOKEN = 0.6, 0.5
GAP, BETWEEN, AROUND = 0.04, 0.25, 0.12
# How many ways of cutting a take are followed from one line to the next.
FOLLOWED = 16
# The fade, in samples, on a line that ends where its take ends, still voiced.
TAIL = RATE * 6 // 100
# How lines are cut from a take. Changing how changes every track made.
CUTTING = ["marks", QUIET, PAUSE, STEP, REACH, NEAR, GIVE, SLIP, JUMP, STOP, NO_STOP, COMMA, THROUGH, SPOKEN, GAP, BETWEEN, AROUND, TAIL]
# How words are said, where the spelling misleads the voice.
SAY = {
    r"\baxx\b": "acks",
    r"\bYAML\b": "yammel",
    r"\bJSON\b": "jason",
    r"\.json\b": " dot jason",
}


def cues(srt: str):
    """The subtitles: (start, end, text), in seconds."""
    found = []
    for block in re.split(r"\n\s*\n", srt.strip()):
        lines = block.strip().splitlines()
        times = next((line for line in lines if "-->" in line), None)
        if not times:
            continue
        start, end = (seconds(part) for part in times.split("-->"))
        text = " ".join(lines[lines.index(times) + 1 :]).strip()
        if text:
            found.append((start, end, text))
    return found


def seconds(stamp: str) -> float:
    hours, minutes, rest = stamp.strip().split(":")
    return int(hours) * 3600 + int(minutes) * 60 + float(rest.replace(",", "."))


def spoken(text: str) -> str:
    """The subtitle as the voice should say it."""
    # A card's number ("2. The video") is for the eye.
    text = re.sub(r"^\d+\.\s+", "", text)
    for pattern, replacement in SAY.items():
        text = re.sub(pattern, replacement, text)
    return text


def kept_name(script: str) -> str:
    """The name a take of this script is kept under: the script, the voice and how it reads."""
    body = {"text": script, "model_id": MODEL, "voice_settings": SETTINGS}
    return hashlib.sha256(json.dumps([VOICE, body], sort_keys=True).encode()).hexdigest()[:24]


def take(key: str, script: str, why: str):
    """ElevenLabs reading `script` in one piece, with the time of every character.

    The take already kept is used if there is one. `None` when there is none
    and no key to ask with.
    """
    cached = CACHE / f"{kept_name(script)}.json"
    if cached.exists():
        return json.loads(cached.read_text())
    if not SPEAK:
        say("the narration is new and text-to-speech is off (set SHOWCASE_SPEAK=1 to ask ElevenLabs): this video is silent")
        return None
    if OFFLINE:
        sys.exit(
            "soundtrack: the narration changed and SHOWCASE_OFFLINE forbids asking ElevenLabs for it; "
            f"make this video once without it, and keep {CACHE}"
        )
    if not key:
        say("the narration is new and there is no ELEVEN_LABS_TOKEN in the environment, so this video has no voice")
        return None
    say(f"{why}: sending {len(script)} characters to ElevenLabs")
    body = {"text": script, "model_id": MODEL, "voice_settings": SETTINGS}
    request = urllib.request.Request(
        f"https://api.elevenlabs.io/v1/text-to-speech/{VOICE}/with-timestamps?output_format=pcm_{RATE}",
        data=json.dumps(body).encode(),
        headers={"xi-api-key": key, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=300) as response:
            answer = json.loads(response.read())
    except urllib.error.HTTPError as error:
        detail = error.read().decode(errors="replace")[:400]
        sys.exit(f"soundtrack: ElevenLabs answered {error.code}: {detail}")
    except urllib.error.URLError as error:
        sys.exit(f"soundtrack: could not reach ElevenLabs: {error.reason}")
    answer = {"audio_base64": answer["audio_base64"], "alignment": answer["alignment"]}
    CACHE.mkdir(parents=True, exist_ok=True)
    cached.write_text(json.dumps(answer))
    return answer


def clips_of(answer: dict, texts: list) -> list:
    """A take of `texts`, read a line to a paragraph, taken apart into its lines."""
    script = "\n\n".join(texts)
    sound = array.array("h")
    sound.frombytes(base64.b64decode(answer["audio_base64"]))
    if sys.byteorder == "big":
        sound.byteswap()
    starts = answer["alignment"]["character_start_times_seconds"]
    ends = answer["alignment"]["character_end_times_seconds"]
    if len(starts) != len(script):
        sys.exit("soundtrack: ElevenLabs timed a different text than it was sent; try another model")

    # Where each line is in the script: its first character and its last.
    lines, at = [], 0
    for text in texts:
        lines.append((at, at + len(text) - 1))
        at += len(text) + 2
    length = len(sound) / RATE
    quiet = pauses(sound)
    cuts = breaks(sound, quiet, script, ends, lines)

    # Each line runs from the end of the pause before it to the start of the
    # one after it, with a breath of the quiet on either side.
    first = quiet[0][1] if quiet and quiet[0][0] == 0.0 else 0.0
    last = quiet[-1][0] if quiet and quiet[-1][1] >= length - STEP else length
    clips = []
    for index in range(len(lines)):
        start = cuts[index - 1][1] if index else first
        stop = cuts[index][0] if index < len(cuts) else last
        middle_before = (cuts[index - 1][0] + cuts[index - 1][1]) / 2 if index else 0.0
        middle_after = (cuts[index][0] + cuts[index][1]) / 2 if index < len(cuts) else length
        clip = sound[round(max(middle_before, start - BREATH) * RATE) : round(min(middle_after, stop + BREATH) * RATE)]
        fade(clip, RATE // 100)
        # ElevenLabs often ends a take on the last sound of its last word, still
        # voiced: that line is let down gently, so it does not stop with a click.
        if index == len(lines) - 1 and stop >= length - STEP:
            fade_out(clip, TAIL)
        clips.append(clip)
    return clips


def breaks(sound: array.array, quiet: list, script: str, ends: list, lines: list) -> list:
    """Where a take is cut between its lines: for each two, the pause between them, (start, stop).

    `quiet` is the take's pauses, `ends` the voice's time for the end of each
    character of `script`, and `lines` the first and last character of each
    line. Where the voice makes no pause between two lines the cut is one
    moment, twice.

    The longest pause near where the times put a line's end is not the line's:
    a line that ends at a comma is followed by a short pause, and a full stop a
    second before it by a longer one. And a cut is not looked for from where
    the cut before it was found, as one wrong cut then puts every cut after it
    wrong. All the cuts are found at once.
    """
    begins = [start for start, _ in quiet]
    gaps = pauses(sound, GAP)

    def paused(at: float) -> float:
        """How near to `at` a pause starts: 1 for just there, down to 0 for NEAR away or more."""
        index = bisect.bisect_left(begins, at)
        return max([0.0] + [1 - abs(begin - at) / NEAR for begin in begins[max(0, index - 1) : index + 1]])

    def said(first: int, last: int) -> float:
        """When the voice has said the characters from `first` to `last`, by the times.

        That is the end of the last letter among them. The time of a full
        stop or a comma after it often has the pause that follows in it.
        """
        while last > first and not script[last].isalnum():
            last -= 1
        return ends[last]

    # The full stops and commas inside each line: (when the times say, a full stop).
    marks = [
        [(said(first, at), script[at] in ".?!") for at in range(first, last) if script[at] in ".?!,;:" and script[at + 1] == " "]
        for first, last in lines
    ]

    def marked(line: int, off: float) -> float:
        """What the line's own marks say of its times being `off`: the less, the likelier."""
        cost = 0.0
        for at, stop in marks[line]:
            there = paused(at + off)
            cost -= (STOP if stop else COMMA) * there
            if stop:
                cost += NO_STOP * (1 - there)
        return cost

    # A way of cutting the take so far: what it costs, how far off the times
    # are at its last cut, where that cut starts and stops, and which way of
    # cutting the lines before it goes on from.
    ways = [(0.0, 0.0, 0.0, 0.0, 0)]
    told = []
    for index in range(len(lines) - 1):
        end = said(*lines[index])
        found = {}
        # The line ends in a pause.
        for start, stop in quiet:
            off = start - end
            if abs(off) > REACH:
                continue
            least = None
            for back, (cost, was, _, before, _) in enumerate(ways):
                if start <= before:
                    continue
                cost += min(JUMP, SLIP * max(0.0, abs(off - was) - GIVE))
                if least is None or cost < least[0]:
                    least = (cost, back)
            if least:
                found["pause", start] = (least[0] + marked(index, off), off, start, stop, least[1])
        # No pause starts where the times put the line's end.
        for back, (cost, was, _, before, _) in enumerate(ways):
            at = end + was
            near = [(max(start - at, at - stop, 0.0), start, stop) for start, stop in gaps if start > before]
            apart, start, stop = min(near, default=(BETWEEN + 1, at, at))
            if apart > BETWEEN:
                # The voice is speaking there.
                cost += SPOKEN
                start = stop = max(quietest(sound, at), before)
            elif stop - start < PAUSE - 1e-6:
                # A gap between two words is cut in its middle; a pause is cut whole.
                start = stop = (start + stop) / 2
            way = (cost + THROUGH + marked(index, was), was, start, stop, back)
            if ("through", start, was) not in found or way < found["through", start, was]:
                found["through", start, was] = way
        ways = sorted(found.values())[:FOLLOWED]
        told.append(ways)

    # The way that cost least over the whole take, read back from its last cut.
    cuts, back = [], 0
    for ways in reversed(told):
        _, _, start, stop, back = ways[back]
        cuts.append((start, stop))
    return cuts[::-1]


def quietest(sound: array.array, at: float) -> float:
    """The quietest moment within AROUND of `at`: where a cut in no pause is heard least."""
    least, where = None, at
    moment = max(0.0, at - AROUND)
    while moment <= at + AROUND:
        chunk = sound[round(moment * RATE) : round((moment + STEP) * RATE)]
        if chunk:
            level = sum(s * s for s in chunk) / len(chunk)
            if least is None or level < least:
                least, where = level, moment + STEP / 2
        moment += STEP / 2
    return where


def loud(sound: array.array, at: float) -> bool:
    """True when the voice is speaking in the STEP of sound from `at`."""
    chunk = sound[max(0, round(at * RATE)) : round((at + STEP) * RATE)]
    return bool(chunk) and (sum(s * s for s in chunk) / len(chunk)) ** 0.5 > QUIET


def pauses(sound: array.array, least: float = PAUSE) -> list:
    """Every stretch of at least `least` seconds where the voice is quiet: (start, stop)."""
    found, began, at = [], None, 0.0
    length = len(sound) / RATE
    while at < length:
        if loud(sound, at):
            if began is not None and at - began >= least - 1e-6:
                found.append((began, at))
            began = None
        elif began is None:
            began = at
        at += STEP
    if began is not None and length - began >= least - 1e-6:
        found.append((began, length))
    return found


def closest(texts: list):
    """The kept take that shares the most lines with `texts`: (its answer, its lines).

    A take keeps the text it read, so the takes of this voice can be looked
    through for the last version of this narration.
    """
    best, shared = None, 0
    for kept in sorted(CACHE.glob("*.json")):
        try:
            answer = json.loads(kept.read_text())
            script = "".join(answer["alignment"]["characters"])
        except (ValueError, KeyError, TypeError):
            continue
        # Another voice, or another way of reading, is another narration.
        if kept.stem != kept_name(script):
            continue
        lines = script.split("\n\n")
        same = len(set(lines) & set(texts))
        if same > shared:
            best, shared = (answer, lines), same
    return best, shared


def narrate(key: str, texts: list) -> list:
    """Every line as 16-bit mono PCM.

    A narration is read in one request, a line to a paragraph, so the voice
    reads it as one person telling one story: a line picks up where the last
    one left off. The times it gives back for every character say where each
    line starts and ends.

    A narration that is a kept one with a few lines changed is not read again
    whole. The lines that stand are taken from the kept take, and each changed
    line is read on its own, after the line before it so that it is said as
    what comes next, and before the line after it so that the take does not
    end on it; only the changed line of that reading is used.
    """
    script = "\n\n".join(texts)
    if (CACHE / f"{kept_name(script)}.json").exists():
        say("the narration's words have not changed: re-timed the take already kept, nothing sent to ElevenLabs")
        return clips_of(take(key, script, ""), texts)

    (last, shared) = closest(texts)
    changed = len(texts) - shared
    if last and shared >= changed and not os.environ.get("SHOWCASE_WHOLE"):
        answer, lines = last
        kept = dict(zip(lines, clips_of(answer, lines)))
        clips = []
        for index, text in enumerate(texts):
            if text in kept:
                clips.append(kept[text])
                continue
            lead = texts[max(0, index - 1) : index]
            # The line after is read too, and left out: a take can end on its
            # last word still voiced, and the changed line is not that word.
            # A line already read the older way, with nothing after it, is kept.
            read = lead + [text]
            older = kept_name("\n\n".join(read))
            if not (CACHE / f"{older}.json").exists():
                read = read + texts[index + 1 : index + 2]
            again = take(key, "\n\n".join(read), f"line {index + 1} of the narration changed")
            if again is None:
                return []
            clips.append(clips_of(again, read)[len(lead)])
        say(f"{shared} of {len(texts)} lines are from the take already kept")
        return clips

    answer = take(key, script, "the narration is new")
    return clips_of(answer, texts) if answer else []


def say(message: str) -> None:
    print(f"soundtrack: {message}", file=sys.stderr)


def fade(samples: array.array, length: int) -> None:
    """Raises the first samples from nothing and lowers the last to it, so a cut does not click."""
    length = min(length, len(samples) // 2)
    for index in range(length):
        samples[index] = int(samples[index] * index / length)
    fade_out(samples, length)


def fade_out(samples: array.array, length: int) -> None:
    """Lowers the last `length` samples to nothing, so a cut line does not click."""
    length = min(length, len(samples))
    for index in range(length):
        at = len(samples) - length + index
        samples[at] = int(samples[at] * (1 - (index + 1) / length))


def main() -> None:
    args = sys.argv[1:]
    subtitles = args[0] if args else os.environ.get("AXX_DEMO_SUBTITLES")
    out = args[1] if len(args) > 1 else os.environ.get("AXX_DEMO_SOUNDTRACK")
    if not subtitles or not out:
        sys.exit(__doc__)
    srt = Path(subtitles).read_text(encoding="utf-8")
    lines = cues(srt)
    length = args[2] if len(args) > 2 else os.environ.get("AXX_DEMO_SECONDS")
    total = float(length) if length else (lines[-1][1] if lines else 0)

    # The same subtitles at the same times, said the same way, make the same
    # sound: the track made last time is the track.
    made = [srt, round(total, 3), VOICE, MODEL, SETTINGS, LEAD, GAP, BREATH, SAY, CUTTING]
    name = hashlib.sha256(json.dumps(made, sort_keys=True).encode()).hexdigest()[:24]
    kept = CACHE / "tracks" / f"{name}.wav"
    if kept.exists():
        shutil.copyfile(kept, out)
        say("the subtitles have not changed: reused the last soundtrack, nothing sent to ElevenLabs")
        return

    track = array.array("h", bytes(2 * round(total * RATE)))
    key = os.environ.get("ELEVEN_LABS_TOKEN") or os.environ.get("ELEVENLABS_API_KEY")
    texts = [spoken(text) for _, _, text in lines]
    clips = narrate(key, texts) if lines else []
    voiced = bool(clips)
    if not voiced:
        lines = []
    for index, (start, end, _) in enumerate(lines):
        after = index + 1 < len(lines)
        clip = clips[index]
        begin = round((start + LEAD) * RATE)
        # A line may run past its own subtitle into the pause after it, but
        # never into the next line.
        limit = round((lines[index + 1][0] + LEAD - GAP) * RATE) if after else len(track)
        limit = min(limit, len(track))
        room = max(0, limit - begin)
        if len(clip) > room:
            over = (len(clip) - room) / RATE
            print(
                f"soundtrack: line {index + 1} is {over:.1f}s too long for its subtitle and is cut: {texts[index]!r}",
                file=sys.stderr,
            )
            clip = clip[:room]
            fade_out(clip, RATE // 5)
        slack = (min(end * RATE, limit) - begin - len(clip)) / RATE
        if os.environ.get("SHOWCASE_TIMES"):
            print(f"soundtrack: line {index + 1}: {len(clip) / RATE:5.1f}s said, {slack:5.1f}s to spare", file=sys.stderr)
        track[begin : begin + len(clip)] = clip

    if sys.byteorder == "big":
        track.byteswap()
    with wave.open(out, "wb") as sound:
        sound.setnchannels(1)
        sound.setsampwidth(2)
        sound.setframerate(RATE)
        sound.writeframes(track.tobytes())
    if voiced:
        kept.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(out, kept)


if __name__ == "__main__":
    main()
