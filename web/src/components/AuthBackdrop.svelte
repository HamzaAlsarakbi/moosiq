<script lang="ts">
  import { onMount } from "svelte";

  let canvas: HTMLCanvasElement;

  onMount(() => {
    const ctx = canvas.getContext("2d");
    if (!ctx) return;
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const palette = ["#3fb998", "#d99b4e", "#e07b53", "#f4efe6"];
    const glyphs = ["♪", "♫", "♩"];
    const lanes = 28;
    const drops = Array.from({ length: 34 }, (_, i) => ({
      lane: Math.floor(Math.random() * lanes),
      y: Math.random(),
      len: 0.045 + Math.random() * 0.085,
      speed: 0.028 + Math.random() * 0.042,
      alpha: 0.09 + Math.random() * 0.16,
      color: palette[i % palette.length],
      glyph: i % 5 === 0 ? glyphs[i % glyphs.length] : ""
    }));

    let w = 0;
    let h = 0;
    let frame = 0;
    let last = performance.now();

    function drawFrame(dt: number) {
      if (!ctx || !w || !h) return;
      ctx.clearRect(0, 0, w, h);
      const lw = w / lanes;
      ctx.strokeStyle = "rgba(236,224,200,0.032)";
      ctx.lineWidth = 1;
      for (let i = 1; i < lanes; i++) {
        const x = Math.round(i * lw) + 0.5;
        ctx.beginPath();
        ctx.moveTo(x, 0);
        ctx.lineTo(x, h);
        ctx.stroke();
      }
      for (const d of drops) {
        d.y += d.speed * dt;
        if (d.y - d.len > 1.05) {
          d.y = -0.05 - Math.random() * 0.2;
          d.lane = Math.floor(Math.random() * lanes);
        }
        const x = d.lane * lw + lw * 0.22;
        const bw = Math.max(4, lw * 0.56);
        const py = d.y * h;
        const bh = d.len * h;
        const edgeFade = Math.min(1, Math.max(0, Math.min(py / (h * 0.16), (h - (py - bh)) / (h * 0.18))));
        const a = d.alpha * edgeFade;
        if (a <= 0.004) continue;
        if (d.glyph) {
          ctx.save();
          ctx.globalAlpha = a * 1.45;
          ctx.fillStyle = d.color;
          ctx.font = "500 17px Georgia, serif";
          ctx.textAlign = "center";
          ctx.fillText(d.glyph, x + bw / 2, py);
          ctx.restore();
        } else {
          const grad = ctx.createLinearGradient(0, py - bh, 0, py);
          grad.addColorStop(0, "transparent");
          grad.addColorStop(0.5, d.color);
          grad.addColorStop(1, d.color);
          ctx.save();
          ctx.globalAlpha = a;
          ctx.fillStyle = grad;
          ctx.beginPath();
          ctx.roundRect(x, py - bh, bw, bh, 4);
          ctx.fill();
          ctx.restore();
        }
      }
    }

    function resize() {
      const ratio = window.devicePixelRatio || 1;
      w = canvas.clientWidth;
      h = canvas.clientHeight;
      if (!w || !h) return;
      canvas.width = Math.round(w * ratio);
      canvas.height = Math.round(h * ratio);
      ctx?.setTransform(ratio, 0, 0, ratio, 0, 0);
      drawFrame(0);
    }

    function tick(now: number) {
      const dt = Math.min((now - last) / 1000, 0.05);
      last = now;
      drawFrame(dt);
      frame = requestAnimationFrame(tick);
    }

    const ro = new ResizeObserver(resize);
    ro.observe(canvas);
    resize();
    if (!reduced) frame = requestAnimationFrame(tick);

    return () => {
      cancelAnimationFrame(frame);
      ro.disconnect();
    };
  });
</script>

<div class="auth-aura" aria-hidden="true"></div>
<canvas bind:this={canvas} class="auth-rain" aria-hidden="true"></canvas>

<style>
  .auth-aura { position: absolute; inset: -18%; pointer-events: none; z-index: 0; }
  .auth-aura::before, .auth-aura::after { content: ""; position: absolute; border-radius: 50%; filter: blur(70px); }
  .auth-aura::before { width: 54vmax; height: 42vmax; top: 6%; left: 8%; background: radial-gradient(circle, rgba(63, 185, 152, 0.18), transparent 68%); animation: breathA 9s ease-in-out infinite; }
  .auth-aura::after { width: 50vmax; height: 40vmax; bottom: 4%; right: 6%; background: radial-gradient(circle, rgba(217, 155, 78, 0.16), transparent 68%); animation: breathB 11s ease-in-out infinite; }
  .auth-rain { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; z-index: 1; }
</style>
