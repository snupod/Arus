import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToEvaluator1782000000002 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `evaluator` ADD COLUMN `workspaceId` TEXT;')
        await queryRunner.query("UPDATE `evaluator` SET `workspaceId` = 'default' WHERE `workspaceId` IS NULL;")
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query('ALTER TABLE `evaluator` DROP COLUMN `workspaceId`;')
    }
}
