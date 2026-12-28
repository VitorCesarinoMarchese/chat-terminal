// The suite empties this database, so it never falls back to DATABASE_URL.
const url =
  process.env.TEST_DATABASE_URL ??
  "postgresql://postgres:postgres@localhost:5432/chat_terminal_test?schema=public"

if (!new URL(url).pathname.endsWith("_test")) {
  throw new Error("TEST_DATABASE_URL must point to a database whose name ends in _test")
}

process.env.NODE_ENV = "test"
process.env.DATABASE_URL = url
process.env.JWT_SECRET = "jest-access-secret"
process.env.JWT_REFRESH_SECRET = "jest-refresh-secret"
