import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppTenant1781000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS "whatsapp_tenant" (
                "id" varchar PRIMARY KEY NOT NULL,
                "name" varchar NOT NULL,
                "phoneNumberId" varchar NOT NULL,
                "chatflowId" varchar NOT NULL,
                "monthlyQuota" integer NOT NULL DEFAULT 0,
                "enabled" boolean NOT NULL DEFAULT 1,
                "createdDate" datetime NOT NULL DEFAULT (datetime('now')),
                "updatedDate" datetime NOT NULL DEFAULT (datetime('now'))
            );
        `)
        await queryRunner.query(`CREATE UNIQUE INDEX IF NOT EXISTS "IDX_whatsapp_tenant_phoneNumberId" ON "whatsapp_tenant" ("phoneNumberId");`)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_tenant_chatflowId" ON "whatsapp_tenant" ("chatflowId");`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS "whatsapp_tenant"`)
    }
}
