import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToMissingEntities1783000000003 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `apikey` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `apikey` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `assistant` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `assistant` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `credential` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `credential` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `custom_template` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `custom_template` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `dataset` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `dataset` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `document_store` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `document_store` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `evaluation` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `evaluation` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `execution` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `execution` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `tool` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `tool` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
        await queryRunner.query('ALTER TABLE `variable` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `variable` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `apikey` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `assistant` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `credential` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `custom_template` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `dataset` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `document_store` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `evaluation` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `execution` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `tool` DROP COLUMN `workspaceId`;')
        await queryRunner.query('ALTER TABLE `variable` DROP COLUMN `workspaceId`;')
    }
}
