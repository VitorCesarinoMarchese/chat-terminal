import { env } from "./config/env"
import db from "./config/db"
import { createServer } from "./config/server"

const { server, wss } = createServer()

server.listen(env.PORT, () => {
  console.log(`HTTP and WebSocket server listening on port ${env.PORT}`)
})

const shutdown = () => {
  wss.clients.forEach((client) => client.close(1001, "Server shutting down"))
  server.close(async () => {
    await db.$disconnect()
    process.exit(0)
  })
  // Do not hang on a peer that never finishes its close handshake.
  setTimeout(() => process.exit(0), 5000).unref()
}

process.on("SIGTERM", shutdown)
process.on("SIGINT", shutdown)
