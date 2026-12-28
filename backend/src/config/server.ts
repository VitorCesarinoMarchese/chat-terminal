import express from "express"
import http from "http"
import { WebSocketServer } from "ws"
import { websocketController, MAX_FRAME_BYTES } from "../controllers/websocket"
import { errorHandler, notFoundHandler } from "../middleware/errors"
import authRoutes from "../routes/authRoutes"
import chatRoutes from "../routes/chatRoutes"
import friendRoutes from "../routes/friendRoutes"
import db from "./db"

// HTTP and WebSocket share one server, so the client needs a single address.
export const createServer = () => {
  const app = express()
  app.use(express.json())

  app.get("/health", async (_req, res) => {
    await db.$queryRaw`SELECT 1`
    res.json({ status: "ok" })
  })
  app.use("/api/auth", authRoutes)
  app.use("/api/friend", friendRoutes)
  app.use("/api/chat", chatRoutes)
  app.use(notFoundHandler)
  app.use(errorHandler)

  const server = http.createServer(app)
  const wss = new WebSocketServer({ server, maxPayload: MAX_FRAME_BYTES })
  websocketController(wss)

  return { app, server, wss }
}
