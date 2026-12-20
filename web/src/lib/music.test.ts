import assert from "node:assert/strict";
import test from "node:test";
import { beatStepForTimeSig, parseSpellingToVex, parseTimeSig } from "./music.ts";

test("parseTimeSig defaults missing, empty, and malformed values to 4/4", () => {
  const def = { numBeats: 4, beatValue: 4, beatsPerBar: 4, label: "4/4" };
  assert.deepEqual(parseTimeSig(), def);
  assert.deepEqual(parseTimeSig(""), def);
  assert.deepEqual(parseTimeSig("   "), def);
  assert.deepEqual(parseTimeSig("invalid"), def);
  assert.deepEqual(parseTimeSig("0/4"), def);
  assert.deepEqual(parseTimeSig("13/4"), def);
  assert.deepEqual(parseTimeSig("3/5"), def);
  assert.deepEqual(parseTimeSig("3/16"), def);
});

test("parseTimeSig parses 3/4, 4/4, 6/8, and 2/2 accurately", () => {
  assert.deepEqual(parseTimeSig("3/4"), {
    numBeats: 3,
    beatValue: 4,
    beatsPerBar: 3,
    label: "3/4"
  });
  assert.deepEqual(parseTimeSig(" 4 / 4 "), {
    numBeats: 4,
    beatValue: 4,
    beatsPerBar: 4,
    label: "4/4"
  });
  assert.deepEqual(parseTimeSig("6/8"), {
    numBeats: 6,
    beatValue: 8,
    beatsPerBar: 3,
    label: "6/8"
  });
  assert.deepEqual(parseTimeSig("2/2"), {
    numBeats: 2,
    beatValue: 2,
    beatsPerBar: 4,
    label: "2/2"
  });
  assert.deepEqual(parseTimeSig("3/8"), {
    numBeats: 3,
    beatValue: 8,
    beatsPerBar: 1.5,
    label: "3/8"
  });
  assert.deepEqual(parseTimeSig("10/8"), {
    numBeats: 10,
    beatValue: 8,
    beatsPerBar: 5,
    label: "10/8"
  });
});

test("beatStepForTimeSig aligns beat and barline steps across /4, /8, and /2 meters", () => {
  const ts38 = parseTimeSig("3/8");
  assert.equal(beatStepForTimeSig(ts38), 0.5);
  assert.equal(beatStepForTimeSig(ts38) * ts38.numBeats, ts38.beatsPerBar);

  const barlines38: number[] = [];
  const step38 = beatStepForTimeSig(ts38);
  for (let idx = 0; idx <= 9; idx++) {
    if (idx % ts38.numBeats === 0) barlines38.push(idx * step38);
  }
  assert.deepEqual(barlines38, [0, 1.5, 3, 4.5]);

  assert.equal(beatStepForTimeSig(parseTimeSig("4/4")), 1);
  assert.equal(beatStepForTimeSig(parseTimeSig("3/4")), 1);
  assert.equal(beatStepForTimeSig(parseTimeSig("10/8")), 0.5);
  assert.equal(beatStepForTimeSig(parseTimeSig("2/2")), 2);
});

test("parseSpellingToVex preserves microtonal tokens and octaveShift for oud notation", () => {
  const bar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Ed3", 51.5, "", bar, 1), { key: "e/4", drawAcc: "d" });
  assert.deepEqual(parseSpellingToVex("Ed3", 51.5, "", bar, 1), { key: "e/4", drawAcc: null });
});

test("parseSpellingToVex handles flat key Gm accidentals and per-bar state", () => {
  const bar1 = new Map<string, string>();
  // Bb and Eb are in the G minor key signature -> no redundant flat sign
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Gm", bar1), { key: "bb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Eb5", 75, "Gm", bar1), { key: "eb/5", drawAcc: null });
  // F# is outside Gm -> draws sharp, then does not redraw on repeat in same bar
  assert.deepEqual(parseSpellingToVex("F#4", 66, "Gm", bar1), { key: "f#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("F#4", 66, "Gm", bar1), { key: "f#/4", drawAcc: null });
  // B natural and E natural cancel key signature flats -> draw natural
  assert.deepEqual(parseSpellingToVex("B4", 71, "Gm", bar1), { key: "b/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("B4", 71, "Gm", bar1), { key: "b/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("E4", 64, "Gm", bar1), { key: "e/4", drawAcc: "n" });
  // Returning to Bb4 in same bar after B4 natural must redraw flat
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Gm", bar1), { key: "bb/4", drawAcc: "b" });

  // New bar resets accidental state
  const bar2 = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Gm", bar2), { key: "bb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("F#4", 66, "Gm", bar2), { key: "f#/4", drawAcc: "#" });
});

test("parseSpellingToVex uses flat fallback in flat keys when spelling is omitted", () => {
  const bar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("", 70, "Gm", bar), { key: "bb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("", 75, "Gm", bar), { key: "eb/5", drawAcc: null });
});

test("parseSpellingToVex preserves C#m and Am sharp-key behavior", () => {
  const csm = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("C#4", 61, "C#m", csm), { key: "c#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "C#m", csm), { key: "g#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G4", 67, "C#m", csm), { key: "g/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("B#4", 72, "C#m", csm), { key: "b#/4", drawAcc: "#" });

  const am = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("A4", 69, "Am", am), { key: "a/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "Am", am), { key: "g#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("", 61, "Am", am), { key: "c#/4", drawAcc: "#" });
});
