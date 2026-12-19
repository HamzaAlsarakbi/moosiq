// Calibrated Studio-Sampled Double-Course Arabic Oud Web Audio Engine
// Uses 19 A=440Hz DFT-calibrated nylon multi-samples cached in CacheStorage
// with an automatic pure-Web-Audio Karplus-Strong fallback when offline.

import { isContextSuspendedOrInterrupted } from "./audio-unlock";
import { midiToHz, resolveOudPosition, roundQuarterMidi } from "./oud";

export type OudSustainMode = "auto" | "ring" | "tremolo" | "dry";

interface SampleEntry {
  midi: number;
  file: string;
  tuneCents: number;
}

const SAMPLE_BASE_URL =
  "https://gleitz.github.io/midi-js-soundfonts/MusyngKite/acoustic_guitar_nylon-mp3/";
const CACHE_NAME = "moosiq-samples-v2";

// Per-sample A=440Hz DFT calibration (keeps every interval and quarter-tone within +-1 cent)
export const OUD_SAMPLE_MAP: readonly SampleEntry[] = [
  { midi: 36, file: "C2", tuneCents: 4 },
  { midi: 38, file: "D2", tuneCents: 4 },
  { midi: 40, file: "E2", tuneCents: 4 },
  { midi: 41, file: "F2", tuneCents: -4 },
  { midi: 43, file: "G2", tuneCents: -6 },
  { midi: 45, file: "A2", tuneCents: -14 },
  { midi: 47, file: "B2", tuneCents: -8 },
  { midi: 48, file: "C3", tuneCents: -10 },
  { midi: 50, file: "D3", tuneCents: -2 },
  { midi: 51, file: "Eb3", tuneCents: 0 },
  { midi: 53, file: "F3", tuneCents: 8 },
  { midi: 54, file: "Gb3", tuneCents: 10 },
  { midi: 55, file: "G3", tuneCents: -6 },
  { midi: 57, file: "A3", tuneCents: -8 },
  { midi: 58, file: "Bb3", tuneCents: -8 },
  { midi: 60, file: "C4", tuneCents: -12 },
  { midi: 62, file: "D4", tuneCents: -12 },
  { midi: 64, file: "E4", tuneCents: -8 },
  { midi: 67, file: "G4", tuneCents: -6 }
];

const SAMPLE_META = new Map<number, SampleEntry>(OUD_SAMPLE_MAP.map((s) => [s.midi, s]));

interface VoiceNode {
  src: AudioBufferSourceNode;
  gain: GainNode;
}

interface CourseGroup {
  nodes: VoiceNode[];
  lfo: OscillatorNode | null;
}

const MAX_ACTIVE_VOICES = 24; // 12 double-course voice pairs

let busCtx: AudioContext | null = null;
let oudBus: GainNode | null = null;
let sustainMode: OudSustainMode = "auto";
let loadedReady = false;
let loadPromise: Promise<boolean> | null = null;

const decodedSamples = new Map<number, AudioBuffer>();
const fallbackBuffers = new Map<number, AudioBuffer>();
const activeVoices = new Set<VoiceNode>();
const courseVoices = new Map<number, CourseGroup>();
const scheduledTimers = new Set<ReturnType<typeof setTimeout>>();

let heldFinger: {
  midi: number;
  courseIdx: number;
  timers: ReturnType<typeof setTimeout>[];
} | null = null;

export function getOudSustainMode(): OudSustainMode {
  return sustainMode;
}

export function setOudSustainMode(mode: OudSustainMode) {
  sustainMode = mode;
}

export function isOudSynthReady(): boolean {
  return loadedReady;
}

function trimLeadingSilence(ctx: AudioContext, buf: AudioBuffer): AudioBuffer {
  const ch = buf.getChannelData(0);
  let idx = 0;
  while (idx < ch.length && Math.abs(ch[idx]) < 0.011) idx++;
  const start = Math.max(0, idx - 55);
  const newLen = Math.max(1, ch.length - start);
  const out = ctx.createBuffer(buf.numberOfChannels, newLen, buf.sampleRate);
  for (let c = 0; c < buf.numberOfChannels; c++) {
    out.getChannelData(c).set(buf.getChannelData(c).subarray(start));
  }
  return out;
}

