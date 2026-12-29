import moonlight from "../../internal/builtin/songs/moonlight-1.json";
import furElise from "../../internal/builtin/songs/fur-elise.json";
import merryGoRound from "../../internal/builtin/songs/merry-go-round-of-life.json";
import infinityMasafetAman from "../../internal/builtin/songs/infinity-masafet-aman-outro.json";
import cornfield from "../../internal/builtin/songs/cornfield-chase.json";
import clair from "../../internal/builtin/songs/clair-de-lune.json";
import nuvole from "../../internal/builtin/songs/nuvole-bianche.json";
import loveMeAgain from "../../internal/builtin/songs/love-me-again.json";
import riedingOp35Mvt1 from "../../internal/builtin/songs/rieding-violin-concerto-op35-1.json";
import riedingOp35Mvt2 from "../../internal/builtin/songs/rieding-violin-concerto-op35-2.json";
import riedingOp35Mvt3 from "../../internal/builtin/songs/rieding-violin-concerto-op35-3.json";
import miaAndSebsTheme from "../../internal/builtin/songs/mia-and-sebs-theme.json";
import someoneLikeYou from "../../internal/builtin/songs/someone-like-you.json";
import weMalo from "../../internal/builtin/songs/we-malo.json";
import regret from "../../internal/builtin/songs/regret.json";
import theAbyssPianella from "../../internal/builtin/songs/the-abyss-pianella-piano.json";
import theAbyssTheTheorist from "../../internal/builtin/songs/the-abyss-the-theorist.json";
import alRozana from "../../internal/builtin/songs/al-rozana.json";
import bintElShalabiya from "../../internal/builtin/songs/bint-el-shalabiya.json";
import fogElNakhel from "../../internal/builtin/songs/fog-el-nakhel.json";
import lammaBada from "../../internal/builtin/songs/lamma-bada-yatathanna.json";
import longaFarahfaza from "../../internal/builtin/songs/longa-farahfaza.json";
import bayatiDrill from "../../internal/builtin/songs/maqam-bayati-drill.json";
import rastDrill from "../../internal/builtin/songs/maqam-rast-drill.json";
import sikahDrill from "../../internal/builtin/songs/maqam-sikah-drill.json";
import hijazDrill from "../../internal/builtin/songs/maqam-hijaz-drill.json";
import nahawandDrill from "../../internal/builtin/songs/maqam-nahawand-drill.json";
import pianoFiveFingerC from "../../internal/builtin/songs/piano-five-finger-c.json";
import pianoFingerIndependence from "../../internal/builtin/songs/piano-finger-independence.json";
import pianoThumbUnderCrossing from "../../internal/builtin/songs/piano-thumb-under-crossing.json";
import pianoCMajorScaleArp from "../../internal/builtin/songs/piano-c-major-scale-arp.json";
import pianoGMajorScaleArp from "../../internal/builtin/songs/piano-g-major-scale-arp.json";
import pianoADMinorScales from "../../internal/builtin/songs/piano-a-d-minor-scales.json";
import pianoTriadsInversionsC from "../../internal/builtin/songs/piano-triads-inversions-c.json";
import pianoVoiceLeadingCadences from "../../internal/builtin/songs/piano-voice-leading-cadences.json";
import pianoBrokenChordAccomp from "../../internal/builtin/songs/piano-broken-chord-accompaniment.json";
import pianoRhythmSubdivisions from "../../internal/builtin/songs/piano-rhythm-subdivisions.json";
import pianoHandIndepOstinato from "../../internal/builtin/songs/piano-hand-independence-ostinato.json";
import pianoTwoHandEtude from "../../internal/builtin/songs/piano-two-hand-coordination-etude.json";

interface Env {
  ASSETS: { fetch(req: Request): Promise<Response> };
}

interface RawSong {
  slug: string;
  title: string;
  artist: string;
  folder: string;
  instrument: string;
  source: string;
  keySig: string;
  vfKey?: string;
  bpm: number;
  bars: number;
  notes: unknown[];
  [key: string]: unknown;
}

