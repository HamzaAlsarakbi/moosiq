import moonlight from "../../internal/builtin/songs/moonlight-1.json";
import cornfield from "../../internal/builtin/songs/cornfield-chase.json";
import clair from "../../internal/builtin/songs/clair-de-lune.json";
import nuvole from "../../internal/builtin/songs/nuvole-bianche.json";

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
  cornfield as RawSong,
  clair as RawSong,
  nuvole as RawSong,
];

const BEST_ACC: Record<string, number> = {
  "moonlight-sonata-1": 89,
  "cornfield-chase": 94,
  "clair-de-lune": 96,
  "nuvole-bianche": 97,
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
      { slug: "moonlight-sonata-1", title: "Moonlight Sonata (1st Movement)", rh: 91, lh: 88, both: 86, pedal: 84, topSpeed: 100 },
      { slug: "cornfield-chase", title: "Cornfield Chase (Interstellar)", rh: 96, lh: 91, both: 94, pedal: 90, topSpeed: 105 },
      { slug: "clair-de-lune", title: "Clair de Lune (Opening Phrase)", rh: 98, lh: 95, both: 96, pedal: 92, topSpeed: 100 },
      { slug: "nuvole-bianche", title: "Nuvole Bianche (Theme)", rh: 99, lh: 96, both: 97, pedal: 95, topSpeed: 110 },
    ],
    sessions: [
      { id: 6, slug: "moonlight-sonata-1", song: "Moonlight Sonata (1st Movement)", mode: "Train", hand: "Both", pedal: true, speed: 95, acc: 89, notes_hit: 312, notes_total: 350, inst: "Concert Grand Piano", duration_sec: 480, created_at: day(0) },
      { id: 5, slug: "cornfield-chase", song: "Cornfield Chase (Interstellar)", mode: "Train", hand: "Both", pedal: true, speed: 100, acc: 94, notes_hit: 118, notes_total: 126, inst: "Cathedral Pipe Organ", duration_sec: 320, created_at: day(1) },
      { id: 4, slug: "clair-de-lune", song: "Clair de Lune (Opening Phrase)", mode: "Train", hand: "Right", pedal: true, speed: 90, acc: 96, notes_hit: 60, notes_total: 62, inst: "Concert Grand Piano", duration_sec: 270, created_at: day(2) },
      { id: 3, slug: "nuvole-bianche", song: "Nuvole Bianche (Theme)", mode: "Train", hand: "Both", pedal: true, speed: 105, acc: 97, notes_hit: 85, notes_total: 88, inst: "Electric Piano (Rhodes)", duration_sec: 360, created_at: day(3) },
      { id: 2, slug: "moonlight-sonata-1", song: "Moonlight Sonata (1st Movement)", mode: "Train", hand: "Left", pedal: true, speed: 85, acc: 86, notes_hit: 140, notes_total: 162, inst: "Concert Grand Piano", duration_sec: 410, created_at: day(4) },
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
