import { Router } from "express"
import { acceptRequest, listFriends, listRequests, rejectRequest, sendRequest } from "../controllers/friend"
import { requireAuth } from "../middleware/requireAuth"

const router = Router()

router.use(requireAuth)
router.post("/send", sendRequest)
router.post("/accept", acceptRequest)
router.post("/reject", rejectRequest)
router.get("/requests", listRequests)
router.get("/list", listFriends)

export default router
