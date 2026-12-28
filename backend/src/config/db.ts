import { PrismaClient } from "@prisma/client"

// Errors are thrown to the caller, which decides what is worth logging.
const db = new PrismaClient({ log: ["warn"] })

export default db
