<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";

  const oudLessons = [
    {
      title: "1. Maqam Bayati & Quarter-Tone E𝄳",
      desc: "Locate half-flat E𝄳 on the D3 course, train ear and mic intonation within 12 cents, and lock into Bayati on D.",
      slug: "maqam-bayati-drill",
      badge: "Maqam Drill"
    },
    {
      title: "2. Maqam Rast & Sikah Intonation",
      desc: "Balance both E𝄳 and B𝄳 across courses 2 and 3 with live cents feedback and ascending/descending alterations.",
      slug: "maqam-rast-drill",
      badge: "Maqam Drill"
    },
    {
      title: "3. Maqam Sikah (E𝄳) Position Study",
      desc: "Anchor the resting tone directly on quarter-tone E𝄳 and connect lower Jins Sikah to upper Rast on G.",
      slug: "maqam-sikah-drill",
      badge: "Quarter-Tone Study"
    },
    {
      title: "4. Maqam Hijaz & Iraqi Phrasing",
      desc: "Master the augmented second (E♭ to F♯) and sustained Risha tremolo phrasing in Fog El Nakhel.",
      slug: "fog-el-nakhel",
      badge: "Hijaz Repertoire"
    },
    {
      title: "5. Levantine Folk: Al Rozana & Bint El Shalabiya",
      desc: "Move smoothly between Bayati and Nahawand melodies with clear down-up Risha picking and bar loops.",
      slug: "bint-el-shalabiya",
      badge: "Levantine Repertoire"
    },
    {
      title: "6. Sama'i Thaqil (10/8) Muwashshah",
      desc: "Practice Lamma Bada Yatathanna in 10/8 (3+2+2+3) with synced 8vb Arabic treble notation and bar loops.",
      slug: "lamma-bada-yatathanna",
      badge: "10/8 Repertoire"
    }
  ];

  const pianoMods = [
    ["1. Treble & Bass Clefs", "Identify staff landmarks (Middle C, Treble G, Bass F) on your real piano until recall drops under 1 second."],
    ["2. Chords & Intervals", "Read thirds, fifths, octaves, and pop voicings by visual shape instead of counting lines."],
    ["3. Sustain Pedalling", "Master syncopated legato pedalling: lift cleanly on the new chord beat and re-depress without blurring harmony."],
    ["4. Live Sight-Reading Drills", "4-bar generated phrases that wait on wrong notes and nudge tempo up once accuracy stays above 95%."]
  ];
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Courses</h1>
      <InfoTip text="Structured practice tracks sharing the live microphone pitch engine across both Arabic Oud and Piano." />
    </div>
    <a class="btn go" href="#/play/al-rozana?view=split">Open Oud Studio</a>
  </div>

  <div style="margin-top:24px;display:flex;align-items:center;gap:10px">
    <h2>Oud &amp; maqam foundations</h2>
    <span class="tag go">Live</span>
  </div>
  <div class="course-grid">
    {#each oudLessons as c (c.slug)}
      <a class="lesson oud-track clickable" href={`#/play/${c.slug}?view=split`}>
        <h2 style="font-size:14.5px">{c.title}</h2>
        <p class="muted" style="margin:0;font-size:13px">{c.desc}</p>
        <div class="lesson-foot">
          <span>{c.badge}</span>
          <span>Launch in Studio →</span>
        </div>
      </a>
    {/each}
  </div>

  <div style="margin-top:28px;display:flex;align-items:center;gap:10px">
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
</div>
