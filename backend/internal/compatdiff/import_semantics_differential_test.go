package compatdiff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// E2E-IMPORT-001a compares how the pinned Odoo reference and godo report and
// commit the same logical CSV-style import of res.partner rows. The reference's
// entry point is the model method res.partner.load(fields, rows), callable over
// JSON-RPC; godo exposes a REST route, POST /api/v1/{model}/import, that accepts
// only a multipart CSV upload (backend/internal/api/rest/router.go). The
// transports and error shapes differ by construction, so this test compares the
// OUTCOME -- which ZQ7-prefixed records exist afterwards and whether either side
// reported an error -- and records the wire-shape difference separately. Every
// record it creates carries the "ZQ7IMP" prefix and is deleted by the cleanup
// registered below.
//
// The expected outcomes were measured live on the pinned reference and on the
// godo dev server before this test was written (2026-09-20):
//   - all valid rows: both sides create every row and report no error.
//   - one bad row among good ones: the reference rolls the whole load back and
//     creates nothing; godo commits the good rows AND creates the bad row with
//     its unparseable country_id silently dropped.
//   - all rows bad (no field survives): the reference commits nothing and
//     returns structured per-row messages; godo commits nothing and answers
//     HTTP 400 with the flat "line N, field 'X'" errors joined into one string
//     and truncated to the first five.
//
// godo's import is multipart-only and cannot travel through
// GodoAdapter.ModelRequest (which sends JSON), so godoImportCSV posts the
// multipart body itself.
func TestDifferentialImportResultSemantics(t *testing.T) {
	h := setupRecordAPIHarness(t)

	prefix := fmt.Sprintf("ZQ7IMP%d", time.Now().UnixNano())
	t.Cleanup(func() { h.removeImportRecords(t, prefix) })

	t.Run("all_valid", func(t *testing.T) {
		first := prefix + "-A1"
		second := prefix + "-A2"
		names := []string{first, second}

		refResult := h.odooLoadPartners(t, [][]interface{}{{first, ""}, {second, ""}})
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV([][]string{{first, ""}, {second, ""}}))

		refOutcome := h.importOutcome(t, "reference", names, refResult.errorsReported())
		godoOutcome := h.importOutcome(t, "godo", names, godoResult.errorsReported())
		assertImportEquivalence(t, "all_valid", godoOutcome, refOutcome, godoResult)
	})

	t.Run("mixed_one_bad_row", func(t *testing.T) {
		first := prefix + "-B1"
		bad := prefix + "-BAD"
		second := prefix + "-B2"
		names := []string{first, bad, second}

		refResult := h.odooLoadPartners(t, [][]interface{}{
			{first, ""}, {bad, "ZZZIMPNOPE"}, {second, ""},
		})
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV([][]string{
			{first, ""}, {bad, "ZZZIMPNOPE"}, {second, ""},
		}))

		refOutcome := h.importOutcome(t, "reference", names, refResult.errorsReported())
		godoOutcome := h.importOutcome(t, "godo", names, godoResult.errorsReported())
		t.Logf("mixed_one_bad_row: godo HTTP %d imported=%d failed=%d parse_errors=%v",
			godoResult.StatusCode, godoResult.Imported, godoResult.Failed, godoResult.ParseErrors)
		recordImportDivergence(t, "mixed_one_bad_row", godoOutcome, refOutcome,
			importOutcome{Created: sortedImportNames(names), ErrorsReported: true},
			importOutcome{Created: []string{}, ErrorsReported: true},
			"godo commits the two valid rows and even creates the bad row with its "+
				"unparseable country_id silently dropped, while the reference rolls the "+
				"whole load back and commits nothing")
	})

	// E2E-IMPORT-001b: godo's import path is more lenient than godo's own ORM.
	// The SAME unparseable many2one value the import handler accepts-and-drops
	// (its per-field parse loop appends to parse_errors and continues) is
	// rejected by res.partner.create over godo's own JSON-RPC, which leaves no
	// row behind. This subtest pins the godo-internal contrast, not an Odoo
	// differential: the reference's whole-load rollback for this field value is
	// already pinned by mixed_one_bad_row above.
	t.Run("import_accepts_what_orm_rejects", func(t *testing.T) {
		badValue := "ZZZIMPNOPE"
		importName := prefix + "-C1"
		createName := prefix + "-C2"

		// Half one: the import path. The bad country_id is caught by the
		// handler's per-field parse loop, appended to parse_errors, dropped from
		// the record, and the row is created anyway while failed stays 0.
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV([][]string{{importName, badValue}}))
		if godoResult.StatusCode != http.StatusOK {
			t.Errorf("import_accepts_what_orm_rejects: import status = %d, want 200", godoResult.StatusCode)
		}
		if godoResult.Failed != 0 {
			t.Errorf("import_accepts_what_orm_rejects: import failed = %d, want 0", godoResult.Failed)
		}
		if godoResult.Imported != 1 {
			t.Errorf("import_accepts_what_orm_rejects: import imported = %d, want 1", godoResult.Imported)
		}
		if len(godoResult.ParseErrors) == 0 {
			t.Errorf("import_accepts_what_orm_rejects: import reported no parse_errors for the unparseable country_id")
		}
		namedField := false
		for _, parseError := range godoResult.ParseErrors {
			if strings.Contains(parseError, "country_id") {
				namedField = true
			}
		}
		if !namedField {
			t.Errorf("import_accepts_what_orm_rejects: parse_errors %v do not name country_id", godoResult.ParseErrors)
		}
		if observed := h.godoObservedNames(t, []string{importName}); !reflect.DeepEqual(observed, []string{importName}) {
			t.Errorf("import_accepts_what_orm_rejects: import created %v, want exactly [%s]", observed, importName)
		}
		if countryID, present := h.godoSingleRowField(t, importName, "country_id"); !present || countryID != nil {
			t.Errorf("import_accepts_what_orm_rejects: imported row country_id = %#v (present %t), want empty", countryID, present)
		}

		// Half two: godo's own ORM. The same value is rejected by create, which
		// raises the reference-like SQLSTATE 22P02 error and persists nothing.
		_, class, err := h.godoExecuteKW(t, partnerModel, "create",
			[]interface{}{map[string]interface{}{"name": createName, "country_id": badValue}}, nil)
		if err != nil {
			t.Fatalf("import_accepts_what_orm_rejects: godo create transport failure: %v", err)
		}
		errText := "(no error)"
		if class == nil {
			t.Errorf("import_accepts_what_orm_rejects: godo ORM create accepted country_id %q; want an error", badValue)
		} else {
			errText = class.Message
			if !strings.Contains(class.Message, "SQLSTATE 22P02") {
				t.Errorf("import_accepts_what_orm_rejects: godo create error %q lacks SQLSTATE 22P02", class.Message)
			}
			if !strings.Contains(class.Message, "invalid input syntax for type integer") {
				t.Errorf("import_accepts_what_orm_rejects: godo create error %q does not name the integer parse failure", class.Message)
			}
		}
		if surviving := h.godoObservedNames(t, []string{createName}); len(surviving) != 0 {
			t.Errorf("import_accepts_what_orm_rejects: godo ORM create rejected the value but %v survived", surviving)
		}

		t.Logf("E2E-IMPORT-001b godo-internal contrast: unparseable country_id %q is DROPPED by the import path (HTTP %d, imported %d, failed %d, parse_errors %v, row present with country_id empty) but REJECTED by res.partner.create over JSON-RPC (%q) with zero rows left behind; the reference's whole-load rollback for this value is pinned by mixed_one_bad_row",
			badValue, godoResult.StatusCode, godoResult.Imported, godoResult.Failed, godoResult.ParseErrors, errText)
	})

	t.Run("all_bad", func(t *testing.T) {
		var godoRows [][]string
		var refRows [][]interface{}
		for i := 1; i <= 6; i++ {
			value := fmt.Sprintf("ZQ7BADVAL%d", i)
			godoRows = append(godoRows, []string{"", value})
			refRows = append(refRows, []interface{}{"", value})
		}

		// A rejected blank-name import cannot be observed by name afterwards, so
		// guard the "nothing committed" claim with the godo partner count whose
		// name is exactly empty before and after the request. godo is isolated
		// (godo_oh), so that count is stable.
		blankBefore := len(h.godoObservedNames(t, []string{""}))
		refResult := h.odooLoadPartners(t, refRows)
		godoResult := h.godoImportCSV(t, partnerModel, buildImportCSV(godoRows))
		blankAfter := len(h.godoObservedNames(t, []string{""}))
		if blankBefore != blankAfter {
			t.Errorf("all_bad: godo blank-name partner count changed from %d to %d; the rejected import committed rows",
				blankBefore, blankAfter)
		}

		refOutcome := importOutcome{Created: []string{}, ErrorsReported: refResult.errorsReported()}
		godoOutcome := importOutcome{Created: []string{}, ErrorsReported: godoResult.errorsReported()}
		assertImportEquivalence(t, "all_bad", godoOutcome, refOutcome, godoResult)

		// The reference reports structured messages; godo answers with one flat,
		// joined and truncated string. Pin both shapes so a change is caught.
		if len(refResult.Messages) == 0 {
			t.Errorf("all_bad: reference reported no structured messages")
		}
		for i, message := range refResult.Messages {
			if _, ok := message["type"].(string); !ok {
				t.Errorf("all_bad: reference message %d has no string type: %v", i, message)
			}
			if _, ok := message["message"].(string); !ok {
				t.Errorf("all_bad: reference message %d has no string message: %v", i, message)
			}
		}
		if godoResult.StatusCode != http.StatusBadRequest {
			t.Errorf("all_bad: godo status = %d, want 400", godoResult.StatusCode)
		}
		if len(godoResult.CreatedIDs) != 0 {
			t.Errorf("all_bad: godo reported created_ids %v for a rejected import", godoResult.CreatedIDs)
		}
		if !strings.Contains(godoResult.Error, "line ") {
			t.Errorf("all_bad: godo rejection body %q is not the flat \"line N\" error string", godoResult.Error)
		}
		if got := strings.Count(godoResult.Error, "line "); got != 5 {
			t.Errorf("all_bad: godo error string mentions %d \"line \" entries, want the first five", got)
		}
		if !strings.Contains(godoResult.Error, "ZQ7BADVAL1") {
			t.Errorf("all_bad: godo error string %q does not name the first bad value", godoResult.Error)
		}
		if strings.Contains(godoResult.Error, "ZQ7BADVAL6") {
			t.Errorf("all_bad: godo error string %q names the sixth bad value; it is not truncated to the first five", godoResult.Error)
		}
		t.Logf("E2E-IMPORT-001a RECORDED DIVERGENCE (all_bad, error shape): reference returns %d structured messages (each with type/message) at HTTP 200 while godo answers HTTP 400 with the flat 'line N, field' errors joined into one string and truncated to the first five: %q",
			len(refResult.Messages), godoResult.Error)
	})
}

