import express from 'express'
import whatsappController from '../../controllers/whatsapp'

const router = express.Router()

// Public: Meta webhook verification and message delivery
router.get('/webhook', whatsappController.verifyWebhook)
router.post('/webhook', whatsappController.receiveWebhook)

// Authenticated: outbound messages and tenant management
router.post('/send', whatsappController.sendMessage)
router.get('/tenants', whatsappController.listTenants)
router.post('/tenants', whatsappController.createTenant)
router.put('/tenants/:id', whatsappController.updateTenant)
router.delete('/tenants/:id', whatsappController.deleteTenant)
router.post('/tenants/:id/topup', whatsappController.topUpTenant)
router.get('/messages', whatsappController.listMessages)
router.get('/quota', whatsappController.getQuota)
router.get('/contacts/:contact/state', whatsappController.getContactState)
router.put('/contacts/:contact/state', whatsappController.setContactState)

export default router
