import bcrypt from 'bcryptjs'
import crypto from 'crypto'
import { NextFunction, Request, Response } from 'express'
import fs from 'fs'
import path from 'path'
import { getUserHome } from '../utils'
import { DEFAULT_WORKSPACE_ID } from './tenant'

/**
 * Clean-room authentication for the Arus open-source core.
 *
 * Single admin account configured through environment variables:
 * - ARUS_ADMIN_EMAIL           (default: admin@arus.local)
 * - ARUS_ADMIN_PASSWORD        (plain text, for local development)
 * - ARUS_ADMIN_PASSWORD_HASH   (bcrypt hash, preferred in production)
 * - ARUS_JWT_SECRET           (optional; otherwise a secret is generated
 *                              once and stored at ~/.arus/jwt-secret)
 */

export const AUTH_COOKIE_NAME = 'token'
const DEFAULT_ADMIN_EMAIL = 'admin@arus.local'

export interface ArusSessionUser {
    id: string
    email: string
    name: string
    roleId: string
    activeOrganizationId: string
    activeOrganizationSubscriptionId: string
    activeOrganizationCustomerId: string
    activeOrganizationProductId: string
    isOrganizationAdmin: boolean
    activeWorkspaceId: string
    activeWorkspace: string
    assignedWorkspaces: { id: string; name: string; role: string; organizationId: string }[]
    permissions: string[]
    features?: Record<string, string>
}

let cachedSecret: string | undefined

const secretFilePath = (): string => path.join(getUserHome(), '.arus', 'jwt-secret')

export const getJwtSecret = (): string => {
    if (cachedSecret) return cachedSecret
    if (process.env.ARUS_JWT_SECRET) {
        cachedSecret = process.env.ARUS_JWT_SECRET
        return cachedSecret
    }
    const file = secretFilePath()
    try {
        if (fs.existsSync(file)) {
            const fromFile = fs.readFileSync(file, 'utf-8').trim()
            if (fromFile) {
                cachedSecret = fromFile
                return cachedSecret
            }
        }
        const generated = crypto.randomBytes(48).toString('hex')
        fs.mkdirSync(path.dirname(file), { recursive: true })
        fs.writeFileSync(file, generated, { mode: 0o600 })
        cachedSecret = generated
        return generated
    } catch {
        // Fall back to an ephemeral secret: sessions will not survive a restart.
        cachedSecret = crypto.randomBytes(48).toString('hex')
        return cachedSecret
    }
}

export const initAuthSecrets = async (): Promise<void> => {
    getJwtSecret()
}

export const buildSessionUser = (email: string, overrides: Partial<ArusSessionUser> = {}): ArusSessionUser => ({
    id: 'admin',
    email,
    name: 'Admin',
    roleId: 'admin',
    // Single-tenant: controllers require a non-empty org id, but DEFAULT_ORGANIZATION_ID
    // stays empty for storage paths - so the session reuses the default workspace id.
    activeOrganizationId: DEFAULT_WORKSPACE_ID,
    activeOrganizationSubscriptionId: '',
    activeOrganizationCustomerId: '',
    activeOrganizationProductId: '',
    isOrganizationAdmin: true,
    activeWorkspaceId: 'default',
    activeWorkspace: 'Default',
    assignedWorkspaces: [],
    permissions: [],
    ...overrides
})

export const verifyAdminCredentials = async (email: string, password: string): Promise<boolean> => {
    const adminEmail = process.env.ARUS_ADMIN_EMAIL || DEFAULT_ADMIN_EMAIL
    if (!email || !password) return false
    if (email.toLowerCase() !== adminEmail.toLowerCase()) return false

    const hash = process.env.ARUS_ADMIN_PASSWORD_HASH
    if (hash) return bcrypt.compare(password, hash)

    const plain = process.env.ARUS_ADMIN_PASSWORD || 'admin'
    return password === plain
}

export const usesDefaultAdminPassword = (): boolean =>
    !process.env.ARUS_ADMIN_PASSWORD_HASH && !process.env.ARUS_ADMIN_PASSWORD

const TOKEN_TTL_SECONDS = 7 * 24 * 60 * 60

