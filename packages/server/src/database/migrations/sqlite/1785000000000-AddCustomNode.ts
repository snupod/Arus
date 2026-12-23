import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddCustomNode1785000000000 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(
            `CREATE TABLE IF NOT EXISTS "custom_node" (
                "id" varchar PRIMARY KEY NOT NULL,
                "name" varchar NOT NULL,
                "description" text,
                "inputs" text NOT NULL DEFAULT '[]',
                "code" text NOT NULL,
                "createdDate" datetime NOT NULL DEFAULT (datetime('now')),
                "updatedDate" datetime NOT NULL DEFAULT (datetime('now')),
                "workspaceId" text NOT NULL
            );`
        )
        await queryRunner.query(`CREATE INDEX IF NOT EXISTS "IDX_custom_node_workspace_updated" ON "custom_node" ("workspaceId", "updatedDate");`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP INDEX IF EXISTS "IDX_custom_node_workspace_updated"`)
        await queryRunner.query(`DROP TABLE IF EXISTS "custom_node"`)
    }
}
