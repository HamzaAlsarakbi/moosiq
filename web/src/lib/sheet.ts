import {
  Accidental,
  Annotation,
  BarlineType,
  Beam,
  Dot,
  Formatter,
  Renderer,
  Stave,
  StaveConnector,
  StaveNote,
  Tuplet,
  Voice
} from "vexflow";
import { buildBarLayout, KEY_ACCIDENTALS, parseSpellingToVex, parseTimeSig, type BarInfo } from "./music.ts";
export { parseSpellingToVex };
import type { NoteEvent, SongPayload } from "./types";

export interface VFMeasureBox {
  bar: number;
  x: number;
  w: number;
}

export interface VFNoteRef {
  el: SVGElement;
  hand: "R" | "L";
  ids: number[];
}

export interface VFNotePosition {
  id: number;
  start: number;
  end: number;
  xCenter: number;
  barEndX: number;
}

export interface SheetRenderResult {
  measures: VFMeasureBox[];
  noteEls: VFNoteRef[];
  notePositions: VFNotePosition[];
  svgWidth: number;
  page: number;
  totalPages: number;
  startBar: number;
  endBar: number;
}

export function resolveKeyAccidental(vfKey: string, letter: string): string {
  return KEY_ACCIDENTALS[vfKey]?.[letter.toLowerCase()] ?? "";
}

export function decomposeRestDurations(beats: number): string[] {
  const out: string[] = [];
  let rem = beats;
  const units: [number, string][] = [
    [2.0, "hr"],
    [1.0, "qr"],
    [0.5, "8r"],
    [0.25, "16r"]
  ];
  for (const [val, dur] of units) {
    while (rem >= val - 0.04) {
      out.push(dur);
      rem -= val;
    }
  }
  return out;
}

export function durToVex(beats: number, allowTriplets = true) {
  if (beats >= 3.85) return { d: "w", dots: 0, triplet: false };
  if (beats >= 2.35) return { d: "hd", dots: 1, triplet: false };
  if (beats >= 1.85) return { d: "h", dots: 0, triplet: false };
  if (beats >= 1.38) return { d: "qd", dots: 1, triplet: false };
  if (beats >= 0.88) return { d: "q", dots: 0, triplet: false };
  if (beats >= 0.65) return { d: "8d", dots: 1, triplet: false };
  if (beats >= 0.42) return { d: "8", dots: 0, triplet: false };
  if (allowTriplets && beats >= 0.28) return { d: "8", dots: 0, triplet: true };
  if (beats < 0.19) return { d: "32", dots: 0, triplet: false };
  return { d: "16", dots: 0, triplet: false };
}

function decomposeRests(beats: number, clef: "treble" | "bass"): StaveNote[] {
  const key = clef === "treble" ? "b/4" : "d/3";
  return decomposeRestDurations(beats).map((dur) => {
    const rn = new StaveNote({ clef, keys: [key], duration: dur });
    rn.setStyle({ fillStyle: "rgba(244,239,230,0.48)", strokeStyle: "rgba(244,239,230,0.48)" });
    return rn;
  });
}

interface BuiltNote {
  vfNote: StaveNote;
  triplet: boolean;
  isRest: boolean;
  meta: { hand: "R" | "L"; ids: number[] } | null;
}

