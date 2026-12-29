import assert from "node:assert/strict";
import test from "node:test";
import {
  resolveKeyAccidental,
  parseSpellingToVex,
  decomposeRestDurations,
  durToVex
} from "./sheet.ts";

test("resolveKeyAccidental covers standard sharp, flat, and neutral key signatures", () => {
  assert.equal(resolveKeyAccidental("C", "f"), "");
  assert.equal(resolveKeyAccidental("Am", "g"), "");
  assert.equal(resolveKeyAccidental("G", "f"), "#");
  assert.equal(resolveKeyAccidental("G", "c"), "");
  assert.equal(resolveKeyAccidental("D", "f"), "#");
  assert.equal(resolveKeyAccidental("D", "c"), "#");
  assert.equal(resolveKeyAccidental("A", "f"), "#");
  assert.equal(resolveKeyAccidental("A", "c"), "#");
  assert.equal(resolveKeyAccidental("A", "g"), "#");
  assert.equal(resolveKeyAccidental("A", "d"), "");
  assert.equal(resolveKeyAccidental("C#m", "d"), "#");
  assert.equal(resolveKeyAccidental("F", "b"), "b");
  assert.equal(resolveKeyAccidental("F", "e"), "");
  assert.equal(resolveKeyAccidental("Bb", "b"), "b");
  assert.equal(resolveKeyAccidental("Bb", "e"), "b");
  assert.equal(resolveKeyAccidental("Eb", "a"), "b");
  assert.equal(resolveKeyAccidental("Dm", "b"), "b");
  assert.equal(resolveKeyAccidental("Gm", "e"), "b");
  assert.equal(resolveKeyAccidental("Cm", "a"), "b");
  assert.equal(resolveKeyAccidental("Unknown", "f"), "");
});

