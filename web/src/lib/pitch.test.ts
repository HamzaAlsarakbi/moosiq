import assert from "node:assert/strict";
import test from "node:test";
import { detectOudNotesQuarterTone, detectPianoNotesPolyphonic, PolyphonicMicTracker } from "./pitch.ts";

const SAMPLE_RATE = 48000;
const FFT_SIZE = 8192;

// In-place radix-2 Cooley-Tukey FFT with Blackman window (matches Web Audio AnalyserNode exactly)
function computeFreqDb(samples: Float32Array): { freqDb: Float32Array; rms: number } {
  const N = samples.length;
  const re = new Float32Array(N);
  const im = new Float32Array(N);
  let sumSq = 0;

  for (let i = 0; i < N; i++) {
    sumSq += samples[i] * samples[i];
    const x = i / N;
    const win = 0.42 - 0.5 * Math.cos(2 * Math.PI * x) + 0.08 * Math.cos(4 * Math.PI * x);
    re[i] = samples[i] * win;
  }
  const rms = Math.sqrt(sumSq / N);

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
  const scale = 1 / N;
  for (let k = 0; k < N / 2; k++) {
    const mag = Math.hypot(re[k], im[k]) * scale;
    freqDb[k] = mag > 1e-9 ? 20 * Math.log10(mag) : -180;
  }
  return { freqDb, rms };
}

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
  let seed = 1337;
  for (let i = 0; i < FFT_SIZE; i++) {
    seed = (seed * 1664525 + 1013904223) >>> 0;
    const r = (seed / 0xffffffff) * 2 - 1;
    buf[i] += r * noiseAmp;
  }
  return buf;
}

function addKeyThump(src: Float32Array, thumpAmp = 0.75): Float32Array {
  const out = new Float32Array(FFT_SIZE);
  let seed = 42;
  let lp = 0;
  for (let i = 0; i < FFT_SIZE; i++) {
    seed = (seed * 1664525 + 1013904223) >>> 0;
    lp = lp * 0.975 + ((seed / 0xffffffff) * 2 - 1) * 0.025;
    const tSec = i / SAMPLE_RATE;
    const env = Math.exp(-Math.pow((tSec - 0.04) / 0.025, 2));
    const knock = Math.sin(2 * Math.PI * 112 * tSec) * Math.exp(-tSec * 45) * 0.35;
    out[i] = (src[i] || 0) + (lp * 6.0 + knock) * env * thumpAmp;
  }
  return out;
}

function synthVoiceFrame(frameIdx: number, glide = 0.35): Float32Array {
  const buf = new Float32Array(FFT_SIZE);
  const t0 = frameIdx * 0.016;
  let seed = 900 + frameIdx;
  for (let i = 0; i < FFT_SIZE; i++) {
    const t = t0 + i / SAMPLE_RATE;
    const f0 = 130.8 * Math.pow(2, glide * t + 0.025 * Math.sin(2 * Math.PI * 5.5 * t));
    let v = 0;
    const formants = [0.7, 1.0, 0.8, 0.45, 0.75, 0.5, 0.3];
    for (let h = 1; h <= formants.length; h++) {
      v += formants[h - 1] * Math.sin(2 * Math.PI * f0 * h * t);
    }
    seed = (seed * 1664525 + 1013904223) >>> 0;
    buf[i] = v * 0.08 + ((seed / 0xffffffff) * 2 - 1) * 0.02;
  }
  return buf;
}

