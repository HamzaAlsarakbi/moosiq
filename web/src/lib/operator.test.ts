import assert from "node:assert/strict";
import test from "node:test";
import {
  getUserDeleteState,
  matchesDeleteConfirmation,
  summarizeUserDeletion
} from "./operator.ts";
import type { OperatorOverview } from "./types.ts";

test("getUserDeleteState enforces demo, system user, self, and sole operator guards", () => {
  const hamza = { username: "hamza", operator: true };
  const nadia = { username: "nadia", operator: true };
  const sara = { username: "sara", operator: false };
  const sys = { username: "moosiq", operator: false };

  assert.deepEqual(getUserDeleteState(sara, "hamza", 1, true), {
    allowed: false,
    reason: "Public demo is read-only"
  });
  assert.deepEqual(getUserDeleteState(sys, "hamza", 2, false), {
    allowed: false,
    reason: "System account cannot be deleted"
  });
  assert.deepEqual(getUserDeleteState(hamza, "hamza", 2, false), {
    allowed: false,
    reason: "You cannot delete your own account"
  });
  assert.deepEqual(getUserDeleteState(nadia, "hamza", 1, false), {
    allowed: false,
    reason: "Cannot delete the last operator"
  });
  assert.deepEqual(getUserDeleteState(nadia, "hamza", 2, false), {
    allowed: true,
    reason: ""
  });
  assert.deepEqual(getUserDeleteState(sara, "hamza", 1, false), {
    allowed: true,
    reason: ""
  });
});

test("summarizeUserDeletion counts owned non-builtin songs, shared recipients, practice, and open invites", () => {
  const target: OperatorOverview["users"][number] = {
    username: "sara",
    operator: true,
    songs: 2,
    stored_bytes: 335600,
    practice_min: 195,
    last_seen_at: "2026-12-20T12:00:00Z"
  };

  const songs: OperatorOverview["songs"] = [
    {
      slug: "moonlight-sonata-1",
      title: "Moonlight Sonata",
      artist: "Beethoven",
      folder: "Starter",
      instrument: "piano",
      owner: "sara",
      source: "Built-in",
      keySig: "C#m",
      bpm: 60,
      bars: 69,
      size_bytes: 99999,
      builtin: true,
      bestAcc: 0,
      shared_with: ["omar"],
      updated_at: "2026-12-01T00:00:00Z"
    },
    {
      slug: "sara-song-1",
      title: "Song 1",
      artist: "Sara",
      folder: "Covers",
      instrument: "piano",
      owner: "sara",
      source: "cli",
      keySig: "C",
      bpm: 100,
      bars: 32,
      size_bytes: 200000,
      builtin: false,
      bestAcc: 90,
      shared_with: ["omar", "hamza"],
      updated_at: "2026-12-10T00:00:00Z"
    },
    {
      slug: "sara-song-2",
      title: "Song 2",
      artist: "Sara",
      folder: "Covers",
      instrument: "piano",
      owner: "sara",
      source: "mcp",
      keySig: "G",
      bpm: 90,
      bars: 24,
      size_bytes: 135600,
      builtin: false,
      bestAcc: 85,
      shared_with: ["omar"],
      updated_at: "2026-12-12T00:00:00Z"
    },
    {
      slug: "omar-song",
      title: "Omar Song",
      artist: "Omar",
      folder: "Library",
      instrument: "oud",
      owner: "omar",
      source: "cli",
      keySig: "D",
      bpm: 110,
      bars: 16,
      size_bytes: 50000,
      builtin: false,
      bestAcc: 80,
      shared_with: ["sara"],
      updated_at: "2026-12-15T00:00:00Z"
    }
  ];

  const invites: OperatorOverview["invites"] = [
    {
      code: "aaaa1111",
      for: "Kareem",
      operator: false,
      inviter: "sara",
      created_at: "2026-12-19T00:00:00Z",
      expires_at: "2026-12-26T00:00:00Z"
    },
    {
      code: "bbbb2222",
      for: "Layla",
      operator: false,
      inviter: "sara",
      created_at: "2026-12-19T00:00:00Z",
      expires_at: "2026-12-26T00:00:00Z"
    },
    {
      code: "cccc3333",
      for: "Youssef",
      operator: false,
      inviter: "hamza",
      created_at: "2026-12-19T00:00:00Z",
      expires_at: "2026-12-26T00:00:00Z"
    }
  ];

  assert.deepEqual(summarizeUserDeletion(target, songs, invites), {
    songCount: 2,
    storedBytes: 335600,
    sharedSongCount: 2,
    sharedRecipients: ["hamza", "omar"],
    practiceMin: 195,
    openInviteCount: 2
  });

  assert.deepEqual(
    summarizeUserDeletion(
      { username: "tarek", operator: false, songs: 0, stored_bytes: 0, practice_min: 45, last_seen_at: "2026-12-20T12:00:00Z" },
      songs,
      invites
    ),
    {
      songCount: 0,
      storedBytes: 0,
      sharedSongCount: 0,
      sharedRecipients: [],
      practiceMin: 45,
      openInviteCount: 0
    }
  );
});

test("matchesDeleteConfirmation matches exact, trimmed, case-insensitive username", () => {
  assert.equal(matchesDeleteConfirmation("sara", "sara"), true);
  assert.equal(matchesDeleteConfirmation("  SARA  ", "sara"), true);
  assert.equal(matchesDeleteConfirmation("sar", "sara"), false);
  assert.equal(matchesDeleteConfirmation("sara2", "sara"), false);
  assert.equal(matchesDeleteConfirmation("", "sara"), false);
});
