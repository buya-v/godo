package compatdiff

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestRESTTransactionRollbackIsAtomic is the godo-only REST counterpart to
// TestDifferentialTransactionRollback. The reference has no REST surface, so the
// acceptance here is godo's own behaviour: a REST model call must be one
// transaction, exactly as a JSON-RPC call is.
//
// It drives the same three rollback shapes through the REST handlers the
// frontend uses -- POST /api/v1/<model> for Create (backend/internal/api/rest
// Create) and POST /api/v1/<model>/call_kw/write for the multi-id write
// (CallMethod) -- and checks survivors over REST search_read:
//
//  1. a sale.order create whose order_line carries (4, <missing id>);
//  2. a write across two res.partner ids whose value violates the required-name
//     constraint;
//  3. a sale.order create that successfully creates a nested line before it
//     raises.
//
// Both REST handlers already run their operation inside r.runInTransaction
// (backend/internal/api/rest/router.go), so no handler change was needed for
// these cases; this test pins the boundary so a future refactor cannot drop it.
// Every record carries the ZQ7ORM010 marker and is removed by the sweeps.
func TestRESTTransactionRollbackIsAtomic(t *testing.T) {
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	if !h.godoHasModel(t, "sale.order") {
		t.Skipf("godo at %s does not expose sale.order; skipping REST rollback test", godoURL)
	}
	h.godoSweepMarker(t, txnMarker)
	t.Cleanup(func() { h.godoSweepMarker(t, txnMarker) })

	t.Run("create with a failing order_line command keeps no order", func(t *testing.T) {
		pid := h.restSeedPartner(t, fmt.Sprintf("ZQ7ORM010-rest-create-%d", time.Now().UnixNano()))
		defer h.restDeletePartner(t, pid)

		if _, err := h.restCreate(t, "sale.order", map[string]interface{}{
			"partner_id": pid,
			"order_line": []interface{}{[]interface{}{4, txnMissingID}},
		}); err == nil {
			t.Fatalf("REST create of sale.order with a missing linked line unexpectedly succeeded")
		}
		assertRestCount(t, h, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}, 0)
	})

	t.Run("create that raises after a successful nested line keeps neither", func(t *testing.T) {
		pid := h.restSeedPartner(t, fmt.Sprintf("ZQ7ORM010-rest-nested-%d", time.Now().UnixNano()))
		defer h.restDeletePartner(t, pid)
		lineName := fmt.Sprintf("%s-rest-nested-line-%d", txnMarker, time.Now().UnixNano())

		if _, err := h.restCreate(t, "sale.order", map[string]interface{}{
			"partner_id": pid,
			"order_line": []interface{}{
				[]interface{}{0, 0, map[string]interface{}{"name": lineName}},
				[]interface{}{4, txnMissingID},
			},
		}); err == nil {
			t.Fatalf("REST create of sale.order with a trailing failing command unexpectedly succeeded")
		}
		assertRestCount(t, h, "sale.order", []interface{}{[]interface{}{"partner_id", "=", pid}}, 0)
		assertRestCount(t, h, "sale.order.line", []interface{}{[]interface{}{"name", "=", lineName}}, 0)
	})

	t.Run("write two partners where the value violates the name constraint changes neither", func(t *testing.T) {
		stamp := time.Now().UnixNano()
		firstName := fmt.Sprintf("ZQ7ORM010-rest-write-a-%d", stamp)
		secondName := fmt.Sprintf("ZQ7ORM010-rest-write-b-%d", stamp)
		first := h.restSeedPartner(t, firstName)
		defer h.restDeletePartner(t, first)
		second := h.restSeedPartner(t, secondName)
		defer h.restDeletePartner(t, second)

		if err := h.restWrite(t, "res.partner", []int64{first, second}, map[string]interface{}{"name": nil}); err == nil {
			t.Fatalf("REST multi-id write with a nil name unexpectedly succeeded")
		}
		if got := h.restReadName(t, "res.partner", first); got != firstName {
			t.Errorf("REST write left the first partner changed to %q after the second value failed, want %q", got, firstName)
		}
		if got := h.restReadName(t, "res.partner", second); got != secondName {
			t.Errorf("REST write changed the second partner to %q, want %q", got, secondName)
		}
	})
}

