<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";
  import { fetchHistory } from "../lib/api";
  import type { HistorySummary } from "../lib/types";

  let data = $state<HistorySummary | null>(null);
  let err = $state("");

  $effect(() => {
    fetchHistory()
      .then((h) => { data = h; })
      .catch((e) => { err = e.message; });
  });

  function heatLevel(min: number) {
    if (min <= 0) return "";
    if (min < 15) return "l1";
    if (min < 30) return "l2";
    if (min < 45) return "l3";
    return "l4";
  }

  function relTime(iso: string) {
    const diff = (Date.now() - new Date(iso).getTime()) / 1000;
    if (diff < 120) return "just now";
    if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
    if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
    return `${Math.floor(diff / 86400)}d ago`;
  }

  const weeks = $derived.by(() => {
    if (!data) return [];
    const out: { date: string; min: number }[][] = [];
    for (let w = 0; w < 12; w++) {
      out.push(data.heatmap.slice(w * 7, w * 7 + 7));
    }
    return out;
  });
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>History</h1>
      <InfoTip text="Tracks daily practice minutes, per-song mastery across right hand, left hand, both hands, and pedalling, plus every completed session." />
    </div>
  </div>

  {#if err}
    <div class="panel" style="margin-top:20px;color:var(--stop)">{err}</div>
  {:else if !data}
    <div class="panel muted" style="margin-top:20px">Loading practice history...</div>
  {:else}
    <div class="grid3">
      <div class="stat-card">
        <div class="eyebrow">Practice streak</div>
        <div class="stat-val" style="color:var(--accent-hi)">{data.streak_days} {data.streak_days === 1 ? "day" : "days"}</div>
        <div class="stat-note">{data.today_min} min today</div>
      </div>
      <div class="stat-card">
        <div class="eyebrow">Average accuracy</div>
        <div class="stat-val" style="color:var(--go)">{data.avg_accuracy}%</div>
        <div class="stat-note">Across {data.sessions.length} logged runs</div>
      </div>
      <div class="stat-card">
        <div class="eyebrow">Total practice</div>
        <div class="stat-val">{Math.floor(data.total_min / 60)}h {data.total_min % 60}m</div>
        <div class="stat-note">Recorded sessions</div>
      </div>
    </div>

    <div class="grid2">
      <div class="panel">
        <div style="display:flex;align-items:center;justify-content:space-between">
          <h2>Practice consistency (12 weeks)</h2>
          <span class="mono muted" style="font-size:11.5px">Hover any day</span>
        </div>
        <div class="hm-wrap">
          <div class="hm-grid">
            {#each weeks as col, wi (wi)}
              <div class="hm-col">
                {#each col as cell (cell.date)}
                  <div class={`hm-cell ${heatLevel(cell.min)}`} title={`${cell.date}: ${cell.min} min practiced`}></div>
                {/each}
              </div>
            {/each}
          </div>
          <div class="hm-foot">
            <span>12 weeks ago</span>
            <span style="display:inline-flex;align-items:center;gap:5px">
              Less
              <i class="hm-cell" style="width:11px;height:11px;display:inline-block"></i>
              <i class="hm-cell l1" style="width:11px;height:11px;display:inline-block"></i>
              <i class="hm-cell l2" style="width:11px;height:11px;display:inline-block"></i>
              <i class="hm-cell l4" style="width:11px;height:11px;display:inline-block"></i>
              More
            </span>
            <span>Today</span>
          </div>
        </div>
      </div>

      <div class="panel">
        <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:6px">
          <h2>Song mastery breakdown</h2>
          <span class="mono muted" style="font-size:11.5px">Best clean runs</span>
        </div>
        {#each data.mastery as m (m.slug)}
          {@const isOudOnly = (m.oud ?? 0) > 0 && m.rh === 0 && m.lh === 0 && m.both === 0 && m.pedal === 0}
          <div class="mastery-row">
            <div class="mastery-top">
              <a href={isOudOnly ? `#/play/${m.slug}?view=split` : `#/play/${m.slug}?view=tiles`} style="font-weight:600">{m.title}</a>
              <span class="mono" style="color:var(--go);font-size:12.5px">{m.topSpeed || 100}% BPM</span>
            </div>
            <div class="mastery-pills">
              {#if (m.oud ?? 0) > 0}
                <span class="mpill" style="border-color:rgba(224,123,83,.45)">Oud <b>{m.oud}%</b></span>
              {/if}
              {#if !isOudOnly}
                <span class="mpill">RH <b>{m.rh}%</b></span>
                <span class="mpill">LH <b>{m.lh}%</b></span>
                <span class="mpill">Both <b>{m.both}%</b></span>
                <span class="mpill" style="border-color:rgba(217,155,78,.35)">Pedal <b>{m.pedal}%</b></span>
              {/if}
            </div>
          </div>
        {:else}
          <div class="muted" style="padding:18px 0;font-size:13px">Finish a Train run to populate mastery metrics.</div>
        {/each}
      </div>
    </div>

    <div class="shelf" style="margin-top:18px">
      <div class="fhead" style="cursor:default"><b>Recent sessions</b></div>
      {#each data.sessions as h (h.id)}
        <div class="row">
          <div>
            <div class="song-title">
              <a href={h.hand === "Oud" ? `#/play/${h.slug}?view=split` : `#/play/${h.slug}?view=tiles`}>{h.song}</a>
              <span class="tag">{h.mode}</span>
            </div>
            <div class="song-sub">{h.inst} · {h.hand}{h.pedal ? " + Pedal" : ""} · {h.speed}% speed</div>
          </div>
          <div class="row-meta">{h.notes_hit}/{h.notes_total}</div>
          <div class="row-acc">
            <span style="color:var(--go)">{h.acc}%</span>
            <span class="mini-bar"><i style={`width:${h.acc}%`}></i></span>
          </div>
          <div class="row-meta" style="text-align:right">{relTime(h.created_at)}</div>
        </div>
      {:else}
        <div class="muted" style="padding:20px;font-size:13px">No sessions logged yet.</div>
      {/each}
    </div>
  {/if}
</div>
