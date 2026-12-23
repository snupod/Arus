import { MigrationInterface, QueryRunner } from 'typeorm'

export class AddCustomNode1785000000002 implements MigrationInterface {
    public async up(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(
            `CREATE TABLE IF NOT EXISTS \`custom_node\` (
                \`id\` varchar(36) NOT NULL,
                \`name\` varchar(255) NOT NULL,
                \`description\` text,
                \`inputs\` text NOT NULL,
                \`code\` text NOT NULL,
                \`createdDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
                \`updatedDate\` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
                \`workspaceId\` varchar(36) NOT NULL,
                PRIMARY KEY (\`id\`)
            ) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;`
        )
        await queryRunner.query(`CREATE INDEX \`IDX_custom_node_workspace_updated\` ON \`custom_node\` (\`workspaceId\`, \`updatedDate\`);`)
    }

    public async down(queryRunner: QueryRunner): Promise<void> {
        await queryRunner.query(`DROP INDEX \`IDX_custom_node_workspace_updated\` ON \`custom_node\``)
        await queryRunner.query(`DROP TABLE IF EXISTS \`custom_node\``)
    }
}
