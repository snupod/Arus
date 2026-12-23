import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWhatsAppTenant1781000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`
            CREATE TABLE IF NOT EXISTS whatsapp_tenant (
                id uuid NOT NULL DEFAULT uuid_generate_v4(),
                "name" varchar NOT NULL,
                "phoneNumberId" varchar NOT NULL,
                "chatflowId" varchar NOT NULL,
                "monthlyQuota" integer NOT NULL DEFAULT 0,
                "enabled" boolean NOT NULL DEFAULT true,
                "createdDate" timestamp NOT NULL DEFAULT now(),
                "updatedDate" timestamp NOT NULL DEFAULT now(),
                CONSTRAINT "PK_whatsapp_tenant" PRIMARY KEY (id)
            );
        `)
        await queryRunner.query(`CREATE UNIQUE INDEX IF NOT EXISTS "IDX_whatsapp_tenant_phoneNumberId" ON whatsapp_tenant ("phoneNumberId");`)
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_whatsapp_tenant_chatflowId" ON whatsapp_tenant ("chatflowId");`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP TABLE IF EXISTS whatsapp_tenant`)
    }
}
