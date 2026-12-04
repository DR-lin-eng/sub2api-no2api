package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const modelPlazaHealthIndexMigration = "382_model_plaza_passive_health_index_notx.sql"

func executeConcurrentIndexMigration(ctx context.Context, db migrationConnection, name, stmt string) error {
	if name == modelPlazaHealthIndexMigration {
		return createModelPlazaHealthIndex(ctx, db, stmt)
	}
	_, err := db.ExecContext(ctx, stmt)
	return err
}

func createModelPlazaHealthIndex(ctx context.Context, db migrationConnection, stmt string) error {
	const prefix = "CREATE INDEX CONCURRENTLY IF NOT EXISTS "
	header, ok := strings.CutPrefix(stripSQLLineComment(stmt), prefix)
	index, relation, hasRelation := strings.Cut(header, " ON ")
	table, columns, hasColumns := strings.Cut(relation, " (")
	index = strings.TrimSpace(index)
	if !ok || !hasRelation || !hasColumns ||
		(table != "usage_logs" && table != "ops_error_logs") {
		return fmt.Errorf("unexpected model plaza health index statement")
	}

	var partitioned bool
	var schema string
	var tableOID int64
	if err := db.QueryRowContext(ctx, `
		SELECT ns.nspname, c.oid::bigint, c.relkind = 'p'
		FROM pg_class c JOIN pg_namespace ns ON ns.oid = c.relnamespace
		WHERE c.oid = to_regclass($1)
	`, table).Scan(&schema, &tableOID, &partitioned); err != nil {
		return fmt.Errorf("read index target %s: %w", table, err)
	}
	if !partitioned {
		if err := dropInvalidIndexIfPresent(ctx, db, index); err != nil {
			return err
		}
		_, err := db.ExecContext(ctx, stmt)
		return err
	}
	var exists bool
	parentIndex := pgx.Identifier{schema, index}.Sanitize()
	if err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT FROM pg_index
			WHERE indexrelid = to_regclass($1) AND indrelid = $2::oid AND indisvalid
		)
	`, parentIndex, tableOID).Scan(&exists); err != nil || exists {
		return err
	}

	// PostgreSQL can attach equivalent leaf indexes when creating the parent
	// index. Build the leaf indexes concurrently to avoid scanning tables
	// while the parent holds the metadata lock.
	rows, err := db.QueryContext(ctx, `
		SELECT ns.nspname, c.relname, c.oid::bigint
		FROM pg_partition_tree($1::oid) AS p
		JOIN pg_class c ON c.oid = p.relid
		JOIN pg_namespace ns ON ns.oid = c.relnamespace
		WHERE p.isleaf AND c.relkind = 'r'
		ORDER BY c.oid
	`, tableOID)
	if err != nil {
		return fmt.Errorf("list %s partitions: %w", table, err)
	}
	type partition struct {
		schema, name string
		oid          int64
	}
	var partitions []partition
	for rows.Next() {
		var leaf partition
		if err := rows.Scan(&leaf.schema, &leaf.name, &leaf.oid); err != nil {
			_ = rows.Close()
			return err
		}
		partitions = append(partitions, leaf)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, leaf := range partitions {
		childIndex := fmt.Sprintf("%s_%d", index, leaf.oid)
		childTable := pgx.Identifier{leaf.schema, leaf.name}.Sanitize()
		qualifiedIndex := pgx.Identifier{leaf.schema, childIndex}.Sanitize()
		var invalid bool
		if err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT FROM pg_index WHERE indexrelid = to_regclass($1) AND NOT indisvalid
			)
		`, qualifiedIndex).Scan(&invalid); err != nil {
			return err
		}
		if invalid {
			if _, err := db.ExecContext(ctx, "DROP INDEX CONCURRENTLY IF EXISTS "+qualifiedIndex); err != nil {
				return err
			}
		}
		create := prefix + pgx.Identifier{childIndex}.Sanitize() + " ON " + childTable + " (" + columns
		if _, err := db.ExecContext(ctx, create); err != nil {
			return fmt.Errorf("build model plaza index on %s: %w", childTable, err)
		}
	}
	parentTable := pgx.Identifier{schema, table}.Sanitize()
	_, err = db.ExecContext(ctx, "CREATE INDEX IF NOT EXISTS "+pgx.Identifier{index}.Sanitize()+" ON "+parentTable+" ("+columns)
	return err
}
