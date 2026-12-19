import assert from "node:assert/strict";
import test from "node:test";
import {
  AudioUnlockController,
  configureAudioSession,
  isContextSuspendedOrInterrupted,
  isIOSPhone,
  kickSilentAudioBuffer,
  type AudioSessionNavigator,
  type SilentAudioElement
} from "./audio-unlock.ts";

class FakeEventTarget {
  private listeners = new Map<string, Set<EventListener>>();

  addEventListener(type: string, listener: EventListener) {
    let set = this.listeners.get(type);
    if (!set) {
      set = new Set();
      this.listeners.set(type, set);
    }
    set.add(listener);
  }

  removeEventListener(type: string, listener: EventListener) {
    this.listeners.get(type)?.delete(listener);
  }

  dispatch(type: string) {
    for (const fn of this.listeners.get(type) ?? []) {
      fn({ type } as Event);
    }
  }

  listenerCount(type?: string): number {
    if (type) return this.listeners.get(type)?.size ?? 0;
    let total = 0;
    for (const set of this.listeners.values()) total += set.size;
    return total;
  }
}

class FakeAudioContext extends FakeEventTarget {
  state: AudioContextState | "interrupted";
  resumeCalls = 0;
  bufferSourceStarts = 0;
  readonly destination = {} as AudioDestinationNode;
  callOrder: string[] = [];
  private resumeResolvers: (() => void)[] = [];
  deferResume = false;

  constructor(initialState: AudioContextState | "interrupted" = "suspended") {
    super();
    this.state = initialState;
  }

  createBuffer(_channels: number, _length: number, _sampleRate: number): AudioBuffer {
    return {} as AudioBuffer;
  }

  createBufferSource(): AudioBufferSourceNode {
    const self = this;
    return {
      buffer: null,
      connect() {
        return self.destination;
      },
      start() {
        self.bufferSourceStarts++;
        self.callOrder.push("kick");
      }
    } as unknown as AudioBufferSourceNode;
  }

  resume(): Promise<void> {
    this.resumeCalls++;
    this.callOrder.push("resume");
    if (this.deferResume) {
      return new Promise<void>((resolve) => {
        this.resumeResolvers.push(() => {
          this.state = "running";
          resolve();
        });
      });
    }
    this.state = "running";
    return Promise.resolve();
  }

  finishResume() {
    while (this.resumeResolvers.length) {
      this.resumeResolvers.shift()!();
    }
  }

  setState(next: AudioContextState | "interrupted") {
    this.state = next;
    this.dispatch("statechange");
  }
}

function makeFakeAudioEl() {
  const attrs = new Map<string, string>();
  let playCalls = 0;
  const el: SilentAudioElement & {
    attrs: Map<string, string>;
    getPlayCalls: () => number;
  } = {
    src: "",
    playsInline: false,
    loop: true,
    preload: "",
    disableRemotePlayback: false,
    attrs,
    getPlayCalls: () => playCalls,
    setAttribute(name: string, value: string) {
      attrs.set(name, value);
    },
    play() {
      playCalls++;
      return Promise.resolve();
    }
  };
  return el;
}

test("isContextSuspendedOrInterrupted detects suspended and interrupted states only", () => {
  assert.equal(isContextSuspendedOrInterrupted({ state: "suspended" }), true);
  assert.equal(
    isContextSuspendedOrInterrupted({ state: "interrupted" as AudioContextState }),
    true
  );
  assert.equal(isContextSuspendedOrInterrupted({ state: "running" }), false);
  assert.equal(isContextSuspendedOrInterrupted({ state: "closed" }), false);
});

test("isIOSPhone matches iPhone and iPod user agents and excludes iPad and desktop", () => {
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1"
    ),
    true
  );
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (iPod touch; CPU iPhone OS 15_0 like Mac OS X) AppleWebKit/605.1.15"
    ),
    true
  );
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (iPad; CPU OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1"
    ),
    false
  );
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15"
    ),
    false
  );
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
    ),
    false
  );
  assert.equal(
    isIOSPhone(
      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:125.0) Gecko/20100101 Firefox/125.0"
    ),
    false
  );
});

test("configureAudioSession sets playback and play-and-record and tolerates unsupported or throwing setters", () => {
  const nav: AudioSessionNavigator = { audioSession: { type: "ambient" } };
  assert.equal(configureAudioSession("playback", nav), true);
  assert.equal(nav.audioSession?.type, "playback");
  assert.equal(configureAudioSession("play-and-record", nav), true);
  assert.equal(nav.audioSession?.type, "play-and-record");

  assert.equal(configureAudioSession("playback", {}), false);
  assert.equal(configureAudioSession("playback", null), false);

  const throwingNav: AudioSessionNavigator = {
    audioSession: {
      set type(_v: string) {
        throw new Error("not allowed");
      }
    }
  };
  assert.equal(configureAudioSession("playback", throwingNav), false);
});

test("kickSilentAudioBuffer starts a 1-sample buffer source synchronously", () => {
  const ctx = new FakeAudioContext("suspended");
  kickSilentAudioBuffer(ctx as unknown as AudioContext);
  assert.equal(ctx.bufferSourceStarts, 1);
});

