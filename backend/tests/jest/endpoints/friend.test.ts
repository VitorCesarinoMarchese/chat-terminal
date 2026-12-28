import { afterAll, beforeAll, beforeEach, describe, expect, it } from "@jest/globals"
import { api, type TestUser } from "../setup/client"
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

const send = (from: TestUser, username: string) =>
  client.post("/api/friend/send", from.accessToken, { username })

describe("friend requests", () => {
  it("goes from request to friendship, visible to both sides", async () => {
    const alice = await client.register("alice")
    const bob = await client.register("bob")

    const sent = await send(alice, "bob")
    expect(sent.status).toBe(201)
    const requestId = sent.body.data.request.id

    const outgoing = await client.get("/api/friend/requests", alice.accessToken)
    expect(outgoing.body.data.requests).toEqual([
      { id: requestId, username: "bob", direction: "outgoing" },
    ])
    const incoming = await client.get("/api/friend/requests", bob.accessToken)
    expect(incoming.body.data.requests).toEqual([
      { id: requestId, username: "alice", direction: "incoming" },
    ])
    expect((await client.get("/api/friend/list", bob.accessToken)).body.data.friends).toEqual([])

    expect((await client.post("/api/friend/accept", bob.accessToken, { requestId })).status).toBe(200)
    expect((await client.get("/api/friend/list", alice.accessToken)).body.data.friends).toEqual(["bob"])
    expect((await client.get("/api/friend/list", bob.accessToken)).body.data.friends).toEqual(["alice"])
    expect((await client.get("/api/friend/requests", bob.accessToken)).body.data.requests).toEqual([])
  })

  it("refuses unknown users, yourself and missing data", async () => {
    const alice = await client.register("alice")
    expect((await send(alice, "nobody")).status).toBe(404)
    expect((await send(alice, "alice")).status).toBe(400)
    expect((await client.post("/api/friend/send", alice.accessToken)).status).toBe(400)
    expect(await db.friendship.count()).toBe(0)
  })

  it("keeps one row per pair when both sides ask at the same time", async () => {
    const alice = await client.register("alice")
    const bob = await client.register("bob")
    const results = await Promise.all([
      send(alice, "bob"), send(bob, "alice"), send(alice, "bob"), send(bob, "alice"),
    ])
    expect(results.map((result) => result.status).sort()).toEqual([201, 409, 409, 409])
    expect(await db.friendship.count()).toBe(1)
  })

  it("lets only the receiver answer, and only once", async () => {
    const alice = await client.register("alice")
    const bob = await client.register("bob")
    const eve = await client.register("eve")
    const requestId = (await send(alice, "bob")).body.data.request.id
    const accept = (user: TestUser) => client.post("/api/friend/accept", user.accessToken, { requestId })

    expect((await accept(alice)).status).toBe(404)
    expect((await accept(eve)).status).toBe(404)
    expect((await accept(bob)).status).toBe(200)
    expect((await accept(bob)).status).toBe(404)
    expect((await client.post("/api/friend/reject", bob.accessToken, { requestId })).status).toBe(404)
  })

  it("can be sent again after a rejection, from either side", async () => {
    const alice = await client.register("alice")
    const bob = await client.register("bob")
    const requestId = (await send(alice, "bob")).body.data.request.id
    expect((await client.post("/api/friend/reject", bob.accessToken, { requestId })).status).toBe(200)

    expect((await send(bob, "alice")).status).toBe(201)
    const incoming = await client.get("/api/friend/requests", alice.accessToken)
    expect(incoming.body.data.requests).toMatchObject([{ username: "bob", direction: "incoming" }])
  })
})
