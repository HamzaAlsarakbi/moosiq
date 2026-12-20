// Shared Arabic Oud domain constants, 24-TET quarter-tone helpers, and Maqam scale definitions.

export interface OudCourse {
  index: number;
  num: number;
  name: string;
  midi: number;
  doubled: boolean;
  maxSemi: number;
}

export interface OudPosition {
  courseIndex: number;
  semitones: number;
  midi: number;
}

export interface TimeSigInfo {
  num: number;
  den: number;
  beatsPerBar: number;
  vexTimeSig: string;
}

export interface MaqamScaleDef {
  tonicPc: number;
  pcs: number[];
  quarterPcs: number[];
  labels: Record<number, string>;
}

// Standard Arabic 6-course tuning (C4 on top down to C2 bass on bottom).
export const OUD_COURSES: readonly OudCourse[] = [
  { index: 0, num: 1, name: "C4", midi: 60, doubled: true, maxSemi: 12 },
  { index: 1, num: 2, name: "G3", midi: 55, doubled: true, maxSemi: 8 },
  { index: 2, num: 3, name: "D3", midi: 50, doubled: true, maxSemi: 8 },
  { index: 3, num: 4, name: "A2", midi: 45, doubled: true, maxSemi: 8 },
  { index: 4, num: 5, name: "F2", midi: 41, doubled: true, maxSemi: 7 },
  { index: 5, num: 6, name: "C2", midi: 36, doubled: false, maxSemi: 7 }
];

export const MAQAM_SCALES: Record<string, MaqamScaleDef> = {
  "Bayati (D)": {
    tonicPc: 2,
    pcs: [2, 3.5, 5, 7, 9, 10, 0],
    quarterPcs: [3.5],
    labels: { 2: "D", 3.5: "E𝄳", 5: "F", 7: "G", 9: "A", 10: "B♭", 0: "C" }
  },
  "Rast (C)": {
    tonicPc: 0,
    pcs: [0, 2, 3.5, 5, 7, 9, 10.5],
    quarterPcs: [3.5, 10.5],
    labels: { 0: "C", 2: "D", 3.5: "E𝄳", 5: "F", 7: "G", 9: "A", 10.5: "B𝄳" }
  },
  "Sikah (E𝄳)": {
    tonicPc: 3.5,
    pcs: [3.5, 5, 7, 9, 10.5, 0, 2],
    quarterPcs: [3.5, 10.5],
    labels: { 3.5: "E𝄳", 5: "F", 7: "G", 9: "A", 10.5: "B𝄳", 0: "C", 2: "D" }
  },
  "Hijaz (D)": {
    tonicPc: 2,
    pcs: [2, 3, 6, 7, 9, 10, 0],
    quarterPcs: [],
    labels: { 2: "D", 3: "E♭", 6: "F♯", 7: "G", 9: "A", 10: "B♭", 0: "C" }
  },
  "Nahawand (C)": {
    tonicPc: 0,
    pcs: [0, 2, 3, 5, 7, 8, 10, 11],
    quarterPcs: [],
    labels: { 0: "C", 2: "D", 3: "E♭", 5: "F", 7: "G", 8: "A♭", 10: "B♭", 11: "B" }
  },
  "Nahawand (G)": {
    tonicPc: 7,
    pcs: [7, 9, 10, 0, 2, 3, 5, 6],
    quarterPcs: [],
    labels: { 7: "G", 9: "A", 10: "B♭", 0: "C", 2: "D", 3: "E♭", 5: "F", 6: "F♯" }
  }
};

const PC_DEFAULT: Record<number, string> = {
  0: "C",
  0.5: "C𝄲",
  1: "C♯",
  1.5: "D𝄳",
  2: "D",
  2.5: "D𝄲",
  3: "E♭",
  3.5: "E𝄳",
  4: "E",
  4.5: "E𝄲",
  5: "F",
  5.5: "F𝄲",
  6: "F♯",
  6.5: "G𝄳",
  7: "G",
  7.5: "G𝄲",
  8: "A♭",
  8.5: "A𝄳",
  9: "A",
  9.5: "A𝄲",
  10: "B♭",
  10.5: "B𝄳",
  11: "B",
  11.5: "B𝄲"
};

export function roundQuarterMidi(m: number): number {
  return Math.round(m * 2) / 2;
}

export function midiToHz(m: number): number {
  return 440 * Math.pow(2, (m - 69) / 12);
}

export function formatQuarterNote(midi: number, sp?: string): string {
  if (sp) {
    const m = /^([A-Ga-g])(#{1,2}|b{1,2}|db|\+\+|d|\+)?(\d)$/.exec(sp);
    if (m) {
      const letter = m[1].toUpperCase();
      const accMap: Record<string, string> = {
        d: "𝄳",
        "+": "𝄲",
        b: "♭",
        "#": "♯",
        bb: "𝄫",
        "##": "𝄪",
        db: "♭𝄳",
        "++": "♯𝄲"
      };
      return letter + (m[2] ? accMap[m[2]] || m[2] : "") + m[3];
    }
  }
  const q = roundQuarterMidi(midi);
  const oct = Math.floor(q / 12) - 1;
  const pc = ((q % 12) + 12) % 12;
  return (PC_DEFAULT[pc] || "C") + oct;
}

export function parseTimeSig(timeSig?: string): TimeSigInfo {
  const s = (timeSig || "4/4").trim();
  if (s === "3/8") return { num: 3, den: 8, beatsPerBar: 1.5, vexTimeSig: "3/8" };
  if (s === "10/8") return { num: 10, den: 8, beatsPerBar: 5, vexTimeSig: "10/8" };
  if (s === "2/4") return { num: 2, den: 4, beatsPerBar: 2, vexTimeSig: "2/4" };
  if (s === "3/4") return { num: 3, den: 4, beatsPerBar: 3, vexTimeSig: "3/4" };
  return { num: 4, den: 4, beatsPerBar: 4, vexTimeSig: "4/4" };
}

export function resolveOudPosition(midi: number, preferredCourse?: number): OudPosition {
  const q = Math.max(36, Math.min(72, roundQuarterMidi(midi)));
  if (
    typeof preferredCourse === "number" &&
    Number.isInteger(preferredCourse) &&
    preferredCourse >= 0 &&
    preferredCourse < OUD_COURSES.length
  ) {
    const c = OUD_COURSES[preferredCourse];
    const semi = q - c.midi;
    if (semi >= 0 && semi <= c.maxSemi) {
      return { courseIndex: c.index, semitones: semi, midi: q };
    }
  }

  for (const c of OUD_COURSES) {
    if (Math.abs(q - c.midi) < 0.01) {
      return { courseIndex: c.index, semitones: 0, midi: q };
    }
  }

  let best: (OudPosition & { score: number }) | null = null;
  for (const c of OUD_COURSES) {
    const semi = q - c.midi;
    if (semi < 0 || semi > c.maxSemi) continue;
    const score = semi <= 5.5 ? semi : 20 + semi;
    if (!best || score < best.score) {
      best = { courseIndex: c.index, semitones: semi, midi: q, score };
    }
  }
  if (best) {
    return { courseIndex: best.courseIndex, semitones: best.semitones, midi: best.midi };
  }
  return { courseIndex: 0, semitones: Math.max(0, q - 60), midi: q };
}
