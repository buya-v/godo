package compatdiff

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestDifferentialRPCAttachments pins TECH-001's ir.attachment create/read
// criterion against the pinned apps reference over JSON-RPC. The reference
// accepts base64 `datas`, stores the decoded bytes, derives type=binary, a
// content-guessed mimetype, file_size and the sha1 checksum, reads datas back
// base64 byte-identical, answers a url attachment with an octet-stream
// mimetype / size 0 / no checksum, returns one UUID from generate_access_token,
// finds the attachments by res_model/res_id, and deletes them when the resource
// record is unlinked. godo used to answer the wrong mimetype, size 0, no
// checksum, no datas, and failed generate_access_token.
func TestDifferentialRPCAttachments(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)
	h.deleteSeededAttachments(t)

	stamp := time.Now().UnixNano()
	partnerName := fmt.Sprintf("%s-ATT-Partner-%d", seedPrefix, stamp)

	// The partner is created through the harness helpers; attachments are
	// created and read over JSON-RPC on both sides.
	godoPartner := h.godoCreateModel(t, "res.partner", map[string]interface{}{"name": partnerName})
	odooPartner := h.odooCreateModel(t, "res.partner", map[string]interface{}{"name": partnerName})

	// Attachments do not share a foreign key with res.partner, so cleanup
	// removes them explicitly before its partner. The test unlinks the partner
	// itself; the cleanup is best effort for a failed run and skips the partner
	// once the test has already unlinked it.
	unlinked := false
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		h.ctx = ctx
		h.deleteResourceAttachments(t, "godo", godoPartner)
		h.deleteResourceAttachments(t, "reference", odooPartner)
		if !unlinked {
			h.deleteModelRPC(t, "godo", "res.partner", godoPartner)
			h.deleteModelRPC(t, "reference", "res.partner", odooPartner)
		}
	})

	textContent := []byte("ZQ7 attachment text!\n") // 21 bytes, no extension hint
	noteContent := []byte("second ZQ7 attachment\n")
	pngContent, err := base64.StdEncoding.DecodeString(
		"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatalf("decode pinned 1x1 PNG fixture: %v", err)
	}
	if len(pngContent) != 70 || len(textContent) != 21 {
		t.Fatalf("fixture sizes changed: text=%d png=%d", len(textContent), len(pngContent))
	}

	type binarySpec struct {
		tag     string
		name    string
		content []byte
		mime    string
	}
	specs := []binarySpec{
		{"text", fmt.Sprintf("%s-ATT-text.bin", seedPrefix), textContent, "text/plain"},
		{"png", fmt.Sprintf("%s-ATT-image.bin", seedPrefix), pngContent, "image/png"},
		{"note", fmt.Sprintf("%s-ATT-note.txt", seedPrefix), noteContent, "text/plain"},
	}

	type attachmentFixture struct {
		spec  binarySpec
		godo  int64
		odoo  int64
		datas string
	}
	fixtures := make([]attachmentFixture, 0, len(specs))

	readFields := []string{"name", "type", "mimetype", "file_size", "checksum", "res_model", "res_id", "public", "datas", "access_token"}
	for _, spec := range specs {
		datas := base64.StdEncoding.EncodeToString(spec.content)
		fixture := attachmentFixture{spec: spec, datas: datas}
		fixture.godo = h.attachmentCreate(t, true, map[string]interface{}{
			"name": spec.name, "res_model": "res.partner", "res_id": godoPartner, "datas": datas,
		})
		fixture.odoo = h.attachmentCreate(t, false, map[string]interface{}{
			"name": spec.name, "res_model": "res.partner", "res_id": odooPartner, "datas": datas,
		})
		fixtures = append(fixtures, fixture)
	}

	sum := sha1.Sum(textContent)
	textChecksum := hex.EncodeToString(sum[:])
	sum = sha1.Sum(pngContent)
	pngChecksum := hex.EncodeToString(sum[:])
	wantChecksum := map[string]string{
		specs[0].name: textChecksum,
		specs[1].name: pngChecksum,
		specs[2].name: fmt.Sprintf("%x", sha1.Sum(noteContent)),
	}

	for _, fixture := range fixtures {
		godoRec := h.rpcReadFields(t, true, "ir.attachment", fixture.godo, readFields...)
		odooRec := h.rpcReadFields(t, false, "ir.attachment", fixture.odoo, readFields...)

		// The surrogate res_id differs by design (each side owns its partner);
		// compare every derived field cross-side, then the side-specific id.
		godoFields := comparableAttachmentFields(godoRec)
		odooFields := comparableAttachmentFields(odooRec)
		h.compareRecordResult(t, fmt.Sprintf("ir.attachment %s derived fields", fixture.spec.tag), godoFields, odooFields)

		for _, side := range []struct {
			name string
			rec  map[string]interface{}
			id   int64
		}{{"godo", godoRec, godoPartner}, {"reference", odooRec, odooPartner}} {
			if got := asInt64(side.rec["res_id"]); got != side.id {
				t.Errorf("%s %s res_id = %v, want %d", side.name, fixture.spec.tag, side.rec["res_id"], side.id)
			}
			if got := side.rec["res_model"]; got != "res.partner" {
				t.Errorf("%s %s res_model = %#v, want res.partner", side.name, fixture.spec.tag, got)
			}
			if got := side.rec["mimetype"]; got != fixture.spec.mime {
				t.Errorf("%s %s mimetype = %#v, want %q", side.name, fixture.spec.tag, got, fixture.spec.mime)
			}
			if got := asInt64(side.rec["file_size"]); got != int64(len(fixture.spec.content)) {
				t.Errorf("%s %s file_size = %v, want %d", side.name, fixture.spec.tag, side.rec["file_size"], len(fixture.spec.content))
			}
			if got := side.rec["checksum"]; got != wantChecksum[fixture.spec.name] {
				t.Errorf("%s %s checksum = %#v, want %q", side.name, fixture.spec.tag, got, wantChecksum[fixture.spec.name])
			}
			if got := side.rec["type"]; got != "binary" {
				t.Errorf("%s %s type = %#v, want binary", side.name, fixture.spec.tag, got)
			}
			if got := side.rec["public"]; got != false {
				t.Errorf("%s %s public = %#v, want false", side.name, fixture.spec.tag, got)
			}
			// datas must round-trip byte-identical to what was written.
			gotDatas, ok := side.rec["datas"].(string)
			if !ok {
				t.Fatalf("%s %s datas = %#v (%T), want a base64 string", side.name, fixture.spec.tag, side.rec["datas"], side.rec["datas"])
			}
			decoded, err := base64.StdEncoding.DecodeString(gotDatas)
			if err != nil {
				t.Errorf("%s %s datas is not base64: %v", side.name, fixture.spec.tag, err)
				continue
			}
			if string(decoded) != string(fixture.spec.content) {
				t.Errorf("%s %s datas round-trip = %x, want %x", side.name, fixture.spec.tag, decoded, fixture.spec.content)
			}
			if gotDatas != fixture.datas {
				t.Errorf("%s %s datas wire value = %q, want %q", side.name, fixture.spec.tag, gotDatas, fixture.datas)
			}
		}
	}

	// A url attachment carries no content: octet-stream mimetype, size 0 and no
	// checksum on both sides.
	urlName := fmt.Sprintf("%s-ATT-url", seedPrefix)
	godoURL := h.attachmentCreate(t, true, map[string]interface{}{
		"name": urlName, "type": "url", "url": "https://example.com/zq7", "res_model": "res.partner", "res_id": godoPartner,
	})
	odooURL := h.attachmentCreate(t, false, map[string]interface{}{
		"name": urlName, "type": "url", "url": "https://example.com/zq7", "res_model": "res.partner", "res_id": odooPartner,
	})
	for _, side := range []struct {
		name string
		godo bool
		id   int64
	}{{"godo", true, godoURL}, {"reference", false, odooURL}} {
		rec := h.rpcReadFields(t, side.godo, "ir.attachment", side.id, "name", "type", "mimetype", "file_size", "checksum", "public")
		if got := rec["type"]; got != "url" {
			t.Errorf("%s url type = %#v, want url", side.name, got)
		}
		if got := rec["mimetype"]; got != "application/octet-stream" {
			t.Errorf("%s url mimetype = %#v, want application/octet-stream", side.name, got)
		}
		if got := asInt64(rec["file_size"]); got != 0 {
			t.Errorf("%s url file_size = %v, want 0", side.name, rec["file_size"])
		}
		if got := rec["checksum"]; got != false {
			t.Errorf("%s url checksum = %#v, want false", side.name, got)
		}
	}

	// search_read by res_model/res_id must find all four attachments on both
	// sides, including the url one.
	wantNames := map[string]bool{specs[0].name: true, specs[1].name: true, specs[2].name: true, urlName: true}
	for _, side := range []struct {
		name string
		godo bool
		id   int64
	}{{"godo", true, godoPartner}, {"reference", false, odooPartner}} {
		names := h.attachmentNames(t, side.godo, side.id)
		if len(names) != len(wantNames) {
			t.Errorf("%s search by res_model/res_id found %d attachments %v, want %d", side.name, len(names), names, len(wantNames))
		}
		for name := range wantNames {
			if !names[name] {
				t.Errorf("%s search by res_model/res_id did not find %q (got %v)", side.name, name, names)
			}
		}
	}

	// generate_access_token returns a one-element list with a UUID, persists it,
	// and is idempotent on a second call. Pin it on the first text attachment.
	tokenAttachment := fixtures[0]
	for _, side := range []struct {
		name string
		godo bool
		id   int64
	}{{"godo", true, tokenAttachment.godo}, {"reference", false, tokenAttachment.odoo}} {
		result, class := h.attachmentExecute(t, side.godo, "ir.attachment", "generate_access_token", []interface{}{[]interface{}{side.id}})
		if class != nil {
			t.Fatalf("%s generate_access_token raised %s: %s", side.name, class.Name, class.Message)
		}
		tokens, ok := result.([]interface{})
		if !ok || len(tokens) != 1 {
			t.Fatalf("%s generate_access_token = %#v, want a one-element list", side.name, result)
		}
		token, ok := tokens[0].(string)
		if !ok {
			t.Fatalf("%s generate_access_token token = %#v, want a string", side.name, tokens[0])
		}
		if _, err := uuid.Parse(token); err != nil {
			t.Errorf("%s generate_access_token = %q, want a UUID: %v", side.name, token, err)
		}
		rec := h.rpcReadFields(t, side.godo, "ir.attachment", side.id, "access_token")
		if got := rec["access_token"]; got != token {
			t.Errorf("%s access_token read = %#v, want the generated %q", side.name, got, token)
		}
		again, class := h.attachmentExecute(t, side.godo, "ir.attachment", "generate_access_token", []interface{}{[]interface{}{side.id}})
		if class != nil {
			t.Fatalf("%s second generate_access_token raised %s: %s", side.name, class.Name, class.Message)
		}
		if fmt.Sprintf("%v", again) != fmt.Sprintf("%v", result) {
			t.Errorf("%s generate_access_token is not idempotent: first %v, second %v", side.name, result, again)
		}
	}

	// ACCESS leg (TECH-001a): a restricted non-admin user must see an
	// attachment only when it can read the record the attachment hangs off.
	// Odoo 18 models no ir.rule on ir.attachment and gates the owning record in
	// ir_attachment._search, which delegates to ResModel.search's record rules;
	// godo's REST route mirrors that by checking security.PermRead against
	// att.ResModel. search_read (not read-by-id) is the RPC that observes the
	// reference's delegation, because ir_attachment.read never calls check().
	// The subtest authenticates as the same salesman role
	// TestSecurityACLDifferential and TestDifferentialIdentityContextSpoof
	// build and reads fixtures[0] (attached to the readable ZQ7Diff partner)
	// and an attachment on a ZQ7AttAcl sale.order owned by another salesman.
	// Differences are RECORDED, not forced to agree, matching SEC-004c; no
	// production access-control code is changed.
	t.Run("restricted_user_attachment_access", func(t *testing.T) {
		h.runAttachmentAccessLeg(t, tokenAttachment.godo, tokenAttachment.odoo)
	})

	// Unlinking the resource deletes its attachments: the reference's
	// BaseModel.unlink does this, and a search_read afterwards must find none on
	// either side.
	h.attachmentExecute(t, true, "res.partner", "unlink", []interface{}{[]interface{}{godoPartner}})
	h.attachmentExecute(t, false, "res.partner", "unlink", []interface{}{[]interface{}{odooPartner}})
	unlinked = true
	for _, side := range []struct {
		name string
		godo bool
		id   int64
	}{{"godo", true, godoPartner}, {"reference", false, odooPartner}} {
		if names := h.attachmentNames(t, side.godo, side.id); len(names) != 0 {
			t.Errorf("%s attachments survived the resource unlink: %v", side.name, names)
		}
	}

	// Reading the now-deleted attachment by id must behave the same on both
	// sides. Neither the reference nor godo raises here, so compare the result
	// (an empty read) directly.
	godoRead, godoClass := h.attachmentExecute(t, true, "ir.attachment", "read", []interface{}{[]interface{}{tokenAttachment.godo}, []interface{}{"name"}})
	odooRead, odooClass := h.attachmentExecute(t, false, "ir.attachment", "read", []interface{}{[]interface{}{tokenAttachment.odoo}, []interface{}{"name"}})
	if godoClass != nil || odooClass != nil {
		h.compareMissingError(t, "ir.attachment read after resource unlink", godoClass, odooClass)
	} else {
		h.compareRecordResult(t, "ir.attachment read after resource unlink", godoRead, odooRead)
	}
}

