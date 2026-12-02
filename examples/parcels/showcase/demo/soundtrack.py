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
# ElevenLabs' times for where a line starts and ends can be a second off, so a
# line is cut where the voice pauses: below QUIET (16-bit RMS, about -40 dB)
# for PAUSE seconds or more, measured in steps of STEP.
QUIET = 300
PAUSE = 0.15
STEP = 0.02
# How far either side of where the times put a break its pause is looked for.
WINDOW = 1.0
# The fade, in samples, on a line that ends where its take ends, still voiced.
TAIL = RATE * 6 // 100
# How lines are cut from a take. Changing how changes every track made.
CUTTING = ["pauses", QUIET, PAUSE, STEP, WINDOW, TAIL]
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

    # Where each line is said by the times. They are a guide and no more: a
    # paragraph break is timed shorter than the voice pauses for it, so from
    # the first break on they run early, by as much as a second.
    spans, at = [], 0
    for text in texts:
        spans.append((starts[at], ends[at + len(text) - 1]))
        at += len(text) + 2
    length = len(sound) / RATE
    quiet = pauses(sound)

    # The cut between two lines is in the pause the voice makes between them:
    # the longest pause near where the times put the break, once they are
    # moved on by how far off they were at the break before. Where there is no
    # pause near, the times are all there is.
    cuts, off = [], 0.0
    for index in range(len(spans) - 1):
        timed = (spans[index][1] + spans[index + 1][0]) / 2
        near = timed + off
        found = [
            (stop - start, start, stop)
            for start, stop in quiet
            if stop > near - WINDOW and start < near + WINDOW and start > (cuts[-1][1] if cuts else 0.0)
        ]
        if found:
            _, start, stop = max(found)
            cuts.append((start, stop))
            off = (start + stop) / 2 - timed
        else:
            cuts.append((near, near))

    # Each line runs from the end of the pause before it to the start of the
    # one after it, with a breath of the quiet on either side.
    first = quiet[0][1] if quiet and quiet[0][0] == 0.0 else 0.0
    last = quiet[-1][0] if quiet and quiet[-1][1] >= length - STEP else length
    clips = []
    for index in range(len(spans)):
        start = cuts[index - 1][1] if index else first
        stop = cuts[index][0] if index < len(cuts) else last
        middle_before = (cuts[index - 1][0] + cuts[index - 1][1]) / 2 if index else 0.0
        middle_after = (cuts[index][0] + cuts[index][1]) / 2 if index < len(cuts) else length
        clip = sound[round(max(middle_before, start - BREATH) * RATE) : round(min(middle_after, stop + BREATH) * RATE)]
        fade(clip, RATE // 100)
        # ElevenLabs often ends a take on the last sound of its last word, still
        # voiced: that line is let down gently, so it does not stop with a click.
        if index == len(spans) - 1 and stop >= length - STEP:
            fade_out(clip, TAIL)
        clips.append(clip)
    return clips


def loud(sound: array.array, at: float) -> bool:
    """True when the voice is speaking in the STEP of sound from `at`."""
    chunk = sound[max(0, round(at * RATE)) : round((at + STEP) * RATE)]
    return bool(chunk) and (sum(s * s for s in chunk) / len(chunk)) ** 0.5 > QUIET


def pauses(sound: array.array) -> list:
    """Every stretch of at least PAUSE seconds where the voice is quiet: (start, stop)."""
    found, began, at = [], None, 0.0
    length = len(sound) / RATE
    while at < length:
        if loud(sound, at):
            if began is not None and at - began >= PAUSE:
                found.append((began, at))
            began = None
        elif began is None:
            began = at
        at += STEP
    if began is not None and length - began >= PAUSE:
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
