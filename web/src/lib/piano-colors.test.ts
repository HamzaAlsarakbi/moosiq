import assert from "node:assert/strict";
import test from "node:test";
import {
  collectListenKeyHands,
  getPianoKeyFill,
  getPianoSheetHitColor,
  getPianoSparkColor,
  getPianoTileStyle,
  PIANO_PALETTE,
  resolvePressedKeyHand
} from "./piano-colors.ts";

test("getPianoTileStyle handles unhit RH/LH, loud glow/stroke thresholds, and inactive hand alpha", () => {
  const rhSoft = getPianoTileStyle({ hand: "R", hit: false, waiting: false, active: true, vel: 60 });
  assert.equal(rhSoft.top, "#56d4b3");
  assert.equal(rhSoft.bottom, "#299578");
  assert.equal(rhSoft.shadowColor, null);
  assert.equal(rhSoft.shadowBlur, 0);
  assert.equal(rhSoft.strokeColor, null);
  assert.equal(rhSoft.strokeWidth, 0);
  assert.equal(rhSoft.labelColor, "#0b0d0c");
  assert.ok(rhSoft.alpha > 0.65 && rhSoft.alpha < 0.75);

  const rhLoud = getPianoTileStyle({ hand: "R", hit: false, waiting: false, active: true, vel: 100 });
  assert.equal(rhLoud.shadowColor, "rgba(86,212,179,0.55)");
  assert.equal(rhLoud.shadowBlur, 10);
  assert.equal(rhLoud.strokeColor, "rgba(244,239,230,0.45)");
  assert.equal(rhLoud.strokeWidth, 1.2);

  const lhLoud = getPianoTileStyle({ hand: "L", hit: false, waiting: false, active: true, vel: 100 });
  assert.equal(lhLoud.top, "#ef946f");
  assert.equal(lhLoud.bottom, "#c85f39");
  assert.equal(lhLoud.shadowColor, "rgba(239,148,111,0.55)");
  assert.equal(lhLoud.shadowBlur, 10);
  assert.equal(lhLoud.strokeColor, "rgba(244,239,230,0.45)");
  assert.equal(lhLoud.strokeWidth, 1.2);
  assert.equal(lhLoud.labelColor, "#0b0d0c");

  const lhInactive = getPianoTileStyle({ hand: "L", hit: false, waiting: false, active: false, vel: 110 });
  assert.equal(lhInactive.alpha, 0.18);
  assert.equal(lhInactive.shadowColor, null);
  assert.equal(lhInactive.strokeColor, null);
});

test("getPianoTileStyle preserves hand color for hit tiles, inactive hit alpha, and waiting priority", () => {
  const rhHit = getPianoTileStyle({ hand: "R", hit: true, waiting: false, active: true, vel: 100 });
  assert.deepEqual(rhHit, {
    top: "#25755f",
    bottom: "#174d3f",
    alpha: 0.88,
    shadowColor: null,
    shadowBlur: 0,
    strokeColor: "rgba(63, 185, 152, 0.36)",
    strokeWidth: 1,
    labelColor: "#d6f2ea"
  });

  const lhHit = getPianoTileStyle({ hand: "L", hit: true, waiting: false, active: true, vel: 100 });
  assert.deepEqual(lhHit, {
    top: "#9b4929",
    bottom: "#6b2f19",
    alpha: 0.88,
    shadowColor: null,
    shadowBlur: 0,
    strokeColor: "rgba(224, 123, 83, 0.38)",
    strokeWidth: 1,
    labelColor: "#f5d7c6"
  });

  const lhHitInactive = getPianoTileStyle({ hand: "L", hit: true, waiting: false, active: false, vel: 90 });
  assert.equal(lhHitInactive.top, "#9b4929");
  assert.equal(lhHitInactive.bottom, "#6b2f19");
  assert.equal(lhHitInactive.alpha, 0.18);
  assert.equal(lhHitInactive.strokeColor, null);
  assert.equal(lhHitInactive.strokeWidth, 0);

  const waitingOverHit = getPianoTileStyle({ hand: "L", hit: true, waiting: true, active: true, vel: 80 });
  assert.deepEqual(waitingOverHit, {
    top: "#fae095",
    bottom: "#d99b4e",
    alpha: 1,
    shadowColor: "rgba(243,201,105,0.75)",
    shadowBlur: 14,
    strokeColor: null,
    strokeWidth: 0,
    labelColor: "#1a1206"
  });
});

test("collectListenKeyHands tracks RH, LH, simultaneous unison as both, hand filters, and beat bounds", () => {
  const notes = [
    { midi: 38, hand: "L" as const, start: 0, dur: 1.5 },
    { midi: 62, hand: "R" as const, start: 0, dur: 1.5 },
    { midi: 60, hand: "L" as const, start: 1.0, dur: 1.0 },
    { midi: 60, hand: "R" as const, start: 1.0, dur: 1.0 },
    { midi: 74, hand: "R" as const, start: 3.0, dur: 1.0 }
  ];

  const atBeat05 = collectListenKeyHands(notes, 0.5, "both");
  assert.equal(atBeat05.get(38), "L");
  assert.equal(atBeat05.get(62), "R");
  assert.equal(atBeat05.has(60), false);
  assert.equal(atBeat05.has(74), false);

  const atBeat12 = collectListenKeyHands(notes, 1.2, "both");
  assert.equal(atBeat12.get(38), "L");
  assert.equal(atBeat12.get(62), "R");
  assert.equal(atBeat12.get(60), "both");

  const rhOnly = collectListenKeyHands(notes, 1.2, "R");
  assert.equal(rhOnly.has(38), false);
  assert.equal(rhOnly.get(62), "R");
  assert.equal(rhOnly.get(60), "R");

  const lhOnly = collectListenKeyHands(notes, 1.2, "L");
  assert.equal(lhOnly.get(38), "L");
  assert.equal(lhOnly.has(62), false);
  assert.equal(lhOnly.get(60), "L");

  const atBeat25 = collectListenKeyHands(notes, 2.5, "both");
  assert.equal(atBeat25.size, 0);
});

