#!/usr/bin/env python3
"""Stdlib-only unit tests for the moosiq transcription, cleanup, and verification pipeline."""

import copy
import json
import math
import os
import re
import subprocess
import sys
import tempfile
import unittest

SCRIPT_DIR = os.path.dirname(os.path.abspath(__file__))
if SCRIPT_DIR not in sys.path:
    sys.path.insert(0, SCRIPT_DIR)

import transcribe
import verify


SPELLING_RE = re.compile(r"^[A-G](#{1,2}|b{1,2})?[0-8]$")


def make_clean_score(time_sig="4/4", bars=4, vf_key="Gm", key_sig="G minor"):
    """Build a valid, playable two-hand piano score fixture for verifier tests."""
    _, _, bpb = verify.parse_time_sig(time_sig)
    max_beat = round(bars * bpb, 4)
    chords = [
        {"beat": round(0 * bpb, 4), "label": "Gm"},
        {"beat": round(1 * bpb, 4), "label": "Eb"},
        {"beat": round(2 * bpb, 4), "label": "Bb"},
        {"beat": round(3 * bpb, 4), "label": "D"},
    ][:bars]
    notes = []
    rh_pitches = [67, 70, 74, 70]
    lh_pitches = [43, 39, 46, 50]
    for bar in range(bars):
        b0 = bar * bpb
        lh_p = lh_pitches[bar % len(lh_pitches)]
        rh_p = rh_pitches[bar % len(rh_pitches)]
        lh_vel = 52 + (bar % 2) * 8
        rh_vel = 88 + (bar % 2) * 14
        step = bpb / 2.0
        # LH root + fifth
        notes.append([round(b0, 4), round(step - 0.05, 4), lh_p, 0, lh_vel, verify.midi_to_spelling(lh_p, vf_key)])
        notes.append([round(b0, 4), round(step - 0.05, 4), lh_p + 7, 0, lh_vel - 4, verify.midi_to_spelling(lh_p + 7, vf_key)])
        notes.append([round(b0 + step, 4), round(step - 0.05, 4), lh_p + 12, 0, lh_vel + 2, verify.midi_to_spelling(lh_p + 12, vf_key)])
        # RH melody + harmony
        notes.append([round(b0, 4), round(step - 0.05, 4), rh_p, 1, rh_vel, verify.midi_to_spelling(rh_p, vf_key)])
        notes.append([round(b0 + step, 4), round(step - 0.05, 4), rh_p + 3, 1, rh_vel + 6, verify.midi_to_spelling(rh_p + 3, vf_key)])

    pedals = [
        {"start": round(bar * bpb + 0.1, 4), "end": round((bar + 1) * bpb - 0.1, 4)}
        for bar in range(bars)
    ]
    return {
        "slug": "test-clean-score",
        "title": "Test Clean Score",
        "artist": "Test Artist",
        "folder": "Pop Covers",
        "instrument": "piano",
        "source": "Test",
        "keySig": key_sig,
        "vfKey": vf_key,
        "timeSig": time_sig,
        "bpm": 100.0,
        "bars": bars,
        "tempoMap": [[0.0, 98.0], [round(max_beat / 2.0, 4), 104.0], [max_beat, 96.0]],
        "dynamics": [
            {"beat": 0.0, "mark": "mp", "touch": "Warm singing tone"},
            {"beat": round(2 * bpb, 4), "mark": "f", "touch": "Resonant chorus lift"},
        ],
        "chords": chords,
        "pedals": pedals,
        "notes": notes,
    }


