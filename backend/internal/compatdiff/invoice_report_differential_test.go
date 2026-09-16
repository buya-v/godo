package compatdiff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestDifferentialInvoiceReport pins TECH-004d2 against the pinned Odoo 18 apps
// reference (godo_ref_apps). The reference's PDF route cannot be compared as
// text -- wkhtmltopdf draws Identity-H CID strings and the repo has no
// extractor -- but the same report is served as markup on
// /report/html/account.report_invoice/<id>. This test creates an equivalent
// posted ZQ7 customer invoice on both sides, renders it through godo's
// account.report_invoice report action and through the reference's HTML route,
// strips the tags and compares the reader-facing values only: the invoice
// number, the customer name, the invoice date, each line's description,
// quantity, unit price, discount and amount, and the untaxed amount and total.
//
// Layout, column headings, wording and fonts are deliberately not asserted.
// The reference's line tax_ids are cleared so both sides price tax-free lines,
// exactly as account_move_line_subtotal_differential_test.go does.
//
// The two sides number their invoices from independent sequences, so the
// invoice number is compared against each move's own stored name rather than
// across systems; a report that dropped the number (or printed "/" for a
// posted invoice) fails. The date accepts the reference's MM/DD/YYYY and
// godo's ISO rendering because both are the same reader-facing value.
func TestDifferentialInvoiceReport(t *testing.T) {
	h := setupAppsRecordAPIHarness(t)

	if !h.godoHasModel(t, "account.move") || !h.godoHasModel(t, "account.move.line") {
		t.Skip("godo does not expose account.move/account.move.line; skipping invoice report differential")
	}

	reportID := h.godoInvoiceReportActionID(t)
	if reportID == 0 {
		t.Skip("godo has no account.report_invoice report action; skipping invoice report differential")
	}
	// The reference action has to be in the apps database, the one this
	// harness is pointed at; the base reference database has no account module.
	refReports := asRecordList(t, "reference ir.actions.report search_read",
		h.callModelRPC(t, "reference", "ir.actions.report", "search_read",
			[]interface{}{
				[]interface{}{[]interface{}{"report_name", "=", "account.report_invoice"}},
				[]interface{}{"id"},
			}))
	if len(refReports) == 0 {
		t.Skipf("reference database %s has no account.report_invoice report action; set ODOO_REFERENCE_APPS_DB", h.odoo.DB)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	customer := fmt.Sprintf("%s-InvRep-Customer-%s", seedPrefix, suffix)
	invoiceDate := time.Now().Format("2006-01-02")

	var (
		gPartner, oPartner int64
		gMove, oMove       int64
		gSeededJournal     int64
		gSeededAccount     int64
	)

	// Best-effort removal of any ZQ7InvRep leftovers from an interrupted run
	// before the new fixture is created; the live records are removed by the
	// same cleanup.
	h.cleanupInvoiceReportFixture(t)

	t.Cleanup(func() {
		if gMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "godo", gMove)
		}
		if oMove != 0 {
			h.resetAndDeleteSubtotalMove(t, "reference", oMove)
		}
		if gPartner != 0 {
			h.deleteModelRPC(t, "godo", "res.partner", gPartner)
		}
		if oPartner != 0 {
			h.deleteModelRPC(t, "reference", "res.partner", oPartner)
		}
		for _, record := range []struct {
			model string
			id    int64
		}{
			{"account.journal", gSeededJournal},
			{"account.account", gSeededAccount},
		} {
			if record.id != 0 {
				h.deleteModelRPC(t, "godo", record.model, record.id)
			}
		}
	})

	// godo's dev database may carry no chart: seed an income account and a sale
	// journal pointing at it, exactly as the subtotal differential does. The
	// reference chart is fixed and never modified.
	account := h.godoIncomeAccountOrCreate(t, suffix, &gSeededAccount)
	journal := h.godoSaleJournalOrCreate(t, suffix, account, &gSeededJournal)
	oJournal, oAccount := h.odooSaleJournalAndIncomeAccount(t)

	gPartner = h.createModelRPC(t, "godo", "res.partner", map[string]interface{}{"name": customer})
	oPartner = h.createModelRPC(t, "reference", "res.partner", map[string]interface{}{"name": customer})

	moveValues := func(side string, partner, journal, account int64) map[string]interface{} {
		line := func(name string, quantity, priceUnit, discount float64) map[string]interface{} {
			values := map[string]interface{}{
				"name":       name,
				"quantity":   quantity,
				"price_unit": priceUnit,
				"discount":   discount,
				"account_id": account,
			}
			if side == "reference" {
				// The reference product-less lines still declare tax_ids;
				// clear them so both sides render tax-free lines.
				values["tax_ids"] = []interface{}{[]interface{}{6, 0, []interface{}{}}}
			}
			return values
		}
		return map[string]interface{}{
			"name":         "/",
			"move_type":    "out_invoice",
			"partner_id":   partner,
			"journal_id":   journal,
			"invoice_date": invoiceDate,
			"date":         invoiceDate,
			"line_ids": []interface{}{
				[]interface{}{0, 0, line("ZQ7 line 1", 3, 10.5, 0)},
				[]interface{}{0, 0, line("ZQ7 line 2", 2, 7, 15)},
			},
		}
	}

	gMove = h.createModelRPC(t, "godo", "account.move", moveValues("godo", gPartner, journal, account))
	oMove = h.createModelRPC(t, "reference", "account.move", moveValues("reference", oPartner, oJournal, oAccount))

	// Post both so the report shows a numbered, posted invoice rather than a
	// draft named "/".
	if _, class, err := h.godoExecuteKW(t, "account.move", "action_post", []interface{}{[]interface{}{gMove}}, nil); err != nil || class != nil {
		t.Fatalf("godo action_post move %d failed: class=%v err=%v", gMove, class, err)
	}
	if _, class, err := h.odooExecuteKW(t, "account.move", "action_post", []interface{}{[]interface{}{oMove}}, nil); err != nil || class != nil {
		t.Fatalf("reference action_post move %d failed: class=%v err=%v", oMove, class, err)
	}

	gName := h.invoiceReportMoveName(t, "godo", gMove)
	oName := h.invoiceReportMoveName(t, "reference", oMove)
	if gName == "" || gName == "/" {
		t.Fatalf("godo posted invoice %d has name %q, want a journal sequence number", gMove, gName)
	}
	if oName == "" || oName == "/" {
		t.Fatalf("reference posted invoice %d has name %q, want a journal sequence number", oMove, oName)
	}

	gText := invoiceReportVisibleText(h.godoInvoiceReportHTML(t, reportID, gMove))
	oText := invoiceReportVisibleText(h.odooInvoiceReportHTML(t, oMove))

	// 3 x 10.5 = 31.5 and 2 x 7 x 0.85 = 11.9, so the invoice reads 43.4
	// untaxed and 43.4 total with the line taxes cleared.
	lines := []invoiceReportLine{
		{description: "ZQ7 line 1", quantity: 3, unitPrice: 10.5, discount: 0, amount: 31.5},
		{description: "ZQ7 line 2", quantity: 2, unitPrice: 7, discount: 15, amount: 11.9},
	}
	compareInvoiceReportSide(t, "godo", gText, gName, customer, invoiceDate, lines, 43.4, 43.4)
	compareInvoiceReportSide(t, "reference", oText, oName, customer, invoiceDate, lines, 43.4, 43.4)
}

