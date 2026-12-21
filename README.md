# moosiq

Interactive piano practice studio for iPad and desktop browsers. Play along with falling piano tiles or engraved sheet music, listen with studio-sampled instruments, practice sustain pedalling and dynamics, and transcribe full songs into playable covers via CLI or MCP.

**Live demo:** [moosiq-demo.hamzaalsarakbi.com](https://moosiq-demo.hamzaalsarakbi.com)

## Features

- **Falling tiles, engraved sheet music, and split view.** Switch seamlessly between piano tiles, VexFlow 4 grand-staff notation (clefs, key signatures, beamed triplets, chords, dynamics, and pedal markings), and split view without resetting playback.
- **Train mode and Listen mode.** Train mode waits at the hit line when you hesitate and flows continuously at tempo when you keep playing. Practice right hand, left hand, or both hands together with Loop A-B bars, speed control (50% to 125%), and metronome.
- **Real microphone pitch detection and Web MIDI.** Uses a Web Audio YIN pitch detector for acoustic or digital pianos on iPad Safari and desktop browsers, and auto-connects USB or Bluetooth MIDI keyboards (including CC64 sustain pedals) when available.
- **Studio-sampled instruments.** Switch between Concert Grand Piano (multi-velocity Steinway samples), Bright Piano, Electric Piano (Rhodes), Cathedral Pipe Organ, Drawbar Organ, Harpsichord, Warm Strings, Celesta, Marimba, and Acoustic Plucked preview.
- **Sustain pedalling, rubato, and dynamics.** Visual pedal lane, damper pedal dock (`Shift` or MIDI CC64), cosine-eased rubato tempo maps, and velocity-mapped tile intensity with engraved `pp` to `f` dynamic cues. Includes Beethoven's full 69-bar *Moonlight Sonata (1st Movement)* out of the box.
- **Practice history.** Tracks streaks, a 12-week daily practice heatmap, per-song mastery across hands and pedal, and session history.
- **Invite-only multi-tenant server.** Passkey-only WebAuthn sign-in, single-use operator invites, per-user song libraries and sharing, and an operator panel showing users, uploaded songs, and live `statfs` volume usage.
- **CLI, MCP server, and local MP3 transcription pipeline.** Pair the `moosiq` CLI once (`moosiq login`), register `moosiq mcp` in your editor or assistant, and run the local Python transcription skill (`skill/moosiq/`) using Demucs and Basic Pitch to convert MP3s into two-hand scores.
- **Structured piano and Arabic oud courses.** Four progressive two-hand piano courses (12 playable lessons from five-finger hand position through scales, arpeggios, inversions, voice leading, rhythm, and a 3/4 waltz etude) with live per-course mastery progress alongside Arabic oud and quarter-tone maqam lessons.

## Architecture

- **Backend (`cmd/moosiq-server`, `internal/server`, `internal/store`):** Single static Go binary, embedded SQLite (WAL mode, pure Go via `modernc.org/sqlite`), WebAuthn passkeys, content-addressed song storage.
- **Frontend (`web/`):** Svelte 5, TypeScript, Vite, VexFlow 4, `smplr`, embedded directly into the Go binary via `embed.FS`.
- **CLI & MCP (`cmd/moosiq`, `internal/client`):** Device-code login flow, song upload/share/delete commands, and a stdio MCP server built on `github.com/modelcontextprotocol/go-sdk`.
- **Transcription skill (`skill/moosiq/`):** Standalone local Python pipeline so the production web server stays a tiny distroless Go container.

## Local development

```bash
# 1. Build the Svelte frontend and copy it into the Go embed directory
cd web && npm ci && npm run build && cd ..
rm -rf internal/webui/dist/* && cp -r web/dist/* internal/webui/dist/

# 2. Run the server (set MOOSIQ_DEMO_MODE=true to skip passkey setup locally)
MOOSIQ_PUBLIC_URL=http://localhost:8080 MOOSIQ_DATA_DIR=./.data MOOSIQ_DEMO_MODE=true \
  go run ./cmd/moosiq-server serve

# 3. For invite-only mode, generate the first operator invite link
MOOSIQ_PUBLIC_URL=http://localhost:8080 MOOSIQ_DATA_DIR=./.data \
  go run ./cmd/moosiq-server bootstrap
```

## Self-hosting with Portainer and Docker Compose

Deploy [deploy/docker-compose.example.yml](deploy/docker-compose.example.yml) as a standalone Portainer stack named `moosiq` on `warden` (or with standalone Docker Compose using [deploy/.env.example](deploy/.env.example)). Set two stack environment variables:

- `TUNNEL_TOKEN`: Cloudflare Zero Trust tunnel token routing `moosiq.hamzaalsarakbi.com` to `http://moosiq:8080`.
- `PACKAGE_READ_TOKEN`: `read:package` token for `git.sarakbi-group.com` so Watchtower can pull `git.sarakbi-group.com/hamza/moosiq:main`.

Keep the fixed volume name `moosiq-state` so SQLite data and song blobs persist across stack recreations. Watchtower runs with `WATCHTOWER_SCOPE=moosiq` and matching `com.centurylinklabs.watchtower.scope=moosiq` labels on `moosiq` and `watchtower`, so it updates `moosiq_app` without stopping other Watchtower instances on the same host. Every other Watchtower instance on the same host must also set its own `WATCHTOWER_SCOPE` (or `WATCHTOWER_SCOPE=none`) with matching `com.centurylinklabs.watchtower.scope` labels on its containers, because an unscoped Watchtower 1.7.1 stops and removes all other Watchtower containers on the host when it starts.

```bash
# Create the initial operator account inside the running container
docker exec moosiq_app /moosiq-server bootstrap
```

The read-only public demo at [moosiq-demo.hamzaalsarakbi.com](https://moosiq-demo.hamzaalsarakbi.com) runs on Cloudflare Workers with Static Assets from [demo-worker/](demo-worker/):

```bash
cd web && npm ci && npm run build
cd ../demo-worker && npx wrangler deploy
```

## CLI and MCP

```bash
go build -o moosiq ./cmd/moosiq
moosiq login --url https://moosiq.hamzaalsarakbi.com
moosiq ls
moosiq upload /tmp/my-song.json
moosiq mcp
```
