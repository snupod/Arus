import { Args } from '@oclif/core'
import bcrypt from 'bcryptjs'
import logger from '../utils/logger'
import { BaseCommand } from './base'

export default class user extends BaseCommand {
    static args = {
        password: Args.string({
            description: 'Password to hash for ARUS_ADMIN_PASSWORD_HASH'
        })
    }

    async run(): Promise<void> {
        const { args } = await this.parse(user)
        try {
            if (!args.password) {
                logger.info('Arus uses a single admin account configured by environment variables:')
                logger.info('- ARUS_ADMIN_EMAIL (default: admin@arus.local)')
                logger.info('- ARUS_ADMIN_PASSWORD (plain text, development only)')
                logger.info('- ARUS_ADMIN_PASSWORD_HASH (bcrypt hash, recommended)')
                logger.info('Run `pnpm user --password "myPassword"` to generate a bcrypt hash.')
                return
            }
            const hash = await bcrypt.hash(args.password, 10)
            logger.info(`ARUS_ADMIN_PASSWORD_HASH=${hash}`)
        } finally {
            await this.gracefullyExit()
        }
    }
}
