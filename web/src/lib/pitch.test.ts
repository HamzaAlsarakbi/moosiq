import assert from "node:assert/strict";
import test from "node:test";
import { detectPianoNotesPolyphonic, PolyphonicMicTracker } from "./pitch.ts";

const SAMPLE_RATE = 48000;
const FFT_SIZE = 8192;

// In-place radix-2 Cooley-Tukey FFT (matches Web Audio AnalyserNode Hann-windowed dB output)
function computeFreqDb(samples: Float32Array): { freqDb: Float32Array; rms: number } {
  const N = samples.length;
  const re = new Float32Array(N);
  const im = new Float32Array(N);
  let sumSq = 0;

  for (let i = 0; i < N; i++) {
    sumSq += samples[i] * samples[i];
    // Hann window
    const win = 0.5 * (1 - Math.cos((2 * Math.PI * i) / (N - 1)));
    re[i] = samples[i] * win;
  }
  const rms = Math.sqrt(sumSq / N);

  // Bit-reversal permutation
  for (let i = 1, j = 0; i < N; i++) {
    let bit = N >> 1;
    for (; j & bit; bit >>= 1) j ^= bit;
    j ^= bit;
    if (i < j) {
      const tr = re[i]; re[i] = re[j]; re[j] = tr;
    }
  }

  for (let len = 2; len <= N; len <<= 1) {
    const ang = (-2 * Math.PI) / len;
    const wlenRe = Math.cos(ang);
    const wlenIm = Math.sin(ang);
    for (let i = 0; i < N; i += len) {
      let wRe = 1;
      let wIm = 0;
      const half = len >> 1;
      for (let j = 0; j < half; j++) {
        const uRe = re[i + j];
        const uIm = im[i + j];
        const vRe = re[i + j + half] * wRe - im[i + j + half] * wIm;
        const vIm = re[i + j + half] * wIm + im[i + j + half] * wRe;
        re[i + j] = uRe + vRe;
        im[i + j] = uIm + vIm;
        re[i + j + half] = uRe - vRe;
        im[i + j + half] = uIm - vIm;
        const nRe = wRe * wlenRe - wIm * wlenIm;
        wIm = wRe * wlenIm + wIm * wlenRe;
        wRe = nRe;
      }
    }
  }

  const freqDb = new Float32Array(N / 2);
  const scale = 2 / N;
  for (let k = 0; k < N / 2; k++) {
    const mag = Math.hypot(re[k], im[k]) * scale;
    freqDb[k] = mag > 1e-9 ? 20 * Math.log10(mag) : -180;
  }
  return { freqDb, rms };
}

// Realistic multi-harmonic piano note synthesizer (with piano string inharmonicity + noise floor)
function synthPiano(
  notes: { midi: number; amp?: number; centsOffset?: number }[],
  noiseAmp = 0.002
): Float32Array {
  const buf = new Float32Array(FFT_SIZE);
  const harmProfile = [1.0, 0.58, 0.34, 0.22, 0.14, 0.09, 0.05];
  for (const note of notes) {
    const amp = note.amp ?? 0.25;
    const cents = note.centsOffset ?? 0;
    const f0 = 440 * Math.pow(2, (note.midi - 69 + cents / 100) / 12);
    const B = note.midi < 48 ? 0.00014 : 0.00028;
    // Bass notes on laptop/iPad speakers/mics often have slightly weaker f0 relative to h2/h3
    const f0Scale = note.midi < 42 ? 0.55 : 1.0;
    for (let h = 1; h <= harmProfile.length; h++) {
      const fh = f0 * h * Math.sqrt(1 + B * h * h);
      if (fh > SAMPLE_RATE / 2 - 200) break;
      const ha = amp * harmProfile[h - 1] * (h === 1 ? f0Scale : 1);
      const phase = (note.midi * 0.7 + h * 1.1) % (2 * Math.PI);
      for (let i = 0; i < FFT_SIZE; i++) {
        buf[i] += ha * Math.sin(2 * Math.PI * fh * (i / SAMPLE_RATE) + phase);
      }
    }
  }
  // Deterministic room noise
  let seed = 1337;
  for (let i = 0; i < FFT_SIZE; i++) {
    seed = (seed * 1664525 + 1013904223) >>> 0;
    const r = (seed / 0xffffffff) * 2 - 1;
    buf[i] += r * noiseAmp;
  }
  return buf;
}

