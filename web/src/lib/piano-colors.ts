import type { NoteEvent } from "./types.ts";

export type PianoHand = "R" | "L";
export type KeyHighlightHand = PianoHand | "both" | null;

export interface TileStyle {
  top: string;
  bottom: string;
  alpha: number;
  shadowColor: string | null;
  shadowBlur: number;
  strokeColor: string | null;
  strokeWidth: number;
  labelColor: string;
}

export interface KeyFillStyle {
  stops: [string, string];
  horizontalSplit: boolean;
  labelColor: string;
}

export interface PressedKeyState {
  until: number;
  hand: PianoHand | null;
}

export const PIANO_PALETTE = {
  tile: {
    unhit: {
      R: { top: "#56d4b3", bottom: "#299578", glow: "rgba(86,212,179,0.55)", label: "#0b0d0c" },
      L: { top: "#ef946f", bottom: "#c85f39", glow: "rgba(239,148,111,0.55)", label: "#0b0d0c" }
    },
    hit: {
      R: { top: "#25755f", bottom: "#174d3f", stroke: "rgba(63, 185, 152, 0.36)", label: "#d6f2ea" },
      L: { top: "#9b4929", bottom: "#6b2f19", stroke: "rgba(224, 123, 83, 0.38)", label: "#f5d7c6" }
    },
    wait: { top: "#fae095", bottom: "#d99b4e", glow: "rgba(243,201,105,0.75)", label: "#1a1206" }
  },
  key: {
    R: {
      white: ["#2f8c73", "#1b5948"] as [string, string],
      black: ["#38a386", "#195444"] as [string, string],
      label: "#e6f7f1"
    },
    L: {
      white: ["#c45d35", "#85381b"] as [string, string],
      black: ["#d66c42", "#7f3519"] as [string, string],
      label: "#fcebe3"
    },
    both: {
      white: ["#b3512c", "#267862"] as [string, string],
      black: ["#c45d35", "#2f8c73"] as [string, string],
      label: "#f4efe6"
    },
    unmatched: {
      white: ["#cfc8bc", "#9b9487"] as [string, string],
      black: ["#636865", "#383b39"] as [string, string],
      whiteLabel: "#141615",
      blackLabel: "#f4efe6"
    },
    wait: {
      white: ["#fce6a6", "#d99b4e"] as [string, string],
      black: ["#f3c969", "#b87d35"] as [string, string],
      label: "#1a1206"
    },
    idle: {
      white: ["#f7f3eb", "#e1dacd"] as [string, string],
      black: ["#272a28", "#0d0f0e"] as [string, string],
      label: "#6b655a"
    }
  },
  spark: {
    R: "#3fb998",
    L: "#e07b53"
  },
  sheetHit: {
    R: "#35a687",
    L: "#cf6a42"
  }
} as const;

export function getPianoTileStyle(opts: {
  hand: PianoHand;
  hit: boolean;
  waiting: boolean;
  active: boolean;
  vel?: number;
}): TileStyle {
  const { hand, hit, waiting, active, vel } = opts;
  if (waiting) {
    const w = PIANO_PALETTE.tile.wait;
    return {
      top: w.top,
      bottom: w.bottom,
      alpha: 1,
      shadowColor: w.glow,
      shadowBlur: 14,
      strokeColor: null,
      strokeWidth: 0,
      labelColor: w.label
    };
  }
  if (hit) {
    const h = PIANO_PALETTE.tile.hit[hand];
    return {
      top: h.top,
      bottom: h.bottom,
      alpha: active ? 0.88 : 0.18,
      shadowColor: null,
      shadowBlur: 0,
      strokeColor: active ? h.stroke : null,
      strokeWidth: active ? 1 : 0,
      labelColor: h.label
    };
  }
  const u = PIANO_PALETTE.tile.unhit[hand];
  const velNorm = Math.max(0, Math.min(1, ((vel || 80) - 24) / 94));
  const hasGlow = active && velNorm > 0.65;
  const hasStroke = active && velNorm > 0.68;
  return {
    top: u.top,
    bottom: u.bottom,
    alpha: active ? 0.52 + velNorm * 0.48 : 0.18,
    shadowColor: hasGlow ? u.glow : null,
    shadowBlur: hasGlow ? 10 : 0,
    strokeColor: hasStroke ? "rgba(244,239,230,0.45)" : null,
    strokeWidth: hasStroke ? 1.2 : 0,
    labelColor: u.label
  };
}

