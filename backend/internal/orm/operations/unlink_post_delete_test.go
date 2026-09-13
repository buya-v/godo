package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestUnlinkPostDeleteHook exercises a model's post-delete step against real
// SQL: the pre-delete capture must see the rows while they still exist, the
// DELETE must cascade the child rows away, and the post-delete step must run
// afterwards with the captured value. This is the mechanism account.move uses
// to recompute sale.order.line.qty_invoiced after its invoice-line links are
// cascaded away (APP-SALE-001). The tables live in a throwaway Postgres schema
// inside a transaction that rolls back, so the shared test database and its
// module tables are untouched.
func TestUnlinkPostDeleteHook(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)

	suffix := time.Now().UnixNano()
	schema := fmt.Sprintf("unlinkhook_%d", suffix)
	model := fmt.Sprintf("zq7.hook.%d", suffix)
	postDeleteExec(t, txPool, `CREATE SCHEMA `+schema)
	postDeleteExec(t, txPool, `SET LOCAL search_path TO `+schema)
	postDeleteExec(t, txPool, `
		CREATE TABLE parent (id bigint PRIMARY KEY);
		CREATE TABLE child (id bigint PRIMARY KEY, parent_id bigint REFERENCES parent(id) ON DELETE CASCADE);
		CREATE TABLE derived (id bigint PRIMARY KEY, total numeric(15, 4) NOT NULL DEFAULT 0);
		CREATE TABLE ir_attachment (res_model text, res_id bigint);
		INSERT INTO parent (id) VALUES (1);
		INSERT INTO child (id, parent_id) VALUES (10, 1), (11, 1);
		INSERT INTO derived (id, total) VALUES (1, 100);
	`)

	var captured int64 = -1
	t.Cleanup(func() { RegisterUnlinkPostDelete(model, nil, nil) })
	RegisterUnlinkPostDelete(model,
		func(ctx context.Context, _ *db.Pool, _ *registry.Registry, ids []int64) (interface{}, error) {
			var count int64
			if err := txPool.QueryRow(ctx, `SELECT COUNT(*) FROM child WHERE parent_id = ANY($1)`, ids).Scan(&count); err != nil {
				return nil, err
			}
			captured = count
			return count, nil
		},
		func(ctx context.Context, _ *db.Pool, _ *registry.Registry, ids []int64, pre interface{}) error {
			count, ok := pre.(int64)
			if !ok {
				return fmt.Errorf("pre-delete value %v is not the captured child count", pre)
			}
			_, err := txPool.Exec(ctx, `UPDATE derived SET total = total + $1 WHERE id = 1`, count)
			return err
		})

	if err := Unlink(ctx, txPool, nil, nil, model, "parent", []int64{1}); err != nil {
		t.Fatalf("unlink with post-delete hook: %v", err)
	}

	if captured != 2 {
		t.Errorf("pre-delete capture saw %d child rows, want 2 before the cascade", captured)
	}
	var parentCount, childCount int64
	if err := txPool.QueryRow(ctx, `SELECT COUNT(*) FROM parent`).Scan(&parentCount); err != nil {
		t.Fatalf("count parent: %v", err)
	}
	if err := txPool.QueryRow(ctx, `SELECT COUNT(*) FROM child`).Scan(&childCount); err != nil {
		t.Fatalf("count child: %v", err)
	}
	if parentCount != 0 || childCount != 0 {
		t.Errorf("after unlink parent=%d child=%d, want 0 / 0 (cascade)", parentCount, childCount)
	}
	var total float64
	if err := txPool.QueryRow(ctx, `SELECT total::float8 FROM derived WHERE id = 1`).Scan(&total); err != nil {
		t.Fatalf("read derived: %v", err)
	}
	if total != 102 {
		t.Errorf("derived total = %v, want 102: the post-delete step must run after the delete with the captured value", total)
	}
}

// TestUnlinkPostDeleteHookFailureRollsBack proves the post-delete step runs
// inside the caller's transaction: an error there propagates, so the caller's
// rollback also undoes the DELETE.
func TestUnlinkPostDeleteHookFailureRollsBack(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	suffix := time.Now().UnixNano()
	schema := fmt.Sprintf("unlinkhookfail_%d", suffix)
	table := fmt.Sprintf("parent_%d", suffix)
	model := fmt.Sprintf("zq7.hook.fail.%d", suffix)
	postDeleteExec(t, pool, `CREATE SCHEMA `+schema)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	})
	postDeleteExec(t, pool, `CREATE TABLE `+schema+`.`+table+` (id bigint PRIMARY KEY)`)
	postDeleteExec(t, pool, `CREATE TABLE `+schema+`.ir_attachment (res_model text, res_id bigint)`)
	postDeleteExec(t, pool, `INSERT INTO `+schema+`.`+table+` (id) VALUES (1)`)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	txPool := pool.WithTx(tx)
	postDeleteExec(t, txPool, `SET LOCAL search_path TO `+schema)

	t.Cleanup(func() { RegisterUnlinkPostDelete(model, nil, nil) })
	RegisterUnlinkPostDelete(model, nil,
		func(ctx context.Context, _ *db.Pool, _ *registry.Registry, ids []int64, pre interface{}) error {
			return fmt.Errorf("intentional post-delete failure")
		})

	if err := Unlink(ctx, txPool, nil, nil, model, table, []int64{1}); err == nil {
		t.Fatal("expected the post-delete error to propagate, got nil")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	// The step failed before the caller committed, so the rollback leaves the
	// committed row behind on the independent connection.
	var count int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+schema+`.`+table+` WHERE id = 1`).Scan(&count); err != nil {
		t.Fatalf("count parent: %v", err)
	}
	if count != 1 {
		t.Errorf("parent rows after rolling back a failed post-delete step = %d, want 1", count)
	}
}

func postDeleteExec(t *testing.T, pool *db.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}