// invoiceReportLine is one rendered product line's reader-facing values.
type invoiceReportLine struct {
	description string
	quantity    float64
	unitPrice   float64
	discount    float64
	amount      float64
}

// godoInvoiceReportActionID resolves the account.report_invoice action godo
// ships and returns its id, or 0 when the action is absent.
func (h *diffHarness) godoInvoiceReportActionID(t *testing.T) int64 {
	t.Helper()
	domain := []interface{}{[]interface{}{"report_name", "=", "account.report_invoice"}}
	records := h.godoSearchRecords(t, "ir.actions.report", domain, []interface{}{"id", "report_type"}, 1, "id asc")
	if len(records) == 0 {
		return 0
	}
	if kind, _ := records[0]["report_type"].(string); kind != "html" {
		t.Fatalf("godo account.report_invoice action %v has report_type %q, want html", records[0]["id"], kind)
	}
	return asInt64(records[0]["id"])
}

// invoiceReportMoveName reads the move's printed number.
func (h *diffHarness) invoiceReportMoveName(t *testing.T, side string, move int64) string {
	t.Helper()
	name, _ := h.readModelRPC(t, side, "account.move", move, []interface{}{"name"})["name"].(string)
	return name
}

// godoInvoiceReportHTML renders the report action for the move through godo's
// REST report route and returns the raw HTML.
func (h *diffHarness) godoInvoiceReportHTML(t *testing.T, reportID, move int64) string {
	t.Helper()
	body, err := json.Marshal(map[string]interface{}{"ids": []interface{}{move}})
	if err != nil {
		t.Fatalf("marshal godo report request: %v", err)
	}
	url := fmt.Sprintf("%s/api/v1/report/%d/generate", strings.TrimRight(h.godo.BaseURL, "/"), reportID)
	request, err := http.NewRequestWithContext(h.ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("build godo report request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+h.godo.Token)

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("godo report generate failed: %v", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		t.Fatalf("read godo report response: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("godo report generate returned HTTP %d: %s", response.StatusCode, truncateReportBody(raw))
	}
	return string(raw)
}

// odooInvoiceReportHTML logs into the reference's apps database with the
// session route and fetches the report's HTML rendering for the move.
func (h *diffHarness) odooInvoiceReportHTML(t *testing.T, move int64) string {
	t.Helper()
	base := strings.TrimRight(h.odoo.BaseURL, "/")
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create reference cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}

	credentials := map[string]interface{}{
		"jsonrpc": "2.0", "method": "call", "id": 1,
		"params": map[string]interface{}{
			"db": h.odoo.DB, "login": "admin", "password": h.odoo.APIKey,
		},
	}
	authBody, err := json.Marshal(credentials)
	if err != nil {
		t.Fatalf("marshal reference session authenticate: %v", err)
	}
	authRequest, err := http.NewRequestWithContext(h.ctx, http.MethodPost, base+"/web/session/authenticate", bytes.NewReader(authBody))
	if err != nil {
		t.Fatalf("build reference session authenticate request: %v", err)
	}
	authRequest.Header.Set("Content-Type", "application/json")
	authResponse, err := client.Do(authRequest)
	if err != nil {
		t.Fatalf("reference session authenticate for %s failed: %v", h.odoo.DB, err)
	}
	authRaw, _ := io.ReadAll(io.LimitReader(authResponse.Body, 1<<20))
	authResponse.Body.Close()
	var envelope struct {
		Result struct {
			UID int64 `json:"uid"`
		} `json:"result"`
	}
	if err := json.Unmarshal(authRaw, &envelope); err != nil || envelope.Result.UID == 0 {
		t.Fatalf("reference session authenticate for %s returned no uid: %s", h.odoo.DB, truncateReportBody(authRaw))
	}

	reportRequest, err := http.NewRequestWithContext(h.ctx, http.MethodGet,
		fmt.Sprintf("%s/report/html/account.report_invoice/%d", base, move), nil)
	if err != nil {
		t.Fatalf("build reference report request: %v", err)
	}
	reportResponse, err := client.Do(reportRequest)
	if err != nil {
		t.Fatalf("reference HTML report for move %d failed: %v", move, err)
	}
	defer reportResponse.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(reportResponse.Body, 4<<20))
	if err != nil {
		t.Fatalf("read reference report response: %v", err)
	}
	if reportResponse.StatusCode != http.StatusOK {
		t.Fatalf("reference HTML report for move %d returned HTTP %d: %s", move, reportResponse.StatusCode, truncateReportBody(raw))
	}
	return string(raw)
}

// cleanupInvoiceReportFixture removes ZQ7InvRep partners and the moves that
// reference them on both sides, so an interrupted earlier run cannot collide
// with this fixture. It is best effort.
func (h *diffHarness) cleanupInvoiceReportFixture(t *testing.T) {
	t.Helper()
	domain := []interface{}{[]interface{}{"name", "ilike", seedPrefix + "-InvRep-"}}
	for _, side := range []string{"godo", "reference"} {
		partners := asRecordList(t, side+" res.partner search_read",
			h.callModelRPC(t, side, "res.partner", "search_read",
				[]interface{}{domain, []interface{}{"id"}}))
		for _, partner := range partners {
			partnerID := asInt64(partner["id"])
			moves := asRecordList(t, side+" account.move search_read",
				h.callModelRPC(t, side, "account.move", "search_read",
					[]interface{}{
						[]interface{}{[]interface{}{"partner_id", "=", partnerID}},
						[]interface{}{"id"},
					}))
			for _, move := range moves {
				h.resetAndDeleteSubtotalMove(t, side, asInt64(move["id"]))
			}
			h.deleteModelRPC(t, side, "res.partner", partnerID)
		}
	}
}

var (
	// reportScriptRE, reportStyleRE and reportTagRE strip the report markup
	// down to its reader-facing text without pulling in an HTML parser
	// dependency.
	reportScriptRE = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script\s*>`)
	reportStyleRE  = regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style\s*>`)
	reportTagRE    = regexp.MustCompile(`(?s)<[^>]*>`)
	reportSpaceRE  = regexp.MustCompile(`\s+`)
	reportNumberRE = regexp.MustCompile(`-?[0-9][0-9,]*(?:\.[0-9]+)?`)
)

