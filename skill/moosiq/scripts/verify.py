#!/usr/bin/env python3
"""Verify structural, playability, musicality, and optional audio quality of a moosiq score JSON."""

import argparse
import glob
import json
import math
import os
import re
import shutil
import subprocess
import sys
import tempfile


# Exact parity with web/src/lib/music.ts KEY_ACCIDENTALS (18 VexFlow keys).
KEY_ACCIDENTALS = {
    "C": {},
    "Am": {},
    "G": {"f": "#"},
    "Em": {"f": "#"},
    "D": {"f": "#", "c": "#"},
    "Bm": {"f": "#", "c": "#"},
    "A": {"f": "#", "c": "#", "g": "#"},
    "F#m": {"f": "#", "c": "#", "g": "#"},
    "E": {"f": "#", "c": "#", "g": "#", "d": "#"},
    "C#m": {"f": "#", "c": "#", "g": "#", "d": "#"},
    "F": {"b": "b"},
    "Dm": {"b": "b"},
    "Bb": {"b": "b", "e": "b"},
    "Gm": {"b": "b", "e": "b"},
    "Eb": {"b": "b", "e": "b", "a": "b"},
    "Cm": {"b": "b", "e": "b", "a": "b"},
    "Ab": {"b": "b", "e": "b", "a": "b", "d": "b"},
    "Fm": {"b": "b", "e": "b", "a": "b", "d": "b"},
}

VF_KEY_TO_HUMAN = {
    "C": "C major",
    "Am": "A minor",
    "G": "G major",
    "Em": "E minor",
    "D": "D major",
    "Bm": "B minor",
    "A": "A major",
    "F#m": "F# minor",
    "E": "E major",
    "C#m": "C# minor",
    "F": "F major",
    "Dm": "D minor",
    "Bb": "Bb major",
    "Gm": "G minor",
    "Eb": "Eb major",
    "Cm": "C minor",
    "Ab": "Ab major",
    "Fm": "F minor",
}

FLAT_KEYS = {k for k, acc in KEY_ACCIDENTALS.items() if "b" in acc.values()}
SHARP_NOTE_NAMES = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"]
FLAT_NOTE_NAMES = ["C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"]

SLUG_RE = re.compile(r"^[a-z0-9-]+$")
TIME_SIG_RE = re.compile(r"^([1-9]|1[0-2])/(2|4|8)$")
SPELLING_RE = re.compile(r"^([A-G])(#{1,2}|b{1,2})?([0-8])$")

_LETTER_PC = {"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}
_ACC_OFFSET = {"": 0, "#": 1, "##": 2, "b": -1, "bb": -2}


def _is_int(v) -> bool:
    return isinstance(v, int) and not isinstance(v, bool)


def _is_num(v) -> bool:
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v)


def parse_time_sig(time_sig: str | None) -> tuple[int, int, float]:
    """Parse Moosiq time signature into (num_beats, beat_value, beats_per_bar)."""
    if not time_sig or not str(time_sig).strip():
        return 4, 4, 4.0
    m = TIME_SIG_RE.match(str(time_sig).strip())
    if not m:
        raise ValueError(f"invalid timeSig {time_sig!r}: must match ^([1-9]|1[0-2])/(2|4|8)$")
    num_beats = int(m.group(1))
    beat_value = int(m.group(2))
    return num_beats, beat_value, num_beats * (4.0 / beat_value)


def spelling_to_midi(spelling: str) -> int | None:
    """Resolve an explicit pitch spelling like Bb4 or F#3 to its integer MIDI pitch."""
    if not isinstance(spelling, str):
        return None
    m = SPELLING_RE.match(spelling)
    if not m:
        return None
    letter, acc, oct_str = m.group(1), m.group(2) or "", m.group(3)
    return (int(oct_str) + 1) * 12 + _LETTER_PC[letter] + _ACC_OFFSET[acc]


def midi_to_spelling(midi: int, vf_key: str = "C") -> str:
    """Format an integer MIDI pitch using sharp or flat spellings matching vf_key."""
    names = FLAT_NOTE_NAMES if vf_key in FLAT_KEYS else SHARP_NOTE_NAMES
    octave = midi // 12 - 1
    return f"{names[midi % 12]}{octave}"


def _cosine_bpm(u: float, t0: float, t1: float) -> float:
    return t0 + (t1 - t0) * (1.0 - math.cos(u * math.pi)) / 2.0


def bpm_at_beat(tempo_map: list, beat: float, fallback_bpm: float = 120.0) -> float:
    """Evaluate Moosiq cosine-eased tempoMap BPM at beat."""
    if not tempo_map:
        return float(fallback_bpm)
    if beat <= tempo_map[0][0]:
        return float(tempo_map[0][1])
    if beat >= tempo_map[-1][0]:
        return float(tempo_map[-1][1])
    for i in range(len(tempo_map) - 1):
        b0, t0 = float(tempo_map[i][0]), float(tempo_map[i][1])
        b1, t1 = float(tempo_map[i + 1][0]), float(tempo_map[i + 1][1])
        if b0 <= beat <= b1:
            if b1 <= b0:
                return t1
            u = (beat - b0) / (b1 - b0)
            return _cosine_bpm(u, t0, t1)
    return float(tempo_map[-1][1])


