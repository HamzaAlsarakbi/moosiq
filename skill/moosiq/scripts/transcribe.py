#!/usr/bin/env python3
"""Transcribe an MP3/WAV/MIDI or touch up an existing moosiq JSON into a playable two-hand piano score."""

import argparse
import json
import math
import os
import re
import subprocess
import sys
import tempfile

_SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
if _SCRIPT_DIR not in sys.path:
    sys.path.insert(0, _SCRIPT_DIR)

import verify as verifier


CHORD_TEMPLATES = [
    ("", {0, 4, 7}),
    ("m", {0, 3, 7}),
    ("7", {0, 4, 7, 10}),
    ("m7", {0, 3, 7, 10}),
    ("maj7", {0, 4, 7, 11}),
    ("dim", {0, 3, 6}),
    ("sus4", {0, 5, 7}),
    ("sus2", {0, 2, 7}),
]

# Krumhansl-Kessler key-finding profiles (major and minor).
_MAJOR_PROFILE = [6.35, 2.23, 3.48, 2.33, 4.38, 4.09, 2.52, 5.19, 2.39, 3.66, 2.29, 2.88]
_MINOR_PROFILE = [6.33, 2.68, 3.52, 5.38, 2.60, 3.53, 2.54, 4.75, 3.98, 2.69, 3.34, 3.17]

_VF_KEY_ROOT_MODE = {
    "C": (0, "maj"),
    "Am": (9, "min"),
    "G": (7, "maj"),
    "Em": (4, "min"),
    "D": (2, "maj"),
    "Bm": (11, "min"),
    "A": (9, "maj"),
    "F#m": (6, "min"),
    "E": (4, "maj"),
    "C#m": (1, "min"),
    "F": (5, "maj"),
    "Dm": (2, "min"),
    "Bb": (10, "maj"),
    "Gm": (7, "min"),
    "Eb": (3, "maj"),
    "Cm": (0, "min"),
    "Ab": (8, "maj"),
    "Fm": (5, "min"),
}

_DYNAMIC_TIERS = [
    (48, "pp", "Hushed, delicate soft touch"),
    (62, "p", "Gentle, singing legato phrasing"),
    (76, "mp", "Flowing, balanced warm tone"),
    (90, "mf", "Expressive, clear melodic projection"),
    (106, "f", "Full, resonant chordal weight"),
    (128, "ff", "Commanding, dramatic peak intensity"),
]


def slugify(text: str) -> str:
    s = re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")
    return s[:60] or "untitled"


def _copy_note(n) -> list:
    start = max(0.0, float(n[0]))
    dur = max(0.01, float(n[1]))
    midi = max(21, min(108, int(round(n[2]))))
    hand = 1 if int(n[3]) == 1 else 0
    vel = max(1, min(127, int(round(n[4]))))
    sp = str(n[5]) if len(n) >= 6 and n[5] is not None else ""
    return [round(start, 4), round(dur, 4), midi, hand, vel, sp]


def _snap_auto_beat(val: float) -> float:
    """Snap a cluster beat to the cleanest standard musical grid if close, else keep 4-decimal value."""
    for subdiv in (4, 3, 6, 8):
        snapped = round(val * subdiv) / subdiv
        if abs(val - snapped) <= 0.035:
            return round(snapped, 4)
    return round(val, 4)


