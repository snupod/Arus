import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppTenant1781000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS \`whatsapp_tenant\` (
                \`id\` varchar(36) NOT NULL,
                \`name\` varchar(255) NOT NULL,
                \`phoneNumberId\` varchar(255) NOT NULL,
                \`chatflowId\` varchar(255) NOT NULL,
                \`monthlyQuota\` int NOT NULL DEFAULT 0,
                \`enabled\` tinyint(1) NOT NULL DEFAULT 1,
                \`createdDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
                \`updatedDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
                PRIMARY KEY (\`id\`)
            );
        `)
        await queryRunner.query(`CREATE UNIQUE INDEX \`IDX_whatsapp_tenant_phoneNumberId\` ON \`whatsapp_tenant\` (\`phoneNumberId\`);`)
        await queryRunner.query(`CREATE INDEX \`IDX_whatsapp_tenant_chatflowId\` ON \`whatsapp_tenant\` (\`chatflowId\`);`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS \`whatsapp_tenant\``)
    }
}