function buildBarNotes(
  song: SongPayload,
  barInfo: BarInfo,
  hand: "R" | "L",
  clef: "treble" | "bass",
  handFilter: string
): BuiltNote[] {
  const b0 = barInfo.startBeat;
  const b1 = barInfo.endBeat;
  const barNotes = song.notes.filter((n) => n.hand === hand && n.start >= b0 - 0.005 && n.start < b1 - 0.005);
  const groups = new Map<number, NoteEvent[]>();
  for (const n of barNotes) {
    const k = Math.round(n.start * 1000) / 1000;
    const arr = groups.get(k);
    if (arr) arr.push(n);
    else groups.set(k, [n]);
  }
  const onsets = [...groups.keys()].sort((a, b) => a - b);
  if (!onsets.length) {
    const rn = new StaveNote({ clef, keys: [clef === "treble" ? "b/4" : "d/3"], duration: "wr" });
    rn.setStyle({ fillStyle: "rgba(244,239,230,0.44)", strokeStyle: "rgba(244,239,230,0.44)" });
    return [{ vfNote: rn, triplet: false, isRest: true, meta: null }];
  }

  const barAcc = new Map<string, string>();
  const active = handFilter === "both" || handFilter === hand;
  const baseCol = active ? (hand === "R" ? "#d6f2ea" : "#f5d7c6") : "rgba(189,181,167,0.26)";
  const out: BuiltNote[] = [];

  if (onsets[0] - b0 >= 0.2) {
    for (const rn of decomposeRests(onsets[0] - b0, clef)) {
      out.push({ vfNote: rn, triplet: false, isRest: true, meta: null });
    }
  }

  onsets.forEach((onset, idx) => {
    const list = groups.get(onset)!.sort((a, b) => a.midi - b.midi);
    const nextOnset = idx + 1 < onsets.length ? onsets[idx + 1] : b1;
    const step = nextOnset - onset;
    const minDur = Math.min(...list.map((x) => x.dur));
    const slotBeats = step < 0.27 ? step : Math.min(step, Math.max(minDur, step));
    const { d, dots, triplet } = durToVex(slotBeats, true);

    const seen = new Set<string>();
    const uniqKeys: { key: string; drawAcc: string | null }[] = [];
    for (const x of list) {
      const v = parseSpellingToVex(x.sp, x.midi, barInfo.vfKey, barAcc, 0);
      if (!seen.has(v.key)) {
        seen.add(v.key);
        uniqKeys.push(v);
      }
    }
    const sn = new StaveNote({ clef, keys: uniqKeys.map((v) => v.key), duration: d, autoStem: true });
    uniqKeys.forEach((v, ki) => {
      if (v.drawAcc) sn.addModifier(new Accidental(v.drawAcc), ki);
    });
    if (dots > 0) Dot.buildAndAttach([sn], { all: true });
    sn.setStyle({ fillStyle: baseCol, strokeStyle: baseCol });
    out.push({ vfNote: sn, triplet, isRest: false, meta: { hand, ids: list.map((x) => x.id) } });
  });
  return out;
}

function buildBeamsAndTuplets(pack: BuiltNote[], beamColor: string) {
  const beams: Beam[] = [];
  const tuplets: Tuplet[] = [];
  const regular: StaveNote[] = [];
  let i = 0;
  while (i < pack.length) {
    if (pack[i].isRest) {
      i++;
      continue;
    }
    if (
      pack[i].triplet &&
      i + 2 < pack.length &&
      !pack[i + 1].isRest &&
      !pack[i + 2].isRest &&
      pack[i + 1].triplet &&
      pack[i + 2].triplet
    ) {
      const grp = [pack[i].vfNote, pack[i + 1].vfNote, pack[i + 2].vfNote];
      try {
        const bm = new Beam(grp);
        bm.setStyle({ fillStyle: beamColor, strokeStyle: beamColor });
        beams.push(bm);
        tuplets.push(new Tuplet(grp, { numNotes: 3, notesOccupied: 2 }));
      } catch {
        // ignore degenerate groups
      }
      i += 3;
    } else {
      regular.push(pack[i].vfNote);
      i++;
    }
  }
  if (regular.length >= 2) {
    try {
      Beam.generateBeams(regular).forEach((bm) => {
        bm.setStyle({ fillStyle: beamColor, strokeStyle: beamColor });
        beams.push(bm);
      });
    } catch {
      // ignore
    }
  }
  return { beams, tuplets };
}

