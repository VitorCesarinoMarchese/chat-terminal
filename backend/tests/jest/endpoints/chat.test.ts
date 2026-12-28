import { afterAll, beforeAll, beforeEach, describe, expect, it } from "@jest/globals"
import { api } from "../setup/client"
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

const seedFriends = async () => {
  const alice = await client.register("alice")
  const bob = await client.register("bob")
  await client.befriend(alice, bob)
  return { alice, bob }
}

describe("direct chats", () => {
  it("creates one chat per pair, whoever opens it", async () => {
    const { alice, bob } = await seedFriends()
    const first = await client.post("/api/chat/direct", alice.accessToken, { username: "bob" })
    expect(first.status).toBe(201)
    expect(first.body.data.chat).toMatchObject({ direct: true, members: ["alice", "bob"] })

    const second = await client.post("/api/chat/direct", bob.accessToken, { username: "alice" })
    expect(second.status).toBe(200)
    expect(second.body.data.chat.id).toBe(first.body.data.chat.id)
  })

  it("creates one chat when both friends open it at the same time", async () => {
    const { alice, bob } = await seedFriends()
    const ids = await Promise.all([
      client.directChat(alice, bob), client.directChat(bob, alice),
      client.directChat(alice, bob), client.directChat(bob, alice),
    ])
    expect(new Set(ids).size).toBe(1)
    expect(await db.chat.count()).toBe(1)
    expect(await db.member.count()).toBe(2)
  })

  it("never returns a group that both friends share", async () => {
    const { alice, bob } = await seedFriends()
    const group = await client.post("/api/chat/create", alice.accessToken, {
      name: "team",
      members: ["bob"],
    })
    expect(await client.directChat(alice, bob)).not.toBe(group.body.data.chat.id)
  })

  it("requires an accepted friendship", async () => {
    const alice = await client.register("alice")
    await client.register("bob")
    const direct = () => client.post("/api/chat/direct", alice.accessToken, { username: "bob" })
    expect((await direct()).status).toBe(403)
    await client.post("/api/friend/send", alice.accessToken, { username: "bob" })
    expect((await direct()).status).toBe(403)
    expect(await db.chat.count()).toBe(0)
  })
})

describe("group chats", () => {
  it("adds friends, ignores duplicates and lists the chat for members only", async () => {
    const { alice, bob } = await seedFriends()
    const eve = await client.register("eve")
    const { status, body } = await client.post("/api/chat/create", alice.accessToken, {
      name: "team",
      members: ["bob", "bob", "alice"],
    })
    expect(status).toBe(201)
    expect(body.data.chat).toMatchObject({ name: "team", direct: false })
    expect(body.data.chat.members.sort()).toEqual(["alice", "bob"])
    expect((await client.get("/api/chat/all", bob.accessToken)).body.data.chats).toHaveLength(1)
    expect((await client.get("/api/chat/all", eve.accessToken)).body.data.chats).toEqual([])
  })

  it("refuses strangers and unknown users", async () => {
    const { alice } = await seedFriends()
    await client.register("eve")
    for (const stranger of ["eve", "nobody"]) {
      const { status } = await client.post("/api/chat/create", alice.accessToken, {
        name: "team",
        members: ["bob", stranger],
      })
      expect(status).toBe(403)
    }
    expect(await db.chat.count()).toBe(0)
  })
})

describe("history", () => {
  const seedMessages = async (count: number) => {
    const { alice, bob } = await seedFriends()
    const chatId = await client.directChat(alice, bob)
    const sender = await db.user.findUniqueOrThrow({ where: { username: "bob" } })
    await db.message.createMany({
      data: Array.from({ length: count }, (_, i) => ({ chatId, senderId: sender.id, text: `m${i + 1}` })),
    })
    return { alice, chatId }
  }

  it("walks every message once, oldest first within a page, while new ones arrive", async () => {
    const { alice, chatId } = await seedMessages(5)
    const page = async (query: string) =>
      (await client.get(`/api/chat/${chatId}/messages?${query}`, alice.accessToken)).body.data
    const texts = (data: { messages: { text: string }[] }) => data.messages.map((m) => m.text)

    const newest = await page("limit=2")
    expect(texts(newest)).toEqual(["m4", "m5"])
    expect(newest.messages[0]).toMatchObject({ username: "bob", timestamp: expect.any(String) })

    // With offset paging this insert would make the next page repeat "m4".
    await db.message.create({ data: { chatId, senderId: 1, text: "new" } })
    const middle = await page(`limit=2&before=${newest.nextCursor}`)
    expect(texts(middle)).toEqual(["m2", "m3"])
    const oldest = await page(`limit=2&before=${middle.nextCursor}`)
    expect(texts(oldest)).toEqual(["m1"])
    expect(oldest.nextCursor).toBeNull()
  })

  it("has no next page when the last one is exactly full", async () => {
    const { alice, chatId } = await seedMessages(2)
    const { body } = await client.get(`/api/chat/${chatId}/messages?limit=2`, alice.accessToken)
    expect(body.data.messages).toHaveLength(2)
    expect(body.data.nextCursor).toBeNull()
  })

  it("hides chats from non-members and refuses bad parameters", async () => {
    const { alice, chatId } = await seedMessages(1)
    const eve = await client.register("eve")
    expect((await client.get(`/api/chat/${chatId}/messages`, eve.accessToken)).status).toBe(404)
    expect((await client.get("/api/chat/999/messages", alice.accessToken)).status).toBe(404)
    for (const path of ["abc/messages", `${chatId}/messages?limit=101`, `${chatId}/messages?before=x`]) {
      expect((await client.get(`/api/chat/${path}`, alice.accessToken)).status).toBe(400)
    }
  })
})
