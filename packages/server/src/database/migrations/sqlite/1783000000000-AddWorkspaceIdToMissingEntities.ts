import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToMissingEntities1783000000000 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "assistant" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "credential" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "custom_template" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "dataset" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "document_store" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "evaluation" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "execution" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "tool" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "variable" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "assistant" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "credential" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "custom_template" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "dataset" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "document_store" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "evaluation" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "execution" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "tool" DROP COLUMN "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "variable" DROP COLUMN "workspaceId";`)
    }
}