test("Single C notes across octaves C2..C6 never misdetect as C#", () => {
  for (const cMidi of [36, 48, 60, 72, 84]) {
    for (const cents of [-16, 0, 16]) {
      const { freqDb, rms } = computeFreqDb(synthPiano([{ midi: cMidi, centsOffset: cents }]));
      const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 28, 92);
      const midis = res.map((n) => n.midi);
      assert.equal(midis[0], cMidi, `Expected C (${cMidi}, ${cents}c), got ${JSON.stringify(midis)}`);
      assert.ok(!midis.includes(cMidi + 1), `Must not falsely detect C# (${cMidi + 1}) for C (${cMidi}): ${JSON.stringify(midis)}`);
    }
  }
});

test("Single C# notes across octaves C#2..C#6 detect accurately", () => {
  for (const csMidi of [37, 49, 61, 73, 85]) {
    const { freqDb, rms } = computeFreqDb(synthPiano([{ midi: csMidi }]));
    const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 28, 92);
    assert.equal(res[0]?.midi, csMidi, `Expected C# (${csMidi}), got ${JSON.stringify(res.map((n) => n.midi))}`);
  }
});

test("Simultaneous 3-note and 4-note chords detect every key (blind, without hints)", () => {
  const chords = [
    { name: "C major triad (C4+E4+G4)", midis: [60, 64, 67] },
    { name: "A minor triad (A3+C4+E4)", midis: [57, 60, 64] },
    { name: "Fmaj7 4-note chord (F3+A3+C4+E4)", midis: [53, 57, 60, 64] },
    { name: "Moonlight Bar 1 (C#2+C#3+G#3)", midis: [37, 49, 56] },
    { name: "Octave + 5th (C3+G3+C4)", midis: [48, 55, 60] },
    { name: "Uneven velocity triad (loud C4 + softer E4 + soft G4)", midis: [60, 64, 67], amps: [0.32, 0.16, 0.13] },
    { name: "Pure octave (C3+C4)", midis: [48, 60], amps: [0.24, 0.24] },
    { name: "Minor 2nd cluster (C4+C#4)", midis: [60, 61], amps: [0.22, 0.22] }
  ];
  for (const c of chords) {
    const synthNotes = c.midis.map((midi, i) => ({ midi, amp: c.amps ? c.amps[i] : 0.22 }));
    const { freqDb, rms } = computeFreqDb(synthPiano(synthNotes));
    const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88, 6);
    const got = new Set(res.map((n) => n.midi));
    for (const m of c.midis) {
      assert.ok(got.has(m), `${c.name}: missing MIDI ${m} in blind detected ${JSON.stringify([...got])}`);
    }
  }
});

test("Single notes do not produce false octave or fifth ghosts", () => {
  for (const m of [48, 55, 60, 64, 67, 72]) {
    const { freqDb, rms } = computeFreqDb(synthPiano([{ midi: m, amp: 0.3 }]));
    const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88, 6);
    assert.deepEqual(res.map((n) => n.midi), [m], `Single note ${m} produced ghosts: ${JSON.stringify(res.map((n) => n.midi))}`);
  }
});

test("Silence and low room noise trigger zero notes", () => {
  const { freqDb, rms } = computeFreqDb(synthPiano([], 0.003));
  const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88);
  assert.deepEqual(res, []);
});

test("PolyphonicMicTracker filters 1-frame spikes and triggers simultaneous chord onsets + re-strikes", () => {
  const tracker = new PolyphonicMicTracker({ minMidi: 33, maxMidi: 88, confirmFrames: 2, retriggerMs: 150 });
  // 1-frame glitch on C#4 -> ignored
  let out = tracker.update([{ midi: 61, score: 1.0, velocity: 90 }], 100);
  assert.deepEqual(out.onsets, []);

  // Chord C4+E4+G4 held for 2 frames -> all 3 fire together on frame 2
  out = tracker.update(
    [{ midi: 60, score: 1.0, velocity: 90 }, { midi: 64, score: 0.9, velocity: 88 }, { midi: 67, score: 0.85, velocity: 86 }],
    116
  );
  assert.deepEqual(out.onsets, []);
  out = tracker.update(
    [{ midi: 60, score: 1.0, velocity: 90 }, { midi: 64, score: 0.9, velocity: 88 }, { midi: 67, score: 0.85, velocity: 86 }],
    132
  );
  assert.deepEqual(out.onsets.map((n) => n.midi).sort((a, b) => a - b), [60, 64, 67]);

  // Sustain decays -> no duplicate triggers
  out = tracker.update([{ midi: 60, score: 0.4, velocity: 70 }], 220);
  assert.deepEqual(out.onsets, []);

  // Re-strike on C4 after >=150ms -> fires fresh onset!
  out = tracker.update([{ midi: 60, score: 0.95, velocity: 92 }], 300);
  assert.deepEqual(out.onsets.map((n) => n.midi), [60]);
});
