import { afterAll, beforeAll, beforeEach, describe, expect, it, jest } from "@jest/globals"
import jwt from "jsonwebtoken"
import { api, PASSWORD } from "../setup/client"
import { db, resetTestDatabase } from "../setup/db"
import { startTestServer, type TestServer } from "../setup/server"

let server: TestServer
let client: ReturnType<typeof api>

beforeAll(async () => {
  server = await startTestServer()
  client = api(server)
})
beforeEach(resetTestDatabase)
afterAll(() => server.stop())

describe("register", () => {
  it("creates a user, hashes the password and stores only a hash of the refresh token", async () => {
    const { status, body } = await client.post("/api/auth/register", undefined, {
      username: "alice",
      password: PASSWORD,
    })
    expect(status).toBe(201)
    expect(body).toMatchObject({ success: true, data: { username: "alice" } })

    const user = await db.user.findUniqueOrThrow({ where: { username: "alice" } })
    expect(user.password).not.toContain(PASSWORD)
    expect(user.refreshTokenHash).toMatch(/^[0-9a-f]{64}$/)
    expect(user.refreshTokenHash).not.toBe(body.data.refreshToken)
  })

  it.each([
    ["missing password", { username: "alice" }],
    ["short username", { username: "al", password: PASSWORD }],
    ["username with spaces", { username: "al ice", password: PASSWORD }],
    ["short password", { username: "alice", password: "short" }],
    ["password beyond bcrypt's 72 bytes", { username: "alice", password: "x".repeat(73) }],
    ["object as username", { username: { contains: "a" }, password: PASSWORD }],
  ])("returns 400 for %s", async (_name, payload) => {
    const { status, body } = await client.post("/api/auth/register", undefined, payload)
    expect(status).toBe(400)
    expect(body).toEqual({ success: false, error: expect.any(String) })
    expect(await db.user.count()).toBe(0)
  })

  it("lets only one of several simultaneous registrations take a username", async () => {
    const results = await Promise.all(
      [1, 2, 3].map(() =>
        client.post("/api/auth/register", undefined, { username: "alice", password: PASSWORD })
      )
    )
    expect(results.map((result) => result.status).sort()).toEqual([201, 409, 409])
  })

  it("returns 400 for malformed JSON and 500 without details when the database fails", async () => {
    const malformed = await fetch(`${server.httpUrl}/api/auth/register`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{oops",
    })
    expect(malformed.status).toBe(400)

    jest.spyOn(console, "error").mockImplementation(() => {})
    jest.spyOn(db.user, "create").mockRejectedValueOnce(new Error("secret detail") as never)
    const failed = await client.post("/api/auth/register", undefined, {
      username: "alice",
      password: PASSWORD,
    })
    expect(failed).toEqual({ status: 500, body: { success: false, error: "Internal server error" } })
  })
})

describe("login", () => {
  it("returns tokens for valid credentials", async () => {
    await client.register("alice")
    const { status, body } = await client.post("/api/auth/login", undefined, {
      username: "alice",
      password: PASSWORD,
    })
    expect(status).toBe(200)
    expect((await client.get("/api/friend/list", body.data.accessToken)).status).toBe(200)
  })

  it("answers the same for a wrong password and an unknown user", async () => {
    await client.register("alice")
    const wrong = await client.post("/api/auth/login", undefined, { username: "alice", password: "nope" })
    const unknown = await client.post("/api/auth/login", undefined, { username: "nobody", password: "nope" })
    expect(wrong.status).toBe(401)
    expect(unknown).toEqual(wrong)
  })
})

describe("refresh", () => {
  it("rotates tokens and refuses the old one", async () => {
    const alice = await client.register("alice")
    const first = await client.post("/api/auth/refresh", undefined, { refreshToken: alice.refreshToken })
    expect(first.status).toBe(200)
    expect(first.body.data.refreshToken).not.toBe(alice.refreshToken)

    const reused = await client.post("/api/auth/refresh", undefined, { refreshToken: alice.refreshToken })
    expect(reused.status).toBe(401)
    const second = await client.post("/api/auth/refresh", undefined, {
      refreshToken: first.body.data.refreshToken,
    })
    expect(second.status).toBe(200)
  })

  it("accepts a token once when it is presented twice at the same time", async () => {
    const { refreshToken } = await client.register("alice")
    const results = await Promise.all(
      [1, 2].map(() => client.post("/api/auth/refresh", undefined, { refreshToken }))
    )
    expect(results.map((result) => result.status).sort()).toEqual([200, 401])
  })

  it("refuses an access token used as a refresh token", async () => {
    const { accessToken } = await client.register("alice")
    expect(
      (await client.post("/api/auth/refresh", undefined, { refreshToken: accessToken })).status
    ).toBe(401)
  })

  it("stops working after logout", async () => {
    const alice = await client.register("alice")
    expect((await client.post("/api/auth/logout", alice.accessToken)).status).toBe(200)
    expect(
      (await client.post("/api/auth/refresh", undefined, { refreshToken: alice.refreshToken })).status
    ).toBe(401)
  })
})

describe("protected routes", () => {
  it.each([
    ["GET", "/api/friend/list"],
    ["GET", "/api/friend/requests"],
    ["POST", "/api/friend/send"],
    ["POST", "/api/friend/accept"],
    ["POST", "/api/friend/reject"],
    ["GET", "/api/chat/all"],
    ["POST", "/api/chat/direct"],
    ["POST", "/api/chat/create"],
    ["GET", "/api/chat/1/messages"],
    ["POST", "/api/auth/logout"],
  ])("%s %s returns 401 without a token", async (method, path) => {
    const { status } = method === "GET" ? await client.get(path) : await client.post(path)
    expect(status).toBe(401)
  })

  it("refuses expired, unsigned and refresh tokens, and tokens of deleted users", async () => {
    const alice = await client.register("alice")
    const secret = process.env.JWT_SECRET!
    const bad = [
      "garbage",
      alice.refreshToken,
      jwt.sign({ userId: 1 }, secret, { expiresIn: -1 }),
      jwt.sign({ userId: 1 }, "", { algorithm: "none", expiresIn: "1h" }),
      jwt.sign({ userId: 999 }, secret, { expiresIn: "1h" }),
    ]
    for (const token of bad) {
      expect((await client.get("/api/friend/list", token)).status).toBe(401)
    }
  })
})
