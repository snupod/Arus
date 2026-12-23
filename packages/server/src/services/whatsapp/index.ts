import { Request } from 'express'
import crypto from 'crypto'
import { StatusCodes } from 'http-status-codes'
import { buildSessionUser } from '../../core/auth'
import { WhatsAppContactState, WhatsAppContactMode } from '../../database/entities/WhatsAppContactState'
import { WhatsAppMessageLog, WhatsAppMessageDirection } from '../../database/entities/WhatsAppMessageLog'
import { WhatsAppTenant } from '../../database/entities/WhatsAppTenant'
import { InternalArusError } from '../../errors/internalArusError'
import { getErrorMessage } from '../../errors/utils'
import { ChatType } from '../../Interface'
import { getRunningExpressApp } from '../../utils/getRunningExpressApp'
import logger from '../../utils/logger'

/**
 * WhatsApp channel service.
 *
 * Provider-agnostic: defaults to the official WhatsApp Cloud API (Meta Graph
 * API), but the base URL can be overridden to work with a compatible gateway.
 *
 * Env:
 * - ARUS_WHATSAPP_VERIFY_TOKEN    webhook verification token (Meta setup)
 * - ARUS_WHATSAPP_ACCESS_TOKEN    bearer token for the Graph API
 * - ARUS_WHATSAPP_PHONE_NUMBER_ID sender phone number id
 * - ARUS_WHATSAPP_API_URL         optional base URL (default https://graph.facebook.com/v20.0)
 * - ARUS_WHATSAPP_AUTO_REPLY      optional fixed reply for incoming messages (testing)
 */

export type WhatsAppMessageType = 'text' | 'image' | 'document' | 'audio' | 'video' | 'location' | 'sticker' | 'interactive' | 'button' | 'unknown'

export interface WhatsAppIncomingMessage {
    from: string
    /** Text body or media caption; empty for media without caption. */
    text: string
    messageId: string
    timestamp?: string
    type?: WhatsAppMessageType
    mediaId?: string
}

export interface WhatsAppStatusUpdate {
    messageId: string
    status: string
    recipient?: string
    timestamp?: string
}

const getApiBaseUrl = (): string => process.env.ARUS_WHATSAPP_API_URL || 'https://graph.facebook.com/v20.0'

const getPhoneNumberId = (): string | undefined => process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID

const getAccessToken = (): string | undefined => process.env.ARUS_WHATSAPP_ACCESS_TOKEN

export const isWhatsAppConfigured = (): boolean => Boolean(getPhoneNumberId() && getAccessToken())

/**
 * Validates the Meta webhook subscription handshake. Returns the challenge
 * string to echo back, or undefined when the request is not valid.
 */
export const verifyWebhookChallenge = (query: Record<string, any>): string | undefined => {
    const mode = query['hub.mode']
    const token = query['hub.verify_token']
    const challenge = query['hub.challenge']
    const expected = process.env.ARUS_WHATSAPP_VERIFY_TOKEN
    if (mode === 'subscribe' && expected && token === expected && challenge !== undefined) {
        return String(challenge)
    }
    return undefined
}

/**
 * Validates the `X-Hub-Signature-256` header (HMAC-SHA256 of the raw body,
 * `sha256=<hex>`). When ARUS_WHATSAPP_APP_SECRET is not configured the check
 * is skipped (returns true) so local setups keep working.
 */
export const verifyWebhookSignature = (rawBody: Buffer | string | undefined, signatureHeader: string | undefined): boolean => {
    const appSecret = process.env.ARUS_WHATSAPP_APP_SECRET
    if (!appSecret) return true
    if (!rawBody || !signatureHeader) return false
    const [algorithm, provided] = signatureHeader.split('=')
    if (algorithm !== 'sha256' || !provided) return false
    const expected = crypto.createHmac('sha256', appSecret).update(rawBody).digest('hex')
    const given = Buffer.from(provided)
    const wanted = Buffer.from(expected)
    return given.length === wanted.length && crypto.timingSafeEqual(given, wanted)
}

/**
 * Extracts messages from a Cloud API webhook payload. Text messages and media
 * captions become `text`; media without a caption keeps an empty `text` plus
 * its `mediaId` so callers can decide whether to reply.
 */
