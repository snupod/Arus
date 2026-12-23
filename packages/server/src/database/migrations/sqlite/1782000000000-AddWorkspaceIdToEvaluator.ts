import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddWorkspaceIdToEvaluator1782000000000 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "evaluator" ADD COLUMN "workspaceId" TEXT NOT NULL DEFAULT 'default';`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`ALTER TABLE "evaluator" DROP COLUMN "workspaceId";`)
    }
}