// TestDifferentialAttachmentActiveColumnAbsent pins REF-001h's premise and its
// result. Odoo 18 models no archive state on ir.attachment or
// ir.config_parameter, so after godo's base module migration 000013 drops the
// two godo-only columns neither side's fields_get may declare `active`. Before
// the drop godo answered `active` on both models, which is the generational
// leftover this slice removes; the reference never did.
func TestDifferentialAttachmentActiveColumnAbsent(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	for _, model := range []string{"ir.attachment", "ir.config_parameter"} {
		model := model
		t.Run(model, func(t *testing.T) {
			if !h.referenceHasModel(t, model) {
				t.Fatalf("reference database has no %s model; the REF-001h premise cannot be verified", model)
			}
			for _, side := range []string{"godo", "reference"} {
				fields := attachmentFieldSurface(t, h, side, model)
				if _, ok := fields["active"]; ok {
					t.Errorf("%s %s.fields_get declares active, but Odoo 18 models no archive state on %s", side, model, model)
				}
			}
		})
	}
}

// attachmentFieldSurface runs fields_get on one model for one side.
func attachmentFieldSurface(t *testing.T, h *diffHarness, side, model string) map[string]interface{} {
	t.Helper()
	result := h.callModelRPC(t, side, model, "fields_get", []interface{}{})
	fields, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("%s %s fields_get returned %#v, want an object", side, model, result)
	}
	return fields
}

