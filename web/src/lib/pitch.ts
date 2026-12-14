// Polyphonic piano pitch detector using Hann-windowed FFT parabolic spectral peaks
// + iterative harmonic template subtraction (Klapuri-style multi-F0 estimation)
// + per-key onset/stability tracker.

export interface DetectedNote {
  midi: number;
  score: number;
  velocity: number;
}

export interface MicNoteTrackerOptions {
  minMidi: number;
  maxMidi: number;
  confirmFrames?: number;
  retriggerMs?: number;
  releaseFrames?: number;
}

interface Peak {
  freq: number;
  amp: number;
  bin: number;
}

const A4_HZ = 440;
const midiToHz = (m: number) => A4_HZ * Math.pow(2, (m - 69) / 12);

// Subtle piano string inharmonicity coefficient B(midi) so upper harmonics match real pianos.
function pianoInharmonicity(midi: number): number {
  if (midi < 36) return 0.00012;
  if (midi < 60) return 0.00018;
  if (midi < 84) return 0.00038;
  return 0.0009;
}

// Harmonic weighting profile: fundamental + 2nd/3rd/4th strongest; upper harmonics taper off.
const HARMONIC_WEIGHTS = [1.0, 0.85, 0.62, 0.44, 0.30, 0.20];
// Conservative upper-bound template subtracted per detected note so genuine octave/fifth chord
// partners still retain residual energy while ghost harmonics of a single note are cancelled.
const SUBTRACT_PROFILE = [1.0, 0.72, 0.48, 0.34, 0.24, 0.16];

/**
 * Extract sub-bin accurate spectral peaks from a linear magnitude spectrum (or dB spectrum).
 * Uses quadratic parabolic interpolation on log-magnitude around each local maximum.
 */
export function extractSpectralPeaks(
  freqDb: Float32Array,
  sampleRate: number,
  fftSize: number,
  minHz = 50,
  maxHz = 4600
): { peaks: Peak[]; noiseFloor: number; maxAmp: number } {
  const binHz = sampleRate / fftSize;
  const loBin = Math.max(2, Math.floor(minHz / binHz));
  const hiBin = Math.min(freqDb.length - 3, Math.ceil(maxHz / binHz));

  // Convert dB to linear amplitude & compute noise floor (35th percentile of active band)
  const amps = new Float32Array(hiBin + 2);
  const sampleVals: number[] = [];
  let maxAmp = 0;

  for (let k = loBin - 1; k <= hiBin + 1; k++) {
    const db = freqDb[k];
    const a = db > -130 ? Math.pow(10, db / 20) : 0;
    amps[k] = a;
    if (a > maxAmp) maxAmp = a;
    if (k >= loBin && k <= hiBin && (k & 1) === 0) sampleVals.push(a);
  }

  sampleVals.sort((a, b) => a - b);
  const noiseFloor = sampleVals.length ? sampleVals[Math.floor(sampleVals.length * 0.4)] : 0;

  // Dynamic peak floor: well above room floor and relative to loudest peak
  const peakMin = Math.max(noiseFloor * 2.8, maxAmp * 0.035, 1e-5);
  const peaks: Peak[] = [];

  for (let k = loBin; k <= hiBin; k++) {
    const a = amps[k];
    if (a < peakMin) continue;
    if (a <= amps[k - 1] || a < amps[k + 1]) continue;

    // Parabolic interpolation in dB domain (exact for Gaussian/Hann main lobe -> <3 cent error)
    const yL = freqDb[k - 1];
    const y0 = freqDb[k];
    const yR = freqDb[k + 1];
    const denom = yL - 2 * y0 + yR;
    let delta = 0;
    if (denom < -1e-6) {
      delta = 0.5 * (yL - yR) / denom;
      if (delta > 0.5) delta = 0.5;
      else if (delta < -0.5) delta = -0.5;
    }
    const peakDb = y0 - 0.25 * (yL - yR) * delta;
    const peakAmp = Math.pow(10, peakDb / 20);

    peaks.push({
      freq: (k + delta) * binHz,
      amp: peakAmp,
      bin: k
    });
  }

  return { peaks, noiseFloor, maxAmp };
}

