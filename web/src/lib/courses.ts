export interface PianoLessonMeta {
  slug: string;
  title: string;
  desc: string;
  focus: string;
  level: string;
  keySig: string;
  timeSig: string;
  bpm: number;
  recommendedView: "split" | "tiles" | "sheet";
}

export interface PianoCourse {
  id: string;
  num: string;
  title: string;
  level: string;
  desc: string;
  lessons: PianoLessonMeta[];
}

export interface PianoLessonMatch {
  course: PianoCourse;
  lesson: PianoLessonMeta;
  lessonIndex: number;
  prevLesson: PianoLessonMeta | null;
  nextLesson: PianoLessonMeta | null;
}

export const PIANO_COURSES: PianoCourse[] = [
  {
    id: "course-1",
    num: "01",
    title: "Hand position & finger independence",
    level: "Beginner",
    desc: "Build relaxed C-position ergonomics, balanced fingers 3–4–5, and clean thumb-under crossings before tackling full scales.",
    lessons: [
      {
        slug: "piano-five-finger-c",
        title: "C Position Five-Finger Patterns",
        desc: "Parallel motion, contrary motion, and broken thirds across C3–G3 and C4–G4.",
        focus: "Five-finger grip",
        level: "Beginner",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 72,
        recommendedView: "split"
      },
      {
        slug: "piano-finger-independence",
        title: "Finger Independence & Control Drills",
        desc: "Hanon-style stepping patterns targeting fingers 3, 4, and 5 over anchored bass tones.",
        focus: "Fingers 3-4-5",
        level: "Beginner",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 76,
        recommendedView: "split"
      },
      {
        slug: "piano-thumb-under-crossing",
        title: "Thumb-Under & Scale Crossings",
        desc: "1-2-3-1 thumb-under and 3-over-1 crossings across one octave with phrase cues.",
        focus: "Scale crossings",
        level: "Beginner",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 72,
        recommendedView: "split"
      }
    ]
  },
  {
    id: "course-2",
    num: "02",
    title: "Major & minor scales and arpeggios",
    level: "Beginner → Early Intermediate",
    desc: "Play one-octave major and minor scales hands together, introduce sharp and flat key signatures, and connect broken arpeggios.",
    lessons: [
      {
        slug: "piano-c-major-scale-arp",
        title: "C Major Scale & Arpeggio",
        desc: "Ascending and descending eighth-note scale hands together into broken C–E–G–C arpeggios.",
        focus: "Scales + Arp",
        level: "Beginner",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 80,
        recommendedView: "split"
      },
      {
        slug: "piano-g-major-scale-arp",
        title: "G Major Scale & Arpeggio",
        desc: "Introduces the F♯ key signature with one-octave G major scales and pedalled arpeggio bars.",
        focus: "1 sharp (F♯)",
        level: "Early Intermediate",
        keySig: "G major",
        timeSig: "4/4",
        bpm: 84,
        recommendedView: "split"
      },
      {
        slug: "piano-a-d-minor-scales",
        title: "A Minor & D Minor Scales & Arpeggios",
        desc: "Natural and harmonic A minor (G♯ leading tone) paired with D minor (B♭ and C♯).",
        focus: "Harmonic minor",
        level: "Early Intermediate",
        keySig: "A min / D min",
        timeSig: "4/4",
        bpm: 84,
        recommendedView: "split"
      }
    ]
  },
  {
    id: "course-3",
    num: "03",
    title: "Chords & inversions",
    level: "Early Intermediate",
    desc: "Read triad shapes by contour, connect common cadences with minimal hand motion, and balance Alberti bass accompaniments.",
    lessons: [
      {
        slug: "piano-triads-inversions-c",
        title: "Major & Minor Triads and Inversions",
        desc: "Root, 1st, and 2nd inversion cycles for C, F, G, and Am triads over LH root-fifth anchors.",
        focus: "Triad shapes",
        level: "Early Intermediate",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 72,
        recommendedView: "split"
      },
      {
        slug: "piano-voice-leading-cadences",
        title: "Smooth Voice Leading (I-IV-V-I & ii-V-I)",
        desc: "Minimal-motion chord voicings (C → F/C → G/B → C, Dm7 → G7/B → Cmaj7) with legato pedal.",
        focus: "Voice leading",
        level: "Early Intermediate",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 76,
        recommendedView: "split"
      },
      {
        slug: "piano-broken-chord-accompaniment",
        title: "Alberti Bass & Broken-Chord Voicings",
        desc: "Classic G major Alberti bass (G-D-B-D, C-G-E-G, D-A-F♯-A) under a singing RH melody.",
        focus: "Alberti bass",
        level: "Early Intermediate",
        keySig: "G major",
        timeSig: "4/4",
        bpm: 84,
        recommendedView: "split"
      }
    ]
  },
  {
    id: "course-4",
    num: "04",
    title: "Rhythm & two-hand coordination",
    level: "Early Intermediate → Intermediate",
    desc: "Lock dotted rhythms, off-beat syncopations, and independent left-hand patterns before the 3/4 waltz capstone.",
    lessons: [
      {
        slug: "piano-rhythm-subdivisions",
        title: "Quarter, Eighth & Dotted Rhythms",
        desc: "Steady LH quarter pulse against RH quarters, eighths, dotted-quarter + eighth, and leading rests.",
        focus: "Subdivisions",
        level: "Early Intermediate",
        keySig: "C major",
        timeSig: "4/4",
        bpm: 80,
        recommendedView: "split"
      },
      {
        slug: "piano-hand-independence-ostinato",
        title: "LH Ostinato & Syncopated RH Melody",
        desc: "Repeating A minor bass ostinato beneath an off-beat syncopated melody with mp/mf phrasing.",
        focus: "Syncopation",
        level: "Intermediate",
        keySig: "A minor",
        timeSig: "4/4",
        bpm: 84,
        recommendedView: "split"
      },
      {
        slug: "piano-two-hand-coordination-etude",
        title: "Two-Hand Coordination Etude (3/4 Waltz)",
        desc: "Capstone waltz in F major: bass-chord-chord LH (F, B♭, C7, Dm) with flowing RH phrases and pedal.",
        focus: "3/4 Waltz capstone",
        level: "Intermediate",
        keySig: "F major",
        timeSig: "3/4",
        bpm: 92,
        recommendedView: "split"
      }
    ]
  }
];

const FLAT_PIANO_LESSONS: { course: PianoCourse; lesson: PianoLessonMeta; lessonIndex: number }[] =
  PIANO_COURSES.flatMap((course) =>
    course.lessons.map((lesson, lessonIndex) => ({ course, lesson, lessonIndex }))
  );

const PIANO_COURSE_SLUGS = new Set(FLAT_PIANO_LESSONS.map((entry) => entry.lesson.slug));

export function isPianoCourseSlug(slug: string): boolean {
  return PIANO_COURSE_SLUGS.has(slug);
}

export function findPianoLesson(slug: string): PianoLessonMatch | null {
  const idx = FLAT_PIANO_LESSONS.findIndex((entry) => entry.lesson.slug === slug);
  if (idx < 0) return null;
  const entry = FLAT_PIANO_LESSONS[idx];
  return {
    course: entry.course,
    lesson: entry.lesson,
    lessonIndex: entry.lessonIndex,
    prevLesson: idx > 0 ? FLAT_PIANO_LESSONS[idx - 1].lesson : null,
    nextLesson: idx + 1 < FLAT_PIANO_LESSONS.length ? FLAT_PIANO_LESSONS[idx + 1].lesson : null
  };
}
