import db from "../config/db"

// The same key for (a, b) and (b, a) lets a unique constraint cover the pair.
export const pairKey = (a: number, b: number) => `${Math.min(a, b)}:${Math.max(a, b)}`

export const areFriends = async (a: number, b: number) => {
  const friendship = await db.friendship.findUnique({
    where: { pairKey: pairKey(a, b) },
    select: { status: true },
  })
  return friendship?.status === "ACCEPTED"
}

export const isChatMember = async (chatId: number, userId: number) => {
  const member = await db.member.findUnique({
    where: { chatId_userId: { chatId, userId } },
    select: { id: true },
  })
  return member !== null
}