def clean_and_quantize_notes(
    notes: list,
    grid: str | int = "auto",
    max_beat: float | None = None,
    cluster_window: float = 0.08,
    dedup_window: float = 0.05,
) -> list[list]:
    """Cluster micro-staggered onsets, snap to grid, deduplicate same-pitch notes, and clamp to [0, max_beat]."""
    cleaned = [_copy_note(n) for n in notes]
    if not cleaned:
        return []

    cleaned.sort(key=lambda x: (x[0], x[2]))

    grid_int = None
    if grid != "auto" and grid is not None:
        grid_int = int(grid)
        if grid_int not in (2, 3, 4, 6):
            raise ValueError(f"unsupported grid {grid!r}: expected auto, 2, 3, 4, or 6")

    if grid_int is not None:
        for n in cleaned:
            n[0] = round(round(n[0] * grid_int) / grid_int, 4)
    else:
        # Cluster micro-staggered onsets (< cluster_window from cluster anchor) into shared chord beats.
        clusters: list[list[list]] = []
        for n in cleaned:
            if not clusters or n[0] - clusters[-1][0][0] >= cluster_window - 1e-9:
                clusters.append([n])
            else:
                clusters[-1].append(n)

        cluster_beats: list[float] = []
        for cl in clusters:
            # Prefer anchor beat (earliest onset if near a clean grid, else cluster median).
            starts = [x[0] for x in cl]
            anchor = starts[len(starts) // 2]
            earliest = starts[0]
            snapped_earliest = _snap_auto_beat(earliest)
            beat = snapped_earliest if abs(earliest - snapped_earliest) <= 0.035 else _snap_auto_beat(anchor)
            cluster_beats.append(beat)

        # Merge any consecutive clusters still closer than cluster_window after snapping.
        for i in range(1, len(cluster_beats)):
            if cluster_beats[i] - cluster_beats[i - 1] < cluster_window - 1e-6:
                cluster_beats[i] = cluster_beats[i - 1]

        for cl, beat in zip(clusters, cluster_beats):
            for n in cl:
                n[0] = round(max(0.0, beat), 4)

    # Deduplicate same-pitch notes within dedup_window (keep max velocity and max duration).
    cleaned.sort(key=lambda x: (x[2], x[0], -x[4]))
    deduped: list[list] = []
    for n in cleaned:
        if deduped and deduped[-1][2] == n[2] and abs(n[0] - deduped[-1][0]) <= dedup_window + 1e-6:
            prev = deduped[-1]
            if n[4] > prev[4]:
                prev[3] = n[3]
                prev[4] = n[4]
            prev[1] = round(max(prev[1], n[1]), 4)
            if not prev[5] and n[5]:
                prev[5] = n[5]
        else:
            deduped.append(n)

    # Clamp to [0, max_beat]
    result: list[list] = []
    for n in deduped:
        n[0] = round(max(0.0, n[0]), 4)
        if max_beat is not None:
            if n[0] >= max_beat - 1e-6:
                continue
            n[1] = round(min(n[1], max_beat - n[0]), 4)
            if n[1] < 0.01:
                continue
        result.append(n)

    result.sort(key=lambda x: (x[0], x[2]))
    return result


def _hand_span(pitches: list[int]) -> int:
    return (max(pitches) - min(pitches)) if len(pitches) >= 2 else 0


def _shrink_hand_span(hand_notes: list[list], other_pcs: set[int], is_lh: bool, max_span: int) -> list[list]:
    """Drop extreme notes (preferring center-facing or doubled extremes) until span <= max_span."""
    notes = sorted(hand_notes, key=lambda x: x[2])
    while len(notes) >= 2 and notes[-1][2] - notes[0][2] > max_span:
        pc_counts: dict[int, int] = {}
        for n in notes:
            pc_counts[n[2] % 12] = pc_counts.get(n[2] % 12, 0) + 1

        def _is_doubled(idx: int) -> bool:
            pc = notes[idx][2] % 12
            return pc_counts[pc] > 1 or pc in other_pcs

        center_idx = len(notes) - 1 if is_lh else 0
        outer_idx = 0 if is_lh else len(notes) - 1
        if _is_doubled(center_idx):
            drop_idx = center_idx
        elif _is_doubled(outer_idx):
            drop_idx = outer_idx
        else:
            drop_idx = center_idx
        notes.pop(drop_idx)
    return notes


def assign_hands_and_enforce_spans(
    notes: list,
    split_pitch: int = 60,
    max_span: int = 12,
    preserve_existing_hands: bool = False,
) -> list[list]:
    """Assign hands around split_pitch with voice continuity, remove crossings, and enforce <= 12st spans."""
    working = [_copy_note(n) for n in notes]
    if not working:
        return []

    by_onset: dict[float, list[list]] = {}
    for n in working:
        by_onset.setdefault(round(n[0], 4), []).append(n)

    lh_center = 48.0
    rh_center = 72.0
    out: list[list] = []

    for onset in sorted(by_onset):
        grp = sorted(by_onset[onset], key=lambda x: x[2])
        if preserve_existing_hands:
            lh_cur = [n for n in grp if n[3] == 0]
            rh_cur = [n for n in grp if n[3] == 1]
            no_cross = not (lh_cur and rh_cur and max(n[2] for n in lh_cur) >= min(n[2] for n in rh_cur))
            lh_ok = _hand_span([n[2] for n in lh_cur]) <= max_span
            rh_ok = _hand_span([n[2] for n in rh_cur]) <= max_span
            if no_cross and lh_ok and rh_ok:
                out.extend(grp)
                if lh_cur:
                    lh_center = 0.7 * lh_center + 0.3 * (sum(n[2] for n in lh_cur) / len(lh_cur))
                if rh_cur:
                    rh_center = 0.7 * rh_center + 0.3 * (sum(n[2] for n in rh_cur) / len(rh_cur))
                continue

        # Evaluate all clean pitch-sorted partitions grp[:k] -> LH, grp[k:] -> RH.
        valid_splits = []
        fallback_splits = []
        for k in range(len(grp) + 1):
            lh_part = grp[:k]
            rh_part = grp[k:]
            lh_span = _hand_span([n[2] for n in lh_part])
            rh_span = _hand_span([n[2] for n in rh_part])

            flips = sum(1 for n in lh_part if n[3] != 0) + sum(1 for n in rh_part if n[3] != 1)
            # Distance cost from split_pitch and running hand centers
            split_cost = sum(max(0, n[2] - (split_pitch - 1)) * 2.0 for n in lh_part) + sum(
                max(0, split_pitch - n[2]) * 2.0 for n in rh_part
            )
            cont_cost = sum(abs(n[2] - lh_center) * 0.25 for n in lh_part) + sum(
                abs(n[2] - rh_center) * 0.25 for n in rh_part
            )
            cost = (flips * 10.0 + split_cost + cont_cost) if preserve_existing_hands else (split_cost + cont_cost)

            if lh_span <= max_span and rh_span <= max_span:
                valid_splits.append((cost, k))
            else:
                excess = max(0, lh_span - max_span) + max(0, rh_span - max_span)
                fallback_splits.append((excess, cost, k))

        if valid_splits:
            _, best_k = min(valid_splits)
            lh_final = grp[:best_k]
            rh_final = grp[best_k:]
        else:
            _, _, best_k = min(fallback_splits)
            lh_raw = grp[:best_k]
            rh_raw = grp[best_k:]
            rh_pcs = {n[2] % 12 for n in rh_raw}
            lh_pcs = {n[2] % 12 for n in lh_raw}
            lh_final = _shrink_hand_span(lh_raw, rh_pcs, is_lh=True, max_span=max_span)
            rh_final = _shrink_hand_span(rh_raw, lh_pcs, is_lh=False, max_span=max_span)

        for n in lh_final:
            n[3] = 0
        for n in rh_final:
            n[3] = 1
        if lh_final:
            lh_center = 0.7 * lh_center + 0.3 * (sum(n[2] for n in lh_final) / len(lh_final))
        if rh_final:
            rh_center = 0.7 * rh_center + 0.3 * (sum(n[2] for n in rh_final) / len(rh_final))
        out.extend(lh_final)
        out.extend(rh_final)

    out.sort(key=lambda x: (x[0], x[2]))
    return out


def enforce_playability_durations(
    notes: list,
    max_beat: float | None = None,
    allow_polyphonic_hold: bool = False,
    same_hand_gap: float = 0.03,
    same_pitch_gap: float = 0.04,
    min_dur: float = 0.12,
    unify_release_window: float = 0.25,
) -> list[list]:
    """Enforce playable note durations: unify tiny chord releases, prevent hand/pitch overlaps, clamp to max_beat."""
    working = [_copy_note(n) for n in notes]
    if not working:
        return []

    # 1. Unify tiny release mismatches (<= unify_release_window) within simultaneous same-hand chords.
    for hand in (0, 1):
        by_t: dict[float, list[list]] = {}
        for n in working:
            if n[3] == hand:
                by_t.setdefault(round(n[0], 4), []).append(n)
        for t, chord in by_t.items():
            if len(chord) < 2:
                continue
            ends = [n[0] + n[1] for n in chord]
            if 1e-6 < max(ends) - min(ends) <= unify_release_window + 1e-6:
                target_end = max(ends)
                for n in chord:
                    n[1] = round(max(0.01, target_end - n[0]), 4)

    # 2. Same-hand release (default) or active-stretch cap (allow_polyphonic_hold=True).
    for hand in (0, 1):
        hn = [n for n in working if n[3] == hand]
        by_t: dict[float, list[list]] = {}
        for n in hn:
            by_t.setdefault(round(n[0], 4), []).append(n)
        ts = sorted(by_t)
        if not allow_polyphonic_hold:
            for i in range(len(ts) - 1):
                t_cur, t_nxt = ts[i], ts[i + 1]
                for n in by_t[t_cur]:
                    limit = t_nxt - same_hand_gap
                    if n[0] + n[1] > limit + 1e-9:
                        gap_dur = limit - n[0]
                        if gap_dur >= min_dur:
                            new_dur = gap_dur
                        else:
                            new_dur = min(max(min_dur, gap_dur), max(0.02, t_nxt - n[0] - 0.005))
                        n[1] = round(new_dur, 4)
        else:
            for t in ts:
                new_pitches = [n[2] for n in by_t[t]]
                while True:
                    active = [n for n in hn if n[0] <= t + 1e-6 and n[0] + n[1] > t + 1e-6]
                    if len(active) < 2:
                        break
                    pitches = [n[2] for n in active]
                    if max(pitches) - min(pitches) <= 12:
                        break
                    held = [n for n in active if n[0] < t - 1e-6]
                    if not held:
                        break
                    # Trim the held note furthest from the new onset's pitch range.
                    ref_center = sum(new_pitches) / len(new_pitches)
                    worst = max(held, key=lambda n: abs(n[2] - ref_center))
                    dt = t - worst[0]
                    if dt > same_hand_gap + 0.02:
                        new_dur = round(dt - same_hand_gap, 4)
                    else:
                        new_dur = round(max(0.0, dt - min(0.005, dt * 0.5)), 6)
                    if worst[0] + new_dur > t:
                        new_dur = max(0.0, dt - 1e-5)
                    if new_dur >= worst[1] - 1e-9:
                        break
                    worst[1] = new_dur

    # 3. Same-pitch overlap removal across both hands (prev_end <= next_start - same_pitch_gap).
    by_pitch: dict[int, list[list]] = {}
    for n in working:
        by_pitch.setdefault(n[2], []).append(n)
    for grp in by_pitch.values():
        grp.sort(key=lambda x: x[0])
        for i in range(len(grp) - 1):
            next_start = grp[i + 1][0]
            limit = next_start - same_pitch_gap
            if grp[i][0] + grp[i][1] > limit + 1e-9:
                new_dur = limit - grp[i][0]
                if new_dur < 0.02:
                    new_dur = max(0.01, next_start - grp[i][0] - 0.005)
                grp[i][1] = round(new_dur, 4)

    # 4. Clamp to max_beat.
    out = []
    for n in working:
        if max_beat is not None:
            if n[0] >= max_beat - 1e-6:
                continue
            n[1] = min(n[1], max_beat - n[0])
        n[1] = round(n[1], 4) if n[1] >= 0.001 else max(1e-5, n[1])
        out.append(n)

    out.sort(key=lambda x: (x[0], x[2]))
    return out


def _pearson(a: list[float], b: list[float]) -> float:
    ma = sum(a) / len(a)
    mb = sum(b) / len(b)
    num = sum((x - ma) * (y - mb) for x, y in zip(a, b))
    da = math.sqrt(sum((x - ma) ** 2 for x in a))
    db = math.sqrt(sum((y - mb) ** 2 for y in b))
    return (num / (da * db)) if da > 0 and db > 0 else 0.0


def infer_key_and_spellings(notes: list, vf_key: str | None = None) -> tuple[str, str, list[list]]:
    """Infer or validate vfKey from Moosiq 18 supported VexFlow keys and emit explicit pitch spellings."""
    working = [_copy_note(n) for n in notes]
    if vf_key is not None and vf_key != "":
        if vf_key not in verifier.KEY_ACCIDENTALS:
            supported = ", ".join(verifier.KEY_ACCIDENTALS.keys())
            raise ValueError(f"unsupported vfKey {vf_key!r}; supported keys: {supported}")
        chosen_key = vf_key
    else:
        weights = [0.0] * 12
        for n in working:
            weights[n[2] % 12] += max(0.1, n[1]) * (n[4] / 100.0)
        # First and final bass pitch classes help disambiguate relative major vs minor.
        sorted_notes = sorted(working, key=lambda x: (x[0], x[2]))
        first_bass = None
        last_bass = None
        if sorted_notes:
            t0 = sorted_notes[0][0]
            first_slice = [n for n in sorted_notes if n[0] <= t0 + 2.0]
            first_bass = min(first_slice, key=lambda n: n[2])[2] % 12
            t_end = sorted_notes[-1][0]
            last_slice = [n for n in sorted_notes if n[0] >= t_end - 2.0]
            last_bass = min(last_slice, key=lambda n: n[2])[2] % 12

        best_key = "C"
        best_score = -1e9
        for cand, (root, mode) in _VF_KEY_ROOT_MODE.items():
            base_prof = _MAJOR_PROFILE if mode == "maj" else _MINOR_PROFILE
            rotated = [base_prof[(pc - root) % 12] for pc in range(12)]
            score = _pearson(weights, rotated)
            if last_bass == root:
                score += 0.16
            if first_bass == root:
                score += 0.10
            if score > best_score:
                best_score = score
                best_key = cand
        chosen_key = best_key

    key_sig = verifier.VF_KEY_TO_HUMAN[chosen_key]
    for n in working:
        n[5] = verifier.midi_to_spelling(n[2], chosen_key)
    return chosen_key, key_sig, working


def infer_bar_chords(notes: list, bars: int, beats_per_bar: float = 4.0, vf_key: str = "C") -> list[dict]:
    """Infer one bar-aligned chord per bar using duration- and velocity-weighted pitch classes."""
    pc_names = verifier.FLAT_NOTE_NAMES if vf_key in verifier.FLAT_KEYS else verifier.SHARP_NOTE_NAMES
    chords: list[dict] = []
    prev_label = vf_key if vf_key in verifier.KEY_ACCIDENTALS else "C"

    for bar in range(bars):
        b0 = bar * beats_per_bar
        b1 = (bar + 1) * beats_per_bar
        pc_weights = [0.0] * 12
        bar_notes = []
        for n in notes:
            ov = min(b1, n[0] + n[1]) - max(b0, n[0])
            if ov > 1e-6:
                pc_weights[n[2] % 12] += ov * (n[4] / 100.0)
                if b0 - 0.01 <= n[0] < b1 - 0.01:
                    bar_notes.append(n)
        total_w = sum(pc_weights)
        if total_w <= 1e-6:
            chords.append({"beat": round(b0, 4), "label": prev_label})
            continue

        lh = [n for n in bar_notes if n[3] == 0]
        bass_pool = lh if lh else bar_notes
        bass_pc = min(bass_pool, key=lambda x: x[2])[2] % 12 if bass_pool else None

        best_root, best_suf = 0, ""
        best_score = -1e9
        for root in range(12):
            for suf, tmpl in CHORD_TEMPLATES:
                shifted = {(root + iv) % 12 for iv in tmpl}
                in_w = sum(pc_weights[pc] for pc in shifted)
                out_w = total_w - in_w
                missing = sum(1 for pc in shifted if pc_weights[pc] <= 1e-6)
                score = in_w * 2.5 - out_w * 1.2 - missing * (0.25 * total_w)
                if bass_pc is not None and root == bass_pc:
                    score += 0.45 * total_w
                # Slight parsimony preference for triads over 4-note chords when equal
                score -= 0.05 * len(tmpl) * total_w
                if score > best_score:
                    best_score = score
                    best_root, best_suf = root, suf

        label = pc_names[best_root] + best_suf
        if bass_pc is not None and bass_pc != best_root:
            label += "/" + pc_names[bass_pc]
        chords.append({"beat": round(b0, 4), "label": label})
        prev_label = label

    return chords


def build_clash_free_pedals(
    raw_pedals: list | None,
    chords: list[dict],
    bars: int,
    beats_per_bar: float = 4.0,
    buffer: float = 0.08,
    min_dur: float = 0.35,
) -> list[dict]:
    """Build sorted, non-overlapping sustain pedals cleared around every harmonic change."""
    max_beat = round(bars * beats_per_bar, 4)
    change_beats = sorted(
        {
            float(chords[i]["beat"])
            for i in range(1, len(chords))
            if chords[i].get("label") != chords[i - 1].get("label")
        }
    )

    if raw_pedals:
        intervals = [
            (max(0.0, float(p["start"])), min(max_beat, float(p["end"])))
            for p in raw_pedals
            if isinstance(p, dict) and "start" in p and "end" in p
        ]
    else:
        intervals = [
            (round(b * beats_per_bar + buffer, 4), round((b + 1) * beats_per_bar - buffer, 4))
            for b in range(bars)
        ]

    # Split and clear every interval around every harmonic change with >= buffer clearance.
    for cb in change_beats:
        next_intervals = []
        lo_cut = cb - buffer
        hi_cut = cb + buffer
        for s, e in intervals:
            if e <= lo_cut + 1e-9 or s >= hi_cut - 1e-9:
                next_intervals.append((s, e))
            else:
                if s < lo_cut - 1e-9:
                    next_intervals.append((s, lo_cut))
                if e > hi_cut + 1e-9:
                    next_intervals.append((hi_cut, e))
        intervals = next_intervals

    # Sort, clamp, merge overlaps, and drop short segments (< min_dur).
    intervals = [(max(0.0, s), min(max_beat, e)) for s, e in intervals if e > s]
    intervals.sort(key=lambda x: (x[0], x[1]))

    merged: list[list[float]] = []
    for s, e in intervals:
        if not merged or s >= merged[-1][1] - 1e-9:
            merged.append([s, e])
        else:
            merged[-1][1] = max(merged[-1][1], e)

    pedals = []
    for s, e in merged:
        s_r = round(max(0.0, s), 4)
        e_r = round(min(max_beat, e), 4)
        if e_r - s_r >= min_dur - 1e-6:
            if pedals and s_r < pedals[-1]["end"]:
                s_r = pedals[-1]["end"]
                if e_r - s_r < min_dur - 1e-6:
                    continue
            pedals.append({"start": s_r, "end": e_r})
    return pedals


def calibrate_tempo_map(
    waypoints: list,
    max_beat: float,
    target_duration_sec: float | None = None,
    min_bpm: float = 24.0,
    max_bpm: float = 300.0,
    collinear_tol: float = 0.25,
) -> list[list[float]]:
    """Build strictly increasing cosine-eased tempoMap, binary-search calibrated to target duration."""
    pts: dict[float, float] = {}
    for pt in waypoints or []:
        b = max(0.0, min(max_beat, float(pt[0])))
        bpm = max(min_bpm, min(max_bpm, float(pt[1])))
        pts[round(b, 4)] = bpm

    if not pts:
        pts = {0.0: 100.0}
    sorted_pts = [[b, bpm] for b, bpm in sorted(pts.items())]
    if sorted_pts[0][0] > 0.0:
        sorted_pts.insert(0, [0.0, sorted_pts[0][1]])
    if max_beat > 0 and sorted_pts[-1][0] < max_beat - 1e-6:
        sorted_pts.append([round(max_beat, 4), sorted_pts[-1][1]])

    if target_duration_sec is not None and target_duration_sec > 0 and max_beat > 0:
        lo, hi = 0.05, 20.0
        for _ in range(60):
            mid = (lo + hi) / 2.0
            cand = [[b, max(min_bpm, min(max_bpm, bpm * mid))] for b, bpm in sorted_pts]
            dur = verifier.integrate_duration_seconds(cand, max_beat)
            # Higher scale -> higher BPM -> shorter duration
            if dur > target_duration_sec:
                lo = mid
            else:
                hi = mid
        scale = (lo + hi) / 2.0
        sorted_pts = [[b, max(min_bpm, min(max_bpm, bpm * scale))] for b, bpm in sorted_pts]

    # Prune redundant interior collinear points while keeping integrated duration intact.
    if len(sorted_pts) > 2:
        pruned = [sorted_pts[0]]
        for i in range(1, len(sorted_pts) - 1):
            prev_pt = pruned[-1]
            cur_pt = sorted_pts[i]
            next_pt = sorted_pts[i + 1]
            b0, t0 = prev_pt
            bc, tc = cur_pt
            b1, t1 = next_pt
            u = (bc - b0) / (b1 - b0) if b1 > b0 else 0.0
            interp = t0 + (t1 - t0) * (1.0 - math.cos(u * math.pi)) / 2.0
            seg_full = verifier.integrate_segment_seconds(b0, bc, t0, tc) + verifier.integrate_segment_seconds(bc, b1, tc, t1)
            seg_skip = verifier.integrate_segment_seconds(b0, b1, t0, t1)
            if abs(interp - tc) <= collinear_tol and abs(seg_full - seg_skip) <= 0.02:
                continue
            pruned.append(cur_pt)
        pruned.append(sorted_pts[-1])
        sorted_pts = pruned

    return [[round(b, 4), round(max(min_bpm, min(max_bpm, bpm)), 2)] for b, bpm in sorted_pts]


def balance_velocities(notes: list) -> list[list]:
    """Ensure expressive velocity span (>= 30) and RH avg > LH avg without flattening existing expression."""
    working = [_copy_note(n) for n in notes]
    if not working:
        return []

    vels = [n[4] for n in working]
    lh = [n for n in working if n[3] == 0]
    rh = [n for n in working if n[3] == 1]

    vel_span = max(vels) - min(vels)
    lh_avg = (sum(n[4] for n in lh) / len(lh)) if lh else 0.0
    rh_avg = (sum(n[4] for n in rh) / len(rh)) if rh else 0.0

    if vel_span >= 30 and (not lh or not rh or rh_avg > lh_avg):
        return working

    # Step 1: Ensure RH sits clearly above LH.
    if lh and rh and rh_avg <= lh_avg:
        shift = (lh_avg - rh_avg) / 2.0 + 6.0
        for n in lh:
            n[4] = max(25, min(115, int(round(n[4] - shift))))
        for n in rh:
            n[4] = max(35, min(122, int(round(n[4] + shift))))

    # Step 2: Ensure dynamic range >= 32.
    vels = [n[4] for n in working]
    v_min, v_max = min(vels), max(vels)
    if v_max - v_min < 32:
        if v_max == v_min:
            # Synthesize gentle metric/register contour when source velocities are completely flat.
            for n in working:
                base = 88 if n[3] == 1 else 60
                beat_frac = n[0] - math.floor(n[0])
                accent = 8 if beat_frac < 0.01 else (-6 if beat_frac > 0.4 else 0)
                reg = 6 if n[2] >= 72 else (-6 if n[2] <= 48 else 0)
                n[4] = max(24, min(120, base + accent + reg))
        else:
            mean_v = sum(vels) / len(vels)
            scale = 36.0 / (v_max - v_min)
            for n in working:
                n[4] = max(24, min(122, int(round(mean_v + (n[4] - mean_v) * scale))))

    # Re-verify RH > LH after expansion.
    if lh and rh:
        lh_avg = sum(n[4] for n in lh) / len(lh)
        rh_avg = sum(n[4] for n in rh) / len(rh)
        if rh_avg <= lh_avg:
            bump = int(math.ceil((lh_avg - rh_avg) / 2.0 + 4.0))
            for n in lh:
                n[4] = max(20, n[4] - bump)
            for n in rh:
                n[4] = min(124, n[4] + bump)

    return working


def _tier_for_vel(v: float) -> tuple[str, str]:
    for upper, mark, touch in _DYNAMIC_TIERS:
        if v < upper:
            return mark, touch
    return _DYNAMIC_TIERS[-1][1], _DYNAMIC_TIERS[-1][2]


def build_dynamics(notes: list, bars: int, beats_per_bar: float = 4.0) -> list[dict]:
    """Derive sorted phrase dynamics [{beat, mark, touch}] from bar velocity contours."""
    max_beat = bars * beats_per_bar
    if not notes or bars <= 0:
        return [{"beat": 0.0, "mark": "mf", "touch": "Expressive, clear melodic projection"}]

    bar_vels: list[float | None] = []
    for bar in range(bars):
        b0, b1 = bar * beats_per_bar, (bar + 1) * beats_per_bar
        bn = [n for n in notes if b0 - 1e-6 <= n[0] < b1 - 1e-6]
        if not bn:
            bar_vels.append(None)
        else:
            # Weight RH melody higher so phrase dynamics follow the lead line.
            wsum = sum(n[4] * (1.5 if n[3] == 1 else 1.0) for n in bn)
            wtot = sum(1.5 if n[3] == 1 else 1.0 for n in bn)
            bar_vels.append(wsum / wtot)

    dynamics: list[dict] = []
    last_mark = None
    last_bar = -99
    phrase_len = 4 if bars >= 8 else 2

    for bar in range(bars):
        v = bar_vels[bar]
        if v is None:
            continue
        # Smooth across current bar + next bar to avoid 1-bar jitter.
        window = [x for x in bar_vels[bar : min(bars, bar + 2)] if x is not None]
        avg_v = sum(window) / len(window)
        mark, touch = _tier_for_vel(avg_v)
        beat = round(bar * beats_per_bar, 4)
        if beat >= max_beat:
            continue
        if last_mark is None:
            dynamics.append({"beat": 0.0, "mark": mark, "touch": touch})
            last_mark = mark
            last_bar = bar
        elif mark != last_mark and (bar - last_bar >= phrase_len):
            dynamics.append({"beat": beat, "mark": mark, "touch": touch})
            last_mark = mark
            last_bar = bar

    if not dynamics:
        dynamics.append({"beat": 0.0, "mark": "mf", "touch": "Expressive, clear melodic projection"})
    return dynamics


def _valid_chords(chords, bars: int, bpb: float) -> bool:
    if not isinstance(chords, list) or not chords:
        return False
    max_beat = bars * bpb
    prev = None
    for c in chords:
        if not isinstance(c, dict) or not isinstance(c.get("label"), str) or not c["label"].strip():
            return False
        b = c.get("beat")
        if not isinstance(b, (int, float)) or isinstance(b, bool):
            return False
        if b < -1e-6 or b >= max_beat + 1e-6:
            return False
        if prev is not None and b <= prev:
            return False
        if abs(b - round(b / bpb) * bpb) > 1e-4:
            return False
        prev = b
    return True


def _valid_dynamics(dynamics, max_beat: float) -> bool:
    if not isinstance(dynamics, list) or not dynamics:
        return False
    prev = None
    for d in dynamics:
        if not isinstance(d, dict):
            return False
        b = d.get("beat")
        if not isinstance(b, (int, float)) or isinstance(b, bool) or b < -1e-6 or b >= max_beat:
            return False
        if prev is not None and b <= prev:
            return False
        if not isinstance(d.get("mark"), str) or not d["mark"].strip():
            return False
        if not isinstance(d.get("touch"), str) or not d["touch"].strip():
            return False
        prev = b
    return True


def _valid_tempo_map(tm, max_beat: float) -> bool:
    if not isinstance(tm, list) or not tm:
        return False
    prev = None
    for pt in tm:
        if not isinstance(pt, (list, tuple)) or len(pt) != 2:
            return False
        b, bpm = pt
        if not isinstance(b, (int, float)) or not isinstance(bpm, (int, float)):
            return False
        if b < -1e-6 or b > max_beat + 1e-6 or bpm < 24.0 or bpm > 300.0:
            return False
        if prev is not None and b <= prev:
            return False
        prev = b
    return True


def touchup_score(
    data: dict,
    *,
    time_sig: str | None = None,
    vf_key: str | None = None,
    grid: str | int = "auto",
    allow_polyphonic_hold: bool = False,
    slug: str | None = None,
    title: str | None = None,
    artist: str | None = None,
    folder: str | None = None,
) -> dict:
    """Clean and repair an existing moosiq score JSON without simplifying chords or voices."""
    out = dict(data)
    ts_str = time_sig or out.get("timeSig") or "4/4"
    _, _, bpb = verifier.parse_time_sig(ts_str)
    out["timeSig"] = ts_str

    if slug:
        out["slug"] = slug
    elif not out.get("slug"):
        out["slug"] = slugify(str(out.get("title") or "untitled"))
    if title:
        out["title"] = title
    if artist:
        out["artist"] = artist
    elif not out.get("artist"):
        out["artist"] = "Transcribed Cover"
    if folder:
        out["folder"] = folder
    elif not out.get("folder"):
        out["folder"] = "Pop Covers"
    out["instrument"] = (out.get("instrument") or "piano").strip().lower()
    out.setdefault("source", "Transcribed")

    raw_notes = out.get("notes") or []
    bars = int(out.get("bars") or 0)
    if bars <= 0 and raw_notes:
        end_b = max(float(n[0]) + float(n[1]) for n in raw_notes)
        bars = max(1, int(math.ceil(end_b / bpb)))
    out["bars"] = max(1, bars)
    max_beat = round(out["bars"] * bpb, 4)

    bpm = float(out.get("bpm") or 100.0)
    bpm = max(20.0, min(300.0, bpm))
    out["bpm"] = round(bpm, 1)

    notes = clean_and_quantize_notes(raw_notes, grid=grid, max_beat=max_beat)
    notes = assign_hands_and_enforce_spans(notes, preserve_existing_hands=True)
    notes = enforce_playability_durations(
        notes,
        max_beat=max_beat,
        allow_polyphonic_hold=allow_polyphonic_hold,
    )
    notes = balance_velocities(notes)

    requested_key = vf_key or (out.get("vfKey") if out.get("vfKey") in verifier.KEY_ACCIDENTALS else None)
    resolved_vf_key, key_sig, notes = infer_key_and_spellings(notes, vf_key=requested_key)
    out["vfKey"] = resolved_vf_key
    out["keySig"] = key_sig
    out["notes"] = notes

    if not _valid_chords(out.get("chords"), out["bars"], bpb):
        out["chords"] = infer_bar_chords(notes, bars=out["bars"], beats_per_bar=bpb, vf_key=resolved_vf_key)

    out["pedals"] = build_clash_free_pedals(
        out.get("pedals"),
        out["chords"],
        bars=out["bars"],
        beats_per_bar=bpb,
    )

    if not _valid_tempo_map(out.get("tempoMap"), max_beat):
        out["tempoMap"] = calibrate_tempo_map([[0.0, bpm], [max_beat, bpm]], max_beat=max_beat)

    if not _valid_dynamics(out.get("dynamics"), max_beat):
        out["dynamics"] = build_dynamics(notes, bars=out["bars"], beats_per_bar=bpb)

    return out


def load_midi_data(midi_path: str, beats_per_bar: float = 4.0) -> dict:
    """Load raw notes, CC64 pedals, and tempo waypoints from a MIDI file (lazy pretty_midi import)."""
    try:
        import pretty_midi
    except ImportError:
        sys.exit("Install MIDI dependencies first (in an isolated venv): uv pip install pretty_midi basic-pitch demucs")

    pm = pretty_midi.PrettyMIDI(midi_path)
    tempo_times, tempo_bpms = pm.get_tempo_changes()
    base_bpm = float(tempo_bpms[0]) if len(tempo_bpms) else 96.0
    base_bpm = max(24.0, min(300.0, base_bpm))

    def _sec_to_beat(t: float) -> float:
        return float(pm.time_to_tick(t)) / float(pm.resolution)

    notes = []
    pedals = []
    for inst in pm.instruments:
        if inst.is_drum:
            continue
        for n in inst.notes:
            start_b = _sec_to_beat(n.start)
            end_b = _sec_to_beat(n.end)
            dur_b = max(0.12, end_b - start_b)
            hand = 1 if n.pitch >= 60 else 0
            notes.append([round(start_b, 4), round(dur_b, 4), int(n.pitch), hand, int(n.velocity), ""])

        ped_on = None
        for cc in sorted(inst.control_changes, key=lambda c: c.time):
            if cc.number != 64:
                continue
            if cc.value >= 64 and ped_on is None:
                ped_on = _sec_to_beat(cc.time)
            elif cc.value < 64 and ped_on is not None:
                end_b = _sec_to_beat(cc.time)
                if end_b > ped_on:
                    pedals.append({"start": round(ped_on, 4), "end": round(end_b, 4)})
                ped_on = None

    notes.sort(key=lambda x: (x[0], x[2]))
    if not notes:
        sys.exit("No pitched notes found in transcription")

    offset = notes[0][0]
    offset_sec = pm.tick_to_time(int(round(offset * pm.resolution))) if offset > 0.5 else 0.0
    if offset > 0.5:
        for n in notes:
            n[0] = round(max(0.0, n[0] - offset), 4)
        for p in pedals:
            p["start"] = round(max(0.0, p["start"] - offset), 4)
            p["end"] = round(max(0.0, p["end"] - offset), 4)

    max_note_end = max(n[0] + n[1] for n in notes)
    bars = max(1, int(math.ceil(max_note_end / beats_per_bar)))
    max_beat = round(bars * beats_per_bar, 4)

    raw_waypoints = []
    for t_sec, t_bpm in zip(tempo_times, tempo_bpms):
        b = _sec_to_beat(float(t_sec)) - (offset if offset > 0.5 else 0.0)
        raw_waypoints.append([max(0.0, min(max_beat, b)), float(t_bpm)])

    end_time_sec = max(0.5, float(pm.get_end_time()) - float(offset_sec))
    return {
        "bpm": base_bpm,
        "bars": bars,
        "max_beat": max_beat,
        "notes": notes,
        "pedals": pedals,
        "waypoints": raw_waypoints,
        "duration_sec": end_time_sec,
    }


def transcribe_audio_to_midi(audio_path: str, workdir: str) -> str:
    """Run optional Demucs stem separation + Basic Pitch transcription (lazy ML imports)."""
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

    try:
        from basic_pitch.inference import predict_and_save
        from basic_pitch import ICASSP_2022_MODEL_PATH
    except ImportError:
        sys.exit("basic-pitch not installed (install in an isolated venv: uv pip install basic-pitch pretty_midi demucs)")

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
    ap = argparse.ArgumentParser(description="Transcribe audio/MIDI or touch up an existing moosiq score JSON.")
    ap.add_argument("input", help="Input .mp3, .wav, .mid, .midi, or existing .json (touch-up mode)")
    ap.add_argument("--slug", default="")
    ap.add_argument("--title", default="")
    ap.add_argument("--artist", default="")
    ap.add_argument("--folder", default="")
    ap.add_argument("--time-sig", default=None, help="Time signature N/D (default 4/4; N=1..12, D=2|4|8)")
    ap.add_argument("--key", default=None, help="Optional VexFlow key override (one of Moosiq 18 supported keys)")
    ap.add_argument("--grid", default="auto", choices=["auto", "2", "3", "4", "6"], help="Quantization subdivision per beat")
    ap.add_argument(
        "--allow-polyphonic-hold",
        action="store_true",
        help="Allow overlapping same-hand holds while capping active hand stretch at <= 12 semitones",
    )
    ap.add_argument("--touchup", action="store_true", help="Force touch-up cleanup mode on an existing score JSON")
    ap.add_argument("--skip-verify", action="store_true", help="Skip structural and playability verification before exiting")
    ap.add_argument("--out", required=True, help="Output moosiq score .json path")
    args = ap.parse_args()

    if args.time_sig:
        verifier.parse_time_sig(args.time_sig)
    if args.key and args.key not in verifier.KEY_ACCIDENTALS:
        sys.exit(f"Unsupported --key {args.key!r}. Supported: {', '.join(verifier.KEY_ACCIDENTALS.keys())}")

    is_touchup = args.touchup or args.input.lower().endswith(".json")
    grid_val = "auto" if args.grid == "auto" else int(args.grid)

    if is_touchup:
        with open(args.input, "r", encoding="utf-8") as f:
            raw_data = json.load(f)
        payload = touchup_score(
            raw_data,
            time_sig=args.time_sig,
            vf_key=args.key,
            grid=grid_val,
            allow_polyphonic_hold=args.allow_polyphonic_hold,
            slug=args.slug or None,
            title=args.title or None,
            artist=args.artist or None,
            folder=args.folder or None,
        )
    else:
        ts_str = args.time_sig or "4/4"
        _, _, bpb = verifier.parse_time_sig(ts_str)
        base = os.path.splitext(os.path.basename(args.input))[0]
        slug = args.slug or slugify(base)
        title = args.title or base.replace("-", " ").replace("_", " ").title()
        artist = args.artist or "Transcribed Cover"
        folder = args.folder or "Pop Covers"

        with tempfile.TemporaryDirectory() as tmp:
            if args.input.lower().endswith((".mid", ".midi")):
                midi_path = args.input
                source = "MIDI"
            else:
                midi_path = transcribe_audio_to_midi(args.input, tmp)
                source = "Transcribed"
            raw = load_midi_data(midi_path, beats_per_bar=bpb)

        bars = raw["bars"]
        max_beat = raw["max_beat"]
        notes = clean_and_quantize_notes(raw["notes"], grid=grid_val, max_beat=max_beat)
        notes = assign_hands_and_enforce_spans(notes, preserve_existing_hands=False)
        notes = enforce_playability_durations(
            notes,
            max_beat=max_beat,
            allow_polyphonic_hold=args.allow_polyphonic_hold,
        )
        notes = balance_velocities(notes)
        vf_key, key_sig, notes = infer_key_and_spellings(notes, vf_key=args.key)
        chords = infer_bar_chords(notes, bars=bars, beats_per_bar=bpb, vf_key=vf_key)
        pedals = build_clash_free_pedals(raw["pedals"], chords, bars=bars, beats_per_bar=bpb)
        tempo_map = calibrate_tempo_map(
            raw["waypoints"],
            max_beat=max_beat,
            target_duration_sec=raw["duration_sec"],
        )
        dynamics = build_dynamics(notes, bars=bars, beats_per_bar=bpb)

        payload = {
            "slug": slug,
            "title": title,
            "artist": artist,
            "folder": folder,
            "instrument": "piano",
            "source": source,
            "keySig": key_sig,
            "vfKey": vf_key,
            "timeSig": ts_str,
            "bpm": round(raw["bpm"], 1),
            "bars": bars,
            "tempoMap": tempo_map,
            "dynamics": dynamics,
            "chords": chords,
            "pedals": pedals,
            "notes": notes,
        }

    with open(args.out, "w", encoding="utf-8") as f:
        json.dump(payload, f, separators=(",", ":"))

    print(
        f"Wrote {args.out}: {len(payload['notes'])} notes, {payload['bars']} bars, "
        f"{payload['timeSig']}, {payload['vfKey']} ({payload['keySig']}), {payload['bpm']} BPM"
    )

    if not args.skip_verify:
        report = verifier.verify_score(payload, allow_polyphonic_hold=args.allow_polyphonic_hold)
        print(verifier.format_report(report, title=os.path.basename(args.out)))
        if not report["ok"]:
            sys.exit(1)


if __name__ == "__main__":
    main()
