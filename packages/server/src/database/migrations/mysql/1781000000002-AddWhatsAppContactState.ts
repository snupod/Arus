import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppContactState1781000000002 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS \`whatsapp_contact_state\` (
                \`id\` varchar(36) NOT NULL,
                \`chatflowId\` varchar(255) NOT NULL,
                \`contact\` varchar(255) NOT NULL,
                \`mode\` varchar(16) NOT NULL DEFAULT 'bot',
                \`createdDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
                \`updatedDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
                PRIMARY KEY (\`id\`)
            );
        `)
        await queryRunner.query(`CREATE INDEX \`IDX_whatsapp_contact_state_chatflowId\` ON \`whatsapp_contact_state\` (\`chatflowId\`);`)
        await queryRunner.query(`CREATE INDEX \`IDX_whatsapp_contact_state_contact\` ON \`whatsapp_contact_state\` (\`contact\`);`)
        await queryRunner.query(`CREATE UNIQUE INDEX \`IDX_whatsapp_contact_state_chatflow_contact\` ON \`whatsapp_contact_state\` (\`chatflowId\`, \`contact\`);`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS \`whatsapp_contact_state\``)
    }
}