// godoImportResponse is the wire body of godo's import handler: HTTP 200 with
// total_rows/imported/failed/created_ids and an optional parse_errors list, or
// HTTP 400 with code/error.
type godoImportResponse struct {
	StatusCode  int      `json:"-"`
	Raw         string   `json:"-"`
	Model       string   `json:"model"`
	TotalRows   int      `json:"total_rows"`
	Imported    int      `json:"imported"`
	Failed      int      `json:"failed"`
	CreatedIDs  []int64  `json:"created_ids"`
	ParseErrors []string `json:"parse_errors"`
	Errors      []string `json:"errors"`
	Code        string   `json:"code"`
	Error       string   `json:"error"`
}

func (r godoImportResponse) errorsReported() bool {
	return r.StatusCode >= 400 || r.Failed > 0 || len(r.ParseErrors) > 0 || len(r.Errors) > 0 || r.Error != ""
}

// odooLoadResult is res.partner.load's return value. ids is false when the
// reference rejected the batch; messages carries its structured per-row
// problems.
type odooLoadResult struct {
	IDs      interface{}              `json:"ids"`
	Messages []map[string]interface{} `json:"messages"`
}

func (r odooLoadResult) errorsReported() bool { return len(r.Messages) > 0 }

// importOutcome is the transport-independent result of one import: the sorted
// names of the case's records that exist afterwards, and whether an error was
// reported at all.
type importOutcome struct {
	Created        []string
	ErrorsReported bool
}

