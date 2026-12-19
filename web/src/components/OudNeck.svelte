<script lang="ts">
  import {
    MAQAM_SCALES,
    OUD_COURSES,
    formatQuarterNote,
    resolveOudPosition,
    type OudPosition
  } from "../lib/oud";
  import type { NoteEvent } from "../lib/types";

  let {
    maqam = "",
    showScaleGuide = true,
    showNotes = true,
    waitNote = null,
    listenNote = null,
    nextNote = null,
    pluckedPos = null,
    onPluckStart,
    onPluckEnd
  }: {
    maqam?: string;
    showScaleGuide?: boolean;
    showNotes?: boolean;
    waitNote?: NoteEvent | null;
    listenNote?: NoteEvent | null;
    nextNote?: NoteEvent | null;
    pluckedPos?: (OudPosition & { ts: number }) | null;
    onPluckStart: (midi: number, courseIndex: number, semitones: number) => void;
    onPluckEnd?: () => void;
  } = $props();

  const G = {
    width: 980,
    height: 292,
    nutX: 88,
    boardX: 102,
    boardW: 854,
    topY: 42,
    rowH: 38,
    maxSemi: 12
  };

  const boardTop = G.topY - 22;
  const boardBottom = G.topY + (OUD_COURSES.length - 1) * G.rowH + 28;
  const boardH = boardBottom - boardTop;
  const fretGuides = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12];
  const majorGuides = new Set([2, 3, 5, 7, 10, 12]);

  function semiToX(semi: number): number {
    if (semi <= 0) return G.nutX - 42;
    const norm = semi / G.maxSemi;
    const acoustic = (1 - Math.pow(2, -semi / 12)) / (1 - Math.pow(2, -1));
    return G.boardX + (norm * 0.55 + acoustic * 0.45) * (G.boardW - 22);
  }

  function xToSemi(svgX: number, maxSemi: number, maqamPcs: number[]): number {
    if (svgX < G.boardX - 6) return 0;
    let bestSemi = 0.5;
    let bestDist = Infinity;
    for (let s = 0.5; s <= maxSemi; s += 0.5) {
      const d = Math.abs(semiToX(s) - svgX);
      if (d < bestDist) {
        bestDist = d;
        bestSemi = s;
      }
    }
    return bestSemi;
  }

  const maqamDef = $derived(MAQAM_SCALES[maqam] || null);
  const waitPos = $derived(waitNote ? resolveOudPosition(waitNote.midi, waitNote.course) : null);
  const listenPos = $derived(listenNote ? resolveOudPosition(listenNote.midi, listenNote.course) : null);
  const nextPos = $derived(nextNote ? resolveOudPosition(nextNote.midi, nextNote.course) : null);

  const quarterTicks = $derived.by(() => {
    if (!maqamDef || !maqamDef.quarterPcs.length) return [];
    const ticks: { x: number; y: number }[] = [];
    for (const c of OUD_COURSES) {
      const y = G.topY + c.index * G.rowH;
      for (let s = 0.5; s <= c.maxSemi; s += 1) {
        const pc = ((c.midi + s) % 12 + 12) % 12;
        if (maqamDef.quarterPcs.includes(pc)) {
          ticks.push({ x: semiToX(s), y });
        }
      }
    }
    return ticks;
  });

  const scaleDots = $derived.by(() => {
    if (!showScaleGuide || !maqamDef) return [];
    const dots: { x: number; y: number; isTonic: boolean; isQuarter: boolean; label: string }[] = [];
    for (const c of OUD_COURSES) {
      const y = G.topY + c.index * G.rowH;
      for (let s = 0.5; s <= c.maxSemi; s += 0.5) {
        const pc = ((c.midi + s) % 12 + 12) % 12;
        if (!maqamDef.pcs.includes(pc)) continue;
        const isTonic = pc === maqamDef.tonicPc;
        const isQuarter = maqamDef.quarterPcs.includes(pc);
        dots.push({
          x: semiToX(s),
          y,
          isTonic,
          isQuarter,
          label: maqamDef.labels[pc] || ""
        });
      }
    }
    return dots;
  });

  let svgEl: SVGSVGElement | null = $state(null);

  function handlePointerDown(e: PointerEvent) {
    if (!svgEl) return;
    e.preventDefault();
    const rect = svgEl.getBoundingClientRect();
    const sx = ((e.clientX - rect.left) / rect.width) * G.width;
    const sy = ((e.clientY - rect.top) / rect.height) * G.height;
    const rawCourse = Math.round((sy - G.topY) / G.rowH);
    const courseIdx = Math.max(0, Math.min(OUD_COURSES.length - 1, rawCourse));
    const course = OUD_COURSES[courseIdx];
    const semi = Math.min(course.maxSemi, xToSemi(sx, course.maxSemi, maqamDef?.pcs || []));
    onPluckStart(course.midi + semi, courseIdx, semi);
  }

  function handlePointerRelease() {
    onPluckEnd?.();
  }
