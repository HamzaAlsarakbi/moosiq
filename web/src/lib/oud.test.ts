import assert from "node:assert/strict";
import test from "node:test";
import {
  OUD_COURSES,
  MAQAM_SCALES,
  roundQuarterMidi,
  midiToHz,
  formatQuarterNote,
  resolveOudPosition,
  parseTimeSig
} from "./oud.ts";

test("OUD_COURSES defines standard Arabic 6-course tuning C4 down to C2", () => {
  assert.equal(OUD_COURSES.length, 6);
  assert.deepEqual(
    OUD_COURSES.map((c) => [c.name, c.midi, c.doubled]),
    [
      ["C4", 60, true],
      ["G3", 55, true],
      ["D3", 50, true],
      ["A2", 45, true],
      ["F2", 41, true],
      ["C2", 36, false]
    ]
  );
});

test("roundQuarterMidi and midiToHz handle 24-TET quarter-tones accurately", () => {
  assert.equal(roundQuarterMidi(51.49), 51.5);
  assert.equal(roundQuarterMidi(51.74), 51.5);
  assert.equal(roundQuarterMidi(51.76), 52);
  assert.ok(Math.abs(midiToHz(69) - 440) < 1e-9);
  assert.ok(Math.abs(midiToHz(36) - 65.406391) < 1e-4);
  const ed3Hz = midiToHz(51.5);
  const eb3Hz = midiToHz(51);
  const e3Hz = midiToHz(52);
  assert.ok(ed3Hz > eb3Hz && ed3Hz < e3Hz);
  assert.ok(Math.abs(1200 * Math.log2(ed3Hz / eb3Hz) - 50) < 1e-6);
});

test("formatQuarterNote formats naturals, sharps, flats, half-flats, and half-sharps", () => {
  assert.equal(formatQuarterNote(50, "D3"), "D3");
  assert.equal(formatQuarterNote(54, "F#3"), "F♯3");
  assert.equal(formatQuarterNote(51, "Eb3"), "E♭3");
  assert.equal(formatQuarterNote(51.5, "Ed3"), "E𝄳3");
  assert.equal(formatQuarterNote(58.5, "Bd3"), "B𝄳3");
  assert.equal(formatQuarterNote(66.5, "F+4"), "F𝄲4");
  assert.equal(formatQuarterNote(51.5), "E𝄳3");
  assert.equal(formatQuarterNote(60), "C4");
});

test("resolveOudPosition maps open strings, first-position notes, quarter-tones, preferred courses, and clamps out-of-range", () => {
  // Open strings
  for (const c of OUD_COURSES) {
    const pos = resolveOudPosition(c.midi);
    assert.deepEqual(pos, { courseIndex: c.index, semitones: 0, midi: c.midi });
  }

  // Quarter-tones: Ed3 (51.5) -> D3 course (index 2) at +1.5 semitones
  assert.deepEqual(resolveOudPosition(51.5), { courseIndex: 2, semitones: 1.5, midi: 51.5 });
  // Bd3 (58.5) -> G3 course (index 1) at +3.5 semitones
  assert.deepEqual(resolveOudPosition(58.5), { courseIndex: 1, semitones: 3.5, midi: 58.5 });
  // Ed4 (63.5) -> C4 course (index 0) at +3.5 semitones
  assert.deepEqual(resolveOudPosition(63.5), { courseIndex: 0, semitones: 3.5, midi: 63.5 });

  // Preferred course override: G3 (55) on D3 course (index 2) at +5 semitones
  assert.deepEqual(resolveOudPosition(55, 2), { courseIndex: 2, semitones: 5, midi: 55 });

  // Out-of-range clamping to [36, 72]
  assert.deepEqual(resolveOudPosition(24), { courseIndex: 5, semitones: 0, midi: 36 });
  assert.deepEqual(resolveOudPosition(84), { courseIndex: 0, semitones: 12, midi: 72 });
});

test("parseTimeSig handles 4/4, 2/4, 3/4, 3/8, 10/8, and default fallback", () => {
  assert.deepEqual(parseTimeSig("4/4"), { num: 4, den: 4, beatsPerBar: 4, vexTimeSig: "4/4" });
  assert.deepEqual(parseTimeSig("2/4"), { num: 2, den: 4, beatsPerBar: 2, vexTimeSig: "2/4" });
  assert.deepEqual(parseTimeSig("3/4"), { num: 3, den: 4, beatsPerBar: 3, vexTimeSig: "3/4" });
  assert.deepEqual(parseTimeSig("3/8"), { num: 3, den: 8, beatsPerBar: 1.5, vexTimeSig: "3/8" });
  assert.deepEqual(parseTimeSig("10/8"), { num: 10, den: 8, beatsPerBar: 5, vexTimeSig: "10/8" });
  assert.deepEqual(parseTimeSig(undefined), { num: 4, den: 4, beatsPerBar: 4, vexTimeSig: "4/4" });
  assert.deepEqual(parseTimeSig("invalid"), { num: 4, den: 4, beatsPerBar: 4, vexTimeSig: "4/4" });
});

test("MAQAM_SCALES includes Bayati, Rast, Sikah, Hijaz, and Nahawand", () => {
  for (const key of ["Bayati (D)", "Rast (C)", "Sikah (E𝄳)", "Hijaz (D)", "Nahawand (C)"]) {
    assert.ok(MAQAM_SCALES[key], `Missing maqam definition for ${key}`);
    assert.ok(MAQAM_SCALES[key].pcs.length >= 7);
  }
  assert.ok(MAQAM_SCALES["Bayati (D)"].quarterPcs.includes(3.5));
  assert.ok(MAQAM_SCALES["Rast (C)"].quarterPcs.includes(10.5));
});
