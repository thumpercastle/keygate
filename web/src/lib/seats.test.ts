import { expect, test } from "bun:test"
import type { Seat } from "./api"
import { holdsSeat } from "./seats"

const now = Date.parse("2026-06-01T12:00:00Z")
const seat = (over: Partial<Seat>): Seat => ({
  id: "s",
  license_id: "l",
  email: "a@example.com",
  role: "member",
  invited_at: "2026-05-01T00:00:00Z",
  created_at: "2026-05-01T00:00:00Z",
  ...over,
})

test("an accepted seat holds a place, whatever its old invite window", () => {
  expect(holdsSeat(seat({ accepted_at: "2026-05-02T00:00:00Z", invite_expires_at: "2026-05-08T00:00:00Z" }), now)).toBe(
    true,
  )
})

test("a pending invite inside its window holds a place", () => {
  expect(holdsSeat(seat({ invite_expires_at: "2026-06-02T00:00:00Z" }), now)).toBe(true)
  expect(holdsSeat(seat({}), now)).toBe(true)
})

test("an invite that expired unanswered holds no place", () => {
  expect(holdsSeat(seat({ invite_expires_at: "2026-05-31T00:00:00Z" }), now)).toBe(false)
  expect(holdsSeat(seat({ invite_expires_at: "2026-06-01T12:00:00Z" }), now)).toBe(false)
})

test("a removed seat holds no place", () => {
  expect(holdsSeat(seat({ accepted_at: "2026-05-02T00:00:00Z", removed_at: "2026-05-20T00:00:00Z" }), now)).toBe(false)
})
