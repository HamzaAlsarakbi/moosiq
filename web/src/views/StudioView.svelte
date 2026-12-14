<script lang="ts">
  import { onDestroy, onMount, untrack } from "svelte";
  import { fetchSong, logPractice } from "../lib/api";
  import {
    ensureAudioCtx,
    INSTRUMENTS,
    isInstrumentReady,
    loadInstrument,
    playMetronomeClick,
    playNoteSound,
    releaseDamperPedalAudio,
    stopAllAudio,
    unlockAudio,
    type AudioProgress,
    type AudioStatus
  } from "../lib/audio";
  import { detectPianoNotesPolyphonic, PolyphonicMicTracker } from "../lib/pitch";
  import { renderSheet, type VFMeasureBox, type VFNoteRef } from "../lib/sheet";
  import type { NoteEvent, SongPayload } from "../lib/types";

  let {
    slug,
    initialView,
    demo = false,
    onToast
  }: {
    slug: string;
    initialView?: "tiles" | "sheet" | "split";
    demo?: boolean;
    onToast: (m: string) => void;
  } = $props();

  const PREFS_KEY = "moosiq:song-prefs:v1";
  interface SongPrefs {
    mode?: "train" | "listen";
    view?: "tiles" | "sheet" | "split";
    hand?: "both" | "R" | "L";
    instId?: string;
    speedPct?: number;
    showPedal?: boolean;
    rubato?: boolean;
    showNames?: boolean;
    showChords?: boolean;
    metronome?: boolean;
    loopOn?: boolean;
    loopA?: number;
    loopB?: number;
  }

  function readAllPrefs(): Record<string, SongPrefs> {
    try {
      const raw = localStorage.getItem(PREFS_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return parsed && typeof parsed === "object" ? parsed : {};
    } catch {
      return {};
    }
  }

  function readSongPrefs(songSlug: string): SongPrefs {
    return readAllPrefs()[songSlug] || {};
  }

  function saveSongPrefs(songSlug: string) {
    if (!songSlug) return;
    try {
      const all = readAllPrefs();
      all[songSlug] = {
        mode,
        view,
        hand,
        instId,
        speedPct,
        showPedal,
        rubato,
        showNames,
        showChords,
        metronome,
        loopOn,
        loopA,
        loopB
      };
      localStorage.setItem(PREFS_KEY, JSON.stringify(all));
    } catch {
      // ignore storage quota/private-mode errors
    }
  }

  const NOTE_NAMES = ["C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"];
  const BLACK_SET = new Set([1, 3, 6, 8, 10]);
  const midiName = (m: number) => NOTE_NAMES[m % 12] + (Math.floor(m / 12) - 1);

  let song = $state<SongPayload | null>(null);
  let loadErr = $state("");
  let view = $state<"tiles" | "sheet" | "split">("tiles");
  let mode = $state<"train" | "listen">("train");
  let hand = $state<"both" | "R" | "L">("both");
  let instId = $state("grand");
  let audioStatus = $state<AudioStatus>("idle");
  let audioPct = $state(0);
  let audioLoadMs = $state<number | null>(null);
  let audioLoading = $derived(audioStatus === "loading" || audioStatus === "idle");
  let speedPct = $state(100);
  let showPedal = $state(true);
  let rubato = $state(true);
  let showNames = $state(true);
  let showChords = $state(true);
  let metronome = $state(false);
  let loopOn = $state(false);
  let loopA = $state(1);
  let loopB = $state(4);
  let playing = $state(false);
  let micEnabled = $state(false);
  let midiDeviceName = $state("");
  let prefsLoadedSlug = "";

  $effect(() => {
    if (initialView) view = initialView;
  });

  // Persist per-song choices whenever the user changes a studio control (never across a slug transition)
  $effect(() => {
    void mode;
    void view;
    void hand;
    void instId;
    void speedPct;
    void showPedal;
    void rubato;
    void showNames;
    void showChords;
    void metronome;
    void loopOn;
    void loopA;
    void loopB;
    const targetSlug = slug;
    if (prefsLoadedSlug === targetSlug && targetSlug) {
      saveSongPrefs(targetSlug);
    }
  });

  // Live HUD reactive display state
  let hudState = $state<"idle" | "listen" | "wait" | "flow">("idle");
  let hudText = $state("Ready · Press Play (Space).");
  let hudBpmText = $state("48.0 BPM");
  let hudBpmColor = $state("var(--ink)");
  let hudDynMark = $state("");
  let hudDynTouch = $state("");
  let micHeard = $state("idle");
  let micLevelPct = $state(0);
  let hitsCount = $state(0);
  let totalActiveCount = $state(0);
  let pedalDownVisual = $state(false);
  let pedalCueVisual = $state(false);
  let curBarDisplay = $state(1);
  let scrubPct = $state(0);
  let scrubTimeText = $state("Bar 1");
  let sheetPage = $state(0);
  let sheetTotalPages = $state(1);
  let sheetRangeLabel = $state("");

  let canvasEl: HTMLCanvasElement | null = $state(null);
  let vfStageEl: HTMLDivElement | null = $state(null);
  let vfCursorEl: HTMLDivElement | null = $state(null);
  let scrubTrackEl: HTMLDivElement | null = $state(null);

  // Non-reactive high-frequency engine state (60fps canvas + audio)
  let minMidi = 48;
  let maxMidi = 84;
  let whiteKeys: number[] = [];
  let keyMap: Record<number, { midi: number; black: boolean; whiteIndex: number }> = {};
  let beat = -1.2;
  let waiting: NoteEvent[] = [];
  let pressed: Record<number, number> = {};
  let sparks: { x: number; y: number; vx: number; vy: number; life: number; color: string }[] = [];
  let frame = 0;
  let lastTs = 0;
  let lastMetroBeat = -99;
  let userPedalDown = false;
  let autoPedalDown = false;
  let micLevel = 0;
  let sessionStartTs = 0;
  let w = 0;
  let h = 0;
  let ctx: CanvasRenderingContext2D | null = null;
  let vfMeasures: VFMeasureBox[] = [];
  let vfNoteEls: VFNoteRef[] = [];
  let micStream: MediaStream | null = null;
  let micAnalyser: AnalyserNode | null = null;
  let micTimeBuf: Float32Array<ArrayBuffer> | null = null;
  let micFreqBuf: Float32Array<ArrayBuffer> | null = null;
  const micTracker = new PolyphonicMicTracker({ minMidi: 48, maxMidi: 84, confirmFrames: 3, retriggerMs: 150, releaseFrames: 3, maxDriftCents: 9 });

  function setKeyboardRange(loIn: number, hiIn: number) {
    let lo = Math.max(21, loIn);
    let hi = Math.min(108, hiIn);
    while (BLACK_SET.has(lo % 12) && lo > 21) lo--;
    while (BLACK_SET.has(hi % 12) && hi < 108) hi++;
    minMidi = lo;
    maxMidi = hi;
    whiteKeys = [];
    keyMap = {};
    for (let m = minMidi; m <= maxMidi; m++) {
      if (!BLACK_SET.has(m % 12)) {
        keyMap[m] = { midi: m, black: false, whiteIndex: whiteKeys.length };
        whiteKeys.push(m);
      }
    }
    for (let m = minMidi; m <= maxMidi; m++) {
      if (BLACK_SET.has(m % 12)) keyMap[m] = { midi: m, black: true, whiteIndex: keyMap[m - 1].whiteIndex };
    }
    micTracker.setRange(minMidi, maxMidi);
  }
  setKeyboardRange(48, 84);

  function isNoteActive(n: NoteEvent) {
    return hand === "both" || n.hand === hand;
  }

  function getCurrentBpm(s: SongPayload, b: number) {
    if (!rubato || !s.tempoMap?.length) return s.bpm;
    const map = s.tempoMap;
    let base = s.bpm;
    if (b <= map[0][0]) base = map[0][1];
    else if (b >= map[map.length - 1][0]) base = map[map.length - 1][1];
    else {
      for (let i = 0; i < map.length - 1; i++) {
        const [b0, t0] = map[i];
        const [b1, t1] = map[i + 1];
        if (b >= b0 && b <= b1) {
          const u = (b - b0) / (b1 - b0);
          const ease = (1 - Math.cos(u * Math.PI)) / 2;
          base = t0 + (t1 - t0) * ease;
          break;
        }
      }
    }
    const inBar = ((b % 4) + 4) % 4;
    const breath = Math.sin((inBar / 4) * Math.PI) * 1.4 - 0.5;
    return Math.max(24, base + breath);
  }

  function isPedalExpectedAt(b: number) {
    if (!showPedal || !song?.pedals?.length) return false;
    return song.pedals.some((p) => b >= p.start && b <= p.end);
  }

  function getPedalLaneWidth() {
    return showPedal && view !== "sheet" ? 42 : 0;
  }

  function getKeyRect(midi: number, cw: number, kbTop: number, kbH: number) {
    const padL = getPedalLaneWidth();
    const avail = cw - padL;
    const ww = avail / whiteKeys.length;
    const info = keyMap[midi];
    if (!info.black) return { x: padL + info.whiteIndex * ww, y: kbTop, w: ww, h: kbH, black: false };
    const bw = ww * 0.64;
    return { x: padL + (info.whiteIndex + 1) * ww - bw / 2, y: kbTop, w: bw, h: kbH * 0.62, black: true };
  }

  function recomputeWaiting() {
    if (!song || mode !== "train") {
      waiting = [];
      return;
    }
    waiting = song.notes.filter((n) => isNoteActive(n) && !n.hit && beat >= n.start - 0.015);
  }

  function fmtTime(sec: number) {
    const s = Math.max(0, Math.floor(sec));
    return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
  }

  function syncHud() {
    if (!song) return;
    const spd = speedPct / 100;
    const liveBpm = getCurrentBpm(song, Math.max(0, beat)) * spd;
    const baseBpm = song.bpm * spd;
    const delta = liveBpm - baseBpm;
    const arrow = !rubato || !song.tempoMap?.length ? "" : delta > 1.2 ? " ↑" : delta < -1.2 ? " ↓" : "";
    hudBpmText = `${liveBpm.toFixed(1)} BPM${arrow}`;
    hudBpmColor = delta > 1.2 ? "var(--accent-hi)" : delta < -1.2 ? "var(--rh)" : "var(--ink)";

    if (song.dynamics?.length) {
      let cur = song.dynamics[0];
      for (const d of song.dynamics) {
        if (beat >= d.beat - 0.05) cur = d;
        else break;
      }
      hudDynMark = cur.mark;
      hudDynTouch = cur.touch;
    } else {
      hudDynMark = "";
      hudDynTouch = "";
    }

    if (!playing) {
      hudState = "idle";
      hudText = "Ready · Press Play (Space).";
    } else if (mode === "listen") {
      hudState = "listen";
      hudText = "Listen mode";
    } else if (waiting.length) {
      hudState = "wait";
      hudText = "Waiting: " + waiting.map((n) => midiName(n.midi)).join(" + ") + " · Play keys or switch to Listen";
    } else {
      hudState = "flow";
      hudText = "Flowing continuously";
    }

    pedalDownVisual = userPedalDown || (mode === "listen" && autoPedalDown);
    pedalCueVisual = playing && isPedalExpectedAt(beat);
    micLevelPct = Math.round(micLevel * 100);

    const totalBeats = song.bars * 4;
    const clamped = Math.max(0, Math.min(totalBeats, beat));
    curBarDisplay = Math.min(song.bars, Math.floor(clamped / 4) + 1);
    scrubPct = (clamped / totalBeats) * 100;
    const bps = (song.bpm / 60) * spd;
    scrubTimeText = `Bar ${curBarDisplay} / ${song.bars} · ${fmtTime(clamped / bps)} / ${fmtTime(totalBeats / bps)}`;
  }

  function redrawSheet() {
    if (!song || !vfStageEl || view === "tiles") return;
    const res = renderSheet(vfStageEl, song, {
      page: sheetPage,
      compact: view === "split",
      handFilter: hand,
      showChords,
      showPedal,
      loopOn,
      loopA,
      loopB
    });
    vfMeasures = res.measures;
    vfNoteEls = res.noteEls;
    sheetPage = res.page;
    sheetTotalPages = res.totalPages;
    sheetRangeLabel = `Page ${res.page + 1} / ${res.totalPages} · Bars ${res.startBar + 1}-${res.endBar} of ${song.bars}`;
    syncSheetLive();
  }

  function syncSheetLive() {
    if (!song || !vfCursorEl || !vfMeasures.length) return;
    const b = Math.max(0, beat);
    if (song.bars > 8) {
      const targetPage = Math.min(Math.ceil(song.bars / 4) - 1, Math.floor(b / 16));
      if (targetPage !== sheetPage) {
        sheetPage = targetPage;
        redrawSheet();
        return;
      }
    }
    const curBarNum = Math.min(song.bars, Math.floor(b / 4) + 1);
    const m = vfMeasures.find((x) => x.bar === curBarNum) || vfMeasures[0];
    const frac = Math.min(1, Math.max(0, (b - (m.bar - 1) * 4) / 4));
    const cx = m.x + frac * (m.w - 8);
    vfCursorEl.style.transform = `translateX(${cx}px)`;
    vfCursorEl.classList.toggle("wait", waiting.length > 0);

    const waitIds = new Set(waiting.map((n) => n.id));
    const curSong = song;
    for (const item of vfNoteEls) {
      const allHit = item.ids.every((id) => curSong.notes[id]?.hit);
      const anyWait = item.ids.some((id) => waitIds.has(id));
      const act = hand === "both" || hand === item.hand;
      const col = anyWait
        ? "#f3c969"
        : allHit
          ? "#6ee7b7"
          : act
            ? item.hand === "R"
              ? "#d6f2ea"
              : "#f5d7c6"
            : "rgba(189,181,167,0.25)";
      item.el.querySelectorAll("path,rect").forEach((el) => {
        el.setAttribute("fill", col);
        el.setAttribute("stroke", col);
      });
    }
  }

  function spawnSpark(midi: number, color: string) {
    if (!w || !h || view === "sheet" || !keyMap[midi]) return;
    const kbH = Math.round(h * 0.31);
    const rollH = h - kbH;
    const r = getKeyRect(midi, w, rollH, kbH);
    for (let i = 0; i < 6; i++) {
      sparks.push({
        x: r.x + r.w / 2 + (Math.random() - 0.5) * r.w * 0.6,
        y: rollH - 2,
        vx: (Math.random() - 0.5) * 85,
        vy: -45 - Math.random() * 80,
        life: 1,
        color
      });
    }
  }

  function drawCanvas() {
    if (!ctx || !w || !h || !song) return;
    const sheetOnly = view === "sheet";
    const kbH = sheetOnly ? h - 4 : Math.round(h * 0.31);
    const rollH = h - kbH;
    const beatsVisible = 5.0;
    const pxPerBeat = rollH / beatsVisible;
    const now = performance.now();
    const pedW = getPedalLaneWidth();

    ctx.clearRect(0, 0, w, h);

    if (!sheetOnly) {
      const bgGrad = ctx.createLinearGradient(0, 0, 0, rollH);
      bgGrad.addColorStop(0, "#090a09");
      bgGrad.addColorStop(1, "#121514");
      ctx.fillStyle = bgGrad;
      ctx.fillRect(0, 0, w, rollH);

      if (pedW > 0) {
        ctx.fillStyle = "rgba(217,155,78,0.045)";
        ctx.fillRect(0, 0, pedW, h);
        ctx.strokeStyle = "rgba(217,155,78,0.24)";
        ctx.beginPath();
        ctx.moveTo(pedW - 0.5, 0);
        ctx.lineTo(pedW - 0.5, h);
        ctx.stroke();

        const pedDownNow = userPedalDown || autoPedalDown;
        ctx.save();
        ctx.beginPath();
        ctx.rect(0, 0, pedW, rollH - 3);
        ctx.clip();
        for (const p of song.pedals || []) {
          const yBot = rollH - (p.start - beat) * pxPerBeat;
          const yTop = rollH - (p.end - beat) * pxPerBeat;
          if (yBot < 0 || yTop > rollH) continue;
          const hBar = Math.max(8, yBot - yTop);
          const activeNow = beat >= p.start && beat <= p.end;
          ctx.fillStyle = activeNow && pedDownNow ? "#6ee7b7" : activeNow ? "#f3c969" : "rgba(217,155,78,0.72)";
          ctx.beginPath();
          ctx.roundRect(9, yTop, pedW - 18, hBar, 6);
          ctx.fill();
          const visBot = Math.min(rollH - 12, yBot - 11);
          const visTop = Math.max(12, yTop + 11);
          if (visBot >= visTop) {
            ctx.fillStyle = "#1a1206";
            ctx.font = "700 9.5px JetBrains Mono, monospace";
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillText("PED", pedW / 2, visBot);
          }
        }
        ctx.restore();

        ctx.fillStyle = pedDownNow ? "#d99b4e" : "#171a18";
        ctx.fillRect(4, rollH + 8, pedW - 8, kbH - 16);
        ctx.strokeStyle = pedDownNow ? "#eab464" : "rgba(217,155,78,0.35)";
        ctx.strokeRect(4.5, rollH + 8.5, pedW - 9, kbH - 17);
        ctx.fillStyle = pedDownNow ? "#1a1206" : "#d99b4e";
        ctx.font = "700 10px JetBrains Mono, monospace";
        ctx.textAlign = "center";
        ctx.textBaseline = "middle";
        ctx.fillText("PED", pedW / 2, rollH + kbH / 2);
      }

      const avail = w - pedW;
      const ww = avail / whiteKeys.length;
      for (let i = 0; i < whiteKeys.length; i++) {
        const x = Math.round(pedW + i * ww) + 0.5;
        if (whiteKeys[i] % 12 === 0) {
          ctx.fillStyle = "rgba(63,185,152,0.032)";
          ctx.fillRect(x, 0, ww * 7, rollH);
        }
        ctx.strokeStyle = whiteKeys[i] % 12 === 0 ? "rgba(236,224,200,0.16)" : "rgba(236,224,200,0.05)";
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, rollH);
        ctx.stroke();
      }

      const firstB = Math.floor(beat);
      const lastB = Math.ceil(beat + beatsVisible + 1);
      for (let b = firstB; b <= lastB; b++) {
        if (b < 0 || b > song.bars * 4) continue;
        const y = rollH - (b - beat) * pxPerBeat;
        ctx.strokeStyle = b % 4 === 0 ? "rgba(236,224,200,0.22)" : "rgba(236,224,200,0.065)";
        ctx.beginPath();
        ctx.moveTo(pedW, y);
        ctx.lineTo(w, y);
        ctx.stroke();
        if (b % 4 === 0 && b < song.bars * 4) {
          ctx.fillStyle = "rgba(189,181,167,0.48)";
          ctx.font = "500 10.5px JetBrains Mono, monospace";
          ctx.textAlign = "left";
          ctx.textBaseline = "bottom";
          ctx.fillText("Bar " + (b / 4 + 1), pedW + 8, y - 4);
          if (showChords) {
            const ch = song.chords.find((c) => c.beat === b);
            if (ch) {
              ctx.fillStyle = "#eab464";
              ctx.font = "600 12px Plus Jakarta Sans, sans-serif";
              ctx.fillText(ch.label, pedW + 52, y - 4);
            }
          }
          if (song.dynamics) {
            const dyn = song.dynamics.find((d) => d.beat === b);
            if (dyn) {
              ctx.fillStyle = dyn.mark === "f" || dyn.mark === "mf" ? "#f3c969" : "#d99b4e";
              ctx.font = "italic 700 13px Georgia, serif";
              ctx.textAlign = "right";
              ctx.fillText(dyn.mark, w - 12, y - 4);
              ctx.textAlign = "left";
            }
          }
        }
      }
    }

    const beamGrad = ctx.createLinearGradient(0, 0, w, 0);
    if (waiting.length > 0) {
      beamGrad.addColorStop(0, "rgba(243,201,105,0.35)");
      beamGrad.addColorStop(0.5, "#f3c969");
      beamGrad.addColorStop(1, "rgba(243,201,105,0.35)");
    } else {
      beamGrad.addColorStop(0, "#3fb998");
      beamGrad.addColorStop(0.55, "#d99b4e");
      beamGrad.addColorStop(1, "#e07b53");
    }
    ctx.fillStyle = beamGrad;
    ctx.fillRect(0, Math.max(0, rollH - 3), w, 3);

    if (!sheetOnly) {
      ctx.save();
      ctx.beginPath();
      ctx.rect(pedW, 0, w - pedW, rollH - 3);
      ctx.clip();
      for (const n of song.notes) {
        if (!keyMap[n.midi]) continue;
        const active = isNoteActive(n);
        const yBot = rollH - (n.start - beat) * pxPerBeat;
        const tileH = Math.max(16, n.dur * pxPerBeat - 4);
        const yTop = yBot - tileH;
        if (yBot < 0 || yTop > rollH) continue;

        const kr = getKeyRect(n.midi, w, rollH, kbH);
        const pad = kr.black ? 1 : 2.5;
        const tx = kr.x + pad;
        const tw = Math.max(8, kr.w - pad * 2);
        const isWait = waiting.includes(n);

        let cTop = n.hand === "R" ? "#56d4b3" : "#ef946f";
        let cBot = n.hand === "R" ? "#299578" : "#c85f39";
        if (n.hit) { cTop = "#8cf2c9"; cBot = "#35be8b"; }
        if (isWait) { cTop = "#fae095"; cBot = "#d99b4e"; }

        const velNorm = Math.max(0, Math.min(1, ((n.vel || 80) - 24) / 94));
        const g = ctx.createLinearGradient(tx, yTop, tx, yBot);
        g.addColorStop(0, cTop);
        g.addColorStop(1, cBot);
        ctx.save();
        ctx.globalAlpha = isWait ? 1 : active ? (n.hit ? 0.55 : 0.52 + velNorm * 0.48) : 0.18;
        if (isWait) {
          ctx.shadowColor = "rgba(243,201,105,0.75)";
          ctx.shadowBlur = 14;
        } else if (active && !n.hit && velNorm > 0.65) {
          ctx.shadowColor = n.hand === "R" ? "rgba(86,212,179,0.55)" : "rgba(239,148,111,0.55)";
          ctx.shadowBlur = 10;
        }
        ctx.fillStyle = g;
        ctx.beginPath();
        ctx.roundRect(tx, yTop, tw, tileH, 6);
        ctx.fill();
        if (active && !n.hit && velNorm > 0.68) {
          ctx.strokeStyle = "rgba(244,239,230,0.45)";
          ctx.lineWidth = 1.2;
          ctx.stroke();
        }
        ctx.restore();

        if (showNames && tileH >= 18 && tw >= 16) {
          const labelY = Math.min(rollH - 12, yBot - 10);
          if (labelY >= yTop + 9) {
            ctx.fillStyle = isWait ? "#1a1206" : "#0b0d0c";
            ctx.globalAlpha = active ? 0.92 : 0.45;
            ctx.font = "700 9.5px JetBrains Mono, monospace";
            ctx.textAlign = "center";
            ctx.textBaseline = "middle";
            ctx.fillText(midiName(n.midi), tx + tw / 2, labelY);
            ctx.globalAlpha = 1;
          }
        }
      }
      ctx.restore();

      for (const s of sparks) {
        ctx.globalAlpha = Math.max(0, s.life);
        ctx.fillStyle = s.color;
        ctx.beginPath();
        ctx.arc(s.x, s.y, 2.5, 0, Math.PI * 2);
        ctx.fill();
      }
      ctx.globalAlpha = 1;
    }

    const waitSet = new Set(waiting.map((n) => n.midi));
    const listenSet = new Set<number>();
    if (mode === "listen") {
      for (const n of song.notes) {
        if (isNoteActive(n) && beat >= n.start && beat <= n.start + n.dur) listenSet.add(n.midi);
      }
    }

    for (const m of whiteKeys) {
      const r = getKeyRect(m, w, rollH, kbH);
      const isDown = (pressed[m] || 0) > now;
      const isWait = waitSet.has(m);
      const isListen = listenSet.has(m);
      const wg = ctx.createLinearGradient(0, r.y, 0, r.y + r.h);
      if (isDown) { wg.addColorStop(0, "#8cf2c9"); wg.addColorStop(1, "#3fb998"); }
      else if (isWait) { wg.addColorStop(0, "#fce6a6"); wg.addColorStop(1, "#d99b4e"); }
      else if (isListen) { wg.addColorStop(0, "#9be8d3"); wg.addColorStop(1, "#3fb998"); }
      else { wg.addColorStop(0, "#f7f3eb"); wg.addColorStop(1, "#e1dacd"); }
      ctx.fillStyle = wg;
      ctx.beginPath();
      ctx.roundRect(r.x + 0.6, r.y, r.w - 1.2, r.h - 2, [0, 0, 5, 5]);
      ctx.fill();
      ctx.strokeStyle = "rgba(12,13,12,0.38)";
      ctx.lineWidth = 1;
      ctx.stroke();

      if (m % 12 === 0 || isWait) {
        ctx.fillStyle = isDown || isListen ? "#091511" : isWait ? "#1a1206" : "#6b655a";
        ctx.font = (isWait ? "700" : "600") + " 9.5px JetBrains Mono, monospace";
        ctx.textAlign = "center";
        ctx.textBaseline = "bottom";
        ctx.fillText(midiName(m), r.x + r.w / 2, r.y + r.h - 7);
      }
    }

    for (let m = minMidi; m <= maxMidi; m++) {
      if (!keyMap[m]?.black) continue;
      const r = getKeyRect(m, w, rollH, kbH);
      const isDown = (pressed[m] || 0) > now;
      const isWait = waitSet.has(m);
      const isListen = listenSet.has(m);
      const bg = ctx.createLinearGradient(0, r.y, 0, r.y + r.h);
      if (isDown) { bg.addColorStop(0, "#6ee7b7"); bg.addColorStop(1, "#258c6c"); }
      else if (isWait) { bg.addColorStop(0, "#f3c969"); bg.addColorStop(1, "#b87d35"); }
      else if (isListen) { bg.addColorStop(0, "#56d4b3"); bg.addColorStop(1, "#299578"); }
      else { bg.addColorStop(0, "#272a28"); bg.addColorStop(1, "#0d0f0e"); }
      ctx.fillStyle = bg;
      ctx.beginPath();
      ctx.roundRect(r.x, r.y, r.w, r.h, [0, 0, 5, 5]);
      ctx.fill();
      ctx.strokeStyle = "rgba(255,250,240,0.08)";
      ctx.lineWidth = 1;
      ctx.stroke();
    }

    if (!sheetOnly && playing && waiting.length > 0) {
      const label = "WAITING · Play " + waiting.map((n) => midiName(n.midi)).join(" + ");
      ctx.font = "600 12px Plus Jakarta Sans, sans-serif";
      const tw = ctx.measureText(label).width + 26;
      const px = pedW + (w - pedW - tw) / 2;
      const py = 12;
      ctx.fillStyle = "rgba(20,22,21,0.92)";
      ctx.strokeStyle = "#d99b4e";
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.roundRect(px, py, tw, 30, 999);
      ctx.fill();
      ctx.stroke();
      ctx.fillStyle = "#f3c969";
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText(label, px + tw / 2, py + 15);
    }
  }

  function setUserPedal(down: boolean) {
    if (userPedalDown === down) return;
    userPedalDown = down;
    if (!down) releaseDamperPedalAudio();
    syncHud();
    drawCanvas();
  }

  function triggerUserMidi(midi: number, vel = 96, source: "key" | "mic" | "midi" = "key") {
    if (!song || midi < minMidi || midi > maxMidi) return;
    pressed[midi] = performance.now() + (source === "midi" ? 4000 : 280);
    micLevel = 0.92;
    micHeard = `${source === "midi" ? "MIDI" : source === "mic" ? "Mic" : "Key"}: ${midiName(midi)}`;
    const ped = userPedalDown || (mode === "listen" && autoPedalDown);
    if (source !== "mic") {
      void unlockAudio();
      playNoteSound(instId, midi, 0.72, vel, ped, 0);
    }

    if (mode === "train") {
      let matched = false;
      for (const n of song.notes) {
        if (!isNoteActive(n) || n.hit || n.midi !== midi) continue;
        if (n.start <= beat + 0.62 && n.start >= beat - 0.18) {
          n.hit = true;
          matched = true;
          hitsCount++;
          spawnSpark(midi, "#6ee7b7");
          break;
        }
      }
      if (matched) {
        recomputeWaiting();
        syncHud();
        if (view !== "tiles") syncSheetLive();
      }
    }
    drawCanvas();
  }

  function simulateHit() {
    if (!song) return;
    if (!playing) setPlaying(true);
    if (waiting.length > 0) {
      waiting.slice().forEach((n) => triggerUserMidi(n.midi, n.vel || 96, "key"));
      return;
    }
    let nextStart = Infinity;
    for (const n of song.notes) {
      if (!isNoteActive(n) || n.hit) continue;
      if (n.start < nextStart) nextStart = n.start;
    }
    if (nextStart !== Infinity && nextStart - beat <= 0.65) {
      song.notes
        .filter((n) => isNoteActive(n) && !n.hit && Math.abs(n.start - nextStart) < 0.06)
        .forEach((n) => triggerUserMidi(n.midi, n.vel || 96, "key"));
    }
  }

  function runLoop() {
    if (frame) return;
    lastTs = performance.now();
    frame = requestAnimationFrame(tick);
  }

  function handleAudioProgress(targetId: string, p: AudioProgress) {
    if (targetId !== instId) return;
    audioStatus = p.status;
    audioPct = p.pct;
    if (p.loadMs !== undefined) audioLoadMs = p.loadMs;
  }

  async function preloadInstrument(targetId: string) {
    audioLoadMs = null;
    if (!isInstrumentReady(targetId)) {
      audioStatus = "loading";
      audioPct = 4;
    }
    const res = await loadInstrument(targetId, (p) => handleAudioProgress(targetId, p));
    if (!res && targetId === instId) {
      onToast("Could not load studio samples; check your connection");
    }
  }

  async function setPlaying(next: boolean) {
    if (next) {
      if (!isInstrumentReady(instId)) {
        await preloadInstrument(instId);
        if (!isInstrumentReady(instId)) return;
      }
      await unlockAudio();
      playing = true;
      if (!sessionStartTs) sessionStartTs = Date.now();
      runLoop();
    } else {
      playing = false;
      stopAllAudio(instId);
      if (frame) { cancelAnimationFrame(frame); frame = 0; }
    }
    syncHud();
    drawCanvas();
  }

  function tick(now: number) {
    frame = 0;
    if (!song) return;
    const dt = Math.min((now - lastTs) / 1000, 0.05);
    lastTs = now;

    if (micEnabled && micAnalyser && micTimeBuf && micFreqBuf) {
      micAnalyser.getFloatTimeDomainData(micTimeBuf);
      // Compute RMS over the MOST RECENT 2048 samples (tail of the 8192-sample buffer, zero 128ms lag!)
      const rmsLen = Math.min(2048, micTimeBuf.length);
      const rmsStart = micTimeBuf.length - rmsLen;
      let sumSq = 0;
      for (let i = rmsStart; i < micTimeBuf.length; i++) sumSq += micTimeBuf[i] * micTimeBuf[i];
      const rms = Math.sqrt(sumSq / rmsLen);
      micLevel = Math.min(1, rms * 11);

      micAnalyser.getFloatFrequencyData(micFreqBuf);
      const expectedSet =
        mode === "train" && waiting.length > 0 ? new Set(waiting.map((n) => n.midi)) : undefined;
      const detected = detectPianoNotesPolyphonic(
        micFreqBuf,
        rms,
        ensureAudioCtx().sampleRate,
        micAnalyser.fftSize,
        minMidi,
        maxMidi,
        6,
        expectedSet
      );
      const { onsets, held } = micTracker.update(detected, now);
      for (const n of onsets) {
        triggerUserMidi(n.midi, n.velocity, "mic");
      }
      if (held.length > 0) {
        for (const m of held) {
          pressed[m] = Math.max(pressed[m] || 0, now + 95);
        }
        micHeard = held.map((m) => midiName(m)).join(" + ");
      } else if (rms < 0.008) {
        micHeard = "listening";
      }
    } else if (micLevel > 0) {
      micLevel = Math.max(0, micLevel - dt * 2.4);
    }

    for (const s of sparks) {
      s.x += s.vx * dt;
      s.y += s.vy * dt;
      s.vy += 210 * dt;
      s.life -= dt * 2.4;
    }
    sparks = sparks.filter((s) => s.life > 0);

    if (playing) {
      const liveBpm = getCurrentBpm(song, Math.max(0, beat));
      const bps = (liveBpm / 60) * (speedPct / 100);
      const nextBeat = beat + bps * dt;
      const loopEnd = loopOn ? loopB * 4 : song.bars * 4;
      const loopStart = loopOn ? (loopA - 1) * 4 : 0;

      const shouldPedal = isPedalExpectedAt(beat);
      if (mode === "listen" && showPedal) {
        if (autoPedalDown && !shouldPedal) releaseDamperPedalAudio();
        autoPedalDown = shouldPedal;
      } else {
        autoPedalDown = false;
      }

      if (mode === "train") {
        let stopAt: number | null = null;
        for (const n of song.notes) {
          if (!isNoteActive(n) || n.hit) continue;
          if (n.start >= beat - 0.002 && n.start <= nextBeat) {
            if (stopAt === null || n.start < stopAt) stopAt = n.start;
          }
        }
        if (stopAt !== null) {
          beat = stopAt;
          recomputeWaiting();
        } else {
          recomputeWaiting();
          if (waiting.length === 0) beat = nextBeat;
        }
        if (hand !== "both" && waiting.length === 0) {
          for (const n of song.notes) {
            if (isNoteActive(n) || n.played) continue;
            if (beat >= n.start && n.start >= loopStart) {
              n.played = true;
              if (beat - n.start <= 0.4) {
                playNoteSound(instId, n.midi, Math.max(0.35, n.dur / bps), Math.round((n.vel || 80) * 0.68), shouldPedal, 0);
              }
            }
          }
        }
      } else {
        beat = nextBeat;
        waiting = [];
        for (const n of song.notes) {
          if (!isNoteActive(n) || n.played) continue;
          if (beat >= n.start && n.start >= loopStart) {
            n.played = true;
            n.hit = true;
            hitsCount++;
            if (beat - n.start <= 0.4) {
              let delay = 0;
              let vel = n.vel || 92;
              if (rubato && song.tempoMap?.length) {
                if (n.hand === "R" && vel >= 72) delay = 0.016;
                else if (n.hand === "R") delay = 0.006 + Math.random() * 0.006;
                else if (n.midi > 42) delay = 0.007;
                vel = Math.max(24, Math.min(115, Math.round(vel + (Math.random() - 0.5) * 4)));
              }
              playNoteSound(instId, n.midi, Math.max(0.35, n.dur / bps), vel, autoPedalDown, delay);
              spawnSpark(n.midi, n.hand === "R" ? "#3fb998" : "#e07b53");
            }
          }
        }
      }

      if (metronome && waiting.length === 0 && beat >= 0) {
        const bInt = Math.floor(beat);
        if (bInt !== lastMetroBeat) {
          lastMetroBeat = bInt;
          playMetronomeClick(bInt % 4 === 0);
        }
      }

      if (beat >= loopEnd + 0.35) {
        if (loopOn) {
          for (const n of song.notes) {
            if (n.start >= loopStart - 0.01 && n.start < loopEnd + 0.01) {
              n.hit = false;
              n.played = false;
            }
          }
          beat = loopStart - 0.35;
          lastMetroBeat = -99;
        } else {
          const acc = totalActiveCount ? Math.min(100, Math.round((hitsCount / totalActiveCount) * 100)) : 100;
          const durSec = sessionStartTs ? Math.max(10, Math.round((Date.now() - sessionStartTs) / 1000)) : 60;
          const instName = INSTRUMENTS.find((i) => i.id === instId)?.name || "Concert Grand Piano";
          void logPractice({
            slug: song.slug,
            song: song.title,
            mode: mode === "train" ? "Train" : "Listen",
            hand: hand === "both" ? "Both" : hand === "R" ? "Right" : "Left",
            pedal: showPedal,
            speed: speedPct,
            acc,
            notes_hit: hitsCount,
            notes_total: totalActiveCount,
            inst: instName,
            duration_sec: durSec
          }).catch(() => {});
          onToast(`Session saved · ${acc}% accuracy`);
          sessionStartTs = 0;
          setPlaying(false);
        }
      }
    }

    syncHud();
    if (view !== "tiles") syncSheetLive();
    drawCanvas();
    if (playing || micEnabled || sparks.length > 0) {
      frame = requestAnimationFrame(tick);
    }
  }

  function jumpToBar(bar: number) {
    if (!song) return;
    const b = Math.max(1, Math.min(song.bars, bar));
    const targetBeat = (b - 1) * 4;
    stopAllAudio(instId);
    beat = targetBeat - 0.08;
    lastMetroBeat = -99;
    for (const n of song.notes) {
      if (n.start < targetBeat - 0.02) {
        n.hit = true;
        n.played = true;
      } else {
        n.hit = false;
        n.played = false;
      }
    }
    hitsCount = song.notes.filter((n) => isNoteActive(n) && n.hit).length;
    recomputeWaiting();
    syncHud();
    drawCanvas();
    if (view !== "tiles") syncSheetLive();
  }

  function resetSong() {
    if (!song) return;
    setPlaying(false);
    for (const n of song.notes) { n.hit = false; n.played = false; }
    beat = loopOn ? (loopA - 1) * 4 - 0.5 : -1.2;
    sheetPage = Math.floor(Math.max(0, beat) / 16);
    hitsCount = 0;
    waiting = [];
    sparks = [];
    lastMetroBeat = -99;
    totalActiveCount = song.notes.filter(isNoteActive).length;
    syncHud();
    if (view !== "tiles") redrawSheet();
    drawCanvas();
  }

  function switchViewInPlace(nextView: "tiles" | "sheet" | "split") {
    view = nextView;
    if (song) history.replaceState(null, "", `#/play/${song.slug}?view=${nextView}`);
    requestAnimationFrame(() => {
      if (nextView !== "tiles") redrawSheet();
      resizeCanvas();
    });
  }

  function resizeCanvas() {
    if (!canvasEl) return;
    const ratio = window.devicePixelRatio || 1;
    w = canvasEl.clientWidth;
    h = canvasEl.clientHeight;
    if (!w || !h) return;
    canvasEl.width = Math.round(w * ratio);
    canvasEl.height = Math.round(h * ratio);
    ctx = canvasEl.getContext("2d");
    ctx?.setTransform(ratio, 0, 0, ratio, 0, 0);
    drawCanvas();
  }

  async function toggleMic() {
    if (micEnabled) {
      micStream?.getTracks().forEach((t) => t.stop());
      micStream = null;
      micAnalyser = null;
      micTimeBuf = null;
      micFreqBuf = null;
      micTracker.reset();
      micEnabled = false;
      micHeard = "idle";
      onToast("Microphone stopped");
      return;
    }
    try {
      const c = ensureAudioCtx();
      await unlockAudio();
      micStream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false }
      });
      const src = c.createMediaStreamSource(micStream);
      micAnalyser = c.createAnalyser();
      micAnalyser.fftSize = 8192;
      micAnalyser.smoothingTimeConstant = 0.0;
      micTimeBuf = new Float32Array(new ArrayBuffer(micAnalyser.fftSize * 4));
      micFreqBuf = new Float32Array(new ArrayBuffer(micAnalyser.frequencyBinCount * 4));
      micTracker.reset();
      src.connect(micAnalyser);
      micEnabled = true;
      micHeard = "listening";
      onToast("Polyphonic mic active (chords + single keys)");
      runLoop();
    } catch {
      onToast("Mic permission blocked or unavailable");
    }
  }

  function onCanvasPointerDown(e: PointerEvent) {
    if (!canvasEl) return;
    const rect = canvasEl.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    const sheetOnly = view === "sheet";
    const kbH = sheetOnly ? h - 4 : Math.round(h * 0.31);
    const rollH = h - kbH;
    const pedW = getPedalLaneWidth();
    if (pedW > 0 && x < pedW && y >= rollH) { setUserPedal(true); return; }
    if (y < rollH) return;
    for (let m = minMidi; m <= maxMidi; m++) {
      if (!keyMap[m]?.black) continue;
      const r = getKeyRect(m, w, rollH, kbH);
      if (x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h) { triggerUserMidi(m, 98, "key"); return; }
    }
    for (const m of whiteKeys) {
      const r = getKeyRect(m, w, rollH, kbH);
      if (x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h) { triggerUserMidi(m, 98, "key"); return; }
    }
  }

  function onScrubDown(e: PointerEvent) {
    if (!scrubTrackEl || !song) return;
    const seek = (ev: PointerEvent) => {
      if (!scrubTrackEl || !song) return;
      const rect = scrubTrackEl.getBoundingClientRect();
      const frac = Math.max(0, Math.min(0.999, (ev.clientX - rect.left) / rect.width));
      jumpToBar(Math.floor(frac * song.bars) + 1);
    };
    seek(e);
    const up = () => { window.removeEventListener("pointermove", seek); window.removeEventListener("pointerup", up); };
    window.addEventListener("pointermove", seek);
    window.addEventListener("pointerup", up);
  }

  const QWERTY: Record<string, number> = {
    z: 48, x: 50, c: 52, v: 53, b: 55, n: 57, m: 59,
    a: 60, w: 61, s: 62, e: 63, d: 64, f: 65, t: 66, g: 67, y: 68, h: 69, u: 70, j: 71, k: 72, o: 73, l: 74
  };

  function onKeyDown(e: KeyboardEvent) {
    if (!song) return;
    if (e.key === "Shift" && !e.repeat) { setUserPedal(true); return; }
    if (e.target && ["INPUT", "SELECT", "TEXTAREA"].includes((e.target as HTMLElement).tagName)) return;
    if (e.key === " ") { e.preventDefault(); if (!audioLoading) void setPlaying(!playing); return; }
    if (e.key === "Enter") { e.preventDefault(); simulateHit(); return; }
    const m = QWERTY[e.key.toLowerCase()];
    if (m !== undefined && !e.repeat) { e.preventDefault(); triggerUserMidi(m, 96, "key"); }
  }

  function onKeyUp(e: KeyboardEvent) {
    if (e.key === "Shift") setUserPedal(false);
  }

  // Load song only when slug changes (untrack prevents controls/play state from re-fetching the song)
  let loadSeq = 0;
  $effect(() => {
    const targetSlug = slug;
    const seq = ++loadSeq;
    let targetInst = "grand";
    untrack(() => {
      prefsLoadedSlug = "";
      stopAllAudio(instId);
      void setPlaying(false);
      loadErr = "";

      const saved = readSongPrefs(targetSlug);
      mode = saved.mode === "train" || saved.mode === "listen" ? saved.mode : demo ? "listen" : "train";
      view = initialView ?? (saved.view === "tiles" || saved.view === "sheet" || saved.view === "split" ? saved.view : "tiles");
      hand = saved.hand === "both" || saved.hand === "R" || saved.hand === "L" ? saved.hand : "both";
      const validInst = saved.instId && INSTRUMENTS.some((i) => i.id === saved.instId) ? saved.instId : "grand";
      instId = validInst;
      targetInst = validInst;
      speedPct = typeof saved.speedPct === "number" && saved.speedPct >= 50 && saved.speedPct <= 125 ? saved.speedPct : 100;
      showPedal = typeof saved.showPedal === "boolean" ? saved.showPedal : true;
      rubato = typeof saved.rubato === "boolean" ? saved.rubato : true;
      showNames = typeof saved.showNames === "boolean" ? saved.showNames : true;
      showChords = typeof saved.showChords === "boolean" ? saved.showChords : true;
      metronome = typeof saved.metronome === "boolean" ? saved.metronome : false;
      loopOn = typeof saved.loopOn === "boolean" ? saved.loopOn : false;
      void preloadInstrument(targetInst);
    });
    fetchSong(targetSlug)
      .then((s) => {
        if (seq !== loadSeq) return;
        song = s;
        let lo = 48;
        let hi = 84;
        for (const n of s.notes) {
          if (n.midi < lo) lo = n.midi;
          if (n.midi > hi) hi = n.midi;
        }
        if (lo < 48 || hi > 84) setKeyboardRange(lo - 1, hi + 1);
        else setKeyboardRange(48, 84);
        const saved = readSongPrefs(targetSlug);
        const defB = Math.min(4, s.bars);
        const savedA = typeof saved.loopA === "number" ? Math.max(1, Math.min(s.bars, Math.round(saved.loopA))) : 1;
        const savedB = typeof saved.loopB === "number" ? Math.max(savedA, Math.min(s.bars, Math.round(saved.loopB))) : defB;
        loopA = savedA;
        loopB = savedB;
        beat = -1.2;
        sheetPage = 0;
        hitsCount = 0;
        totalActiveCount = s.notes.filter(isNoteActive).length;
        prefsLoadedSlug = targetSlug;
        syncHud();
        requestAnimationFrame(() => {
          resizeCanvas();
          if (view !== "tiles") redrawSheet();
        });
      })
      .catch((e) => {
        if (seq !== loadSeq) return;
        loadErr = e?.message || "Could not load song";
      });
  });

  // Observe canvas resize once the canvas mounts after song loads
  $effect(() => {
    const el = canvasEl;
    if (!el) return;
    const ro = new ResizeObserver(() => resizeCanvas());
    ro.observe(el);
    return () => ro.disconnect();
  });

  onMount(() => {
    if ("requestMIDIAccess" in navigator) {
      (navigator as unknown as { requestMIDIAccess: () => Promise<any> })
        .requestMIDIAccess()
        .then((access) => {
          const bindMIDI = (announce: boolean) => {
            let connectedName = "";
            for (const input of access.inputs.values()) {
              if (input.state === "disconnected") continue;
              if (!connectedName) connectedName = input.name || "USB MIDI";
              input.onmidimessage = (msg: { data: Uint8Array }) => {
                const [status, d1, d2] = msg.data;
                const cmd = status & 0xf0;
                if (cmd === 0x90 && d2 > 0) {
                  triggerUserMidi(d1, d2, "midi");
                } else if (cmd === 0x80 || (cmd === 0x90 && d2 === 0)) {
                  if (pressed[d1]) {
                    pressed[d1] = 0;
                    drawCanvas();
                  }
                } else if (cmd === 0xb0 && d1 === 64) {
                  setUserPedal(d2 >= 64);
                }
              };
            }
            if (announce && connectedName && connectedName !== midiDeviceName) {
              onToast(`MIDI connected · ${connectedName}`);
            } else if (announce && !connectedName && midiDeviceName) {
              onToast("MIDI device disconnected");
            }
            midiDeviceName = connectedName;
          };
          bindMIDI(false);
          access.onstatechange = () => bindMIDI(true);
        })
        .catch(() => {});
    }
  });

  onDestroy(() => {
    if (frame) cancelAnimationFrame(frame);
    stopAllAudio(instId);
    micStream?.getTracks().forEach((t) => t.stop());
  });