// restSeedPartner creates one marker partner over REST and returns its id.
func (h *diffHarness) restSeedPartner(t *testing.T, name string) int64 {
	t.Helper()
	id, err := h.restCreate(t, "res.partner", map[string]interface{}{"name": name})
	if err != nil {
		t.Fatalf("REST create res.partner %q failed: %v", name, err)
	}
	return id
}

func (h *diffHarness) restDeletePartner(t *testing.T, id int64) {
	t.Helper()
	if id == 0 {
		return
	}
	var out interface{}
	if err := h.godo.ModelRequest(h.ctx, http.MethodDelete, fmt.Sprintf("/api/v1/res.partner/%d", id), nil, &out); err != nil {
		h.logf("REST cleanup: delete res.partner %d failed: %v", id, err)
	}
}

// restCreate creates a record over the REST Create handler and returns its id.
func (h *diffHarness) restCreate(t *testing.T, model string, values map[string]interface{}) (int64, error) {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model, values, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

// restWrite invokes the multi-id write method over the REST CallMethod endpoint,
// the REST analogue of an Odoo execute_kw write.
func (h *diffHarness) restWrite(t *testing.T, model string, ids []int64, values map[string]interface{}) error {
	t.Helper()
	body := map[string]interface{}{
		"ids":    ids,
		"args":   []interface{}{values},
		"kwargs": map[string]interface{}{},
	}
	var out interface{}
	return h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/call_kw/write", body, &out)
}

// restSearchIDs runs search_read over REST and returns the matching ids.
func (h *diffHarness) restSearchIDs(t *testing.T, model string, domain []interface{}) []int64 {
	t.Helper()
	var out struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{"domain": domain, "fields": []interface{}{"id"}, "limit": 200}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &out); err != nil {
		t.Fatalf("REST search_read %s failed: %v", model, err)
	}
	ids := make([]int64, 0, len(out.Records))
	for _, record := range out.Records {
		ids = append(ids, asInt64(record["id"]))
	}
	return ids
}

// restReadName reads one record's name over REST, or "" when it does not exist.
func (h *diffHarness) restReadName(t *testing.T, model string, id int64) string {
	t.Helper()
	var out struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{"domain": []interface{}{[]interface{}{"id", "=", id}}, "fields": []interface{}{"name"}, "limit": 1}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+model+"/search_read", body, &out); err != nil {
		t.Fatalf("REST search_read %s name failed: %v", model, err)
	}
	if len(out.Records) == 0 {
		return ""
	}
	name, _ := out.Records[0]["name"].(string)
	return name
}

func assertRestCount(t *testing.T, h *diffHarness, model string, domain []interface{}, want int) {
	t.Helper()
	if got := len(h.restSearchIDs(t, model, domain)); got != want {
		t.Errorf("REST %s count for %v = %d, want %d", model, domain, got, want)
	}
}

// godoSweepMarker removes every marker record on godo alone, so this godo-only
// test does not require a reference adapter. Deletion order respects the
// foreign keys: orders before the partners that own them, then any orphaned
// lines, then the partners.
func (h *diffHarness) godoSweepMarker(t *testing.T, marker string) {
	t.Helper()
	sweepCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	saved := h.ctx
	h.ctx = sweepCtx
	defer func() { h.ctx = saved }()

	partnerIDs := h.x2mSearchIDs(t, "godo", "res.partner", []interface{}{[]interface{}{"name", "ilike", marker}})
	orderDomain := []interface{}{[]interface{}{"name", "ilike", marker}}
	if len(partnerIDs) > 0 {
		orderDomain = []interface{}{"|", orderDomain, []interface{}{"partner_id", "in", x2mToIface(partnerIDs)}}
	}
	for _, oid := range h.x2mSearchIDs(t, "godo", "sale.order", orderDomain) {
		h.deleteModelRPC(t, "godo", "sale.order", oid)
	}
	for _, lid := range h.x2mSearchIDs(t, "godo", "sale.order.line", []interface{}{[]interface{}{"name", "ilike", marker}}) {
		h.deleteModelRPC(t, "godo", "sale.order.line", lid)
	}
	for _, pid := range partnerIDs {
		h.deleteModelRPC(t, "godo", "res.partner", pid)
	}
}
