"""BubbleBar's notification sounds, synthesised so they can be remade.

    python3 -I desktop/macos/Assets/src/sounds.py desktop/macos/Assets [name ...]

The family follows notify.caf, the "classic" sound: soft, almost pure sine
notes in C major around middle C, a gentle attack and a quick clean decay, no
room, about half a second. Classic itself is a fifth (C4+G4) and then C5. Each
sound here is another short motif in that voice, so a kind of notification can
be told by ear while they all sound like BubbleBar.

Writes notify-<sound>.caf (48 kHz stereo, 16-bit, like notify.caf). Needs numpy
and macOS's afconvert.
"""
import os
import subprocess
import sys
import tempfile
import wave

import numpy as np

RATE = 48000
PEAK = 0.44  # the classic's peak: the same loudness


def hz(name):
    """Note name to Hz (A4 = 440)."""
    notes = {"C": -9, "D": -7, "E": -5, "F": -4, "G": -2, "A": 0, "B": 2}
    semis = notes[name[0]] + (1 if "#" in name else 0) + 12 * (int(name[-1]) - 4)
    return 440 * 2 ** (semis / 12)


def note(names, seconds=0.38, decay=0.075, attack=0.016, detune=0.0):
    """One soft note or chord: sines with a whisper of the second harmonic,
    a raised-cosine attack and an exponential decay, like the classic's."""
    x = np.arange(int(RATE * seconds)) / RATE
    out = np.zeros_like(x)
    for n in names.split("+"):
        f = hz(n) * (1 + detune)
        out += np.sin(2 * np.pi * f * x) + 0.06 * np.sin(4 * np.pi * f * x)
    out /= len(names.split("+")) ** 0.5
    a = np.where(x < attack, 0.5 - 0.5 * np.cos(np.pi * x / attack), 1.0)
    return out * a * np.exp(-x / decay)


def motif(steps, length=0.56):
    """Notes (names, start) laid on a stereo track; the right channel a hair
    detuned for a little width, as the classic has."""
    left = np.zeros(int(RATE * length))
    right = np.zeros_like(left)
    for names, start, gain in steps:
        for track, dt in ((left, 0.0), (right, 0.0015)):
            s = gain * note(names, detune=dt)
            i = int(start * RATE)
            end = min(len(track), i + len(s))
            track[i:end] += s[: end - i]
    return left, right


# id: (what it is for, the motif). The classic stays notify.caf as it is.
SOUNDS = {
    # New thread: a step up a third, then the fifth — smaller than the classic's octave.
    "step": [("C4+E4", 0.0, 1.0), ("G4", 0.15, 0.9)],
    # A Report waits: three notes up the chord, calm.
    "note": [("C4", 0.0, 0.9), ("E4", 0.12, 0.85), ("G4+C5", 0.24, 0.9)],
    # Someone is grilling you: a call — the same note twice, then the octave.
    "call": [("G4", 0.0, 0.9), ("G4", 0.12, 0.8), ("C5+G4", 0.26, 1.0)],
    # A grill waits for your answers: the classic's fifth rising to an open ninth, unresolved like a question.
    "ask": [("C4+G4", 0.0, 1.0), ("D5", 0.16, 0.95)],
    # An update: a quick arpeggio up to the E above, brighter than the rest.
    "rise": [("C4", 0.0, 0.8), ("G4", 0.07, 0.8), ("C5", 0.14, 0.85), ("E5", 0.21, 0.9)],
    # An alternative: the classic turned over, the octave falling to the fifth.
    "drop": [("C5", 0.0, 0.9), ("C4+G4", 0.16, 1.0)],
    # A cycle is about to end: a clock's two ticks, then the fifth below — time running down.
    "tick": [("G4", 0.0, 0.75), ("G4", 0.11, 0.7), ("C4+G4", 0.24, 1.0)],
    # A cycle was cut and the cooldown is in: down the chord to an open fifth, settling.
    "chill": [("G4+C5", 0.0, 0.9), ("E4", 0.14, 0.8), ("C4+G3", 0.28, 1.0)],
    # A TODO ticked in the menu (not a notification): a quick bright step up, done.
    "done": [("E5", 0.0, 0.8), ("G5+C6", 0.07, 0.9)],
}


def write_caf(left, right, path):
    peak = max(np.abs(left).max(), np.abs(right).max()) or 1
    left, right = left * PEAK / peak, right * PEAK / peak
    fade = np.linspace(1, 0, int(RATE * 0.02))
    left[-len(fade):] *= fade
    right[-len(fade):] *= fade
    frames = np.empty(len(left) * 2)
    frames[0::2], frames[1::2] = left, right
    with tempfile.TemporaryDirectory() as tmp:
        wav = os.path.join(tmp, "s.wav")
        with wave.open(wav, "wb") as w:
            w.setnchannels(2)
            w.setsampwidth(2)
            w.setframerate(RATE)
            w.writeframes((frames * 32767).astype("<i2").tobytes())
        subprocess.run(["afconvert", "-f", "caff", "-d", "LEI16", wav, path], check=True)


if __name__ == "__main__":
    out = sys.argv[1] if len(sys.argv) > 1 else "."
    only = sys.argv[2:]
    for name, steps in SOUNDS.items():
        if only and name not in only:
            continue
        length = max(start for _, start, _ in steps) + 0.4
        write_caf(*motif(steps, length), os.path.join(out, f"notify-{name}.caf"))
        print(f"notify-{name}.caf  {length:.2f}s")
