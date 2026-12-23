import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddPermissionsToApiKey1784000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" ADD COLUMN IF NOT EXISTS "permissions" TEXT NOT NULL DEFAULT '[]';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" DROP COLUMN IF EXISTS "permissions";`)
    }
}