// invoiceReportVisibleText removes scripts, styles and every tag, unescapes
// entities and collapses whitespace, leaving the values a reader sees.
func invoiceReportVisibleText(markup string) string {
	markup = reportScriptRE.ReplaceAllString(markup, " ")
	markup = reportStyleRE.ReplaceAllString(markup, " ")
	markup = reportTagRE.ReplaceAllString(markup, " ")
	markup = html.UnescapeString(markup)
	return strings.TrimSpace(reportSpaceRE.ReplaceAllString(markup, " "))
}

// invoiceReportNumbers extracts the standalone numeric tokens from a text
// segment. A token glued to a letter (the 7 in "ZQ7") is not a rendered value
// and is skipped.
func invoiceReportNumbers(text string) []float64 {
	var values []float64
	for _, loc := range reportNumberRE.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		if start > 0 && isReportLetter(text[start-1]) {
			continue
		}
		if end < len(text) && isReportLetter(text[end]) {
			continue
		}
		number, err := strconv.ParseFloat(strings.ReplaceAll(text[start:end], ",", ""), 64)
		if err != nil {
			continue
		}
		values = append(values, number)
	}
	return values
}

func isReportLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// invoiceReportHasNumber reports whether the values include want, tolerating
// the reference's two-decimal formatting against godo's trimmed floats.
func invoiceReportHasNumber(values []float64, want float64) bool {
	for _, value := range values {
		if math.Abs(value-want) < 1e-6 {
			return true
		}
	}
	return false
}

