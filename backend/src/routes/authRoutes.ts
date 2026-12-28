import { Router } from "express"
import { login, logout, refresh, register } from "../controllers/auth"
import { requireAuth } from "../middleware/requireAuth"

const router = Router()

router.post("/register", register)
router.post("/login", login)
router.post("/refresh", refresh)
router.post("/logout", requireAuth, logout)

export default router
