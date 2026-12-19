import { Soundfont, SplendidGrandPiano } from "smplr";
import {
  AudioUnlockController,
  configureAudioSession,
  isContextSuspendedOrInterrupted,
  isIOSPhone,
  type AudioSessionMode
} from "./audio-unlock";
import {
  OUD_SAMPLE_MAP,
  getOudSustainMode,
  isOudSynthReady,
  loadOudSynth,
  playOudSynthNote,
  setOudSustainMode,
  startHeldOudPluck,
  stopAllOudSynth,
  stopHeldOudPluck,
  type OudSustainMode
} from "./oud-synth";

export { getOudSustainMode, setOudSustainMode, type AudioSessionMode, type OudSustainMode };

export interface InstrumentOption {
  id: string;
  name: string;
  kind: "splendid" | "sf" | "oud-synth";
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
  { id: "oud", name: "Arabic Oud (Studio Sampled)", kind: "oud-synth" }
];

// 26 strategically spaced MP-layer samples across the 88-key range (max +/-2 semitone shift).
// Loads ~1.0 MB in one parallel burst instead of 303 files across 5 sequential layers (~15-20 MB).
const FAST_GRAND_MIDIS = [
  27, 31, 35, 38, 41, 45, 48, 52, 55, 58, 60, 64, 67,
  71, 74, 77, 80, 83, 86, 89, 92, 95, 98, 102, 105, 108
];

const CACHE_NAME = "moosiq-samples-v2";

type LoadedInst = {
  inst: SplendidGrandPiano | Soundfont;
  tier: "fast" | "hd";
};

export type AudioStatus = "idle" | "loading" | "ready" | "hd" | "error";

export interface AudioProgress {
  status: AudioStatus;
  pct: number;
  loadedFiles: number;
  totalFiles: number;
  loadMs?: number;
}

let audioCtx: AudioContext | null = null;
const loaded = new Map<string, LoadedInst>();
const inFlight = new Map<string, Promise<LoadedInst | null>>();
const hdInFlight = new Set<string>();
const sustainedStops: { fn: (time?: number) => void; startedAt: number }[] = [];

const unlockController = new AudioUnlockController({
  getOrCreateCtx: () => ensureAudioCtx(),
  getExistingCtx: () => audioCtx
});

class ResilientProgressStorage {
  private cachePromise: Promise<Cache | null>;
  private done = 0;
  private total: number;
  private onStep?: (done: number, total: number) => void;

  constructor(total: number, onStep?: (done: number, total: number) => void) {
    this.total = Math.max(1, total);
    this.onStep = onStep;
    this.cachePromise =
      typeof window !== "undefined" && "caches" in window
        ? caches.open(CACHE_NAME).catch(() => null)
        : Promise.resolve(null);
  }

  async fetch(url: string): Promise<Response> {
    const cache = await this.cachePromise;
    if (cache) {
      try {
        const hit = await cache.match(url);
        if (hit && hit.ok) {
          this.done++;
          this.onStep?.(this.done, this.total);
          return hit;
        }
      } catch {
        // ignore cache read failure
      }
    }
    const resp = await fetch(url);
    if (cache && resp.ok) {
      try {
        await cache.put(url, resp.clone());
      } catch {
        // ignore quota or private-browsing cache write failure
      }
    }
    this.done++;
    this.onStep?.(this.done, this.total);
    return resp;
  }
}

export function ensureAudioCtx(): AudioContext {
  if (audioCtx && audioCtx.state === "closed") {
    audioCtx = null;
    loaded.clear();
    inFlight.clear();
    hdInFlight.clear();
    sustainedStops.length = 0;
  }
  if (!audioCtx) {
    const AC =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    audioCtx = new AC();
    unlockController.attachContext(audioCtx);
    configureAudioSession(unlockController.getSessionMode());
  }
  return audioCtx;
}

export function unlockAudio(): Promise<boolean> {
  return unlockController.unlock({ fromUserGesture: true });
}

export function setAudioSessionMode(mode: AudioSessionMode): boolean {
  return unlockController.setSessionMode(mode);
}

export function installAudioLifecycleHandlers(): () => void {
  return unlockController.installLifecycleHandlers();
}

