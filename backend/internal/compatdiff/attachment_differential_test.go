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
