package compatdiff

import (
	"context"
	"fmt"
	"testing"
	"time"
)

const windowActionModel = "ir.actions.act_window"

// TestDifferentialWindowActionRead pins ACT-002/RPC-001: a window action created
// without domain or context must read back the reference's defaults over
// JSON-RPC, domain False and context "{}". godo's columns are nullable and scan
// NULL, so the JSON-RPC layer synthesises those forms (empty context -> "{}")
// while REST and the React action loader keep the Go-native null.
//
// The reference's own search_read shape passes the field list as the second
// positional argument; that shape used to return every column instead of the
// requested ones, so the second subtest locks the projection down too. Ids
// differ between the two databases, so each call filters on its own id and the
// scalar fields must then agree exactly.
func TestDifferentialWindowActionRead(t *testing.T) {
	h := setupRecordAPIHarness(t)

	if !h.referenceHasModel(t, windowActionModel) {
		t.Skipf("reference database has no %s model", windowActionModel)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	name := "ZQ7ACT002-" + suffix
	createValues := map[string]interface{}{
		"name":      name,
		"res_model": "res.partner",
		"view_mode": "list,form",
		"target":    "current",
	}

	var godoAction, odooAction int64
	t.Cleanup(func() {
		// The test context is cancelled by the time cleanups run, so use a fresh
		// one to actually remove the probe actions.
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelCleanup()
		h.ctx = cleanupCtx
		if godoAction != 0 {
			h.godoDeleteModel(t, windowActionModel, godoAction)
		}
		if odooAction != 0 {
			h.odooUnlinkModel(t, windowActionModel, odooAction)
		}
	})

	godoAction = h.godoCreateModel(t, windowActionModel, createValues)
	odooAction = h.odooCreateModel(t, windowActionModel, createValues)

	fields := []interface{}{"domain", "context", "res_model", "view_mode", "target"}

	t.Run("read", func(t *testing.T) {
		godoRecord := h.windowActionRecord(t, "godo", godoAction, fields)
		odooRecord := h.windowActionRecord(t, "reference", odooAction, fields)

		assertWireFalse(t, "godo window action domain", godoRecord["domain"])
		assertWireFalse(t, "reference window action domain", odooRecord["domain"])

		if godoRecord["context"] != "{}" {
			t.Errorf("godo window action context = %#v, want \"{}\" like the reference", godoRecord["context"])
		}
		if odooRecord["context"] != "{}" {
			t.Errorf("reference window action context = %#v, want \"{}\"", odooRecord["context"])
		}

		for _, field := range []string{"res_model", "view_mode", "target"} {
			if got, want := fmt.Sprint(godoRecord[field]), fmt.Sprint(odooRecord[field]); got != want {
				t.Errorf("window action %s diverges: godo %#v != reference %#v", field, godoRecord[field], odooRecord[field])
			}
		}
	})

	t.Run("search_read positional fields", func(t *testing.T) {
		// Only the requested fields may come back; the reference errors on an
		// unknown field and godo used to over-fetch every column here.
		godoFound := asRecordList(t, "godo window action search_read",
			h.callModelRPC(t, "godo", windowActionModel, "search_read",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", godoAction}}, fields}))
		odooFound := asRecordList(t, "reference window action search_read",
			h.callModelRPC(t, "reference", windowActionModel, "search_read",
				[]interface{}{[]interface{}{[]interface{}{"id", "=", odooAction}}, fields}))
		if len(godoFound) != 1 || len(odooFound) != 1 {
			t.Fatalf("window action search_read returned godo=%d reference=%d rows, want 1 each", len(godoFound), len(odooFound))
		}
		if _, overFetched := godoFound[0]["name"]; overFetched {
			t.Errorf("godo search_read returned name although only %v were requested: %v", fields, godoFound[0])
		}
		assertWireFalse(t, "godo search_read domain", godoFound[0]["domain"])
		assertWireFalse(t, "reference search_read domain", odooFound[0]["domain"])
		if godoFound[0]["context"] != "{}" {
			t.Errorf("godo search_read context = %#v, want \"{}\" like the reference", godoFound[0]["context"])
		}
		if odooFound[0]["context"] != "{}" {
			t.Errorf("reference search_read context = %#v, want \"{}\"", odooFound[0]["context"])
		}
	})
}

// windowActionRecord reads one window action over JSON-RPC on the chosen side.
func (h *diffHarness) windowActionRecord(t *testing.T, side string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	records := asRecordList(t, side+" window action read",
		h.callModelRPC(t, side, windowActionModel, "read", []interface{}{[]interface{}{id}, fields}))
	if len(records) != 1 {
		t.Fatalf("%s window action read of id %d returned %d records, want 1", side, id, len(records))
	}
	return records[0]
}
