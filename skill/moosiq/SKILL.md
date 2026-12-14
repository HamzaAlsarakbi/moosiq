---
name: moosiq
description: Transcribe an MP3 or MIDI file into a faithful two-hand moosiq piano score (with dynamics, chords, tempo map, and sustain pedal markings), preview it, and publish it to moosiq.hamzaalsarakbi.com via the moosiq MCP server.
---

# moosiq transcription and publishing skill

Use this skill when the user provides an MP3, WAV, or MIDI file and wants a faithful two-hand piano transcription uploaded to their moosiq library (`https://moosiq.hamzaalsarakbi.com`).

## Workflow

1. **Authenticate once** (if `moosiq` is not yet paired):
   ```bash
   moosiq login --url https://moosiq.hamzaalsarakbi.com
   ```
   Guide the user to open the approval URL and confirm the 8-character device code.

2. **Transcribe the audio or MIDI file locally:**
   ```bash
   python3 scripts/transcribe.py <input.mp3|input.mid> \
     --slug <url-slug> \
     --title "<Song Title>" \
     --artist "<Artist>" \
     --folder "<Pop Covers|Film & Anime|Classical>" \
     --out /tmp/<slug>.json
   ```
   - For `.mp3` / `.wav`, `scripts/transcribe.py` runs `demucs` (drops drums, mixes harmonic stems) and `basic-pitch` (polyphonic transcription), estimates tempo and phrase rubato, splits left/right hands around Middle C with voice continuity, infers bar chords, and generates harmony-aware sustain pedal intervals.
   - For `.mid`, it skips stem separation and converts directly into the moosiq score JSON format, preserving original velocities and damper pedal CC64 events.

3. **Preview before uploading:**
   Report note count, bar count, tempo, key, and pitch range to the user. Once they confirm, publish with the `moosiq` MCP tool:
   - `upload_song(file_path="/tmp/<slug>.json", overwrite=false)`
   - Or CLI: `moosiq upload /tmp/<slug>.json`
