package compatdiff

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// readGroupMarker builds a unique sale.order name prefix so the scenario only
// sees the orders it created, never the reference database's seed data.
func readGroupMarker() string {
	return fmt.Sprintf("%s-RG-%d", seedPrefix, time.Now().UnixNano())
}

// createSaleOrderNamed creates a sale order and overwrites its name so
// read_group has a groupable, filterable Char field that exists in both godo
// and the reference sale.order schema.
func createSaleOrderNamed(t *testing.T, side string, exec rpcExec, partnerID int64, name string) int64 {
	t.Helper()
	orderID := createSaleOrder(t, side, exec, partnerID)
	_, rpcErr, err := exec("sale.order", "write",
		[]interface{}{[]interface{}{orderID}, map[string]interface{}{"name": name}}, nil)
	if err != nil {
		t.Fatalf("%s write sale.order name transport failure: %v", side, err)
	}
	if rpcErr != nil {
		t.Fatalf("%s write sale.order name failed: %+v", side, rpcErr)
	}
	return orderID
}

// normalizeReadGroupRows converts a read_group result into a map keyed by the
// group value so Compare does not depend on the database's row ordering. The
// "__context" key is dropped: Odoo emits it for the next lazy grouping level,
// which godo does not implement, and it is not what this scenario pins.
func normalizeReadGroupRows(t *testing.T, side string, result interface{}, groupField string) map[string]interface{} {
	t.Helper()
	rows, ok := result.([]interface{})
	if !ok {
		t.Fatalf("%s read_group result is not a list: %#v", side, result)
	}
	normalized := make(map[string]interface{}, len(rows))
	for _, raw := range rows {
		row, ok := raw.(map[string]interface{})
		if !ok {
			t.Fatalf("%s read_group row is not an object: %#v", side, raw)
		}
		clean := make(map[string]interface{}, len(row))
		for key, value := range row {
			if key == "__context" {
				continue
			}
			clean[key] = value
		}
		key := "__all"
		if groupField != "" {
			key = fmt.Sprintf("%v", row[groupField])
		}
		normalized[key] = clean
	}
	return normalized
}