test("parseSpellingToVex tracks sharp keys, flat keys, naturals, and per-bar accidental state", () => {
  // A major (F#, C#, G# in key sig)
  const aBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("C#5", 73, "A", aBar), { key: "c#/5", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("F#4", 66, "A", aBar), { key: "f#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "A", aBar), { key: "g#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G4", 67, "A", aBar), { key: "g/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("G4", 67, "A", aBar), { key: "g/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "A", aBar), { key: "g#/4", drawAcc: "#" });

  // G major (F# in key sig)
  const gBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("F#4", 66, "G", gBar), { key: "f#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("F4", 65, "G", gBar), { key: "f/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("F4", 65, "G", gBar), { key: "f/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("F#4", 66, "G", gBar), { key: "f#/4", drawAcc: "#" });

  // F major (Bb in key sig)
  const fBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb3", 58, "F", fBar), { key: "bb/3", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("B3", 59, "F", fBar), { key: "b/3", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("Bb3", 58, "F", fBar), { key: "bb/3", drawAcc: "b" });

  // A minor harmonic leading tone G# and natural cancellation
  const amBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("G#4", 68, "Am", amBar), { key: "g#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("G4", 67, "Am", amBar), { key: "g/4", drawAcc: "n" });

  // D minor (Bb in key sig, C# raised leading tone)
  const dmBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb3", 58, "Dm", dmBar), { key: "bb/3", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("C#4", 61, "Dm", dmBar), { key: "c#/4", drawAcc: "#" });

  // C minor (Bb, Eb, Ab in key sig; B natural harmonic-minor leading tone and same-bar Bb restoration)
  const cmBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb3", 58, "Cm", cmBar), { key: "bb/3", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Eb4", 63, "Cm", cmBar), { key: "eb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Ab4", 68, "Cm", cmBar), { key: "ab/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("B3", 59, "Cm", cmBar), { key: "b/3", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("B3", 59, "Cm", cmBar), { key: "b/3", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("B4", 71, "Cm", cmBar), { key: "b/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("Bb3", 58, "Cm", cmBar), { key: "bb/3", drawAcc: "b" });
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Cm", cmBar), { key: "bb/4", drawAcc: "b" });

  // Microtonal oud spelling remains compatible
  const oudBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Ed3", 51.5, "", oudBar, 1), { key: "e/4", drawAcc: "d" });
});

test("decomposeRestDurations splits leading bar gaps into standard VexFlow rests", () => {
  assert.deepEqual(decomposeRestDurations(0), []);
  assert.deepEqual(decomposeRestDurations(0.1), []);
  assert.deepEqual(decomposeRestDurations(0.25), ["16r"]);
  assert.deepEqual(decomposeRestDurations(0.5), ["8r"]);
  assert.deepEqual(decomposeRestDurations(1), ["qr"]);
  assert.deepEqual(decomposeRestDurations(1.5), ["qr", "8r"]);
  assert.deepEqual(decomposeRestDurations(2), ["hr"]);
  assert.deepEqual(decomposeRestDurations(2.5), ["hr", "8r"]);
  assert.deepEqual(decomposeRestDurations(3), ["hr", "qr"]);
  assert.deepEqual(decomposeRestDurations(3.5), ["hr", "qr", "8r"]);
});

test("durToVex maps 32nd notes, 16th notes, triplets, and standard durations", () => {
  assert.deepEqual(durToVex(0.125), { d: "32", dots: 0, triplet: false });
  assert.deepEqual(durToVex(0.1667), { d: "32", dots: 0, triplet: false });
  assert.deepEqual(durToVex(0.25), { d: "16", dots: 0, triplet: false });
  assert.deepEqual(durToVex(1 / 3), { d: "8", dots: 0, triplet: true });
  assert.deepEqual(durToVex(1 / 3, false), { d: "16", dots: 0, triplet: false });
  assert.deepEqual(durToVex(0.5), { d: "8", dots: 0, triplet: false });
  assert.deepEqual(durToVex(0.75), { d: "8d", dots: 1, triplet: false });
  assert.deepEqual(durToVex(1.0), { d: "q", dots: 0, triplet: false });
  assert.deepEqual(durToVex(1.5), { d: "qd", dots: 1, triplet: false });
});

test("parseSpellingToVex resolves C major and F# minor accidentals including E# leading tones", () => {
  // Bar in C major (no key signature accidentals)
  const cBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("F4", 65, "C", cBar), { key: "f/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "C", cBar), { key: "g#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("G4", 67, "C", cBar), { key: "g/4", drawAcc: "n" });

  // Bar in F# minor (F#, C#, G# in key signature)
  const fsmBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("F#4", 66, "F#m", fsmBar), { key: "f#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("C#5", 73, "F#m", fsmBar), { key: "c#/5", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("G#4", 68, "F#m", fsmBar), { key: "g#/4", drawAcc: null });
  // E# leading tone on C#7 draws a sharp, then suppresses duplicate in same bar
  assert.deepEqual(parseSpellingToVex("E#4", 65, "F#m", fsmBar), { key: "e#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("E#4", 65, "F#m", fsmBar), { key: "e#/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("E#5", 77, "F#m", fsmBar), { key: "e#/5", drawAcc: "#" });
  // E natural after E#4 cancels with natural
  assert.deepEqual(parseSpellingToVex("E4", 64, "F#m", fsmBar), { key: "e/4", drawAcc: "n" });

  // New bar resets accidental state back to F#m key signature
  const fsmNextBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("E#4", 65, "F#m", fsmNextBar), { key: "e#/4", drawAcc: "#" });
  assert.deepEqual(parseSpellingToVex("E4", 64, "F#m", fsmNextBar), { key: "e/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("F#4", 66, "F#m", fsmNextBar), { key: "f#/4", drawAcc: null });
});

test("parseSpellingToVex resolves C minor key signature, leading tone B natural, melodic A natural, and bar resets", () => {
  const cmBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Cm", cmBar), { key: "bb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Eb4", 63, "Cm", cmBar), { key: "eb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Ab4", 68, "Cm", cmBar), { key: "ab/4", drawAcc: null });

  // Raised leading tone B natural and melodic A natural draw naturals and suppress duplicates in the same bar
  assert.deepEqual(parseSpellingToVex("B4", 71, "Cm", cmBar), { key: "b/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("B4", 71, "Cm", cmBar), { key: "b/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("A4", 69, "Cm", cmBar), { key: "a/4", drawAcc: "n" });
  assert.deepEqual(parseSpellingToVex("A4", 69, "Cm", cmBar), { key: "a/4", drawAcc: null });

  // Returning to Bb and Ab within the same bar draws flat accidentals
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Cm", cmBar), { key: "bb/4", drawAcc: "b" });
  assert.deepEqual(parseSpellingToVex("Ab4", 68, "Cm", cmBar), { key: "ab/4", drawAcc: "b" });

  // New bar resets accidental state back to Cm key signature
  const cmNextBar = new Map<string, string>();
  assert.deepEqual(parseSpellingToVex("Bb4", 70, "Cm", cmNextBar), { key: "bb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Eb4", 63, "Cm", cmNextBar), { key: "eb/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("Ab4", 68, "Cm", cmNextBar), { key: "ab/4", drawAcc: null });
  assert.deepEqual(parseSpellingToVex("B4", 71, "Cm", cmNextBar), { key: "b/4", drawAcc: "n" });
});
