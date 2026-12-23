import client from './client'

const getAllCustomNodes = () => client.get('/custom-nodes')
const getCustomNode = (id) => client.get(`/custom-nodes/${id}`)
const createCustomNode = (body) => client.post('/custom-nodes', body)
const updateCustomNode = (id, body) => client.put(`/custom-nodes/${id}`, body)
const deleteCustomNode = (id) => client.delete(`/custom-nodes/${id}`)

export default {
    getAllCustomNodes,
    getCustomNode,
    createCustomNode,
    updateCustomNode,
    deleteCustomNode
}