const base64url = (input: Buffer | string): string => Buffer.from(input).toString('base64url')

/**
 * Minimal HS256 JWT implementation on top of node:crypto.
 * Avoids the jsonwebtoken dependency chain, which is not compatible
 * with the Node runtime used by Arus.
 */
export const signJwt = (payload: Record<string, unknown>): string => {
    const header = base64url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }))
    const body = base64url(
        JSON.stringify({ ...payload, iat: Math.floor(Date.now() / 1000), exp: Math.floor(Date.now() / 1000) + TOKEN_TTL_SECONDS })
    )
    const signature = crypto.createHmac('sha256', getJwtSecret()).update(`${header}.${body}`).digest('base64url')
    return `${header}.${body}.${signature}`
}

export const verifyJwt = (token: string): Record<string, unknown> | undefined => {
    const parts = token.split('.')
    if (parts.length !== 3) return undefined
    const [header, body, signature] = parts
    const expected = crypto.createHmac('sha256', getJwtSecret()).update(`${header}.${body}`).digest('base64url')
    const given = Buffer.from(signature)
    const wanted = Buffer.from(expected)
    if (given.length !== wanted.length || !crypto.timingSafeEqual(given, wanted)) return undefined
    try {
        const payload = JSON.parse(Buffer.from(body, 'base64url').toString('utf-8')) as Record<string, unknown>
        const exp = typeof payload.exp === 'number' ? payload.exp : 0
        if (!exp || Date.now() / 1000 > exp) return undefined
        return payload
    } catch {
        return undefined
    }
}

export const signSessionToken = (user: ArusSessionUser): string =>
    signJwt({ sub: user.id, email: user.email, name: user.name })

const cookieOptions = () => {
    const secure =
        process.env.SECURE_COOKIES === 'false'
            ? false
            : process.env.NODE_ENV === 'production' || (process.env.APP_URL ?? '').startsWith('https')
    return {
        httpOnly: true,
        sameSite: 'lax' as const,
        secure,
        maxAge: 7 * 24 * 60 * 60 * 1000
    }
}

export const setSessionCookie = (res: Response, token: string): void => {
    res.cookie(AUTH_COOKIE_NAME, token, cookieOptions())
}

export const clearSessionCookie = (res: Response): void => {
    const { maxAge: _maxAge, ...options } = cookieOptions()
    res.clearCookie(AUTH_COOKIE_NAME, options)
}

export const readToken = (req: Request): string | undefined => {
    const fromCookie = (req as Request & { cookies?: Record<string, string> }).cookies?.[AUTH_COOKIE_NAME]
    if (fromCookie) return fromCookie
    const header = req.headers.authorization
    if (header?.startsWith('Bearer ')) return header.slice('Bearer '.length)
    return undefined
}

export const verifyToken = (req: Request, res: Response, next: NextFunction) => {
    const token = readToken(req)
    if (!token) return res.status(401).json({ error: 'Unauthorized Access' })
    const payload = verifyJwt(token)
    if (!payload) return res.status(401).json({ error: 'Unauthorized Access' })
    const email = typeof payload.email === 'string' ? payload.email : ''
    req.user = buildSessionUser(email)
    return next()
}

export const verifyTokenForBullMQDashboard = (req: Request, res: Response, next: NextFunction) => {
    const header = req.headers.authorization ?? ''
    if (header.startsWith('Basic ')) {
        const decoded = Buffer.from(header.slice('Basic '.length), 'base64').toString('utf-8')
        const separator = decoded.indexOf(':')
        const email = separator >= 0 ? decoded.slice(0, separator) : ''
        const password = separator >= 0 ? decoded.slice(separator + 1) : ''
        verifyAdminCredentials(email, password)
            .then((ok) => (ok ? next() : res.status(401).json({ error: 'Unauthorized Access' })))
            .catch(() => res.status(401).json({ error: 'Unauthorized Access' }))
        return
    }
    return verifyToken(req, res, next)
}

/**
 * Cookie parsing is registered by the app before this middleware; this hook
 * exists so startup keeps a single explicit auth initialization step.
 */
export const initializeAuthMiddleware = async (_app: unknown): Promise<void> => {
    initAuthSecrets()
}