def integrate_segment_seconds(b0: float, b1: float, t0: float, t1: float, steps: int = 32) -> float:
    """Integrate seconds across [b0, b1] under cosine-eased BPM using composite Simpson's rule."""
    db = b1 - b0
    if db <= 0:
        return 0.0
    if abs(t1 - t0) < 1e-9:
        return db * 60.0 / t0
    n = max(2, steps + (steps % 2))
    h = 1.0 / n
    total = 60.0 / t0 + 60.0 / t1
    for i in range(1, n):
        u = i * h
        bpm = _cosine_bpm(u, t0, t1)
        total += (4.0 if i % 2 == 1 else 2.0) * (60.0 / bpm)
    return db * (h / 3.0) * total


def beat_to_seconds(tempo_map: list, target_beat: float, fallback_bpm: float = 120.0) -> float:
    """Convert beat offset to seconds by integrating the cosine-eased tempoMap from beat 0."""
    if target_beat <= 0:
        return 0.0
    if not tempo_map:
        return target_beat * 60.0 / float(fallback_bpm)

    sec = 0.0
    first_b, first_t = float(tempo_map[0][0]), float(tempo_map[0][1])
    if first_b > 0.0:
        seg_end = min(target_beat, first_b)
        sec += seg_end * 60.0 / first_t
        if target_beat <= first_b:
            return sec

    for i in range(len(tempo_map) - 1):
        b0, t0 = float(tempo_map[i][0]), float(tempo_map[i][1])
        b1, t1 = float(tempo_map[i + 1][0]), float(tempo_map[i + 1][1])
        if target_beat <= b0:
            return sec
        if b1 <= b0:
            continue
        if target_beat >= b1:
            sec += integrate_segment_seconds(b0, b1, t0, t1)
        else:
            # Partial segment: integrate directly over [b0, target_beat] with true segment u.
            db = target_beat - b0
            span = b1 - b0
            n = 32
            h = db / n
            acc = 60.0 / _cosine_bpm(0.0, t0, t1) + 60.0 / _cosine_bpm(db / span, t0, t1)
            for k in range(1, n):
                u = (k * h) / span
                acc += (4.0 if k % 2 == 1 else 2.0) * (60.0 / _cosine_bpm(u, t0, t1))
            sec += (h / 3.0) * acc
            return sec

    last_b, last_t = float(tempo_map[-1][0]), float(tempo_map[-1][1])
    if target_beat > last_b:
        sec += (target_beat - last_b) * 60.0 / last_t
    return sec


def integrate_duration_seconds(tempo_map: list, max_beat: float, fallback_bpm: float = 120.0) -> float:
    return beat_to_seconds(tempo_map, max_beat, fallback_bpm)