export function collectListenKeyHands(
  notes: ReadonlyArray<Pick<NoteEvent, "midi" | "hand" | "start" | "dur">>,
  beat: number,
  handFilter: "both" | PianoHand
): Map<number, PianoHand | "both"> {
  const hands = new Map<number, PianoHand | "both">();
  for (const n of notes) {
    if (handFilter !== "both" && n.hand !== handFilter) continue;
    if (beat < n.start || beat > n.start + n.dur) continue;
    const prev = hands.get(n.midi);
    if (!prev) {
      hands.set(n.midi, n.hand);
    } else if (prev !== n.hand) {
      hands.set(n.midi, "both");
    }
  }
  return hands;
}

export function resolvePressedKeyHand(opts: {
  midi: number;
  matchedHand: PianoHand | null;
  handFilter: "both" | PianoHand;
  notes: ReadonlyArray<Pick<NoteEvent, "midi" | "hand" | "start" | "dur">>;
  waiting: ReadonlyArray<Pick<NoteEvent, "midi" | "hand">>;
  beat: number;
}): PianoHand | null {
  const { midi, matchedHand, handFilter, notes, waiting, beat } = opts;
  if (matchedHand !== null) return matchedHand;
  if (handFilter === "R" || handFilter === "L") return handFilter;
  for (const n of waiting) {
    if (Math.abs(n.midi - midi) < 0.01) return n.hand;
  }
  for (const n of notes) {
    if (Math.abs(n.midi - midi) < 0.01 && beat >= n.start - 0.18 && beat <= n.start + n.dur) {
      return n.hand;
    }
  }
  return null;
}

function activeHandKeyFill(hand: PianoHand | "both", black: boolean): KeyFillStyle {
  if (hand === "both") {
    const b = PIANO_PALETTE.key.both;
    return { stops: black ? b.black : b.white, horizontalSplit: true, labelColor: b.label };
  }
  const p = PIANO_PALETTE.key[hand];
  return { stops: black ? p.black : p.white, horizontalSplit: false, labelColor: p.label };
}

export function getPianoKeyFill(opts: {
  black: boolean;
  isDown: boolean;
  downHand: PianoHand | null;
  isWait: boolean;
  listenHand: KeyHighlightHand;
}): KeyFillStyle {
  const { black, isDown, downHand, isWait, listenHand } = opts;
  if (isDown) {
    if (downHand !== null) return activeHandKeyFill(downHand, black);
    const u = PIANO_PALETTE.key.unmatched;
    return {
      stops: black ? u.black : u.white,
      horizontalSplit: false,
      labelColor: black ? u.blackLabel : u.whiteLabel
    };
  }
  if (isWait) {
    const w = PIANO_PALETTE.key.wait;
    return { stops: black ? w.black : w.white, horizontalSplit: false, labelColor: w.label };
  }
  if (listenHand !== null) {
    return activeHandKeyFill(listenHand, black);
  }
  const idle = PIANO_PALETTE.key.idle;
  return { stops: black ? idle.black : idle.white, horizontalSplit: false, labelColor: idle.label };
}

export function getPianoSparkColor(hand: PianoHand): string {
  return PIANO_PALETTE.spark[hand];
}

export function getPianoSheetHitColor(hand: PianoHand): string {
  return PIANO_PALETTE.sheetHit[hand];
}