export const parseIncomingMessages = (payload: any): WhatsAppIncomingMessage[] => {
    const knownTypes: WhatsAppMessageType[] = ['text', 'image', 'document', 'audio', 'video', 'location', 'sticker', 'interactive', 'button']
    const messages: WhatsAppIncomingMessage[] = []
    for (const entry of payload?.entry ?? []) {
        for (const change of entry?.changes ?? []) {
            for (const message of change?.value?.messages ?? []) {
                if (!message?.from) continue
                const type: WhatsAppMessageType = knownTypes.includes(message.type) ? message.type : 'unknown'
                const media = ['image', 'document', 'audio', 'video', 'sticker'].includes(type) ? message[type] : undefined
                const text: string = message.text?.body ?? media?.caption ?? ''
                messages.push({
                    from: message.from,
                    text,
                    messageId: message.id ?? '',
                    timestamp: message.timestamp,
                    type,
                    mediaId: media?.id
                })
            }
        }
    }
    return messages
}

/** Extracts delivery status callbacks (sent/delivered/read/failed) from the payload. */
export const parseStatusUpdates = (payload: any): WhatsAppStatusUpdate[] => {
    const updates: WhatsAppStatusUpdate[] = []
    for (const entry of payload?.entry ?? []) {
        for (const change of entry?.changes ?? []) {
            for (const status of change?.value?.statuses ?? []) {
                if (!status?.id || !status?.status) continue
                updates.push({
                    messageId: status.id,
                    status: status.status,
                    recipient: status.recipient_id,
                    timestamp: status.timestamp
                })
            }
        }
    }
    return updates
}

export const sendWhatsAppMessage = async (to: string, text: string): Promise<any> => {
    const phoneNumberId = getPhoneNumberId()
    const accessToken = getAccessToken()
    if (!phoneNumberId || !accessToken) {
        throw new InternalArusError(StatusCodes.PRECONDITION_FAILED, 'WhatsApp is not configured (missing phone number id or access token)')
    }
    try {
        const response = await fetch(`${getApiBaseUrl()}/${phoneNumberId}/messages`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                Authorization: `Bearer ${accessToken}`
            },
            body: JSON.stringify({
                messaging_product: 'whatsapp',
                to,
                type: 'text',
                text: { body: text }
            })
        })
        if (!response.ok) {
            const body = await response.text()
            throw new InternalArusError(StatusCodes.BAD_GATEWAY, `WhatsApp send failed (${response.status}): ${body}`)
        }
        return await response.json()
    } catch (error) {
        if (error instanceof InternalArusError) throw error
        throw new InternalArusError(StatusCodes.BAD_GATEWAY, `WhatsApp send failed: ${getErrorMessage(error)}`)
    }
}

/**
 * Builds the minimal Express request shape expected by
 * `predictionsServices.buildChatflow` for an internally generated prediction.
 */
export const buildChatflowRequest = (params: { chatflowId: string; text: string; chatId: string }): Request => {
    let host = 'localhost:3000'
    try {
        if (process.env.APP_URL) host = new URL(process.env.APP_URL).host
    } catch {
        // keep the default host
    }
    return {
        params: { id: params.chatflowId },
        body: { question: params.text, chatId: params.chatId, overrideConfig: {} },
        user: buildSessionUser('whatsapp@arus.local'),
        files: [],
        headers: {},
        protocol: 'http',
        get: (name: string) => {
            const key = name.toLowerCase()
            if (key === 'host') return host
            if (key === 'x-forwarded-proto') return 'http'
            return undefined
        }
    } as unknown as Request
}

export const extractReplyText = (response: any): string => {
    if (!response) return ''
    if (typeof response === 'string') return response
    if (typeof response.text === 'string' && response.text) return response.text
    if (typeof response.json?.text === 'string' && response.json.text) return response.json.text
    return ''
}

export const currentMonthKey = (date: Date = new Date()): string =>
    `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, '0')}`

export const getWhatsAppMonthlyQuota = (): number => {
    const quota = Number(process.env.ARUS_WHATSAPP_MONTHLY_QUOTA)
    return Number.isFinite(quota) && quota > 0 ? quota : 0
}

/** Quota 0 (or unset) means unlimited. */
export const isQuotaExceeded = (outgoingCount: number, quota: number): boolean => quota > 0 && outgoingCount >= quota

export const countMonthlyOutgoingMessages = async (chatflowId: string, monthKey: string = currentMonthKey()): Promise<number> => {
    const repository = getRunningExpressApp().AppDataSource.getRepository(WhatsAppMessageLog)
    return repository.count({ where: { chatflowId, direction: WhatsAppMessageDirection.OUTBOUND, monthKey } })
}

export const recordWhatsAppMessage = async (params: {
    chatflowId: string
    contact: string
    direction: WhatsAppMessageDirection
    text?: string
}): Promise<void> => {
    const repository = getRunningExpressApp().AppDataSource.getRepository(WhatsAppMessageLog)
    const record = repository.create({
        chatflowId: params.chatflowId,
        contact: params.contact,
        direction: params.direction,
        text: params.text ? params.text.slice(0, 4000) : undefined,
        monthKey: currentMonthKey()
    })
    await repository.save(record)
}

