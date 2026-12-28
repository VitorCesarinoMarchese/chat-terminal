import { afterAll, beforeAll, beforeEach, describe, expect, it, jest } from "@jest/globals"
import jwt from "jsonwebtoken"
import { api, TestSocket, waitFor } from "../setup/client"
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

const seedChat = async () => {
  const alice = await client.register("alice")
  const bob = await client.register("bob")
  await client.befriend(alice, bob)
  return { alice, bob, chatId: await client.directChat(alice, bob) }
}

const isHealthy = async () => (await fetch(`${server.httpUrl}/health`)).status === 200

describe("WebSocket", () => {
  it("delivers a message to both members and saves it in history", async () => {
    const { alice, bob, chatId } = await seedChat()
    const a = await TestSocket.joined(server, alice, chatId)
    const b = await TestSocket.joined(server, bob, chatId)
    expect((await a.next("user_joined")).data).toEqual({ username: "bob", chatId })

    a.chat("hello")
    const received = await b.next("message")
    expect(received.data).toMatchObject({ chatId, username: "alice", text: "hello" })
    expect(await a.next("message")).toEqual(received)

    const history = await client.get(`/api/chat/${chatId}/messages`, bob.accessToken)
    const { chatId: _chatId, ...message } = received.data
    expect(history.body.data.messages).toEqual([message])
  })

  it("ignores a username supplied by the client", async () => {
    const { alice, bob, chatId } = await seedChat()
    const a = await TestSocket.joined(server, alice, chatId)
    const b = await TestSocket.joined(server, bob, chatId)
    a.chat("spoof", { username: "bob" })
    expect((await b.next("message")).data.username).toBe("alice")
  })

  it("accepts a chat frame sent right behind the join", async () => {
    const { alice, chatId } = await seedChat()
    const a = await TestSocket.open(server)
    a.join(alice, chatId)
    a.chat("no waiting")
    expect((await a.next("message")).data.text).toBe("no waiting")
  })

  it("survives a database failure during join and lets the client retry", async () => {
    const { alice, chatId } = await seedChat()
    jest.spyOn(console, "error").mockImplementation(() => {})
    jest.spyOn(db.user, "findUnique").mockRejectedValueOnce(new Error("database down") as never)
    const a = await TestSocket.open(server)
    a.join(alice, chatId)
    expect((await a.next("error")).code).toBe("INTERNAL")
    expect(await isHealthy()).toBe(true)
    a.join(alice, chatId)
    await a.next("joined")
  })

  it("does not broadcast a message that could not be saved", async () => {
    const { alice, bob, chatId } = await seedChat()
    const a = await TestSocket.joined(server, alice, chatId)
    const b = await TestSocket.joined(server, bob, chatId)
    jest.spyOn(console, "error").mockImplementation(() => {})
    jest.spyOn(db.message, "create").mockRejectedValueOnce(new Error("database down") as never)
    a.chat("lost")
    expect((await a.next("error")).code).toBe("INTERNAL")
    a.chat("saved")
    expect((await b.next("message")).data.text).toBe("saved")
  })

  it("closes with 4401 for a bad token", async () => {
    const { alice, chatId } = await seedChat()
    const a = await TestSocket.open(server)
    a.join({ ...alice, accessToken: "garbage" }, chatId)
    expect((await a.next("error")).code).toBe("UNAUTHORIZED")
    expect(await a.closed()).toBe(4401)
  })

  it("closes with 4401 when the token expires after joining", async () => {
    const { alice, chatId } = await seedChat()
    const accessToken = jwt.sign({ userId: 1 }, process.env.JWT_SECRET!, { expiresIn: 2 })
    const a = await TestSocket.joined(server, { ...alice, accessToken }, chatId)
    expect(await a.closed()).toBe(4401)
  })

  it("keeps non-members out", async () => {
    const { bob, chatId } = await seedChat()
    const eve = await client.register("eve")
    const b = await TestSocket.joined(server, bob, chatId)
    const e = await TestSocket.open(server)
    e.join(eve, chatId)
    expect((await e.next("error")).code).toBe("FORBIDDEN")
    e.chat("let me in")
    expect((await e.next("error")).code).toBe("NOT_JOINED")
    b.chat("private")
    await b.next("message")
    expect(e.frames).toEqual([])
  })

  it("tells the room when a member disconnects or switches chat", async () => {
    const { alice, bob, chatId } = await seedChat()
    const group = await client.post("/api/chat/create", alice.accessToken, { name: "team", members: ["bob"] })
    const b = await TestSocket.joined(server, bob, chatId)
    const left = { username: "alice", chatId }

    const a = await TestSocket.joined(server, alice, chatId)
    a.join(alice, group.body.data.chat.id)
    expect((await b.next("user_left")).data).toEqual(left)

    const again = await TestSocket.joined(server, alice, chatId)
    again.ws.terminate()
    expect((await b.next("user_left")).data).toEqual(left)
  })

  it.each([
    ["invalid JSON", "{oops"],
    ["unknown type", { type: "dance", payload: {} }],
    ["empty text", { type: "chat", payload: { text: "   " } }],
    ["text over 2000 characters", { type: "chat", payload: { text: "x".repeat(2001) } }],
    ["non-numeric chat id", { type: "join", payload: { token: "x", chatId: "abc" } }],
  ])("answers BAD_REQUEST to %s and stays open", async (_name, frame) => {
    const a = await TestSocket.open(server)
    a.send(frame)
    expect((await a.next("error")).code).toBe("BAD_REQUEST")
    expect(a.closeCode).toBeNull()
  })

  it("drops a connection that sends an oversized frame", async () => {
    jest.spyOn(console, "error").mockImplementation(() => {})
    const a = await TestSocket.open(server)
    a.chat("x".repeat(20000))
    expect(await a.closed()).toBe(1009)
    expect(await isHealthy()).toBe(true)
  })

  it("limits a burst to 10 messages", async () => {
    const { alice, chatId } = await seedChat()
    const a = await TestSocket.joined(server, alice, chatId)
    for (let i = 0; i < 12; i++) {
      a.chat(`m${i}`)
    }
    await waitFor(() => (a.frames.filter((f) => f.type === "error").length === 2 ? true : undefined), "limit")
    expect(a.frames.filter((f) => f.code === "RATE_LIMITED")).toHaveLength(2)
    expect(await db.message.count()).toBe(10)
  })
})
