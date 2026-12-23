import express from 'express'
import logger from '../utils/logger'
import {
    buildSessionUser,
    clearSessionCookie,
    setSessionCookie,
    signSessionToken,
    usesDefaultAdminPassword,
    verifyAdminCredentials,
    verifyToken,
    ArusSessionUser
} from './auth'

const authRouter = express.Router()

authRouter.post('/login', async (req, res) => {
    const email = req.body?.email
    const password = req.body?.password
    const valid = await verifyAdminCredentials(email, password)
    if (!valid) {
        return res.status(401).json({ message: 'Unknown Username or Password' })
    }
    if (usesDefaultAdminPassword()) {
        logger.warn('Auth is using the default admin password. Set ARUS_ADMIN_PASSWORD or ARUS_ADMIN_PASSWORD_HASH.')
    }
    const user = buildSessionUser(email)
    setSessionCookie(res, signSessionToken(user))
    return res.json({ user })
})

authRouter.post('/logout', (_req, res) => {
    clearSessionCookie(res)
    return res.json({ message: 'Logged out' })
})

authRouter.get('/me', verifyToken, (req, res) => {
    return res.json({ user: req.user })
})

authRouter.post('/refreshToken', verifyToken, (req, res) => {
    const user = req.user as ArusSessionUser
    setSessionCookie(res, signSessionToken(user))
    return res.json({ user })
})

export default authRouter
