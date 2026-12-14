#!/usr/bin/env python3
"""Transcribe an MP3/WAV (via Demucs + Basic Pitch) or convert a MIDI into moosiq JSON."""

import argparse
import json
import math
import os
import re
import subprocess
import sys
import tempfile


PC_NAMES = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"]
CHORD_TEMPLATES = [
    ("", {0, 4, 7}),
    ("m", {0, 3, 7}),
    ("7", {0, 4, 7, 10}),
    ("m7", {0, 3, 7, 10}),
    ("dim", {0, 3, 6}),
]


def slugify(text: str) -> str:
    s = re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")
    return s[:60] or "untitled"


def load_midi_notes(midi_path: str):
    try:
        import pretty_midi
    except ImportError:
        sys.exit("Install dependencies first: pip install pretty_midi basic-pitch demucs")

    pm = pretty_midi.PrettyMIDI(midi_path)
    tempos = pm.get_tempo_changes()
    bpm = float(tempos[1][0]) if len(tempos[1]) else 96.0
    bps = bpm / 60.0

    notes = []
    pedals = []
    for inst in pm.instruments:
        if inst.is_drum:
            continue
        for n in inst.notes:
            start_b = round(n.start * bps, 4)
            dur_b = max(0.125, round((n.end - n.start) * bps, 4))
            hand = 1 if n.pitch >= 60 else 0
            notes.append([start_b, dur_b, int(n.pitch), hand, int(n.velocity), ""])
        # Extract CC64 damper pedal events if present
        ped_on = None
        for cc in sorted(inst.control_changes, key=lambda c: c.time):
            if cc.number != 64:
                continue
            if cc.value >= 64 and ped_on is None:
                ped_on = cc.time * bps
            elif cc.value < 64 and ped_on is not None:
                end_b = cc.time * bps
                if end_b - ped_on >= 0.4:
                    pedals.append({"start": round(ped_on, 4), "end": round(end_b, 4)})
                ped_on = None

    notes.sort(key=lambda x: (x[0], x[2]))
    if not notes:
        sys.exit("No pitched notes found in transcription")
    # Shift start so piece begins cleanly at beat 0
    offset = notes[0][0]
    if offset > 0.5:
        for n in notes:
            n[0] = round(n[0] - offset, 4)
        for p in pedals:
            p["start"] = round(max(0.0, p["start"] - offset), 4)
            p["end"] = round(max(0.0, p["end"] - offset), 4)

    max_beat = max(n[0] + n[1] for n in notes)
    bars = max(1, int(math.ceil(max_beat / 4.0)))

    # Fallback harmony-aware bar pedals if MIDI had no CC64 events
    if not pedals:
        pedals = [{"start": round(b * 4 + 0.08, 2), "end": round(b * 4 + 3.8, 2)} for b in range(bars)]

    chords = []
    for bar in range(bars):
        b0, b1 = bar * 4.0, (bar + 1) * 4.0
        bn = [n for n in notes if b0 - 0.01 <= n[0] < b1 - 0.01]
        if not bn:
            continue
        pcs = {n[2] % 12 for n in bn}
        lh = [n for n in bn if n[3] == 0]
        bass_pc = min(lh, key=lambda x: x[2])[2] % 12 if lh else None
        best, best_score = (0, ""), -99
        for root in range(12):
            for suf, tmpl in CHORD_TEMPLATES:
                shifted = {(root + x) % 12 for x in tmpl}
                score = len(pcs & shifted) * 3 - len(shifted - pcs) * 2 + (2 if root == bass_pc else 0)
                if score > best_score:
                    best_score, best = score, (root, suf)
        lbl = PC_NAMES[best[0]] + best[1]
        if bass_pc is not None and bass_pc != best[0]:
            lbl += "/" + PC_NAMES[bass_pc]
        chords.append({"beat": bar * 4, "label": lbl})

    return bpm, bars, notes, chords, pedals


def transcribe_audio_to_midi(audio_path: str, workdir: str) -> str:
    # 1. Optional Demucs stem separation to strip drums
    source_for_bp = audio_path
    try:
        subprocess.run(
            ["demucs", "--two-stems=drums", "-o", workdir, audio_path],
            check=True,
        )
        for root, _, files in os.walk(workdir):
            if "no_drums.wav" in files:
                source_for_bp = os.path.join(root, "no_drums.wav")
                break
    except FileNotFoundError:
        print("demucs not found; transcribing original mix directly", file=sys.stderr)

    # 2. Polyphonic transcription via Spotify basic-pitch
    from basic_pitch.inference import predict_and_save
    from basic_pitch import ICASSP_2022_MODEL_PATH

    predict_and_save(
        [source_for_bp],
        workdir,
        save_midi=True,
        sonify_midi=False,
        save_model_outputs=False,
        save_notes=False,
        model_or_model_path=ICASSP_2022_MODEL_PATH,
    )
    for f in os.listdir(workdir):
        if f.endswith(".mid"):
            return os.path.join(workdir, f)
    sys.exit("basic-pitch did not produce a MIDI file")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("input", help="Input .mp3, .wav, or .mid file")
    ap.add_argument("--slug", default="")
    ap.add_argument("--title", default="")
    ap.add_argument("--artist", default="Transcribed Cover")
    ap.add_argument("--folder", default="Pop Covers")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    base = os.path.splitext(os.path.basename(args.input))[0]
    slug = args.slug or slugify(base)
    title = args.title or base.replace("-", " ").replace("_", " ").title()

    with tempfile.TemporaryDirectory() as tmp:
        if args.input.lower().endswith((".mid", ".midi")):
            midi_path = args.input
            source = "MIDI"
        else:
            midi_path = transcribe_audio_to_midi(args.input, tmp)
            source = "MCP · transcribed"

        bpm, bars, notes, chords, pedals = load_midi_notes(midi_path)

    payload = {
        "slug": slug,
        "title": title,
        "artist": args.artist,
        "folder": args.folder,
        "instrument": "piano",
        "source": source,
        "keySig": chords[0]["label"] if chords else "",
        "bpm": round(bpm, 1),
        "bars": bars,
        "chords": chords,
        "pedals": pedals,
        "notes": notes,
    }
    with open(args.out, "w") as f:
        json.dump(payload, f, separators=(",", ":"))
    print(f"Wrote {args.out}: {len(notes)} notes, {bars} bars, {bpm:.1f} BPM")


if __name__ == "__main__":
    main()
