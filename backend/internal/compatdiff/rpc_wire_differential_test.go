package compatdiff

import "testing"

// TestDifferentialRPCWireValues pins the raw JSON-RPC value shapes godo and the
// pinned Odoo 18 reference return from read/search_read. Over JSON-RPC the
// reference answers a set many2one as a [id, display_name] pair and an empty
// field as false; godo used to answer a bare id and null. REST and the React
// client still rely on the bare/null Go-native shape, so the conversion lives in
// the JSON-RPC layer only and this test proves the wire values match.
//
// Ids differ between the two databases, so each side is checked against its own
// seeded parent id while the two display names must agree.
func TestDifferentialRPCWireValues(t *testing.T) {
	h := setupRecordAPIHarness(t)

	parentName := seedPrefix + "-RPCWire-Parent"
	childName := seedPrefix + "-RPCWire-Child"
	emptyName := seedPrefix + "-RPCWire-Empty"

	// Seed with a bare integer id: that is the shape the reference itself
	// requires on create (it rejects and ignores a [id, name] pair), and the
	// pair-normalization godo adds is covered separately below.
	godoParent := h.godoCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
	odooParent := h.odooCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
	godoChild := h.godoCreate(t, map[string]interface{}{"name": childName, "parent_id": godoParent})
	odooChild := h.odooCreate(t, map[string]interface{}{"name": childName, "parent_id": odooParent})
	godoEmpty := h.godoCreate(t, map[string]interface{}{"name": emptyName})
	odooEmpty := h.odooCreate(t, map[string]interface{}{"name": emptyName})
	h.godoIDs = append(h.godoIDs, godoParent, godoChild, godoEmpty)
	h.odooIDs = append(h.odooIDs, odooParent, odooChild, odooEmpty)

	t.Run("read set and empty many2one, empty char", func(t *testing.T) {
		fields := []interface{}{"name", "parent_id", "email"}

		godoRecord := h.readRPCRecord(t, "godo", godoChild, fields)
		odooRecord := h.readRPCRecord(t, "reference", odooChild, fields)
		assertRelationPair(t, "godo read child parent_id", godoRecord["parent_id"], godoParent, parentName)
		assertRelationPair(t, "reference read child parent_id", odooRecord["parent_id"], odooParent, parentName)
		assertWireFalse(t, "godo read child email", godoRecord["email"])
		assertWireFalse(t, "reference read child email", odooRecord["email"])

		godoEmptyRecord := h.readRPCRecord(t, "godo", godoEmpty, fields)
		odooEmptyRecord := h.readRPCRecord(t, "reference", odooEmpty, fields)
		assertWireFalse(t, "godo read empty parent_id", godoEmptyRecord["parent_id"])
		assertWireFalse(t, "reference read empty parent_id", odooEmptyRecord["parent_id"])
		assertWireFalse(t, "godo read empty email", godoEmptyRecord["email"])
		assertWireFalse(t, "reference read empty email", odooEmptyRecord["email"])
	})

	t.Run("search_read positional fields", func(t *testing.T) {
		// Odoo passes the field list as the second positional argument; the
		// reference's own call shape must both project the fields and convert
		// the many2one.
		godoFound := h.searchReadRPC(t, "godo",
			[]interface{}{[]interface{}{"id", "=", godoChild}}, []interface{}{"name", "parent_id"})
		assertSingleRelationRecord(t, "godo", godoFound, godoParent, parentName)
		odooFound := h.searchReadRPC(t, "reference",
			[]interface{}{[]interface{}{"id", "=", odooChild}}, []interface{}{"name", "parent_id"})
		assertSingleRelationRecord(t, "reference", odooFound, odooParent, parentName)
	})
}

