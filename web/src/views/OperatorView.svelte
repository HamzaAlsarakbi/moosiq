<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";
  import { createInvite, createReset, deleteSong, fetchOperator, revokeInvite } from "../lib/api";
  import type { OperatorOverview } from "../lib/types";

  let { onToast }: { onToast: (m: string) => void } = $props();

  let data = $state<OperatorOverview | null>(null);
  let err = $state("");
  let sortCol = $state<"username" | "songs" | "stored_bytes" | "practice_min" | "last_seen_at">("stored_bytes");
  let sortDir = $state<1 | -1>(-1);
  let inviteModal = $state(false);
  let inviteFor = $state("");
  let createdInviteUrl = $state("");

  async function reload() {
    try {
      data = await fetchOperator();
      err = "";
    } catch (e: any) {
      err = e?.message || "Could not load operator overview";
    }
  }

  $effect(() => {
    void reload();
  });

  function setSort(col: typeof sortCol) {
    if (sortCol === col) sortDir = sortDir === 1 ? -1 : 1;
    else { sortCol = col; sortDir = -1; }
  }

  const sortedUsers = $derived.by(() => {
    if (!data) return [];
    return [...data.users].sort((a, b) => {
      const v1 = a[sortCol];
      const v2 = b[sortCol];
      return (v1 < v2 ? -1 : v1 > v2 ? 1 : 0) * sortDir;
    });
  });

  function fmtBytes(n: number) {
    if (n < 1024) return `${n} B`;
    if (n < 1048576) return `${(n / 1024).toFixed(1)} KB`;
    if (n < 1073741824) return `${(n / 1048576).toFixed(1)} MB`;
    return `${(n / 1073741824).toFixed(1)} GB`;
  }

  function relTime(iso: string) {
    const diff = (Date.now() - new Date(iso).getTime()) / 1000;
    if (diff < 120) return "now";
    if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
    if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
    return `${Math.floor(diff / 86400)}d ago`;
  }

  async function submitInvite(e: Event) {
    e.preventDefault();
    try {
      const res = await createInvite(inviteFor.trim() || "Guest");
      createdInviteUrl = res.url;
      await reload();
    } catch (ex: any) {
      onToast(ex.message);
    }
  }

  async function doRevoke(code: string) {
    try {
      await revokeInvite(code);
      onToast("Invite revoked");
      await reload();
    } catch (ex: any) {
      onToast(ex.message);
    }
  }

  async function doReset(username: string) {
    try {
      const res = await createReset(username);
      await navigator.clipboard?.writeText(res.url);
      onToast(`Passkey reset link copied for ${username}`);
    } catch (ex: any) {
      onToast(ex.message);
    }
  }

  async function doDeleteSong(slug: string) {
    try {
      await deleteSong(slug);
      onToast(`Deleted ${slug}`);
      await reload();
    } catch (ex: any) {
      onToast(ex.message);
    }
  }
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Operator</h1>
      <InfoTip text="Invite-only multi-tenant control, live volume disk usage from statfs, and visibility into every song uploaded across all users." />
    </div>
    <button
      type="button"
      class="btn go"
      disabled={data?.demo}
      onclick={() => { inviteFor = ""; createdInviteUrl = ""; inviteModal = true; }}
    >
      <svg class="ic" viewBox="0 0 16 16"><path d="M8 3v10M3 8h10" /></svg>
      Invite someone
    </button>
  </div>

  {#if err}
    <div class="panel" style="margin-top:20px;color:var(--stop)">{err}</div>
  {:else if !data}
    <div class="panel muted" style="margin-top:20px">Loading operator overview...</div>
  {:else}
    {@const diskPct = data.disk.total_bytes ? Math.min(100, Math.round((data.disk.used_bytes / data.disk.total_bytes) * 100)) : 0}
    <div class="cols">
      <div>
        <div class="shelf" style="margin-top:0">
          <div class="tbl-head">
            <button type="button" class="sortb" class:on={sortCol === "username"} onclick={() => setSort("username")}>User</button>
            <button type="button" class="sortb" class:on={sortCol === "songs"} onclick={() => setSort("songs")}>Songs</button>
            <button type="button" class="sortb" class:on={sortCol === "stored_bytes"} onclick={() => setSort("stored_bytes")}>Storage</button>
            <button type="button" class="sortb" class:on={sortCol === "practice_min"} onclick={() => setSort("practice_min")}>Practice</button>
            <button type="button" class="sortb" class:on={sortCol === "last_seen_at"} onclick={() => setSort("last_seen_at")}>Last seen</button>
            <span>Action</span>
          </div>
          {#each sortedUsers as u (u.username)}
            <div class="tbl-row">
              <div style="display:flex;align-items:center;gap:9px">
                <span class="av" style="background:var(--rh)">{u.username[0]?.toUpperCase()}</span>
                <b>{u.username}</b>
                {#if u.operator}<span class="tag brass">Admin</span>{/if}
              </div>
              <div class="mono num">{u.songs}</div>
              <div class="mono num">{fmtBytes(u.stored_bytes)}</div>
              <div class="mono num muted">{Math.floor(u.practice_min / 60)}h {u.practice_min % 60}m</div>
              <div class="muted">{relTime(u.last_seen_at)}</div>
              <div>
                <button type="button" class="btn sm quiet" disabled={data.demo} onclick={() => doReset(u.username)}>Reset passkey</button>
              </div>
            </div>
          {/each}
        </div>

        <div class="shelf" style="margin-top:18px">
          <div class="fhead" style="cursor:default">
            <b>Every uploaded song ({data.songs.length})</b>
            <span class="spacer"></span>
            <span class="muted mono" style="font-size:11.5px">All tenants</span>
          </div>
          {#each data.songs as s (s.slug)}
            <div class="row">
              <div>
                <div class="song-title">
                  <a href={`#/play/${s.slug}?view=tiles`}>{s.title}</a>
                  <span class="tag">{s.source}</span>
                </div>
                <div class="song-sub">{s.owner} · {s.folder} · {s.bars} bars</div>
              </div>
              <div class="row-meta">{fmtBytes(s.size_bytes)}</div>
              <div class="row-meta">{Math.round(s.bpm)} BPM</div>
              <div class="row-actions">
                <a class="btn sm" href={`#/play/${s.slug}?view=tiles`}>Open</a>
                {#if !s.builtin}
                  <button type="button" class="btn sm quiet danger" disabled={data.demo} onclick={() => doDeleteSong(s.slug)}>Delete</button>
                {/if}
              </div>
            </div>
          {/each}
        </div>
      </div>

      <div>
        <div class="panel">
          <h2>Server &amp; storage</h2>
          <div class="meter" style="margin-top:12px">
            <div class="kv" style="padding-bottom:6px;border:0">
              <span class="k">Volume <span class="mono">/var/lib/moosiq</span></span>
              <b class="mono">{fmtBytes(data.disk.used_bytes)} / {fmtBytes(data.disk.total_bytes)}</b>
            </div>
            <div class="bar"><i style={`width:${Math.max(2, diskPct)}%`}></i></div>
            <div class="mrow"><span>Live filesystem telemetry</span><b>{diskPct}% used</b></div>
          </div>
          <div style="margin-top:14px">
            <div class="kv"><span class="k">Domain</span><span class="mono">{data.domain.replace(/^https?:\/\//, "")}</span></div>
            <div class="kv"><span class="k">Build</span><span class="mono">#{data.build.number} · {data.build.commit.slice(0, 7)}</span></div>
            <div class="kv"><span class="k">Mode</span><span class="mono">{data.demo ? "Public Demo (RO)" : "Invite-only"}</span></div>
          </div>
        </div>

        <div class="panel">
          <div style="display:flex;align-items:center;justify-content:space-between;margin-bottom:8px">
            <h2>Open invites</h2>
            <span class="mono muted" style="font-size:12px">{data.invites.length}</span>
          </div>
          {#each data.invites as inv (inv.code)}
            <div class="kv">
              <div>
                <div style="font-weight:500">{inv.for}</div>
                <div class="mono muted" style="font-size:11.5px">/invite/{inv.code}…</div>
              </div>
              <button type="button" class="btn sm quiet danger" disabled={data.demo} onclick={() => doRevoke(inv.code)}>Revoke</button>
            </div>
          {:else}
            <div class="muted" style="font-size:13px">No pending invites</div>
          {/each}
        </div>
      </div>
    </div>
  {/if}
</div>

{#if inviteModal}
  <div
    class="modal-backdrop"
    role="dialog"
    aria-modal="true"
    tabindex="-1"
    onclick={(e) => { if (e.target === e.currentTarget) inviteModal = false; }}
    onkeydown={(e) => { if (e.key === "Escape") inviteModal = false; }}
  >
    <div class="modal-card">
      <h2>Invite someone</h2>
      {#if !createdInviteUrl}
        <form onsubmit={submitInvite} style="margin-top:14px;display:grid;gap:12px">
          <div class="inp sm"><input bind:value={inviteFor} placeholder="Name or note (e.g. Kareem)" /></div>
          <div class="btns" style="justify-content:flex-end">
            <button type="button" class="btn quiet" onclick={() => (inviteModal = false)}>Cancel</button>
            <button type="submit" class="btn go">Create invite link</button>
          </div>
        </form>
      {:else}
        <div style="margin-top:14px;display:grid;gap:12px">
          <div class="inp sm"><input readonly value={createdInviteUrl} class="mono" style="font-size:12.5px" /></div>
          <div class="btns" style="justify-content:flex-end">
            <button type="button" class="btn" onclick={() => { navigator.clipboard?.writeText(createdInviteUrl); onToast("Invite link copied"); }}>Copy link</button>
            <button type="button" class="btn go" onclick={() => (inviteModal = false)}>Done</button>
          </div>
        </div>
      {/if}
    </div>
  </div>
{/if}