// comparableAttachmentFields drops the per-database id and res_id so the
// derived values can be compared cross-side.
func comparableAttachmentFields(record map[string]interface{}) map[string]interface{} {
	fields := map[string]interface{}{}
	for _, key := range []string{"name", "type", "mimetype", "file_size", "checksum", "res_model", "public", "access_token"} {
		fields[key] = record[key]
	}
	return fields
}

// attachmentCreate creates one ir.attachment over JSON-RPC on the chosen side
// and returns its id.
func (h *diffHarness) attachmentCreate(t *testing.T, godo bool, values map[string]interface{}) int64 {
	t.Helper()
	result, class := h.attachmentExecute(t, godo, "ir.attachment", "create", []interface{}{values})
	if class != nil {
		t.Fatalf("%s ir.attachment.create raised %s: %s", sideLabel(godo), class.Name, class.Message)
	}
	id := asInt64(result)
	if id == 0 {
		t.Fatalf("%s ir.attachment.create returned %#v, want an id", sideLabel(godo), result)
	}
	return id
}

// attachmentExecute runs one execute_kw call over JSON-RPC on the chosen side,
// returning the raw result and the error class when the endpoint reported a
// domain error. A transport error is fatal.
func (h *diffHarness) attachmentExecute(t *testing.T, godo bool, model, method string, args []interface{}) (interface{}, *rpcErrorClass) {
	t.Helper()
	var (
		result interface{}
		class  *rpcErrorClass
		err    error
	)
	if godo {
		result, class, err = h.godoExecuteKW(t, model, method, args, nil)
	} else {
		result, class, err = h.odooExecuteKW(t, model, method, args, nil)
	}
	if err != nil {
		t.Fatalf("%s %s.%s transport error: %v", sideLabel(godo), model, method, err)
	}
	return result, class
}