export function isInstrumentReady(id: string): boolean {
  if (id === "oud") return isOudSynthReady();
  return loaded.has(id);
}

export async function loadInstrument(
  id: string,
  onProgress?: (p: AudioProgress) => void
): Promise<LoadedInst | null> {
  const info = INSTRUMENTS.find((i) => i.id === id) || INSTRUMENTS[0];
  if (info.kind === "oud-synth") {
    const ctx = ensureAudioCtx();
    const total = OUD_SAMPLE_MAP.length;
    if (isOudSynthReady()) {
      onProgress?.({ status: "hd", pct: 100, loadedFiles: total, totalFiles: total, loadMs: 0 });
      return null;
    }
    const t0 = performance.now();
    onProgress?.({ status: "loading", pct: 8, loadedFiles: 0, totalFiles: total });
    await loadOudSynth(ctx, (done, tot) => {
      const pct = Math.min(96, Math.max(8, Math.round((done / tot) * 94)));
      onProgress?.({ status: "loading", pct, loadedFiles: done, totalFiles: tot });
    });
    const loadMs = Math.round(performance.now() - t0);
    onProgress?.({ status: "hd", pct: 100, loadedFiles: total, totalFiles: total, loadMs });
    return null;
  }

  const existing = loaded.get(info.id);
  if (existing) {
    onProgress?.({
      status: existing.tier === "hd" ? "hd" : "ready",
      pct: 100,
      loadedFiles: 1,
      totalFiles: 1
    });
    return existing;
  }

  const pending = inFlight.get(info.id);
  if (pending) {
    onProgress?.({ status: "loading", pct: 25, loadedFiles: 0, totalFiles: 1 });
    return pending;
  }

  const ctx = ensureAudioCtx();
  const t0 = performance.now();
  const expectedFiles = info.kind === "splendid" ? FAST_GRAND_MIDIS.length : 1;
  onProgress?.({ status: "loading", pct: 4, loadedFiles: 0, totalFiles: expectedFiles });

  const promise = (async (): Promise<LoadedInst | null> => {
    try {
      const storage = new ResilientProgressStorage(expectedFiles, (done, total) => {
        const pct = Math.min(96, Math.max(8, Math.round((done / total) * 94)));
        onProgress?.({ status: "loading", pct, loadedFiles: done, totalFiles: total });
      });

      if (info.kind === "splendid") {
        // Stage 1: Fast Studio Concert Grand (26 spaced MP samples in 1 parallel burst, hardware Web Audio clock)
        const fastInst = new SplendidGrandPiano(ctx, {
          storage,
          decayTime: 0.72,
          volume: 112,
          disableScheduler: true,
          notesToLoad: {
            notes: FAST_GRAND_MIDIS,
            velocityRange: [68, 84]
          }
        } as ConstructorParameters<typeof SplendidGrandPiano>[1]);
        await fastInst.load;
        if (audioCtx !== ctx) return null;
        const entry: LoadedInst = { inst: fastInst, tier: "fast" };
        loaded.set(info.id, entry);
        const loadMs = Math.round(performance.now() - t0);
        onProgress?.({
          status: "ready",
          pct: 100,
          loadedFiles: expectedFiles,
          totalFiles: expectedFiles,
          loadMs
        });

        // Stage 2: Silently hydrate full 5-velocity-layer Studio HD grand in background.
        // Skip on iPhone/iPod to avoid WebKit Jetsam OOM from decoding 303 uncompressed PCM buffers.
        if (!isIOSPhone() && !hdInFlight.has(info.id)) {
          hdInFlight.add(info.id);
          const hdStorage = new ResilientProgressStorage(303);
          const fullInst = new SplendidGrandPiano(ctx, {
            storage: hdStorage,
            decayTime: 0.78,
            volume: 112,
            disableScheduler: true
          } as ConstructorParameters<typeof SplendidGrandPiano>[1]);
          void fullInst.load
            .then(() => {
              if (audioCtx !== ctx) return;
              loaded.set(info.id, { inst: fullInst, tier: "hd" });
              onProgress?.({
                status: "hd",
                pct: 100,
                loadedFiles: 303,
                totalFiles: 303,
                loadMs
              });
            })
            .catch(() => {})
            .finally(() => {
              hdInFlight.delete(info.id);
            });
        }
        return entry;
      }

      const sfInst = new Soundfont(ctx, {
        instrument: info.sf!,
        storage,
        volume: 105,
        disableScheduler: true
      } as ConstructorParameters<typeof Soundfont>[1]);
      await sfInst.load;
      if (audioCtx !== ctx) return null;
      const entry: LoadedInst = { inst: sfInst, tier: "hd" };
      loaded.set(info.id, entry);
      const loadMs = Math.round(performance.now() - t0);
      onProgress?.({ status: "hd", pct: 100, loadedFiles: 1, totalFiles: 1, loadMs });
      return entry;
    } catch {
      onProgress?.({ status: "error", pct: 0, loadedFiles: 0, totalFiles: expectedFiles });
      return null;
    } finally {
      if (audioCtx === ctx) inFlight.delete(info.id);
    }
  })();

  inFlight.set(info.id, promise);
  return promise;
}

