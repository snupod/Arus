import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddCustomNode1785000000001 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(
            `CREATE TABLE IF NOT EXISTS custom_node (
                id uuid NOT NULL DEFAULT uuid_generate_v4(),
                "name" varchar NOT NULL,
                "description" text,
                "inputs" text NOT NULL DEFAULT '[]',
                "code" text NOT NULL,
                "createdDate" timestamp NOT NULL DEFAULT now(),
                "updatedDate" timestamp NOT NULL DEFAULT now(),
                "workspaceId" text NOT NULL,
                CONSTRAINT "PK_custom_node_id" PRIMARY KEY (id)
            );`
        )
        await queryRunner.query(
            `CREATE INDEX IF NOT EXISTS "IDX_custom_node_workspace_updated" ON custom_node ("workspaceId", "updatedDate");`
        )
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP INDEX IF EXISTS "IDX_custom_node_workspace_updated"`)
        await queryRunner.query(`DROP TABLE IF EXISTS custom_node`)
    }
}