function buildSubtleWoodRoomIR(ctx: AudioContext): AudioBuffer {
  const sr = ctx.sampleRate;
  const len = Math.floor(sr * 0.24);
  const buf = ctx.createBuffer(2, len, sr);
  const L = buf.getChannelData(0);
  const R = buf.getChannelData(1);
  const taps: [number, number, number][] = [
    [0.009, 0.14, 0.1],
    [0.018, 0.09, 0.12],
    [0.031, 0.07, 0.06],
    [0.049, 0.045, 0.052]
  ];
  for (const [dt, gl, gr] of taps) {
    const i = Math.floor(dt * sr);
    if (i < len) {
      L[i] += gl;
      R[i] += gr;
    }
  }
  let seed = 424242;
  let lpL = 0;
  let lpR = 0;
  for (let i = Math.floor(0.014 * sr); i < len; i++) {
    const env = Math.exp(-(i / sr) / 0.062) * 0.014;
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    const n1 = (seed / 4294967296) * 2 - 1;
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    const n2 = (seed / 4294967296) * 2 - 1;
    lpL += 0.18 * (n1 - lpL);
    lpR += 0.18 * (n2 - lpR);
    L[i] += lpL * env;
    R[i] += lpR * env;
  }
  return buf;
}

function ensureOudBus(ctx: AudioContext): GainNode {
  if (busCtx === ctx && oudBus) return oudBus;
  busCtx = ctx;

  const input = ctx.createGain();
  input.gain.value = 0.92;

  const eqLow = ctx.createBiquadFilter();
  eqLow.type = "peaking";
  eqLow.frequency.value = 220;
  eqLow.Q.value = 1.4;
  eqLow.gain.value = 3.2;

  const eqWood = ctx.createBiquadFilter();
  eqWood.type = "peaking";
  eqWood.frequency.value = 430;
  eqWood.Q.value = 1.6;
  eqWood.gain.value = 4.0;

  const eqScoop = ctx.createBiquadFilter();
  eqScoop.type = "peaking";
  eqScoop.frequency.value = 980;
  eqScoop.Q.value = 1.2;
  eqScoop.gain.value = -3.0;

  const eqRisha = ctx.createBiquadFilter();
  eqRisha.type = "peaking";
  eqRisha.frequency.value = 2750;
  eqRisha.Q.value = 1.0;
  eqRisha.gain.value = 2.2;

  const dryGain = ctx.createGain();
  dryGain.gain.value = 0.94;
  const wetSend = ctx.createGain();
  wetSend.gain.value = 0.18;
  const roomConv = ctx.createConvolver();
  roomConv.normalize = false;
  roomConv.buffer = buildSubtleWoodRoomIR(ctx);

  const comp = ctx.createDynamicsCompressor();
  comp.threshold.value = -10;
  comp.knee.value = 16;
  comp.ratio.value = 3.5;
  comp.attack.value = 0.003;
  comp.release.value = 0.1;

  input.connect(eqLow);
  eqLow.connect(eqWood);
  eqWood.connect(eqScoop);
  eqScoop.connect(eqRisha);
  eqRisha.connect(dryGain);
  dryGain.connect(comp);
  eqRisha.connect(wetSend);
  wetSend.connect(roomConv);
  roomConv.connect(comp);
  comp.connect(ctx.destination);

  oudBus = input;
  return input;
}

// Offline fallback: warm damped Karplus-Strong plucked buffer with fractional delay
function getOfflineFallbackBuffer(ctx: AudioContext, qMidi: number): AudioBuffer {
  const existing = fallbackBuffers.get(qMidi);
  if (existing && existing.sampleRate === ctx.sampleRate) return existing;

  const sr = ctx.sampleRate;
  const dur = 2.2;
  const len = Math.floor(sr * dur);
  const buf = ctx.createBuffer(1, len, sr);
  const out = buf.getChannelData(0);

  const f0 = midiToHz(qMidi);
  const exactPeriod = sr / f0;
  const N = Math.max(8, Math.floor(exactPeriod - 0.5));
  const frac = Math.max(0.01, exactPeriod - 0.5 - N);
  const alpha = (1 - frac) / (1 + frac);

  const ring = new Float32Array(N);
  let seed = (Math.round(qMidi * 20) * 2654435761) >>> 0;
  let lpInit = 0;
  for (let i = 0; i < N; i++) {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    const raw = (seed / 4294967296) * 2 - 1;
    lpInit += 0.35 * (raw - lpInit);
    ring[i] = lpInit;
  }
  let mean = 0;
  for (let i = 0; i < N; i++) mean += ring[i];
  mean /= N;
  for (let i = 0; i < N; i++) ring[i] -= mean;

  const decay = qMidi < 45 ? 0.9968 : 0.9952;
  let ptr = 0;
  let prev = 0;
  let apPrevIn = 0;
  let apPrevOut = 0;
  for (let i = 0; i < len; i++) {
    const cur = ring[ptr];
    const lp = 0.5 * (cur + prev) * decay;
    prev = cur;
    const ap = alpha * (lp - apPrevOut) + apPrevIn;
    apPrevIn = lp;
    apPrevOut = ap;
    ring[ptr] = ap;
    out[i] = ap * 0.72;
    ptr = (ptr + 1) % N;
  }

  fallbackBuffers.set(qMidi, buf);
  return buf;
}

