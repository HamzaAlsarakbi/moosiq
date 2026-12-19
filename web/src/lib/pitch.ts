// Polyphonic piano pitch detector with:
// 1. Sub-bin parabolic spectral peak extraction + peak-skirt sharpness gate (rejects key-thumps & voice)
// 2. Tight equal-tempered harmonic matching (prevents C/C# bleed)
// 3. Realistic piano harmonic template subtraction (detects multi-key chords without octave/12th ghosts)
// 4. Per-key pitch-stability tracker (rejects gliding human voice while locking onto piano tones)

export interface DetectedNote {
  midi: number;
  score: number;
  velocity: number;
  /** Measured fundamental pitch offset from equal temperament in cents */
  centsOffset: number;
}

export interface MicNoteTrackerOptions {
  minMidi: number;
  maxMidi: number;
  confirmFrames?: number;
  retriggerMs?: number;
  releaseFrames?: number;
  /** Max allowed pitch drift in cents across confirmation frames (piano < 4c, voice > 15c) */
  maxDriftCents?: number;
}

interface Peak {
  freq: number;
  amp: number;
  db: number;
  sharp3Db: number;
  bin: number;
}

const A4_HZ = 440;
const midiToHz = (m: number) => A4_HZ * Math.pow(2, (m - 69) / 12);

// Piano string inharmonicity coefficient B(midi)
function pianoInharmonicity(midi: number): number {
  if (midi < 36) return 0.00012;
  if (midi < 60) return 0.00018;
  if (midi < 84) return 0.00038;
  return 0.0009;
}

const HARMONIC_WEIGHTS = [1.0, 0.80, 0.56, 0.38, 0.24, 0.14];

// Real piano harmonic upper-bound ratios per register for template subtraction
function subtractRatio(midi: number, h: number): number {
  if (midi < 44) {
    // Low bass strings have strong h=2 and h=3 relative to h=1
    return [1.0, 1.45, 1.15, 0.85, 0.60, 0.40][h - 1] ?? 0.25;
  }
  if (midi < 56) {
    // Low-mid strings (C3..G3) have strong h=2 and h=3
    return [1.0, 0.85, 0.78, 0.50, 0.32, 0.20][h - 1] ?? 0.15;
  }
  return [1.0, 0.72, 0.55, 0.35, 0.22, 0.14][h - 1] ?? 0.10;
}

/**
 * Extract sharp, stationary tonal spectral peaks from Web Audio `getFloatFrequencyData()` dB bins.
 *
 * Uses 3-bin skirt drop (`peakDb - freqDb[k +- 3]`):
 * - Stationary piano tones (Blackman window): 28 - 46 dB drop
 * - Human speech (gliding pitch / vibrato):   11 - 16 dB drop
 * - Mechanical plastic key-thump:              3 -  6 dB drop
 */