// compareInvoiceReportSide asserts one side's rendered text carries the values
// the invoice holds. It never compares the two sides' layout or wording.
func compareInvoiceReportSide(t *testing.T, side, text, invoiceNumber, customer, invoiceDate string, lines []invoiceReportLine, untaxed, total float64) {
	t.Helper()

	if !strings.Contains(text, customer) {
		t.Errorf("%s: rendered invoice report does not show customer name %q\n--- visible text ---\n%s", side, customer, text)
	}
	if !strings.Contains(text, invoiceNumber) {
		t.Errorf("%s: rendered invoice report does not show invoice number %q\n--- visible text ---\n%s", side, invoiceNumber, text)
	}
	if !invoiceReportDateShown(text, invoiceDate) {
		t.Errorf("%s: rendered invoice report does not show invoice date %q (accepting ISO or the reference's MM/DD/YYYY)\n--- visible text ---\n%s", side, invoiceDate, text)
	}

	for index, line := range lines {
		start := strings.Index(text, line.description)
		if start < 0 {
			t.Errorf("%s: rendered invoice report does not show line %d description %q\n--- visible text ---\n%s", side, index+1, line.description, text)
			continue
		}
		// The values follow the description and stop at the next line's
		// description, or at the totals block for the last line, so each
		// number is associated with its own line.
		segmentStart := start + len(line.description)
		segmentEnd := len(text)
		if index+1 < len(lines) {
			if next := strings.Index(text[segmentStart:], lines[index+1].description); next >= 0 {
				segmentEnd = segmentStart + next
			}
		} else if totals := strings.Index(strings.ToLower(text[segmentStart:]), "untaxed"); totals >= 0 {
			segmentEnd = segmentStart + totals
		}
		if segmentEnd <= segmentStart {
			segmentEnd = len(text)
		}
		segment := text[segmentStart:segmentEnd]
		got := invoiceReportNumbers(segment)
		for _, want := range []float64{line.quantity, line.unitPrice, line.discount, line.amount} {
			if !invoiceReportHasNumber(got, want) {
				t.Errorf("%s: line %d %q rendered values %v do not include %v (segment %q)", side, index+1, line.description, got, want, segment)
			}
		}
	}

	totalsText := text
	if index := strings.Index(strings.ToLower(text), "untaxed"); index >= 0 {
		totalsText = text[index:]
	}
	got := invoiceReportNumbers(totalsText)
	for _, want := range []float64{untaxed, total} {
		if !invoiceReportHasNumber(got, want) {
			t.Errorf("%s: totals region %q does not include %v", side, totalsText, want)
		}
	}
}

// invoiceReportDateShown reports whether text shows iso as an ISO date or as
// the reference's en_US MM/DD/YYYY date.
func invoiceReportDateShown(text, iso string) bool {
	parsed, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return strings.Contains(text, iso)
	}
	return strings.Contains(text, iso) || strings.Contains(text, parsed.Format("01/02/2006"))
}

func truncateReportBody(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if len(text) > 300 {
		return text[:300] + "..."
	}
	return text
}
