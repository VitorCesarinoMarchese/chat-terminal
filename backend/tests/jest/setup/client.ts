import WebSocket from "ws"
import type { TestServer } from "./server"

export const PASSWORD = "p@ssword123"

type Json = Record<string, any>
export type TestUser = { username: string; accessToken: string; refreshToken: string }

export const api = (server: TestServer) => {
  const request = async (method: string, path: string, token?: string, body?: unknown) => {
    const response = await fetch(server.httpUrl + path, {
      method,
      headers: {
        "Content-Type": "application/json",
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    })
    return { status: response.status, body: (await response.json()) as Json }
  }

  const register = async (username: string): Promise<TestUser> => {
    const { status, body } = await request("POST", "/api/auth/register", undefined, {
      username,
      password: PASSWORD,
    })
    if (status !== 201) {
      throw new Error(`register failed (${status}): ${JSON.stringify(body)}`)
    }
    return body.data
  }

  const befriend = async (from: TestUser, to: TestUser) => {
    const sent = await request("POST", "/api/friend/send", from.accessToken, { username: to.username })
    const requestId = sent.body.data.request.id
    const accepted = await request("POST", "/api/friend/accept", to.accessToken, { requestId })
    if (accepted.status !== 200) {
      throw new Error(`accept failed (${accepted.status})`)
    }
  }

  const directChat = async (from: TestUser, to: TestUser): Promise<number> => {
    const { body } = await request("POST", "/api/chat/direct", from.accessToken, { username: to.username })
    return body.data.chat.id
  }

  return {
    get: (path: string, token?: string) => request("GET", path, token),
    post: (path: string, token?: string, body: unknown = {}) => request("POST", path, token, body),
    register,
    befriend,
    directChat,
  }
}

export class TestSocket {
  readonly frames: Json[] = []
  closeCode: number | null = null

  private constructor(readonly ws: WebSocket) {
    ws.on("message", (data) => this.frames.push(JSON.parse(data.toString())))
    ws.on("close", (code) => { this.closeCode = code })
  }

  static async open(server: TestServer) {
    const ws = new WebSocket(server.wsUrl)
    const socket = new TestSocket(ws)
    await new Promise((resolve, reject) => {
      ws.once("open", resolve)
      ws.once("error", reject)
    })
    return socket
  }

  static async joined(server: TestServer, user: TestUser, chatId: number) {
    const socket = await TestSocket.open(server)
    socket.join(user, chatId)
    await socket.next("joined")
    return socket
  }

  send(message: unknown) {
    this.ws.send(typeof message === "string" ? message : JSON.stringify(message))
  }

  join(user: TestUser, chatId: number) {
    this.send({ type: "join", payload: { token: user.accessToken, chatId } })
  }

  chat(text: string, extra: Json = {}) {
    this.send({ type: "chat", payload: { text, ...extra } })
  }

  // Takes the first unread frame of this type out of the queue.
  async next(type: string): Promise<Json> {
    return waitFor(() => {
      const index = this.frames.findIndex((frame) => frame.type === type)
      return index === -1 ? undefined : this.frames.splice(index, 1)[0]
    }, `frame "${type}"`)
  }

  async closed() {
    return waitFor(() => this.closeCode ?? undefined, "close")
  }
}

export const waitFor = async <T>(check: () => T | undefined, what: string): Promise<T> => {
  const deadline = Date.now() + 3000
  while (Date.now() < deadline) {
    const value = check()
    if (value !== undefined) {
      return value
    }
    await new Promise((resolve) => setTimeout(resolve, 10))
  }
  throw new Error(`Timed out waiting for ${what}`)
}
