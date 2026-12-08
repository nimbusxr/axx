#!/usr/bin/env python3
"""Tests of soundtrack.py: one reading of a narration is cut into its lines where the lines end.

The takes are made up. Each line is a tone of its own pitch wherever the voice
speaks and quiet wherever it pauses, with the time ElevenLabs would give every
character, so what a clip holds can be told by its pitch. Nothing is asked of
ElevenLabs, and nothing is kept outside a temporary folder.

  python3 demo/soundtrack_test.py

Standard library only.
"""

import array
import base64
import importlib.util
import json
import math
import sys
import tempfile
import unittest
import wave
from pathlib import Path

spec = importlib.util.spec_from_file_location("soundtrack", Path(__file__).with_name("soundtrack.py"))
soundtrack = importlib.util.module_from_spec(spec)
spec.loader.exec_module(soundtrack)

RATE = soundtrack.RATE
# How long a stretch is listened to for its pitch.
HEARD = 0.05


def pitch(line: int) -> int:
    """The pitch of a line's tone: far enough from every other line's to tell in a twentieth of a second."""
    return 300 + 200 * line


def reading(lines: list, late: float = 0.0):
    """A take of `lines`, as ElevenLabs answers one.

    A line is a list of (words, the seconds they take to say, the seconds of
    pause after them). With `late`, the times of everything after the first
    line are that much later than the sound (earlier, below zero), as the
    times of some takes are.

    Returns the take, the lines' texts and the pause after each line.
    """
    sound = array.array("h")
    characters, starts, ends, texts, after = [], [], [], [], []
    at = 0.0
    for number, line in enumerate(lines):
        off = late if number else 0.0
        texts.append(" ".join(words for words, _, _ in line))
        for index, (words, said, pause) in enumerate(line):
            for place, character in enumerate(words):
                characters.append(character)
                starts.append(at + off + said * place / len(words))
                ends.append(at + off + said * (place + 1) / len(words))
            sound.extend(
                int(8000 * math.sin(2 * math.pi * pitch(number) * sample / RATE)) for sample in range(round(said * RATE))
            )
            at += said
            between = " " if index < len(line) - 1 else "\n\n" if number < len(lines) - 1 else ""
            for place, character in enumerate(between):
                each = min(0.04, pause / len(between))
                characters.append(character)
                starts.append(at + off + each * place)
                ends.append(at + off + each * (place + 1))
            if index == len(line) - 1:
                after.append((at, at + pause))
            sound.extend([0] * round(pause * RATE))
            at += pause
    take = {
        "audio_base64": base64.b64encode(sound.tobytes()).decode(),
        "alignment": {
            "characters": characters,
            "character_start_times_seconds": starts,
            "character_end_times_seconds": ends,
        },
    }
    return take, texts, after


def heard(sound, lines: int) -> list:
    """The lines whose tone is in `sound`, in the order they are first heard."""
    found = []
    size = round(HEARD * RATE)
    for at in range(0, len(sound) - size + 1, size):
        chunk = sound[at : at + size]
        if (sum(s * s for s in chunk) / size) ** 0.5 < 5600:
            continue  # quiet, or a tone that starts, stops or fades in it
        crossings = sum(1 for a, b in zip(chunk, chunk[1:]) if (a < 0) != (b < 0))
        line = min(range(lines), key=lambda number: abs(2 * pitch(number) * HEARD - crossings))
        if line not in found:
            found.append(line)
    return found


# A narration whose lines end in the middle of a sentence, as subtitles do
# that follow what a video shows. Its second line ends at a comma, where the
# voice pauses for a moment, less than a second after a full stop, where it
# pauses longer.
NARRATION = [
    [("Holding a parcel", 1.2, 0.7)],
    [("A depot can hold a parcel until a day the customer picks.", 3.0, 0.5), ("Say it is out for delivery,", 0.8, 0.18)],
    [("and the hold is refused,", 1.3, 0.2), ("with the reason.", 0.9, 0.6)],
    [("Nothing is changed,", 1.0, 0.16), ("and the courier keeps it.", 1.4, 0.7)],
    [("Every hold is kept with who asked for it.", 2.6, 0.5)],
]