func (h *diffHarness) godoImportCSV(t *testing.T, model, csvData string) godoImportResponse {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "zq7-import.csv")
	if err != nil {
		t.Fatalf("build godo import multipart form: %v", err)
	}
	if _, err := io.WriteString(part, csvData); err != nil {
		t.Fatalf("write godo import CSV: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close godo import multipart form: %v", err)
	}
	request, err := http.NewRequestWithContext(h.ctx, http.MethodPost,
		strings.TrimRight(h.godo.BaseURL, "/")+"/api/v1/"+model+"/import", &body)
	if err != nil {
		t.Fatalf("create godo import request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+h.godo.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("godo import transport failure: %v", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		t.Fatalf("read godo import response: %v", err)
	}
	result := godoImportResponse{StatusCode: response.StatusCode, Raw: string(raw)}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("godo import returned non-JSON body (HTTP %d): %q: %v", response.StatusCode, result.Raw, err)
	}
	return result
}

func (h *diffHarness) odooLoadPartners(t *testing.T, rows [][]interface{}) odooLoadResult {
	t.Helper()
	value, class, err := h.odooExecuteKW(t, partnerModel, "load",
		[]interface{}{[]interface{}{"name", "country_id"}, rows}, nil)
	if err != nil {
		t.Fatalf("reference load transport failure: %v", err)
	}
	if class != nil {
		t.Fatalf("reference load returned RPC error %s: %s", class.Name, class.Message)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode reference load result: %v", err)
	}
	var result odooLoadResult
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatalf("decode reference load result: %v", err)
	}
	return result
}

