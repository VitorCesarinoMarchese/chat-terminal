import { createHash, randomUUID } from "crypto"
import jwt from "jsonwebtoken"
import { env } from "../config/env"
import db from "../config/db"

export type AuthenticatedUser = { id: number; username: string }
export type AccessClaims = { userId: number; expiresAt: number }

export const signAccessToken = (userId: number) =>
  jwt.sign({ userId }, env.JWT_SECRET, { expiresIn: "15m" })

// The random id makes every refresh token unique, even within the same second.
export const signRefreshToken = (userId: number) =>
  jwt.sign({ userId }, env.JWT_REFRESH_SECRET, { expiresIn: "14d", jwtid: randomUUID() })

// A fast hash is enough: the input is a signed random token, not a guessable password.
export const hashToken = (token: string) => createHash("sha256").update(token).digest("hex")

const verify = (token: string, secret: string): AccessClaims | null => {
  try {
    const claims = jwt.verify(token, secret, { algorithms: ["HS256"] })
    if (typeof claims === "string" || typeof claims.userId !== "number" || !claims.exp) {
      return null
    }
    return { userId: claims.userId, expiresAt: claims.exp * 1000 }
  } catch {
    return null
  }
}

export const verifyAccessToken = (token: string) => verify(token, env.JWT_SECRET)
export const verifyRefreshToken = (token: string) => verify(token, env.JWT_REFRESH_SECRET)

// Shared by HTTP and WebSocket so both derive identity from the token alone.
export const authenticate = async (token: string) => {
  const claims = verifyAccessToken(token)
  if (!claims) {
    return null
  }
  const user = await db.user.findUnique({
    where: { id: claims.userId },
    select: { id: true, username: true },
  })
  return user && { user, expiresAt: claims.expiresAt }
}