function renderOudSheet(
  host: HTMLElement,
  song: SongPayload,
  opts: {
    page: number;
    compact: boolean;
    showChords: boolean;
    loopOn: boolean;
    loopA: number;
    loopB: number;
  }
): SheetRenderResult {
  host.querySelectorAll("svg").forEach((el) => el.remove());

  const ts = parseTimeSig(song.timeSig);
  const barsPerPage = 4;
  const totalPages = Math.max(1, Math.ceil(song.bars / barsPerPage));
  const page = Math.max(0, Math.min(totalPages - 1, opts.page));
  const startBar = page * barsPerPage;
  const endBar = Math.min(song.bars, startBar + barsPerPage);
  const count = endBar - startBar;

  const is10_8 = song.timeSig === "10/8";
  const firstW = is10_8 ? 355 : 300;
  const barW = is10_8 ? 292 : 246;
  const padX = 18;
  const totalW = padX * 2 + firstW + Math.max(0, count - 1) * barW;
  const totalH = opts.compact ? 148 : 176;
  const staveY = opts.compact ? 36 : 46;

  const renderer = new Renderer(host as HTMLDivElement, Renderer.Backends.SVG);
  renderer.resize(totalW, totalH);
  const ctx = renderer.getContext();
  ctx.setStrokeStyle("rgba(244,239,230,0.44)");
  ctx.setFillStyle("#f4efe6");
  const svgEl = host.querySelector("svg")!;
  svgEl.setAttribute("viewBox", `0 0 ${totalW} ${totalH}`);

  const measures: VFMeasureBox[] = [];
  const noteEls: VFNoteRef[] = [];
  const notePositions: VFNotePosition[] = [];

  let x = padX;
  for (let idx = 0; idx < count; idx++) {
    const b = startBar + idx;
    const w = idx === 0 ? firstW : barW;
    const stave = new Stave(x, staveY, w);
    if (idx === 0) {
      stave.addClef("treble", "default", "8vb");
      if (b === 0) {
        stave.addTimeSignature(ts.label);
      }
    }
    if (b === song.bars - 1) {
      stave.setEndBarType(BarlineType.END);
    }
    stave.setContext(ctx).draw();

    const noteStartX = stave.getNoteStartX();
    const barRightX = x + w - 12;
    const barInnerW = Math.max(90, barRightX - noteStartX);
    measures.push({ bar: b + 1, x: noteStartX, w: barInnerW });

    const b0 = b * ts.beatsPerBar;
    const b1 = b0 + ts.beatsPerBar;
    const barNotes = song.notes
      .filter((n) => n.start >= b0 - 0.005 && n.start < b1 - 0.005)
      .sort((a, c) => a.start - c.start);

    const barAcc = new Map<string, string>();
    const vfNotes: StaveNote[] = [];
    const metas: NoteEvent[] = [];

    for (const n of barNotes) {
      const parsed = parseSpellingToVex(n.sp, n.midi, "", barAcc, 1);
      const { d, dots } = durToVex(n.dur, false);
      const sn = new StaveNote({ clef: "treble", keys: [parsed.key], duration: d, autoStem: true });
      if (parsed.drawAcc) sn.addModifier(new Accidental(parsed.drawAcc), 0);
      if (dots > 0) Dot.buildAndAttach([sn], { all: true });
      sn.setStyle({ fillStyle: "#d6f2ea", strokeStyle: "#d6f2ea" });
      vfNotes.push(sn);
      metas.push(n);
    }

    // Draw phrase labels as SVG text above the stave so VexFlow never widens note boxes across barlines.
    if (opts.showChords && song.chords?.length) {
      const ch = song.chords.find((c) => Math.abs(c.beat - b0) < 0.05);
      if (ch) {
        const lblEl = document.createElementNS("http://www.w3.org/2000/svg", "text");
        lblEl.setAttribute("x", String(noteStartX));
        lblEl.setAttribute("y", String(staveY - 12));
        lblEl.setAttribute("fill", "#eab464");
        lblEl.setAttribute("stroke", "none");
        lblEl.setAttribute("font-size", "11");
        lblEl.setAttribute("font-weight", "600");
        lblEl.setAttribute("font-family", "Plus Jakarta Sans, sans-serif");
        lblEl.textContent = ch.label;
        svgEl.appendChild(lblEl);
      }
    }

    if (vfNotes.length) {
      const voice = new Voice({ numBeats: ts.numBeats, beatValue: ts.beatValue }).setStrict(false).addTickables(vfNotes);
      // Generate beams before voice.draw so VexFlow suppresses individual flags on beamed 8th/16th notes.
      let beams: Beam[] = [];
      try {
        beams = Beam.generateBeams(vfNotes);
        beams.forEach((bm) => bm.setStyle({ fillStyle: "#d6f2ea", strokeStyle: "#d6f2ea" }));
      } catch {
        beams = [];
      }
      new Formatter().joinVoices([voice]).format([voice], barInnerW);
      voice.draw(ctx, stave);
      beams.forEach((bm) => bm.setContext(ctx).draw());

      vfNotes.forEach((vn, i) => {
        const meta = metas[i];
        const el = vn.getSVGElement();
        if (el) noteEls.push({ el, hand: "R", ids: [meta.id] });
        const headX = vn.getAbsoluteX() + (typeof vn.getGlyphWidth === "function" ? vn.getGlyphWidth() * 0.5 : 5);
        notePositions.push({
          id: meta.id,
          start: meta.start,
          end: meta.start + meta.dur,
          xCenter: headX,
          barEndX: barRightX
        });
      });
    } else {
      const rest = new StaveNote({ clef: "treble", keys: ["b/4"], duration: "wr" });
      rest.setStyle({ fillStyle: "rgba(189,181,167,0.45)", strokeStyle: "rgba(189,181,167,0.45)" });
      const voice = new Voice({ numBeats: ts.numBeats, beatValue: ts.beatValue }).setStrict(false).addTickables([rest]);
      new Formatter().joinVoices([voice]).format([voice], barInnerW);
      voice.draw(ctx, stave);
    }

    const numEl = document.createElementNS("http://www.w3.org/2000/svg", "text");
    numEl.setAttribute("x", String(x + 6));
    numEl.setAttribute("y", String(staveY - 12));
    numEl.setAttribute("fill", "#857e72");
    numEl.setAttribute("stroke", "none");
    numEl.setAttribute("font-size", "10");
    numEl.setAttribute("font-family", "JetBrains Mono, monospace");
    numEl.textContent = String(b + 1);
    svgEl.appendChild(numEl);

    if (opts.loopOn && b + 1 >= opts.loopA && b + 1 <= opts.loopB) {
      const rect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
      rect.setAttribute("x", String(x));
      rect.setAttribute("y", String(staveY - 4));
      rect.setAttribute("width", String(w));
      rect.setAttribute("height", String(totalH - staveY - 12));
      rect.setAttribute("fill", "rgba(217,155,78,0.06)");
      rect.setAttribute("stroke", "rgba(217,155,78,0.3)");
      rect.setAttribute("stroke-dasharray", "4 3");
      svgEl.insertBefore(rect, svgEl.firstChild);
    }

    x += w;
  }

  return { measures, noteEls, notePositions, svgWidth: totalW, page, totalPages, startBar, endBar };
}

