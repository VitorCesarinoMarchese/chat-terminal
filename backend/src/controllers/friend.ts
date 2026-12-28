import type { Request, Response } from "express"
import z from "zod"
import db from "../config/db"
import { currentUser } from "../middleware/requireAuth"
import { HttpError, parse, sendSuccess } from "../utils/httpResponse"
import { isUniqueViolation } from "../utils/prismaErrors"
import { pairKey } from "../utils/relations"

const SendSchema = z.object({ username: z.string().min(1) })
const AnswerSchema = z.object({ requestId: z.number().int().positive().max(2147483647) })

const usernames = {
  requesterId: true,
  requester: { select: { username: true } },
  receiver: { select: { username: true } },
} as const

export const sendRequest = async (req: Request, res: Response) => {
  const { username } = parse(SendSchema, req.body)
  const me = currentUser(res)

  const receiver = await db.user.findUnique({ where: { username }, select: { id: true } })
  if (!receiver) {
    throw new HttpError(404, "User not found")
  }
  if (receiver.id === me.id) {
    throw new HttpError(400, "You can't send a friend request to yourself")
  }

  const key = pairKey(me.id, receiver.id)
  const participants = { requesterId: me.id, receiverId: receiver.id }

  // A rejected request may be sent again, by either side.
  const reopened = await db.friendship.updateMany({
    where: { pairKey: key, status: "REJECTED" },
    data: { ...participants, status: "PENDING" },
  })
  if (reopened.count === 0) {
    await db.friendship.create({ data: { pairKey: key, ...participants } }).catch((error) => {
      if (isUniqueViolation(error)) {
        throw new HttpError(409, "You are already friends or have a pending request")
      }
      throw error
    })
  }

  const request = await db.friendship.findUniqueOrThrow({
    where: { pairKey: key },
    select: { id: true, status: true },
  })
  sendSuccess(res, 201, "Friend request sent", { request })
}

const answerRequest = (status: "ACCEPTED" | "REJECTED") => async (req: Request, res: Response) => {
  const { requestId } = parse(AnswerSchema, req.body)
  const { count } = await db.friendship.updateMany({
    where: { id: requestId, receiverId: currentUser(res).id, status: "PENDING" },
    data: { status },
  })
  // One answer for "missing", "not yours" and "already answered" avoids leaking which ids exist.
  if (count === 0) {
    throw new HttpError(404, "Pending friend request not found")
  }
  sendSuccess(res, 200, `Friend request ${status.toLowerCase()}`, { request: { id: requestId, status } })
}

export const acceptRequest = answerRequest("ACCEPTED")
export const rejectRequest = answerRequest("REJECTED")

export const listRequests = async (_req: Request, res: Response) => {
  const me = currentUser(res)
  const rows = await db.friendship.findMany({
    where: { status: "PENDING", OR: [{ requesterId: me.id }, { receiverId: me.id }] },
    select: { id: true, ...usernames },
    orderBy: { id: "asc" },
  })
  const requests = rows.map((row) =>
    row.requesterId === me.id
      ? { id: row.id, username: row.receiver.username, direction: "outgoing" }
      : { id: row.id, username: row.requester.username, direction: "incoming" }
  )
  sendSuccess(res, 200, "Pending friend requests", { requests })
}

export const listFriends = async (_req: Request, res: Response) => {
  const me = currentUser(res)
  const rows = await db.friendship.findMany({
    where: { status: "ACCEPTED", OR: [{ requesterId: me.id }, { receiverId: me.id }] },
    select: usernames,
  })
  const friends = rows
    .map((row) => (row.requesterId === me.id ? row.receiver.username : row.requester.username))
    .sort()
  sendSuccess(res, 200, "Friends", { friends })
}
