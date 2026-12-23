import { NextFunction, Request, Response } from 'express'

/**
 * Clean-room access helpers for the Arus open-source core.
 *
 * Arus OSS is single-tenant and has no role-based access control layer.
 * Routes still declare permission names for API compatibility, but access
 * is granted to any authenticated user (the session middleware attaches
 * `req.user`; API-key protected public endpoints are handled elsewhere).
 */

const isAuthenticated = (req: Request): boolean => Boolean(req.user)

const forbidden = (res: Response) => res.status(403).json({ message: 'Forbidden' })

export const checkPermission = (_permission: string) => {
    return (req: Request, res: Response, next: NextFunction) => {
        if (isAuthenticated(req)) return next()
        return forbidden(res)
    }
}

export const checkAnyPermission = (permissions: string) => {
    const anyOf = permissions.split(',')
    return (req: Request, res: Response, next: NextFunction) => {
        if (isAuthenticated(req)) return next()
        return forbidden(res)
    }
}

/**
 * Workspace scoping helpers. A single-tenant deployment keeps one implicit
 * workspace, so no additional query filters are needed.
 */
export const getWorkspaceSearchOptions = (_workspaceId?: string): Record<string, never> => ({})

export const getWorkspaceSearchOptionsFromReq = (_req: Request): Record<string, never> => ({})
