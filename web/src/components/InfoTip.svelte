<script lang="ts">
  let { text }: { text: string } = $props();
  let open = $state(false);
  let rootEl: HTMLDivElement;

  function onWindowClick(e: MouseEvent) {
    if (open && rootEl && !rootEl.contains(e.target as Node)) open = false;
  }
</script>

<svelte:window onclick={onWindowClick} />

<div class="info-tip" bind:this={rootEl}>
  <button
    type="button"
    class="info-btn"
    aria-label="About this page"
    aria-expanded={open}
    onclick={() => (open = !open)}
  >
    <svg class="ic" viewBox="0 0 16 16" aria-hidden="true">
      <circle cx="8" cy="8" r="6.2" />
      <path d="M8 7.2v3.6M8 5h.01" />
    </svg>
  </button>
  {#if open}
    <div class="info-pop" role="tooltip">{text}</div>
  {/if}
</div>

<style>
  .info-tip { position: relative; z-index: 40; display: inline-flex; align-items: center; }
  .info-btn {
    width: 24px; height: 24px; border-radius: 50%;
    border: 1px solid var(--wire-2); background: var(--surface); color: var(--mist);
    display: inline-grid; place-items: center; padding: 0;
    transition: color 0.15s, border-color 0.15s, background 0.15s;
  }
  .info-btn:hover, .info-btn[aria-expanded="true"] {
    color: var(--accent-hi); border-color: rgba(217, 155, 78, 0.5); background: var(--surface-2);
  }
  .info-btn .ic { width: 13px; height: 13px; }
  .info-pop {
    position: absolute; left: 0; top: calc(100% + 8px); z-index: 60;
    width: min(340px, calc(100vw - 48px)); padding: 12px 14px;
    border-radius: 12px; border: 1px solid var(--wire-2); background: var(--surface-2);
    color: var(--haze); font-size: 13px; line-height: 1.5;
    box-shadow: 0 18px 46px rgba(0, 0, 0, 0.72); animation: dlg 0.15s var(--ease);
  }
</style>
