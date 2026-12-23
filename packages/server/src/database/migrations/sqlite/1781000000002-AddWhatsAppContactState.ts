import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppContactState1781000000002 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS "whatsapp_contact_state" (
                "id" varchar PRIMARY KEY NOT NULL,
                "chatflowId" varchar NOT NULL,
                "contact" varchar NOT NULL,
                "mode" varchar(16) NOT NULL DEFAULT 'bot',
                "createdDate" datetime NOT NULL DEFAULT (datetime('now')),
                "updatedDate" datetime NOT NULL DEFAULT (datetime('now'))
            );
        `)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_contact_state_chatflowId" ON "whatsapp_contact_state" ("chatflowId");`)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_contact_state_contact" ON "whatsapp_contact_state" ("contact");`)
        await queryRunner.query(`CREATE UNIQUE INDEX IF NOT EXISTS "IDX_whatsapp_contact_state_chatflow_contact" ON "whatsapp_contact_state" ("chatflowId", "contact");`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS "whatsapp_contact_state"`)
    }
}
