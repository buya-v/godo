package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// mirrorRegistry builds a private registry holding one synthetic model, so
// BootstrapModels mirrors just that model rather than all of the real registry.
func mirrorRegistry(t *testing.T, name, description string, fields map[string]*registry.Field) *registry.Registry {
	t.Helper()
	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel(name, "zq7_mirror_tbl", description, "manual", fields)); err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	return reg
}

// cleanupMirrorModel removes the synthetic ir_model row; ir_model_fields rows
// go with it through ON DELETE CASCADE.
func cleanupMirrorModel(t *testing.T, ctx context.Context, pool *db.Pool, name string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM ir_model WHERE model = $1`, name); err != nil {
			t.Errorf("cleanup ir_model %s: %v", name, err)
		}
	})
}

func mirrorFields() map[string]*registry.Field {
	return map[string]*registry.Field{
		"title": registry.NewField("title", "char", "Title", true, false, true, "", "btree", "Some help", "", nil),
		"qty":   registry.NewField("qty", "integer", "Quantity", false, true, true, "", "", "", "", nil),
	}
}

func modelName(t *testing.T, ctx context.Context, pool *db.Pool, model string) string {
	t.Helper()
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM ir_model WHERE model = $1`, model).Scan(&name); err != nil {
		t.Fatalf("read ir_model.name for %s: %v", model, err)
	}
	return name
}

// The mirror is maintained, not write-once: a changed Go description reaches
// ir_model.name on the next BootstrapModels run.
func TestBootstrapModelsRerunUpdatesChangedLabel(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	const model = "zq7.mirror.rerun"
	cleanupMirrorModel(t, ctx, pool, model)

	if err := BootstrapModels(ctx, pool, mirrorRegistry(t, model, "First Label", mirrorFields())); err != nil {
		t.Fatalf("first BootstrapModels: %v", err)
	}
	if got := modelName(t, ctx, pool, model); got != "First Label" {
		t.Fatalf("after first run name = %q, want %q", got, "First Label")
	}

	if err := BootstrapModels(ctx, pool, mirrorRegistry(t, model, "Second Label", mirrorFields())); err != nil {
		t.Fatalf("second BootstrapModels: %v", err)
	}
	if got := modelName(t, ctx, pool, model); got != "Second Label" {
		t.Errorf("after re-run name = %q, want %q (mirror is write-once)", got, "Second Label")
	}
}

// A model with no Go description must never blank a label seeded elsewhere.
func TestBootstrapModelsEmptyDescriptionKeepsStoredLabel(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	const model = "zq7.mirror.nodesc"
	cleanupMirrorModel(t, ctx, pool, model)

	if _, err := pool.Exec(ctx, `INSERT INTO ir_model (model, name, state) VALUES ($1, $2, 'manual')`, model, "Seeded Label"); err != nil {
		t.Fatalf("seed ir_model: %v", err)
	}

	if err := BootstrapModels(ctx, pool, mirrorRegistry(t, model, "", mirrorFields())); err != nil {
		t.Fatalf("BootstrapModels: %v", err)
	}
	got := modelName(t, ctx, pool, model)
	if got == "" {
		t.Fatalf("stored label was blanked")
	}
	if got != "Seeded Label" {
		t.Errorf("stored label = %q, want unchanged %q", got, "Seeded Label")
	}

	// A brand-new row with no description falls back to the model name.
	const fresh = "zq7.mirror.nodesc_new"
	cleanupMirrorModel(t, ctx, pool, fresh)
	if err := BootstrapModels(ctx, pool, mirrorRegistry(t, fresh, "", nil)); err != nil {
		t.Fatalf("BootstrapModels (fresh): %v", err)
	}
	if got := modelName(t, ctx, pool, fresh); got != fresh {
		t.Errorf("new row without description name = %q, want model name %q", got, fresh)
	}
}

// Registry fields land in ir_model_fields with the declared ttype and state 'base'.
func TestBootstrapModelsMirrorsFieldsAsBase(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	const model = "zq7.mirror.fields"
	cleanupMirrorModel(t, ctx, pool, model)

	reg := mirrorRegistry(t, model, "Mirror Fields", mirrorFields())
	if err := BootstrapModels(ctx, pool, reg); err != nil {
		t.Fatalf("BootstrapModels: %v", err)
	}
	m, ok := reg.Get(model)
	if !ok {
		t.Fatalf("model not in registry")
	}
	for name, f := range m.Fields() {
		var ttype, state string
		err := pool.QueryRow(ctx, `
			SELECT f.ttype, f.state FROM ir_model_fields f
			JOIN ir_model m ON m.id = f.model_id
			WHERE m.model = $1 AND f.name = $2`, model, name).Scan(&ttype, &state)
		if err != nil {
			t.Errorf("field %s: no ir_model_fields row: %v", name, err)
			continue
		}
		if ttype != f.Type() {
			t.Errorf("field %s ttype = %q, want %q", name, ttype, f.Type())
		}
		if state != "base" {
			t.Errorf("field %s state = %q, want 'base'", name, state)
		}
	}
}

// A pre-existing 'manual' field row for a registry-declared field is corrected
// to 'base' by the DO UPDATE branch of the fields upsert.
func TestBootstrapModelsCorrectsManualFieldRowToBase(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	const model = "zq7.mirror.manual"
	cleanupMirrorModel(t, ctx, pool, model)

	var modelID int
	if err := pool.QueryRow(ctx, `INSERT INTO ir_model (model, name, state) VALUES ($1, 'Manual Seed', 'manual') RETURNING id`, model).Scan(&modelID); err != nil {
		t.Fatalf("seed ir_model: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ir_model_fields (model_id, name, field_description, ttype, state) VALUES ($1, 'title', 'Seeded', 'char', 'manual')`, modelID); err != nil {
		t.Fatalf("seed ir_model_fields: %v", err)
	}

	if err := BootstrapModels(ctx, pool, mirrorRegistry(t, model, "Manual Seed", mirrorFields())); err != nil {
		t.Fatalf("BootstrapModels: %v", err)
	}

	var state string
	var n int
	if err := pool.QueryRow(ctx, `SELECT state FROM ir_model_fields WHERE model_id = $1 AND name = 'title'`, modelID).Scan(&state); err != nil {
		t.Fatalf("read field row: %v", err)
	}
	if state != "base" {
		t.Errorf("seeded 'manual' field row state = %q, want 'base'", state)
	}
	// It was updated in place, not duplicated.
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM ir_model_fields WHERE model_id = $1 AND name = 'title'`, modelID).Scan(&n); err != nil || n != 1 {
		t.Errorf("title rows = %d (err %v), want 1", n, err)
	}
}
