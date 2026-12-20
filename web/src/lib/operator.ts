import type { OperatorOverview } from "./types.ts";

export interface UserDeleteState {
  allowed: boolean;
  reason: string;
}

export interface UserDeletionSummary {
  songCount: number;
  storedBytes: number;
  sharedSongCount: number;
  sharedRecipients: string[];
  practiceMin: number;
  openInviteCount: number;
}

export function getUserDeleteState(
  target: Pick<OperatorOverview["users"][number], "username" | "operator">,
  currentUsername: string,
  operatorCount: number,
  demo: boolean
): UserDeleteState {
  if (demo) {
    return { allowed: false, reason: "Public demo is read-only" };
  }
  if (target.username === "moosiq") {
    return { allowed: false, reason: "System account cannot be deleted" };
  }
  if (target.username === currentUsername) {
    return { allowed: false, reason: "You cannot delete your own account" };
  }
  if (target.operator && operatorCount <= 1) {
    return { allowed: false, reason: "Cannot delete the last operator" };
  }
  return { allowed: true, reason: "" };
}

export function summarizeUserDeletion(
  target: OperatorOverview["users"][number],
  songs: OperatorOverview["songs"],
  invites: OperatorOverview["invites"]
): UserDeletionSummary {
  const owned = songs.filter((s) => !s.builtin && s.owner === target.username);
  const sharedSongs = owned.filter((s) => s.shared_with && s.shared_with.length > 0);
  const recipients = new Set<string>();
  for (const s of sharedSongs) {
    for (const r of s.shared_with || []) {
      recipients.add(r);
    }
  }
  const openInviteCount = invites.filter((inv) => inv.inviter === target.username).length;
  return {
    songCount: owned.length,
    storedBytes: owned.reduce((sum, s) => sum + s.size_bytes, 0),
    sharedSongCount: sharedSongs.length,
    sharedRecipients: [...recipients].sort(),
    practiceMin: target.practice_min,
    openInviteCount
  };
}

export function matchesDeleteConfirmation(input: string, username: string): boolean {
  return input.trim().toLowerCase() === username.toLowerCase();
}
