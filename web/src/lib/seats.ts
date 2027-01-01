import type { Seat } from "./api"

// Mirrors the server's seat count: an invite that expired unanswered
// holds no seat, so it must not count as one or block a new invite.
export function holdsSeat(seat: Seat, now = Date.now()): boolean {
  if (seat.removed_at) return false
  if (seat.accepted_at || !seat.invite_expires_at) return true
  return Date.parse(seat.invite_expires_at) > now
}
