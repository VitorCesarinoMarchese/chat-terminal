import dotenv from "dotenv"
import z from "zod"

dotenv.config({ quiet: true })

const EnvSchema = z.object({
  DATABASE_URL: z.string().min(1),
  JWT_SECRET: z.string().min(1),
  JWT_REFRESH_SECRET: z.string().min(1),
  PORT: z.coerce.number().int().min(0).max(65535).default(8080),
})

const parsed = EnvSchema.safeParse(process.env)
if (!parsed.success) {
  const names = parsed.error.issues.map((issue) => issue.path.join(".")).join(", ")
  throw new Error(`Missing or invalid environment variables: ${names}. See .env.example`)
}

export const env = parsed.data