const RAW_SONGS: RawSong[] = [
  moonlight as RawSong,
  furElise as RawSong,
  merryGoRound as RawSong,
  infinityMasafetAman as RawSong,
  cornfield as RawSong,
  clair as RawSong,
  nuvole as RawSong,
  loveMeAgain as RawSong,
  riedingOp35Mvt1 as RawSong,
  riedingOp35Mvt2 as RawSong,
  riedingOp35Mvt3 as RawSong,
  miaAndSebsTheme as RawSong,
  someoneLikeYou as RawSong,
  weMalo as RawSong,
  regret as RawSong,
  theAbyssPianella as RawSong,
  theAbyssTheTheorist as RawSong,
  alRozana as RawSong,
  bintElShalabiya as RawSong,
  fogElNakhel as RawSong,
  lammaBada as RawSong,
  longaFarahfaza as RawSong,
  bayatiDrill as RawSong,
  rastDrill as RawSong,
  sikahDrill as RawSong,
  hijazDrill as RawSong,
  nahawandDrill as RawSong,
  pianoFiveFingerC as RawSong,
  pianoFingerIndependence as RawSong,
  pianoThumbUnderCrossing as RawSong,
  pianoCMajorScaleArp as RawSong,
  pianoGMajorScaleArp as RawSong,
  pianoADMinorScales as RawSong,
  pianoTriadsInversionsC as RawSong,
  pianoVoiceLeadingCadences as RawSong,
  pianoBrokenChordAccomp as RawSong,
  pianoRhythmSubdivisions as RawSong,
  pianoHandIndepOstinato as RawSong,
  pianoTwoHandEtude as RawSong,
];

const BEST_ACC: Record<string, number> = {
  "moonlight-sonata-1": 89,
  "fur-elise": 91,
  "merry-go-round-of-life": 92,
  "infinity-masafet-aman-outro": 93,
  "cornfield-chase": 94,
  "clair-de-lune": 96,
  "nuvole-bianche": 97,
  "love-me-again": 91,
  "rieding-violin-concerto-op35-1": 90,
  "rieding-violin-concerto-op35-2": 93,
  "rieding-violin-concerto-op35-3": 88,
  "mia-and-sebs-theme": 91,
  "someone-like-you": 92,
  "we-malo": 92,
  "regret": 92,
  "the-abyss-pianella-piano": 92,
  "the-abyss-the-theorist": 92,
  "al-rozana": 94,
  "bint-el-shalabiya": 92,
  "fog-el-nakhel": 88,
  "lamma-bada-yatathanna": 86,
  "longa-farahfaza": 82,
  "maqam-bayati-drill": 96,
  "maqam-rast-drill": 90,
  "maqam-sikah-drill": 91,
  "maqam-hijaz-drill": 88,
  "maqam-nahawand-drill": 93,
  "piano-five-finger-c": 94,
  "piano-finger-independence": 86,
  "piano-thumb-under-crossing": 72,
  "piano-c-major-scale-arp": 64,
};

const SONG_BY_SLUG = new Map<string, RawSong>(RAW_SONGS.map((s) => [s.slug, s]));
const SONG_SIZES = new Map<string, number>(
  RAW_SONGS.map((s) => [s.slug, new TextEncoder().encode(JSON.stringify(s)).length])
);

const NOW_ISO = new Date().toISOString();

const DEMO_USER = {
  id: 2,
  username: "demo",
  operator: true,
  created_at: "2026-11-01T12:00:00Z",
  last_seen_at: NOW_ISO,
};

function songSummaries() {
  return RAW_SONGS.map((s) => ({
    slug: s.slug,
    title: s.title,
    artist: s.artist,
    folder: s.folder,
    instrument: s.instrument || "piano",
    owner: "moosiq",
    source: s.source,
    keySig: s.keySig,
    vfKey: s.vfKey,
    bpm: s.bpm,
    bars: s.bars,
    size_bytes: SONG_SIZES.get(s.slug) || 0,
    builtin: true,
    bestAcc: BEST_ACC[s.slug] ?? 0,
    updated_at: "2026-12-14T00:00:00Z",
  }));
}

