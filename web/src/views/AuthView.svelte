<script lang="ts">
  import Logo from "../components/Logo.svelte";
  import AuthBackdrop from "../components/AuthBackdrop.svelte";
  import {
    acceptInviteWithPasskey,
    approveCLI,
    finishResetWithPasskey,
    getInviteInfo,
    getResetInfo,
    loginWithPasskey
  } from "../lib/api";
  import type { User } from "../lib/types";

  let {
    mode = "login",
    code = "",
    onAuthed,
    onToast
  }: {
    mode: "login" | "invite" | "reset" | "cli";
    code?: string;
    onAuthed: (u: User) => void;
    onToast: (msg: string) => void;
  } = $props();

  let busy = $state(false);
  let errMsg = $state("");
  let username = $state("");
  let inviteMeta = $state<{ valid: boolean; inviter?: string; for?: string; operator?: boolean } | null>(null);
  let resetMeta = $state<{ valid: boolean; username?: string } | null>(null);
  let cliApproved = $state(false);

  $effect(() => {
    errMsg = "";
    if (mode === "invite" && code) {
      getInviteInfo(code).then((r) => {
        inviteMeta = r;
        if (r.for && !username) username = r.for.toLowerCase().replace(/[^a-z0-9_-]/g, "");
      }).catch(() => { inviteMeta = { valid: false }; });
    } else if (mode === "reset" && code) {
      getResetInfo(code).then((r) => { resetMeta = r; }).catch(() => { resetMeta = { valid: false }; });
    }
  });

  async function doLogin() {
    busy = true;
    errMsg = "";
    try {
      const u = await loginWithPasskey();
      onAuthed(u);
    } catch (e: any) {
      errMsg = e?.message || "Passkey login failed";
    } finally {
      busy = false;
    }
  }

  async function doInvite(e: Event) {
    e.preventDefault();
    if (!username.trim()) return;
    busy = true;
    errMsg = "";
    try {
      const u = await acceptInviteWithPasskey(code, username.trim());
      onAuthed(u);
    } catch (e: any) {
      errMsg = e?.message || "Could not create passkey";
    } finally {
      busy = false;
    }
  }

  async function doReset() {
    busy = true;
    errMsg = "";
    try {
      const u = await finishResetWithPasskey(code);
      onAuthed(u);
    } catch (e: any) {
      errMsg = e?.message || "Could not reset passkey";
    } finally {
      busy = false;
    }
  }

  async function doApproveCLI() {
    busy = true;
    errMsg = "";
    try {
      await approveCLI(code);
      cliApproved = true;
      onToast("CLI device approved");
    } catch (e: any) {
      errMsg = e?.message || "Invalid or expired code";
    } finally {
      busy = false;
    }
  }
</script>

<div class="auth-page">
  <AuthBackdrop />
  <div class="auth">
    <Logo animated={true} size={62} />

    {#if mode === "login"}
      <h1>Sign in to moosiq</h1>
      {#if errMsg}<div class="tag red" style="justify-content:center;padding:6px 10px">{errMsg}</div>{/if}
      <button type="button" class="btn go big" disabled={busy} onclick={doLogin}>
        <svg class="ic" viewBox="0 0 16 16"><circle cx="5.4" cy="8" r="3" /><path d="M8.4 8H14M11.6 8v2.2M13.6 8v1.6" /></svg>
        {busy ? "Waiting for passkey..." : "Continue with passkey"}
      </button>

    {:else if mode === "invite"}
      {#if inviteMeta && !inviteMeta.valid}
        <h1>Invite expired</h1>
        <a class="btn big" href="#/login">Back to sign in</a>
      {:else}
        {#if inviteMeta?.inviter}
          <span class="tag brass" style="margin:0 auto">Invited by {inviteMeta.inviter}</span>
        {/if}
        <h1>Claim your account</h1>
        <form onsubmit={doInvite} style="display:grid;gap:14px">
          <div class="inp">
            <input bind:value={username} placeholder="Choose a username" autocomplete="username" required />
          </div>
          {#if errMsg}<div class="tag red" style="justify-content:center;padding:6px 10px">{errMsg}</div>{/if}
          <button type="submit" class="btn go big" disabled={busy}>
            <svg class="ic" viewBox="0 0 16 16"><circle cx="5.4" cy="8" r="3" /><path d="M8.4 8H14M11.6 8v2.2M13.6 8v1.6" /></svg>
            {busy ? "Creating passkey..." : "Create passkey & enter"}
          </button>
        </form>
      {/if}

    {:else if mode === "reset"}
      {#if resetMeta && !resetMeta.valid}
        <h1>Reset link expired</h1>
        <a class="btn big" href="#/login">Back to sign in</a>
      {:else}
        <h1>Add passkey{resetMeta?.username ? ` for ${resetMeta.username}` : ""}</h1>
        {#if errMsg}<div class="tag red" style="justify-content:center;padding:6px 10px">{errMsg}</div>{/if}
        <button type="button" class="btn go big" disabled={busy} onclick={doReset}>
          {busy ? "Creating passkey..." : "Create new passkey"}
        </button>
      {/if}

    {:else if mode === "cli"}
      <h1>Approve CLI device</h1>
      <div class="mono" style="font-size:22px;letter-spacing:0.12em;color:var(--accent-hi)">{code}</div>
      {#if errMsg}<div class="tag red" style="justify-content:center;padding:6px 10px">{errMsg}</div>{/if}
      {#if cliApproved}
        <div class="tag go" style="justify-content:center;padding:8px 12px">Approved · Return to your terminal</div>
        <a class="btn big" href="#/">Open Songs</a>
      {:else}
        <button type="button" class="btn go big" disabled={busy} onclick={doApproveCLI}>
          {busy ? "Approving..." : "Approve device"}
        </button>
      {/if}
    {/if}
  </div>
</div>
