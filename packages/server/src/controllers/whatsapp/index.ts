import { NextFunction, Request, Response } from 'express'
import { StatusCodes } from 'http-status-codes'
import {
    createWhatsAppTenant,
    deleteWhatsAppTenant,
    getContactMode,
    getWhatsAppQuotaStatus,
    handleIncomingMessages,
    listWhatsAppMessages,
    listWhatsAppTenants,
    parseIncomingMessages,
    parsePhoneNumberId,
    parseStatusUpdates,
    sendWhatsAppMessage,
    setContactMode,
    topUpTenantQuota,
    updateWhatsAppTenant,
    verifyWebhookChallenge,
    verifyWebhookSignature
} from '../../services/whatsapp'
import logger from '../../utils/logger'

// Meta webhook verification handshake (GET)
const verifyWebhook = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const challenge = verifyWebhookChallenge(req.query as Record<string, any>)
        if (!challenge) {
            return res.status(StatusCodes.FORBIDDEN).send('Forbidden')
        }
        return res.status(StatusCodes.OK).send(challenge)
    } catch (error) {
        next(error)
    }
}

// Incoming messages (POST), always acknowledge quickly
const receiveWebhook = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const rawBody: Buffer | string | undefined = (req as Request & { rawBody?: Buffer }).rawBody ?? JSON.stringify(req.body ?? {})
        const signature = req.headers['x-hub-signature-256'] as string | undefined
        if (!verifyWebhookSignature(rawBody, signature)) {
            return res.status(StatusCodes.UNAUTHORIZED).json({ message: 'Invalid signature' })
        }
        const messages = parseIncomingMessages(req.body)
        const phoneNumberId = parsePhoneNumberId(req.body)
        for (const update of parseStatusUpdates(req.body)) {
            logger.info(`[whatsapp]: status ${update.status} for ${update.messageId}${update.recipient ? ` -> ${update.recipient}` : ''}`)
        }
        res.status(StatusCodes.OK).json({ status: 'received' })
        if (messages.length) {
            handleIncomingMessages(messages, { phoneNumberId }).catch((error) => {
                // handled: log only, the webhook has already been acknowledged
                void error
            })
        }
    } catch (error) {
        next(error)
    }
}

// Outbound message (authenticated)
const sendMessage = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const { to, text } = req.body ?? {}
        if (!to || !text) {
            return res.status(StatusCodes.BAD_REQUEST).json({ message: 'Both "to" and "text" are required' })
        }
        const result = await sendWhatsAppMessage(String(to), String(text))
        return res.status(StatusCodes.OK).json(result)
    } catch (error) {
        next(error)
    }
}

const listTenants = async (_req: Request, res: Response, next: NextFunction) => {
    try {
        return res.status(StatusCodes.OK).json(await listWhatsAppTenants())
    } catch (error) {
        next(error)
    }
}

const createTenant = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const { name, phoneNumberId, chatflowId, monthlyQuota, enabled } = req.body ?? {}
        if (!name || !phoneNumberId || !chatflowId) {
            return res.status(StatusCodes.BAD_REQUEST).json({ message: '"name", "phoneNumberId" and "chatflowId" are required' })
        }
        const tenant = await createWhatsAppTenant({ name, phoneNumberId, chatflowId, monthlyQuota, enabled })
        return res.status(StatusCodes.CREATED).json(tenant)
    } catch (error) {
        next(error)
    }
}

const updateTenant = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const { name, phoneNumberId, chatflowId, monthlyQuota, enabled } = req.body ?? {}
        const tenant = await updateWhatsAppTenant(req.params.id, { name, phoneNumberId, chatflowId, monthlyQuota, enabled })
        return res.status(StatusCodes.OK).json(tenant)
    } catch (error) {
        next(error)
    }
}

const deleteTenant = async (req: Request, res: Response, next: NextFunction) => {
    try {
        await deleteWhatsAppTenant(req.params.id)
        return res.status(StatusCodes.OK).json({ message: 'deleted' })
    } catch (error) {
        next(error)
    }
}

const topUpTenant = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const amount = Number(req.body?.amount)
        const tenant = await topUpTenantQuota(req.params.id, amount)
        return res.status(StatusCodes.OK).json(tenant)
    } catch (error) {
        next(error)
    }
}

const listMessages = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const { chatflowId, contact, direction, limit, offset } = req.query
        const messages = await listWhatsAppMessages({
            chatflowId: chatflowId as string | undefined,
            contact: contact as string | undefined,
            direction: direction as any,
            limit: limit ? Number(limit) : undefined,
            offset: offset ? Number(offset) : undefined
        })
        return res.status(StatusCodes.OK).json(messages)
    } catch (error) {
        next(error)
    }
}

const getQuota = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const chatflowId = (req.query.chatflowId as string) || ''
        if (!chatflowId) {
            return res.status(StatusCodes.BAD_REQUEST).json({ message: '"chatflowId" query parameter is required' })
        }
        return res.status(StatusCodes.OK).json(await getWhatsAppQuotaStatus(chatflowId))
    } catch (error) {
        next(error)
    }
}

const getContactState = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const chatflowId = (req.query.chatflowId as string) || ''
        const contact = req.params.contact
        if (!chatflowId || !contact) {
            return res.status(StatusCodes.BAD_REQUEST).json({ message: '"chatflowId" query parameter and contact are required' })
        }
        return res.status(StatusCodes.OK).json({ chatflowId, contact, mode: await getContactMode(chatflowId, contact) })
    } catch (error) {
        next(error)
    }
}

const setContactState = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const { chatflowId, mode } = req.body ?? {}
        const contact = req.params.contact
        if (!chatflowId || !contact || !['bot', 'human'].includes(mode)) {
            return res.status(StatusCodes.BAD_REQUEST).json({ message: '"chatflowId" and "mode" (bot|human) are required' })
        }
        const state = await setContactMode(chatflowId, contact, mode)
        return res.status(StatusCodes.OK).json(state)
    } catch (error) {
        next(error)
    }
}

export default {
    verifyWebhook,
    receiveWebhook,
    sendMessage,
    listTenants,
    createTenant,
    updateTenant,
    deleteTenant,
    topUpTenant,
    listMessages,
    getQuota,
    getContactState,
    setContactState
}