export function extractSpectralPeaks(
  freqDb: Float32Array,
  sampleRate: number,
  fftSize: number,
  minHz = 55,
  maxHz = 4600
): { peaks: Peak[]; noiseFloor: number; maxAmp: number } {
  const binHz = sampleRate / fftSize;
  const loBin = Math.max(4, Math.floor(minHz / binHz));
  const hiBin = Math.min(freqDb.length - 5, Math.ceil(maxHz / binHz));

  const amps = new Float32Array(hiBin + 4);
  const sampleVals: number[] = [];
  let maxAmp = 0;

  for (let k = loBin - 3; k <= hiBin + 3; k++) {
    const db = freqDb[k];
    const a = db > -130 ? Math.pow(10, db / 20) : 0;
    amps[k] = a;
    if (a > maxAmp) maxAmp = a;
    if (k >= loBin && k <= hiBin && (k & 1) === 0) sampleVals.push(a);
  }

  sampleVals.sort((a, b) => a - b);
  const noiseFloor = sampleVals.length ? sampleVals[Math.floor(sampleVals.length * 0.45)] : 0;
  const peakMin = Math.max(noiseFloor * 3.0, maxAmp * 0.028, 1e-5);
  const peaks: Peak[] = [];

  for (let k = loBin; k <= hiBin; k++) {
    const a = amps[k];
    if (a < peakMin) continue;
    if (a <= amps[k - 1] || a < amps[k + 1]) continue;

    // Parabolic interpolation in dB domain for sub-bin accuracy (< 3 cents)
    const yL = freqDb[k - 1];
    const y0 = freqDb[k];
    const yR = freqDb[k + 1];
    const denom = yL - 2 * y0 + yR;
    let delta = 0;
    if (denom < -1e-6) {
      delta = (0.5 * (yL - yR)) / denom;
      if (delta > 0.5) delta = 0.5;
      else if (delta < -0.5) delta = -0.5;
    }
    const peakDb = y0 - 0.25 * (yL - yR) * delta;
    const peakAmp = Math.pow(10, peakDb / 20);

    // Peak skirt sharpness at +-3 bins (just outside Blackman main lobe).
    // Taking the sharper side allows close chord intervals (e.g. C4 + C#4 = 2.6 bins apart)
    // while still rejecting broadband key-thumps and smeared vocal harmonics.
    const leftDrop = peakDb - freqDb[k - 3];
    const rightDrop = peakDb - freqDb[k + 3];
    const sharp3Db = Math.max(leftDrop, rightDrop);
    const minDrop = Math.min(leftDrop, rightDrop);

    const freq = (k + delta) * binHz;
    // Key-thump & speaking voice gate: require razor-sharp tonal peak skirts
    if (sharp3Db < 18.0) continue;
    if (freq < 300 && minDrop < 12.0 && sharp3Db < 22.0) continue;

    peaks.push({
      freq,
      amp: peakAmp,
      db: peakDb,
      sharp3Db,
      bin: k
    });
  }

  return { peaks, noiseFloor, maxAmp };
}

/**
 * Detect up to `maxPolyphony` simultaneous piano notes from Web Audio `getFloatFrequencyData()`
 * and recent-window RMS.
 */