// attachmentNames returns the names of the attachments linked to a resource
// over JSON-RPC search_read, keyed by name for set comparison.
func (h *diffHarness) attachmentNames(t *testing.T, godo bool, resourceID int64) map[string]bool {
	t.Helper()
	result, class := h.attachmentExecute(t, godo, "ir.attachment", "search_read", []interface{}{
		[]interface{}{
			[]interface{}{"res_model", "=", "res.partner"},
			[]interface{}{"res_id", "=", resourceID},
		},
		[]interface{}{"id", "name"},
	})
	if class != nil {
		t.Fatalf("%s search_read ir.attachment raised %s: %s", sideLabel(godo), class.Name, class.Message)
	}
	names := map[string]bool{}
	for _, record := range asRecordList(t, sideLabel(godo)+" ir.attachment search_read", result) {
		if name, ok := record["name"].(string); ok {
			names[name] = true
		}
	}
	return names
}

// deleteResourceAttachments removes every attachment linked to one resource,
// best effort, before the resource itself is deleted.
func (h *diffHarness) deleteResourceAttachments(t *testing.T, side string, resourceID int64) {
	t.Helper()
	godo := side == "godo"
	domain := []interface{}{
		[]interface{}{"res_model", "=", "res.partner"},
		[]interface{}{"res_id", "=", resourceID},
	}
	result, _ := h.attachmentExecute(t, godo, "ir.attachment", "search_read", []interface{}{domain, []interface{}{"id"}})
	records, ok := result.([]interface{})
	if !ok {
		return
	}
	for _, item := range records {
		record, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		id := asInt64(record["id"])
		if id == 0 {
			continue
		}
		if _, class := h.attachmentExecute(t, godo, "ir.attachment", "unlink", []interface{}{[]interface{}{id}}); class != nil {
			h.logf("%s unlink ir.attachment %d raised %s: %s", side, id, class.Name, class.Message)
		}
	}
}

