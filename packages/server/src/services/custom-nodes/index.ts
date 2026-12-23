import { StatusCodes } from 'http-status-codes'
import { CustomNode } from '../../database/entities/CustomNode'
import { getWorkspaceSearchOptions } from '../../core/access'
import { InternalArusError } from '../../errors/internalArusError'
import { getErrorMessage } from '../../errors/utils'
import { getRunningExpressApp } from '../../utils/getRunningExpressApp'

const serializeInputs = (inputs: any): string => {
    if (inputs === undefined || inputs === null) return '[]'
    return typeof inputs === 'string' ? inputs : JSON.stringify(inputs)
}

const getAllCustomNodes = async (workspaceId?: string) => {
    try {
        const appServer = getRunningExpressApp()
        return await appServer.AppDataSource.getRepository(CustomNode).find({
            ...getWorkspaceSearchOptions(workspaceId),
            order: { updatedDate: 'DESC' }
        })
    } catch (error) {
        throw new InternalArusError(
            StatusCodes.INTERNAL_SERVER_ERROR,
            `Error: customNodesService.getAllCustomNodes - ${getErrorMessage(error)}`
        )
    }
}

const getCustomNode = async (id: string, workspaceId?: string) => {
    try {
        const appServer = getRunningExpressApp()
        const customNode = await appServer.AppDataSource.getRepository(CustomNode).findOneBy({
            id,
            ...getWorkspaceSearchOptions(workspaceId)
        })
        if (!customNode) throw new InternalArusError(StatusCodes.NOT_FOUND, `Custom node ${id} not found`)
        return customNode
    } catch (error) {
        if (error instanceof InternalArusError) throw error
        throw new InternalArusError(
            StatusCodes.INTERNAL_SERVER_ERROR,
            `Error: customNodesService.getCustomNode - ${getErrorMessage(error)}`
        )
    }
}

const createCustomNode = async (body: any, workspaceId: string) => {
    try {
        const appServer = getRunningExpressApp()
        const entity = appServer.AppDataSource.getRepository(CustomNode).create({
            name: body.name,
            description: body.description ?? '',
            inputs: serializeInputs(body.inputs),
            code: body.code ?? '',
            workspaceId
        })
        return await appServer.AppDataSource.getRepository(CustomNode).save(entity)
    } catch (error) {
        throw new InternalArusError(
            StatusCodes.INTERNAL_SERVER_ERROR,
            `Error: customNodesService.createCustomNode - ${getErrorMessage(error)}`
        )
    }
}

const updateCustomNode = async (id: string, body: any, workspaceId: string) => {
    try {
        const appServer = getRunningExpressApp()
        const repo = appServer.AppDataSource.getRepository(CustomNode)
        const customNode = await repo.findOneBy({ id, ...getWorkspaceSearchOptions(workspaceId) })
        if (!customNode) throw new InternalArusError(StatusCodes.NOT_FOUND, `Custom node ${id} not found`)

        if (body.name !== undefined) customNode.name = body.name
        if (body.description !== undefined) customNode.description = body.description
        if (body.inputs !== undefined) customNode.inputs = serializeInputs(body.inputs)
        if (body.code !== undefined) customNode.code = body.code

        return await repo.save(customNode)
    } catch (error) {
        if (error instanceof InternalArusError) throw error
        throw new InternalArusError(
            StatusCodes.INTERNAL_SERVER_ERROR,
            `Error: customNodesService.updateCustomNode - ${getErrorMessage(error)}`
        )
    }
}

const deleteCustomNode = async (id: string, workspaceId: string) => {
    try {
        const appServer = getRunningExpressApp()
        return await appServer.AppDataSource.getRepository(CustomNode).delete({ id, ...getWorkspaceSearchOptions(workspaceId) })
    } catch (error) {
        throw new InternalArusError(
            StatusCodes.INTERNAL_SERVER_ERROR,
            `Error: customNodesService.deleteCustomNode - ${getErrorMessage(error)}`
        )
    }
}

export default {
    getAllCustomNodes,
    getCustomNode,
    createCustomNode,
    updateCustomNode,
    deleteCustomNode
}
