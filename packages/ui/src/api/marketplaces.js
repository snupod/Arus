import client from './client'

const saveAsCustomTemplate = (body) => client.post('/marketplaces/custom', body)

export default {
    saveAsCustomTemplate
}