export function playNoteSound(
  instId: string,
  midi: number,
  durSec = 0.7,
  velocity = 92,
  pedaled = false,
  delaySec = 0,
  preferredCourse?: number
) {
  if (instId === "oud") {
    const ctx = ensureAudioCtx();
    if (isContextSuspendedOrInterrupted(ctx)) {
      void ctx.resume().catch(() => {});
    }
    playOudSynthNote(ctx, midi, durSec, velocity, delaySec, undefined, preferredCourse);
    return;
  }
  const entry = loaded.get(instId);
  if (!entry) return;
  const ctx = ensureAudioCtx();
  if (isContextSuspendedOrInterrupted(ctx)) {
    void ctx.resume().catch(() => {});
  }
  const effDur = pedaled ? Math.max(durSec + 1.85, 3.1) : Math.max(0.28, durSec);
  const clampedVel = Math.max(12, Math.min(127, Math.round(velocity)));

  try {
    const startAt = Math.max(
      ctx.currentTime,
      delaySec > 0 ? ctx.currentTime + delaySec : ctx.currentTime
    );
    const opts: Record<string, unknown> = {
      note: midi,
      duration: effDur,
      time: startAt
    };

    if (entry.tier === "fast" && instId === "grand") {
      // Stage 1 loads the MP velocity layer (68..84): pin layer lookup to 76 and scale dynamics via gainOffset
      // so pp..f dynamics stay expressive and never miss a sample buffer.
      opts.velocity = 76;
      opts.gainOffset = Math.max(0.18, Math.min(1.65, Math.pow(clampedVel / 76, 1.35)));
    } else {
      opts.velocity = clampedVel;
    }

    const stopFn = entry.inst.start(opts as Parameters<SplendidGrandPiano["start"]>[0]);
    if (pedaled && typeof stopFn === "function") {
      sustainedStops.push({ fn: stopFn, startedAt: startAt });
    }
  } catch {
    // ignore single-note audio error
  }
}

export function releaseDamperPedalAudio() {
  const now = audioCtx ? audioCtx.currentTime : 0;
  const keep: typeof sustainedStops = [];
  while (sustainedStops.length) {
    const item = sustainedStops.pop()!;
    if (item.startedAt >= now - 0.025) {
      keep.push(item);
      continue;
    }
    try {
      item.fn(now + 0.04);
    } catch {
      // ignore
    }
  }
  for (const k of keep) sustainedStops.push(k);
}

export function startHeldOudSound(midi: number, courseIdx: number) {
  const ctx = ensureAudioCtx();
  startHeldOudPluck(ctx, midi, courseIdx);
}

export function stopHeldOudSound() {
  stopHeldOudPluck(audioCtx);
}

export function stopAllAudio(instId: string) {
  if (instId === "oud") {
    stopAllOudSynth(audioCtx);
    return;
  }
  while (sustainedStops.length) {
    const item = sustainedStops.pop()!;
    try {
      item.fn();
    } catch {
      // ignore
    }
  }
  const entry = loaded.get(instId);
  if (entry) {
    try {
      entry.inst.stop();
    } catch {
      // ignore
    }
  }
}

export function playMetronomeClick(accent: boolean) {
  const ctx = ensureAudioCtx();
  if (isContextSuspendedOrInterrupted(ctx)) {
    void ctx.resume().catch(() => {});
  }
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
