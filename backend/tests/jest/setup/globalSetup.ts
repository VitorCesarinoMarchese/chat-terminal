import { execSync } from "node:child_process"
import "./env"

// Runs the real migrations, so a schema change without one fails the suite.
export default function globalSetup() {
  execSync("npx prisma migrate deploy", { stdio: "inherit" })
}
