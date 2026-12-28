import type { Response } from "express"
import type { ZodType } from "zod"

export class HttpError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

export function sendSuccess(res: Response, status: number, message: string, data: object = {}) {
  res.status(status).json({ success: true, message, data })
}

export function sendError(res: Response, status: number, error: string) {
  res.status(status).json({ success: false, error })
}

export function parse<T>(schema: ZodType<T>, input: unknown): T {
  const result = schema.safeParse(input ?? {})
  if (!result.success) {
    const issue = result.error.issues[0]
    const field = issue?.path.join(".")
    throw new HttpError(400, field ? `${field}: ${issue?.message}` : "Invalid request")
  }
  return result.data
}