</script>

<div class="oud-neck-shell">
  <div class="oud-neck-bar">
    <div class="oud-neck-meta">
      <span>Interactive Fretless Fingerboard</span>
      <span class="muted">·</span>
      <span style="color:var(--accent-hi)">Tap for crisp pluck · Hold to sustain / roll Risha tremolo</span>
    </div>
    <div class="oud-neck-meta">
      {#if maqam}
        <span>{maqam}</span>
        <span>·</span>
      {/if}
      <span>{showScaleGuide && maqamDef ? "Maqam scale overlay on" : "Scale overlay hidden"}</span>
    </div>
  </div>

  <div class="oud-neck-scroll">
    <svg
      bind:this={svgEl}
      class="oud-neck-svg"
      viewBox={`0 0 ${G.width} ${G.height}`}
      role="application"
      aria-label="Interactive fretless Arabic oud fingerboard"
      onpointerdown={handlePointerDown}
      onpointerup={handlePointerRelease}
      onpointercancel={handlePointerRelease}
      onpointerleave={handlePointerRelease}
    >
      <defs>
        <linearGradient id="oud-ebony" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#171513" />
          <stop offset="50%" stop-color="#100f0e" />
          <stop offset="100%" stop-color="#151311" />
        </linearGradient>
        <linearGradient id="oud-bone-nut" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0%" stop-color="#d5cab7" />
          <stop offset="55%" stop-color="#f2eadb" />
          <stop offset="100%" stop-color="#bfb39d" />
        </linearGradient>
        <linearGradient id="oud-rosette" x1="0" y1="0" x2="1" y2="0">
          <stop offset="0%" stop-color="rgba(217,155,78,0)" />
          <stop offset="100%" stop-color="rgba(217,155,78,0.12)" />
        </linearGradient>
        <filter id="oud-glow-gold" x="-40%" y="-40%" width="180%" height="180%">
          <feDropShadow dx="0" dy="0" stdDeviation="4" flood-color="#f3c969" flood-opacity="0.55" />
        </filter>
        <filter id="oud-glow-go" x="-40%" y="-40%" width="180%" height="180%">
          <feDropShadow dx="0" dy="0" stdDeviation="4" flood-color="#6ee7b7" flood-opacity="0.55" />
        </filter>
      </defs>

      <!-- Fretless ebony fingerboard -->
      <rect
        x={G.boardX}
        y={boardTop}
        width={G.boardW}
        height={boardH}
        rx="8"
        fill="url(#oud-ebony)"
        stroke="rgba(236,224,200,0.12)"
        stroke-width="1"
      />
      <rect
        x={G.boardX + G.boardW - 140}
        y={boardTop + 1}
        width="139"
        height={boardH - 2}
        rx="7"
        fill="url(#oud-rosette)"
      />

      <!-- Position numbers and hairline guides -->
      <text x={G.nutX - 42} y="14" text-anchor="middle" fill="#857e72" font-size="10" font-family="JetBrains Mono, monospace">OPEN</text>
      {#each fretGuides as s (s)}
        {@const x = semiToX(s)}
        {@const major = majorGuides.has(s)}
        <line
          x1={x}
          y1={boardTop + 2}
          x2={x}
          y2={boardBottom - 2}
          stroke={major ? "rgba(236,224,200,0.11)" : "rgba(236,224,200,0.05)"}
          stroke-width="1"
          stroke-dasharray={major ? undefined : "2 4"}
        />
        <text
          x={x}
          y="14"
          text-anchor="middle"
          fill={major ? "#bdb5a7" : "#59544b"}
          font-size="10"
          font-weight={major ? "600" : "400"}
          font-family="JetBrains Mono, monospace"
        >
          {s}
        </text>
      {/each}

      <!-- Brass quarter-tone microtonal tick marks -->
      {#each quarterTicks as tk, idx (idx)}
        <line
          x1={tk.x}
          y1={tk.y - 11}
          x2={tk.x}
          y2={tk.y + 11}
          stroke="rgba(217,155,78,0.52)"
          stroke-width="1.35"
          stroke-linecap="round"
        />
        <circle cx={tk.x} cy={tk.y - 13.5} r="1.4" fill="rgba(234,180,100,0.7)" />
      {/each}

      <!-- Bone nut -->
      <rect
        x={G.nutX}
        y={boardTop - 2}
        width="9"
        height={boardH + 4}
        rx="3"
        fill="url(#oud-bone-nut)"
        stroke="rgba(12,13,12,0.5)"
        stroke-width="1"
      />

      <!-- 6 Courses: open string buttons + double/single strings -->
      {#each OUD_COURSES as c (c.index)}
        {@const y = G.topY + c.index * G.rowH}
        {@const isWaitCourse = waitPos?.courseIndex === c.index}
        {@const isHitCourse = pluckedPos?.courseIndex === c.index}
        {@const isListenCourse = listenPos?.courseIndex === c.index}
        {@const openHit = isHitCourse && pluckedPos?.semitones === 0}
        {@const openListen = isListenCourse && listenPos?.semitones === 0}
        {@const openWait = isWaitCourse && waitPos?.semitones === 0}
        {@const openActive = openHit || openListen || openWait}
        {@const openFill = openHit
          ? "rgba(110,231,183,0.22)"
          : openListen
            ? "rgba(63,185,152,0.25)"
            : openWait
              ? "rgba(243,201,105,0.22)"
              : "#161716"}
        {@const openStroke = openActive ? "rgba(243,201,105,0.75)" : "rgba(236,224,200,0.18)"}
        {@const strStroke = isHitCourse
          ? "rgba(110,231,183,0.9)"
          : isListenCourse
            ? "rgba(63,185,152,0.85)"
            : isWaitCourse
              ? "rgba(243,201,105,0.68)"
              : c.doubled
                ? "rgba(244,239,230,0.48)"
                : "rgba(217,155,78,0.72)"}
        {@const gauge = 1.05 + c.index * 0.22}

        <g class="neck-open-btn">
          <rect x="14" y={y - 15} width="66" height="30" rx="7" fill={openFill} stroke={openStroke} stroke-width="1.2" />
          <text x="27" y={y + 4} fill="#857e72" font-size="10" font-family="JetBrains Mono, monospace">{c.num}</text>
          <text
            x="53"
            y={y + 4.5}
            text-anchor="middle"
            fill={openActive ? "#f4efe6" : "#d8d1c4"}
            font-size="12.5"
            font-weight="600"
            font-family="JetBrains Mono, monospace"
          >
            {c.name}
          </text>
        </g>

        {#if c.doubled}
          <line x1={G.nutX + 9} y1={y - 2.3} x2={G.boardX + G.boardW} y2={y - 2.3} stroke={strStroke} stroke-width={gauge.toFixed(2)} />
          <line x1={G.nutX + 9} y1={y + 2.3} x2={G.boardX + G.boardW} y2={y + 2.3} stroke={strStroke} stroke-width={gauge.toFixed(2)} opacity="0.82" />
        {:else}
          <line x1={G.nutX + 9} y1={y} x2={G.boardX + G.boardW} y2={y} stroke={strStroke} stroke-width="2.7" />
          <line x1={G.nutX + 9} y1={y} x2={G.boardX + G.boardW} y2={y} stroke="rgba(244,239,230,0.22)" stroke-width="1" stroke-dasharray="2 3" />
        {/if}
      {/each}

      <!-- Optional Maqam scale guide overlay -->
      {#each scaleDots as dot, idx (idx)}
        <circle
          cx={dot.x}
          cy={dot.y}
          r={dot.isTonic || dot.isQuarter ? 6.5 : 4.5}
          fill={dot.isQuarter ? "rgba(217,155,78,0.28)" : dot.isTonic ? "rgba(63,185,152,0.25)" : "rgba(244,239,230,0.11)"}
          stroke={dot.isQuarter ? "rgba(234,180,100,0.65)" : dot.isTonic ? "rgba(63,185,152,0.65)" : "rgba(236,224,200,0.24)"}
          stroke-width="1.1"
        />
        {#if showNotes && (dot.isQuarter || dot.isTonic)}
          <text
            x={dot.x}
            y={dot.y + 17}
            text-anchor="middle"
            fill={dot.isQuarter ? "#eab464" : "#857e72"}
            font-size="9"
            font-family="JetBrains Mono, monospace"
          >
            {dot.label}
          </text>
        {/if}
      {/each}

      <!-- Next upcoming note preview (dashed ring) -->
      {#if nextPos && nextNote}
        {@const nx = semiToX(nextPos.semitones)}
        {@const ny = G.topY + nextPos.courseIndex * G.rowH}
        <circle cx={nx} cy={ny} r="14" fill="rgba(244,239,230,0.04)" stroke="rgba(244,239,230,0.48)" stroke-width="1.5" stroke-dasharray="3.5 3" />
        {#if showNotes}
          <text x={nx} y={ny + 3.5} text-anchor="middle" fill="rgba(244,239,230,0.68)" font-size="9.5" font-weight="600" font-family="JetBrains Mono, monospace">
            {formatQuarterNote(nextNote.midi, nextNote.sp)}
          </text>
        {/if}
      {/if}

      <!-- Listen-mode active note (teal) -->
      {#if listenPos && listenNote}
        {@const lx = semiToX(listenPos.semitones)}
        {@const ly = G.topY + listenPos.courseIndex * G.rowH}
        <circle cx={lx} cy={ly} r="15" fill="#3fb998" stroke="#c8f7ea" stroke-width="1.5" filter="url(#oud-glow-go)" />
        <text x={lx} y={ly + 4} text-anchor="middle" fill="#071712" font-size="10.5" font-weight="700" font-family="JetBrains Mono, monospace">
          {formatQuarterNote(listenNote.midi, listenNote.sp)}
        </text>
      {/if}

      <!-- Target / waiting note (pulsing warm gold) -->
      {#if waitPos && waitNote}
        {@const wx = semiToX(waitPos.semitones)}
        {@const wy = G.topY + waitPos.courseIndex * G.rowH}
        <circle class="neck-wait-halo" cx={wx} cy={wy} r="21" fill="none" stroke="rgba(243,201,105,0.65)" stroke-width="2" />
        <circle cx={wx} cy={wy} r="15.5" fill="#f3c969" stroke="#fff4d2" stroke-width="1.6" filter="url(#oud-glow-gold)" />
        <text x={wx} y={wy + 4} text-anchor="middle" fill="#1a1206" font-size="10.5" font-weight="700" font-family="JetBrains Mono, monospace">
          {formatQuarterNote(waitNote.midi, waitNote.sp)}
        </text>
      {/if}

      <!-- Plucked / hit note (emerald) -->
      {#if pluckedPos}
        {@const px = semiToX(pluckedPos.semitones)}
        {@const py = G.topY + pluckedPos.courseIndex * G.rowH}
        <circle cx={px} cy={py} r="15" fill="#6ee7b7" stroke="#eafff6" stroke-width="1.5" filter="url(#oud-glow-go)" />
        <text x={px} y={py + 4} text-anchor="middle" fill="#071a13" font-size="10.5" font-weight="700" font-family="JetBrains Mono, monospace">
          {formatQuarterNote(pluckedPos.midi)}
        </text>
      {/if}

      <text x={G.boardX + 4} y={G.height - 6} fill="#59544b" font-size="10" font-family="JetBrains Mono, monospace">
        Tap to pluck · Press and hold any string to sustain / roll Risha tremolo · Release to damp
      </text>
    </svg>
  </div>
</div>
