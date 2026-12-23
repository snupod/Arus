import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddPermissionsToApiKey1784000000002 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `apikey` ADD COLUMN `permissions` TEXT;')
        await queryRunner.query("UPDATE `apikey` SET `permissions` = '[]' WHERE `permissions` IS NULL;")
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `apikey` DROP COLUMN `permissions`;')
    }
}
