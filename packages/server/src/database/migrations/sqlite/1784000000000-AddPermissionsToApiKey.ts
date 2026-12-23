import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddPermissionsToApiKey1784000000000 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" ADD COLUMN "permissions" TEXT NOT NULL DEFAULT '[]';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" DROP COLUMN "permissions";`)
    }
}
