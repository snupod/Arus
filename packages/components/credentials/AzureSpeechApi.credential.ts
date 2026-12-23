import { INodeParams, INodeCredential } from '../src/Interface'

class AzureSpeechApiCredential implements INodeCredential {
    label: string
    name: string
    version: number
    description: string
    inputs: INodeParams[]

    constructor() {
        this.label = 'Azure Speech API'
        this.name = 'azureSpeechApi'
        this.version = 1.0
        this.description = 'Kredensial Azure AI Speech untuk Text-to-Speech'
        this.inputs = [
            {
                label: 'API Key',
                name: 'azureSpeechApiKey',
                type: 'password'
            },
            {
                label: 'Region',
                name: 'azureSpeechRegion',
                type: 'string',
                placeholder: 'eastus'
            }
        ]
    }
}

module.exports = { credClass: AzureSpeechApiCredential }