function buildHeatmap(): { date: string; min: number }[] {
  const out: { date: string; min: number }[] = [];
  const today = new Date();
  const pattern = [0, 14, 22, 0, 18, 32, 26, 12, 0, 28, 36, 19, 24, 31];
  for (let i = 83; i >= 0; i--) {
    const d = new Date(today.getTime() - i * 86400000);
    const iso = d.toISOString().slice(0, 10);
    const min = i < 6 ? 18 + ((6 - i) * 5) % 24 : pattern[(i * 7 + 3) % pattern.length];
    out.push({ date: iso, min });
  }
  return out;
}

function demoHistory() {
  const day = (daysAgo: number) => new Date(Date.now() - daysAgo * 86400000).toISOString();
  return {
    streak_days: 6,
    today_min: 28,
    avg_accuracy: 92,
    total_min: 412,
    heatmap: buildHeatmap(),
    mastery: [
      { slug: "al-rozana", title: "Al Rozana", rh: 0, lh: 0, both: 0, pedal: 0, oud: 94, topSpeed: 100 },
      { slug: "bint-el-shalabiya", title: "Bint El Shalabiya", rh: 0, lh: 0, both: 0, pedal: 0, oud: 92, topSpeed: 100 },
      { slug: "fog-el-nakhel", title: "Fog El Nakhel", rh: 0, lh: 0, both: 0, pedal: 0, oud: 88, topSpeed: 100 },
      { slug: "lamma-bada-yatathanna", title: "Lamma Bada Yatathanna", rh: 0, lh: 0, both: 0, pedal: 0, oud: 86, topSpeed: 85 },
      { slug: "moonlight-sonata-1", title: "Moonlight Sonata (1st Movement)", rh: 91, lh: 88, both: 86, pedal: 84, topSpeed: 100 },
      { slug: "fur-elise", title: "Für Elise (Bagatelle No. 25)", rh: 93, lh: 89, both: 91, pedal: 88, topSpeed: 100 },
      { slug: "merry-go-round-of-life", title: "Merry-Go-Round of Life (Howl's Moving Castle)", rh: 94, lh: 90, both: 92, pedal: 89, topSpeed: 100 },
      { slug: "infinity-masafet-aman-outro", title: "Infinity (Masafet Aman Outro)", rh: 95, lh: 91, both: 93, pedal: 90, topSpeed: 100 },
      { slug: "cornfield-chase", title: "Cornfield Chase (Interstellar)", rh: 96, lh: 91, both: 94, pedal: 90, topSpeed: 105 },
      { slug: "clair-de-lune", title: "Clair de Lune (Opening Phrase)", rh: 98, lh: 95, both: 96, pedal: 92, topSpeed: 100 },
      { slug: "nuvole-bianche", title: "Nuvole Bianche (Theme)", rh: 99, lh: 96, both: 97, pedal: 95, topSpeed: 110 },
      { slug: "love-me-again", title: "Love Me Again", rh: 93, lh: 88, both: 91, pedal: 89, topSpeed: 100 },
      { slug: "rieding-violin-concerto-op35-1", title: "Violin Concerto in B minor, Op. 35 (1st Movement)", rh: 92, lh: 88, both: 90, pedal: 87, topSpeed: 100 },
      { slug: "rieding-violin-concerto-op35-2", title: "Violin Concerto in B minor, Op. 35 (2nd Movement)", rh: 95, lh: 91, both: 93, pedal: 92, topSpeed: 100 },
      { slug: "rieding-violin-concerto-op35-3", title: "Violin Concerto in B minor, Op. 35 (3rd Movement)", rh: 90, lh: 85, both: 88, pedal: 86, topSpeed: 100 },
      { slug: "mia-and-sebs-theme", title: "Mia & Sebastian's Theme / Deck the Halls (La La Land)", rh: 93, lh: 89, both: 91, pedal: 88, topSpeed: 100 },
      { slug: "someone-like-you", title: "Someone Like You", rh: 94, lh: 89, both: 92, pedal: 90, topSpeed: 100 },
      { slug: "we-malo", title: "We Malo", rh: 94, lh: 90, both: 92, pedal: 90, topSpeed: 100 },
      { slug: "regret", title: "Regret", rh: 94, lh: 90, both: 92, pedal: 89, topSpeed: 100 },
      { slug: "the-abyss-pianella-piano", title: "The Abyss (Pianella Piano)", rh: 94, lh: 90, both: 92, pedal: 90, topSpeed: 100 },
      { slug: "the-abyss-the-theorist", title: "The Abyss (The Theorist)", rh: 94, lh: 89, both: 92, pedal: 90, topSpeed: 100 },
      { slug: "piano-five-finger-c", title: "C Position Five-Finger Patterns", rh: 96, lh: 92, both: 94, pedal: 0, topSpeed: 100 },
      { slug: "piano-finger-independence", title: "Finger Independence & Control Drills", rh: 88, lh: 84, both: 86, pedal: 0, topSpeed: 100 },
    ],
    sessions: [
      { id: 10, slug: "piano-finger-independence", song: "Finger Independence & Control Drills", mode: "Train", hand: "Both", pedal: false, speed: 100, acc: 86, notes_hit: 91, notes_total: 106, inst: "Concert Grand Piano", duration_sec: 190, created_at: day(0) },
      { id: 9, slug: "piano-five-finger-c", song: "C Position Five-Finger Patterns", mode: "Train", hand: "Both", pedal: false, speed: 100, acc: 94, notes_hit: 56, notes_total: 60, inst: "Concert Grand Piano", duration_sec: 155, created_at: day(0) },
      { id: 8, slug: "bint-el-shalabiya", song: "Bint El Shalabiya", mode: "Train", hand: "Oud", pedal: false, speed: 100, acc: 92, notes_hit: 78, notes_total: 85, inst: "Arabic Oud (Studio Sampled)", duration_sec: 260, created_at: day(0) },
      { id: 7, slug: "al-rozana", song: "Al Rozana", mode: "Train", hand: "Oud", pedal: false, speed: 100, acc: 94, notes_hit: 47, notes_total: 50, inst: "Arabic Oud (Studio Sampled)", duration_sec: 210, created_at: day(0) },
      { id: 6, slug: "moonlight-sonata-1", song: "Moonlight Sonata (1st Movement)", mode: "Train", hand: "Both", pedal: true, speed: 95, acc: 89, notes_hit: 312, notes_total: 350, inst: "Concert Grand Piano", duration_sec: 480, created_at: day(1) },
      { id: 5, slug: "cornfield-chase", song: "Cornfield Chase (Interstellar)", mode: "Train", hand: "Both", pedal: true, speed: 100, acc: 94, notes_hit: 118, notes_total: 126, inst: "Cathedral Pipe Organ", duration_sec: 320, created_at: day(1) },
      { id: 4, slug: "clair-de-lune", song: "Clair de Lune (Opening Phrase)", mode: "Train", hand: "Right", pedal: true, speed: 90, acc: 96, notes_hit: 60, notes_total: 62, inst: "Concert Grand Piano", duration_sec: 270, created_at: day(2) },
      { id: 3, slug: "nuvole-bianche", song: "Nuvole Bianche (Theme)", mode: "Train", hand: "Both", pedal: true, speed: 105, acc: 97, notes_hit: 85, notes_total: 88, inst: "Electric Piano (Rhodes)", duration_sec: 360, created_at: day(3) },
      { id: 2, slug: "lamma-bada-yatathanna", song: "Lamma Bada Yatathanna", mode: "Train", hand: "Oud", pedal: false, speed: 85, acc: 86, notes_hit: 92, notes_total: 107, inst: "Arabic Oud (Studio Sampled)", duration_sec: 340, created_at: day(4) },
      { id: 1, slug: "cornfield-chase", song: "Cornfield Chase (Interstellar)", mode: "Listen", hand: "Both", pedal: true, speed: 100, acc: 92, notes_hit: 116, notes_total: 126, inst: "Concert Grand Piano", duration_sec: 240, created_at: day(5) },
    ],
  };
}

