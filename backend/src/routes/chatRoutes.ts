import { Router } from "express"
import { createGroup, listChats, listMessages, openDirectChat } from "../controllers/chat"
import { requireAuth } from "../middleware/requireAuth"

const router = Router()

router.use(requireAuth)
router.post("/direct", openDirectChat)
router.post("/create", createGroup)
router.get("/all", listChats)
router.get("/:chatId/messages", listMessages)

export default router