test("Single C notes across octaves C2..C6 never misdetect as C#", () => {
  for (const cMidi of [36, 48, 60, 72, 84]) {
    for (const cents of [-14, 0, 14]) {
      const { freqDb, rms } = computeFreqDb(synthPiano([{ midi: cMidi, centsOffset: cents }]));
      const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 28, 92);
      const midis = res.map((n) => n.midi);
      assert.equal(midis[0], cMidi, `Expected C (${cMidi}, ${cents}c), got ${JSON.stringify(midis)}`);
      assert.ok(!midis.includes(cMidi + 1), `Must not detect C# for C (${cMidi}): ${JSON.stringify(midis)}`);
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

test("Simultaneous 3-note and 4-note chords detect every key", () => {
  const chords = [
    { name: "C major triad (C4+E4+G4)", midis: [60, 64, 67] },
    { name: "A minor triad (A3+C4+E4)", midis: [57, 60, 64] },
    { name: "Fmaj7 4-note chord (F3+A3+C4+E4)", midis: [53, 57, 60, 64] },
    { name: "Moonlight Bar 1 (C#2+C#3+G#3)", midis: [37, 49, 56] },
    { name: "Uneven velocity triad (C4+E4+G4)", midis: [60, 64, 67], amps: [0.32, 0.16, 0.13] },
    { name: "Minor 2nd cluster (C4+C#4)", midis: [60, 61], amps: [0.22, 0.22] }
  ];
  for (const c of chords) {
    const synthNotes = c.midis.map((midi, i) => ({ midi, amp: c.amps ? c.amps[i] : 0.22 }));
    const { freqDb, rms } = computeFreqDb(synthPiano(synthNotes));
    const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88, 6);
    const got = new Set(res.map((n) => n.midi));
    for (const m of c.midis) {
      assert.ok(got.has(m), `${c.name}: missing MIDI ${m} in detected ${JSON.stringify([...got])}`);
    }
  }
});

test("Single notes do not produce false octave or twelfth ghosts", () => {
  for (const m of [48, 55, 60, 64, 67, 72]) {
    const { freqDb, rms } = computeFreqDb(synthPiano([{ midi: m, amp: 0.3 }]));
    const res = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88, 6);
    assert.deepEqual(res.map((n) => n.midi), [m], `Single note ${m} produced ghosts: ${JSON.stringify(res.map((n) => n.midi))}`);
  }
});

test("Mechanical key-thumps and C5 + loud key-thump do not trigger false bass notes", () => {
  const pureThump = computeFreqDb(addKeyThump(new Float32Array(FFT_SIZE), 0.85));
  assert.deepEqual(detectPianoNotesPolyphonic(pureThump.freqDb, pureThump.rms, SAMPLE_RATE, FFT_SIZE, 33, 88), []);

  const c5Thump = computeFreqDb(addKeyThump(synthPiano([{ midi: 72, amp: 0.25 }]), 0.75));
  const res = detectPianoNotesPolyphonic(c5Thump.freqDb, c5Thump.rms, SAMPLE_RATE, FFT_SIZE, 33, 88);
  assert.deepEqual(res.map((n) => n.midi), [72], `Expected only C5(72), got ${JSON.stringify(res.map((n) => n.midi))}`);
});

test("Human speaking voice (gliding and vibrato) triggers zero piano notes", () => {
  for (const glide of [0.35, 0.0]) {
    const tracker = new PolyphonicMicTracker({ minMidi: 33, maxMidi: 88 });
    const fired: number[] = [];
    for (let f = 0; f < 15; f++) {
      const { freqDb, rms } = computeFreqDb(synthVoiceFrame(f, glide));
      const det = detectPianoNotesPolyphonic(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 33, 88);
      const { onsets } = tracker.update(det, 1000 + f * 16);
      for (const o of onsets) fired.push(o.midi);
    }
    assert.deepEqual(fired, [], `Voice (glide=${glide}) falsely triggered: ${JSON.stringify(fired)}`);
  }
});

test("PolyphonicMicTracker filters 1-frame spikes and triggers simultaneous chord onsets + re-strikes", () => {
  const tracker = new PolyphonicMicTracker({ minMidi: 33, maxMidi: 88, confirmFrames: 3, retriggerMs: 150 });
  let out = tracker.update([{ midi: 61, score: 1.0, velocity: 90, centsOffset: 1 }], 100);
  assert.deepEqual(out.onsets, []);

  const chord = [
    { midi: 60, score: 1.0, velocity: 90, centsOffset: 2 },
    { midi: 64, score: 0.9, velocity: 88, centsOffset: 1.5 },
    { midi: 67, score: 0.85, velocity: 86, centsOffset: 2.2 }
  ];
  assert.deepEqual(tracker.update(chord, 116).onsets, []);
  assert.deepEqual(tracker.update(chord, 132).onsets, []);
  out = tracker.update(chord, 148);
  assert.deepEqual(out.onsets.map((n) => n.midi).sort((a, b) => a - b), [60, 64, 67]);

  assert.deepEqual(tracker.update([{ midi: 60, score: 0.4, velocity: 70, centsOffset: 2 }], 220).onsets, []);
  out = tracker.update([{ midi: 60, score: 0.95, velocity: 92, centsOffset: 2.5 }], 320);
  assert.deepEqual(out.onsets.map((n) => n.midi), [60]);
});

function synthOud(
  notes: { midi: number; amp?: number; centsOffset?: number }[],
  noiseAmp = 0.002
): Float32Array {
  const buf = new Float32Array(FFT_SIZE);
  const harmProfile = [1.0, 0.72, 0.44, 0.28, 0.16, 0.09];
  for (const note of notes) {
    const amp = note.amp ?? 0.25;
    const cents = note.centsOffset ?? 0;
    const f0 = 440 * Math.pow(2, (note.midi - 69 + cents / 100) / 12);
    const B = 0.00004;
    const f0Scale = note.midi < 40 ? 0.65 : 1.0;
    for (let h = 1; h <= harmProfile.length; h++) {
      const fh = f0 * h * Math.sqrt(1 + B * h * h);
      if (fh > SAMPLE_RATE / 2 - 200) break;
      const ha = amp * harmProfile[h - 1] * (h === 1 ? f0Scale : 1);
      const phase = (note.midi * 0.9 + h * 1.3) % (2 * Math.PI);
      for (let i = 0; i < FFT_SIZE; i++) {
        buf[i] += ha * Math.sin(2 * Math.PI * fh * (i / SAMPLE_RATE) + phase);
      }
    }
  }
  let seed = 2025;
  for (let i = 0; i < FFT_SIZE; i++) {
    seed = (seed * 1664525 + 1013904223) >>> 0;
    buf[i] += ((seed / 0xffffffff) * 2 - 1) * noiseAmp;
  }
  return buf;
}

test("detectOudNotesQuarterTone detects exact quarter-tone pitches without bleeding into adjacent semitones", () => {
  const quarterMidis = [51.5, 58.5, 63.5, 66.5];
  for (const m of quarterMidis) {
    for (const cents of [-8, 0, 8]) {
      const { freqDb, rms } = computeFreqDb(synthOud([{ midi: m, centsOffset: cents }]));
      const res = detectOudNotesQuarterTone(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 36, 72, 2);
      const midis = res.map((n) => n.midi);
      assert.equal(midis[0], m, `Expected quarter-tone ${m} (${cents}c), got ${JSON.stringify(midis)}`);
      assert.ok(!midis.includes(m - 0.5), `Must not bleed to lower semitone ${m - 0.5}: ${JSON.stringify(midis)}`);
      assert.ok(!midis.includes(m + 0.5), `Must not bleed to upper semitone ${m + 0.5}: ${JSON.stringify(midis)}`);
    }
  }
});

test("detectOudNotesQuarterTone detects all 6 open Arabic oud strings including low C2", () => {
  for (const openMidi of [36, 41, 45, 50, 55, 60]) {
    const { freqDb, rms } = computeFreqDb(synthOud([{ midi: openMidi }]));
    const res = detectOudNotesQuarterTone(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 36, 72, 2);
    assert.equal(res[0]?.midi, openMidi, `Expected open oud string ${openMidi}, got ${JSON.stringify(res.map((n) => n.midi))}`);
  }
});

test("detectOudNotesQuarterTone rejects gliding voice and broadband risha knocks", () => {
  const knock = computeFreqDb(addKeyThump(new Float32Array(FFT_SIZE), 0.85));
  assert.deepEqual(detectOudNotesQuarterTone(knock.freqDb, knock.rms, SAMPLE_RATE, FFT_SIZE, 36, 72, 2), []);

  const tracker = new PolyphonicMicTracker({ minMidi: 36, maxMidi: 72, confirmFrames: 2, retriggerMs: 130, maxDriftCents: 14 });
  const fired: number[] = [];
  for (let f = 0; f < 15; f++) {
    const { freqDb, rms } = computeFreqDb(synthVoiceFrame(f, 0.35));
    const det = detectOudNotesQuarterTone(freqDb, rms, SAMPLE_RATE, FFT_SIZE, 36, 72, 2);
    const { onsets } = tracker.update(det, 1000 + f * 16);
    for (const o of onsets) fired.push(o.midi);
  }
  assert.deepEqual(fired, [], `Gliding voice falsely triggered oud notes: ${JSON.stringify(fired)}`);
});

test("PolyphonicMicTracker tracks fractional quarter-tone MIDI onset, hold, and release", () => {
  const tracker = new PolyphonicMicTracker({ minMidi: 36, maxMidi: 72, confirmFrames: 2, retriggerMs: 130, maxDriftCents: 14 });
  assert.deepEqual(tracker.update([{ midi: 51.5, score: 0.9, velocity: 88, centsOffset: -2 }], 100).onsets, []);
  const out = tracker.update([{ midi: 51.5, score: 0.92, velocity: 90, centsOffset: -1.5 }], 116);
  assert.deepEqual(out.onsets.map((n) => n.midi), [51.5]);
  assert.ok(out.held.includes(51.5));

  // Hold while present
  const hold = tracker.update([{ midi: 51.5, score: 0.85, velocity: 85, centsOffset: -1 }], 160);
  assert.deepEqual(hold.onsets, []);
  assert.ok(hold.held.includes(51.5));

  // Release after silence frames
  tracker.update([], 180);
  tracker.update([], 200);
  const rel = tracker.update([], 220);
  assert.ok(!rel.held.includes(51.5));
});
