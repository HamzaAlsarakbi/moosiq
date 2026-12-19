<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";
  import { PIANO_COURSES } from "../lib/courses";
  import type { SongSummary } from "../lib/types";

  let { songs = [] }: { songs?: SongSummary[] } = $props();

  let trackFilter = $state<"all" | "piano" | "oud">("all");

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

  const songBySlug = $derived(new Map(songs.map((s) => [s.slug, s])));

  const allPianoLessons = PIANO_COURSES.flatMap((c) => c.lessons);
  const totalPianoLessons = allPianoLessons.length;

  const masteredPianoCount = $derived(
    allPianoLessons.filter((l) => (songBySlug.get(l.slug)?.bestAcc ?? 0) >= 80).length
  );

  const pianoPct = $derived(
    totalPianoLessons ? Math.round((masteredPianoCount / totalPianoLessons) * 100) : 0
  );

  const nextLesson = $derived(
    allPianoLessons.find((l) => (songBySlug.get(l.slug)?.bestAcc ?? 0) < 80) ?? allPianoLessons[0]
  );

  const showPiano = $derived(trackFilter === "all" || trackFilter === "piano");
  const showOud = $derived(trackFilter === "all" || trackFilter === "oud");
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Courses</h1>
      <InfoTip text="Structured progressive piano courses and Arabic oud maqam tracks sharing the live microphone pitch engine." />
    </div>
    <div class="courses-controls">
      <div class="seg" role="tablist" aria-label="Course track filter">
        <button type="button" role="tab" aria-selected={trackFilter === "all"} class:on={trackFilter === "all"} onclick={() => (trackFilter = "all")}>
          All
        </button>
        <button type="button" role="tab" aria-selected={trackFilter === "piano"} class:on={trackFilter === "piano"} onclick={() => (trackFilter = "piano")}>
          Piano <span class="mono" style="opacity:.7">{totalPianoLessons}</span>
        </button>
        <button type="button" role="tab" aria-selected={trackFilter === "oud"} class:on={trackFilter === "oud"} onclick={() => (trackFilter = "oud")}>
          Oud <span class="mono" style="opacity:.7">{oudLessons.length}</span>
        </button>
      </div>
      {#if trackFilter === "oud"}
        <a class="btn go" href="#/play/maqam-bayati-drill?view=split&from=courses">Open Oud Studio →</a>
      {:else}
        <a class="btn go" href={`#/play/${nextLesson.slug}?view=${nextLesson.recommendedView}&from=courses`}>
          {masteredPianoCount > 0 ? "Continue" : "Start"}: {nextLesson.title.split(" ").slice(0, 3).join(" ")} →
        </a>
      {/if}
    </div>
  </div>

  {#if showPiano}
    <div class="curriculum-summary">
      <div class="curriculum-summary-left">
        <span class="tag go">Piano Curriculum · Live</span>
        <span class="curriculum-kpi num">{masteredPianoCount} / {totalPianoLessons} lessons mastered</span>
        <span class="curriculum-sub">Mastery counts at 80%+ accuracy · Compact touch keyboard range (G2–C6) for iPad and desktop</span>
      </div>
      <div class="course-progress" class:complete={masteredPianoCount === totalPianoLessons}>
        <span class="num">{pianoPct}%</span>
        <span class="mini-bar" style="width:74px"><i style={`width:${pianoPct}%`}></i></span>
      </div>
    </div>

    <div class="course-stack">
      {#each PIANO_COURSES as course (course.id)}
        {@const mastered = course.lessons.filter((l) => (songBySlug.get(l.slug)?.bestAcc ?? 0) >= 80).length}
        {@const pct = Math.round((mastered / course.lessons.length) * 100)}
        <section class="course-block">
          <div class="course-head">
            <div class="course-head-main">
              <span class="course-num">Course {course.num}</span>
              <h2>{course.title}</h2>
              <span class="tag rh">{course.level}</span>
            </div>
            <div class="course-progress" class:complete={mastered === course.lessons.length}>
              <span class="num">{mastered}/{course.lessons.length} mastered</span>
              <span class="mini-bar"><i style={`width:${pct}%`}></i></span>
            </div>
          </div>
          <p class="course-desc">{course.desc}</p>
          <div class="course-grid">
            {#each course.lessons as lesson, idx (lesson.slug)}
              {@const summary = songBySlug.get(lesson.slug)}
              {@const acc = summary?.bestAcc ?? 0}
              <a
                class="lesson piano-track clickable"
                href={`#/play/${lesson.slug}?view=${lesson.recommendedView}&from=courses`}
              >
                <div class="lesson-body">
                  <div class="lesson-card-top">
                    <h3 class="lesson-card-title">{idx + 1}. {lesson.title}</h3>
                    {#if acc >= 80}
                      <span class="lesson-acc-pill mastered">{acc}% · Mastered</span>
                    {:else if acc > 0}
                      <span class="lesson-acc-pill started">{acc}% best</span>
                    {/if}
                  </div>
                  <p class="lesson-desc">{lesson.desc}</p>
                  <div class="lesson-meta">
                    <span>{summary?.keySig || lesson.keySig}</span>
                    <span class="lesson-meta-sep">·</span>
                    <span>{lesson.timeSig}</span>
                    <span class="lesson-meta-sep">·</span>
                    <span>{Math.round(summary?.bpm || lesson.bpm)} BPM</span>
                  </div>
                </div>
                <div class="lesson-foot">
                  <span class="lesson-focus">{lesson.focus}</span>
                  <span>Practice →</span>
                </div>
              </a>
            {/each}
          </div>
        </section>
      {/each}
    </div>
  {/if}

  {#if showOud}
    <div class="oud-section-head" style={showPiano ? "margin-top:32px" : "margin-top:20px"}>
      <h2>Oud &amp; maqam foundations</h2>
      <span class="tag lh">Live</span>
    </div>
    <div class="course-grid">
      {#each oudLessons as c (c.slug)}
        {@const acc = songBySlug.get(c.slug)?.bestAcc ?? 0}
        <a class="lesson oud-track clickable" href={`#/play/${c.slug}?view=split&from=courses`}>
          <div class="lesson-body">
            <div class="lesson-card-top">
              <h3 class="lesson-card-title">{c.title}</h3>
              {#if acc >= 80}
                <span class="lesson-acc-pill mastered">{acc}% · Mastered</span>
              {:else if acc > 0}
                <span class="lesson-acc-pill started">{acc}% best</span>
              {/if}
            </div>
            <p class="lesson-desc">{c.desc}</p>
          </div>
          <div class="lesson-foot">
            <span class="lesson-focus">{c.badge}</span>
            <span>Launch in Studio →</span>
          </div>
        </a>
      {/each}
    </div>
  {/if}
</div>