def verify_score(
    data: dict,
    *,
    allow_polyphonic_hold: bool = False,
    ref_duration: float | None = None,
    strict: bool = False,
) -> dict:
    """Run all stdlib structural, playability, and musicality checks on a moosiq score dict."""
    errors: list[str] = []
    warnings: list[str] = []
    checks: list[tuple[str, str, str]] = []

    def add_check(name: str, ok: bool, detail: str, warn_only: bool = False):
        if ok:
            checks.append((name, "PASS", detail))
        elif warn_only and not strict:
            warnings.append(f"{name}: {detail}")
            checks.append((name, "WARN", detail))
        else:
            errors.append(f"{name}: {detail}")
            checks.append((name, "FAIL", detail))

    if not isinstance(data, dict):
        add_check("json", False, "root JSON value must be an object")
        return {"ok": False, "errors": errors, "warnings": warnings, "metrics": {}, "checks": checks}

    # 1. Store ValidateSong parity
    slug = data.get("slug")
    slug_ok = isinstance(slug, str) and bool(SLUG_RE.match(slug))
    add_check("slug", slug_ok, f"{slug!r}" if slug_ok else f"invalid slug {slug!r} (must match ^[a-z0-9-]+$)")

    title = data.get("title")
    title_ok = isinstance(title, str) and 1 <= len(title.strip()) <= 140
    add_check("title", title_ok, f"{title!r}" if title_ok else "title must be 1..140 non-whitespace chars")

    instrument = (data.get("instrument") or "piano").strip().lower() if isinstance(data.get("instrument") or "piano", str) else ""
    inst_ok = instrument in ("piano", "oud")
    add_check("instrument", inst_ok, instrument if inst_ok else f"unsupported instrument {data.get('instrument')!r}")

    raw_ts = data.get("timeSig", "4/4")
    bpb = 4.0
    ts_ok = True
    try:
        _, _, bpb = parse_time_sig(raw_ts)
    except ValueError as exc:
        ts_ok = False
        add_check("timeSig", False, str(exc))
    if ts_ok:
        add_check("timeSig", True, f"{raw_ts or '4/4'} ({bpb:g} beats/bar)")

    bpm = data.get("bpm")
    bpm_ok = _is_num(bpm) and 20 <= bpm <= 300
    add_check("bpm", bpm_ok, f"{bpm}" if bpm_ok else f"bpm {bpm!r} outside 20..300")

    bars = data.get("bars")
    bars_ok = _is_int(bars) and 1 <= bars <= 2000
    add_check("bars", bars_ok, f"{bars}" if bars_ok else f"bars {bars!r} outside 1..2000")

    notes = data.get("notes")
    notes_count_ok = isinstance(notes, list) and 1 <= len(notes) <= 50000
    add_check("notes_count", notes_count_ok, f"{len(notes) if isinstance(notes, list) else 0} notes")

    # Optional timeSigMap and keySigMap validation & per-bar layout
    time_sig_map = data.get("timeSigMap")
    ts_map_issues = []
    ts_by_bar: dict[int, float] = {}
    if time_sig_map is not None:
        if not isinstance(time_sig_map, list) or len(time_sig_map) == 0:
            ts_map_issues.append("timeSigMap must be a non-empty list when provided")
        else:
            prev_bar = 0
            for idx, entry in enumerate(time_sig_map):
                if not isinstance(entry, dict) or not _is_int(entry.get("bar")) or not isinstance(entry.get("timeSig"), str):
                    ts_map_issues.append(f"timeSigMap[{idx}] invalid entry")
                    continue
                ebar = entry["bar"]
                if bars_ok and not (1 <= ebar <= bars):
                    ts_map_issues.append(f"timeSigMap[{idx}].bar {ebar} outside 1..{bars}")
                if ebar <= prev_bar:
                    ts_map_issues.append(f"timeSigMap[{idx}].bar {ebar} not > previous {prev_bar}")
                try:
                    _, _, ebpb = parse_time_sig(entry["timeSig"])
                    ts_by_bar[ebar] = ebpb
                except ValueError as exc:
                    ts_map_issues.append(f"timeSigMap[{idx}]: {exc}")
                prev_bar = ebar
        add_check(
            "timeSigMap",
            len(ts_map_issues) == 0,
            f"{len(time_sig_map) if isinstance(time_sig_map, list) else 0} entries"
            if not ts_map_issues
            else f"{len(ts_map_issues)} issue(s) (e.g. {ts_map_issues[0]})",
        )

    key_sig_map = data.get("keySigMap")
    ks_map_issues = []
    ks_by_bar: dict[int, str] = {}
    if key_sig_map is not None:
        if not isinstance(key_sig_map, list) or len(key_sig_map) == 0:
            ks_map_issues.append("keySigMap must be a non-empty list when provided")
        else:
            prev_bar = 0
            for idx, entry in enumerate(key_sig_map):
                if not isinstance(entry, dict) or not _is_int(entry.get("bar")) or not isinstance(entry.get("vfKey"), str):
                    ks_map_issues.append(f"keySigMap[{idx}] invalid entry")
                    continue
                ebar = entry["bar"]
                evf = entry["vfKey"].strip()
                if bars_ok and not (1 <= ebar <= bars):
                    ks_map_issues.append(f"keySigMap[{idx}].bar {ebar} outside 1..{bars}")
                if ebar <= prev_bar:
                    ks_map_issues.append(f"keySigMap[{idx}].bar {ebar} not > previous {prev_bar}")
                if evf not in KEY_ACCIDENTALS:
                    ks_map_issues.append(f"keySigMap[{idx}].vfKey {evf!r} unsupported")
                else:
                    ks_by_bar[ebar] = evf
                prev_bar = ebar
        add_check(
            "keySigMap",
            len(ks_map_issues) == 0,
            f"{len(key_sig_map) if isinstance(key_sig_map, list) else 0} entries"
            if not ks_map_issues
            else f"{len(ks_map_issues)} issue(s) (e.g. {ks_map_issues[0]})",
        )

    bar_starts: list[float] = []
    if bars_ok:
        cur_bpb = ts_by_bar.get(1, bpb)
        cursor = 0.0
        for bar_num in range(1, bars + 1):
            if bar_num > 1 and bar_num in ts_by_bar:
                cur_bpb = ts_by_bar[bar_num]
            bar_starts.append(cursor)
            cursor += cur_bpb
        max_beat = cursor
    else:
        max_beat = 0.0

    # 2. Key & pitch spellings
    vf_key = data.get("vfKey")
    vf_ok = isinstance(vf_key, str) and vf_key in KEY_ACCIDENTALS
    add_check("vfKey", vf_ok, f"{vf_key} ({data.get('keySig', '')})" if vf_ok else f"unsupported vfKey {vf_key!r}")

    bad_note_struct = []
    bad_spellings = []
    valid_notes = []
    lh_count = 0
    rh_count = 0
    if isinstance(notes, list):
        for idx, n in enumerate(notes):
            if not isinstance(n, (list, tuple)) or len(n) != 6:
                bad_note_struct.append(f"note[{idx}] must have 6 fields")
                continue
            start, dur, midi, hand, vel, sp = n
            if not (_is_num(start) and _is_num(dur) and _is_int(midi) and _is_int(hand) and _is_int(vel)):
                bad_note_struct.append(f"note[{idx}] invalid field types")
                continue
            if not (0.0 <= start < max_beat + 1e-9) or start >= max_beat:
                bad_note_struct.append(f"note[{idx}] start={start} outside [0, {max_beat})")
                continue
            if dur <= 0 or start + dur > max_beat + 1e-6:
                bad_note_struct.append(f"note[{idx}] dur={dur} (end={start+dur:.4f}) exceeds maxBeat={max_beat}")
                continue
            if not (21 <= midi <= 108):
                bad_note_struct.append(f"note[{idx}] midi={midi} outside 21..108")
                continue
            if hand not in (0, 1):
                bad_note_struct.append(f"note[{idx}] hand={hand} not in {{0,1}}")
                continue
            if not (1 <= vel <= 127):
                bad_note_struct.append(f"note[{idx}] vel={vel} outside 1..127")
                continue
            if hand == 0:
                lh_count += 1
            else:
                rh_count += 1
            valid_notes.append((float(start), float(dur), midi, hand, vel, sp))

            resolved = spelling_to_midi(sp) if isinstance(sp, str) else None
            if resolved != midi:
                bad_spellings.append(f"note[{idx}] midi={midi} spelling={sp!r} (resolved={resolved})")

    add_check(
        "note_fields",
        len(bad_note_struct) == 0,
        "all notes valid" if not bad_note_struct else f"{len(bad_note_struct)} invalid (e.g. {bad_note_struct[0]})",
    )
    add_check(
        "pitch_spellings",
        len(bad_spellings) == 0,
        f"100% ({len(valid_notes)}/{len(valid_notes)})" if not bad_spellings else f"{len(bad_spellings)} bad (e.g. {bad_spellings[0]})",
    )
    if instrument == "piano":
        add_check(
            "both_hands",
            lh_count > 0 and rh_count > 0,
            f"LH={lh_count}, RH={rh_count}",
        )

    # 3. Playability checks
    # 3a. Same-pitch overlaps (same hand and cross hand)
    same_pitch_overlaps = []
    by_pitch: dict[int, list[tuple]] = {}
    for n in valid_notes:
        by_pitch.setdefault(n[2], []).append(n)
    for pitch, grp in by_pitch.items():
        grp.sort(key=lambda x: x[0])
        for i in range(len(grp) - 1):
            if grp[i][0] + grp[i][1] > grp[i + 1][0] + 1e-6:
                same_pitch_overlaps.append(
                    f"midi {pitch} at {grp[i][0]}..{grp[i][0]+grp[i][1]:.3f} overlaps {grp[i+1][0]}"
                )
    add_check(
        "same_pitch_overlaps",
        len(same_pitch_overlaps) == 0,
        "0" if not same_pitch_overlaps else f"{len(same_pitch_overlaps)} (e.g. {same_pitch_overlaps[0]})",
    )

    # 3b. Same-hand overlaps (default) or active stretches > 12st (--allow-polyphonic-hold)
    same_hand_issues = []
    for h in (0, 1):
        h_name = "LH" if h == 0 else "RH"
        hn = [n for n in valid_notes if n[3] == h]
        by_t: dict[float, list[tuple]] = {}
        for n in hn:
            by_t.setdefault(round(n[0], 4), []).append(n)
        ts = sorted(by_t)
        if not allow_polyphonic_hold:
            for i in range(len(ts) - 1):
                t_cur, t_nxt = ts[i], ts[i + 1]
                for n in by_t[t_cur]:
                    if n[0] + n[1] > t_nxt + 1e-6:
                        same_hand_issues.append(
                            f"{h_name} beat {t_cur} midi {n[2]} ends {n[0]+n[1]:.3f} > next onset {t_nxt}"
                        )
                        break
        else:
            for t in ts:
                active = [n[2] for n in hn if n[0] <= t + 1e-6 and n[0] + n[1] > t + 1e-6]
                if active and max(active) - min(active) > 12:
                    same_hand_issues.append(
                        f"{h_name} beat {t} active span {max(active)-min(active)}st ({min(active)}..{max(active)})"
                    )
    check_name_sh = "active_hand_stretches" if allow_polyphonic_hold else "same_hand_overlaps"
    add_check(
        check_name_sh,
        len(same_hand_issues) == 0,
        "0" if not same_hand_issues else f"{len(same_hand_issues)} (e.g. {same_hand_issues[0]})",
    )

    # 3c. Simultaneous hand spans > 12st & 3d. Same-onset hand crossings
    wide_spans = []
    crossings = []
    all_by_t: dict[float, list[tuple]] = {}
    for n in valid_notes:
        all_by_t.setdefault(round(n[0], 4), []).append(n)
    for t, grp in sorted(all_by_t.items()):
        lh_p = [n[2] for n in grp if n[3] == 0]
        rh_p = [n[2] for n in grp if n[3] == 1]
        if lh_p and max(lh_p) - min(lh_p) > 12:
            wide_spans.append(f"LH beat {t} span {max(lh_p)-min(lh_p)}st ({min(lh_p)}..{max(lh_p)})")
        if rh_p and max(rh_p) - min(rh_p) > 12:
            wide_spans.append(f"RH beat {t} span {max(rh_p)-min(rh_p)}st ({min(rh_p)}..{max(rh_p)})")
        if lh_p and rh_p and max(lh_p) >= min(rh_p):
            crossings.append(f"beat {t} LH max {max(lh_p)} >= RH min {min(rh_p)}")

    add_check(
        "simultaneous_spans",
        len(wide_spans) == 0,
        "0 > 12st" if not wide_spans else f"{len(wide_spans)} > 12st (e.g. {wide_spans[0]})",
    )
    add_check(
        "hand_crossings",
        len(crossings) == 0,
        "0" if not crossings else f"{len(crossings)} (e.g. {crossings[0]})",
    )

    # 3e. Micro-staggered split chords (< 0.08 beat IOI)
    micro_staggers = []
    all_onsets = sorted(all_by_t.keys())
    for i in range(len(all_onsets) - 1):
        dt = all_onsets[i + 1] - all_onsets[i]
        if 1e-6 < dt < 0.08 - 1e-6:
            micro_staggers.append(f"{all_onsets[i]} -> {all_onsets[i+1]} (dt={dt:.4f}b)")
    add_check(
        "micro_staggered_chords",
        len(micro_staggers) == 0,
        "0" if not micro_staggers else f"{len(micro_staggers)} < 0.08b (e.g. {micro_staggers[0]})",
    )

    # 4. Musicality & engraving
    # 4a. tempoMap
    tempo_map = data.get("tempoMap")
    tm_issues = []
    if not isinstance(tempo_map, list) or len(tempo_map) == 0:
        tm_issues.append("tempoMap missing or empty")
    else:
        prev_b = None
        for idx, pt in enumerate(tempo_map):
            if not isinstance(pt, (list, tuple)) or len(pt) != 2 or not (_is_num(pt[0]) and _is_num(pt[1])):
                tm_issues.append(f"tempoMap[{idx}] invalid pair {pt!r}")
                continue
            tb, tbpm = float(pt[0]), float(pt[1])
            if tb < -1e-6 or tb > max_beat + 1e-6:
                tm_issues.append(f"tempoMap[{idx}] beat {tb} outside [0, {max_beat}]")
            if tbpm < 24.0 or tbpm > 300.0:
                tm_issues.append(f"tempoMap[{idx}] bpm {tbpm} outside [24, 300]")
            if prev_b is not None and tb <= prev_b:
                tm_issues.append(f"tempoMap[{idx}] beat {tb} not > previous {prev_b}")
            prev_b = tb
    add_check(
        "tempoMap",
        len(tm_issues) == 0,
        f"{len(tempo_map)} waypoints" if not tm_issues else f"{len(tm_issues)} issue(s) (e.g. {tm_issues[0]})",
    )

    duration_sec = integrate_duration_seconds(
        tempo_map if isinstance(tempo_map, list) and not tm_issues else [],
        max_beat,
        float(bpm) if bpm_ok else 120.0,
    )
    if ref_duration is not None:
        diff = abs(duration_sec - ref_duration)
        add_check(
            "duration_match",
            diff <= 10.0,
            f"score={duration_sec:.2f}s vs ref={ref_duration:.2f}s (delta={diff:.2f}s)",
        )

    # 4b. chords
    chords = data.get("chords")
    chord_issues = []
    valid_chords = []
    if not isinstance(chords, list) or len(chords) == 0:
        chord_issues.append("chords missing or empty")
    else:
        prev_cb = None
        for idx, c in enumerate(chords):
            if not isinstance(c, dict) or not _is_num(c.get("beat")) or not isinstance(c.get("label"), str) or not c["label"].strip():
                chord_issues.append(f"chords[{idx}] invalid entry")
                continue
            cb = float(c["beat"])
            if cb < -1e-6 or cb >= max_beat + 1e-6:
                chord_issues.append(f"chords[{idx}] beat {cb} outside [0, {max_beat})")
            if prev_cb is not None and cb <= prev_cb:
                chord_issues.append(f"chords[{idx}] beat {cb} not > previous {prev_cb}")
            if bar_starts:
                aligned = any(abs(cb - bs) <= 1e-4 for bs in bar_starts)
                if not aligned:
                    chord_issues.append(f"chords[{idx}] beat {cb} not aligned to any bar downbeat")
            else:
                nearest_bar = round(cb / bpb) * bpb
                if abs(cb - nearest_bar) > 1e-4:
                    chord_issues.append(f"chords[{idx}] beat {cb} not aligned to bar downbeat (bpb={bpb:g})")
            prev_cb = cb
            valid_chords.append((cb, c["label"].strip()))
    add_check(
        "chords",
        len(chord_issues) == 0,
        f"{len(valid_chords)} bar-aligned chords" if not chord_issues else f"{len(chord_issues)} issue(s) (e.g. {chord_issues[0]})",
    )

    # 4c. pedals
    pedals = data.get("pedals")
    pedal_issues = []
    pedal_clashes = []
    short_pedals = []
    if not isinstance(pedals, list):
        pedal_issues.append("pedals must be a list")
    else:
        prev_end = None
        change_beats = [
            valid_chords[i][0]
            for i in range(1, len(valid_chords))
            if valid_chords[i][1] != valid_chords[i - 1][1]
        ]
        for idx, p in enumerate(pedals):
            if not isinstance(p, dict) or not (_is_num(p.get("start")) and _is_num(p.get("end"))):
                pedal_issues.append(f"pedals[{idx}] invalid start/end")
                continue
            ps, pe = float(p["start"]), float(p["end"])
            if ps < -1e-6 or pe > max_beat + 1e-6 or pe <= ps:
                pedal_issues.append(f"pedals[{idx}] [{ps}, {pe}] out of range [0, {max_beat}]")
            if prev_end is not None and ps < prev_end - 1e-6:
                pedal_issues.append(f"pedals[{idx}] start {ps} overlaps previous end {prev_end}")
            if pe - ps < 0.35 - 1e-6:
                short_pedals.append(f"pedals[{idx}] dur={pe-ps:.3f}b < 0.35b")
            for cb in change_beats:
                if ps < cb - 1e-6 and pe > cb + 1e-6:
                    pedal_clashes.append(f"pedals[{idx}] [{ps}, {pe}] crosses chord change at beat {cb}")
            prev_end = pe
    add_check(
        "pedals",
        len(pedal_issues) == 0,
        f"{len(pedals) if isinstance(pedals, list) else 0} intervals" if not pedal_issues else f"{len(pedal_issues)} issue(s) (e.g. {pedal_issues[0]})",
    )
    add_check(
        "pedal_clashes",
        len(pedal_clashes) == 0,
        "0" if not pedal_clashes else f"{len(pedal_clashes)} (e.g. {pedal_clashes[0]})",
    )
    if short_pedals:
        add_check(
            "pedal_min_duration",
            False,
            f"{len(short_pedals)} segment(s) < 0.35b (e.g. {short_pedals[0]})",
            warn_only=True,
        )

    # 4d. dynamics
    dynamics = data.get("dynamics")
    dyn_issues = []
    if not isinstance(dynamics, list) or len(dynamics) == 0:
        dyn_issues.append("dynamics missing or empty")
    else:
        prev_db = None
        for idx, d in enumerate(dynamics):
            if not isinstance(d, dict) or not _is_num(d.get("beat")):
                dyn_issues.append(f"dynamics[{idx}] invalid beat")
                continue
            db = float(d["beat"])
            mark = d.get("mark")
            touch = d.get("touch")
            if db < -1e-6 or db >= max_beat:
                dyn_issues.append(f"dynamics[{idx}] beat {db} outside [0, {max_beat})")
            if prev_db is not None and db <= prev_db:
                dyn_issues.append(f"dynamics[{idx}] beat {db} not > previous {prev_db}")
            if not isinstance(mark, str) or not mark.strip():
                dyn_issues.append(f"dynamics[{idx}] empty mark")
            if not isinstance(touch, str) or not touch.strip():
                dyn_issues.append(f"dynamics[{idx}] empty touch")
            prev_db = db
    add_check(
        "dynamics",
        len(dyn_issues) == 0,
        f"{len(dynamics) if isinstance(dynamics, list) else 0} cues" if not dyn_issues else f"{len(dyn_issues)} issue(s) (e.g. {dyn_issues[0]})",
    )

    # 4e. Velocity range and RH > LH balance
    vels = [n[4] for n in valid_notes]
    vel_min = min(vels) if vels else 0
    vel_max = max(vels) if vels else 0
    vel_span = vel_max - vel_min
    lh_vels = [n[4] for n in valid_notes if n[3] == 0]
    rh_vels = [n[4] for n in valid_notes if n[3] == 1]
    lh_avg = (sum(lh_vels) / len(lh_vels)) if lh_vels else 0.0
    rh_avg = (sum(rh_vels) / len(rh_vels)) if rh_vels else 0.0

    add_check(
        "velocity_range",
        vel_span >= 30,
        f"span={vel_span} ({vel_min}..{vel_max}, min required 30)",
    )
    if instrument == "piano" and lh_vels and rh_vels:
        add_check(
            "velocity_balance",
            rh_avg > lh_avg,
            f"RH avg {rh_avg:.1f} vs LH avg {lh_avg:.1f}",
        )

    metrics = {
        "notes": len(valid_notes),
        "lh_notes": lh_count,
        "rh_notes": rh_count,
        "bars": bars if bars_ok else 0,
        "max_beat": max_beat,
        "duration_sec": round(duration_sec, 2),
        "vel_min": vel_min,
        "vel_max": vel_max,
        "vel_span": vel_span,
        "lh_vel_avg": round(lh_avg, 1),
        "rh_vel_avg": round(rh_avg, 1),
        "same_pitch_overlaps": len(same_pitch_overlaps),
        "same_hand_issues": len(same_hand_issues),
        "wide_spans": len(wide_spans),
        "hand_crossings": len(crossings),
        "micro_staggers": len(micro_staggers),
        "pedal_clashes": len(pedal_clashes),
    }
    return {
        "ok": len(errors) == 0,
        "errors": errors,
        "warnings": warnings,
        "metrics": metrics,
        "checks": checks,
    }


