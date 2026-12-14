import { CacheStorage, Soundfont, SplendidGrandPiano } from "smplr";

export interface InstrumentOption {
  id: string;
  name: string;
  kind: "splendid" | "sf";
  sf?: string;
}

export const INSTRUMENTS: InstrumentOption[] = [
  { id: "grand", name: "Concert Grand Piano", kind: "splendid" },
  { id: "bright", name: "Bright Acoustic Piano", kind: "sf", sf: "bright_acoustic_piano" },
  { id: "epiano", name: "Electric Piano (Rhodes)", kind: "sf", sf: "electric_piano_1" },
  { id: "organ", name: "Cathedral Pipe Organ", kind: "sf", sf: "church_organ" },
  { id: "hammond", name: "Drawbar Organ", kind: "sf", sf: "drawbar_organ" },
  { id: "harpsi", name: "Harpsichord", kind: "sf", sf: "harpsichord" },
  { id: "strings", name: "Warm Strings", kind: "sf", sf: "string_ensemble_1" },
  { id: "celesta", name: "Celesta / Music Box", kind: "sf", sf: "celesta" },
  { id: "marimba", name: "Concert Marimba", kind: "sf", sf: "marimba" },
  { id: "nylon", name: "Acoustic Plucked (Oud preview)", kind: "sf", sf: "acoustic_guitar_nylon" }
];

type LoadedInst = SplendidGrandPiano | Soundfont;

let audioCtx: AudioContext | null = null;
const storage = new CacheStorage("moosiq-samples-v1");
const loaded = new Map<string, LoadedInst>();
const sustainedStops: ((time?: number) => void)[] = [];

export type AudioStatus = "idle" | "loading" | "ready" | "fallback";

