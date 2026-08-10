package hstandardoutbox

import (
	"context"
	"database/sql"
)

// MigrateUp01 intentionally matches the existing schema migration byte-for-byte
// in behavior. Existing installations have already applied it under the
// service-owned 000011 migration name.
func MigrateUp01(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS pending_event_messages (
    id bigserial primary key,
    created_at timestamp without time zone NOT NULL,
    exchange text NOT NULL,
    routing_key text NOT NULL,
    payload jsonb NOT NULL,
    expiration_seconds int NOT NULL
);
`)
	return err
}

func MigrateDown01(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS pending_event_messages;`)
	return err
}