// deleteSeededAttachments removes ZQ7-prefixed attachments an interrupted
// earlier run may have left with a dangling res_id on either reference.
func (h *diffHarness) deleteSeededAttachments(t *testing.T) {
	t.Helper()
	for _, side := range []string{"godo", "reference"} {
		if ids := h.searchIDsModel(t, side, "ir.attachment", []interface{}{[]interface{}{"name", "ilike", seedPrefix}}); len(ids) > 0 {
			t.Logf("%s: removing %d leftover seeded ir.attachment record(s)", side, len(ids))
			for _, id := range ids {
				h.deleteModelRPC(t, side, "ir.attachment", id)
			}
		}
	}
}

func sideLabel(godo bool) string {
	if godo {
		return "godo"
	}
	return "reference"
}

// attachmentAccessPrefix marks every record the attachment access leg creates
// on either side so it can be removed before the test returns.
const attachmentAccessPrefix = "ZQ7AttAcl"

// runAttachmentAccessLeg is TECH-001a. It builds the same restricted salesman
// role TestSecurityACLDifferential and TestDifferentialIdentityContextSpoof use,
// creates an owning sale.order that belongs to a different salesman, creates an
// attachment on the readable partner (the caller's fixture) and one on that
// foreign order, then reads both as the restricted user over JSON-RPC and
// compares the two sides through the harness equivalence helper.
func (h *diffHarness) runAttachmentAccessLeg(t *testing.T, gReadable, oReadable int64) {
	t.Helper()
	godoURL := h.godo.BaseURL
	refURL := h.odoo.BaseURL
	refDB := h.odoo.DB

	godoAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", h.godo.Token,
			[]interface{}{"godo", int64(2), "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooAdminCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, h.odoo.UID, h.odoo.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	roles, err := resolveACLRoles(t, godoAdminCall, odooAdminCall)
	if err != nil {
		t.Fatalf("resolving the reference roles for the access leg: %v", err)
	}
	var role aclRole
	for _, candidate := range roles {
		if candidate.key == "salesman" {
			role = candidate
		}
	}
	if len(role.godoGroups) == 0 || len(role.odooGroups) == 0 {
		t.Fatalf("the salesman role did not resolve to groups on both sides: %+v", role)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	const password = "ZQ7-AttAcl-pass-1"
	partnerName := attachmentAccessPrefix + " Partner " + suffix
	loginFor := func(tag string) string {
		return fmt.Sprintf("%s.%s.%s@example.test", attachmentAccessPrefix, tag, suffix)
	}

	// The leg owns a sale.order assigned to a second salesman; the reader is a
	// salesman too, so the order is hidden from it by the reference's personal
	// rule (and by godo's equivalent), which is what makes the owning record
	// unreadable rather than merely unassigned (unassigned orders are readable).
	createUser := func(call accessCall, tag string, groups []int64) int64 {
		t.Helper()
		result, class := call(t, "res.users", "create", []interface{}{map[string]interface{}{
			"name":  attachmentAccessPrefix + " " + tag + " " + suffix,
			"login": loginFor(tag), "password": password, "active": true,
			"groups_id": []interface{}{[]interface{}{6, 0, int64IDs(groups)}},
		}}, nil)
		if class != nil {
			t.Fatalf("admin res.users.create for the %s probe refused: %s %s", tag, class.Name, class.Message)
		}
		return firstID(result)
	}
	gOwnerID := createUser(godoAdminCall, "owner", role.godoGroups)
	oOwnerID := createUser(odooAdminCall, "owner", role.odooGroups)
	createUser(godoAdminCall, "reader", role.godoGroups)
	createUser(odooAdminCall, "reader", role.odooGroups)

	createPartner := func(call accessCall) int64 {
		t.Helper()
		result, class := call(t, "res.partner", "create", []interface{}{map[string]interface{}{"name": partnerName}}, nil)
		if class != nil {
			t.Fatalf("admin res.partner.create for the access leg refused: %s %s", class.Name, class.Message)
		}
		return firstID(result)
	}
	gPartnerID := createPartner(godoAdminCall)
	oPartnerID := createPartner(odooAdminCall)

	createForeignOrder := func(call accessCall, ownerID, partnerID int64) int64 {
		t.Helper()
		result, class := call(t, "sale.order", "create", []interface{}{map[string]interface{}{
			"partner_id": partnerID, "user_id": ownerID,
			"origin": attachmentAccessPrefix + " Foreign Order " + suffix,
		}}, nil)
		if class != nil {
			t.Fatalf("admin sale.order.create for the access leg refused: %s %s", class.Name, class.Message)
		}
		return firstID(result)
	}
	gOrderID := createForeignOrder(godoAdminCall, gOwnerID, gPartnerID)
	oOrderID := createForeignOrder(odooAdminCall, oOwnerID, oPartnerID)

	foreignDatas := base64.StdEncoding.EncodeToString([]byte("ZQ7 access foreign order!\n"))
	gUnreadable := h.attachmentCreate(t, true, map[string]interface{}{
		"name":      attachmentAccessPrefix + "-unreadable-" + suffix,
		"res_model": "sale.order", "res_id": gOrderID, "datas": foreignDatas,
	})
	oUnreadable := h.attachmentCreate(t, false, map[string]interface{}{
		"name":      attachmentAccessPrefix + "-unreadable-" + suffix,
		"res_model": "sale.order", "res_id": oOrderID, "datas": foreignDatas,
	})

	// Best effort: the probe is found by its own prefix, so an interrupted run
	// cannot accumulate ZQ7AttAcl rows on the shared reference. The harness
	// context is swapped only for the duration of the cleanup so the parent
	// test's later unlink calls still have a live context.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		parentCtx := h.ctx
		h.ctx = ctx
		defer func() { h.ctx = parentCtx }()
		cleanupAttachmentAccessRecords(t, godoAdminCall, attachmentAccessPrefix)
		cleanupAttachmentAccessRecords(t, odooAdminCall, attachmentAccessPrefix)
	})

	// The internal-user ACL on ir.attachment is the structural reason a
	// restricted JSON-RPC caller is refused: the reference grants base.group_user
	// read on the model and delegates to the owning record, godo seeds only an
	// admin-group row. Recorded, not asserted equal.
	gACL := attachmentModelACLCount(t, godoAdminCall)
	oACL := attachmentModelACLCount(t, odooAdminCall)
	t.Logf("ir.attachment ir.model.access rows: godo=%d reference=%d", gACL, oACL)

	gReaderLogin := loginFor("reader")
	gReaderSession := &GodoAdapter{BaseURL: godoURL}
	gReader, err := gReaderSession.Login(h.ctx, gReaderLogin, password)
	if err != nil {
		t.Fatalf("godo login as the restricted reader: %v", err)
	}
	oReaderSession := &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := oReaderSession.Authenticate(h.ctx, gReaderLogin, password); err != nil {
		t.Fatalf("reference login as the restricted reader: %v", err)
	}
	godoReaderCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, godoURL+"/jsonrpc", gReaderSession.Token,
			[]interface{}{"godo", gReader.UserID, "admin", model, method, args, emptyIfNil(kwargs)})
	})
	odooReaderCall := accessCall(func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		return h.rawModelCall(t, refURL+"/jsonrpc", "",
			[]interface{}{refDB, oReaderSession.UID, oReaderSession.APIKey, model, method, args, emptyIfNil(kwargs)})
	})

	// A user must be able to read the readable attachment on both sides; if the
	// reference hides it the leg's premise has changed and is reported as
	// reference drift, not absorbed.
	gReadableOut := attachmentAccessObservation(t, godoReaderCall, gReadable)
	oReadableOut := attachmentAccessObservation(t, odooReaderCall, oReadable)
	t.Logf("measured attachment access on a READABLE owning record: godo=%v reference=%v", gReadableOut, oReadableOut)
	if !attachmentObservationVisible(oReadableOut) {
		t.Errorf("reference: a restricted salesman cannot see an attachment on a readable partner: %v", oReadableOut)
	}
	h.compareAttachmentAccess(t, "attachment-access/readable-owner",
		"an attachment on a record the caller can read must be readable", gReadableOut, oReadableOut)

	gUnreadableOut := attachmentAccessObservation(t, godoReaderCall, gUnreadable)
	oUnreadableOut := attachmentAccessObservation(t, odooReaderCall, oUnreadable)
	t.Logf("measured attachment access on an UNREADABLE owning record: godo=%v reference=%v", gUnreadableOut, oUnreadableOut)
	if attachmentObservationVisible(oUnreadableOut) {
		t.Errorf("reference: a restricted salesman can see an attachment on an order it cannot read: %v", oUnreadableOut)
	}
	if attachmentObservationVisible(gUnreadableOut) {
		t.Logf("POSSIBLE ACCESS-CONTROL FINDING (TECH-001): godo exposed an attachment whose owning sale.order is hidden from the restricted caller: %v", gUnreadableOut)
	}
	h.compareAttachmentAccess(t, "attachment-access/unreadable-owner",
		"an attachment on a record the caller cannot read must not be exposed", gUnreadableOut, oUnreadableOut)
}