export function renderSheet(
  host: HTMLElement,
  song: SongPayload,
  opts: {
    page: number;
    compact: boolean;
    handFilter: string;
    showChords: boolean;
    showPedal: boolean;
    loopOn: boolean;
    loopA: number;
    loopB: number;
  }
): SheetRenderResult {
  if (song.instrument === "oud") {
    return renderOudSheet(host, song, opts);
  }

  // Remove previous SVGs while preserving the cursor element if present
  host.querySelectorAll("svg").forEach((el) => el.remove());

  const layout = buildBarLayout(song.bars, song.timeSig, song.timeSigMap, song.vfKey, song.keySigMap);
  const paged = song.bars > 8;
  const barsPerPage = paged ? 4 : song.bars;
  const totalPages = Math.max(1, Math.ceil(song.bars / barsPerPage));
  const page = Math.max(0, Math.min(totalPages - 1, opts.page));
  const startBar = page * barsPerPage;
  const endBar = Math.min(song.bars, startBar + barsPerPage);
  const count = endBar - startBar;

  const firstW = paged ? 295 : 205;
  const barW = paged ? 248 : 148;
  const padX = 18;
  const barWidths: number[] = [];
  for (let idx = 0; idx < count; idx++) {
    const barInfo = layout.bars[startBar + idx];
    let w = idx === 0 ? firstW : barW;
    if (idx > 0) {
      if (barInfo.keySigChanged) w += 36;
      if (barInfo.timeSigChanged) w += 28;
    } else if (startBar + idx > 0 && barInfo.timeSigChanged) {
      w += 24;
    }
    barWidths.push(w);
  }
  const totalW = padX * 2 + barWidths.reduce((sum, w) => sum + w, 0);
  const totalH = opts.compact ? 236 : 262;
  const trebleY = 30;
  const bassY = opts.compact ? 120 : 132;

  const renderer = new Renderer(host as HTMLDivElement, Renderer.Backends.SVG);
  renderer.resize(totalW, totalH);
  const ctx = renderer.getContext();
  ctx.setStrokeStyle("rgba(244,239,230,0.42)");
  ctx.setFillStyle("#f4efe6");
  const svgEl = host.querySelector("svg")!;

  const measures: VFMeasureBox[] = [];
  const noteEls: VFNoteRef[] = [];

  let x = padX;
  for (let idx = 0; idx < count; idx++) {
    const b = startBar + idx;
    const barInfo = layout.bars[b];
    const nextBar = b + 1 < layout.bars.length ? layout.bars[b + 1] : null;
    const w = barWidths[idx];
    const treble = new Stave(x, trebleY, w);
    const bass = new Stave(x, bassY, w);
    if (idx === 0) {
      treble.addClef("treble");
      bass.addClef("bass");
      if (barInfo.vfKey) {
        const cancelKey = barInfo.keySigChanged && barInfo.prevVfKey ? barInfo.prevVfKey : undefined;
        treble.addKeySignature(barInfo.vfKey, cancelKey);
        bass.addKeySignature(barInfo.vfKey, cancelKey);
      }
      if (b === 0 || barInfo.timeSigChanged) {
        treble.addTimeSignature(barInfo.timeSig.label);
        bass.addTimeSignature(barInfo.timeSig.label);
      }
    } else {
      if (barInfo.keySigChanged && barInfo.vfKey) {
        treble.addKeySignature(barInfo.vfKey, barInfo.prevVfKey || undefined);
        bass.addKeySignature(barInfo.vfKey, barInfo.prevVfKey || undefined);
      }
      if (barInfo.timeSigChanged) {
        treble.addTimeSignature(barInfo.timeSig.label);
        bass.addTimeSignature(barInfo.timeSig.label);
      }
    }

    const hasNextChange = Boolean(nextBar && (nextBar.keySigChanged || nextBar.timeSigChanged));
    if (b === song.bars - 1) {
      treble.setEndBarType(BarlineType.END);
      bass.setEndBarType(BarlineType.END);
    } else if (hasNextChange) {
      treble.setEndBarType(BarlineType.DOUBLE);
      bass.setEndBarType(BarlineType.DOUBLE);
    }

    const noteStartX = Math.max(treble.getNoteStartX(), bass.getNoteStartX());
    treble.setNoteStartX(noteStartX);
    bass.setNoteStartX(noteStartX);

    treble.setContext(ctx).draw();
    bass.setContext(ctx).draw();

    if (idx === 0) {
      new StaveConnector(treble, bass).setType(StaveConnector.type.BRACE).setContext(ctx).draw();
      new StaveConnector(treble, bass).setType(StaveConnector.type.SINGLE_LEFT).setContext(ctx).draw();
    }
    new StaveConnector(treble, bass)
      .setType(
        b === song.bars - 1
          ? StaveConnector.type.BOLD_DOUBLE_RIGHT
          : hasNextChange
            ? StaveConnector.type.THIN_DOUBLE
            : StaveConnector.type.SINGLE_RIGHT
      )
      .setContext(ctx)
      .draw();

    const barInnerW = Math.max(80, x + w - noteStartX - 12);
    measures.push({ bar: b + 1, x: noteStartX, w: barInnerW });

    const rhPack = buildBarNotes(song, barInfo, "R", "treble", opts.handFilter);
    const lhPack = buildBarNotes(song, barInfo, "L", "bass", opts.handFilter);

    if (opts.showChords) {
      const ch = song.chords.find((c) => Math.abs(c.beat - barInfo.startBeat) < 0.05);
      if (ch && rhPack[0]) {
        const ann = new Annotation(ch.label)
          .setFont("Plus Jakarta Sans", 11.5, "600")
          .setVerticalJustification(Annotation.VerticalJustify.TOP);
        rhPack[0].vfNote.addModifier(ann, 0);
      }
    }

    const vR = new Voice({ numBeats: barInfo.timeSig.numBeats, beatValue: barInfo.timeSig.beatValue }).setStrict(false).addTickables(rhPack.map((p) => p.vfNote));
    const vL = new Voice({ numBeats: barInfo.timeSig.numBeats, beatValue: barInfo.timeSig.beatValue }).setStrict(false).addTickables(lhPack.map((p) => p.vfNote));
    const btR = buildBeamsAndTuplets(rhPack, "#d6f2ea");
    const btL = buildBeamsAndTuplets(lhPack, "#f5d7c6");

    new Formatter().joinVoices([vR]).joinVoices([vL]).format([vR, vL], barInnerW);
    vR.draw(ctx, treble);
    vL.draw(ctx, bass);
    btR.beams.forEach((bm) => bm.setContext(ctx).draw());
    btL.beams.forEach((bm) => bm.setContext(ctx).draw());
    btR.tuplets.forEach((tp) => tp.setContext(ctx).draw());
    btL.tuplets.forEach((tp) => tp.setContext(ctx).draw());

    // Engraved dynamic markings between staves
    if (song.dynamics?.length) {
      const b0 = barInfo.startBeat;
      const b1 = barInfo.endBeat;
      const midY = (trebleY + 86 + bassY) / 2;
      for (const d of song.dynamics.filter((d) => d.beat >= b0 - 0.05 && d.beat < b1 - 0.05)) {
        const dx = noteStartX + ((d.beat - b0) / barInfo.beatsPerBar) * barInnerW;
        const el = document.createElementNS("http://www.w3.org/2000/svg", "text");
        el.setAttribute("x", String(dx));
        el.setAttribute("y", String(midY));
        el.setAttribute("fill", d.mark === "f" || d.mark === "mf" ? "#f3c969" : "#eab464");
        el.setAttribute("stroke", "none");
        el.setAttribute("font-size", "13");
        el.setAttribute("font-style", "italic");
        el.setAttribute("font-weight", "700");
        el.setAttribute("font-family", "Georgia, serif");
        el.textContent = d.mark;
        svgEl.appendChild(el);
      }
    }

    // Measure-accurate sustain pedal markings
    if (opts.showPedal && song.pedals?.length) {
      const b0 = barInfo.startBeat;
      const b1 = barInfo.endBeat;
      const py = bassY + (opts.compact ? 98 : 108);
      for (const p of song.pedals.filter((p) => p.end > b0 && p.start < b1)) {
        const sFrac = Math.max(0, (p.start - b0) / barInfo.beatsPerBar);
        const eFrac = Math.min(1, (p.end - b0) / barInfo.beatsPerBar);
        const px1 = noteStartX + sFrac * barInnerW;
        const px2 = noteStartX + eFrac * barInnerW;
        if (px2 - px1 < 18) continue;
        const g = document.createElementNS("http://www.w3.org/2000/svg", "g");
        g.setAttribute("opacity", "0.9");
        const startsHere = p.start >= b0 - 0.05;
        const endsHere = p.end <= b1 + 0.05;
        if (startsHere) {
          const t = document.createElementNS("http://www.w3.org/2000/svg", "text");
          t.setAttribute("x", String(px1));
          t.setAttribute("y", String(py));
          t.setAttribute("fill", "#d99b4e");
          t.setAttribute("stroke", "none");
          t.setAttribute("font-size", "11");
          t.setAttribute("font-style", "italic");
          t.setAttribute("font-weight", "600");
          t.setAttribute("font-family", "Georgia, serif");
          t.textContent = "Ped.";
          g.appendChild(t);
        }
        const pathEl = document.createElementNS("http://www.w3.org/2000/svg", "path");
        const dPath = `M${startsHere ? px1 + 25 : px1} ${py - 3} L${endsHere ? px2 - 5 : px2} ${py - 3}${endsHere ? ` L${px2} ${py - 10}` : ""}`;
        pathEl.setAttribute("d", dPath);
        pathEl.setAttribute("fill", "none");
        pathEl.setAttribute("stroke", "#d99b4e");
        pathEl.setAttribute("stroke-width", "1.35");
        pathEl.setAttribute("stroke-linecap", "round");
        g.appendChild(pathEl);
        svgEl.appendChild(g);
      }
    }

    for (const p of [...rhPack, ...lhPack]) {
      const el = p.vfNote.getSVGElement();
      if (p.meta && el) noteEls.push({ el, hand: p.meta.hand, ids: p.meta.ids });
    }

    const numEl = document.createElementNS("http://www.w3.org/2000/svg", "text");
    numEl.setAttribute("x", String(x + 6));
    numEl.setAttribute("y", "18");
    numEl.setAttribute("fill", "#857e72");
    numEl.setAttribute("stroke", "none");
    numEl.setAttribute("font-size", "10");
    numEl.setAttribute("font-family", "JetBrains Mono, monospace");
    numEl.textContent = String(b + 1);
    svgEl.appendChild(numEl);

    if (opts.loopOn && b + 1 >= opts.loopA && b + 1 <= opts.loopB) {
      const rect = document.createElementNS("http://www.w3.org/2000/svg", "rect");
      rect.setAttribute("x", String(x));
      rect.setAttribute("y", "22");
      rect.setAttribute("width", String(w));
      rect.setAttribute("height", String(totalH - 32));
      rect.setAttribute("fill", "rgba(217,155,78,0.06)");
      rect.setAttribute("stroke", "rgba(217,155,78,0.28)");
      rect.setAttribute("stroke-dasharray", "4 3");
      svgEl.insertBefore(rect, svgEl.firstChild);
    }

    x += w;
  }

  // Tint chord symbols warm brass
  svgEl.querySelectorAll("text").forEach((t) => {
    if (song.chords.some((c) => c.label === t.textContent?.trim())) t.setAttribute("fill", "#eab464");
  });

  return { measures, noteEls, notePositions: [], svgWidth: totalW, page, totalPages, startBar, endBar };
}