export async function loadOudSynth(
  ctx: AudioContext,
  onStep?: (done: number, total: number) => void
): Promise<boolean> {
  ensureOudBus(ctx);
  if (loadedReady && decodedSamples.size >= OUD_SAMPLE_MAP.length) {
    onStep?.(OUD_SAMPLE_MAP.length, OUD_SAMPLE_MAP.length);
    return true;
  }
  if (loadPromise) return loadPromise;

  loadPromise = (async () => {
    const cache =
      typeof window !== "undefined" && "caches" in window
        ? await caches.open(CACHE_NAME).catch(() => null)
        : null;

    let done = 0;
    await Promise.all(
      OUD_SAMPLE_MAP.map(async (entry) => {
        if (decodedSamples.has(entry.midi)) {
          done++;
          onStep?.(done, OUD_SAMPLE_MAP.length);
          return;
        }
        const url = `${SAMPLE_BASE_URL}${entry.file}.mp3`;
        try {
          let resp: Response | undefined;
          if (cache) {
            resp = (await cache.match(url).catch(() => undefined)) || undefined;
          }
          if (!resp || !resp.ok) {
            resp = await fetch(url);
            if (cache && resp.ok) {
              try {
                await cache.put(url, resp.clone());
              } catch {
                // ignore cache write quota errors
              }
            }
          }
          if (resp.ok) {
            const raw = await resp.arrayBuffer();
            const decoded = await ctx.decodeAudioData(raw.slice(0));
            decodedSamples.set(entry.midi, trimLeadingSilence(ctx, decoded));
          }
        } catch {
          // Offline fallback handles missing samples seamlessly
        } finally {
          done++;
          onStep?.(done, OUD_SAMPLE_MAP.length);
        }
      })
    );

    loadedReady = true;
    loadPromise = null;
    return true;
  })();

  return loadPromise;
}

function findClosestSample(ctx: AudioContext, qMidi: number): {
  baseMidi: number;
  tuneCents: number;
  buffer: AudioBuffer;
} {
  if (decodedSamples.size === 0) {
    return { baseMidi: qMidi, tuneCents: 0, buffer: getOfflineFallbackBuffer(ctx, qMidi) };
  }
  let bestMidi = 50;
  let bestDist = Infinity;
  for (const m of decodedSamples.keys()) {
    const d = Math.abs(m - qMidi);
    if (d < bestDist) {
      bestDist = d;
      bestMidi = m;
    }
  }
  const meta = SAMPLE_META.get(bestMidi);
  const buffer = decodedSamples.get(bestMidi) || getOfflineFallbackBuffer(ctx, qMidi);
  return { baseMidi: bestMidi, tuneCents: meta ? meta.tuneCents : 0, buffer };
}

function cancelAndFadeGain(gainParam: AudioParam, atTime: number, fadeSec: number) {
  const paramWithHold = gainParam as AudioParam & { cancelAndHoldAtTime?: (t: number) => void };
  if (typeof paramWithHold.cancelAndHoldAtTime === "function") {
    paramWithHold.cancelAndHoldAtTime(atTime);
  } else {
    gainParam.cancelScheduledValues(atTime);
  }
  gainParam.setTargetAtTime(0.0001, atTime, Math.max(0.003, fadeSec / 4));
}

function dampCourse(courseIndex: number, ctx: AudioContext, atTime: number, fadeSec = 0.036) {
  const prev = courseVoices.get(courseIndex);
  if (!prev) return;
  courseVoices.delete(courseIndex);
  for (const v of prev.nodes) {
    try {
      cancelAndFadeGain(v.gain.gain, atTime, fadeSec);
      v.src.stop(atTime + fadeSec + 0.02);
    } catch {
      // ignore already stopped voice
    }
  }
  if (prev.lfo) {
    try {
      prev.lfo.stop(atTime + fadeSec + 0.02);
    } catch {
      // ignore
    }
  }
}

function pruneOldVoices(ctx: AudioContext, atTime: number) {
  while (activeVoices.size >= MAX_ACTIVE_VOICES) {
    const oldest = activeVoices.values().next().value;
    if (!oldest) break;
    activeVoices.delete(oldest);
    try {
      cancelAndFadeGain(oldest.gain.gain, atTime, 0.015);
      oldest.src.stop(atTime + 0.025);
    } catch {
      // ignore
    }
  }
}