function demoOperator(origin: string) {
  const summaries = songSummaries();
  const totalBytes = summaries.reduce((acc, s) => acc + s.size_bytes, 0);
  return {
    users: [
      { username: "demo", operator: true, songs: summaries.length, stored_bytes: totalBytes, practice_min: 412, last_seen_at: new Date().toISOString() },
      { username: "sara", operator: false, songs: 2, stored_bytes: 18400, practice_min: 195, last_seen_at: new Date(Date.now() - 86400000).toISOString() },
    ],
    invites: [
      {
        code: "demo0001",
        for: "Guest Pianist",
        operator: false,
        inviter: "demo",
        created_at: new Date(Date.now() - 3600000).toISOString(),
        expires_at: new Date(Date.now() + 82800000).toISOString(),
      },
    ],
    songs: summaries,
    disk: {
      used_bytes: 184 * 1024 * 1024,
      total_bytes: 32 * 1024 * 1024 * 1024,
    },
    build: { number: "edge", commit: "cloudflare-workers" },
    domain: origin,
    demo: true,
  };
}

function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
    },
  });
}

export default {
  async fetch(request: Request, env: Env): Promise<Response> {
    const url = new URL(request.url);
    const path = url.pathname;
    const method = request.method.toUpperCase();

    if (path === "/healthz") {
      return new Response("ok\n", { headers: { "Content-Type": "text/plain; charset=utf-8" } });
    }

    if (path.startsWith("/api/")) {
      if (path === "/api/config" && method === "GET") {
        return json({
          demo: true,
          public_url: url.origin,
          build: { number: "edge", commit: "cloudflare-workers" },
        });
      }
      if (path === "/api/me" && method === "GET") {
        return json({ demo: true, public_url: url.origin, user: DEMO_USER });
      }
      if (path === "/api/me/passkeys" && method === "GET") {
        return json([
          { id: "demo-ipad", name: "iPad Pro · Face ID", created_at: "2026-11-01T12:00:00Z", last_used_at: new Date().toISOString() },
          { id: "demo-mac", name: "MacBook Pro · Touch ID", created_at: "2026-11-02T09:15:00Z", last_used_at: new Date(Date.now() - 3600000).toISOString() },
        ]);
      }
      if (path === "/api/me/devices" && method === "GET") {
        return json([
          { id: "demo-cli", name: "macbook-pro · moosiq mcp", created_at: "2026-11-05T14:20:00Z", last_used_at: new Date(Date.now() - 7200000).toISOString(), last_action: "upload moonlight-sonata-1" },
        ]);
      }
      if (path === "/api/songs" && method === "GET") {
        return json(songSummaries());
      }
      if (path.startsWith("/api/songs/") && method === "GET") {
        const slug = decodeURIComponent(path.slice("/api/songs/".length));
        const song = SONG_BY_SLUG.get(slug);
        if (!song) {
          return json({ error: "not_found", message: "Song not found" }, 404);
        }
        return json(song);
      }
      if (path === "/api/history" && method === "GET") {
        return json(demoHistory());
      }
      if (path === "/api/history" && method === "POST") {
        return json({ ok: true, demo: true }, 201);
      }
      if (path === "/api/operator/overview" && method === "GET") {
        return json(demoOperator(url.origin));
      }
      if (method !== "GET" && method !== "HEAD") {
        return json({ error: "demo_readonly", message: "Public demo is read-only" }, 403);
      }
      return json({ error: "not_found", message: "Not found" }, 404);
    }

    return env.ASSETS.fetch(request);
  },
};
