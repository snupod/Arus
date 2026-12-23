import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToMissingEntities1783000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "assistant" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "credential" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "custom_template" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "dataset" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "document_store" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "evaluation" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "execution" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "tool" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
        await queryRunner.query(`ALTER TABLE "variable" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "apikey" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "assistant" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "credential" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "custom_template" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "dataset" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "document_store" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "evaluation" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "execution" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "tool" DROP COLUMN IF EXISTS "workspaceId";`)
        await queryRunner.query(`ALTER TABLE "variable" DROP COLUMN IF EXISTS "workspaceId";`)
    }
}