</script>

<svelte:window onkeydown={onKeyDown} onkeyup={onKeyUp} />

<div class="studio">
  {#if loadErr}
    <div class="panel" style="color:var(--stop)">{loadErr}</div>
  {:else if !song}
    <div class="panel muted">Loading score...</div>
  {:else}
    <div class="studio-head">
      <a class="btn sm quiet" href="#/">← Songs</a>
      <div class="studio-title">
        <b>{song.title}</b>
        <small>{song.keySig} · {Math.round(song.bpm)} BPM</small>
      </div>
      <div class="spacer"></div>
      <div class="seg" role="group" aria-label="View mode">
        <button type="button" class:on={view === "tiles"} onclick={() => switchViewInPlace("tiles")}>Piano Tiles</button>
        <button type="button" class:on={view === "sheet"} onclick={() => switchViewInPlace("sheet")}>Sheet Music</button>
        <button type="button" class:on={view === "split"} onclick={() => switchViewInPlace("split")}>Split</button>
      </div>
      <div class="seg" role="group" aria-label="Practice mode">
        <button type="button" class:on={mode === "train"} onclick={() => { mode = "train"; recomputeWaiting(); syncHud(); drawCanvas(); }}>Train</button>
        <button type="button" class:on={mode === "listen"} onclick={() => { mode = "listen"; waiting = []; syncHud(); drawCanvas(); }}>Listen</button>
      </div>
    </div>

    <div class="studio-bar">
      <button
        type="button"
        class="btn go sm play-btn"
        class:is-loading={audioLoading}
        disabled={audioLoading}
        onclick={() => void setPlaying(!playing)}
      >
        {#if audioLoading}
          <span class="play-fill" style={`width:${audioPct}%`}></span>
          <span class="play-lbl">
            <span class="spin-dot"></span>
            Loading audio · {audioPct}%
          </span>
        {:else}
          <span class="play-lbl">{playing ? "Pause" : "Play"}</span>
        {/if}
      </button>
      <button type="button" class="btn sm" onclick={resetSong}>Reset</button>
      <button type="button" class="btn sm" disabled={audioLoading} onclick={simulateHit}>Hit next (Enter)</button>
      <button type="button" class="btn sm" class:active-mic={micEnabled} onclick={toggleMic}>
        {micEnabled ? "Mic On" : "Mic Off"}
      </button>

      <label class="ctrl-lbl">
        Sound
        <select
          bind:value={instId}
          onchange={() => {
            const picked = instId;
            if (playing) void setPlaying(false);
            void preloadInstrument(picked).then(async () => {
              if (picked !== instId || !isInstrumentReady(picked)) return;
              await unlockAudio();
              playNoteSound(picked, 60, 0.75, 84, false);
              setTimeout(() => playNoteSound(picked, 64, 0.75, 86, false), 90);
              setTimeout(() => playNoteSound(picked, 67, 0.85, 90, false), 180);
            });
          }}
        >
          {#each INSTRUMENTS as ins (ins.id)}
            <option value={ins.id}>{ins.name}</option>
          {/each}
        </select>
      </label>

      <label class="ctrl-lbl">
        Hands
        <select
          bind:value={hand}
          onchange={() => {
            if (!song) return;
            totalActiveCount = song.notes.filter(isNoteActive).length;
            hitsCount = song.notes.filter((n) => isNoteActive(n) && n.hit).length;
            recomputeWaiting();
            syncHud();
            drawCanvas();
            if (view !== "tiles") redrawSheet();
          }}
        >
          <option value="both">Both hands</option>
          <option value="R">Right hand</option>
          <option value="L">Left hand</option>
        </select>
      </label>

      <label class="ctrl-lbl">
        Speed <span class="mono">{speedPct}%</span>
        <input type="range" min="50" max="125" step="5" bind:value={speedPct} oninput={syncHud} />
      </label>

      <label class="ctrl-lbl">
        <input type="checkbox" bind:checked={showPedal} onchange={() => { syncHud(); drawCanvas(); if (view !== "tiles") redrawSheet(); }} />
        Pedal
      </label>

      {#if song.tempoMap?.length}
        <label class="ctrl-lbl">
          <input type="checkbox" bind:checked={rubato} onchange={syncHud} />
          Rubato
        </label>
      {/if}

      <label class="ctrl-lbl">
        <input type="checkbox" bind:checked={showNames} onchange={drawCanvas} />
        Notes
      </label>

      <label class="ctrl-lbl">
        <input type="checkbox" bind:checked={showChords} onchange={() => { drawCanvas(); if (view !== "tiles") redrawSheet(); }} />
        Chords
      </label>

      <label class="ctrl-lbl">
        <input type="checkbox" bind:checked={metronome} />
        Click
      </label>
    </div>

    <div class="timeline">
      <label class="ctrl-lbl">
        <input type="checkbox" bind:checked={loopOn} onchange={() => { if (view !== "tiles") redrawSheet(); }} />
        Loop A-B
      </label>
      <select
        bind:value={loopA}
        onchange={() => { if (loopA > loopB) loopB = loopA; if (view !== "tiles") redrawSheet(); }}
        style="background:var(--well);border:1px solid var(--wire-2);border-radius:6px;padding:3px 6px;font-size:12px"
      >
        {#each Array.from({ length: song.bars }, (_, i) => i + 1) as b (b)}
          <option value={b}>Bar {b}</option>
        {/each}
      </select>
      <span class="muted">to</span>
      <select
        bind:value={loopB}
        onchange={() => { if (loopB < loopA) loopA = loopB; if (view !== "tiles") redrawSheet(); }}
        style="background:var(--well);border:1px solid var(--wire-2);border-radius:6px;padding:3px 6px;font-size:12px"
      >
        {#each Array.from({ length: song.bars }, (_, i) => i + 1) as b (b)}
          <option value={b}>Bar {b}</option>
        {/each}
      </select>

      {#if song.bars > 12}
        <div class="scrub-wrap">
          <div class="scrub-track" bind:this={scrubTrackEl} onpointerdown={onScrubDown} role="slider" tabindex="0" aria-label="Song position" aria-valuemin={1} aria-valuemax={song.bars} aria-valuenow={curBarDisplay}>
            {#if loopOn}
              <div class="scrub-loop" style={`left:${((loopA - 1) / song.bars) * 100}%;width:${((loopB - loopA + 1) / song.bars) * 100}%`}></div>
            {/if}
            <div class="scrub-fill" style={`width:${scrubPct}%`}></div>
            <div class="scrub-head" style={`left:${scrubPct}%`}></div>
          </div>
          <span class="scrub-lbl">{scrubTimeText}</span>
        </div>
      {:else}
        <div class="bar-strip">
          {#each Array.from({ length: song.bars }, (_, i) => i + 1) as b (b)}
            {@const ch = song.chords.find((c) => c.beat === (b - 1) * 4)}
            <button
              type="button"
              class="bar-cell"
              class:cur={curBarDisplay === b}
              class:in-loop={loopOn && b >= loopA && b <= loopB}
              onclick={() => jumpToBar(b)}
            >
              <span>{b}{ch ? ` · ${ch.label}` : ""}</span>
            </button>
          {/each}
        </div>
      {/if}
    </div>

    <div class="hud">
      <span class="dot" class:listen={hudState === "listen"} class:wait={hudState === "wait"} class:flow={hudState === "flow"}></span>
      <span>{hudText}</span>
      <span class="tag mono num" style={`color:${hudBpmColor}`}>{hudBpmText}</span>
      {#if hudDynMark}
        <span class="tag brass">
          <i style="font-family:Georgia,serif;font-weight:700;color:var(--accent-hi);margin-right:3px">{hudDynMark}</i>
          {hudDynTouch}
        </span>
      {/if}
      <span class="audio-pill" class:loading={audioLoading} class:ready={audioStatus === "ready" || audioStatus === "hd"}>
        <span class="dot" class:loading={audioLoading} class:flow={audioStatus === "ready" || audioStatus === "hd"} class:wait={audioStatus === "error"}></span>
        {INSTRUMENTS.find((i) => i.id === instId)?.name}
        {#if audioLoading}
          · Loading {audioPct}%
        {:else if audioStatus === "hd"}
          · Studio HD
        {:else if audioStatus === "ready"}
          · Ready{audioLoadMs !== null ? ` (${(audioLoadMs / 1000).toFixed(1)}s)` : ""}
        {:else if audioStatus === "error"}
          · Load failed
        {/if}
      </span>
      <div class="mic-hud">
        <span>{midiDeviceName ? `MIDI: ${midiDeviceName}` : micEnabled ? `Mic live · ${micHeard}` : micHeard}</span>
        <div class="mic-meter"><div class="mic-fill" style={`width:${micLevelPct}%`}></div></div>
        <span>{hitsCount}/{totalActiveCount} · {totalActiveCount ? Math.round((hitsCount / totalActiveCount) * 100) : 0}%</span>
      </div>
    </div>

    <div class="stage-card">
      <div class="sheet-wrap" hidden={view === "tiles"}>
        {#if song.bars > 8}
          <div class="sheet-pager">
            <span>{sheetRangeLabel}</span>
            <div class="btns">
              <button type="button" class="btn sm quiet" disabled={sheetPage <= 0} onclick={() => { sheetPage--; redrawSheet(); }}>← Prev</button>
              <button type="button" class="btn sm quiet" disabled={sheetPage >= sheetTotalPages - 1} onclick={() => { sheetPage++; redrawSheet(); }}>Next →</button>
            </div>
          </div>
        {/if}
        <div class="vf-stage" bind:this={vfStageEl}>
          <div class="vf-cursor" bind:this={vfCursorEl}></div>
        </div>
      </div>

      <div class="canvas-wrap" class:compact={view === "split"} class:keys-only={view === "sheet"}>
        <canvas
          bind:this={canvasEl}
          onpointerdown={onCanvasPointerDown}
          onpointerup={() => { if (userPedalDown) setUserPedal(false); }}
        ></canvas>
      </div>

      {#if showPedal}
        <div class="pedal-dock">
          <div class="pedal-meta">
            <span>Sustain pedal (Damper)</span>
            <span style={`color:${pedalDownVisual ? "var(--go)" : pedalCueVisual ? "var(--wait)" : "var(--mist)"}`}>
              {pedalDownVisual ? "DAMPER OPEN (SUSTAINING)" : pedalCueVisual ? "PRESS PEDAL NOW (Shift)" : "RELEASED"}
            </span>
          </div>
          <button
            type="button"
            class="pedal-btn"
            class:down={pedalDownVisual}
            class:cue={pedalCueVisual && !pedalDownVisual}
            onpointerdown={(e) => { e.preventDefault(); setUserPedal(true); }}
            onpointerup={() => setUserPedal(false)}
            onpointerleave={() => { if (userPedalDown) setUserPedal(false); }}
          >
            Sustain Pedal · <kbd>Shift</kbd>
          </button>
          <span class="muted mono" style="font-size:11.5px">Re-pedal on chord changes</span>
        </div>
      {/if}

      <div class="stage-foot">
        <div class="legend">
          <span><span class="sw" style="background:var(--rh)"></span>Right hand</span>
          <span><span class="sw" style="background:var(--lh)"></span>Left hand</span>
          <span><span class="sw" style="background:var(--ped)"></span>Sustain pedal</span>
          <span><span class="sw" style="background:var(--go)"></span>Hit</span>
        </div>
        <span>Click keys, press A-K, hold Shift for sustain pedal, or tap Enter for continuous flow.</span>
      </div>
    </div>
  {/if}
</div>