export function ensureAudioCtx(): AudioContext {
  if (!audioCtx) {
    const AC = window.AudioContext || (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    audioCtx = new AC();
  }
  if (audioCtx.state === "suspended") {
    void audioCtx.resume();
  }
  return audioCtx;
}

export async function loadInstrument(id: string, onStatus?: (s: AudioStatus) => void): Promise<LoadedInst | null> {
  const info = INSTRUMENTS.find((i) => i.id === id) || INSTRUMENTS[0];
  if (loaded.has(info.id)) {
    onStatus?.("ready");
    return loaded.get(info.id)!;
  }
  const ctx = ensureAudioCtx();
  onStatus?.("loading");
  try {
    const inst: LoadedInst =
      info.kind === "splendid"
        ? new SplendidGrandPiano(ctx, { storage, decayTime: 0.78, volume: 112 })
        : new Soundfont(ctx, { instrument: info.sf!, storage, volume: 105 });
    await inst.loaded();
    loaded.set(info.id, inst);
    onStatus?.("ready");
    return inst;
  } catch {
    onStatus?.("fallback");
    return null;
  }
}

function fallbackPlay(midi: number, durSec: number, vel: number) {
  const ctx = ensureAudioCtx();
  const now = ctx.currentTime;
  const freq = 440 * Math.pow(2, (midi - 69) / 12);
  const master = ctx.createGain();
  const filter = ctx.createBiquadFilter();
  filter.type = "lowpass";
  filter.frequency.setValueAtTime(Math.min(5200, freq * 6), now);
  filter.frequency.exponentialRampToValueAtTime(Math.max(460, freq * 1.8), now + Math.max(0.4, durSec));
  const amp = (vel / 127) * 0.2;
  master.gain.setValueAtTime(0.0001, now);
  master.gain.linearRampToValueAtTime(amp, now + 0.009);
  master.gain.exponentialRampToValueAtTime(amp * 0.42, now + 0.24);
  master.gain.exponentialRampToValueAtTime(0.0005, now + Math.max(0.5, durSec + 0.35));
  [1, 2, 3.004].forEach((r, i) => {
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.type = i === 0 ? "triangle" : "sine";
    o.frequency.setValueAtTime(freq * r, now);
    g.gain.value = [1, 0.36, 0.12][i];
    o.connect(g);
    g.connect(filter);
    o.start(now);
    o.stop(now + Math.max(0.55, durSec + 0.4));
  });
  filter.connect(master);
  master.connect(ctx.destination);
}

export function playNoteSound(
  instId: string,
  midi: number,
  durSec = 0.7,
  velocity = 92,
  pedaled = false,
  delaySec = 0,
  onStatus?: (s: AudioStatus) => void
) {
  const ctx = ensureAudioCtx();
  const inst = loaded.get(instId);
  const effDur = pedaled ? Math.max(durSec + 1.9, 3.2) : Math.max(0.28, durSec);
  if (inst) {
    try {
      const opts: { note: number; velocity: number; duration: number; time?: number } = {
        note: midi,
        velocity,
        duration: effDur
      };
      if (delaySec > 0) opts.time = ctx.currentTime + delaySec;
      const stopFn = inst.start(opts);
      if (pedaled && typeof stopFn === "function") sustainedStops.push(stopFn);
      return;
    } catch {
      // fall through
    }
  } else {
    void loadInstrument(instId, onStatus);
  }
  fallbackPlay(midi, effDur, velocity);
}

export function releaseDamperPedalAudio() {
  const t = audioCtx ? audioCtx.currentTime + 0.05 : undefined;
  while (sustainedStops.length) {
    const fn = sustainedStops.pop();
    try {
      fn?.(t);
    } catch {
      // ignore
    }
  }
}

export function stopAllAudio(instId: string) {
  releaseDamperPedalAudio();
  const inst = loaded.get(instId);
  if (inst) {
    try {
      inst.stop();
    } catch {
      // ignore
    }
  }
}

export function playMetronomeClick(accent: boolean) {
  const ctx = ensureAudioCtx();
  const now = ctx.currentTime;
  const o = ctx.createOscillator();
  const g = ctx.createGain();
  o.type = "sine";
  o.frequency.setValueAtTime(accent ? 1320 : 880, now);
  g.gain.setValueAtTime(0.0001, now);
  g.gain.linearRampToValueAtTime(accent ? 0.11 : 0.06, now + 0.003);
  g.gain.exponentialRampToValueAtTime(0.0005, now + 0.045);
  o.connect(g);
  g.connect(ctx.destination);
  o.start(now);
  o.stop(now + 0.055);
}

// Real-time YIN pitch + loudness (RMS) detector for acoustic and digital pianos over mic
export function detectPitchYIN(buf: Float32Array, sampleRate: number): { freq: number; rms: number } {
  let rms = 0;
  for (let i = 0; i < buf.length; i++) rms += buf[i] * buf[i];
  rms = Math.sqrt(rms / buf.length);
  if (rms < 0.015) return { freq: -1, rms };

  const half = Math.floor(buf.length / 2);
  const minLag = Math.floor(sampleRate / 1200);
  const maxLag = Math.min(half - 1, Math.floor(sampleRate / 70));
  const diff = new Float32Array(maxLag + 1);
  for (let tau = minLag; tau <= maxLag; tau++) {
    let sum = 0;
    for (let i = 0; i < half; i++) {
      const d = buf[i] - buf[i + tau];
      sum += d * d;
    }
    diff[tau] = sum;
  }
  const cmnd = new Float32Array(maxLag + 1);
  cmnd[0] = 1;
  let running = 0;
  let bestTau = -1;
  for (let tau = 1; tau <= maxLag; tau++) {
    running += diff[tau];
    cmnd[tau] = running ? (diff[tau] * tau) / running : 1;
    if (tau >= minLag && cmnd[tau] < 0.14) {
      while (tau + 1 <= maxLag && cmnd[tau + 1] < cmnd[tau]) tau++;
      bestTau = tau;
      break;
    }
  }
  return { freq: bestTau < 0 ? -1 : sampleRate / bestTau, rms };
}