// attachmentAccessObservation reads one attachment by id through search_read as
// the restricted caller and projects what is observable: whether the attachment
// was exposed, and the mechanism by which it was decided -- "allowed" (returned
// to the caller), "filtered" (the call succeeded but returned nothing) or
// "refused" (an AccessError). search_read is the gated RPC: the reference
// delegates attachment access to the owning record in ir_attachment._search,
// whereas read-by-id is not filtered by the reference.
func attachmentAccessObservation(t *testing.T, call accessCall, id int64) map[string]interface{} {
	t.Helper()
	result, class := call(t, "ir.attachment", "search_read", []interface{}{
		[]interface{}{[]interface{}{"id", "=", id}},
		[]interface{}{"id", "name"},
	}, nil)
	if class != nil {
		name := class.Name
		if name == "" {
			name = class.Message
		}
		return map[string]interface{}{"exposed": false, "mechanism": "refused", "error": name}
	}
	visible := false
	for _, row := range asMapList(result) {
		if asInt64(row["id"]) == id {
			visible = true
		}
	}
	mechanism := "filtered"
	if visible {
		mechanism = "allowed"
	}
	return map[string]interface{}{"exposed": visible, "mechanism": mechanism}
}

// attachmentObservationVisible reports whether the restricted caller could see
// the attachment, the dimension the access leg is about; the mechanism may still
// differ between the sides and is compared separately.
func attachmentObservationVisible(observation map[string]interface{}) bool {
	visible, _ := observation["exposed"].(bool)
	return visible
}

