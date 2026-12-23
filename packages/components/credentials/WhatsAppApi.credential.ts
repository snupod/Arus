import { INodeParams, INodeCredential } from '../src/Interface'

class WhatsAppApiCredential implements INodeCredential {
    label: string
    name: string
    version: number
    description: string
    inputs: INodeParams[]

    constructor() {
        this.label = 'WhatsApp API'
        this.name = 'whatsAppApi'
        this.version = 1.0
        this.description = 'Kredensial WhatsApp Cloud API (Meta)'
        this.inputs = [
            {
                label: 'Access Token',
                name: 'accessToken',
                type: 'password'
            },
            {
                label: 'Phone Number ID',
                name: 'phoneNumberId',
                type: 'string'
            },
            {
                label: 'Webhook Verify Token',
                name: 'verifyToken',
                type: 'password',
                optional: true
            }
        ]
    }
}

module.exports = { credClass: WhatsAppApiCredential }
