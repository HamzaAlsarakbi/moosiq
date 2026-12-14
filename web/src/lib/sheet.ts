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

export interface SheetRenderResult {
  measures: VFMeasureBox[];
  noteEls: VFNoteRef[];
  page: number;
  totalPages: number;
  startBar: number;
  endBar: number;
}

const KEY_SHARPS: Record<string, Set<string>> = {
  "C#m": new Set(["f", "c", "g", "d"]),
  Am: new Set(),
  C: new Set()
};

function parseSpellingToVex(sp: string, midi: number, vfKey: string, barAcc: Map<string, string>) {
  let letter: string;
  let acc: string;
  let oct: string;
  const m = sp ? /^([A-Ga-g])(#{1,2}|b{1,2})?(\d)$/.exec(sp) : null;
  if (m) {
    letter = m[1].toLowerCase();
    acc = m[2] || "";
    oct = m[3];
  } else {
    const names = ["c", "c#", "d", "d#", "e", "f", "f#", "g", "g#", "a", "a#", "b"];
    const nm = names[midi % 12];
    letter = nm[0];
    acc = nm.length > 1 ? nm.slice(1) : "";
    oct = String(Math.floor(midi / 12) - 1);
  }
  const keySet = KEY_SHARPS[vfKey] || new Set<string>();
  const defaultAcc = keySet.has(letter) ? "#" : "";
  const slot = letter + oct;
  const curAcc = barAcc.has(slot) ? barAcc.get(slot)! : defaultAcc;
  let drawAcc: string | null = null;
  if (acc !== curAcc) {
    drawAcc = acc === "" ? "n" : acc;
    barAcc.set(slot, acc);
  }
  return { key: `${letter}${acc}/${oct}`, drawAcc };
}

function durToVex(beats: number) {
  if (beats >= 3.85) return { d: "w", dots: 0, triplet: false };
  if (beats >= 2.85) return { d: "hd", dots: 1, triplet: false };
  if (beats >= 1.85) return { d: "h", dots: 0, triplet: false };
  if (beats >= 1.38) return { d: "qd", dots: 1, triplet: false };
  if (beats >= 0.88) return { d: "q", dots: 0, triplet: false };
  if (beats >= 0.65) return { d: "8d", dots: 1, triplet: false };
  if (beats >= 0.42) return { d: "8", dots: 0, triplet: false };
  if (beats >= 0.28) return { d: "8", dots: 0, triplet: true };
  return { d: "16", dots: 0, triplet: false };
}

interface BuiltNote {
  vfNote: StaveNote;
  triplet: boolean;
  meta: { hand: "R" | "L"; ids: number[] } | null;
}

function buildBarNotes(song: SongPayload, barIdx: number, hand: "R" | "L", clef: "treble" | "bass", handFilter: string): BuiltNote[] {
  const b0 = barIdx * 4;
  const b1 = b0 + 4;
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
    return [{ vfNote: new StaveNote({ clef, keys: [clef === "treble" ? "b/4" : "d/3"], duration: "wr" }), triplet: false, meta: null }];
  }

  const barAcc = new Map<string, string>();
  const active = handFilter === "both" || handFilter === hand;
  const baseCol = active ? (hand === "R" ? "#d6f2ea" : "#f5d7c6") : "rgba(189,181,167,0.26)";
  const out: BuiltNote[] = [];

  onsets.forEach((onset, idx) => {
    const list = groups.get(onset)!.sort((a, b) => a.midi - b.midi);
    const nextOnset = idx + 1 < onsets.length ? onsets[idx + 1] : b1;
    const step = nextOnset - onset;
    const minDur = Math.min(...list.map((x) => x.dur));
    const slotBeats = step < 0.27 ? step : Math.min(step, Math.max(minDur, step));
    const { d, dots, triplet } = durToVex(slotBeats);

    const seen = new Set<string>();
    const uniqKeys: { key: string; drawAcc: string | null }[] = [];
    for (const x of list) {
      const v = parseSpellingToVex(x.sp, x.midi, song.vfKey || "", barAcc);
      if (!seen.has(v.key)) {
        seen.add(v.key);
        uniqKeys.push(v);
      }
    }
    const sn = new StaveNote({ clef, keys: uniqKeys.map((v) => v.key), duration: d, auto_stem: true });
    uniqKeys.forEach((v, ki) => {
      if (v.drawAcc) sn.addModifier(new Accidental(v.drawAcc), ki);
    });
    if (dots > 0) Dot.buildAndAttach([sn], { all: true });
    sn.setStyle({ fillStyle: baseCol, strokeStyle: baseCol });
    out.push({ vfNote: sn, triplet, meta: { hand, ids: list.map((x) => x.id) } });
  });
  return out;
}

