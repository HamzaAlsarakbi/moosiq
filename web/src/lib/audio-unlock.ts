export type AudioSessionMode = "playback" | "play-and-record";

export interface AudioSessionNavigator {
  audioSession?: {
    type?: string;
  };
}

export interface SilentAudioElement {
  src: string;
  playsInline: boolean;
  loop: boolean;
  preload: string;
  disableRemotePlayback?: boolean;
  setAttribute?: (name: string, value: string) => void;
  play: () => Promise<void> | void;
}

export interface AudioUnlockDeps {
  getOrCreateCtx: () => AudioContext;
  getExistingCtx: () => AudioContext | null;
  win?: EventTarget | null;
  doc?: (EventTarget & { visibilityState?: string }) | null;
  nav?: AudioSessionNavigator | null;
  createAudioEl?: () => SilentAudioElement | null;
}

const SILENT_WAV_DATA_URI =
  "data:audio/wav;base64,UklGRigAAABXQVZFZm10IBIAAAABAAEARKwAAIhYAQACABAAAABkYXRhAgAAAAEA";

const GESTURE_EVENTS = [
  "touchstart",
  "touchend",
  "pointerdown",
  "mousedown",
  "click",
  "keydown"
] as const;

export function isContextSuspendedOrInterrupted(ctx: Pick<AudioContext, "state">): boolean {
  return ctx.state === "suspended" || (ctx.state as string) === "interrupted";
}

export function isIOSPhone(userAgent?: string): boolean {
  const ua = userAgent ?? (typeof navigator !== "undefined" ? navigator.userAgent : "");
  return /iPhone|iPod/i.test(ua);
}

export function configureAudioSession(
  mode: AudioSessionMode,
  nav?: AudioSessionNavigator | null
): boolean {
  const target =
    nav === undefined
      ? typeof navigator !== "undefined"
        ? (navigator as unknown as AudioSessionNavigator)
        : null
      : nav;
  if (!target || !target.audioSession || typeof target.audioSession !== "object") {
    return false;
  }
  try {
    target.audioSession.type = mode;
    return true;
  } catch {
    return false;
  }
}

export function kickSilentAudioBuffer(ctx: AudioContext): void {
  try {
    const buf = ctx.createBuffer(1, 1, 22050);
    const src = ctx.createBufferSource();
    src.buffer = buf;
    src.connect(ctx.destination);
    src.start(0);
  } catch {
    // ignore Web Audio errors on closed or restricted contexts
  }
}

function defaultCreateAudioEl(): SilentAudioElement | null {
  if (typeof Audio === "undefined") return null;
  return new Audio() as unknown as SilentAudioElement;
}

export class AudioUnlockController {
  private readonly getOrCreateCtx: () => AudioContext;
  private readonly getExistingCtx: () => AudioContext | null;
  private readonly win: EventTarget | null;
  private readonly doc: (EventTarget & { visibilityState?: string }) | null;
  private readonly nav: AudioSessionNavigator | null;
  private readonly createAudioEl: () => SilentAudioElement | null;

  private sessionMode: AudioSessionMode = "playback";
  private needsUnlock = true;
  private htmlAudioPrimed = false;
  private silentAudioEl: SilentAudioElement | null = null;
  private attachedCtx: AudioContext | null = null;
  private attachedStateHandler: (() => void) | null = null;

  constructor(deps: AudioUnlockDeps) {
    this.getOrCreateCtx = deps.getOrCreateCtx;
    this.getExistingCtx = deps.getExistingCtx;
    this.win = deps.win === undefined ? (typeof window !== "undefined" ? window : null) : deps.win;
    this.doc =
      deps.doc === undefined ? (typeof document !== "undefined" ? document : null) : deps.doc;
    this.nav =
      deps.nav === undefined
        ? typeof navigator !== "undefined"
          ? (navigator as unknown as AudioSessionNavigator)
          : null
        : deps.nav;
    this.createAudioEl = deps.createAudioEl ?? defaultCreateAudioEl;
  }

  getSessionMode(): AudioSessionMode {
    return this.sessionMode;
  }

  setSessionMode(mode: AudioSessionMode): boolean {
    this.sessionMode = mode;
    return configureAudioSession(mode, this.nav);
  }

