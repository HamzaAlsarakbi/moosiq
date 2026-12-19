<script lang="ts">
  import type { SongSummary } from "../lib/types";

  let {
    open = $bindable(false),
    songs = [],
    isOperator = false,
    onNavigate
  }: {
    open: boolean;
    songs: SongSummary[];
    isOperator: boolean;
    onNavigate: (hash: string) => void;
  } = $props();

  let query = $state("");
  let activeIdx = $state(0);
  let inputEl: HTMLInputElement | null = $state(null);

  const items = $derived.by(() => {
    const base: { title: string; sub: string; href: string }[] = [
      ...songs.map((s) => ({
        title: s.title,
        sub: s.instrument === "oud" ? "Oud Studio" : "Piano Tiles",
        href: s.instrument === "oud" ? `#/play/${s.slug}?view=split` : `#/play/${s.slug}?view=tiles`
      })),
      ...songs.map((s) => ({
        title: `${s.title} · Sheet`,
        sub: s.instrument === "oud" ? "Oud Sheet" : "Sheet Music",
        href: `#/play/${s.slug}?view=sheet`
      })),
      { title: "Songs library", sub: "Screen", href: "#/" },
      { title: "Practice history", sub: "Screen", href: "#/history" },
      { title: "Courses · Piano & Oud", sub: "Tracks", href: "#/learn" },
      ...(isOperator ? [{ title: "Operator · Users & storage", sub: "Admin", href: "#/operator" }] : []),
      { title: "Passkeys & MCP", sub: "Settings", href: "#/settings" }
    ];
    const q = query.trim().toLowerCase();
    return q ? base.filter((it) => `${it.title} ${it.sub}`.toLowerCase().includes(q)) : base;
  });

  $effect(() => {
    if (open) {
      query = "";
      activeIdx = 0;
      setTimeout(() => inputEl?.focus(), 20);
    }
  });

  function pick(href: string) {
    open = false;
    onNavigate(href);
  }

  function onKey(e: KeyboardEvent) {
    if (!open) return;
    if (e.key === "Escape") { open = false; }
    else if (e.key === "ArrowDown") { e.preventDefault(); activeIdx = Math.min(items.length - 1, activeIdx + 1); }
    else if (e.key === "ArrowUp") { e.preventDefault(); activeIdx = Math.max(0, activeIdx - 1); }
    else if (e.key === "Enter" && items[activeIdx]) { e.preventDefault(); pick(items[activeIdx].href); }
  }
</script>

<svelte:window onkeydown={onKey} />

{#if open}
  <div
    class="cmd-backdrop"
    role="dialog"
    aria-modal="true"
    aria-label="Search"
    tabindex="-1"
    onclick={(e) => { if (e.target === e.currentTarget) open = false; }}
    onkeydown={(e) => { if (e.key === "Escape") open = false; }}
  >
    <div class="cmd-box">
      <div class="cmd-top">
        <svg class="ic" viewBox="0 0 16 16" style="color:var(--accent)"><circle cx="7.2" cy="7.2" r="4.6" /><path d="M10.7 10.7L14 14" /></svg>
        <input bind:this={inputEl} bind:value={query} placeholder="Jump to a song, screen, or view..." autocomplete="off" />
        <kbd>Esc</kbd>
      </div>
      <div class="cmd-list">
        {#each items as it, i (it.href + it.title)}
          <button type="button" class="cmd-item" class:on={i === activeIdx} onclick={() => pick(it.href)}>
            <span>{it.title}</span>
            <span class="mono muted" style="font-size:11.5px">{it.sub}</span>
          </button>
        {:else}
          <div class="muted" style="padding:14px;text-align:center">No matches</div>
        {/each}
      </div>
    </div>
  </div>
{/if}

<style>
  .cmd-backdrop { position: fixed; inset: 0; z-index: 85; display: flex; justify-content: center; align-items: flex-start; padding-top: 11vh; background: rgba(8, 9, 8, 0.76); backdrop-filter: blur(5px); }
  .cmd-box { width: min(560px, calc(100vw - 32px)); border: 1px solid var(--wire-2); border-radius: 18px; background: var(--surface); overflow: hidden; box-shadow: 0 24px 80px rgba(0, 0, 0, 0.72); animation: dlg 0.16s var(--ease); }
  .cmd-top { display: flex; align-items: center; gap: 10px; padding: 14px 16px; border-bottom: 1px solid var(--wire); }
  .cmd-top input { flex: 1; border: 0; outline: 0; background: transparent; font-size: 15px; color: var(--ink); }
  .cmd-list { max-height: 340px; overflow-y: auto; padding: 6px; display: grid; gap: 2px; }
  .cmd-item { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 9px 12px; border-radius: 9px; border: 0; background: transparent; color: var(--haze); text-align: left; width: 100%; }
  .cmd-item:hover, .cmd-item.on { background: var(--surface-2); color: var(--ink); }
</style>