def find_soundfont(explicit_path: str | None = None) -> str | None:
    if explicit_path:
        return explicit_path if os.path.isfile(explicit_path) else None
    candidates = [
        "/usr/share/minuet/soundfonts/GeneralUser-v1.47.sf2",
        *sorted(glob.glob("/usr/share/sounds/sf2/*.sf2")),
    ]
    for path in candidates:
        if os.path.isfile(path):
            return path
    return None


def render_score_to_wav(data: dict, wav_path: str, soundfont: str | None = None) -> tuple[bool, str]:
    """Render moosiq score JSON to WAV via pretty_midi + FluidSynth using cosine-eased tempoMap and CC64."""
    try:
        import pretty_midi
    except ImportError:
        return False, "pretty_midi not installed (install with: uv pip install pretty_midi)"

    sf = find_soundfont(soundfont)
    if not sf:
        return (
            False,
            "SoundFont not found. Pass --soundfont <path.sf2> or install a GeneralUser/FluidR3 .sf2 under /usr/share/sounds/sf2/",
        )
    if not shutil.which("fluidsynth"):
        return False, "fluidsynth binary not found on PATH (install fluidsynth system package)"

    tempo_map = data.get("tempoMap") or []
    fallback_bpm = float(data.get("bpm") or 120.0)

    pm = pretty_midi.PrettyMIDI(initial_tempo=fallback_bpm)
    piano = pretty_midi.Instrument(program=0, name="Acoustic Grand Piano")
    for n in data.get("notes", []):
        start_s = beat_to_seconds(tempo_map, float(n[0]), fallback_bpm)
        end_s = beat_to_seconds(tempo_map, float(n[0]) + float(n[1]), fallback_bpm)
        if end_s <= start_s:
            end_s = start_s + 0.02
        piano.notes.append(
            pretty_midi.Note(
                velocity=max(1, min(127, int(n[4]))),
                pitch=max(21, min(108, int(n[2]))),
                start=start_s,
                end=end_s,
            )
        )
    for p in data.get("pedals", []):
        s_sec = beat_to_seconds(tempo_map, float(p["start"]), fallback_bpm)
        e_sec = beat_to_seconds(tempo_map, float(p["end"]), fallback_bpm)
        piano.control_changes.append(pretty_midi.ControlChange(number=64, value=127, time=s_sec))
        piano.control_changes.append(pretty_midi.ControlChange(number=64, value=0, time=e_sec))
    pm.instruments.append(piano)

    with tempfile.TemporaryDirectory() as tmp:
        midi_path = os.path.join(tmp, "score.mid")
        pm.write(midi_path)
        proc = subprocess.run(
            ["fluidsynth", "-ni", "-F", wav_path, "-r", "44100", sf, midi_path],
            capture_output=True,
            text=True,
        )
        if proc.returncode != 0:
            return False, f"fluidsynth failed: {proc.stderr.strip() or proc.stdout.strip()}"
    return True, f"rendered {wav_path} with {os.path.basename(sf)}"