function buildBeamsAndTuplets(pack: BuiltNote[], beamColor: string) {
  const beams: Beam[] = [];
  const tuplets: Tuplet[] = [];
  const regular: StaveNote[] = [];
  let i = 0;
  while (i < pack.length) {
    if (pack[i].triplet && i + 2 < pack.length && pack[i + 1].triplet && pack[i + 2].triplet) {
      const grp = [pack[i].vfNote, pack[i + 1].vfNote, pack[i + 2].vfNote];
      try {
        const bm = new Beam(grp);
        bm.setStyle({ fillStyle: beamColor, strokeStyle: beamColor });
        beams.push(bm);
        tuplets.push(new Tuplet(grp, { num_notes: 3, notes_occupied: 2 }));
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
  // Remove previous SVGs while preserving the cursor element if present
  host.querySelectorAll("svg").forEach((el) => el.remove());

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
  const totalW = padX * 2 + firstW + Math.max(0, count - 1) * barW;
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
    const w = idx === 0 ? firstW : barW;
    const treble = new Stave(x, trebleY, w);
    const bass = new Stave(x, bassY, w);
    if (idx === 0) {
      treble.addClef("treble");
      bass.addClef("bass");
      if (song.vfKey) {
        treble.addKeySignature(song.vfKey);
        bass.addKeySignature(song.vfKey);
      }
      if (b === 0) {
        treble.addTimeSignature("4/4");
        bass.addTimeSignature("4/4");
      }
    }
    if (b === song.bars - 1) {
      treble.setEndBarType(BarlineType.END);
      bass.setEndBarType(BarlineType.END);
    }
    treble.setContext(ctx).draw();
    bass.setContext(ctx).draw();

    if (idx === 0) {
      new StaveConnector(treble, bass).setType(StaveConnector.type.BRACE).setContext(ctx).draw();
      new StaveConnector(treble, bass).setType(StaveConnector.type.SINGLE_LEFT).setContext(ctx).draw();
    }
    new StaveConnector(treble, bass)
      .setType(b === song.bars - 1 ? StaveConnector.type.BOLD_DOUBLE_RIGHT : StaveConnector.type.SINGLE_RIGHT)
      .setContext(ctx)
      .draw();

    const noteStartX = treble.getNoteStartX();
    const barInnerW = Math.max(80, x + w - noteStartX - 12);
    measures.push({ bar: b + 1, x: noteStartX, w: barInnerW });

    const rhPack = buildBarNotes(song, b, "R", "treble", opts.handFilter);
    const lhPack = buildBarNotes(song, b, "L", "bass", opts.handFilter);

    if (opts.showChords) {
      const ch = song.chords.find((c) => c.beat === b * 4);
      if (ch && rhPack[0]) {
        const ann = new Annotation(ch.label)
          .setFont("Plus Jakarta Sans", 11.5, "600")
          .setVerticalJustification(Annotation.VerticalJustify.TOP);
        rhPack[0].vfNote.addModifier(ann, 0);
      }
    }

    const vR = new Voice({ num_beats: 4, beat_value: 4 }).setStrict(false).addTickables(rhPack.map((p) => p.vfNote));
    const vL = new Voice({ num_beats: 4, beat_value: 4 }).setStrict(false).addTickables(lhPack.map((p) => p.vfNote));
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
      const b0 = b * 4;
      const b1 = b0 + 4;
      const midY = (trebleY + 86 + bassY) / 2;
      for (const d of song.dynamics.filter((d) => d.beat >= b0 - 0.05 && d.beat < b1 - 0.05)) {
        const dx = noteStartX + ((d.beat - b0) / 4) * barInnerW;
        const el = document.createElementNS("http://www.w3.org/2000/svg", "text");
        el.setAttribute("x", String(dx));
        el.setAttribute("y", String(midY));
        el.setAttribute("fill", d.mark === "f" || d.mark === "mf" ? "#f3c969" : "#eab464");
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
      const b0 = b * 4;
      const b1 = b0 + 4;
      const py = bassY + (opts.compact ? 98 : 108);
      for (const p of song.pedals.filter((p) => p.end > b0 && p.start < b1)) {
        const sFrac = Math.max(0, (p.start - b0) / 4);
        const eFrac = Math.min(1, (p.end - b0) / 4);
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

  return { measures, noteEls, page, totalPages, startBar, endBar };
}
