export interface ParsedTimeSig {
  numBeats: number;
  beatValue: number;
  beatsPerBar: number;
  label: string;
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