// importOutcome queries the case's names on the requested side and packages the
// outcome with the caller-supplied errors-reported flag.
func (h *diffHarness) importOutcome(t *testing.T, side string, names []string, errorsReported bool) importOutcome {
	t.Helper()
	var created []string
	if side == "godo" {
		created = h.godoObservedNames(t, names)
	} else {
		created = h.odooObservedNames(t, names)
	}
	return importOutcome{Created: created, ErrorsReported: errorsReported}
}

func (h *diffHarness) godoObservedNames(t *testing.T, names []string) []string {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"name", "in", names}},
		"fields": []string{"name"},
		"limit":  1000,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read after import failed: %v", err)
	}
	return sortedRecordNames(envelope.Records)
}

// godoSingleRowField returns the value of field on the single godo res.partner
// whose name is exactly name. The boolean reports whether the field was present
// in the response; the value is nil when the field is empty.
func (h *diffHarness) godoSingleRowField(t *testing.T, name, field string) (interface{}, bool) {
	t.Helper()
	var envelope struct {
		Records []map[string]interface{} `json:"records"`
	}
	body := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"name", "=", name}},
		"fields": []string{"name", field},
		"limit":  2,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel+"/search_read", body, &envelope); err != nil {
		t.Fatalf("godo search_read for %q failed: %v", name, err)
	}
	if len(envelope.Records) != 1 {
		t.Fatalf("godo search_read for %q returned %d records, want exactly 1", name, len(envelope.Records))
	}
	value, present := envelope.Records[0][field]
	return value, present
}

