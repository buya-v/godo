package mail

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/jackc/pgx/v5"
)

// TestMailTablesMigration applies migration 000001, which creates the
// mail_message_subtype, mail_message and mail_followers tables and seeds the
// mail.mt_comment / mail.mt_note subtypes with their ir_model_data xmlids. It
// runs in a throwaway schema inside a transaction that rolls back, so the
// shared test database and its module data are untouched.
func TestMailTablesMigration(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	schema := fmt.Sprintf("mail_%d", time.Now().UnixNano())
	mailMigExec(t, txPool, `CREATE SCHEMA `+schema)
	mailMigExec(t, txPool, `SET LOCAL search_path TO `+schema)
	mailMigExec(t, txPool, `
		CREATE TABLE res_users (id bigint PRIMARY KEY);
		CREATE TABLE res_partner (id bigint PRIMARY KEY);
		CREATE TABLE ir_model_data (
			id serial PRIMARY KEY,
			module varchar(255) NOT NULL,
			name varchar(255) NOT NULL,
			model varchar(255) NOT NULL,
			res_id integer NOT NULL,
			create_date timestamp DEFAULT CURRENT_TIMESTAMP,
			write_date timestamp DEFAULT CURRENT_TIMESTAMP,
			create_uid integer,
			write_uid integer,
			UNIQUE(module, name)
		);
	`)

	hasTable := func(table string) bool {
		t.Helper()
		var exists bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = $2)`, schema, table).Scan(&exists); err != nil {
			t.Fatalf("check %s table: %v", table, err)
		}
		return exists
	}

	for _, table := range []string{"mail_message_subtype", "mail_message", "mail_followers"} {
		if hasTable(table) {
			t.Fatalf("%s exists before the migration", table)
		}
	}

	up, err := os.ReadFile("migrations/000001_mail_tables.up.sql")
	if err != nil {
		t.Fatalf("read up migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration: %v", err)
	}
	for _, table := range []string{"mail_message_subtype", "mail_message", "mail_followers"} {
		if !hasTable(table) {
			t.Fatalf("%s missing after the up migration", table)
		}
	}

	// The migration seeds the two reference subtypes with their xmlids.
	assertSeededSubtype(t, tx, "mt_comment", "Discussions", false, true)
	assertSeededSubtype(t, tx, "mt_note", "Note", true, false)

	// Re-applying the migration must not duplicate the seeds.
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("apply up migration a second time: %v", err)
	}
	var subtypeCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM mail_message_subtype`).Scan(&subtypeCount); err != nil {
		t.Fatalf("recount subtypes: %v", err)
	}
	if subtypeCount != 2 {
		t.Errorf("subtypes after re-applying = %d, want 2", subtypeCount)
	}
	var xmlidCount int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE module = 'mail' AND name IN ('mt_comment', 'mt_note')`).
		Scan(&xmlidCount); err != nil {
		t.Fatalf("recount xmlids: %v", err)
	}
	if xmlidCount != 2 {
		t.Errorf("mail xmlids after re-applying = %d, want 2", xmlidCount)
	}

	down, err := os.ReadFile("migrations/000001_mail_tables.down.sql")
	if err != nil {
		t.Fatalf("read down migration: %v", err)
	}
	if _, err := tx.Exec(ctx, string(down)); err != nil {
		t.Fatalf("apply down migration: %v", err)
	}
	for _, table := range []string{"mail_message_subtype", "mail_message", "mail_followers"} {
		if hasTable(table) {
			t.Errorf("%s still present after the down migration", table)
		}
	}
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM ir_model_data WHERE module = 'mail' AND name IN ('mt_comment', 'mt_note')`).
		Scan(&xmlidCount); err != nil {
		t.Fatalf("recount xmlids after down: %v", err)
	}
	if xmlidCount != 0 {
		t.Errorf("mail xmlids still present after the down migration")
	}
}

func assertSeededSubtype(t *testing.T, tx pgx.Tx, xmlid, name string, internal, isDefault bool) {
	t.Helper()
	var (
		id       int
		gotName  string
		gotInt   bool
		gotDef   bool
		sequence int
	)
	if err := tx.QueryRow(context.Background(),
		`SELECT id, name, internal, "default", sequence FROM mail_message_subtype WHERE name = $1`, name).
		Scan(&id, &gotName, &gotInt, &gotDef, &sequence); err != nil {
		t.Fatalf("read seeded subtype %s: %v", xmlid, err)
	}
	if gotName != name || gotInt != internal || gotDef != isDefault {
		t.Errorf("subtype %s = (%q, internal %v, default %v), want (%q, %v, %v)",
			xmlid, gotName, gotInt, gotDef, name, internal, isDefault)
	}

	var (
		model string
		resID int
	)
	if err := tx.QueryRow(context.Background(),
		`SELECT model, res_id FROM ir_model_data WHERE module = 'mail' AND name = $1`, xmlid).
		Scan(&model, &resID); err != nil {
		t.Fatalf("read xmlid mail.%s: %v", xmlid, err)
	}
	if model != "mail.message.subtype" {
		t.Errorf("xmlid mail.%s model = %q, want %q", xmlid, model, "mail.message.subtype")
	}
	if resID != id {
		t.Errorf("xmlid mail.%s res_id = %d, want subtype id %d", xmlid, resID, id)
	}
}

func mailMigExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
