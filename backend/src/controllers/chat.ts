import type { Request, Response } from "express"
import z from "zod"
import db from "../config/db"
import { currentUser } from "../middleware/requireAuth"
import { HttpError, parse, sendSuccess } from "../utils/httpResponse"
import { isUniqueViolation } from "../utils/prismaErrors"
import { areFriends, isChatMember, pairKey } from "../utils/relations"

const id = z.coerce.number().int().positive().max(2147483647)
const DirectSchema = z.object({ username: z.string().min(1) })
const GroupSchema = z.object({
  name: z.string().trim().min(1).max(64),
  members: z.array(z.string().min(1)).min(1).max(50),
})
const HistoryParams = z.object({ chatId: id })
const HistoryQuery = z.object({
  before: id.optional(),
  limit: z.coerce.number().int().min(1).max(100).default(50),
})

const chatFields = {
  id: true,
  name: true,
  directKey: true,
  members: { select: { user: { select: { username: true } } }, orderBy: { id: "asc" } },
} as const

type ChatRow = {
  id: number
  name: string
  directKey: string | null
  members: { user: { username: string } }[]
}

const toChat = (row: ChatRow) => ({
  id: row.id,
  name: row.name,
  direct: row.directKey !== null,
  members: row.members.map((member) => member.user.username),
})

export const openDirectChat = async (req: Request, res: Response) => {
  const { username } = parse(DirectSchema, req.body)
  const me = currentUser(res)
  const friend = await db.user.findUnique({ where: { username }, select: { id: true } })
  if (!friend || !(await areFriends(me.id, friend.id))) {
    throw new HttpError(403, "You can only chat with accepted friends")
  }

  const directKey = pairKey(me.id, friend.id)
  const find = () => db.chat.findUnique({ where: { directKey }, select: chatFields })

  const existing = await find()
  if (existing) {
    sendSuccess(res, 200, "Direct chat", { chat: toChat(existing) })
    return
  }

  try {
    const created = await db.chat.create({
      data: {
        name: `${me.username}, ${username}`,
        directKey,
        createdById: me.id,
        members: { create: [{ userId: me.id }, { userId: friend.id }] },
      },
      select: chatFields,
    })
    sendSuccess(res, 201, "Direct chat created", { chat: toChat(created) })
  } catch (error) {
    // Both friends opened the chat at once and the other insert won.
    const winner = isUniqueViolation(error) ? await find() : null
    if (!winner) {
      throw error
    }
    sendSuccess(res, 200, "Direct chat", { chat: toChat(winner) })
  }
}

export const createGroup = async (req: Request, res: Response) => {
  const { name, members } = parse(GroupSchema, req.body)
  const me = currentUser(res)

  const wanted = [...new Set(members)].filter((username) => username !== me.username)
  const users = await db.user.findMany({
    where: { username: { in: wanted } },
    select: { id: true },
  })
  const keys = users.map((user) => pairKey(me.id, user.id))
  const friends = await db.friendship.count({
    where: { pairKey: { in: keys }, status: "ACCEPTED" },
  })
  if (wanted.length === 0 || friends !== wanted.length) {
    throw new HttpError(403, "You can only add accepted friends to a chat")
  }

  const chat = await db.chat.create({
    data: {
      name,
      createdById: me.id,
      members: {
        create: [{ userId: me.id, role: "ADMIN" }, ...users.map((user) => ({ userId: user.id }))],
      },
    },
    select: chatFields,
  })
  sendSuccess(res, 201, "Chat created", { chat: toChat(chat) })
}

export const listChats = async (_req: Request, res: Response) => {
  const rows = await db.chat.findMany({
    where: { members: { some: { userId: currentUser(res).id } } },
    select: chatFields,
    orderBy: { id: "asc" },
  })
  sendSuccess(res, 200, "Chats", { chats: rows.map(toChat) })
}

export const listMessages = async (req: Request, res: Response) => {
  const { chatId } = parse(HistoryParams, req.params)
  const { before, limit } = parse(HistoryQuery, req.query)
  if (!(await isChatMember(chatId, currentUser(res).id))) {
    throw new HttpError(404, "Chat not found")
  }

  // One extra row tells whether an older page exists without a COUNT query.
  const rows = await db.message.findMany({
    where: { chatId, ...(before ? { id: { lt: before } } : {}) },
    orderBy: { id: "desc" },
    take: limit + 1,
    select: { id: true, text: true, sentAt: true, sender: { select: { username: true } } },
  })
  const page = rows.slice(0, limit).reverse()
  sendSuccess(res, 200, "Messages", {
    messages: page.map((row) => ({
      id: row.id,
      username: row.sender.username,
      text: row.text,
      timestamp: row.sentAt,
    })),
    nextCursor: rows.length > limit ? page[0]!.id : null,
  })
}
