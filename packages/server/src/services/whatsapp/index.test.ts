jest.mock('../../utils/logger', () => ({
    __esModule: true,
    default: { info: jest.fn(), warn: jest.fn(), error: jest.fn(), debug: jest.fn() },
    expressRequestLogger: jest.fn()
}))

jest.mock('../../core/auth', () => ({
    __esModule: true,
    buildSessionUser: jest.fn(() => ({ id: 'admin', email: 'admin@arus.local', name: 'Admin' }))
}))

jest.mock('../../utils/getRunningExpressApp', () => ({ getRunningExpressApp: jest.fn() }))

jest.mock('../../services/predictions', () => ({
    __esModule: true,
    default: { buildChatflow: jest.fn() }
}))

import crypto from 'crypto'
import { getRunningExpressApp } from '../../utils/getRunningExpressApp'
import {
    buildChatflowRequest,
    countMonthlyOutgoingMessages,
    createWhatsAppTenant,
    currentMonthKey,
    extractReplyText,
    getContactMode,
    getWhatsAppQuotaStatus,
    handleIncomingMessages,
    isQuotaExceeded,
    isWhatsAppConfigured,
    listWhatsAppMessages,
    parseIncomingMessages,
    parsePhoneNumberId,
    parseStatusUpdates,
    recordWhatsAppMessage,
    resolveTenant,
    sendWhatsAppMessage,
    setContactMode,
    topUpTenantQuota,
    updateWhatsAppTenant,
    verifyWebhookChallenge,
    verifyWebhookSignature
} from './index'

