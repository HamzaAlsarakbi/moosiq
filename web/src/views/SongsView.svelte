<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";
  import type { SongSummary, User } from "../lib/types";

  let {
    songs,
    user,
    scope = "mine",
    onScopeChange
  }: {
    songs: SongSummary[];
    user: User;
    scope: string;
    onScopeChange: (s: string) => void;
  } = $props();

  let instrument = $state<"piano" | "oud">("piano");
  let closedFolders = $state<Set<string>>(new Set());

  const filteredSongs = $derived(songs.filter((s) => s.instrument === instrument));

  const grouped = $derived.by(() => {
    const map = new Map<string, SongSummary[]>();
    for (const s of filteredSongs) {
      const arr = map.get(s.folder) || [];
      arr.push(s);
      map.set(s.folder, arr);
    }
    return [...map.entries()];
  });

  function toggleFolder(name: string) {
    const next = new Set(closedFolders);
    if (next.has(name)) next.delete(name);
    else next.add(name);
    closedFolders = next;
  }

  function fmtBytes(n: number) {
    if (n < 1024) return `${n} B`;
    if (n < 1048576) return `${Math.round(n / 1024)} KB`;
    return `${(n / 1048576).toFixed(1)} MB`;
  }

  const firstSongSlug = $derived(
    filteredSongs[0]?.slug || (instrument === "oud" ? "al-rozana" : "moonlight-sonata-1")
  );
  const resumeHref = $derived(
    instrument === "oud"
      ? `#/play/${firstSongSlug}?view=split`
      : `#/play/${firstSongSlug}?view=tiles`
  );
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Songs</h1>
      <InfoTip text="Pick any song to practice with falling piano tiles, an interactive fretless Arabic oud fingerboard, or engraved sheet music. Publish new pieces via MCP." />
    </div>
    <div class="btns">
      <div class="seg" role="group" aria-label="Instrument">
        <button type="button" class:on={instrument === "piano"} onclick={() => (instrument = "piano")}>Piano</button>
        <button type="button" class:on={instrument === "oud"} onclick={() => (instrument = "oud")}>Oud</button>
      </div>
      <a class="btn go" href={resumeHref}>
        <svg class="ic" viewBox="0 0 16 16"><path d="M4.8 3.2v9.6l7.8-4.8z" /></svg>
        Resume practice
      </a>
    </div>
  </div>

  <div style="margin-top:18px;display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:12px">
    <div class="scopes" role="tablist">
      <button type="button" class:on={scope === "mine"} onclick={() => onScopeChange("mine")}>My songs</button>
      <button type="button" class:on={scope === "shared"} onclick={() => onScopeChange("shared")}>Shared with me</button>
      {#if user.operator}
        <button type="button" class:on={scope === "all"} onclick={() => onScopeChange("all")}>All songs</button>
      {/if}
    </div>
    <a class="btn sm quiet" href="#/settings">
      <svg class="ic" viewBox="0 0 16 16"><rect x="1.8" y="2.8" width="12.4" height="10.4" rx="2" /><path d="M4.5 6.5L6.5 8l-2 1.5M8 10h3" /></svg>
      AI &amp; MCP setup
    </a>
  </div>

  <div class="shelf">
    {#if grouped.length === 0}
      <div style="padding:36px 24px;text-align:center" class="muted">No songs in this view yet.</div>
    {:else}
      {#each grouped as [folderName, items] (folderName)}
        {@const isOpen = !closedFolders.has(folderName)}
        <div class="folder" class:open={isOpen}>
          <button type="button" class="fhead" onclick={() => toggleFolder(folderName)}>
            <svg class="ic chev" viewBox="0 0 16 16"><path d="M6 4l4 4-4 4" /></svg>
            <svg class="ic" viewBox="0 0 16 16" style="color:var(--accent)"><path d="M2 4.6c0-.8.6-1.4 1.4-1.4h2.5l1.5 1.6h5.2c.8 0 1.4.6 1.4 1.4v5.4c0 .8-.6 1.4-1.4 1.4H3.4c-.8 0-1.4-.6-1.4-1.4z" /></svg>
            <b>{folderName}</b>
            <span class="mono muted" style="font-size:12px">{items.length}</span>
          </button>
          <div class="fbody">
            <div>
              {#each items as s (s.slug)}
                {@const primaryHref = s.instrument === "oud" ? `#/play/${s.slug}?view=split` : `#/play/${s.slug}?view=tiles`}
                <div class="row">
                  <div>
                    <div class="song-title">
                      <a href={primaryHref}>{s.title}</a>
                      <span class="tag" class:rh={s.source.startsWith("MCP")}>{s.source}</span>
                    </div>
                    <div class="song-sub">
                      {s.artist} · {s.keySig} · {Math.round(s.bpm)} BPM
                      {#if !s.builtin && s.owner !== user.username} · shared by {s.owner}{/if}
                    </div>
                  </div>
                  <div class="row-meta">{s.bars} bars · {fmtBytes(s.size_bytes)}</div>
                  <div class="row-acc">
                    <span style="color:var(--go)">{s.bestAcc}%</span>
                    <span class="mini-bar"><i style={`width:${s.bestAcc}%`}></i></span>
                  </div>
                  <div class="row-actions">
                    {#if s.instrument === "oud"}
                      <a class="btn sm" href={`#/play/${s.slug}?view=split`}>Neck &amp; Sheet</a>
                      <a class="btn sm quiet" href={`#/play/${s.slug}?view=sheet`}>Sheet</a>
                    {:else}
                      <a class="btn sm" href={`#/play/${s.slug}?view=tiles`}>
                        <svg class="ic" viewBox="0 0 16 16"><rect x="2.2" y="2.2" width="11.6" height="11.6" rx="2.2" /><path d="M2.2 9.5h11.6M5.8 9.5v4.3M10.2 9.5v4.3M5.4 4.2v3M9.6 3.6v3.8" /></svg>
                        Tiles
                      </a>
                      <a class="btn sm quiet" href={`#/play/${s.slug}?view=sheet`}>
                        <svg class="ic" viewBox="0 0 16 16"><path d="M2.2 4.5h11.6M2.2 7.5h11.6M2.2 10.5h11.6M2.2 13.5h11.6" /><circle cx="6.2" cy="10.5" r="1.4" /><path d="M7.6 10.5V4.5" /></svg>
                        Sheet
                      </a>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
          </div>
        </div>
      {/each}
    {/if}
  </div>
</div>