class TestPlayabilityCleanup(unittest.TestCase):
    def test_1_same_pitch_overlap_removal_same_and_cross_hand(self):
        notes = [
            # Same hand overlap on MIDI 60
            [0.0, 1.5, 60, 1, 80, "C4"],
            [1.0, 1.0, 60, 1, 85, "C4"],
            # Cross-hand overlap on MIDI 60 (RH -> LH)
            [1.5, 1.0, 60, 0, 75, "C4"],
            # Cross-hand overlap on MIDI 55 (LH -> RH)
            [0.0, 2.0, 55, 0, 70, "G3"],
            [1.25, 0.75, 55, 1, 82, "G3"],
        ]
        out = transcribe.enforce_playability_durations(notes, max_beat=4.0, allow_polyphonic_hold=True)
        by_pitch = {}
        for n in out:
            by_pitch.setdefault(n[2], []).append(n)
        for pitch, group in by_pitch.items():
            group.sort(key=lambda x: x[0])
            for i in range(len(group) - 1):
                prev_end = group[i][0] + group[i][1]
                next_start = group[i + 1][0]
                self.assertLessEqual(
                    prev_end,
                    next_start - 0.04 + 1e-6,
                    f"pitch {pitch} overlap: prev_end={prev_end}, next_start={next_start}",
                )

    def test_2_same_hand_release_and_polyphonic_hold_stretch_cap(self):
        # Default mode: chord at 0.0 held across onset at 1.0 -> must release <= 0.97, keeping all chord tones
        notes = [
            [0.0, 2.5, 60, 1, 84, "C4"],
            [0.0, 2.5, 64, 1, 80, "E4"],
            [0.0, 2.5, 67, 1, 82, "G4"],
            [1.0, 1.0, 79, 1, 90, "G5"],  # 19st stretch if C4 were held
        ]
        released = transcribe.enforce_playability_durations(notes, max_beat=4.0, allow_polyphonic_hold=False)
        self.assertEqual(len(released), 4, "all chord tones must be preserved")
        chord_at_0 = [n for n in released if n[0] == 0.0]
        self.assertEqual(len(chord_at_0), 3)
        for n in chord_at_0:
            self.assertGreaterEqual(n[1], 0.12)
            self.assertLessEqual(n[0] + n[1], 1.0 - 0.03 + 1e-6)

        # allow_polyphonic_hold=True: C4+G5 = 19st (>12) must trim C4 and E4 (15st), while G4+G5 = 12st can hold
        held = transcribe.enforce_playability_durations(notes, max_beat=4.0, allow_polyphonic_hold=True)
        active_at_1 = [n[2] for n in held if n[0] <= 1.0 + 1e-6 and n[0] + n[1] > 1.0 + 1e-6]
        self.assertLessEqual(max(active_at_1) - min(active_at_1), 12)
        self.assertIn(79, active_at_1)
        self.assertIn(67, active_at_1)  # G4 (67) + G5 (79) is exactly 12 semitones

        # Regression: ultra-close onsets (<= 0.01 beat) with span > 12st must terminate and trim below next onset
        tight = [
            [0.0, 1.0, 60, 1, 80, "C4"],
            [0.005, 1.0, 79, 1, 90, "G5"],
        ]
        held_tight = transcribe.enforce_playability_durations(tight, max_beat=4.0, allow_polyphonic_hold=True)
        c4_tight = [n for n in held_tight if n[2] == 60][0]
        self.assertLess(c4_tight[0] + c4_tight[1], 0.005)
        self.assertGreater(c4_tight[1], 0.0)

    def test_3_micro_stagger_snapping_dedup_and_release_unification(self):
        raw = [
            # Micro-staggered chord (< 0.08 beat jitter)
            [1.00, 0.80, 60, 1, 80, ""],
            [1.03, 0.92, 64, 1, 82, ""],
            [1.06, 0.75, 67, 1, 85, ""],
            # Duplicate same-pitch note within 0.05 beat (should merge max vel & max dur)
            [1.04, 0.98, 60, 1, 94, ""],
        ]
        cleaned = transcribe.clean_and_quantize_notes(raw, grid="auto", max_beat=4.0)
        # All should snap to one shared onset and merge duplicate MIDI 60
        self.assertEqual(len(cleaned), 3)
        starts = {n[0] for n in cleaned}
        self.assertEqual(len(starts), 1)
        c4 = [n for n in cleaned if n[2] == 60][0]
        self.assertEqual(c4[4], 94)
        self.assertGreaterEqual(c4[1], 0.98 - 1e-6)

        # Unify tiny chord release mismatches (<= 0.25 beat)
        unified = transcribe.enforce_playability_durations(cleaned, max_beat=4.0)
        ends = {round(n[0] + n[1], 4) for n in unified}
        self.assertEqual(len(ends), 1, f"expected unified chord release, got ends={ends}")

    def test_4_hand_assignment_crossings_and_playable_spans(self):
        # Case A: Same-onset hand crossing (LH=64 >= RH=60) + LH span > 12st rebalanced to RH
        notes = [
            [0.0, 1.0, 48, 0, 70, ""],
            [0.0, 1.0, 64, 0, 75, ""],  # LH span 16st & crosses RH 60
            [0.0, 1.0, 60, 1, 85, ""],
            [0.0, 1.0, 67, 1, 88, ""],
        ]
        fixed = transcribe.assign_hands_and_enforce_spans(notes, preserve_existing_hands=True)
        lh = [n[2] for n in fixed if n[3] == 0]
        rh = [n[2] for n in fixed if n[3] == 1]
        self.assertTrue(lh and rh)
        self.assertLess(max(lh), min(rh))
        self.assertLessEqual(max(lh) - min(lh), 12)
        self.assertLessEqual(max(rh) - min(rh), 12)
        self.assertEqual(len(fixed), 4, "rebalancing should keep all 4 pitches")

        # Case B: Impossible simultaneous spread where inner octave doubling must be dropped
        wide = [
            [0.0, 1.0, 36, 0, 70, ""],  # C2
            [0.0, 1.0, 48, 0, 72, ""],  # C3 (inner octave doubling)
            [0.0, 1.0, 52, 0, 74, ""],  # E3 -> LH 36..52 = 16st while RH is 64..76 = 12st
            [0.0, 1.0, 64, 1, 82, ""],  # E4
            [0.0, 1.0, 76, 1, 90, ""],  # E5
        ]
        fixed_wide = transcribe.assign_hands_and_enforce_spans(wide, preserve_existing_hands=True)
        lh2 = sorted(n[2] for n in fixed_wide if n[3] == 0)
        rh2 = sorted(n[2] for n in fixed_wide if n[3] == 1)
        self.assertEqual(lh2, [36, 48], "should drop only the extreme 52 and keep [36, 48]")
        self.assertEqual(rh2, [64, 76])
        self.assertLess(max(lh2), min(rh2))
        self.assertLessEqual(max(lh2) - min(lh2), 12)
        self.assertLessEqual(max(rh2) - min(rh2), 12)

    def test_5_key_signature_and_explicit_pitch_spellings(self):
        # Sharp key: E minor (F#)
        em_notes = [
            [0.0, 1.0, 40, 0, 70, ""],  # E2
            [0.0, 1.0, 64, 1, 88, ""],  # E4
            [1.0, 1.0, 66, 1, 86, ""],  # F#4
            [2.0, 1.0, 67, 1, 84, ""],  # G4
            [3.0, 1.0, 71, 1, 90, ""],  # B4
            [4.0, 1.0, 40, 0, 72, ""],  # E2
        ]
        vf_key, key_sig, spelled = transcribe.infer_key_and_spellings(em_notes, vf_key="Em")
        self.assertEqual(vf_key, "Em")
        self.assertEqual(key_sig, "E minor")
        fsharp = [n for n in spelled if n[2] == 66][0]
        self.assertEqual(fsharp[5], "F#4")
        for n in spelled:
            self.assertRegex(n[5], SPELLING_RE)
            self.assertEqual(verify.spelling_to_midi(n[5]), n[2])

        # Flat key: G minor (Bb, Eb), also tests auto-inference
        gm_notes = [
            [0.0, 1.0, 43, 0, 72, ""],  # G2
            [0.0, 1.0, 67, 1, 88, ""],  # G4
            [1.0, 1.0, 70, 1, 90, ""],  # Bb4
            [2.0, 1.0, 74, 1, 86, ""],  # D5
            [3.0, 1.0, 75, 1, 84, ""],  # Eb5
            [4.0, 1.0, 43, 0, 74, ""],  # G2
            [4.0, 1.0, 67, 1, 92, ""],  # G4
        ]
        vf_key_g, key_sig_g, spelled_g = transcribe.infer_key_and_spellings(gm_notes)
        self.assertIn(vf_key_g, verify.KEY_ACCIDENTALS)
        self.assertEqual(vf_key_g, "Gm")
        self.assertEqual(key_sig_g, "G minor")
        bb = [n for n in spelled_g if n[2] == 70][0]
        eb = [n for n in spelled_g if n[2] == 75][0]
        self.assertEqual(bb[5], "Bb4")
        self.assertEqual(eb[5], "Eb5")
        for n in spelled_g:
            self.assertRegex(n[5], SPELLING_RE)
            self.assertEqual(verify.spelling_to_midi(n[5]), n[2])

        # Unsupported key raises ValueError
        with self.assertRaises(ValueError):
            transcribe.infer_key_and_spellings(em_notes, vf_key="F#")

    def test_6_bar_aligned_chords_and_clash_free_pedals_across_meters(self):
        for time_sig, expected_bpb in [("4/4", 4.0), ("3/4", 3.0), ("6/8", 3.0), ("3/8", 1.5)]:
            _, _, bpb = verify.parse_time_sig(time_sig)
            self.assertAlmostEqual(bpb, expected_bpb)
            bars = 4
            max_beat = bars * bpb
            # Alternating C major (bar 0,2) and G major (bar 1,3)
            notes = []
            for bar in range(bars):
                b0 = bar * bpb
                if bar % 2 == 0:
                    pitches = [(48, 0), (60, 1), (64, 1), (67, 1)]
                else:
                    pitches = [(43, 0), (59, 1), (62, 1), (67, 1)]
                for p, h in pitches:
                    notes.append([round(b0, 4), round(bpb * 0.8, 4), p, h, 80, ""])
            chords = transcribe.infer_bar_chords(notes, bars=bars, beats_per_bar=bpb, vf_key="C")
            self.assertEqual(len(chords), bars)
            for idx, c in enumerate(chords):
                self.assertAlmostEqual(c["beat"], idx * bpb, places=4)

            # Dirty pedals: cross chord changes, overlap each other, include tiny <0.35s, and exceed max_beat
            raw_pedals = [
                {"start": 0.0, "end": max_beat + 2.0},
                {"start": 0.2, "end": 0.4},
                {"start": bpb - 0.05, "end": bpb + 0.10},
            ]
            pedals = transcribe.build_clash_free_pedals(raw_pedals, chords, bars=bars, beats_per_bar=bpb)
            self.assertTrue(len(pedals) > 0)
            change_beats = [chords[i]["beat"] for i in range(1, len(chords)) if chords[i]["label"] != chords[i - 1]["label"]]
            for i, p in enumerate(pedals):
                self.assertGreaterEqual(p["start"], 0.0)
                self.assertLessEqual(p["end"], max_beat + 1e-6)
                self.assertGreaterEqual(p["end"] - p["start"], 0.35 - 1e-6)
                if i > 0:
                    self.assertGreaterEqual(p["start"], pedals[i - 1]["end"] - 1e-6)
                for cb in change_beats:
                    # Must maintain >= 0.08 beat buffer around every chord change
                    self.assertFalse(p["start"] < cb + 0.08 - 1e-6 and p["end"] > cb - 0.08 + 1e-6)

    def test_7_calibrated_cosine_eased_tempo_map(self):
        max_beat = 32.0
        # Include collinear redundant points and out-of-range BPMs
        waypoints = [
            [0.0, 80.0],
            [4.0, 80.0],   # redundant flat
            [8.0, 80.0],   # corner
            [16.0, 120.0],
            [24.0, 100.0],
            [32.0, 450.0],  # clamped to 300
        ]
        target_dur = 21.5
        calibrated = transcribe.calibrate_tempo_map(waypoints, max_beat=max_beat, target_duration_sec=target_dur)
        self.assertTrue(len(calibrated) >= 2)
        for i, (b, bpm) in enumerate(calibrated):
            self.assertGreaterEqual(b, 0.0)
            self.assertLessEqual(b, max_beat + 1e-6)
            self.assertGreaterEqual(bpm, 24.0)
            self.assertLessEqual(bpm, 300.0)
            if i > 0:
                self.assertGreater(b, calibrated[i - 1][0])
        actual_dur = verify.integrate_duration_seconds(calibrated, max_beat=max_beat)
        self.assertLessEqual(abs(actual_dur - target_dur), 0.1)

        # Purely flat waypoints should prune collinear interior points
        flat = [[0.0, 100.0], [4.0, 100.0], [8.0, 100.0], [16.0, 100.0]]
        pruned = transcribe.calibrate_tempo_map(flat, max_beat=16.0)
        self.assertLess(len(pruned), len(flat))

    def test_8_phrase_dynamics_and_velocity_balance(self):
        notes = []
        # Quiet bars 0..3, loud bars 4..7, initially flat/inverted velocities
        for bar in range(8):
            b0 = bar * 4.0
            v_lh = 75 if bar < 4 else 90
            v_rh = 65 if bar < 4 else 80  # initially RH <= LH
            notes.append([b0, 1.5, 48, 0, v_lh, "C3"])
            notes.append([b0, 1.5, 67, 1, v_rh, "G4"])
        balanced = transcribe.balance_velocities(notes)
        vels = [n[4] for n in balanced]
        lh_avg = sum(n[4] for n in balanced if n[3] == 0) / sum(1 for n in balanced if n[3] == 0)
        rh_avg = sum(n[4] for n in balanced if n[3] == 1) / sum(1 for n in balanced if n[3] == 1)
        self.assertGreaterEqual(max(vels) - min(vels), 30)
        self.assertGreater(rh_avg, lh_avg)

        dyn = transcribe.build_dynamics(balanced, bars=8, beats_per_bar=4.0)
        self.assertTrue(len(dyn) >= 1)
        for i, d in enumerate(dyn):
            self.assertGreaterEqual(d["beat"], 0.0)
            self.assertLess(d["beat"], 32.0)
            self.assertTrue(isinstance(d["mark"], str) and len(d["mark"].strip()) > 0)
            self.assertTrue(isinstance(d["touch"], str) and len(d["touch"].strip()) > 0)
            if i > 0:
                self.assertGreater(d["beat"], dyn[i - 1]["beat"])

    def test_9_touchup_mode_fixes_dirty_json_without_simplifying(self):
        dirty = {
            "slug": "dirty-fixture",
            "title": "Dirty Fixture",
            "bpm": 96.0,
            "bars": 4,
            "timeSig": "4/4",
            # Missing vfKey, keySig, tempoMap, dynamics, spellings; has overlaps, split chords, pedal clashes, flat vel
            "chords": [
                {"beat": 0.0, "label": "Em"},
                {"beat": 4.0, "label": "C"},
                {"beat": 8.0, "label": "G"},
                {"beat": 12.0, "label": "D"},
            ],
            "pedals": [
                {"start": 0.0, "end": 6.0},   # clashes across bar 1 chord change at 4.0
                {"start": 5.5, "end": 13.0},  # overlaps previous and clashes at 8.0 and 12.0
            ],
            "notes": [
                # Bar 0 (Em) - micro-staggered chord + same-pitch overlap
                [0.0, 2.5, 40, 0, 75, ""],
                [0.03, 2.5, 47, 0, 75, ""],
                [0.0, 2.5, 64, 1, 75, ""],
                [0.04, 2.5, 67, 1, 75, ""],
                [0.0, 2.5, 71, 1, 75, ""],
                [2.0, 2.5, 40, 0, 75, ""],
                [2.0, 2.5, 64, 1, 75, ""],
                [2.0, 2.5, 66, 1, 75, ""],  # F#4
                # Bar 1 (C)
                [4.0, 3.5, 48, 0, 75, ""],
                [4.0, 3.5, 55, 0, 75, ""],
                [4.0, 3.5, 64, 1, 75, ""],
                [4.0, 3.5, 72, 1, 75, ""],
                # Bar 2 (G)
                [8.0, 3.5, 43, 0, 75, ""],
                [8.0, 3.5, 50, 0, 75, ""],
                [8.0, 3.5, 67, 1, 75, ""],
                [8.0, 3.5, 71, 1, 75, ""],
                # Bar 3 (D)
                [12.0, 4.5, 50, 0, 75, ""],  # exceeds max_beat 16.0
                [12.0, 4.5, 66, 1, 75, ""],
                [12.0, 4.5, 69, 1, 75, ""],
                [12.0, 4.5, 74, 1, 75, ""],
            ],
        }
        original_note_count = len(dirty["notes"])
        fixed = transcribe.touchup_score(dirty, vf_key="Em")
        # Must NOT drop voices/chords
        self.assertEqual(len(fixed["notes"]), original_note_count)
        self.assertEqual(fixed["vfKey"], "Em")
        self.assertEqual(fixed["keySig"], "E minor")
        report = verify.verify_score(fixed)
        self.assertTrue(report["ok"], f"touchup output failed verify_score: {report['errors']}")

        # Also test CLI touch-up end-to-end with stdlib-only invocation
        with tempfile.TemporaryDirectory() as tmp:
            in_path = os.path.join(tmp, "dirty.json")
            out_path = os.path.join(tmp, "clean.json")
            with open(in_path, "w") as f:
                json.dump(dirty, f)
            proc = subprocess.run(
                [sys.executable, os.path.join(SCRIPT_DIR, "transcribe.py"), in_path, "--key", "Em", "--out", out_path],
                capture_output=True,
                text=True,
            )
            self.assertEqual(proc.returncode, 0, f"CLI failed:\nSTDOUT:{proc.stdout}\nSTDERR:{proc.stderr}")
            with open(out_path) as f:
                out_data = json.load(f)
            self.assertTrue(verify.verify_score(out_data)["ok"])


