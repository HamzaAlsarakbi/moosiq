import type { KeySigChange, TimeSigChange } from "./types";

export interface ParsedTimeSig {
  numBeats: number;
  beatValue: number;
  beatsPerBar: number;
  label: string;
}

export interface BarInfo {
  bar: number;
  startBeat: number;
  endBeat: number;
  beatsPerBar: number;
  beatStep: number;
  timeSig: ParsedTimeSig;
  vfKey: string;
  prevVfKey: string;
  timeSigChanged: boolean;
  keySigChanged: boolean;
}

export interface BarLayout {
  bars: BarInfo[];
  totalBeats: number;
}

export function parseTimeSig(timeSig?: string): ParsedTimeSig {
  const m = timeSig ? /^(\d+)\s*\/\s*(\d+)$/.exec(timeSig.trim()) : null;
  if (m) {
    const numBeats = Number(m[1]);
    const beatValue = Number(m[2]);
    if (numBeats >= 1 && numBeats <= 12 && (beatValue === 2 || beatValue === 4 || beatValue === 8)) {
      return {
        numBeats,
        beatValue,
        beatsPerBar: numBeats * (4 / beatValue),
        label: `${numBeats}/${beatValue}`
      };
    }
  }
  return { numBeats: 4, beatValue: 4, beatsPerBar: 4, label: "4/4" };
}

export function beatStepForTimeSig(ts: ParsedTimeSig): number {
  return 4 / ts.beatValue;
}

export function buildBarLayout(
  bars: number,
  defaultTimeSig?: string,
  timeSigMap?: TimeSigChange[],
  defaultVfKey?: string,
  keySigMap?: KeySigChange[]
): BarLayout {
  const count = Math.max(1, Math.floor(bars || 1));
  const tsByBar = new Map<number, string>();
  if (timeSigMap) {
    for (const entry of timeSigMap) {
      tsByBar.set(entry.bar, entry.timeSig);
    }
  }
  const keyByBar = new Map<number, string>();
  if (keySigMap) {
    for (const entry of keySigMap) {
      keyByBar.set(entry.bar, entry.vfKey);
    }
  }

  let curTs = parseTimeSig(tsByBar.get(1) ?? defaultTimeSig);
  let curKey = keyByBar.get(1) ?? (defaultVfKey || "");
  let cursor = 0;
  const out: BarInfo[] = [];

  for (let b = 1; b <= count; b++) {
    let timeSigChanged = false;
    let keySigChanged = false;
    const prevVfKey = b === 1 ? "" : curKey;
    if (b > 1) {
      const nextTsRaw = tsByBar.get(b);
      if (nextTsRaw !== undefined) {
        const nextTs = parseTimeSig(nextTsRaw);
        if (nextTs.label !== curTs.label) {
          timeSigChanged = true;
          curTs = nextTs;
        }
      }
      const nextKey = keyByBar.get(b);
      if (nextKey !== undefined && nextKey !== curKey) {
        keySigChanged = true;
        curKey = nextKey;
      }
    }
    const startBeat = cursor;
    const endBeat = cursor + curTs.beatsPerBar;
    out.push({
      bar: b,
      startBeat,
      endBeat,
      beatsPerBar: curTs.beatsPerBar,
      beatStep: beatStepForTimeSig(curTs),
      timeSig: curTs,
      vfKey: curKey,
      prevVfKey,
      timeSigChanged,
      keySigChanged
    });
    cursor = endBeat;
  }
  return { bars: out, totalBeats: cursor };
}

export function barAtBeat(layout: BarLayout, beat: number): BarInfo {
  const bars = layout.bars;
  if (beat <= 0 || bars.length === 1) return bars[0];
  if (beat >= layout.totalBeats) return bars[bars.length - 1];
  let lo = 0;
  let hi = bars.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const bar = bars[mid];
    if (beat < bar.startBeat - 1e-9) {
      hi = mid - 1;
    } else if (beat >= bar.endBeat - 1e-9) {
      lo = mid + 1;
    } else {
      return bar;
    }
  }
  return bars[Math.min(bars.length - 1, Math.max(0, lo))];
}

export const KEY_ACCIDENTALS: Record<string, Record<string, string>> = {
  Gm: { b: "b", e: "b" },
  Bb: { b: "b", e: "b" },
  Dm: { b: "b" },
  F: { b: "b" },
  Cm: { b: "b", e: "b", a: "b" },
  Eb: { b: "b", e: "b", a: "b" },
  Fm: { b: "b", e: "b", a: "b", d: "b" },
  Ab: { b: "b", e: "b", a: "b", d: "b" },
  "C#m": { f: "#", c: "#", g: "#", d: "#" },
  E: { f: "#", c: "#", g: "#", d: "#" },
  G: { f: "#" },
  Em: { f: "#" },
  D: { f: "#", c: "#" },
  Bm: { f: "#", c: "#" },
  A: { f: "#", c: "#", g: "#" },
  "F#m": { f: "#", c: "#", g: "#" },
  Am: {},
  C: {}
};

const SHARP_NAMES = ["c", "c#", "d", "d#", "e", "f", "f#", "g", "g#", "a", "a#", "b"];
const FLAT_NAMES = ["c", "db", "d", "eb", "e", "f", "gb", "g", "ab", "a", "bb", "b"];

export function parseSpellingToVex(
  sp: string,
  midi: number,
  vfKey: string,
  barAcc: Map<string, string>,
  octaveShift = 0
): { key: string; drawAcc: string | null } {
  const keyMap = KEY_ACCIDENTALS[vfKey] || {};
  const isFlatKey = Object.values(keyMap).some((v) => v === "b");

  let letter: string;
  let acc: string;
  let octNum: number;
  const m = sp ? /^([A-Ga-g])(#{1,2}|b{1,2}|db|\+\+|d|\+)?(\d)$/.exec(sp) : null;
  if (m) {
    letter = m[1].toLowerCase();
    acc = m[2] || "";
    octNum = Number(m[3]) + octaveShift;
  } else {
    const names = isFlatKey ? FLAT_NAMES : SHARP_NAMES;
    const rounded = Math.round(midi);
    const nm = names[((rounded % 12) + 12) % 12];
    letter = nm[0];
    acc = nm.length > 1 ? nm.slice(1) : "";
    octNum = Math.floor(rounded / 12) - 1 + octaveShift;
  }

  const oct = String(octNum);
  const defaultAcc = keyMap[letter] || "";
  const slot = letter + oct;
  const curAcc = barAcc.has(slot) ? barAcc.get(slot)! : defaultAcc;
  let drawAcc: string | null = null;
  if (acc !== curAcc) {
    drawAcc = acc === "" ? "n" : acc;
    barAcc.set(slot, acc);
  }
  // VexFlow 4 StaveNote rejects microtonal tokens inside key strings (e.g. "ed/4").
  const isMicrotonal = acc === "d" || acc === "+" || acc === "db" || acc === "++";
  const key = isMicrotonal ? `${letter}/${oct}` : `${letter}${acc}/${oct}`;
  return { key, drawAcc };
}