describe('whatsapp service', () => {
    const originalEnv = process.env
    const repository = {
        count: jest.fn(),
        create: jest.fn(),
        save: jest.fn(),
        findOneBy: jest.fn(),
        find: jest.fn(),
        delete: jest.fn()
    }

    beforeEach(() => {
        process.env = { ...originalEnv }
        jest.resetAllMocks()
        repository.create.mockImplementation((record) => record)
        ;(require('../../core/auth').buildSessionUser as jest.Mock).mockReturnValue({ id: 'admin', email: 'admin@arus.local', name: 'Admin' })
        ;(getRunningExpressApp as jest.Mock).mockReturnValue({ AppDataSource: { getRepository: () => repository } })
    })

    afterEach(() => {
        process.env = originalEnv
        jest.restoreAllMocks()
    })

    it('verifies the webhook challenge only with the right token and mode', () => {
        process.env.ARUS_WHATSAPP_VERIFY_TOKEN = 'secret'
        expect(verifyWebhookChallenge({ 'hub.mode': 'subscribe', 'hub.verify_token': 'secret', 'hub.challenge': '123' })).toBe('123')
        expect(verifyWebhookChallenge({ 'hub.mode': 'subscribe', 'hub.verify_token': 'wrong', 'hub.challenge': '123' })).toBeUndefined()
        expect(verifyWebhookChallenge({ 'hub.mode': 'unsubscribe', 'hub.verify_token': 'secret', 'hub.challenge': '123' })).toBeUndefined()
        delete process.env.ARUS_WHATSAPP_VERIFY_TOKEN
        expect(verifyWebhookChallenge({ 'hub.mode': 'subscribe', 'hub.verify_token': 'secret', 'hub.challenge': '123' })).toBeUndefined()
    })

    it('verifies the webhook signature when a secret is configured', () => {
        const body = '{"entry":[]}'
        const valid = 'sha256=' + crypto.createHmac('sha256', 'appsecret').update(body).digest('hex')

        delete process.env.ARUS_WHATSAPP_APP_SECRET
        expect(verifyWebhookSignature(body, undefined)).toBe(true)

        process.env.ARUS_WHATSAPP_APP_SECRET = 'appsecret'
        expect(verifyWebhookSignature(body, valid)).toBe(true)
        expect(verifyWebhookSignature(body, 'sha256=deadbeef')).toBe(false)
        expect(verifyWebhookSignature(body, undefined)).toBe(false)
        expect(verifyWebhookSignature(undefined, valid)).toBe(false)
        expect(verifyWebhookSignature(body, 'md5=' + valid.split('=')[1])).toBe(false)
    })

    it('parses text and media messages and ignores other message types', () => {
        const payload = {
            entry: [
                {
                    changes: [
                        {
                            value: {
                                messages: [
                                    { from: '6281', id: 'wamid.1', type: 'text', text: { body: 'halo' }, timestamp: '1700' },
                                    { from: '6282', id: 'wamid.2', type: 'image', image: { id: 'media-1', caption: 'lihat ini' } },
                                    { from: '6283', id: 'wamid.3', type: 'audio', audio: { id: 'media-2' } },
                                    { from: '6284', id: 'wamid.4', type: 'reaction' }
                                ]
                            }
                        }
                    ]
                }
            ]
        }
        expect(parseIncomingMessages(payload)).toEqual([
            { from: '6281', text: 'halo', messageId: 'wamid.1', timestamp: '1700', type: 'text' },
            { from: '6282', text: 'lihat ini', messageId: 'wamid.2', type: 'image', mediaId: 'media-1' },
            { from: '6283', text: '', messageId: 'wamid.3', type: 'audio', mediaId: 'media-2' },
            { from: '6284', text: '', messageId: 'wamid.4', type: 'unknown' }
        ])
        expect(parseIncomingMessages({})).toEqual([])
        expect(parseIncomingMessages(undefined)).toEqual([])
    })

    it('parses delivery status updates', () => {
        const payload = {
            entry: [
                {
                    changes: [
                        {
                            value: {
                                statuses: [
                                    { id: 'wamid.1', status: 'delivered', recipient_id: '6281', timestamp: '1701' },
                                    { id: 'wamid.2', status: 'read', recipient_id: '6282' },
                                    { status: 'read' }
                                ]
                            }
                        }
                    ]
                }
            ]
        }
        expect(parseStatusUpdates(payload)).toEqual([
            { messageId: 'wamid.1', status: 'delivered', recipient: '6281', timestamp: '1701' },
            { messageId: 'wamid.2', status: 'read', recipient: '6282', timestamp: undefined }
        ])
        expect(parseStatusUpdates({})).toEqual([])
    })

    it('reports configuration status', () => {
        delete process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID
        delete process.env.ARUS_WHATSAPP_ACCESS_TOKEN
        expect(isWhatsAppConfigured()).toBe(false)
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        expect(isWhatsAppConfigured()).toBe(true)
    })

    it('sends a message through the Graph API', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        process.env.ARUS_WHATSAPP_API_URL = 'https://graph.test/v1'
        const fetchMock = jest.fn().mockResolvedValue({ ok: true, json: async () => ({ messages: [{ id: 'wamid.out' }] }) })
        ;(global as any).fetch = fetchMock

        const result = await sendWhatsAppMessage('6281', 'halo')

        expect(result).toEqual({ messages: [{ id: 'wamid.out' }] })
        expect(fetchMock).toHaveBeenCalledWith('https://graph.test/v1/pn1/messages', expect.objectContaining({ method: 'POST' }))
        const body = JSON.parse(fetchMock.mock.calls[0][1].body)
        expect(body).toMatchObject({ messaging_product: 'whatsapp', to: '6281', text: { body: 'halo' } })
    })

    it('throws a clear error when not configured', async () => {
        delete process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID
        delete process.env.ARUS_WHATSAPP_ACCESS_TOKEN
        await expect(sendWhatsAppMessage('1', 'x')).rejects.toThrow('WhatsApp is not configured')
    })

    it('throws on API error responses', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        ;(global as any).fetch = jest.fn().mockResolvedValue({ ok: false, status: 400, text: async () => 'bad request' })
        await expect(sendWhatsAppMessage('1', 'x')).rejects.toThrow('WhatsApp send failed (400): bad request')
    })

    it('auto-replies to incoming messages when configured', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        process.env.ARUS_WHATSAPP_AUTO_REPLY = 'terima kasih'
        const fetchMock = jest.fn().mockResolvedValue({ ok: true, json: async () => ({}) })
        ;(global as any).fetch = fetchMock

        await handleIncomingMessages([{ from: '6281', text: 'halo', messageId: 'wamid.1' }])

        expect(fetchMock).toHaveBeenCalledTimes(1)
    })

    it('builds a minimal prediction request', () => {
        const req = buildChatflowRequest({ chatflowId: 'cf-1', text: 'halo', chatId: 'wa-6281' })
        expect(req.params).toEqual({ id: 'cf-1' })
        expect(req.body).toEqual({ question: 'halo', chatId: 'wa-6281', overrideConfig: {} })
        expect(req.user).toBeDefined()
        expect(req.get('host')).toBeTruthy()
        expect(req.get('x-forwarded-proto')).toBe('http')
        expect(req.get('unknown-header')).toBeUndefined()
    })

    it('extracts reply text from prediction responses', () => {
        expect(extractReplyText({ text: 'jawaban' })).toBe('jawaban')
        expect(extractReplyText({ json: { text: 'dari json' } })).toBe('dari json')
        expect(extractReplyText('string reply')).toBe('string reply')
        expect(extractReplyText({})).toBe('')
        expect(extractReplyText(undefined)).toBe('')
    })

    it('routes incoming messages through the configured chatflow and sends the reply', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        process.env.ARUS_WHATSAPP_CHATFLOW_ID = 'cf-1'
        delete process.env.ARUS_WHATSAPP_AUTO_REPLY
        delete process.env.ARUS_WHATSAPP_MONTHLY_QUOTA
        const predictionsServices = (await import('../../services/predictions')).default as any
        predictionsServices.buildChatflow.mockResolvedValue({ text: 'jawaban AI' })
        const fetchMock = jest.fn().mockResolvedValue({ ok: true, json: async () => ({}) })
        ;(global as any).fetch = fetchMock

        await handleIncomingMessages([{ from: '6281', text: 'berapa ongkir?', messageId: 'wamid.1' }])

        expect(predictionsServices.buildChatflow).toHaveBeenCalledWith(
            expect.objectContaining({ params: { id: 'cf-1' }, body: expect.objectContaining({ question: 'berapa ongkir?', chatId: 'wa-6281' }) }),
            'EXTERNAL'
        )
        const body = JSON.parse(fetchMock.mock.calls[0][1].body)
        expect(body.text.body).toBe('jawaban AI')
        expect(repository.save).toHaveBeenCalledWith(expect.objectContaining({ direction: 'outbound', chatflowId: 'cf-1' }))
    })

    it('computes the month key in UTC', () => {
        expect(currentMonthKey(new Date('2026-12-23T10:00:00Z'))).toBe('2026-12')
        expect(currentMonthKey(new Date('2027-01-01T00:00:00Z'))).toBe('2027-01')
    })

    it('evaluates quota limits', () => {
        expect(isQuotaExceeded(5, 5)).toBe(true)
        expect(isQuotaExceeded(4, 5)).toBe(false)
        expect(isQuotaExceeded(999, 0)).toBe(false)
    })

    it('counts monthly outgoing messages for a chatflow', async () => {
        repository.count.mockResolvedValue(3)
        await expect(countMonthlyOutgoingMessages('cf-1', '2026-12')).resolves.toBe(3)
        expect(repository.count).toHaveBeenCalledWith({ where: { chatflowId: 'cf-1', direction: 'outbound', monthKey: '2026-12' } })
    })

    it('records a message with the current month key', async () => {
        await recordWhatsAppMessage({ chatflowId: 'cf-1', contact: '6281', direction: 'outbound' as any, text: 'halo' })
        expect(repository.create).toHaveBeenCalledWith(
            expect.objectContaining({ chatflowId: 'cf-1', contact: '6281', direction: 'outbound', text: 'halo', monthKey: currentMonthKey() })
        )
        expect(repository.save).toHaveBeenCalled()
    })

    it('skips the reply when the monthly quota is reached', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        process.env.ARUS_WHATSAPP_CHATFLOW_ID = 'cf-1'
        process.env.ARUS_WHATSAPP_MONTHLY_QUOTA = '1'
        repository.count.mockResolvedValue(1)
        const fetchMock = jest.fn()
        ;(global as any).fetch = fetchMock
        const predictionsServices = (await import('../../services/predictions')).default as any

        await handleIncomingMessages([{ from: '6281', text: 'halo', messageId: 'wamid.1' }])

        expect(predictionsServices.buildChatflow).not.toHaveBeenCalled()
        expect(fetchMock).not.toHaveBeenCalled()
    })

    it('extracts the phone number id from the webhook payload', () => {
        expect(parsePhoneNumberId({ entry: [{ changes: [{ value: { metadata: { phone_number_id: 'pn-9' } } }] }] })).toBe('pn-9')
        expect(parsePhoneNumberId({})).toBeUndefined()
    })

    it('resolves the tenant for a phone number id', async () => {
        const tenant = { id: 't1', phoneNumberId: 'pn-9', chatflowId: 'cf-t', monthlyQuota: 0, enabled: true }
        repository.findOneBy.mockResolvedValue(tenant)
        await expect(resolveTenant('pn-9')).resolves.toBe(tenant)
        expect(repository.findOneBy).toHaveBeenCalledWith({ phoneNumberId: 'pn-9' })
        await expect(resolveTenant(undefined)).resolves.toBeUndefined()
        repository.findOneBy.mockResolvedValue(null)
        await expect(resolveTenant('pn-unknown')).resolves.toBeUndefined()
    })

    it('enforces the per-tenant quota', async () => {
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        delete process.env.ARUS_WHATSAPP_CHATFLOW_ID
        repository.findOneBy.mockResolvedValue({ id: 't1', phoneNumberId: 'pn-9', chatflowId: 'cf-tenant', monthlyQuota: 2, enabled: true })
        repository.count.mockResolvedValue(2)
        const fetchMock = jest.fn()
        ;(global as any).fetch = fetchMock
        const predictionsServices = (await import('../../services/predictions')).default as any

        await handleIncomingMessages([{ from: '6281', text: 'halo', messageId: 'w' }], { phoneNumberId: 'pn-9' })

        expect(repository.count).toHaveBeenCalledWith(expect.objectContaining({ where: expect.objectContaining({ chatflowId: 'cf-tenant' }) }))
        expect(predictionsServices.buildChatflow).not.toHaveBeenCalled()
        expect(fetchMock).not.toHaveBeenCalled()
    })

    it('ignores messages for a disabled tenant', async () => {
        repository.findOneBy.mockResolvedValue({ id: 't1', phoneNumberId: 'pn-9', chatflowId: 'cf-tenant', monthlyQuota: 0, enabled: false })
        const predictionsServices = (await import('../../services/predictions')).default as any

        await handleIncomingMessages([{ from: '6281', text: 'halo', messageId: 'w' }], { phoneNumberId: 'pn-9' })

        expect(predictionsServices.buildChatflow).not.toHaveBeenCalled()
    })

    it('creates and updates tenants', async () => {
        repository.save.mockImplementation(async (record) => record)

        await createWhatsAppTenant({ name: 'Toko A', phoneNumberId: 'pn-1', chatflowId: 'cf-1' })
        expect(repository.create).toHaveBeenCalledWith(expect.objectContaining({ name: 'Toko A', monthlyQuota: 0, enabled: true }))

        repository.findOneBy.mockResolvedValue({ id: 't1', name: 'Old', phoneNumberId: 'pn-1', chatflowId: 'cf-1', monthlyQuota: 0, enabled: true })
        const updated = await updateWhatsAppTenant('t1', { name: 'New', monthlyQuota: 50 })
        expect(updated).toMatchObject({ name: 'New', monthlyQuota: 50 })

        repository.findOneBy.mockResolvedValue(null)
        await expect(updateWhatsAppTenant('missing', { name: 'X' })).rejects.toThrow('not found')
    })

    it('lists messages with filters and clamps the limit', async () => {
        repository.find.mockResolvedValue([])
        await listWhatsAppMessages({ chatflowId: 'cf-1', direction: 'outbound' as any, limit: 1000, offset: 5 })
        expect(repository.find).toHaveBeenCalledWith({
            where: { chatflowId: 'cf-1', direction: 'outbound' },
            order: { createdDate: 'DESC' },
            take: 200,
            skip: 5
        })
    })

    it('reports quota status with tenant override and env fallback', async () => {
        repository.count.mockResolvedValue(5)
        repository.findOneBy.mockResolvedValue({ id: 't1', chatflowId: 'cf-1', monthlyQuota: 10 })
        await expect(getWhatsAppQuotaStatus('cf-1')).resolves.toMatchObject({ chatflowId: 'cf-1', used: 5, quota: 10, exceeded: false })

        repository.findOneBy.mockResolvedValue(null)
        process.env.ARUS_WHATSAPP_MONTHLY_QUOTA = '3'
        await expect(getWhatsAppQuotaStatus('cf-1')).resolves.toMatchObject({ used: 5, quota: 3, exceeded: true })
    })

    it('tops up tenant quota with validation', async () => {
        repository.findOneBy.mockResolvedValue({ id: 't1', chatflowId: 'cf-1', monthlyQuota: 10 })
        repository.save.mockImplementation(async (record) => record)

        await expect(topUpTenantQuota('t1', 5)).resolves.toMatchObject({ monthlyQuota: 15 })
        await expect(topUpTenantQuota('t1', 0)).rejects.toThrow('between 1 and 100000')
        await expect(topUpTenantQuota('t1', 1.5)).rejects.toThrow('between 1 and 100000')
    })

    it('manages contact modes', async () => {
        repository.findOneBy.mockResolvedValue(null)
        repository.save.mockImplementation(async (record) => record)

        await expect(getContactMode('cf-1', '6281')).resolves.toBe('bot')
        const created = await setContactMode('cf-1', '6281', 'human' as any)
        expect(created).toMatchObject({ mode: 'human' })
        expect(repository.create).toHaveBeenCalledWith(expect.objectContaining({ chatflowId: 'cf-1', contact: '6281', mode: 'human' }))

        repository.findOneBy.mockResolvedValue({ id: 'cs1', chatflowId: 'cf-1', contact: '6281', mode: 'bot' })
        const updated = await setContactMode('cf-1', '6281', 'human' as any)
        expect(updated).toMatchObject({ id: 'cs1', mode: 'human' })
    })

    it('does not reply to media messages without caption', async () => {
        process.env.ARUS_WHATSAPP_CHATFLOW_ID = 'cf-1'
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        repository.findOneBy.mockResolvedValue(null)
        const fetchMock = jest.fn()
        ;(global as any).fetch = fetchMock
        const predictionsServices = (await import('../../services/predictions')).default as any

        await handleIncomingMessages([{ from: '6281', text: '', messageId: 'w1', type: 'image' }])

        expect(predictionsServices.buildChatflow).not.toHaveBeenCalled()
        expect(fetchMock).not.toHaveBeenCalled()
        expect(repository.save).toHaveBeenCalledWith(expect.objectContaining({ direction: 'inbound', text: '[image]' }))
    })

    it('skips bot replies for contacts handled by a human and records inbound messages', async () => {
        process.env.ARUS_WHATSAPP_CHATFLOW_ID = 'cf-1'
        process.env.ARUS_WHATSAPP_PHONE_NUMBER_ID = 'pn1'
        process.env.ARUS_WHATSAPP_ACCESS_TOKEN = 'tok'
        repository.findOneBy.mockImplementation(async (where: Record<string, unknown>) => {
            if ('contact' in where) return { id: 'cs1', chatflowId: 'cf-1', contact: where.contact, mode: 'human' }
            return null
        })
        const fetchMock = jest.fn()
        ;(global as any).fetch = fetchMock
        const predictionsServices = (await import('../../services/predictions')).default as any

        await handleIncomingMessages([{ from: '6281', text: 'halo', messageId: 'w1' }])

        expect(predictionsServices.buildChatflow).not.toHaveBeenCalled()
        expect(fetchMock).not.toHaveBeenCalled()
        expect(repository.save).toHaveBeenCalledWith(expect.objectContaining({ direction: 'inbound', contact: '6281' }))
    })
})