func (h *diffHarness) odooObservedNames(t *testing.T, names []string) []string {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "in", names}}
	var records []map[string]interface{}
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read", []interface{}{domain},
		map[string]interface{}{"fields": []string{"name"}, "limit": 1000}, &records); err != nil {
		t.Fatalf("reference search_read after load failed: %v", err)
	}
	return sortedRecordNames(records)
}

func sortedRecordNames(records []map[string]interface{}) []string {
	names := []string{}
	for _, record := range records {
		if name, ok := record["name"].(string); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func sortedImportNames(names []string) []string {
	out := append([]string{}, names...)
	sort.Strings(out)
	return out
}

func buildImportCSV(rows [][]string) string {
	var b strings.Builder
	b.WriteString("name,country_id\n")
	for _, row := range rows {
		b.WriteString(strings.Join(row, ","))
		b.WriteByte('\n')
	}
	return b.String()
}

func assertImportEquivalence(t *testing.T, scenario string, godoOutcome, refOutcome importOutcome, godoResp godoImportResponse) {
	t.Helper()
	if !reflect.DeepEqual(godoOutcome, refOutcome) {
		t.Errorf("%s: godo outcome %+v differs from reference %+v and is not a recorded divergence",
			scenario, godoOutcome, refOutcome)
		return
	}
	t.Logf("equivalent: %s godo and reference agree -- created %v, errors reported %t (godo HTTP %d, imported %d)",
		scenario, godoOutcome.Created, godoOutcome.ErrorsReported, godoResp.StatusCode, godoResp.Imported)
}

func recordImportDivergence(t *testing.T, scenario string, godoObserved, refObserved, godoRecorded, refRecorded importOutcome, reason string) {
	t.Helper()
	if !reflect.DeepEqual(godoObserved, godoRecorded) || !reflect.DeepEqual(refObserved, refRecorded) {
		t.Errorf("%s: recorded divergence changed -- observed godo %+v reference %+v, recorded godo %+v reference %+v",
			scenario, godoObserved, refObserved, godoRecorded, refRecorded)
		return
	}
	t.Logf("E2E-IMPORT-001a RECORDED DIVERGENCE (%s): godo created %v (errors reported %t); reference created %v (errors reported %t) -- %s",
		scenario, godoObserved.Created, godoObserved.ErrorsReported, refObserved.Created, refObserved.ErrorsReported, reason)
}

// removeImportRecords deletes every record whose name carries this test's
// prefix on both sides. It is registered as a t.Cleanup before the harness's
// own cleanup runs, so both the main and the fallback contexts are still alive.
func (h *diffHarness) removeImportRecords(t *testing.T, prefix string) {
	t.Helper()
	var godoRecords struct {
		Records []map[string]interface{} `json:"records"`
	}
	godoBody := map[string]interface{}{
		"domain": []interface{}{[]interface{}{"name", "ilike", prefix}},
		"fields": []string{"id"},
		"limit":  1000,
	}
	if err := h.godo.ModelRequest(h.ctx, http.MethodPost, "/api/v1/"+partnerModel+"/search_read", godoBody, &godoRecords); err != nil {
		t.Logf("import cleanup: godo search %q failed: %v", prefix, err)
	}
	for _, record := range godoRecords.Records {
		h.godoDelete(nil, asInt64(record["id"]))
	}

	var odooRecords []map[string]interface{}
	odooDomain := []interface{}{[]interface{}{"name", "ilike", prefix}}
	if err := h.odoo.ExecuteKW(h.ctx, partnerModel, "search_read", []interface{}{odooDomain},
		map[string]interface{}{"fields": []string{"id"}, "limit": 1000}, &odooRecords); err != nil {
		t.Logf("import cleanup: reference search %q failed: %v", prefix, err)
	}
	for _, record := range odooRecords {
		h.odooDelete(nil, asInt64(record["id"]))
	}
}
