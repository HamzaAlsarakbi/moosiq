<script lang="ts">
  let { animated = false, size = 32 }: { animated?: boolean; size?: number } = $props();
  const gid = $derived(animated ? "moosiq-grad-anim" : "moosiq-grad-nav");
</script>

<svg
  class={animated ? "logo-anim" : "logo-static"}
  width={size}
  height={size}
  viewBox="0 0 48 48"
  aria-hidden="true"
>
  <defs>
    <linearGradient id={gid} x1="4" y1="4" x2="44" y2="44" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#3fb998" />
      <stop offset=".55" stop-color="#d99b4e" />
      <stop offset="1" stop-color="#e07b53" />
    </linearGradient>
  </defs>
  <circle
    class={animated ? "a-ring" : ""}
    cx="24"
    cy="24"
    r="19.5"
    fill="none"
    stroke={`url(#${gid})`}
    stroke-width="3.2"
    stroke-dasharray="108 16"
    stroke-linecap="round"
    transform="rotate(-35 24 24)"
  />
  <circle
    class={animated ? "a-inner" : ""}
    cx="24"
    cy="24"
    r="12.5"
    fill="rgba(217,155,78,0.08)"
    stroke="rgba(244,239,230,0.22)"
    stroke-width="1.2"
  />
  <rect class={animated ? "a-bar" : ""} style="--bi:0" x="14.5" y="19" width="3.2" height="12" rx="1.6" fill="#3fb998" />
  <rect class={animated ? "a-bar" : ""} style="--bi:1" x="20.1" y="14" width="3.2" height="20" rx="1.6" fill="#f4efe6" />
  <rect class={animated ? "a-bar" : ""} style="--bi:2" x="25.7" y="17" width="3.2" height="15" rx="1.6" fill="#d99b4e" />
  <rect class={animated ? "a-bar" : ""} style="--bi:3" x="31.3" y="21" width="3.2" height="9" rx="1.6" fill="#e07b53" />
</svg>

<style>
  .logo-anim { margin: 0 auto 2px; overflow: visible; }
  .a-ring { stroke-dashoffset: 0; animation: ringDraw 0.8s var(--ease) 0.06s both; }
  .a-inner { transform-origin: 24px 24px; animation: rosetteIn 0.45s var(--ease) 0.28s both; }
  .a-bar {
    transform-origin: center 25px;
    transform-box: fill-box;
    animation:
      barPop 0.42s var(--ease) calc(0.34s + var(--bi) * 75ms) both,
      barHum 3.4s ease-in-out calc(1.1s + var(--bi) * 320ms) infinite;
  }
</style>