/**
 * Detect up to `maxPolyphony` simultaneous piano notes from Web Audio AnalyserNode frequency data
 * (`getFloatFrequencyData`) and time-domain RMS.
 *
 * Uses tight +/-22-cent Gaussian harmonic matching so C never bleeds into C# (100 cents away),
 * and iterative harmonic subtraction so multi-key chords register every key without ghost octaves.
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
  if (rms < 0.008) return [];

  const { peaks, noiseFloor, maxAmp } = extractSpectralPeaks(freqDb, sampleRate, fftSize);
  if (!peaks.length || maxAmp < 1e-4) return [];

  // Working residual amplitudes for iterative harmonic subtraction
  const residual = new Float32Array(peaks.length);
  for (let i = 0; i < peaks.length; i++) residual[i] = peaks[i].amp;

  const detected: DetectedNote[] = [];
  const pickedSet = new Set<number>();
  const baseFloor = Math.max(noiseFloor * 2.5, maxAmp * 0.045);

  // Tolerance in cents: sigma=22 cents, hard cutoff=44 cents (half a semitone is 50 cents).
  // Guarantees a note at 0 cents cannot score significantly on a +/-100 cent neighbor!
  const SIGMA_CENTS = 22;
  const MAX_CENTS = 44;

  // Precompute candidate scoring helper against current residual peaks
  const scoreMidi = (midi: number): { score: number; matchedHarmonics: number; fundAmp: number; bestMatches: { idx: number; h: number; weight: number }[] } => {
    const f0 = midiToHz(midi);
    const B = pianoInharmonicity(midi);
    const numH = f0 < 140 ? 6 : f0 < 400 ? 5 : f0 < 1000 ? 4 : 3;

    let score = 0;
    let matchedHarmonics = 0;
    let fundAmp = 0;
    let oddEnergy = 0;
    const bestMatches: { idx: number; h: number; weight: number }[] = [];

    for (let h = 1; h <= numH; h++) {
      const targetHz = f0 * h * Math.sqrt(1 + B * h * h);
      if (targetHz > 4550) break;

      let bestIdx = -1;
      let bestWeightedAmp = 0;
      let bestGauss = 0;

      // Binary search or narrow scan over sorted peaks
      const loHz = targetHz * 0.974; // ~ -45 cents
      const hiHz = targetHz * 1.026; // ~ +45 cents
      let lo = 0;
      let hi = peaks.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (peaks[mid].freq < loHz) lo = mid + 1;
        else hi = mid;
      }

      for (let i = lo; i < peaks.length && peaks[i].freq <= hiHz; i++) {
        const amp = residual[i];
        if (amp <= baseFloor * 0.65) continue;
        const cents = Math.abs(1200 * Math.log2(peaks[i].freq / targetHz));
        if (cents > MAX_CENTS) continue;
        const g = Math.exp(-0.5 * (cents / SIGMA_CENTS) * (cents / SIGMA_CENTS));
        const wAmp = amp * g;
        if (wAmp > bestWeightedAmp) {
          bestWeightedAmp = wAmp;
          bestIdx = i;
          bestGauss = g;
        }
      }

      if (bestIdx >= 0) {
        const hw = HARMONIC_WEIGHTS[h - 1] ?? 0.15;
        score += bestWeightedAmp * hw;
        matchedHarmonics++;
        if (h === 1) fundAmp = residual[bestIdx];
        if (h % 2 === 1) oddEnergy += bestWeightedAmp;
        bestMatches.push({ idx: bestIdx, h, weight: bestGauss });
      }
    }

    // Require fundamental (h=1) presence to prevent missing-fundamental chord ghosts
    // (e.g. C4+E4+G4 forming harmonics 2,3,4,5,6 of an unplayed C3!).
    // Even low bass keys (C2 = 65 Hz) have measurable fundamental energy above the noise floor;
    // mid/treble keys (>= A2, MIDI 45) always have a strong fundamental.
    if (midi < 45) {
      if (fundAmp <= baseFloor * 0.55 || matchedHarmonics < 2) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, bestMatches: [] };
      }
    } else if (midi <= 84) {
      if (fundAmp <= baseFloor * 1.1) {
        return { score: 0, matchedHarmonics: 0, fundAmp: 0, bestMatches: [] };
      }
      if (oddEnergy <= baseFloor * 1.1) {
        score *= 0.2;
      }
    } else {
      if (fundAmp <= baseFloor * 1.1) return { score: 0, matchedHarmonics: 0, fundAmp: 0, bestMatches: [] };
    }

    // Mild harmonic richness bonus so the true fundamental beats its own 2nd harmonic / 5th
    const richness = 1 + 0.10 * Math.min(4, matchedHarmonics - 1);
    score *= richness;

    // Gentle disambiguation boost if Train mode is explicitly waiting on this exact note (only if real acoustic energy exists)
    if (expectedMidis && expectedMidis.has(midi) && matchedHarmonics >= 1) {
      score *= 1.18;
    }

    return { score, matchedHarmonics, fundAmp, bestMatches };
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
      ? Math.max(baseFloor * 1.4, maxAmp * 0.24)
      : Math.max(baseFloor * 1.45, firstScore * 0.16);

    if (bestMidi < 0 || !bestResult || bestScore < minScore) break;

    if (iter === 0) firstScore = bestScore;

    // Guard against adjacent-semitone ghost from wide spectral leakage:
    // if an already-picked neighbor (+/-1 semitone) is much louder, require a distinct fundamental peak
    const adjPicked = pickedSet.has(bestMidi - 1) || pickedSet.has(bestMidi + 1);
    if (adjPicked && bestResult.fundAmp < maxAmp * 0.14) {
      pickedSet.add(bestMidi);
      continue;
    }

    pickedSet.add(bestMidi);
    const vel = Math.max(32, Math.min(120, Math.round(45 + rms * 340 + (bestScore / Math.max(1e-4, firstScore)) * 28)));
    detected.push({ midi: bestMidi, score: bestScore, velocity: vel });

    // Subtract this note's harmonic template from residual peaks.
    // Estimate this note's base amplitude conservatively from its matched harmonics so a simultaneous
    // octave/fifth chord note retains residual energy for the next iteration!
    let refAmp = bestResult.fundAmp;
    if (refAmp <= 0 && bestResult.bestMatches.length) {
      const m0 = bestResult.bestMatches[0];
      refAmp = residual[m0.idx] / (SUBTRACT_PROFILE[m0.h - 1] ?? 0.5);
    }

    for (const match of bestResult.bestMatches) {
      if (match.h === 1) {
        // Fundamental of detected note is fully explained
        residual[match.idx] *= 0.08;
      } else {
        // Subtract expected harmonic share without wiping out a louder simultaneous octave/fifth note
        const expectedHarmonic = refAmp * (SUBTRACT_PROFILE[match.h - 1] ?? 0.15) * 1.15;
        residual[match.idx] = Math.max(0, residual[match.idx] - expectedHarmonic);
      }
    }
  }

  return detected;
}

/**
 * Per-key polyphonic onset + stability tracker.
 * - Requires `confirmFrames` consecutive frames (~32ms at 60fps) to filter hammer-thump transients.
 * - Supports simultaneous multi-note chords AND repeated strikes on the same key.
 */
