package compatdiff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestDifferentialCrossCompanyParentLabel pins RPC-001. The reference labels a
// many2one with its target's display_name read as superuser
// (fields.Many2one.convert_to_read uses value.sudo()), so a company-A partner
// whose parent lives in company B still reads parent_id as [id, "B name"].
// godo resolved the label with a company-scoped read, so an out-of-scope target
// came back [id, ""]. This builds that exact fixture on both systems, reads as
// a company-A-only user, and compares the parent label.
func TestDifferentialCrossCompanyParentLabel(t *testing.T) {
	h := setupRecordAPIHarness(t)
	prefix := fmt.Sprintf("%s-RPC1-%d", seedPrefix, time.Now().UnixNano())
	login, password := strings.ToLower(prefix)+"-user", "Rpc1-diff-pass"

	ref := newReferenceMultiCompanyFixture(t, h, prefix, login, password)
	godo := newGodoMultiCompanyFixture(t, h, prefix, login, password)

	create := func(side string, values map[string]interface{}) int64 {
		t.Helper()
		var (
			result interface{}
			class  *rpcErrorClass
			err    error
		)
		if side == "godo" {
			result, class, err = h.godoExecuteKW(t, "res.partner", "create", []interface{}{values}, nil)
		} else {
			result, class, err = h.odooExecuteKW(t, "res.partner", "create", []interface{}{values}, nil)
		}
		if err != nil {
			t.Fatalf("%s create: %v", side, err)
		}
		if class != nil {
			t.Fatalf("%s create refused: %+v", side, class)
		}
		return firstID(result)
	}

	// Registered before anything is created so a failure mid-setup still
	// removes every ZQ7 record this test made.
	var godoChild, refChild int64
	t.Cleanup(func() {
		if godoChild != 0 {
			h.godoExecuteKW(t, "res.partner", "unlink", []interface{}{[]interface{}{godoChild}}, nil)
		}
		if refChild != 0 {
			h.odooExecuteKW(t, "res.partner", "unlink", []interface{}{[]interface{}{refChild}}, nil)
		}
	})

	// A company-A partner whose parent is the company-B partner.
	godoChild = create("godo", map[string]interface{}{
		"name": prefix + " ChildA", "company_id": godo.companyA, "parent_id": godo.partnerB,
	})
	refChild = create("reference", map[string]interface{}{
		"name": prefix + " ChildA", "company_id": ref.companyA, "parent_id": ref.partnerB,
	})

	fields := map[string]interface{}{"fields": []interface{}{"name", "parent_id"}}
	godoRows, godoErr := godo.call(t, "read", []interface{}{[]interface{}{godoChild}}, fields)
	refRows, refErr := ref.call(t, "read", []interface{}{[]interface{}{refChild}}, fields)
	requireNoRPCError(t, godoErr, refErr)

	godoParentID, godoLabel := crossCompanyParentPair(t, "godo", godoRows)
	refParentID, refLabel := crossCompanyParentPair(t, "reference", refRows)

	if godoParentID != asInt64(godo.partnerB) {
		t.Errorf("godo parent_id id = %d, want its company-B partner %d", godoParentID, asInt64(godo.partnerB))
	}
	if refParentID != asInt64(ref.partnerB) {
		t.Errorf("reference parent_id id = %d, want its company-B partner %d", refParentID, asInt64(ref.partnerB))
	}
	// Pin the reference behaviour under test, so a godo "" cannot look like
	// agreement if the reference itself stops labelling the parent.
	if refLabel != prefix+" PB" {
		t.Fatalf("pinned reference no longer labels the cross-company parent: %q", refLabel)
	}
	h.compareRecordResult(t, "cross-company-parent-label", godoLabel, refLabel)
	t.Logf("equivalent: cross-company parent label %q on both systems", refLabel)
}

// crossCompanyParentPair projects a single read row to its many2one
// [id, label] parts.
func crossCompanyParentPair(t *testing.T, side string, rows interface{}) (int64, string) {
	t.Helper()
	list, ok := rows.([]interface{})
	if !ok || len(list) != 1 {
		t.Fatalf("%s read returned %#v, want one row", side, rows)
	}
	record, _ := list[0].(map[string]interface{})
	pair, ok := record["parent_id"].([]interface{})
	if !ok || len(pair) != 2 {
		t.Fatalf("%s parent_id = %#v, want an [id, label] pair", side, record["parent_id"])
	}
	label, _ := pair[1].(string)
	return asInt64(pair[0]), label
}
