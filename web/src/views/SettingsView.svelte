<script lang="ts">
  import InfoTip from "../components/InfoTip.svelte";
  import { addPasskey, deleteDevice, deletePasskey, listDevices, listPasskeys } from "../lib/api";
  import type { DeviceItem, PasskeyItem } from "../lib/types";

  let { publicUrl, demo, onToast }: { publicUrl: string; demo: boolean; onToast: (m: string) => void } = $props();

  let passkeys = $state<PasskeyItem[]>([]);
  let devices = $state<DeviceItem[]>([]);
  let copied = $state(false);

  const setupPrompt = $derived(
    `Set up moosiq (${publicUrl}) on this machine:\n` +
      `1. Install the moosiq CLI/MCP binary and the local MP3-to-piano transcription skill from the moosiq repository.\n` +
      `2. Run \`moosiq login --url ${publicUrl}\` and guide me through approving the device code in my browser.\n` +
      `3. Register \`moosiq mcp\` as a stdio MCP server so you can call \`upload_song\`, \`list_songs\`, \`share_song\`, and \`delete_song\`.\n` +
      `4. Confirm the connection by listing my songs, then wait for my MP3 file to transcribe, preview, and upload.`
  );

  async function reload() {
    try {
      [passkeys, devices] = await Promise.all([listPasskeys(), listDevices()]);
    } catch (e: any) {
      onToast(e?.message || "Failed to load settings");
    }
  }

  $effect(() => {
    void reload();
  });

  async function doAddPasskey() {
    try {
      await addPasskey();
      onToast("Passkey added");
      await reload();
    } catch (e: any) {
      onToast(e?.message || "Could not add passkey");
    }
  }

  async function doRemovePasskey(id: string) {
    try {
      await deletePasskey(id);
      onToast("Passkey removed");
      await reload();
    } catch (e: any) {
      onToast(e?.message || "Could not remove passkey");
    }
  }

  async function doRevokeDevice(id: string) {
    try {
      await deleteDevice(id);
      onToast("Device token revoked");
      await reload();
    } catch (e: any) {
      onToast(e?.message || "Could not revoke device");
    }
  }

  async function copyPrompt() {
    await navigator.clipboard?.writeText(setupPrompt);
    copied = true;
    onToast("Setup prompt copied");
    setTimeout(() => (copied = false), 1600);
  }
</script>

<div class="wrap">
  <div class="head">
    <div class="h1-row">
      <h1>Passkeys &amp; MCP</h1>
      <InfoTip text="Manage WebAuthn passkeys across your devices and copy a setup prompt to connect your AI assistant to moosiq via MCP." />
    </div>
  </div>

  <div class="cols">
    <div>
      <div class="panel">
        <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px">
          <h2>Passkeys</h2>
          <button type="button" class="btn sm go" disabled={demo} onclick={doAddPasskey}>Add passkey</button>
        </div>
        {#each passkeys as p (p.id)}
          <div class="kv">
            <div>
              <div style="font-weight:500">{p.name}</div>
              <div class="muted" style="font-size:12px">Added {new Date(p.created_at).toLocaleDateString()}</div>
            </div>
            <button type="button" class="btn sm quiet danger" disabled={demo || passkeys.length <= 1} onclick={() => doRemovePasskey(p.id)}>
              Remove
            </button>
          </div>
        {/each}
      </div>

      <div class="panel">
        <div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px">
          <h2>Connected MCP &amp; CLI tokens</h2>
        </div>
        {#each devices as d (d.id)}
          <div class="kv">
            <div>
              <div style="font-weight:500" class="mono">{d.name}</div>
              <div class="muted" style="font-size:12px">{d.last_action || "Connected"}</div>
            </div>
            <button type="button" class="btn sm quiet danger" disabled={demo} onclick={() => doRevokeDevice(d.id)}>Revoke</button>
          </div>
        {:else}
          <div class="muted" style="font-size:13px">No CLI or MCP devices paired yet.</div>
        {/each}
      </div>
    </div>

    <div>
      <div class="panel">
        <h2>Connect your AI assistant</h2>
        <p class="muted" style="font-size:13px;margin:8px 0 0">
          Paste this into BB, Claude Code, Codex, or T3 Code to install the moosiq skill, authenticate, transcribe MP3s, and upload songs.
        </p>
        <div class="prompt-box">{setupPrompt}</div>
        <button type="button" class="btn go" style="width:100%;margin-top:12px" onclick={copyPrompt}>
          {copied ? "Copied prompt" : "Copy prompt"}
        </button>
      </div>
    </div>
  </div>
</div>