export class PolyphonicMicTracker {
  private opts: Required<MicNoteTrackerOptions>;
  private seenStreak = new Map<number, number>();
  private missStreak = new Map<number, number>();
  private active = new Map<number, { triggeredAt: number; lastScore: number; minScoreSinceTrigger: number }>();

  constructor(opts: MicNoteTrackerOptions) {
    this.opts = {
      minMidi: opts.minMidi,
      maxMidi: opts.maxMidi,
      confirmFrames: opts.confirmFrames ?? 2,
      retriggerMs: opts.retriggerMs ?? 150,
      releaseFrames: opts.releaseFrames ?? 3
    };
  }

  setRange(minMidi: number, maxMidi: number) {
    this.opts.minMidi = minMidi;
    this.opts.maxMidi = maxMidi;
  }

  reset() {
    this.seenStreak.clear();
    this.missStreak.clear();
    this.active.clear();
  }

  /**
   * Process one frame of detected notes. Returns:
   * - `onsets`: notes that should fire a new key-hit right now (chords return multiple!)
   * - `held`: all currently active/sounding MIDI notes (for HUD display)
   */
  update(notes: DetectedNote[], nowMs: number): { onsets: DetectedNote[]; held: number[] } {
    const byMidi = new Map<number, DetectedNote>();
    for (const n of notes) {
      if (n.midi >= this.opts.minMidi && n.midi <= this.opts.maxMidi) {
        byMidi.set(n.midi, n);
      }
    }

    const onsets: DetectedNote[] = [];

    // Update streak & detect onsets / re-strikes
    for (const [midi, note] of byMidi) {
      this.missStreak.delete(midi);
      const streak = (this.seenStreak.get(midi) || 0) + 1;
      this.seenStreak.set(midi, streak);

      const cur = this.active.get(midi);
      if (!cur) {
        if (streak >= this.opts.confirmFrames) {
          this.active.set(midi, {
            triggeredAt: nowMs,
            lastScore: note.score,
            minScoreSinceTrigger: note.score
          });
          onsets.push(note);
        }
      } else {
        // Track decay valley and detect a fresh re-strike on the same key (e.g. repeated notes)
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

    // Decay absent notes
    for (const midi of [...this.seenStreak.keys()]) {
      if (!byMidi.has(midi)) this.seenStreak.delete(midi);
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
