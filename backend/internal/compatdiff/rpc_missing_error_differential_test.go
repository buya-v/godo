package compatdiff

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestDifferentialRPCMissingErrorEnvelope pins RPC-001's MissingError envelope
// in full, where TestDifferentialRecordAPIMissingRecords pins only the class.
//
// The reference builds the MissingError text in fields.py when a stored field
// is read from a record the transaction cannot see. It is the fixed sentence
// plus repr(recordset) and env.uid:
//
//	Record does not exist or has been deleted.
//	(Record: res.partner(2147483000,), User: 2)
//
// A write or an unlink aimed at a missing id therefore answers HTTP 200 with
// error.code 200, error.message "Odoo Server Error", error.data.name
// odoo.exceptions.MissingError, error.data.message of that shape and an
// error.data.debug key. The missing id is the same constant on both sides and
// the surviving ids differ because the two databases hold unrelated sequences,
// so the message is compared with the User id masked and the tuple asserted
// against the shared missing id. Each side's User field must still be the
// calling user from its own environment, so the mask is not hiding a wrong
// value: the reference must report h.odoo.UID and godo the authenticated id it
// logged in with.
//
// Four scenarios: a write and an unlink, each for a single missing id and for
// a mixed [existing, missing] batch. The reference names only the missing id in
// the mixed case and leaves the surviving record untouched, so godo must too.
// Every record seeded here is ZQ7-prefixed and the harness removes it.
func TestDifferentialRPCMissingErrorEnvelope(t *testing.T) {
	h := setupRecordAPIHarness(t)

	// The calling id godo's environment attributes the error to: the id of the
	// user the JSON-RPC request authenticated as.
	login, err := h.godo.Login(h.ctx, "admin", "admin")
	if err != nil {
		t.Fatalf("godo admin login failed: %v", err)
	}

	// A survivor per side for the mixed batches; neither may be deleted or
	// modified by a call that names a missing id alongside it.
	mixedValues := map[string]interface{}{"name": "ZQ7RPC001-Mixed", "is_company": true}
	godoExisting := h.godoCreate(t, mixedValues)
	odooExisting := h.odooCreate(t, mixedValues)
	h.godoIDs = append(h.godoIDs, godoExisting)
	h.odooIDs = append(h.odooIDs, odooExisting)

	scenarios := []struct {
		name   string
		method string
		mixed  bool
	}{
		{name: "write on one missing id", method: "write"},
		{name: "write on a mixed existing+missing batch", method: "write", mixed: true},
		{name: "unlink on one missing id", method: "unlink"},
		{name: "unlink on a mixed existing+missing batch", method: "unlink", mixed: true},
	}

	for _, sc := range scenarios {
		sc := sc
		t.Run(sc.name, func(t *testing.T) {
			godoIDs := []interface{}{missingRecordID}
			odooIDs := []interface{}{missingRecordID}
			if sc.mixed {
				godoIDs = []interface{}{godoExisting, missingRecordID}
				odooIDs = []interface{}{odooExisting, missingRecordID}
			}

			var godoClass, odooClass *rpcErrorClass
			var err error
			switch sc.method {
			case "write":
				values := map[string]interface{}{"name": "ZQ7RPC001-Ghost"}
				_, godoClass, err = h.godoExecuteKW(t, partnerModel, "write",
					[]interface{}{godoIDs, values}, nil)
				if err != nil {
					t.Fatalf("godo write transport error: %v", err)
				}
				_, odooClass, err = h.odooExecuteKW(t, partnerModel, "write",
					[]interface{}{odooIDs, values}, nil)
				if err != nil {
					t.Fatalf("reference write transport error: %v", err)
				}
			case "unlink":
				_, godoClass, err = h.godoExecuteKW(t, partnerModel, "unlink",
					[]interface{}{godoIDs}, nil)
				if err != nil {
					t.Fatalf("godo unlink transport error: %v", err)
				}
				_, odooClass, err = h.odooExecuteKW(t, partnerModel, "unlink",
					[]interface{}{odooIDs}, nil)
				if err != nil {
					t.Fatalf("reference unlink transport error: %v", err)
				}
			}

			if godoClass == nil || odooClass == nil {
				t.Fatalf("expected both sides to raise, got godo=%+v reference=%+v", godoClass, odooClass)
			}
			if odooClass.Name != missingErrorClass {
				t.Fatalf("the pinned reference raised %q, not %s", odooClass.Name, missingErrorClass)
			}
			if godoClass.Name != missingErrorClass {
				t.Errorf("error.data.name: godo=%q reference=%q", godoClass.Name, missingErrorClass)
			}
			if godoClass.Code != 200 || odooClass.Code != 200 {
				t.Errorf("error.code: godo=%d reference=%d, want the domain envelope code 200",
					godoClass.Code, odooClass.Code)
			}

			// data.debug: the reference always carries the formatted traceback;
			// godo must expose the key so a client reading it does not panic.
			if !odooClass.HasDebug {
				t.Fatalf("the pinned reference no longer sets error.data.debug")
			}
			if !godoClass.HasDebug {
				t.Errorf("godo error.data has no debug key")
			}
			if godoClass.HasDebug && strings.TrimSpace(godoClass.Debug) == "" {
				t.Errorf("godo error.data.debug is empty")
			}

			// The recordset repr must name exactly the shared missing id as a
			// one-element Python tuple, trailing comma included, on both sides.
			tuple := "res.partner(" + strconv.FormatInt(missingRecordID, 10) + ",)"
			for side, class := range map[string]*rpcErrorClass{"godo": godoClass, "reference": odooClass} {
				if !strings.Contains(class.Message, tuple) {
					t.Errorf("%s message does not contain the missing-record tuple %q: %q", side, tuple, class.Message)
				}
			}
			if sc.mixed {
				if named := idsNamedIn(godoClass.Message); named[godoExisting] {
					t.Errorf("godo names the surviving id %d as missing: %q", godoExisting, godoClass.Message)
				}
				if named := idsNamedIn(odooClass.Message); named[odooExisting] {
					t.Errorf("reference names the surviving id %d as missing: %q", odooExisting, odooClass.Message)
				}
			}

			// The User field is each side's own calling user, so it cannot be
			// equal across two databases. Mask it for the message comparison,
			// but assert each side reports the id its environment carries.
			if got := missingUserID(t, godoClass.Message); got != login.UserID {
				t.Errorf("godo User id = %d, want the authenticated id %d", got, login.UserID)
			}
			if got := missingUserID(t, odooClass.Message); got != h.odoo.UID {
				t.Errorf("reference User id = %d, want %d", got, h.odoo.UID)
			}
			if maskedGodo, maskedRef := maskMissingUser(godoClass.Message), maskMissingUser(odooClass.Message); maskedGodo != maskedRef {
				t.Errorf("error.data.message mismatch: godo=%q reference=%q", godoClass.Message, odooClass.Message)
			}

			if sc.mixed {
				// A call that fails on the missing id must leave the surviving
				// record alone on both sides.
				if survivors := h.godoSearchIDs(t, []interface{}{[]interface{}{"id", "=", godoExisting}}); len(survivors) != 1 {
					t.Errorf("godo mixed %s lost the surviving record: %v", sc.method, survivors)
				}
				if survivors := h.odooSearchIDs(t, []interface{}{[]interface{}{"id", "=", odooExisting}}); len(survivors) != 1 {
					t.Errorf("reference mixed %s lost the surviving record: %v", sc.method, survivors)
				}
			}
			t.Logf("equivalent: %s -> %q", sc.name, godoClass.Message)
		})
	}

	// A rejected write must not fabricate the record on either side.
	domain := []interface{}{[]interface{}{"name", "=", "ZQ7RPC001-Ghost"}}
	if found := h.godoSearchIDs(t, domain); len(found) != 0 {
		t.Errorf("godo write to a missing id created a record: %v", found)
	}
	if found := h.odooSearchIDs(t, domain); len(found) != 0 {
		t.Errorf("reference write to a missing id created a record: %v", found)
	}
}

// missingUserField captures the User id the reference embeds in a MissingError
// message.
var missingUserField = regexp.MustCompile(`User: ([0-9]+)`)

func missingUserID(t *testing.T, message string) int64 {
	t.Helper()
	match := missingUserField.FindStringSubmatch(message)
	if match == nil {
		t.Fatalf("message has no User field: %q", message)
	}
	id, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		t.Fatalf("message User field is not an integer: %q", message)
	}
	return id
}

// maskMissingUser replaces the User id with a placeholder so the rest of the
// message can be compared exactly across two databases.
func maskMissingUser(message string) string {
	return missingUserField.ReplaceAllString(message, "User: <uid>")
}
