---
name: moosiq
description: Transcribe an MP3, WAV, or MIDI file or touch up an existing score JSON into a playable two-hand moosiq piano score with verified playability, key spellings, tempo map, chords, pedals, dynamics, and FluidSynth audio verification before publishing.
---

# Moosiq transcription and publishing skill

Use this skill to transcribe an MP3, WAV, or MIDI file, or to repair an existing moosiq score JSON, into a playable two-hand piano score and upload it to `https://moosiq.hamzaalsarakbi.com`.

## 1. Authenticate once

If `moosiq` is not paired yet, run:

```bash
moosiq login --url https://moosiq.hamzaalsarakbi.com
```

Open the approval URL and confirm the 8-character device code.

## 2. Prepare input

- **Local audio or MIDI:** pass `.mp3`, `.wav`, `.mid`, or `.midi` directly.
- **YouTube or web reference:** fetch audio outside the repo in a temp directory (`yt-dlp -x --audio-format wav -o /tmp/ref.%(ext)s <url>` and `ffmpeg` if trimming or normalizing). Never commit downloaded media or temp files.
- **Existing score JSON:** pass `.json` directly (or `--touchup`) to clean overlaps, split chords, spellings, pedal clashes, and missing metadata while preserving every musical chord and voice without simplifying the arrangement.

## 3. Transcribe or touch up

Touch-up mode on `.json` uses Python 3 stdlib only. For `.mp3`, `.wav`, or `.mid`, install audio dependencies in an isolated temp venv outside the repo:

```bash
uv venv /tmp/moosiq-venv
uv pip install --python /tmp/moosiq-venv/bin/python pretty_midi basic-pitch demucs librosa numpy
# Optional piano-specific alternative for solo piano audio:
# uv pip install --python /tmp/moosiq-venv/bin/python piano_transcription_inference torch
```

Run `scripts/transcribe.py`:

```bash
python3 scripts/transcribe.py <input.mp3|input.wav|input.mid|score.json> \
  --slug <url-slug> \
  --title "<Song Title>" \
  --artist "<Artist>" \
  --folder "<Pop Covers|Film & Anime|Classical>" \
  --time-sig 4/4 \
  --key <vfKey> \
  --grid auto \
  --out /tmp/<slug>.json
```

Key flags:
- `--time-sig`: meter `N/D` (`N=1..12`, `D=2|4|8`, default `4/4`). Aligns chords and `maxBeat` to `bars * (N * 4 / D)`.
- `--key`: optional VexFlow key override from the 18 supported keys (`C, Am, G, Em, D, Bm, A, F#m, E, C#m, F, Dm, Bb, Gm, Eb, Cm, Ab, Fm`). Auto-inferred when omitted.
- `--grid`: quantization subdivision per beat (`auto`, `2`, `3`, `4`, `6`; default `auto`).
- `--touchup`: explicit cleanup mode on an existing score JSON (auto-detected on `.json`).
- `--allow-polyphonic-hold`: allow overlapping same-hand holds while capping active stretch at `<= 12` semitones. Default releases each hand cleanly before its next onset so the sustain pedal carries resonance.
- `--skip-verify`: skip the automatic verification pass (not recommended).

## 4. Mandatory quality and audio verification gate

Run `scripts/verify.py` before previewing or uploading:

```bash
python3 scripts/verify.py /tmp/<slug>.json \
  --ref-audio /tmp/ref.wav \
  --ref-duration <seconds> \
  --render-out /tmp/<slug>.wav
```

Pass criteria required for every score:
- Store schema parity (`slug`, `title`, `instrument`, `timeSig`, `bpm`, `bars`, `notes`).
- `0` same-pitch overlaps across both hands (`prev_end <= next_start - 0.04`).
- `0` same-hand overlaps (or `0` active hand stretches `> 12` semitones with `--allow-polyphonic-hold`).
- `0` simultaneous hand spans `> 12` semitones and `0` same-onset hand crossings (`max LH < min RH`).
- `0` micro-staggered split chords (`< 0.08` beat inter-onset interval).
- `100%` explicit pitch spellings (`^[A-G](#{1,2}|b{1,2})?[0-8]$`) matching the exact MIDI pitch and key accidental convention.
- Calibrated cosine-eased `tempoMap` with strictly increasing beats in `[0, maxBeat]` and BPM in `[24, 300]`, matching reference duration within 10s.
- Bar-aligned `chords`, sorted non-overlapping `pedals` with `0` chord-change clashes (`>= 0.08` beat clearance), and sorted `dynamics` with non-empty `mark` and `touch`.
- Expressive velocity span `>= 30` with RH average velocity strictly above LH average velocity.
- FluidSynth audio render (`--render-out` / `--ref-audio`, auto-discovering `/usr/share/minuet/soundfonts/GeneralUser-v1.47.sf2` or `/usr/share/sounds/sf2/*.sf2`) with chromagram (`chroma_cqt`) and 84-bin CQT cosine similarity checked against the reference audio.

## 5. Local preview gate and publish

Before uploading, either preview the score in a local `moosiq-server` instance (`MOOSIQ_DEMO_MODE=true`) or report the full `scripts/verify.py` metrics table (including audio similarity when reference audio exists) and wait for owner confirmation.

Once confirmed, publish via MCP or CLI:
- MCP: `upload_song(file_path="/tmp/<slug>.json", overwrite=false)`
- CLI: `moosiq upload /tmp/<slug>.json`