export const parsePhoneNumberId = (payload: any): string | undefined => {
    for (const entry of payload?.entry ?? []) {
        for (const change of entry?.changes ?? []) {
            const phoneNumberId = change?.value?.metadata?.phone_number_id
            if (phoneNumberId) return String(phoneNumberId)
        }
    }
    return undefined
}

const tenantRepository = () => getRunningExpressApp().AppDataSource.getRepository(WhatsAppTenant)

export const resolveTenant = async (phoneNumberId?: string): Promise<WhatsAppTenant | undefined> => {
    if (!phoneNumberId) return undefined
    return (await tenantRepository().findOneBy({ phoneNumberId })) ?? undefined
}

export interface WhatsAppTenantInput {
    name: string
    phoneNumberId: string
    chatflowId: string
    monthlyQuota?: number
    enabled?: boolean
}

export const listWhatsAppTenants = async (): Promise<WhatsAppTenant[]> => tenantRepository().find()

export const getWhatsAppTenant = async (id: string): Promise<WhatsAppTenant> => {
    const tenant = await tenantRepository().findOneBy({ id })
    if (!tenant) throw new InternalArusError(StatusCodes.NOT_FOUND, `WhatsApp tenant ${id} not found`)
    return tenant
}

export const createWhatsAppTenant = async (input: WhatsAppTenantInput): Promise<WhatsAppTenant> => {
    const repository = tenantRepository()
    return repository.save(repository.create({ monthlyQuota: 0, enabled: true, ...input }))
}

export const updateWhatsAppTenant = async (id: string, input: Partial<WhatsAppTenantInput>): Promise<WhatsAppTenant> => {
    const repository = tenantRepository()
    const tenant = await getWhatsAppTenant(id)
    const updates = Object.fromEntries(Object.entries(input).filter(([, value]) => value !== undefined))
    Object.assign(tenant, updates)
    return repository.save(tenant)
}

export const deleteWhatsAppTenant = async (id: string): Promise<void> => {
    await getWhatsAppTenant(id)
    await tenantRepository().delete(id)
}

/** Adds quota units to a tenant (the add-on/top-up mechanism behind the pricing plans). */
export const topUpTenantQuota = async (id: string, amount: number): Promise<WhatsAppTenant> => {
    if (!Number.isInteger(amount) || amount <= 0 || amount > 100000) {
        throw new InternalArusError(StatusCodes.BAD_REQUEST, '"amount" must be an integer between 1 and 100000')
    }
    const repository = tenantRepository()
    const tenant = await getWhatsAppTenant(id)
    tenant.monthlyQuota += amount
    return repository.save(tenant)
}

export interface WhatsAppMessageQuery {
    chatflowId?: string
    contact?: string
    direction?: WhatsAppMessageDirection
    limit?: number
    offset?: number
}

export const listWhatsAppMessages = async (params: WhatsAppMessageQuery = {}): Promise<WhatsAppMessageLog[]> => {
    const repository = getRunningExpressApp().AppDataSource.getRepository(WhatsAppMessageLog)
    const where: Record<string, string> = {}
    if (params.chatflowId) where.chatflowId = params.chatflowId
    if (params.contact) where.contact = params.contact
    if (params.direction) where.direction = params.direction
    const limit = Math.min(Math.max(params.limit ?? 50, 1), 200)
    const offset = Math.max(params.offset ?? 0, 0)
    return repository.find({ where, order: { createdDate: 'DESC' }, take: limit, skip: offset })
}

export interface WhatsAppQuotaStatus {
    chatflowId: string
    monthKey: string
    used: number
    quota: number
    exceeded: boolean
}

export const getWhatsAppQuotaStatus = async (chatflowId: string): Promise<WhatsAppQuotaStatus> => {
    const monthKey = currentMonthKey()
    const used = await countMonthlyOutgoingMessages(chatflowId, monthKey)
    const tenant = await tenantRepository()
        .findOneBy({ chatflowId })
        .catch(() => null)
    const quota = tenant && tenant.monthlyQuota > 0 ? tenant.monthlyQuota : getWhatsAppMonthlyQuota()
    return { chatflowId, monthKey, used, quota, exceeded: isQuotaExceeded(used, quota) }
}

export const getContactMode = async (chatflowId: string, contact: string): Promise<WhatsAppContactMode> => {
    const repository = getRunningExpressApp().AppDataSource.getRepository(WhatsAppContactState)
    const state = await repository.findOneBy({ chatflowId, contact })
    return state?.mode === WhatsAppContactMode.HUMAN ? WhatsAppContactMode.HUMAN : WhatsAppContactMode.BOT
}

