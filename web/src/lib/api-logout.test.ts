import { afterEach, expect, mock, spyOn, test } from "bun:test"
import { auth } from "./api"

afterEach(() => mock.restore())

test("logout completes when the session and refresh token have expired", async () => {
  const fetch = spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(new Response(null, { status: 401 }))

  await expect(auth.logout()).resolves.toBeUndefined()
  expect(fetch).toHaveBeenCalledTimes(2)
})

test("logout reports a refusal after renewing the session", async () => {
  const fetch = spyOn(globalThis, "fetch")
    .mockResolvedValueOnce(new Response(null, { status: 401 }))
    .mockResolvedValueOnce(new Response(null, { status: 200 }))
    .mockResolvedValueOnce(new Response(null, { status: 403 }))

  await expect(auth.logout()).rejects.toThrow("Request failed (403)")
  expect(fetch).toHaveBeenCalledTimes(3)
})