def compare_audio_similarity(rendered_wav: str, ref_audio: str) -> tuple[bool, dict | str]:
    """Compute overall chromagram (chroma_cqt) and 84-bin CQT cosine similarity against reference audio."""
    try:
        import librosa
        import numpy as np
    except ImportError:
        return False, "librosa/numpy not installed (install with: uv pip install librosa numpy)"

    y_ren, sr = librosa.load(rendered_wav, sr=22050, mono=True)
    y_ref, _ = librosa.load(ref_audio, sr=22050, mono=True)
    if len(y_ren) == 0 or len(y_ref) == 0:
        return False, "rendered or reference audio is empty"

    def _align_cos(a, b):
        n_frames = min(a.shape[1], b.shape[1])
        if n_frames == 0:
            return 0.0
        if a.shape[1] != b.shape[1]:
            # Resample columns to common frame count so slight length differences align cleanly.
            idx_a = np.linspace(0, a.shape[1] - 1, n_frames)
            idx_b = np.linspace(0, b.shape[1] - 1, n_frames)
            a = np.vstack([np.interp(idx_a, np.arange(a.shape[1]), row) for row in a])
            b = np.vstack([np.interp(idx_b, np.arange(b.shape[1]), row) for row in b])
        va = a.reshape(-1)
        vb = b.reshape(-1)
        denom = float(np.linalg.norm(va) * np.linalg.norm(vb))
        return float(np.dot(va, vb) / denom) if denom > 0 else 0.0

    chroma_ren = librosa.feature.chroma_cqt(y=y_ren, sr=sr)
    chroma_ref = librosa.feature.chroma_cqt(y=y_ref, sr=sr)
    chroma_sim = _align_cos(chroma_ren, chroma_ref)

    cqt_ren = np.abs(librosa.cqt(y=y_ren, sr=sr, n_bins=84, bins_per_octave=12))
    cqt_ref = np.abs(librosa.cqt(y=y_ref, sr=sr, n_bins=84, bins_per_octave=12))
    cqt_sim = _align_cos(cqt_ren, cqt_ref)

    return True, {
        "chroma_cqt_cosine": round(chroma_sim, 4),
        "cqt84_cosine": round(cqt_sim, 4),
        "rendered_sec": round(len(y_ren) / sr, 2),
        "ref_sec": round(len(y_ref) / sr, 2),
    }