class Cuts(unittest.TestCase):
    def cut(self, lines: list, late: float = 0.0):
        take, texts, after = reading(lines, late)
        clips = soundtrack.clips_of(take, texts)
        self.assertEqual(len(clips), len(lines))
        for number, clip in enumerate(clips):
            self.assertEqual(heard(clip, len(lines)), [number], f"line {number + 1} ({texts[number]!r}) has the sound of other lines")
            said = sum(seconds for _, seconds, _ in lines[number]) + sum(pause for _, _, pause in lines[number][:-1])
            self.assertAlmostEqual(len(clip) / RATE, said, delta=2 * soundtrack.BREATH + 0.05, msg=f"line {number + 1} ({texts[number]!r})")
        return take, texts, after

    def test_a_line_ends_at_its_own_pause_and_not_at_a_longer_one_near_it(self):
        self.cut(NARRATION)

    def test_the_cuts_are_the_pauses_between_the_lines(self):
        take, texts, after = reading(NARRATION)
        sound = array.array("h")
        sound.frombytes(base64.b64decode(take["audio_base64"]))
        lines, at = [], 0
        for text in texts:
            lines.append((at, at + len(text) - 1))
            at += len(text) + 2
        ends = take["alignment"]["character_end_times_seconds"]
        cuts = soundtrack.breaks(sound, soundtrack.pauses(sound), "\n\n".join(texts), ends, lines)
        self.assertEqual(len(cuts), len(lines) - 1)
        for (start, stop), (began, ended) in zip(cuts, after):
            self.assertAlmostEqual(start, began, delta=0.03)
            self.assertAlmostEqual(stop, ended, delta=0.03)

    def test_times_that_are_late_from_the_first_line_on(self):
        self.cut(NARRATION, late=1.3)

    def test_times_that_are_early_from_the_first_line_on(self):
        self.cut(NARRATION, late=-0.9)

    def test_a_line_the_voice_goes_on_from_without_a_pause(self):
        # After "with the reason" the voice leaves the gap there is between
        # any two words, too short to be a pause.
        lines = [list(line) for line in NARRATION]
        lines[2] = [("and the hold is refused,", 1.3, 0.2), ("with the reason", 0.9, 0.04)]
        self.cut(lines)

    def test_one_line(self):
        self.cut(NARRATION[:1])


class Track(unittest.TestCase):
    def test_every_line_is_said_at_its_subtitle(self):
        take, texts, _ = reading(NARRATION)
        with tempfile.TemporaryDirectory() as work:
            kept, argv = soundtrack.CACHE, sys.argv
            soundtrack.CACHE = Path(work, "voice")
            soundtrack.CACHE.mkdir()
            # The take is kept, so that the script asks ElevenLabs for nothing.
            name = soundtrack.kept_name("\n\n".join(texts))
            (soundtrack.CACHE / f"{name}.json").write_text(json.dumps(take))
            # A subtitle every eight seconds: each line has its time to itself.
            subtitles = Path(work, "video.srt")
            subtitles.write_text(
                "".join(
                    f"{number + 1}\n00:00:{8 * number:02},000 --> 00:00:{8 * number + 6:02},000\n{text}\n\n"
                    for number, text in enumerate(texts)
                ),
                encoding="utf-8",
            )
            out = Path(work, "video.wav")
            try:
                sys.argv = ["soundtrack.py", str(subtitles), str(out), str(8 * len(texts))]
                soundtrack.main()
            finally:
                soundtrack.CACHE, sys.argv = kept, argv
            with wave.open(str(out), "rb") as made:
                self.assertEqual((made.getframerate(), made.getnchannels(), made.getsampwidth()), (RATE, 1, 2))
                track = array.array("h")
                track.frombytes(made.readframes(made.getnframes()))
            if sys.byteorder == "big":
                track.byteswap()
            self.assertAlmostEqual(len(track) / RATE, 8 * len(texts), delta=0.01)
            for number, text in enumerate(texts):
                shown = track[8 * number * RATE : 8 * (number + 1) * RATE]
                self.assertEqual(heard(shown, len(texts)), [number], f"while subtitle {number + 1} ({text!r}) shows")
                # It starts a moment after its subtitle shows: after the quiet
                # kept before a line, which the take's first line has none of.
                first = next(at for at, sample in enumerate(shown) if abs(sample) > 1000) / RATE
                self.assertAlmostEqual(first, soundtrack.LEAD + (soundtrack.BREATH if number else 0), delta=0.05)


if __name__ == "__main__":
    unittest.main()
