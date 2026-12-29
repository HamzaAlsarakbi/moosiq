import type {
  DeviceItem,
  HistorySummary,
  OperatorOverview,
  PasskeyItem,
  SongPayload,
  SongSummary,
  User
} from "./types";

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", ...(init?.headers || {}) },
    ...init
  });
  const text = await res.text();
  let data: any = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = null;
  }
  if (!res.ok) {
    throw new Error(data?.message || `HTTP ${res.status}`);
  }
  return data as T;
}

// Base64URL helpers for WebAuthn ArrayBuffer conversion
function b64uToBuf(str: string): ArrayBuffer {
  const pad = "=".repeat((4 - (str.length % 4)) % 4);
  const b64 = (str + pad).replace(/-/g, "+").replace(/_/g, "/");
  const bin = atob(b64);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes.buffer;
}

function bufToB64u(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let bin = "";
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function prepareCreation(opts: any): PublicKeyCredentialCreationOptions {
  const pk = opts.publicKey;
  return {
    ...pk,
    challenge: b64uToBuf(pk.challenge),
    user: { ...pk.user, id: b64uToBuf(pk.user.id) },
    excludeCredentials: (pk.excludeCredentials || []).map((c: any) => ({ ...c, id: b64uToBuf(c.id) }))
  };
}

function prepareRequest(opts: any): PublicKeyCredentialRequestOptions {
  const pk = opts.publicKey;
  return {
    ...pk,
    challenge: b64uToBuf(pk.challenge),
    allowCredentials: (pk.allowCredentials || []).map((c: any) => ({ ...c, id: b64uToBuf(c.id) }))
  };
}

function serializeAttestation(cred: PublicKeyCredential) {
  const resp = cred.response as AuthenticatorAttestationResponse;
  return {
    id: cred.id,
    rawId: bufToB64u(cred.rawId),
    type: cred.type,
    response: {
      attestationObject: bufToB64u(resp.attestationObject),
      clientDataJSON: bufToB64u(resp.clientDataJSON)
    }
  };
}

function serializeAssertion(cred: PublicKeyCredential) {
  const resp = cred.response as AuthenticatorAssertionResponse;
  return {
    id: cred.id,
    rawId: bufToB64u(cred.rawId),
    type: cred.type,
    response: {
      authenticatorData: bufToB64u(resp.authenticatorData),
      clientDataJSON: bufToB64u(resp.clientDataJSON),
      signature: bufToB64u(resp.signature),
      userHandle: resp.userHandle ? bufToB64u(resp.userHandle) : null
    }
  };
}

export async function getMe(): Promise<{ user: User; demo: boolean; public_url: string } | null> {
  const res = await fetch("/api/me", { credentials: "same-origin" });
  if (res.status === 401) return null;
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function loginWithPasskey(): Promise<User> {
  const opts = await req<any>("/api/auth/login/begin", { method: "POST" });
  const cred = (await navigator.credentials.get({ publicKey: prepareRequest(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new Error("Passkey sign-in cancelled");
  const res = await req<{ user: User }>("/api/auth/login/finish", {
    method: "POST",
    body: JSON.stringify(serializeAssertion(cred))
  });
  return res.user;
}

export async function logout(): Promise<void> {
  await req("/api/auth/logout", { method: "POST" });
}

export async function getInviteInfo(code: string) {
  return req<{ valid: boolean; inviter?: string; for?: string; operator?: boolean }>(`/api/invites/${encodeURIComponent(code)}`);
}

export async function acceptInviteWithPasskey(code: string, username: string): Promise<User> {
  const opts = await req<any>(`/api/invites/${encodeURIComponent(code)}/begin`, {
    method: "POST",
    body: JSON.stringify({ username })
  });
  const cred = (await navigator.credentials.create({ publicKey: prepareCreation(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new Error("Passkey creation cancelled");
  const res = await req<{ user: User }>(`/api/invites/${encodeURIComponent(code)}/finish`, {
    method: "POST",
    body: JSON.stringify(serializeAttestation(cred))
  });
  return res.user;
}

export async function getResetInfo(code: string) {
  return req<{ valid: boolean; username?: string }>(`/api/resets/${encodeURIComponent(code)}`);
}

export async function finishResetWithPasskey(code: string): Promise<User> {
  const opts = await req<any>(`/api/resets/${encodeURIComponent(code)}/begin`, { method: "POST" });
  const cred = (await navigator.credentials.create({ publicKey: prepareCreation(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new Error("Passkey creation cancelled");
  const res = await req<{ user: User }>(`/api/resets/${encodeURIComponent(code)}/finish`, {
    method: "POST",
    body: JSON.stringify(serializeAttestation(cred))
  });
  return res.user;
}

export async function addPasskey(): Promise<void> {
  const opts = await req<any>("/api/me/passkeys/begin", { method: "POST" });
  const cred = (await navigator.credentials.create({ publicKey: prepareCreation(opts) })) as PublicKeyCredential | null;
  if (!cred) throw new Error("Cancelled");
  await req("/api/me/passkeys/finish", { method: "POST", body: JSON.stringify(serializeAttestation(cred)) });
}

export const listPasskeys = () => req<PasskeyItem[]>("/api/me/passkeys");
export const deletePasskey = (id: string) => req(`/api/me/passkeys/${encodeURIComponent(id)}`, { method: "DELETE" });
export const listDevices = () => req<DeviceItem[]>("/api/me/devices");
export const deleteDevice = (id: string) => req(`/api/me/devices/${encodeURIComponent(id)}`, { method: "DELETE" });
export const approveCLI = (code: string) => req("/api/cli/approve", { method: "POST", body: JSON.stringify({ code }) });

export const listSongs = (scope = "mine") => req<SongSummary[]>(`/api/songs?scope=${encodeURIComponent(scope)}`);

export async function fetchSong(slug: string): Promise<SongPayload> {
  const raw = await req<any>(`/api/songs/${encodeURIComponent(slug)}`);
  const notes = (raw.notes || []).map((tuple: any[], i: number) => ({
    id: i,
    start: Number(tuple[0]),
    dur: Number(tuple[1]),
    midi: Number(tuple[2]),
    hand: tuple[3] === 1 || tuple[3] === "R" ? "R" : "L",
    vel: Number(tuple[4] ?? 84),
    sp: String(tuple[5] ?? ""),
    course: tuple[6] !== undefined && tuple[6] !== null ? Number(tuple[6]) : undefined,
    hit: false,
    played: false
  }));
  return {
    slug: raw.slug,
    title: raw.title,
    artist: raw.artist || "",
    folder: raw.folder || "Library",
    instrument: raw.instrument || "piano",
    source: raw.source || "",
    keySig: raw.keySig || "",
    vfKey: raw.vfKey || "",
    timeSig: raw.timeSig || "4/4",
    timeSigMap: raw.timeSigMap,
    keySigMap: raw.keySigMap,
    maqam: raw.maqam || undefined,
    bpm: Number(raw.bpm || 90),
    tempoMap: raw.tempoMap,
    dynamics: raw.dynamics || [],
    bars: Number(raw.bars || 8),
    chords: raw.chords || [],
    pedals: raw.pedals || [],
    notes
  };
}

export const deleteSong = (slug: string) => req(`/api/songs/${encodeURIComponent(slug)}`, { method: "DELETE" });
export const fetchHistory = () => req<HistorySummary>("/api/history");
export const logPractice = (payload: Record<string, unknown>) => req("/api/history", { method: "POST", body: JSON.stringify(payload) });

export const fetchOperator = () => req<OperatorOverview>("/api/operator/overview");
export const createInvite = (forName: string) =>
  req<{ url: string; code: string; expires: string }>("/api/operator/invites", {
    method: "POST",
    body: JSON.stringify({ for: forName })
  });
export const revokeInvite = (preview: string) => req(`/api/operator/invites/${encodeURIComponent(preview)}`, { method: "DELETE" });
export const createReset = (username: string) =>
  req<{ url: string; expires: string }>("/api/operator/resets", {
    method: "POST",
    body: JSON.stringify({ username })
  });
export const deleteUser = (username: string, opts?: { transferSongs?: boolean }) =>
  req<{
    ok: boolean;
    username: string;
    songs_deleted: number;
    songs_transferred: number;
    invites_revoked: number;
  }>(`/api/operator/users/${encodeURIComponent(username)}${opts?.transferSongs ? "?songs=transfer" : ""}`, {
    method: "DELETE"
  });
