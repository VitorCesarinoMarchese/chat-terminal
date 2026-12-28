import type { NextFunction, Request, Response } from "express"
import { HttpError } from "../utils/httpResponse"
import { authenticate, type AuthenticatedUser } from "../utils/tokens"

export const requireAuth = async (req: Request, res: Response, next: NextFunction) => {
  const [scheme, token] = (req.headers.authorization ?? "").split(" ")
  const session = scheme === "Bearer" && token ? await authenticate(token) : null
  if (!session) {
    throw new HttpError(401, "Invalid or expired token")
  }
  res.locals.user = session.user
  next()
}

export const currentUser = (res: Response) => res.locals.user as AuthenticatedUser
