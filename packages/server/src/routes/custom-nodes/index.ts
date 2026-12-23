import express from 'express'
import customNodesController from '../../controllers/custom-nodes'
import { checkAnyPermission } from '../../core/access'

const router = express.Router()

// CREATE
router.post('/', checkAnyPermission('chatflows:create,agentflows:create'), customNodesController.createCustomNode)

// READ
router.get('/', checkAnyPermission('chatflows:view,agentflows:view'), customNodesController.getAllCustomNodes)
router.get(['/', '/:id'], checkAnyPermission('chatflows:view,agentflows:view'), customNodesController.getCustomNode)

// UPDATE
router.put(['/', '/:id'], checkAnyPermission('chatflows:update,agentflows:update'), customNodesController.updateCustomNode)

// DELETE
router.delete(['/', '/:id'], checkAnyPermission('chatflows:delete,agentflows:delete'), customNodesController.deleteCustomNode)

export default router