export const setContactMode = async (
    chatflowId: string,
    contact: string,
    mode: WhatsAppContactMode
): Promise<WhatsAppContactState> => {
    const repository = getRunningExpressApp().AppDataSource.getRepository(WhatsAppContactState)
    const existing = await repository.findOneBy({ chatflowId, contact })
    if (existing) {
        existing.mode = mode
        return repository.save(existing)
    }
    return repository.save(repository.create({ chatflowId, contact, mode }))
}

/**
 * Handles the parsed incoming messages: logs them and produces a reply.
 *
 * Routing precedence per message:
 * 1. WhatsApp tenant matching `context.phoneNumberId` (chatflow + quota),
 * 2. otherwise `ARUS_WHATSAPP_CHATFLOW_ID` with `ARUS_WHATSAPP_MONTHLY_QUOTA`,
 * 3. otherwise the fixed `ARUS_WHATSAPP_AUTO_REPLY` (if any).
 * A disabled tenant suppresses replies entirely.
 */
export const handleIncomingMessages = async (
    messages: WhatsAppIncomingMessage[],
    context: { phoneNumberId?: string } = {}
): Promise<void> => {
    const autoReply = process.env.ARUS_WHATSAPP_AUTO_REPLY
    for (const message of messages) {
        logger.info(`[whatsapp]: from ${message.from}${message.messageId ? ` (${message.messageId})` : ''}: ${message.text.slice(0, 160)}`)
        let tenant: WhatsAppTenant | undefined
        try {
            tenant = await resolveTenant(context.phoneNumberId)
        } catch (error) {
            // Fail open to the environment configuration.
            logger.error(`[whatsapp]: tenant lookup failed, using env config: ${getErrorMessage(error)}`)
        }
        if (tenant && !tenant.enabled) {
            logger.warn(`[whatsapp]: tenant ${tenant.id} is disabled; message from ${message.from} ignored`)
            continue
        }
        const chatflowId = tenant?.chatflowId ?? process.env.ARUS_WHATSAPP_CHATFLOW_ID
        if (chatflowId) {
            try {
                await recordWhatsAppMessage({
                    chatflowId,
                    contact: message.from,
                    direction: WhatsAppMessageDirection.INBOUND,
                    text: message.text || `[${message.type ?? 'unknown'}]`
                })
            } catch (error) {
                logger.error(`[whatsapp]: failed to record incoming message: ${getErrorMessage(error)}`)
            }
            if (!message.text) {
                logger.info(`[whatsapp]: ${message.type} message from ${message.from} has no text/caption; no reply`)
                continue
            }
            try {
                if ((await getContactMode(chatflowId, message.from)) === WhatsAppContactMode.HUMAN) {
                    logger.info(`[whatsapp]: contact ${message.from} is handled by a human; bot reply skipped`)
                    continue
                }
            } catch (error) {
                logger.error(`[whatsapp]: contact state lookup failed, continuing: ${getErrorMessage(error)}`)
            }
        }
        let replyText: string | undefined
        if (chatflowId) {
            try {
                const quota = tenant && tenant.monthlyQuota > 0 ? tenant.monthlyQuota : getWhatsAppMonthlyQuota()
                if (quota > 0) {
                    const used = await countMonthlyOutgoingMessages(chatflowId)
                    if (isQuotaExceeded(used, quota)) {
                        logger.warn(`[whatsapp]: monthly quota reached for chatflow ${chatflowId} (${used}/${quota}); reply skipped`)
                        continue
                    }
                }
            } catch (error) {
                // Fail open on quota infrastructure errors: availability first.
                logger.error(`[whatsapp]: quota check failed, continuing: ${getErrorMessage(error)}`)
            }
            try {
                const predictionsServices = (await import('../../services/predictions')).default
                const response = await predictionsServices.buildChatflow(
                    buildChatflowRequest({ chatflowId, text: message.text, chatId: `wa-${message.from}` }),
                    ChatType.EXTERNAL
                )
                replyText = extractReplyText(response)
            } catch (error) {
                logger.error(`[whatsapp]: chatflow reply failed: ${getErrorMessage(error)}`)
            }
        } else if (autoReply) {
            replyText = autoReply
        }
        if (replyText) {
            try {
                await sendWhatsAppMessage(message.from, replyText)
                if (chatflowId) {
                    try {
                        await recordWhatsAppMessage({
                            chatflowId,
                            contact: message.from,
                            direction: WhatsAppMessageDirection.OUTBOUND,
                            text: replyText
                        })
                    } catch (error) {
                        logger.error(`[whatsapp]: failed to record outgoing message: ${getErrorMessage(error)}`)
                    }
                }
            } catch (error) {
                logger.error(`[whatsapp]: reply failed: ${getErrorMessage(error)}`)
            }
        }
    }
}
