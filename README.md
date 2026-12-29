<div align="center">

<img src="assets/logo/moosiq-mark.svg" alt="Moosiq acoustic ring and four-bar emblem" width="108" height="108" />

# Moosiq

**Self-hosted piano and Arabic oud practice studio for iPad and desktop browsers.**

Single Go binary with an embedded Svelte 5 UI, falling tiles and VexFlow 5 grand-staff notation, polyphonic microphone and Web MIDI input, 10 studio-sampled instruments, and a 4-tool MCP CLI.

<p>
  <a href="https://moosiq-demo.hamzaalsarakbi.com"><img src="https://img.shields.io/badge/Live_Demo-Try_Moosiq-D99B4E?style=for-the-badge&logo=cloudflareworkers&logoColor=1A1206" alt="Try Live Interactive Demo" /></a>
</p>

<p>
  <img src="https://img.shields.io/badge/Go-1.27-141615?style=flat-square&logo=go&logoColor=F4EFE6" alt="Go 1.27" />
  <img src="https://img.shields.io/badge/Svelte-5-D99B4E?style=flat-square&logo=svelte&logoColor=1A1206" alt="Svelte 5" />
  <img src="https://img.shields.io/badge/VexFlow-5-1C201E?style=flat-square" alt="VexFlow 5" />
  <img src="https://img.shields.io/badge/SQLite-WAL-141615?style=flat-square&logo=sqlite&logoColor=F4EFE6" alt="SQLite WAL" />
  <img src="https://img.shields.io/badge/WebAuthn-Passkeys-1C201E?style=flat-square" alt="WebAuthn Passkeys" />
  <img src="https://img.shields.io/badge/MCP-4_Tools-3FB998?style=flat-square&logoColor=0C0D0C" alt="MCP 4 Tools" />
</p>

<p>
  <a href="https://moosiq-demo.hamzaalsarakbi.com">Live demo</a> ·
  <a href="#interface">Interface</a> ·
  <a href="#built-in-repertoire-and-courses">Repertoire</a> ·
  <a href="#architecture-and-security-boundary">Architecture</a> ·
  <a href="#cli-mcp-and-transcription">CLI and MCP</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#self-hosting">Self-hosting</a>
</p>

</div>

<br />

<img src="assets/screenshots/studio-split.png" alt="Moosiq Piano Studio in Split view playing Beethoven's Moonlight Sonata at bar 5 with VexFlow 5 grand-staff notation, falling jade right-hand and terracotta left-hand tiles, lit piano keys, and active sustain pedal lane and dock" width="100%" />

## Why Moosiq exists

Most interactive piano apps lock libraries behind monthly subscriptions, struggle with iPad Safari Web Audio and Web MIDI reliability, and omit microtonal Arabic oud practice altogether. Turning an audio recording or MIDI file into a playable two-hand score still requires manual file juggling and hand-checked engraving.

Moosiq packs the entire practice studio into a single static Go binary with an embedded Svelte 5 UI, SQLite WAL state, and content-addressed song storage. Accounts stay private behind passkey-only invite links, real-time practice runs over polyphonic microphone detection or Web MIDI with CC64 sustain pedals, and local Python audio transcription publishes verified scores straight to the server over CLI or MCP.

## Interface