// TestGodoRPCWireValuesForWebAndPairs covers the RPC-001 surface that has no
// faithful Odoo 18 counterpart to diff against:
//
//   - web_read/web_search_read. Odoo 18 answers these with a specification-shaped
//     relational value ({"id": N, "display_name": S}) and web_search_read wraps
//     the rows in {"length", "records"}; godo's contract here is the same
//     [id, display_name] pair and false as read/search_read, so it is checked
//     against godo alone rather than asserted equal to a different shape.
//   - create/write with a [id, name] pair. godo accepts and stores the pair so a
//     client can round-trip what it just read; the reference errors on create and
//     silently drops the pair on write, so this is a godo-side tolerance, not a
//     shared behavior.
func TestGodoRPCWireValuesForWebAndPairs(t *testing.T) {
	h := setupRecordAPIHarness(t)

	parentName := seedPrefix + "-RPCWeb-Parent"
	childName := seedPrefix + "-RPCWeb-Child"

	godoParent := h.godoCreate(t, map[string]interface{}{"name": parentName, "is_company": true})
	h.godoIDs = append(h.godoIDs, godoParent)

	// create honours the pair.
	godoChild := h.createPartnerRPC(t, "godo", map[string]interface{}{
		"name": childName, "parent_id": []interface{}{godoParent, parentName}})
	h.godoIDs = append(h.godoIDs, godoChild)

	fields := map[string]interface{}{"fields": []interface{}{"name", "parent_id"}}
	webRead := asRecordList(t, "godo web_read", h.rpcCall(t, "godo", "web_read", []interface{}{[]interface{}{godoChild}, fields}))
	if len(webRead) != 1 {
		t.Fatalf("godo web_read returned %d records, want 1", len(webRead))
	}
	assertRelationPair(t, "godo web_read parent_id", webRead[0]["parent_id"], godoParent, parentName)

	webSearch := asRecordList(t, "godo web_search_read", h.rpcCall(t, "godo", "web_search_read",
		[]interface{}{[]interface{}{[]interface{}{"id", "=", godoChild}}, fields}))
	if len(webSearch) != 1 {
		t.Fatalf("godo web_search_read returned %d records, want 1", len(webSearch))
	}
	assertRelationPair(t, "godo web_search_read parent_id", webSearch[0]["parent_id"], godoParent, parentName)

	// write honours the pair too, after starting from an empty relation.
	godoOther := h.godoCreate(t, map[string]interface{}{"name": seedPrefix + "-RPCWeb-Other"})
	h.godoIDs = append(h.godoIDs, godoOther)
	before := h.readRPCRecord(t, "godo", godoOther, []interface{}{"parent_id"})
	assertWireFalse(t, "godo before write parent_id", before["parent_id"])

	h.writeRPCPartner(t, "godo", godoOther, map[string]interface{}{
		"parent_id": []interface{}{godoParent, parentName}})
	after := h.readRPCRecord(t, "godo", godoOther, []interface{}{"parent_id"})
	assertRelationPair(t, "godo after write parent_id", after["parent_id"], godoParent, parentName)
}

func assertSingleRelationRecord(t *testing.T, side string, records []map[string]interface{}, wantID int64, wantName string) {
	t.Helper()
	if len(records) != 1 {
		t.Fatalf("%s search_read returned %d records, want 1", side, len(records))
	}
	if _, ok := records[0]["email"]; ok {
		t.Errorf("%s search_read returned email although only name/parent_id were requested: %v", side, records[0])
	}
	assertRelationPair(t, side+" search_read parent_id", records[0]["parent_id"], wantID, wantName)
}

// assertRelationPair checks the reference's [id, display_name] wire form.
func assertRelationPair(t *testing.T, label string, value interface{}, wantID int64, wantName string) {
	t.Helper()
	pair, ok := value.([]interface{})
	if !ok || len(pair) != 2 {
		t.Fatalf("%s = %#v, want a two-element [id, display_name] pair", label, value)
	}
	if got := asInt64(pair[0]); got != wantID {
		t.Errorf("%s id = %d, want %d", label, got, wantID)
	}
	name, ok := pair[1].(string)
	if !ok || name != wantName {
		t.Errorf("%s display_name = %#v, want %q", label, pair[1], wantName)
	}
}

// assertWireFalse checks the reference's false for an empty field; null or an
// absent key would leave a JSON null where Odoo clients expect false.
func assertWireFalse(t *testing.T, label string, value interface{}) {
	t.Helper()
	if value != false {
		t.Errorf("%s = %#v, want false", label, value)
	}
}

// rpcCall runs one partner execute_kw call on the chosen side and fails on a
// transport or RPC error.
func (h *diffHarness) rpcCall(t *testing.T, side, method string, args []interface{}) interface{} {
	t.Helper()
	if side == "godo" {
		result, err := h.godoRPC(t, partnerModel, method, args, nil)
		if err != nil {
			t.Fatalf("godo %s failed: %v", method, err)
		}
		return result
	}
	var result interface{}
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, method, args, nil, &result); err != nil {
		t.Fatalf("reference %s failed: %v", method, err)
	}
	return result
}

func (h *diffHarness) createPartnerRPC(t *testing.T, side string, values map[string]interface{}) int64 {
	t.Helper()
	id := asInt64(h.rpcCall(t, side, "create", []interface{}{values}))
	if id == 0 {
		t.Fatalf("%s create returned no id", side)
	}
	return id
}

func (h *diffHarness) writeRPCPartner(t *testing.T, side string, id int64, values map[string]interface{}) {
	t.Helper()
	h.rpcCall(t, side, "write", []interface{}{[]interface{}{id}, values})
}

func (h *diffHarness) readRPCRecord(t *testing.T, side string, id int64, fields []interface{}) map[string]interface{} {
	t.Helper()
	records := asRecordList(t, side+" read", h.rpcCall(t, side, "read", []interface{}{[]interface{}{id}, fields}))
	if len(records) != 1 {
		t.Fatalf("%s read of id %d returned %d records, want 1", side, id, len(records))
	}
	return records[0]
}

func (h *diffHarness) searchReadRPC(t *testing.T, side string, domain, fields []interface{}) []map[string]interface{} {
	t.Helper()
	return asRecordList(t, side+" search_read", h.rpcCall(t, side, "search_read", []interface{}{domain, fields}))
}

func asRecordList(t *testing.T, label string, raw interface{}) []map[string]interface{} {
	t.Helper()
	items, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("%s result = %#v, want a list of records", label, raw)
	}
	records := make([]map[string]interface{}, 0, len(items))
	for _, item := range items {
		record, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("%s record = %#v, want an object", label, item)
		}
		records = append(records, record)
	}
	return records
}
