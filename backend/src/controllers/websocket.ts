import WebSocket, { WebSocketServer } from "ws"
import z from "zod"
import db from "../config/db"
import { isChatMember } from "../utils/relations"
import { authenticate, type AuthenticatedUser } from "../utils/tokens"

export const MAX_FRAME_BYTES = 16 * 1024
export const MAX_TEXT_LENGTH = 2000
export const CLOSE_UNAUTHORIZED = 4401
const RATE_LIMIT = 10
const RATE_WINDOW_MS = 5000
const HEARTBEAT_MS = 30000

const ClientMessage = z.discriminatedUnion("type", [
  z.object({
    type: z.literal("join"),
    payload: z.object({
      token: z.string(),
      chatId: z.number().int().positive().max(2147483647),
    }),
  }),
  z.object({
    type: z.literal("chat"),
    payload: z.object({ text: z.string().trim().min(1).max(MAX_TEXT_LENGTH) }),
  }),
])

type ErrorCode = "BAD_REQUEST" | "UNAUTHORIZED" | "FORBIDDEN" | "NOT_JOINED" | "RATE_LIMITED" | "INTERNAL"

// Set once by a verified join. Later messages never carry identity.
type Session = { user: AuthenticatedUser; chatId: number; expiry: NodeJS.Timeout }

export const websocketController = (wss: WebSocketServer) => {
  const rooms = new Map<number, Set<WebSocket>>()

  const send = (ws: WebSocket, message: object) => {
    if (ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(message))
    }
  }
  const sendError = (ws: WebSocket, code: ErrorCode, message: string) =>
    send(ws, { type: "error", code, message })

  const broadcast = (chatId: number, message: object, except?: WebSocket) => {
    rooms.get(chatId)?.forEach((ws) => {
      if (ws !== except) {
        send(ws, message)
      }
    })
  }

  wss.on("connection", (ws) => {
    let session: Session | null = null
    let sentAt: number[] = []
    let alive = true

    const leave = () => {
      if (!session) {
        return
      }
      const { user, chatId, expiry } = session
      session = null
      clearTimeout(expiry)
      const room = rooms.get(chatId)
      room?.delete(ws)
      if (room?.size === 0) {
        rooms.delete(chatId)
      }
      broadcast(chatId, { type: "user_left", data: { username: user.username, chatId } })
    }

    const join = async (token: string, chatId: number) => {
      const auth = await authenticate(token)
      if (!auth) {
        sendError(ws, "UNAUTHORIZED", "Invalid or expired token")
        ws.close(CLOSE_UNAUTHORIZED, "Unauthorized")
        return
      }
      if (!(await isChatMember(chatId, auth.user.id))) {
        sendError(ws, "FORBIDDEN", "Chat not found")
        return
      }
      // The peer may have gone away during the queries above.
      if (ws.readyState !== WebSocket.OPEN) {
        return
      }

      leave()
      const expiry = setTimeout(
        () => ws.close(CLOSE_UNAUTHORIZED, "Token expired"),
        Math.max(0, auth.expiresAt - Date.now())
      )
      expiry.unref()
      session = { user: auth.user, chatId, expiry }
      const room = rooms.get(chatId) ?? new Set()
      rooms.set(chatId, room.add(ws))

      send(ws, { type: "joined", data: { chatId } })
      broadcast(chatId, { type: "user_joined", data: { username: auth.user.username, chatId } }, ws)
    }

    const chat = async (text: string) => {
      if (!session) {
        sendError(ws, "NOT_JOINED", "Join a chat before sending messages")
        return
      }
      const now = Date.now()
      sentAt = sentAt.filter((time) => now - time < RATE_WINDOW_MS)
      if (sentAt.length >= RATE_LIMIT) {
        sendError(ws, "RATE_LIMITED", "Too many messages, slow down")
        return
      }
      sentAt.push(now)

      const { user, chatId } = session
      // Save first: a message is only shown to anyone once it is in history.
      const row = await db.message.create({ data: { senderId: user.id, chatId, text } })
      broadcast(chatId, {
        type: "message",
        data: { id: row.id, chatId, username: user.username, text, timestamp: row.sentAt },
      })
    }

    const handle = async (raw: string) => {
      let json: unknown
      try {
        json = JSON.parse(raw)
      } catch {
        sendError(ws, "BAD_REQUEST", "Invalid JSON")
        return
      }
      const message = ClientMessage.safeParse(json)
      if (!message.success) {
        sendError(ws, "BAD_REQUEST", "Invalid message")
        return
      }
      if (message.data.type === "join") {
        await join(message.data.payload.token, message.data.payload.chatId)
      } else {
        await chat(message.data.payload.text)
      }
    }

    // Frames run one at a time: a chat sent right after a join waits for it, and
    // a failed query answers this client instead of killing the process.
    let queue = Promise.resolve()
    ws.on("message", (data) => {
      queue = queue
        .then(() => handle(data.toString()))
        .catch((error) => {
          console.error("WebSocket message failed:", error)
          sendError(ws, "INTERNAL", "Something went wrong, try again")
        })
    })

    ws.on("error", (error) => console.error("WebSocket error:", error.message))
    ws.on("close", leave)

    // A peer that vanished without closing misses a ping and is dropped.
    ws.on("pong", () => { alive = true })
    const heartbeat = setInterval(() => {
      if (!alive) {
        ws.terminate()
        return
      }
      alive = false
      ws.ping()
    }, HEARTBEAT_MS)
    heartbeat.unref()
    ws.on("close", () => clearInterval(heartbeat))
  })
}