function triggerSampledPluck(
  ctx: AudioContext,
  bus: GainNode,
  midi: number,
  velocity: number,
  startAt: number,
  holdSec: number,
  opts: {
    upstroke?: boolean;
    releaseSec?: number;
    vibrato?: boolean;
    gainScale?: number;
  } = {}
): CourseGroup {
  const q = roundQuarterMidi(midi);
  const { baseMidi, tuneCents, buffer } = findClosestSample(ctx, q);
  pruneOldVoices(ctx, startAt);

  const baseCents = (q - baseMidi) * 100 + tuneCents;
  const doubled = q >= 41;
  const velNorm = Math.max(0.18, Math.min(1, velocity / 127));
  const amp = (0.34 + velNorm * 0.48) * (opts.gainScale ?? 1);
  const releaseSec = opts.releaseSec ?? 0.24;
  const tailEnd = startAt + Math.max(0.05, holdSec);

  const lpf = ctx.createBiquadFilter();
  lpf.type = "lowpass";
  lpf.frequency.setValueAtTime(
    opts.upstroke ? 2200 + velNorm * 1400 : 3400 + velNorm * 2800,
    startAt
  );

  const masterGain = ctx.createGain();
  masterGain.gain.setValueAtTime(0.0001, startAt);
  masterGain.gain.linearRampToValueAtTime(amp, startAt + (opts.upstroke ? 0.006 : 0.003));
  masterGain.gain.setValueAtTime(amp, tailEnd);
  masterGain.gain.exponentialRampToValueAtTime(0.0001, tailEnd + releaseSec);

  lpf.connect(masterGain);
  masterGain.connect(bus);

  let lfo: OscillatorNode | null = null;
  let lfoGain: GainNode | null = null;
  if (opts.vibrato) {
    lfo = ctx.createOscillator();
    lfoGain = ctx.createGain();
    lfo.frequency.value = 5.1;
    lfoGain.gain.setValueAtTime(0, startAt);
    lfoGain.gain.linearRampToValueAtTime(7.0, startAt + 0.3);
    lfo.connect(lfoGain);
    lfo.start(startAt);
    lfo.stop(tailEnd + releaseSec + 0.03);
  }

  const created: VoiceNode[] = [];
  const s1 = ctx.createBufferSource();
  s1.buffer = buffer;
  s1.detune.value = baseCents;
  if (lfoGain) lfoGain.connect(s1.detune);
  const g1 = ctx.createGain();
  g1.gain.value = doubled ? 0.66 : 1.0;
  s1.connect(g1);
  g1.connect(lpf);
  s1.start(startAt);
  s1.stop(tailEnd + releaseSec + 0.02);
  const r1: VoiceNode = { src: s1, gain: masterGain };
  activeVoices.add(r1);
  s1.onended = () => activeVoices.delete(r1);
  created.push(r1);

  if (doubled) {
    const stagger = opts.upstroke ? 0.0016 : 0.0022;
    const s2 = ctx.createBufferSource();
    s2.buffer = buffer;
    s2.detune.value = baseCents + 2.6;
    if (lfoGain) lfoGain.connect(s2.detune);
    const g2 = ctx.createGain();
    g2.gain.value = 0.48;
    s2.connect(g2);
    g2.connect(lpf);
    s2.start(startAt + stagger);
    s2.stop(tailEnd + releaseSec + 0.02);
    const r2: VoiceNode = { src: s2, gain: masterGain };
    activeVoices.add(r2);
    s2.onended = () => activeVoices.delete(r2);
    created.push(r2);
  }

  return { nodes: created, lfo };
}