// compareAttachmentAccess compares the two sides with the harness equivalence
// helper. A divergence is RECORDED with both measurements and the reason
// instead of being absorbed or forced to agree, matching SEC-004c.
func (h *diffHarness) compareAttachmentAccess(t *testing.T, scenario, reason string, godo, odoo map[string]interface{}) {
	t.Helper()
	reference := Observation{Scenario: scenario, Capability: "TECH-001", Operation: "execute_kw", Result: odoo}
	candidate := Observation{Scenario: scenario, Capability: "TECH-001", Operation: "execute_kw", Result: godo}
	if err := Compare(reference, candidate, Options{IgnoreErrorMessage: true}); err != nil {
		t.Logf("RECORDED DIVERGENCE (TECH-001 access leg): %s; reason: %s; godo=%v reference=%v\n%v",
			scenario, reason, godo, odoo, err)
		return
	}
	t.Logf("equivalent: godo matches the pinned Odoo reference for %q", scenario)
}

// attachmentModelACLCount counts the ir.model.access rows that name
// ir.attachment on one side, resolved through ir.model so no id is assumed.
func attachmentModelACLCount(t *testing.T, call accessCall) int {
	t.Helper()
	rows, class := call(t, "ir.model", "search_read",
		[]interface{}{[]interface{}{[]interface{}{"model", "=", "ir.attachment"}}},
		map[string]interface{}{"fields": []interface{}{"id"}})
	if class != nil {
		t.Fatalf("ir.model search_read for ir.attachment refused: %s %s", class.Name, class.Message)
	}
	list := asMapList(rows)
	if len(list) != 1 {
		t.Fatalf("ir.model rows for ir.attachment = %d, want 1", len(list))
	}
	modelID := asInt64(list[0]["id"])
	count, class := call(t, "ir.model.access", "search_count",
		[]interface{}{[]interface{}{[]interface{}{"model_id", "=", modelID}}}, nil)
	if class != nil {
		t.Fatalf("ir.model.access search_count refused: %s %s", class.Name, class.Message)
	}
	return int(asInt64(count))
}

