import db from "../../../src/config/db"

export const resetTestDatabase = async () => {
  await db.$executeRaw`TRUNCATE "User", "Friendship", "Chat", "Member", "Message" RESTART IDENTITY CASCADE`
}

export { db }
