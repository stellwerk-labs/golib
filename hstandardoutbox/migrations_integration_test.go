package hstandardoutbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestMigrationAndStoreAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("HSTANDARDOUTBOX_POSTGRES_URL")
	if databaseURL == "" {
		t.Skip("set HSTANDARDOUTBOX_POSTGRES_URL to run the PostgreSQL integration test")
	}
	database, err := sql.Open("postgres", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	schema := fmt.Sprintf("hstandardoutbox_test_%d", time.Now().UnixNano())
	if _, err := tx.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	if err := MigrateUp01(ctx, tx); err != nil {
		t.Fatal(err)
	}

	rows, err := tx.QueryContext(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema = $1 AND table_name = 'pending_event_messages' ORDER BY ordinal_position`, schema)
	if err != nil {
		t.Fatal(err)
	}
	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			t.Fatal(err)
		}
		columns = append(columns, column)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	wantColumns := []string{"id", "created_at", "exchange", "routing_key", "payload", "expiration_seconds"}
	if !reflect.DeepEqual(columns, wantColumns) {
		t.Fatalf("columns = %v, want %v", columns, wantColumns)
	}

	previousPrefix := MessageIDPrefix
	MessageIDPrefix = "integration-"
	t.Cleanup(func() { MessageIDPrefix = previousPrefix })
	inserted, err := InsertPendingEventMessages(ctx, tx, []*PendingEventMessage{{
		Subject: "io.platform-orchestrator.project.created", Payload: json.RawMessage(`{"id":"project-1"}`), Expiration: time.Hour,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(inserted) != 1 || inserted[0].Id == 0 || inserted[0].CreatedAt.IsZero() {
		t.Fatalf("inserted messages = %#v", inserted)
	}
	store := SQLContextAsReliableOutbox(tx)
	loaded, more, err := store.LoadPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if more || len(loaded) != 1 || loaded[0].Subject != inserted[0].Subject {
		t.Fatalf("loaded messages = %#v, more = %v", loaded, more)
	}
	if err := store.Complete(ctx, loaded[0].Message().ID); err != nil {
		t.Fatal(err)
	}
	loaded, _, err = store.LoadPage(ctx)
	if err != nil || len(loaded) != 0 {
		t.Fatalf("loaded after completion = %#v, error = %v", loaded, err)
	}

	if err := MigrateDown01(ctx, tx); err != nil {
		t.Fatal(err)
	}
	var tableName sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('pending_event_messages')::text`).Scan(&tableName); err != nil {
		t.Fatal(err)
	}
	if tableName.Valid {
		t.Fatalf("table still exists after down migration: %q", tableName.String)
	}
}