export function detectPianoNotesPolyphonic(
  freqDb: Float32Array,
  rms: number,
  sampleRate: number,
  fftSize: number,
  minMidi = 24,
  maxMidi = 96,
  maxPolyphony = 6,
  expectedMidis?: ReadonlySet<number>
): DetectedNote[] {
  if (rms < 0.011) return [];

  const { peaks, noiseFloor, maxAmp } = extractSpectralPeaks(freqDb, sampleRate, fftSize);
  if (!peaks.length || maxAmp < 1.5e-4) return [];

  const residual = new Float32Array(peaks.length);
  for (let i = 0; i < peaks.length; i++) residual[i] = peaks[i].amp;

  const detected: DetectedNote[] = [];
  const pickedSet = new Set<number>();
  const baseFloor = Math.max(noiseFloor * 2.8, maxAmp * 0.036);

  // Tight equal-tempered window: sigma=16 cents, hard cutoff=32 cents
  const SIGMA_CENTS = 16;
  const MAX_CENTS = 32;

  const scoreMidi = (midi: number) => {
    const f0 = midiToHz(midi);
    const B = pianoInharmonicity(midi);
    const numH = f0 < 140 ? 6 : f0 < 400 ? 5 : f0 < 1000 ? 4 : 3;

    let score = 0;
    let matchedHarmonics = 0;
    let fundAmp = 0;
    let fundSharp = 0;
    let oddEnergy = 0;
    let centsWeightedSum = 0;
    let centsWeightTotal = 0;
    let maxSharpMatched = 0;
    const bestMatches: { idx: number; h: number; weight: number }[] = [];

    for (let h = 1; h <= numH; h++) {
      const targetHz = f0 * h * Math.sqrt(1 + B * h * h);
      if (targetHz > 4550) break;

      const loHz = targetHz * 0.981;
      const hiHz = targetHz * 1.019;
      let lo = 0;
      let hi = peaks.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (peaks[mid].freq < loHz) lo = mid + 1;
        else hi = mid;
      }

      let bestIdx = -1;
      let bestWeightedAmp = 0;
      let bestGauss = 0;
      let bestSignedCents = 0;

      for (let i = lo; i < peaks.length && peaks[i].freq <= hiHz; i++) {
        const amp = residual[i];
        if (amp <= baseFloor * 0.55) continue;
        const signedCents = 1200 * Math.log2(peaks[i].freq / targetHz);
        const absCents = Math.abs(signedCents);
        if (absCents > MAX_CENTS) continue;
        const g = Math.exp(-0.5 * (absCents / SIGMA_CENTS) * (absCents / SIGMA_CENTS));
        const wAmp = amp * g;
        if (wAmp > bestWeightedAmp) {
          bestWeightedAmp = wAmp;
          bestIdx = i;
          bestGauss = g;
          bestSignedCents = signedCents;
        }
      }

      if (bestIdx >= 0) {
        const hw = HARMONIC_WEIGHTS[h - 1] ?? 0.14;
        score += bestWeightedAmp * hw;
        matchedHarmonics++;
        const sh = peaks[bestIdx].sharp3Db;
        if (sh > maxSharpMatched) maxSharpMatched = sh;
        if (h === 1) {
          fundAmp = residual[bestIdx];
          fundSharp = sh;
        }
        if (h % 2 === 1) oddEnergy += bestWeightedAmp;
        if (h <= 3) {
          centsWeightedSum += bestSignedCents * bestWeightedAmp;
          centsWeightTotal += bestWeightedAmp;
        }
        bestMatches.push({ idx: bestIdx, h, weight: bestGauss });
      }
    }

    if (midi < 45) {
      if (fundAmp <= baseFloor * 0.65 || matchedHarmonics < 3 || fundSharp < 19.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
    } else if (midi < 56) {
      if (fundAmp <= baseFloor * 1.15 || matchedHarmonics < 2 || fundSharp < 19.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
    } else if (midi <= 84) {
      if (fundAmp <= baseFloor * 1.05 || fundSharp < 18.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
      if (oddEnergy <= baseFloor * 1.05) {
        score *= 0.2;
      }
    } else {
      if (fundAmp <= baseFloor * 1.05 || fundSharp < 18.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
    }

    if (maxSharpMatched < 20.0) {
      return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
    }

    const richness = 1 + 0.08 * Math.min(4, matchedHarmonics - 1);
    score *= richness;

    if (expectedMidis && expectedMidis.has(midi) && matchedHarmonics >= 1) {
      score *= 1.15;
    }

    const centsOffset = centsWeightTotal > 0 ? centsWeightedSum / centsWeightTotal : 0;
    return { score, matchedHarmonics, fundAmp, centsOffset, bestMatches };
  };

  let firstScore = 0;

  for (let iter = 0; iter < maxPolyphony; iter++) {
    let bestMidi = -1;
    let bestScore = 0;
    let bestResult: ReturnType<typeof scoreMidi> | null = null;

    for (let m = minMidi; m <= maxMidi; m++) {
      if (pickedSet.has(m)) continue;
      const res = scoreMidi(m);
      if (res.score > bestScore) {
        bestScore = res.score;
        bestMidi = m;
        bestResult = res;
      }
    }

    const minScore = iter === 0
      ? Math.max(baseFloor * 1.6, maxAmp * 0.22)
      : Math.max(baseFloor * 1.4, firstScore * 0.14);

    if (bestMidi < 0 || !bestResult || bestScore < minScore) break;

    if (iter === 0) firstScore = bestScore;

    // Suppress weak adjacent-semitone leakage
    const adjPicked = pickedSet.has(bestMidi - 1) || pickedSet.has(bestMidi + 1);
    if (adjPicked && bestResult.fundAmp < maxAmp * 0.14) {
      pickedSet.add(bestMidi);
      continue;
    }

    // Extra harmonic-ghost guard for +12 (octave) and +19 (12th) above an already-detected lower note:
    // require real surviving harmonic support beyond a single leftover overtone peak
    const isOctaveOrTwelfthAbove = pickedSet.has(bestMidi - 12) || pickedSet.has(bestMidi - 19);
    if (isOctaveOrTwelfthAbove && bestResult.matchedHarmonics < 2 && !(expectedMidis && expectedMidis.has(bestMidi))) {
      pickedSet.add(bestMidi);
      continue;
    }

    pickedSet.add(bestMidi);
    const vel = Math.max(32, Math.min(120, Math.round(45 + rms * 340 + (bestScore / Math.max(1e-4, firstScore)) * 28)));
    detected.push({
      midi: bestMidi,
      score: bestScore,
      velocity: vel,
      centsOffset: bestResult.centsOffset
    });

    let refAmp = bestResult.fundAmp;
    if (refAmp <= 0 && bestResult.bestMatches.length) {
      const m0 = bestResult.bestMatches[0];
      refAmp = residual[m0.idx] / subtractRatio(bestMidi, m0.h);
    }

    for (const match of bestResult.bestMatches) {
      if (match.h === 1) {
        residual[match.idx] *= 0.05;
      } else {
        const expectedHarmonic = refAmp * subtractRatio(bestMidi, match.h);
        residual[match.idx] = Math.max(0, residual[match.idx] - expectedHarmonic);
      }
    }
  }

  return detected;
}

/**
 * Detect up to `maxPolyphony` Arabic oud notes on a 24-TET quarter-tone grid (0.5-semitone steps).
 * Enforces MAX_CENTS = 24 (< 25c half-quarter-tone midpoint) so adjacent quarter-tones never bleed
 * into semitone neighbors.
 */
export function detectOudNotesQuarterTone(
  freqDb: Float32Array,
  rms: number,
  sampleRate: number,
  fftSize: number,
  minMidi = 36,
  maxMidi = 72,
  maxPolyphony = 2,
  expectedMidis?: ReadonlySet<number>
): DetectedNote[] {
  if (rms < 0.01) return [];

  const { peaks, noiseFloor, maxAmp } = extractSpectralPeaks(freqDb, sampleRate, fftSize, 55, 4200);
  if (!peaks.length || maxAmp < 1.2e-4) return [];

  const residual = new Float32Array(peaks.length);
  for (let i = 0; i < peaks.length; i++) residual[i] = peaks[i].amp;

  const detected: DetectedNote[] = [];
  const pickedSet = new Set<number>();
  const baseFloor = Math.max(noiseFloor * 2.6, maxAmp * 0.032);

  // Tight quarter-tone matching window (adjacent 24-TET steps are 50c apart)
  const SIGMA_CENTS = 12;
  const MAX_CENTS = 24;
  const OUD_B = 0.00004;
  const OUD_H_WEIGHTS = [1.0, 0.84, 0.62, 0.42, 0.28, 0.16];
  const OUD_SUBTRACT = [1.0, 0.95, 0.72, 0.48, 0.3, 0.18];

  const scoreQuarterMidi = (midi: number) => {
    const f0 = midiToHz(midi);
    const numH = f0 < 160 ? 6 : f0 < 360 ? 5 : 4;

    let score = 0;
    let matchedHarmonics = 0;
    let fundAmp = 0;
    let fundSharp = 0;
    let centsWeightedSum = 0;
    let centsWeightTotal = 0;
    let maxSharpMatched = 0;
    const bestMatches: { idx: number; h: number }[] = [];

    for (let h = 1; h <= numH; h++) {
      const targetHz = f0 * h * Math.sqrt(1 + OUD_B * h * h);
      if (targetHz > 4150) break;

      const loHz = targetHz * 0.985;
      const hiHz = targetHz * 1.015;
      let lo = 0;
      let hi = peaks.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (peaks[mid].freq < loHz) lo = mid + 1;
        else hi = mid;
      }

      let bestIdx = -1;
      let bestWeightedAmp = 0;
      let bestSignedCents = 0;

      for (let i = lo; i < peaks.length && peaks[i].freq <= hiHz; i++) {
        const amp = residual[i];
        if (amp <= baseFloor * 0.5) continue;
        const signedCents = 1200 * Math.log2(peaks[i].freq / targetHz);
        const absCents = Math.abs(signedCents);
        if (absCents > MAX_CENTS) continue;
        const g = Math.exp(-0.5 * (absCents / SIGMA_CENTS) * (absCents / SIGMA_CENTS));
        const wAmp = amp * g;
        if (wAmp > bestWeightedAmp) {
          bestWeightedAmp = wAmp;
          bestIdx = i;
          bestSignedCents = signedCents;
        }
      }

      if (bestIdx >= 0) {
        const hw = OUD_H_WEIGHTS[h - 1] ?? 0.14;
        score += bestWeightedAmp * hw;
        matchedHarmonics++;
        const sh = peaks[bestIdx].sharp3Db;
        if (sh > maxSharpMatched) maxSharpMatched = sh;
        if (h === 1) {
          fundAmp = residual[bestIdx];
          fundSharp = sh;
        }
        if (h <= 4) {
          centsWeightedSum += bestSignedCents * bestWeightedAmp;
          centsWeightTotal += bestWeightedAmp;
        }
        bestMatches.push({ idx: bestIdx, h });
      }
    }

    if (midi < 42) {
      if (fundAmp <= baseFloor * 0.5 || matchedHarmonics < 3 || fundSharp < 18.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
    } else {
      if (fundAmp <= baseFloor * 0.9 || matchedHarmonics < 2 || fundSharp < 18.0) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
      }
    }

    if (maxSharpMatched < 19.5) {
      return { score: 0, matchedHarmonics: 0, fundAmp: 0, centsOffset: 0, bestMatches: [] };
    }

    const richness = 1 + 0.08 * Math.min(4, matchedHarmonics - 1);
    score *= richness;

    if (expectedMidis && expectedMidis.has(midi) && matchedHarmonics >= 2) {
      score *= 1.12;
    }

    const centsOffset = centsWeightTotal > 0 ? centsWeightedSum / centsWeightTotal : 0;
    return { score, matchedHarmonics, fundAmp, centsOffset, bestMatches };
  };

  let firstScore = 0;
  const startStep = Math.round(minMidi * 2);
  const endStep = Math.round(maxMidi * 2);

  for (let iter = 0; iter < maxPolyphony; iter++) {
    let bestMidi = -1;
    let bestScore = 0;
    let bestResult: ReturnType<typeof scoreQuarterMidi> | null = null;

    for (let step = startStep; step <= endStep; step++) {
      const m = step / 2;
      if (pickedSet.has(m)) continue;
      const res = scoreQuarterMidi(m);
      if (res.score > bestScore) {
        bestScore = res.score;
        bestMidi = m;
        bestResult = res;
      }
    }

    const minScore =
      iter === 0
        ? Math.max(baseFloor * 1.5, maxAmp * 0.2)
        : Math.max(baseFloor * 1.4, firstScore * 0.18);

    if (bestMidi < 0 || !bestResult || bestScore < minScore) break;
    if (iter === 0) firstScore = bestScore;

    // Suppress weak +/-0.5 and +/-1.0 semitone leakage around an already-picked pitch
    const adjPicked =
      pickedSet.has(bestMidi - 0.5) ||
      pickedSet.has(bestMidi + 0.5) ||
      pickedSet.has(bestMidi - 1) ||
      pickedSet.has(bestMidi + 1);
    if (adjPicked && bestResult.fundAmp < maxAmp * 0.22) {
      pickedSet.add(bestMidi);
      continue;
    }

    const isOctaveOrTwelfthAbove = pickedSet.has(bestMidi - 12) || pickedSet.has(bestMidi - 19);
    if (
      isOctaveOrTwelfthAbove &&
      bestResult.matchedHarmonics < 3 &&
      !(expectedMidis && expectedMidis.has(bestMidi))
    ) {
      pickedSet.add(bestMidi);
      continue;
    }

    pickedSet.add(bestMidi);
    const vel = Math.max(
      32,
      Math.min(120, Math.round(45 + rms * 340 + (bestScore / Math.max(1e-4, firstScore)) * 28))
    );
    detected.push({
      midi: bestMidi,
      score: bestScore,
      velocity: vel,
      centsOffset: bestResult.centsOffset
    });

    const refAmp = bestResult.fundAmp;
    for (const match of bestResult.bestMatches) {
      if (match.h === 1) {
        residual[match.idx] *= 0.04;
      } else {
        const expectedHarmonic = refAmp * (OUD_SUBTRACT[match.h - 1] ?? 0.15);
        residual[match.idx] = Math.max(0, residual[match.idx] - expectedHarmonic);
      }
    }
  }

  return detected;
}

/**
 * Per-key polyphonic onset + pitch-stability tracker.
 * Piano strings hold pitch within ~1-4 cents across confirmation frames;
 * human speech glides 15-80 cents and gets rejected.
 */
export class PolyphonicMicTracker {
  private opts: Required<MicNoteTrackerOptions>;
  private pending = new Map<number, { frames: number; minCents: number; maxCents: number }>();
  private missStreak = new Map<number, number>();
  private active = new Map<number, { triggeredAt: number; lastScore: number; minScoreSinceTrigger: number }>();

  constructor(opts: MicNoteTrackerOptions) {
    this.opts = {
      minMidi: opts.minMidi,
      maxMidi: opts.maxMidi,
      confirmFrames: opts.confirmFrames ?? 3,
      retriggerMs: opts.retriggerMs ?? 150,
      releaseFrames: opts.releaseFrames ?? 3,
      maxDriftCents: opts.maxDriftCents ?? 9
    };
  }

  setRange(minMidi: number, maxMidi: number) {
    this.opts.minMidi = minMidi;
    this.opts.maxMidi = maxMidi;
  }

  reset() {
    this.pending.clear();
    this.missStreak.clear();
    this.active.clear();
  }

  update(notes: DetectedNote[], nowMs: number): { onsets: DetectedNote[]; held: number[] } {
    const byMidi = new Map<number, DetectedNote>();
    for (const n of notes) {
      const qMidi = Math.round(n.midi * 2) / 2;
      if (qMidi >= this.opts.minMidi && qMidi <= this.opts.maxMidi) {
        byMidi.set(qMidi, qMidi === n.midi ? n : { ...n, midi: qMidi });
      }
    }

    const onsets: DetectedNote[] = [];

    for (const [midi, note] of byMidi) {
      this.missStreak.delete(midi);
      const cur = this.active.get(midi);
      if (!cur) {
        const p = this.pending.get(midi);
        if (!p) {
          this.pending.set(midi, {
            frames: 1,
            minCents: note.centsOffset,
            maxCents: note.centsOffset
          });
        } else {
          const nextMin = Math.min(p.minCents, note.centsOffset);
          const nextMax = Math.max(p.maxCents, note.centsOffset);
          if (nextMax - nextMin > this.opts.maxDriftCents) {
            this.pending.set(midi, {
              frames: 1,
              minCents: note.centsOffset,
              maxCents: note.centsOffset
            });
          } else {
            p.frames++;
            p.minCents = nextMin;
            p.maxCents = nextMax;
            if (p.frames >= this.opts.confirmFrames) {
              this.pending.delete(midi);
              this.active.set(midi, {
                triggeredAt: nowMs,
                lastScore: note.score,
                minScoreSinceTrigger: note.score
              });
              onsets.push(note);
            }
          }
        }
      } else {
        if (note.score < cur.minScoreSinceTrigger) cur.minScoreSinceTrigger = note.score;
        const elapsed = nowMs - cur.triggeredAt;
        if (
          elapsed >= this.opts.retriggerMs &&
          note.score > cur.minScoreSinceTrigger * 1.75 &&
          note.score > cur.lastScore * 1.35
        ) {
          cur.triggeredAt = nowMs;
          cur.minScoreSinceTrigger = note.score;
          onsets.push(note);
        }
        cur.lastScore = note.score;
      }
    }

    for (const midi of [...this.pending.keys()]) {
      if (!byMidi.has(midi)) this.pending.delete(midi);
    }
    for (const midi of [...this.active.keys()]) {
      if (byMidi.has(midi)) continue;
      const miss = (this.missStreak.get(midi) || 0) + 1;
      if (miss >= this.opts.releaseFrames) {
        this.active.delete(midi);
        this.missStreak.delete(midi);
      } else {
        this.missStreak.set(midi, miss);
      }
    }

    return {
      onsets,
      held: [...this.active.keys()].sort((a, b) => a - b)
    };
  }
}
