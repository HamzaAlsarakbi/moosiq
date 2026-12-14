<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";

  const pianoMods = [
    ["1. Treble & Bass Clefs", "Identify staff landmarks (Middle C, Treble G, Bass F) on your real piano until recall drops under 1 second."],
    ["2. Chords & Intervals", "Read thirds, fifths, octaves, and pop voicings by visual shape instead of counting lines."],
    ["3. Sustain Pedalling", "Master syncopated legato pedalling: lift cleanly on the new chord beat and re-depress without blurring harmony."],
    ["4. Live Sight-Reading Drills", "4-bar generated phrases that wait on wrong notes and nudge tempo up once accuracy stays above 95%."]
  ];

  const oudMods = [
    ["1. Oud Tuning & Open Strings", "Real-time tuner and open-string recognition for standard Arabic tuning (C-F-A-D-G-C or F-A-D-G-C-F)."],
    ["2. Risha Technique & Rhythm", "Downstroke and upstroke drills over Maqsum, Baladi, and Samai rhythmic cycles with live mic onset tracking."],
    ["3. Arabic Maqamat & Quarter-Tones", "Interactive ear and pitch training for Rast, Bayati, Hijaz, and Nahawand including half-flat intonation."],
    ["4. Taqsim & Classic Pieces", "Guided phrases and slow-down loops for traditional melodies with staff and fingerboard position overlay."]
  ];
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Courses</h1>
      <InfoTip text="Structured interactive courses planned next, sharing the same live microphone pitch engine across both Piano and Oud." />
    </div>
    <a class="btn go" href="#/play/moonlight-sonata-1?view=split">Try Split View now</a>
  </div>

  <div style="margin-top:24px;display:flex;align-items:center;gap:10px">
    <h2>Piano &amp; sheet music</h2>
    <span class="tag rh">Phase 2</span>
  </div>
  <div class="course-grid">
    {#each pianoMods as [title, desc] (title)}
      <div class="lesson piano-track">
        <h2 style="font-size:14.5px">{title}</h2>
        <p class="muted" style="margin:0;font-size:13px">{desc}</p>
      </div>
    {/each}
  </div>

  <div style="margin-top:28px;display:flex;align-items:center;gap:10px">
    <h2>Oud &amp; maqam foundations</h2>
    <span class="tag lh">Phase 3</span>
  </div>
  <div class="course-grid">
    {#each oudMods as [title, desc] (title)}
      <div class="lesson oud-track">
        <h2 style="font-size:14.5px">{title}</h2>
        <p class="muted" style="margin:0;font-size:13px">{desc}</p>
      </div>
    {/each}
  </div>
</div>