test("AudioUnlockController.unlock runs kick + resume synchronously, handles interrupted state, and skips HTMLAudio when audioSession works", async () => {
  const ctx = new FakeAudioContext("suspended");
  ctx.deferResume = true;
  const nav: AudioSessionNavigator = { audioSession: { type: "ambient" } };
  let createdAudio = 0;

  const ctrl = new AudioUnlockController({
    getOrCreateCtx: () => ctx as unknown as AudioContext,
    getExistingCtx: () => ctx as unknown as AudioContext,
    nav,
    win: null,
    doc: null,
    createAudioEl: () => {
      createdAudio++;
      return makeFakeAudioEl();
    }
  });

  const p = ctrl.unlock({ fromUserGesture: true });
  // Both kick and resume must have executed synchronously before awaiting
  assert.deepEqual(ctx.callOrder, ["kick", "resume"]);
  assert.equal(nav.audioSession?.type, "playback");
  assert.equal(createdAudio, 0);

  ctx.finishResume();
  assert.equal(await p, true);

  // Interrupted state recovery
  ctx.deferResume = false;
  ctx.setState("interrupted");
  assert.equal(await ctrl.unlock({ fromUserGesture: true }), true);
  assert.equal(ctx.resumeCalls, 2);
  assert.equal(ctx.bufferSourceStarts, 2);
});

test("AudioUnlockController uses non-looping playsInline silent HTMLAudio fallback when audioSession is absent", async () => {
  const ctx = new FakeAudioContext("suspended");
  const fakeEl = makeFakeAudioEl();
  let createCount = 0;

  const ctrl = new AudioUnlockController({
    getOrCreateCtx: () => ctx as unknown as AudioContext,
    getExistingCtx: () => ctx as unknown as AudioContext,
    nav: {},
    win: null,
    doc: null,
    createAudioEl: () => {
      createCount++;
      return fakeEl;
    }
  });

  assert.equal(await ctrl.unlock({ fromUserGesture: true }), true);
  assert.equal(createCount, 1);
  assert.equal(fakeEl.getPlayCalls(), 1);
  assert.equal(fakeEl.playsInline, true);
  assert.equal(fakeEl.attrs.get("playsinline"), "");
  assert.equal(fakeEl.loop, false);
  assert.equal(fakeEl.preload, "auto");
  assert.equal(fakeEl.disableRemotePlayback, true);
  assert.ok(fakeEl.src.startsWith("data:audio/wav;base64,"));

  // Subsequent unlock while already running and primed does not replay silent audio
  assert.equal(await ctrl.unlock({ fromUserGesture: true }), true);
  assert.equal(fakeEl.getPlayCalls(), 1);

  // After interruption, re-primes the same element lazily without creating a second one
  ctx.setState("interrupted");
  assert.equal(await ctrl.unlock({ fromUserGesture: true }), true);
  assert.equal(createCount, 1);
  assert.equal(fakeEl.getPlayCalls(), 2);
});

test("installLifecycleHandlers unlocks on gesture events, becomes no-op once running, recovers on visibility/pageshow, and cleans up", async () => {
  const win = new FakeEventTarget();
  const doc = Object.assign(new FakeEventTarget(), { visibilityState: "visible" });
  const nav: AudioSessionNavigator = { audioSession: { type: "ambient" } };
  let ctx: FakeAudioContext | null = null;

  const ctrl = new AudioUnlockController({
    getOrCreateCtx: () => {
      if (!ctx) ctx = new FakeAudioContext("suspended");
      return ctx as unknown as AudioContext;
    },
    getExistingCtx: () => ctx as unknown as AudioContext | null,
    win: win as unknown as EventTarget,
    doc: doc as unknown as EventTarget & { visibilityState: string },
    nav,
    createAudioEl: () => makeFakeAudioEl()
  });

  const teardown = ctrl.installLifecycleHandlers();

  // First gesture creates + unlocks AudioContext
  win.dispatch("touchstart");
  assert.ok(ctx !== null);
  const createdCtx = ctx as FakeAudioContext;
  assert.equal(createdCtx.resumeCalls, 1);
  assert.equal(createdCtx.state, "running");
  await Promise.resolve();

  // Once running and unlocked, subsequent gestures are no-ops
  win.dispatch("touchend");
  win.dispatch("pointerdown");
  win.dispatch("mousedown");
  win.dispatch("click");
  win.dispatch("keydown");
  assert.equal(createdCtx.resumeCalls, 1);

  // Hiding marks re-unlock needed; returning visible re-applies session and resumes if interrupted
  doc.visibilityState = "hidden";
  doc.dispatch("visibilitychange");

  nav.audioSession!.type = "ambient";
  createdCtx.setState("interrupted");
  doc.visibilityState = "visible";
  doc.dispatch("visibilitychange");
  assert.equal(nav.audioSession!.type, "playback");
  assert.equal(createdCtx.resumeCalls, 2);

  // pageshow also re-applies session and resumes suspended context
  nav.audioSession!.type = "ambient";
  createdCtx.setState("suspended");
  win.dispatch("pageshow");
  assert.equal(nav.audioSession!.type, "playback");
  assert.equal(createdCtx.resumeCalls, 3);

  // Each gesture type re-unlocks after backgrounding/suspension
  for (const evt of ["touchend", "pointerdown", "click", "keydown"]) {
    const before = createdCtx.resumeCalls;
    doc.visibilityState = "hidden";
    doc.dispatch("visibilitychange");
    createdCtx.setState("suspended");
    win.dispatch(evt);
    await Promise.resolve();
    assert.equal(createdCtx.resumeCalls, before + 1, `expected ${evt} to unlock`);
  }

  // Teardown removes all listeners
  teardown();
  assert.equal(win.listenerCount(), 0);
  assert.equal(doc.listenerCount(), 0);
});
