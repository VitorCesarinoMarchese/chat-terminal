import type { Request, Response } from "express"
import bcrypt from "bcrypt"
import z from "zod"
import db from "../config/db"
import { currentUser } from "../middleware/requireAuth"
import { HttpError, parse, sendSuccess } from "../utils/httpResponse"
import { isUniqueViolation } from "../utils/prismaErrors"
import { hashToken, signAccessToken, signRefreshToken, verifyRefreshToken } from "../utils/tokens"

const BCRYPT_ROUNDS = 10

const RegisterSchema = z.object({
  username: z.string().regex(/^[A-Za-z0-9_.-]{3,32}$/, "use 3-32 letters, digits, '.', '_' or '-'"),
  // bcrypt ignores everything after 72 bytes, so longer passwords are refused.
  password: z.string().min(8, "use at least 8 characters")
    .refine((value) => Buffer.byteLength(value) <= 72, "use at most 72 bytes"),
})
const LoginSchema = z.object({ username: z.string().min(1), password: z.string().min(1) })
const RefreshSchema = z.object({ refreshToken: z.string().min(1) })

// Compared against when the user does not exist, so both failures take similar time.
const unknownUserHash = bcrypt.hashSync("unknown-user", BCRYPT_ROUNDS)

const newTokens = (userId: number) => ({
  accessToken: signAccessToken(userId),
  refreshToken: signRefreshToken(userId),
})

export const register = async (req: Request, res: Response) => {
  const { username, password } = parse(RegisterSchema, req.body)
  const passwordHash = await bcrypt.hash(password, BCRYPT_ROUNDS)

  const user = await db.user
    .create({ data: { username, password: passwordHash } })
    .catch((error) => {
      if (isUniqueViolation(error)) {
        throw new HttpError(409, "Username already in use")
      }
      throw error
    })

  const tokens = newTokens(user.id)
  await db.user.update({
    where: { id: user.id },
    data: { refreshTokenHash: hashToken(tokens.refreshToken) },
  })
  sendSuccess(res, 201, "User created", { username, ...tokens })
}

export const login = async (req: Request, res: Response) => {
  const { username, password } = parse(LoginSchema, req.body)
  const user = await db.user.findUnique({ where: { username } })
  const matches = await bcrypt.compare(password, user?.password ?? unknownUserHash)
  if (!user || !matches) {
    throw new HttpError(401, "Invalid username or password")
  }

  const tokens = newTokens(user.id)
  await db.user.update({
    where: { id: user.id },
    data: { refreshTokenHash: hashToken(tokens.refreshToken) },
  })
  sendSuccess(res, 200, "Logged in", { username, ...tokens })
}

export const refresh = async (req: Request, res: Response) => {
  const { refreshToken } = parse(RefreshSchema, req.body)
  const claims = verifyRefreshToken(refreshToken)
  if (!claims) {
    throw new HttpError(401, "Invalid refresh token")
  }

  // Matching the old hash in the UPDATE makes each token single-use, even when
  // two requests present it at the same time.
  const tokens = newTokens(claims.userId)
  const { count } = await db.user.updateMany({
    where: { id: claims.userId, refreshTokenHash: hashToken(refreshToken) },
    data: { refreshTokenHash: hashToken(tokens.refreshToken) },
  })
  if (count === 0) {
    throw new HttpError(401, "Invalid refresh token")
  }
  sendSuccess(res, 200, "Tokens refreshed", tokens)
}

export const logout = async (_req: Request, res: Response) => {
  await db.user.update({
    where: { id: currentUser(res).id },
    data: { refreshTokenHash: null },
  })
  sendSuccess(res, 200, "Logged out")
}
