import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppMessageLog1781000000000 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS "whatsapp_message_log" (
                "id" varchar PRIMARY KEY NOT NULL,
                "chatflowId" varchar NOT NULL,
                "contact" varchar NOT NULL,
                "direction" varchar(16) NOT NULL,
                "text" text,
                "monthKey" varchar(7) NOT NULL,
                "createdDate" datetime NOT NULL DEFAULT (datetime('now'))
            );
        `)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_message_log_chatflowId" ON "whatsapp_message_log" ("chatflowId");`)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_message_log_contact" ON "whatsapp_message_log" ("contact");`)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_message_log_monthKey" ON "whatsapp_message_log" ("monthKey");`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS "whatsapp_message_log"`)
    }
}