test("resolvePressedKeyHand follows matchedHand > handFilter > waiting > active note > null", () => {
  const notes = [
    { midi: 50, hand: "L" as const, start: 2.0, dur: 1.0 },
    { midi: 62, hand: "R" as const, start: 2.0, dur: 1.0 }
  ];
  const waiting = [{ midi: 50, hand: "L" as const }];

  assert.equal(
    resolvePressedKeyHand({
      midi: 50,
      matchedHand: "R",
      handFilter: "L",
      notes,
      waiting,
      beat: 2.1
    }),
    "R"
  );

  assert.equal(
    resolvePressedKeyHand({
      midi: 70,
      matchedHand: null,
      handFilter: "L",
      notes,
      waiting: [],
      beat: 2.1
    }),
    "L"
  );

  assert.equal(
    resolvePressedKeyHand({
      midi: 50,
      matchedHand: null,
      handFilter: "both",
      notes: [],
      waiting,
      beat: 0
    }),
    "L"
  );

  assert.equal(
    resolvePressedKeyHand({
      midi: 62,
      matchedHand: null,
      handFilter: "both",
      notes,
      waiting: [],
      beat: 1.85
    }),
    "R"
  );

  assert.equal(
    resolvePressedKeyHand({
      midi: 64,
      matchedHand: null,
      handFilter: "both",
      notes,
      waiting,
      beat: 2.1
    }),
    null
  );
});

test("getPianoKeyFill enforces isDown > isWait > listenHand > idle with exact palettes and label contrast", () => {
  // Priority: isDown overrides isWait and listenHand
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: true, downHand: "L", isWait: true, listenHand: "R" }),
    { stops: ["#c45d35", "#85381b"], horizontalSplit: false, labelColor: "#fcebe3" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: true, downHand: "L", isWait: false, listenHand: null }),
    { stops: ["#d66c42", "#7f3519"], horizontalSplit: false, labelColor: "#fcebe3" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: true, downHand: "R", isWait: false, listenHand: null }),
    { stops: ["#2f8c73", "#1b5948"], horizontalSplit: false, labelColor: "#e6f7f1" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: true, downHand: "R", isWait: false, listenHand: null }),
    { stops: ["#38a386", "#195444"], horizontalSplit: false, labelColor: "#e6f7f1" }
  );

  // Unmatched free press
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: true, downHand: null, isWait: false, listenHand: null }),
    { stops: ["#cfc8bc", "#9b9487"], horizontalSplit: false, labelColor: "#141615" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: true, downHand: null, isWait: false, listenHand: null }),
    { stops: ["#636865", "#383b39"], horizontalSplit: false, labelColor: "#f4efe6" }
  );

  // Wait overrides listenHand
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: false, downHand: null, isWait: true, listenHand: "R" }),
    { stops: ["#fce6a6", "#d99b4e"], horizontalSplit: false, labelColor: "#1a1206" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: false, downHand: null, isWait: true, listenHand: "L" }),
    { stops: ["#f3c969", "#b87d35"], horizontalSplit: false, labelColor: "#1a1206" }
  );

  // Listen mode RH, LH, and simultaneous unison split
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: false, downHand: null, isWait: false, listenHand: "R" }),
    { stops: ["#2f8c73", "#1b5948"], horizontalSplit: false, labelColor: "#e6f7f1" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: false, downHand: null, isWait: false, listenHand: "L" }),
    { stops: ["#c45d35", "#85381b"], horizontalSplit: false, labelColor: "#fcebe3" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: false, downHand: null, isWait: false, listenHand: "both" }),
    { stops: ["#b3512c", "#267862"], horizontalSplit: true, labelColor: "#f4efe6" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: false, downHand: null, isWait: false, listenHand: "both" }),
    { stops: ["#c45d35", "#2f8c73"], horizontalSplit: true, labelColor: "#f4efe6" }
  );

  // Idle
  assert.deepEqual(
    getPianoKeyFill({ black: false, isDown: false, downHand: null, isWait: false, listenHand: null }),
    { stops: ["#f7f3eb", "#e1dacd"], horizontalSplit: false, labelColor: "#6b655a" }
  );
  assert.deepEqual(
    getPianoKeyFill({ black: true, isDown: false, downHand: null, isWait: false, listenHand: null }),
    { stops: ["#272a28", "#0d0f0e"], horizontalSplit: false, labelColor: "#6b655a" }
  );
});

test("getPianoSparkColor, getPianoSheetHitColor, and PIANO_PALETTE match hand colors", () => {
  assert.equal(getPianoSparkColor("R"), "#3fb998");
  assert.equal(getPianoSparkColor("L"), "#e07b53");
  assert.equal(getPianoSheetHitColor("R"), "#35a687");
  assert.equal(getPianoSheetHitColor("L"), "#cf6a42");
  assert.equal(PIANO_PALETTE.spark.R, "#3fb998");
  assert.equal(PIANO_PALETTE.spark.L, "#e07b53");
});
