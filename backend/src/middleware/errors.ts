import type { NextFunction, Request, Response } from "express"
import { HttpError, sendError } from "../utils/httpResponse"

export const notFoundHandler = (_req: Request, res: Response) => sendError(res, 404, "Not found")

// Express 5 forwards rejected async handlers here, so controllers need no try/catch.
export const errorHandler = (error: unknown, _req: Request, res: Response, next: NextFunction) => {
  if (res.headersSent) {
    next(error)
    return
  }
  if (error instanceof HttpError) {
    sendError(res, error.status, error.message)
    return
  }
  // Raised by express.json() for malformed or oversized bodies.
  const status = (error as { status?: unknown } | null)?.status
  if (typeof status === "number" && status >= 400 && status < 500) {
    sendError(res, status, "Invalid request body")
    return
  }
  console.error(error)
  sendError(res, 500, "Internal server error")
}