// cleanupAttachmentAccessRecords removes ZQ7AttAcl probe rows on one side in
// dependency order: attachments and orders before the users and partner they
// reference. godo's sale_order.user_id foreign key is NO ACTION, so an order
// left behind would block its owner's unlink.
func cleanupAttachmentAccessRecords(t *testing.T, call accessCall, prefix string) {
	t.Helper()
	if ids := securityACLSearchIDs(t, call, "ir.attachment", [][]interface{}{{"name", "ilike", prefix}}); len(ids) > 0 {
		call(t, "ir.attachment", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	if ids := securityACLSearchIDs(t, call, "sale.order", [][]interface{}{{"origin", "ilike", prefix}}); len(ids) > 0 {
		call(t, "sale.order", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	users := securityACLSearchIDs(t, call, "res.users", [][]interface{}{{"login", "ilike", prefix}})
	var partners []int64
	for _, userID := range users {
		rows, class := call(t, "res.users", "read", []interface{}{int64IDs([]int64{userID}), []interface{}{"partner_id"}}, nil)
		if class != nil {
			continue
		}
		for _, row := range asMapList(rows) {
			if id, ok := relationID(row["partner_id"]); ok && id != 0 {
				partners = append(partners, id)
			}
		}
	}
	if len(users) > 0 {
		call(t, "res.users", "unlink", []interface{}{int64IDs(users)}, nil)
	}
	if ids := uniqueIDs(partners); len(ids) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
	if ids := securityACLSearchIDs(t, call, "res.partner", [][]interface{}{{"name", "ilike", prefix}}); len(ids) > 0 {
		call(t, "res.partner", "unlink", []interface{}{int64IDs(ids)}, nil)
	}
}
