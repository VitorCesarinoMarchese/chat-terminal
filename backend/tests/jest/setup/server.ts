import type { AddressInfo } from "node:net"
import { createServer } from "../../../src/config/server"
import { db } from "./db"

export const startTestServer = async () => {
  const { server, wss } = createServer()
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
  const { port } = server.address() as AddressInfo

  return {
    httpUrl: `http://127.0.0.1:${port}`,
    wsUrl: `ws://127.0.0.1:${port}`,
    stop: async () => {
      wss.clients.forEach((client) => client.terminate())
      server.closeAllConnections()
      await new Promise((resolve) => server.close(resolve))
      await db.$disconnect()
    },
  }
}

export type TestServer = Awaited<ReturnType<typeof startTestServer>>