The web studio compiles with Vite 8 and TypeScript 7 into static Svelte 5 assets and embeds directly into `moosiq-server` via Go `embed.FS`. Press `Ctrl+K` (`Cmd+K` on macOS and iPad) from any view to search songs and jump straight into practice. You can explore all 35 built-in scores and synthetic practice history in the [interactive Cloudflare Workers demo](https://moosiq-demo.hamzaalsarakbi.com) with no account or server setup.

### Piano studio, tiles, and VexFlow 5 sheet music

The hero view above renders Beethoven's *Moonlight Sonata (1st Movement)* in **Split** view. You can switch live between **Piano Tiles**, **Sheet Music**, and **Split** views without resetting playback.

- **Train and Listen modes.** **Train** mode pauses at the hit line until you play the target notes and flows continuously at tempo when you stay on beat. **Listen** mode plays the score automatically with lit keys and pedal cues.
- **Practice controls and expression.** Isolate right hand, left hand, or both hands together, loop any A-B bar range, adjust speed from 50% to 125%, toggle a metronome click, follow cosine-eased rubato tempo maps, handle mid-song key and time-signature changes, practice with the visual sustain pedal lane and `Shift` or MIDI CC64 damper dock, and read velocity-mapped dynamics from `pp` to `f`.
- **Polyphonic microphone and Web MIDI input.** The audio engine in [web/src/lib/pitch.ts](web/src/lib/pitch.ts) runs polyphonic FFT spectral-peak pitch detection with harmonic-template subtraction and per-key pitch stability gating so chords register cleanly without voice or key-thump bleed. USB and Bluetooth Web MIDI keyboards connect automatically with CC64 sustain pedal support.
- **10 studio-sampled instruments.** Audio playback in [web/src/lib/audio.ts](web/src/lib/audio.ts) uses `smplr` v1 and a dedicated oud synthesizer across 10 instruments: Concert Grand Piano (a 26-sample fast-start burst followed by an HD Steinway upgrade cached in the browser Cache API), Bright Acoustic Piano, Electric Piano (Rhodes), Cathedral Pipe Organ, Drawbar Organ, Harpsichord, Warm Strings, Celesta / Music Box, Concert Marimba, and Arabic Oud (Studio Sampled).

### Arabic oud studio and quarter-tone maqamat

Arabic oud scores switch the lower stage to `OudNeck`, an interactive 6-course fretless fingerboard tuned `C-F-A-D-G-C` paired with synced 8vb Arabic VexFlow 5 notation and quarter-tone half-flat accidentals (`E𝄳`, `B𝄳`). Microphone tracking uses `detectOudNotesQuarterTone` on a 24-TET quarter-tone grid with a 24-cent matching window and live cents feedback, while playback uses double-course Arabic oud audio with natural ring and risha tremolo modes.

<img src="assets/screenshots/oud-studio.png" alt="Moosiq Arabic Oud Studio playing Al Rozana in Maqam Bayati with quarter-tone E half-flat highlighted on the 8vb VexFlow 5 treble staff and the 6-course fretless oud fingerboard" width="100%" />

### Practice history, mastery, and courses

**History** tracks daily practice streaks, average accuracy, total logged practice time, a 12-week daily heatmap, per-song mastery across right hand, left hand, both hands, sustain pedal, and oud, and a recent session log. **Courses** tracks live mastery across 4 progressive two-hand piano courses (12 lessons) and 6 Arabic oud maqam and repertoire lessons. **Operator** lets the server owner issue single-use invites, create passkey resets, hard-delete users with optional song transfer, and monitor live `statfs` storage usage.

<img src="assets/screenshots/practice-history.png" alt="Moosiq History view showing a 6-day practice streak, 92% average accuracy, 12-week consistency heatmap, per-song mastery pills across Oud, RH, LH, Both, and Pedal, and recent practice sessions" width="100%" />

## Built-in repertoire and courses

`moosiq-server` embeds 35 starter scores from [internal/builtin/songs](internal/builtin/songs) directly into the binary:

| Instrument | Category | Count | Included pieces |
| --- | --- | ---: | --- |
| Piano | Classical | 6 | Beethoven *Moonlight Sonata (1st Movement)* (full 69 bars), *Für Elise* (full 112-bar rondo), Debussy *Clair de Lune* (opening phrase), Oskar Rieding *Violin Concerto in B minor, Op. 35* movements 1, 2, and 3 |
| Piano | Film & Anime | 4 | *Merry-Go-Round of Life* (154 bars), *Mia & Sebastian's Theme / Deck the Halls* (mid-song meter and key changes), *Cornfield Chase*, *Infinity (Masafet Aman Outro)* |
| Piano | Pop Covers | 3 | *Someone Like You*, *Love Me Again*, *Nuvole Bianche* |
| Piano | Piano Courses | 12 | 4 progressive courses: Hand position and finger independence, Major and minor scales and arpeggios, Chords and inversions, Rhythm and two-hand coordination ending in a 3/4 waltz etude |
| Arabic Oud | Traditional Arabic | 5 | *Al Rozana*, *Bint El Shalabiya*, *Fog El Nakhel*, *Lamma Bada Yatathanna* (10/8), *Longa Farahfaza* (2/4) |
| Arabic Oud | Maqam Drills | 5 | Bayati (D), Rast (C), Sikah (`E𝄳`), Hijaz (D), Nahawand (C) |

## Architecture and security boundary

`moosiq-server` enforces passkey-only WebAuthn authentication, sets `__Host-moosiq_session` cookies over HTTPS, stores SHA-256 hashes of session and device tokens, checks `Origin` headers on cookie-authenticated mutations for CSRF protection, and stores uploaded song JSON payloads as content-addressed SHA-256 blobs. Production runs as a non-root distroless container behind Cloudflare Tunnel with zero published host ports, and audio transcription stays strictly local so no Python or ML stack runs on the server.

```mermaid
flowchart LR
  Browser["Browser or iPad Safari\nWebAuthn · Web Audio · Web MIDI"] -->|HTTPS via Cloudflare Tunnel| UI

  subgraph Core["moosiq-server (Go 1.27 · SQLite WAL)"]
    UI["Embedded Svelte 5 UI\nGo embed.FS"]
    API["HTTP API and WebAuthn\nSQLite WAL · SHA-256 song blobs"]
    UI --- API
  end

  CLI["moosiq CLI and MCP\nDevice-code login · 4 stdio tools"] -->|Bearer device token| API
  Skill["Local Transcription Skill\nDemucs · Basic Pitch · FluidSynth"] -->|Verified song JSON| CLI
  Demo["Cloudflare Workers Demo\ndemo-worker · Read-only synthetic API"] -.->|Static web/dist bundle| Browser
```

### Component ownership

| Component | Owns | Never holds |
| --- | --- | --- |
| `moosiq-server` (`cmd/moosiq-server`, `internal/server`, `internal/store`) | WebAuthn passkeys, single-use invites, SQLite WAL state, content-addressed SHA-256 song blobs, sharing grants, practice history, operator `statfs` metrics, embedded Svelte 5 UI | Audio transcription models, Python runtime, plaintext session or device tokens |
| `moosiq` CLI and MCP (`cmd/moosiq`, `internal/client`) | Device-code login, local config token, CLI song upload, sharing, listing, deletion, and 4-tool stdio MCP server | SQLite database, WebAuthn credentials, operator admin routes |
| `web` and `demo-worker` (`web/`, `demo-worker/`) | Piano and Arabic oud studio UI, VexFlow 5 engraving, polyphonic FFT and 24-TET pitch detection, Web MIDI, `smplr` v1 playback, read-only public demo API | Real user accounts, passkeys, private uploaded songs |
| `skill/moosiq` (`skill/moosiq/`) | Local MP3, WAV, and MIDI transcription (`transcribe.py`) plus schema, playability, and FluidSynth audio verification (`verify.py`) | Production server state, database access, server-side ML execution |

## CLI, MCP, and transcription

Follow this workflow to transcribe recordings locally and publish verified scores to your Moosiq library:

1. **Authenticate the workstation.** Build `moosiq` and pair it once with `moosiq login --url https://moosiq.hamzaalsarakbi.com`, then approve the 8-character device code in your browser.
2. **Transcribe and verify locally.** Run `skill/moosiq/scripts/transcribe.py` on an MP3, WAV, or MIDI file using Demucs and Basic Pitch, then validate playability, key spellings, pedal clearance, and FluidSynth audio similarity with `skill/moosiq/scripts/verify.py`.
3. **Upload and share from the CLI.** Push the verified JSON with `moosiq upload`, grant access to other users with `moosiq share`, or remove uploaded songs with `moosiq rm`.
4. **Register stdio MCP tools.** Configure `moosiq mcp` in your MCP client to expose all 4 library tools directly over stdio.

| Tool | Purpose |
| --- | --- |
| `list_songs` | List songs in your library (`mine`, `shared`, or `all`) |
| `upload_song` | Upload a transcribed song JSON file or raw payload with optional overwrite |
| `share_song` | Share one of your songs with named usernames or clear access to make it private |
| `delete_song` | Delete one of your uploaded songs from the server |

```sh
go build -o moosiq ./cmd/moosiq
moosiq login --url https://moosiq.hamzaalsarakbi.com
moosiq ls --scope all
moosiq upload /tmp/my-song.json
moosiq share my-song alice,bob
moosiq rm my-song
moosiq mcp
```

Read [skill/moosiq/SKILL.md](skill/moosiq/SKILL.md) for local transcription flags, FluidSynth verification gates, and touch-up mode.

## Visual identity

Moosiq uses a dark studio acoustics palette defined in [web/src/styles/app.css](web/src/styles/app.css) paired with the tritone acoustic ring and four-bar emblem in [assets/logo/moosiq-mark.svg](assets/logo/moosiq-mark.svg) and [web/src/components/Logo.svelte](web/src/components/Logo.svelte).

| Token | Swatch | Role |
| --- | --- | --- |
| `--bg` | ![#0C0D0C](https://img.shields.io/badge/-0C0D0C-0C0D0C?style=flat-square) | Primary studio charcoal background |
| `--surface` | ![#141615](https://img.shields.io/badge/-141615-141615?style=flat-square) | Panels, bars, and cards |
| `--surface-2` | ![#1C201E](https://img.shields.io/badge/-1C201E-1C201E?style=flat-square) | Elevated controls, menus, and badges |
| `--ink` | ![#F4EFE6](https://img.shields.io/badge/-F4EFE6-F4EFE6?style=flat-square) | Warm parchment primary text and notation |
| `--accent` | ![#D99B4E](https://img.shields.io/badge/-D99B4E-D99B4E?style=flat-square) | Warm brass accent, sustain pedal, and maqam quarter-tone markers |
| `--rh` | ![#3FB998](https://img.shields.io/badge/-3FB998-3FB998?style=flat-square) | Jade right-hand tiles, active notes, and progress |
| `--lh` | ![#E07B53](https://img.shields.io/badge/-E07B53-E07B53?style=flat-square) | Terracotta left-hand tiles and bass voices |

## Repository layout

| Path | Description |
| --- | --- |
| [cmd/moosiq-server](cmd/moosiq-server) | HTTP server entrypoint and administration subcommands (`serve`, `bootstrap`, `invite`, `reset`, `token`, `delete-user`, `healthcheck`) |
| [cmd/moosiq](cmd/moosiq) | `moosiq` CLI client and 4-tool stdio MCP server |
| [internal/server](internal/server) | HTTP handlers, WebAuthn passkey flows, session cookies, CSRF checks, and operator API |
| [internal/store](internal/store) | Pure-Go SQLite WAL persistence (`modernc.org/sqlite`) and content-addressed song blob store |
| [internal/builtin](internal/builtin) | 35 embedded piano and Arabic oud starter song JSON files |
| [internal/client](internal/client) | Authenticated HTTP client and local token config used by the CLI and MCP server |
| [internal/webui](internal/webui) | Go `embed.FS` package bundling built static assets from `web/dist` |
| [web](web) | Svelte 5, TypeScript 7, Vite 8, VexFlow 5, and `smplr` v1 practice studio |
| [demo-worker](demo-worker) | Cloudflare Worker serving the read-only public demo at `moosiq-demo.hamzaalsarakbi.com` |
| [deploy](deploy) | Production Docker Compose stack and environment template |
| [skill/moosiq](skill/moosiq) | Local Python transcription and FluidSynth verification pipeline |
| [assets](assets) | Standalone SVG logo mark and Retina interface screenshots |

## Quick start

### Prerequisites

Install these tools before building locally:

- Go 1.27 or newer
- Node.js 26 or newer
- Python 3, `uv`, and FluidSynth (optional, for local audio transcription)

### Build and run locally

Build `web/dist` first and copy the static assets into `internal/webui/dist/` so `moosiq-server` embeds the current frontend:

```sh
# 1. Check, test, and build the Svelte 5 frontend
cd web && npm ci --ignore-scripts && npm run check && npm test && npm run build && cd ..
rm -rf internal/webui/dist/* && cp -r web/dist/* internal/webui/dist/

# 2. Verify Go packages and tests
go mod verify && go vet ./... && go test -race ./...

# 3. Start the server in local demo mode (skips passkey setup)
MOOSIQ_PUBLIC_URL=http://localhost:8080 MOOSIQ_DATA_DIR=./.data MOOSIQ_DEMO_MODE=true \
  go run ./cmd/moosiq-server serve

# 4. Or run in invite-only mode and print the first single-use operator invite URL
MOOSIQ_PUBLIC_URL=http://localhost:8080 MOOSIQ_DATA_DIR=./.data \
  go run ./cmd/moosiq-server bootstrap
```

### Server administration commands

| Command | Purpose |
| --- | --- |
| `moosiq-server serve` | Start the HTTP server (default subcommand) |
| `moosiq-server bootstrap` | Generate the initial 24-hour single-use operator invite URL |
| `moosiq-server invite --for <name>` | Create a single-use guest invite URL |
| `moosiq-server reset --user <username>` | Generate a single-use passkey reset URL for an existing user |
| `moosiq-server token --user <username>` | Mint a revocable CLI or MCP device bearer token |
| `moosiq-server delete-user --user <username> [--transfer-to <username>]` | Hard-delete a user, revoke open invites, and optionally transfer uploaded songs |
| `moosiq-server healthcheck` | Probe `/healthz` over local HTTP for container health checks |

## Self-hosting

Deploy [deploy/docker-compose.example.yml](deploy/docker-compose.example.yml) as a Portainer stack named `moosiq` on `warden`, or run standalone Docker Compose with [deploy/.env.example](deploy/.env.example). The stack pulls `git.sarakbi-group.com/hamza/moosiq:main` as a non-root distroless container (`65532:65532`) with a read-only root filesystem, a fixed `moosiq-state` volume for SQLite data and song blobs, and zero published host ports behind `cloudflared`.

Set two stack environment variables before starting the stack:

- `TUNNEL_TOKEN`: Cloudflare Zero Trust tunnel token routing `moosiq.hamzaalsarakbi.com` to `http://moosiq:8080`.
- `PACKAGE_READ_TOKEN`: `read:package` token for `git.sarakbi-group.com` so Watchtower can pull `git.sarakbi-group.com/hamza/moosiq:main`.

Keep `WATCHTOWER_SCOPE=moosiq` and matching `com.centurylinklabs.watchtower.scope=moosiq` labels on both `moosiq` and `watchtower`. Every other Watchtower instance on the same host must also set its own `WATCHTOWER_SCOPE` (or `WATCHTOWER_SCOPE=none`) with matching container labels, because an unscoped Watchtower 1.7.1 stops and force-removes other Watchtower containers on the host when it starts.

Create the first operator account inside the running container:

```sh
docker exec moosiq_app /moosiq-server bootstrap
```

Deploy the read-only public demo at [moosiq-demo.hamzaalsarakbi.com](https://moosiq-demo.hamzaalsarakbi.com) to Cloudflare Workers from [demo-worker/](demo-worker/):

```sh
cd web && npm ci --ignore-scripts && npm run build
cd ../demo-worker && npm ci --ignore-scripts && npx wrangler deploy
```