// compareReadGroup normalizes both sides by group value and requires every key
// in the reference's envelope -- aggregate field name, per-group count and
// "__domain" -- to be present and equal in godo's answer.
func compareReadGroup(t *testing.T, scenario, operation string, reference, candidate interface{}, groupField string) {
	t.Helper()
	ref := Observation{
		Scenario: scenario, Capability: rpc001Capability, Operation: operation,
		Result: normalizeReadGroupRows(t, "reference", reference, groupField),
	}
	got := Observation{
		Scenario: scenario, Capability: rpc001Capability, Operation: operation,
		Result: normalizeReadGroupRows(t, "godo", candidate, groupField),
	}
	if err := Compare(ref, got, Options{}); err != nil {
		t.Errorf("%s diverges from the pinned reference:\n%v", scenario, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// TestDifferentialReadGroupEnvelope pins the read_group result envelope against
// the pinned Odoo 18 reference: the aggregate is keyed by the field name, groups
// carry "<groupfield>_count", and every row carries "__domain".
func TestDifferentialReadGroupEnvelope(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	version, err := pinnedReferenceVersion(refURL)
	if err != nil {
		t.Skipf("pinned Odoo reference not reachable at %s: %v", refURL, err)
	}
	t.Logf("pinned reference: %s (database %s)", version, refDB)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	// Register cancel as a cleanup, not a defer: t.Cleanup runs after the
	// ordered unlink cleanups (LIFO) registered below, so the context is still
	// live when seeded orders are removed.
	t.Cleanup(cancel)

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo not reachable at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Fatalf("authenticate reference %s: %v", refDB, err)
	}
	if !h.referenceHasModel(t, "sale.order") {
		t.Skipf("pinned reference database %s does not have the sale module installed", refDB)
	}

	godoExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.godoExecuteKW(t, model, method, args, kwargs)
	})
	odooExec := rpcExec(func(model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass, error) {
		return h.odooExecuteKW(t, model, method, args, kwargs)
	})

	godoPartnerResult, _, err := h.godoExecuteKW(t, "res.partner", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"is_company", "=", true}}, []interface{}{"id"}},
		map[string]interface{}{"limit": 1})
	if err != nil {
		t.Fatalf("godo search res.partner transport failure: %v", err)
	}
	godoPartner := asInt64(firstRecord(t, "godo res.partner", godoPartnerResult)["id"])

	odooPartnerResult, _, err := h.odooExecuteKW(t, "res.partner", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"is_company", "=", true}}, []interface{}{"id"}},
		map[string]interface{}{"limit": 1})
	if err != nil {
		t.Fatalf("reference search res.partner transport failure: %v", err)
	}
	odooPartner := asInt64(firstRecord(t, "reference res.partner", odooPartnerResult)["id"])

	marker := readGroupMarker()
	groupA := marker + "-A"
	groupB := marker + "-B"
	domain := []interface{}{[]interface{}{"name", "like", marker}}
	fields := []interface{}{"amount_total:sum"}
	ungrouped := []interface{}{}
	grouped := []interface{}{"name"}

	seed := func(side string, exec rpcExec, partnerID int64) {
		for _, name := range []string{groupA, groupA, groupB} {
			orderID := createSaleOrderNamed(t, side, exec, partnerID, name)
			t.Cleanup(func() { unlinkSaleOrder(t, side, exec, orderID) })
		}
	}
	seed("godo", godoExec, godoPartner)
	seed("reference", odooExec, odooPartner)

	readGroup := func(side string, exec rpcExec, groupBy []interface{}) interface{} {
		result, rpcErr, err := exec("sale.order", "read_group", []interface{}{domain, fields, groupBy}, nil)
		if err != nil {
			t.Fatalf("%s read_group transport failure: %v", side, err)
		}
		if rpcErr != nil {
			t.Fatalf("%s read_group failed: %+v", side, rpcErr)
		}
		return result
	}

	t.Run("without groupby uses __count and the field-name aggregate", func(t *testing.T) {
		reference := readGroup("reference", odooExec, ungrouped)
		candidate := readGroup("godo", godoExec, ungrouped)
		compareReadGroup(t, "read_group without groupby", "execute_kw read_group", reference, candidate, "")
	})

	t.Run("with groupby uses <field>_count and __domain", func(t *testing.T) {
		reference := readGroup("reference", odooExec, grouped)
		candidate := readGroup("godo", godoExec, grouped)
		compareReadGroup(t, "read_group grouped by name", "execute_kw read_group", reference, candidate, "name")
	})

	// A many2one group key is Odoo's (id, display_name) pair, not a bare id,
	// while its __domain filters by the bare id. The two systems seed with
	// different partners, so each side is checked against its own partner
	// rather than compared value for value.
	t.Run("many2one groupby answers an (id, display_name) key", func(t *testing.T) {
		for _, side := range []struct {
			name      string
			exec      rpcExec
			partnerID int64
		}{
			{"reference", odooExec, odooPartner},
			{"godo", godoExec, godoPartner},
		} {
			partner, rpcErr, err := side.exec("res.partner", "read", []interface{}{[]interface{}{side.partnerID}, []interface{}{"display_name"}}, nil)
			if err != nil || rpcErr != nil {
				t.Fatalf("%s read partner %d: err=%v rpc=%+v", side.name, side.partnerID, err, rpcErr)
			}
			wantLabel, _ := firstRecord(t, side.name+" partner", partner)["display_name"].(string)

			rows, ok := readGroup(side.name, side.exec, []interface{}{"partner_id"}).([]interface{})
			if !ok || len(rows) != 1 {
				t.Fatalf("%s: want exactly one partner group for the seeded orders, got %#v", side.name, rows)
			}
			row, _ := rows[0].(map[string]interface{})
			key, ok := row["partner_id"].([]interface{})
			if !ok || len(key) != 2 {
				t.Fatalf("%s: partner_id group key = %#v, want an [id, display_name] pair", side.name, row["partner_id"])
			}
			if asInt64(key[0]) != side.partnerID {
				t.Errorf("%s: group key id = %v, want %d", side.name, key[0], side.partnerID)
			}
			if label, _ := key[1].(string); label != wantLabel || label == "" {
				t.Errorf("%s: group key label = %q, want the partner's display_name %q", side.name, key[1], wantLabel)
			}
			if asInt64(row["partner_id_count"]) != 3 {
				t.Errorf("%s: partner_id_count = %v, want 3", side.name, row["partner_id_count"])
			}
			domainJSON := fmt.Sprint(row["__domain"])
			if !strings.Contains(domainJSON, fmt.Sprintf("partner_id = %d", side.partnerID)) {
				t.Errorf("%s: __domain %s does not filter partner_id by the bare id %d", side.name, domainJSON, side.partnerID)
			}
		}
	})
}
