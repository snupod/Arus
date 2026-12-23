import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToEvaluator1782000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "evaluator" ADD COLUMN IF NOT EXISTS "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "evaluator" DROP COLUMN IF EXISTS "workspaceId";`)
    }
}
