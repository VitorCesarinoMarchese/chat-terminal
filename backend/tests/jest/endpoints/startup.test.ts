import { spawn, type ChildProcess } from "node:child_process"
import { afterEach, describe, expect, it } from "@jest/globals"
import WebSocket from "ws"
import { waitFor } from "../setup/client"

let child: ChildProcess | undefined
afterEach(() => { child?.kill("SIGKILL") })

const start = (env: NodeJS.ProcessEnv) => {
  let output = ""
  child = spawn(process.execPath, ["-r", "ts-node/register/transpile-only", "src/index.ts"], {
    env: { ...process.env, ...env },
  })
  child.stdout!.on("data", (data) => { output += data })
  child.stderr!.on("data", (data) => { output += data })
  const exited = new Promise<number | null>((resolve) => child!.once("exit", resolve))
  return { child, exited, output: () => output }
}

const waitForServer = async (port: string) => {
  for (let attempt = 0; attempt < 100; attempt++) {
    const response = await fetch(`http://127.0.0.1:${port}/health`).catch(() => null)
    if (response?.ok) {
      return
    }
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error("server did not start")
}

// Runs src/index.ts as its own process; every other test starts the server in-process.
describe("entry point", () => {
  it("serves HTTP and WebSocket on PORT and shuts down on SIGTERM", async () => {
    const port = "18473"
    const app = start({ PORT: port })
    await waitForServer(port)

    const ws = new WebSocket(`ws://127.0.0.1:${port}`)
    await new Promise((resolve, reject) => {
      ws.once("open", resolve)
      ws.once("error", reject)
    })
    let closeCode: number | undefined
    ws.once("close", (code) => { closeCode = code })

    app.child.kill("SIGTERM")
    expect(await app.exited).toBe(0)
    expect(await waitFor(() => closeCode, "close")).toBe(1001)
  })

  it("names the missing variable and exits when configuration is incomplete", async () => {
    const app = start({ JWT_SECRET: "" })
    expect(await app.exited).toBe(1)
    expect(app.output()).toContain("JWT_SECRET")
  })
})