  attachContext(ctx: AudioContext): void {
    if (this.attachedCtx === ctx) return;
    if (this.attachedCtx && this.attachedStateHandler) {
      this.attachedCtx.removeEventListener("statechange", this.attachedStateHandler);
    }
    const handler = () => {
      if (isContextSuspendedOrInterrupted(ctx) || ctx.state === "closed") {
        this.needsUnlock = true;
        this.htmlAudioPrimed = false;
      }
    };
    ctx.addEventListener("statechange", handler);
    this.attachedCtx = ctx;
    this.attachedStateHandler = handler;
  }

  private primeSilentAudio(): void {
    if (!this.silentAudioEl) {
      const el = this.createAudioEl();
      if (!el) return;
      el.src = SILENT_WAV_DATA_URI;
      el.playsInline = true;
      el.setAttribute?.("playsinline", "");
      el.loop = false;
      el.preload = "auto";
      try {
        // Keep the silent fallback element out of iOS Lock Screen / Control Center Now Playing.
        el.disableRemotePlayback = true;
      } catch {
        // ignore if unsupported or read-only
      }
      this.silentAudioEl = el;
    }

    this.htmlAudioPrimed = true;
    try {
      const res = this.silentAudioEl.play();
      if (res && typeof (res as Promise<void>).catch === "function") {
        (res as Promise<void>).catch(() => {
          this.htmlAudioPrimed = false;
        });
      }
    } catch {
      this.htmlAudioPrimed = false;
    }
  }

  async unlock(opts?: { fromUserGesture?: boolean }): Promise<boolean> {
    const ctx = this.getOrCreateCtx();
    this.attachContext(ctx);
    const audioSessionOk = configureAudioSession(this.sessionMode, this.nav);

    if (opts?.fromUserGesture !== false && !audioSessionOk && !this.htmlAudioPrimed) {
      this.primeSilentAudio();
    }

    let resumePromise: Promise<void> | null = null;
    if (isContextSuspendedOrInterrupted(ctx) || this.needsUnlock) {
      kickSilentAudioBuffer(ctx);
      try {
        resumePromise = ctx.resume();
      } catch {
        resumePromise = null;
      }
    }

    if (resumePromise) {
      try {
        await resumePromise;
      } catch {
        // ignore resume rejection; state check below reports actual status
      }
    }

    this.needsUnlock = ctx.state !== "running";
    return ctx.state === "running";
  }

  installLifecycleHandlers(): () => void {
    const onGesture = () => {
      const ctx = this.getExistingCtx();
      if (!ctx || this.needsUnlock || isContextSuspendedOrInterrupted(ctx)) {
        void this.unlock({ fromUserGesture: true });
      }
    };

    const onForeground = () => {
      configureAudioSession(this.sessionMode, this.nav);
      const ctx = this.getExistingCtx();
      if (ctx && isContextSuspendedOrInterrupted(ctx)) {
        try {
          void Promise.resolve(ctx.resume()).catch(() => {});
        } catch {
          // ignore
        }
      }
    };

    const onVisibilityChange = () => {
      if (this.doc?.visibilityState === "hidden") {
        this.needsUnlock = true;
        this.htmlAudioPrimed = false;
        return;
      }
      onForeground();
    };

    const gestureOpts: AddEventListenerOptions = { capture: true, passive: true };
    if (this.win) {
      for (const evt of GESTURE_EVENTS) {
        this.win.addEventListener(evt, onGesture, gestureOpts);
      }
      this.win.addEventListener("pageshow", onForeground);
      this.win.addEventListener("focus", onForeground);
    }
    if (this.doc) {
      this.doc.addEventListener("visibilitychange", onVisibilityChange);
    }

    return () => {
      if (this.win) {
        for (const evt of GESTURE_EVENTS) {
          this.win.removeEventListener(evt, onGesture, { capture: true });
        }
        this.win.removeEventListener("pageshow", onForeground);
        this.win.removeEventListener("focus", onForeground);
      }
      if (this.doc) {
        this.doc.removeEventListener("visibilitychange", onVisibilityChange);
      }
    };
  }
}
