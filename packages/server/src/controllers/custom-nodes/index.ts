import { NextFunction, Request, Response } from 'express'
import { StatusCodes } from 'http-status-codes'
import { InternalArusError } from '../../errors/internalArusError'
import customNodesService from '../../services/custom-nodes'

const getWorkspaceId = (req: Request): string => {
    const workspaceId = req.user?.activeWorkspaceId
    if (!workspaceId) {
        throw new InternalArusError(StatusCodes.NOT_FOUND, `Workspace not found!`)
    }
    return workspaceId
}

const getAllCustomNodes = async (req: Request, res: Response, next: NextFunction) => {
    try {
        const apiResponse = await customNodesService.getAllCustomNodes(req.user?.activeWorkspaceId)
        return res.json(apiResponse)
    } catch (error) {
        next(error)
    }
}

const getCustomNode = async (req: Request, res: Response, next: NextFunction) => {
    try {
        if (!req.params.id) {
            throw new InternalArusError(StatusCodes.PRECONDITION_FAILED, `Error: customNodesController.getCustomNode - id not provided!`)
        }
        const apiResponse = await customNodesService.getCustomNode(req.params.id, req.user?.activeWorkspaceId)
        return res.json(apiResponse)
    } catch (error) {
        next(error)
    }
}

const createCustomNode = async (req: Request, res: Response, next: NextFunction) => {
    try {
        if (!req.body || !req.body.name) {
            throw new InternalArusError(StatusCodes.PRECONDITION_FAILED, `Error: customNodesController.createCustomNode - name not provided!`)
        }
        const apiResponse = await customNodesService.createCustomNode(req.body, getWorkspaceId(req))
        return res.json(apiResponse)
    } catch (error) {
        next(error)
    }
}

const updateCustomNode = async (req: Request, res: Response, next: NextFunction) => {
    try {
        if (!req.params.id) {
            throw new InternalArusError(StatusCodes.PRECONDITION_FAILED, `Error: customNodesController.updateCustomNode - id not provided!`)
        }
        const apiResponse = await customNodesService.updateCustomNode(req.params.id, req.body, getWorkspaceId(req))
        return res.json(apiResponse)
    } catch (error) {
        next(error)
    }
}

const deleteCustomNode = async (req: Request, res: Response, next: NextFunction) => {
    try {
        if (!req.params.id) {
            throw new InternalArusError(StatusCodes.PRECONDITION_FAILED, `Error: customNodesController.deleteCustomNode - id not provided!`)
        }
        const apiResponse = await customNodesService.deleteCustomNode(req.params.id, getWorkspaceId(req))
        return res.json(apiResponse)
    } catch (error) {
        next(error)
    }
}

export default {
    getAllCustomNodes,
    getCustomNode,
    createCustomNode,
    updateCustomNode,
    deleteCustomNode
}