class TestVerifier(unittest.TestCase):
    def test_10_clean_score_passes_and_all_defects_fail(self):
        clean = make_clean_score()
        res = verify.verify_score(clean)
        self.assertTrue(res["ok"], f"clean score failed: {res['errors']}")

        # Each mutator injects one specific defect and expects verify_score to fail
        cases = []

        # 1. same-pitch overlap
        s = copy.deepcopy(clean)
        s["notes"].append([0.0, 3.0, 67, 1, 90, "G4"])
        s["notes"].append([2.0, 1.0, 67, 1, 92, "G4"])
        cases.append(("same_pitch_overlap", s, {}))

        # 2a. same-hand overlap (default mode)
        s = copy.deepcopy(clean)
        s["notes"][3][1] = 3.0  # beat 0 RH note held past beat 2 onset
        cases.append(("same_hand_overlap", s, {}))

        # 2b. active stretch > 12st under allow_polyphonic_hold
        s = copy.deepcopy(clean)
        s["notes"][3] = [0.0, 3.0, 62, 1, 90, "D4"]
        s["notes"][4] = [2.0, 1.5, 79, 1, 94, "G5"]  # 17st active stretch while D4 held
        cases.append(("active_stretch", s, {"allow_polyphonic_hold": True}))

        # 3. simultaneous span > 12st
        s = copy.deepcopy(clean)
        s["notes"].append([0.0, 1.0, 84, 1, 95, "C6"])  # RH has 67 and 84 = 17st
        cases.append(("simultaneous_span", s, {}))

        # 4. hand crossing
        s = copy.deepcopy(clean)
        s["notes"].append([0.0, 1.0, 70, 0, 60, "Bb4"])  # LH 70 >= RH 67
        cases.append(("hand_crossing", s, {}))

        # 5. micro-staggered split chord (< 0.08b)
        s = copy.deepcopy(clean)
        s["notes"].append([0.04, 1.0, 72, 1, 88, "C5"])
        cases.append(("micro_stagger", s, {}))

        # 6. pedal overlap
        s = copy.deepcopy(clean)
        s["pedals"][1]["start"] = s["pedals"][0]["end"] - 0.5
        cases.append(("pedal_overlap", s, {}))

        # 7. pedal chord-change clash
        s = copy.deepcopy(clean)
        s["pedals"][0]["end"] = 4.5  # crosses chord change at 4.0
        s["pedals"][1]["start"] = 4.6
        cases.append(("pedal_clash", s, {}))

        # 8a. missing pitch spelling
        s = copy.deepcopy(clean)
        s["notes"][0][5] = ""
        cases.append(("missing_spelling", s, {}))

        # 8b. mismatched pitch spelling
        s = copy.deepcopy(clean)
        s["notes"][0][5] = "C4"  # note midi is 43 (G2), not 60
        cases.append(("mismatched_spelling", s, {}))

        # 9. unsupported vfKey
        s = copy.deepcopy(clean)
        s["vfKey"] = "F#"
        cases.append(("unsupported_vfkey", s, {}))

        # 10a. non-monotonic tempoMap
        s = copy.deepcopy(clean)
        s["tempoMap"] = [[0.0, 100.0], [8.0, 105.0], [4.0, 98.0], [16.0, 100.0]]
        cases.append(("non_monotonic_tempomap", s, {}))

        # 10b. out-of-range tempoMap BPM
        s = copy.deepcopy(clean)
        s["tempoMap"] = [[0.0, 100.0], [8.0, 350.0], [16.0, 100.0]]
        cases.append(("out_of_range_tempomap", s, {}))

        # 11a. out-of-order chords
        s = copy.deepcopy(clean)
        s["chords"][1], s["chords"][2] = s["chords"][2], s["chords"][1]
        cases.append(("out_of_order_chords", s, {}))

        # 11b. off-downbeat chords
        s = copy.deepcopy(clean)
        s["chords"][1]["beat"] = 5.5
        cases.append(("off_downbeat_chords", s, {}))

        # 12. missing dynamics
        s = copy.deepcopy(clean)
        s["dynamics"] = []
        cases.append(("missing_dynamics", s, {}))

        # 13. narrow velocity range (< 30)
        s = copy.deepcopy(clean)
        for n in s["notes"]:
            n[4] = 85 if n[3] == 1 else 75  # range = 10 < 30
        cases.append(("narrow_velocity_range", s, {}))

        # 14. RH avg velocity <= LH avg velocity
        s = copy.deepcopy(clean)
        for n in s["notes"]:
            n[4] = 60 if n[3] == 1 else 100
        cases.append(("rh_le_lh_velocity", s, {}))

        for name, score, kwargs in cases:
            with self.subTest(defect=name):
                r = verify.verify_score(score, **kwargs)
                self.assertFalse(r["ok"], f"Expected defect '{name}' to fail verify_score")
                self.assertTrue(len(r["errors"]) > 0, f"Expected non-empty errors for '{name}'")

        # CLI exit code check: 0 on clean, non-zero on dirty
        with tempfile.TemporaryDirectory() as tmp:
            clean_p = os.path.join(tmp, "clean.json")
            dirty_p = os.path.join(tmp, "dirty.json")
            with open(clean_p, "w") as f:
                json.dump(clean, f)
            bad = copy.deepcopy(clean)
            bad["vfKey"] = "InvalidKey"
            with open(dirty_p, "w") as f:
                json.dump(bad, f)
            p_ok = subprocess.run([sys.executable, os.path.join(SCRIPT_DIR, "verify.py"), clean_p], capture_output=True, text=True)
            self.assertEqual(p_ok.returncode, 0, p_ok.stdout + p_ok.stderr)
            p_bad = subprocess.run([sys.executable, os.path.join(SCRIPT_DIR, "verify.py"), dirty_p], capture_output=True, text=True)
            self.assertNotEqual(p_bad.returncode, 0)

    def test_11_multi_meter_and_multi_key_maps(self):
        # 4 bars: bars 1..2 in 4/4 (beats 0, 4; total 8), bars 3..4 in 3/4 (beats 8, 11; total 14)
        score = {
            "slug": "test-multi-meter",
            "title": "Test Multi Meter",
            "artist": "Test Artist",
            "folder": "Film & Anime",
            "instrument": "piano",
            "source": "Test",
            "keySig": "C major -> F# minor",
            "vfKey": "C",
            "timeSig": "4/4",
            "timeSigMap": [
                {"bar": 1, "timeSig": "4/4"},
                {"bar": 3, "timeSig": "3/4"},
            ],
            "keySigMap": [
                {"bar": 1, "vfKey": "C", "keySig": "C major"},
                {"bar": 3, "vfKey": "F#m", "keySig": "F# minor"},
            ],
            "bpm": 100.0,
            "bars": 4,
            "tempoMap": [[0.0, 100.0], [8.0, 92.0], [14.0, 88.0]],
            "dynamics": [
                {"beat": 0.0, "mark": "mf", "touch": "Crisp opening"},
                {"beat": 8.0, "mark": "p", "touch": "Lyrical waltz"},
            ],
            "chords": [
                {"beat": 0.0, "label": "C"},
                {"beat": 4.0, "label": "G"},
                {"beat": 8.0, "label": "F#m"},
                {"beat": 11.0, "label": "C#7"},
            ],
            "pedals": [
                {"start": 8.1, "end": 10.9},
                {"start": 11.1, "end": 13.9},
            ],
            "notes": [
                # Bar 1 (4/4, C): beat 0..4
                [0.0, 1.5, 48, 0, 58, "C3"],
                [0.0, 1.5, 64, 1, 90, "E4"],
                [2.0, 1.5, 55, 0, 60, "G3"],
                [2.0, 1.5, 67, 1, 94, "G4"],
                # Bar 2 (4/4, G): beat 4..8
                [4.0, 1.5, 43, 0, 56, "G2"],
                [4.0, 1.5, 62, 1, 88, "D4"],
                [6.0, 1.5, 50, 0, 58, "D3"],
                [6.0, 1.5, 71, 1, 92, "B4"],
                # Bar 3 (3/4, F#m): beat 8..11
                [8.0, 1.0, 42, 0, 52, "F#2"],
                [8.0, 1.0, 66, 1, 84, "F#4"],
                [9.5, 1.0, 54, 0, 54, "F#3"],
                [9.5, 1.0, 69, 1, 86, "A4"],
                # Bar 4 (3/4, C#7 with E# leading tone): beat 11..14
                [11.0, 1.0, 49, 0, 50, "C#3"],
                [11.0, 1.0, 65, 1, 88, "E#4"],
                [12.5, 1.0, 56, 0, 52, "G#3"],
                [12.5, 1.0, 73, 1, 96, "C#5"],
            ],
        }
        ok_res = verify.verify_score(score)
        self.assertTrue(ok_res["ok"], f"valid multi-meter score failed: {ok_res['errors']}")
        self.assertAlmostEqual(ok_res["metrics"]["max_beat"], 14.0, places=4)

        # Misaligned chord across meter boundary (beat 12.0 is not bar 4 start 11.0)
        bad_chord = copy.deepcopy(score)
        bad_chord["chords"][3]["beat"] = 12.0
        res_chord = verify.verify_score(bad_chord)
        self.assertFalse(res_chord["ok"])

        # Invalid timeSigMap entry (decreasing bar)
        bad_ts = copy.deepcopy(score)
        bad_ts["timeSigMap"] = [{"bar": 3, "timeSig": "3/4"}, {"bar": 2, "timeSig": "4/4"}]
        res_ts = verify.verify_score(bad_ts)
        self.assertFalse(res_ts["ok"])

        # Invalid keySigMap entry (unsupported vfKey)
        bad_ks = copy.deepcopy(score)
        bad_ks["keySigMap"] = [{"bar": 1, "vfKey": "C"}, {"bar": 3, "vfKey": "F#"}]
        res_ks = verify.verify_score(bad_ks)
        self.assertFalse(res_ks["ok"])


if __name__ == "__main__":
    unittest.main()