def format_report(report: dict, title: str = "") -> str:
    lines = []
    if title:
        lines.append(f"=== Moosiq Verify: {title} ===")
    lines.append(f"{'Check':<24} {'Status':<6} Detail")
    lines.append("-" * 72)
    for name, status, detail in report["checks"]:
        lines.append(f"{name:<24} {status:<6} {detail}")
    m = report.get("metrics", {})
    if m:
        lines.append("-" * 72)
        lines.append(
            f"Summary: {m.get('notes', 0)} notes (LH {m.get('lh_notes', 0)}, RH {m.get('rh_notes', 0)}), "
            f"{m.get('bars', 0)} bars, {m.get('duration_sec', 0)}s, "
            f"vel {m.get('vel_min', 0)}..{m.get('vel_max', 0)} "
            f"(RH {m.get('rh_vel_avg', 0)} / LH {m.get('lh_vel_avg', 0)})"
        )
    status_str = "PASS" if report["ok"] else f"FAIL ({len(report['errors'])} error(s))"
    if report["warnings"]:
        status_str += f", {len(report['warnings'])} warning(s)"
    lines.append(f"Result: {status_str}")
    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description="Verify a moosiq score JSON for structural, playability, and audio quality.")
    ap.add_argument("score", help="Path to moosiq score .json file")
    ap.add_argument("--ref-audio", default=None, help="Optional reference audio (.mp3/.wav) for CQT/chroma similarity")
    ap.add_argument("--ref-duration", type=float, default=None, help="Optional target duration in seconds (+/- 10s check)")
    ap.add_argument("--soundfont", default=None, help="Path to .sf2 SoundFont for FluidSynth rendering")
    ap.add_argument("--render-out", default=None, help="Optional path to save rendered WAV audio")
    ap.add_argument(
        "--allow-polyphonic-hold",
        action="store_true",
        help="Allow same-hand overlapping holds as long as active hand span stays <= 12 semitones",
    )
    ap.add_argument("--strict", action="store_true", help="Treat warnings as errors")
    args = ap.parse_args()

    try:
        with open(args.score, "r", encoding="utf-8") as f:
            data = json.load(f)
    except Exception as exc:
        print(f"ERROR: failed to read {args.score}: {exc}", file=sys.stderr)
        sys.exit(1)

    report = verify_score(
        data,
        allow_polyphonic_hold=args.allow_polyphonic_hold,
        ref_duration=args.ref_duration,
        strict=args.strict,
    )

    if args.ref_audio or args.render_out:
        with tempfile.TemporaryDirectory() as tmp:
            wav_path = args.render_out or os.path.join(tmp, "rendered.wav")
            ok_render, msg_render = render_score_to_wav(data, wav_path, soundfont=args.soundfont)
            if not ok_render:
                status = "FAIL" if args.strict else "WARN"
                report["checks"].append(("audio_render", status, msg_render))
                if args.strict:
                    report["errors"].append(f"audio_render: {msg_render}")
                    report["ok"] = False
                else:
                    report["warnings"].append(f"audio_render: {msg_render}")
            else:
                report["checks"].append(("audio_render", "PASS", msg_render))
                if args.ref_audio:
                    ok_sim, sim_res = compare_audio_similarity(wav_path, args.ref_audio)
                    if not ok_sim:
                        status = "FAIL" if args.strict else "WARN"
                        report["checks"].append(("audio_similarity", status, str(sim_res)))
                        if args.strict:
                            report["errors"].append(f"audio_similarity: {sim_res}")
                            report["ok"] = False
                        else:
                            report["warnings"].append(f"audio_similarity: {sim_res}")
                    else:
                        detail = (
                            f"chroma_cqt={sim_res['chroma_cqt_cosine']:.4f}, "
                            f"cqt84={sim_res['cqt84_cosine']:.4f} "
                            f"(rendered={sim_res['rendered_sec']}s, ref={sim_res['ref_sec']}s)"
                        )
                        sim_ok = sim_res["chroma_cqt_cosine"] >= 0.70 and sim_res["cqt84_cosine"] >= 0.60
                        if sim_ok:
                            report["checks"].append(("audio_similarity", "PASS", detail))
                        else:
                            status = "FAIL" if args.strict else "WARN"
                            report["checks"].append(("audio_similarity", status, detail))
                            if args.strict:
                                report["errors"].append(f"audio_similarity: {detail}")
                                report["ok"] = False
                            else:
                                report["warnings"].append(f"audio_similarity: {detail}")

    print(format_report(report, title=os.path.basename(args.score)))
    sys.exit(0 if report["ok"] else 1)


if __name__ == "__main__":
    main()