export function playOudSynthNote(
  ctx: AudioContext,
  midi: number,
  durSec = 0.85,
  velocity = 94,
  delaySec = 0,
  modeOverride?: OudSustainMode,
  preferredCourse?: number
): number {
  const bus = ensureOudBus(ctx);
  if (isContextSuspendedOrInterrupted(ctx)) {
    void ctx.resume().catch(() => {});
  }
  const startAt = ctx.currentTime + Math.max(0, delaySec);
  const pos = resolveOudPosition(midi, preferredCourse);
  const courseIdx = pos.courseIndex;
  const mode = modeOverride ?? sustainMode;

  dampCourse(courseIdx, ctx, startAt, 0.036);
  const group: CourseGroup = { nodes: [], lfo: null };
  courseVoices.set(courseIdx, group);

  const useTremolo =
    (mode === "tremolo" && durSec >= 0.65) || (mode === "auto" && durSec >= 1.3);
  const useDry = mode === "dry";
  const useVibrato = !useDry && !useTremolo && durSec >= 0.85;

  let holdSec = durSec;
  let releaseSec = 0.24;
  if (useDry) {
    holdSec = Math.min(durSec * 0.68, 0.34);
    releaseSec = 0.11;
  } else if (durSec < 0.42) {
    holdSec = durSec + 0.14;
    releaseSec = 0.18;
  } else if (mode === "ring") {
    holdSec = durSec + 0.65;
    releaseSec = 0.42;
  } else {
    holdSec = durSec + 0.28;
    releaseSec = 0.28;
  }

  const first = triggerSampledPluck(
    ctx,
    bus,
    pos.midi,
    velocity,
    startAt,
    useTremolo ? durSec + 0.25 : holdSec,
    {
      upstroke: false,
      releaseSec: useTremolo ? 0.24 : releaseSec,
      vibrato: useVibrato,
      gainScale: 0.92
    }
  );
  group.nodes.push(...first.nodes);
  group.lfo = first.lfo;

  if (useTremolo) {
    const tremStart = 0.21;
    const tremEnd = Math.max(tremStart + 0.14, durSec - 0.1);
    const step = 0.076;
    let t = tremStart;
    let up = true;
    while (t < tremEnd) {
      const prog = (t - tremStart) / Math.max(0.08, tremEnd - tremStart);
      const swell = 0.44 + 0.24 * Math.sin(Math.PI * Math.min(1, prog));
      const jitter = Math.sin(t * 91.3 + pos.midi) * 0.004;
      const strokeVel = Math.round(velocity * (up ? 0.72 : 0.85));
      const isLast = t + step >= tremEnd;
      const res = triggerSampledPluck(
        ctx,
        bus,
        pos.midi,
        strokeVel,
        startAt + t + jitter,
        isLast ? 0.3 : 0.22,
        {
          upstroke: up,
          releaseSec: isLast ? 0.26 : 0.12,
          gainScale: swell * (up ? 0.78 : 0.9)
        }
      );
      group.nodes.push(...res.nodes);
      t += step;
      up = !up;
    }
  }

  return courseIdx;
}

export function startHeldOudPluck(ctx: AudioContext, midi: number, courseIdx: number) {
  stopHeldOudPluck(ctx);
  if (isContextSuspendedOrInterrupted(ctx)) {
    void ctx.resume().catch(() => {});
  }
  const q = roundQuarterMidi(midi);
  const bus = ensureOudBus(ctx);
  playOudSynthNote(ctx, q, 2.0, 96, 0, sustainMode === "dry" ? "dry" : "ring", courseIdx);

  if (sustainMode === "tremolo" || sustainMode === "auto") {
    let up = true;
    const startTimer = setTimeout(() => {
      if (!heldFinger || heldFinger.courseIdx !== courseIdx) return;
      const tick = () => {
        if (!heldFinger || heldFinger.courseIdx !== courseIdx) return;
        triggerSampledPluck(ctx, bus, q, up ? 70 : 82, ctx.currentTime, 0.2, {
          upstroke: up,
          releaseSec: 0.14,
          gainScale: up ? 0.5 : 0.62
        });
        up = !up;
        const nextId = setTimeout(tick, 76);
        heldFinger.timers.push(nextId);
        scheduledTimers.add(nextId);
      };
      tick();
    }, 280);
    heldFinger = { midi: q, courseIdx, timers: [startTimer] };
    scheduledTimers.add(startTimer);
  } else {
    heldFinger = { midi: q, courseIdx, timers: [] };
  }
}

export function stopHeldOudPluck(ctx?: AudioContext | null) {
  if (!heldFinger) return;
  for (const id of heldFinger.timers) {
    clearTimeout(id);
    scheduledTimers.delete(id);
  }
  const cIdx = heldFinger.courseIdx;
  heldFinger = null;
  const activeCtx = ctx || busCtx;
  if (activeCtx && sustainMode === "dry") {
    dampCourse(cIdx, activeCtx, activeCtx.currentTime, 0.08);
  }
}

export function stopAllOudSynth(ctx?: AudioContext | null) {
  stopHeldOudPluck(ctx);
  for (const id of scheduledTimers) clearTimeout(id);
  scheduledTimers.clear();
  courseVoices.clear();
  const activeCtx = ctx || busCtx;
  if (!activeCtx) return;
  const now = activeCtx.currentTime;
  for (const v of activeVoices) {
    try {
      cancelAndFadeGain(v.gain.gain, now, 0.015);
      v.src.stop(now + 0.025);
    } catch {
      // ignore
    }
  }
  activeVoices.clear();
}
