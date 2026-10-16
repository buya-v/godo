package compatdiff

import (
	"testing"
)

// TestDifferentialIrModelState proves godo labels its code-defined models in
// ir.model the way the reference does: state == 'base'. The set is the four
// models both systems define in code. ir.ui.view is deliberately absent: godo
// never registers that model, so it correctly has no ir.model row.
//
// It does NOT compare row counts (the two systems declare different model
// sets) and does NOT assert on name (the reference stores a jsonb translated
// value, godo a plain varchar; that divergence is recorded, not asserted).
func TestDifferentialIrModelState(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	shared := []string{"res.partner", "res.users", "res.company", "ir.model"}

	// readRow runs the same search_read on one side; the godo leg and the
	// reference leg are two distinct callModelRPC calls.
	readRow := func(side, model string) interface{} {
		args := []interface{}{
			[]interface{}{[]interface{}{"model", "=", model}},
			[]interface{}{"model", "state", "name"},
		}
		if side == "godo" {
			return h.callModelRPC(t, "godo", "ir.model", "search_read", args)
		}
		return h.callModelRPC(t, "odoo", "ir.model", "search_read", args)
	}

	for _, side := range []string{"godo", "odoo"} {
		for _, model := range shared {
			result := readRow(side, model)
			rows, ok := result.([]interface{})
			if !ok {
				t.Fatalf("%s ir.model search_read for %s: unexpected result type %T", side, model, result)
			}
			if len(rows) != 1 {
				t.Fatalf("%s: expected exactly one ir.model row for %s, got %d", side, model, len(rows))
			}
			row, ok := rows[0].(map[string]interface{})
			if !ok {
				t.Fatalf("%s ir.model row for %s: unexpected type %T", side, model, rows[0])
			}
			if got, _ := row["model"].(string); got != model {
				t.Errorf("%s: row model = %q, want %q", side, got, model)
			}
			state, ok := row["state"].(string)
			if !ok {
				t.Errorf("%s: ir.model %s state is %T (%v), want string", side, model, row["state"], row["state"])
				continue
			}
			if state != "base" {
				t.Errorf("%s: ir.model %s state = %q, want %q", side, model, state, "base")
			}
			t.Logf("RECORDED DIVERGENCE (not asserted) %s %s name shape: %T", side, model, row["name"])
		}
	}
}
