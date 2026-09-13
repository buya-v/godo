package modules

import (
	"context"
	"encoding/xml"
	"os"
	"path/filepath"
	"testing"
)

// TestWindowActionContextData pins the ACT-001 module data: the main-menu
// window actions seed the subset of the pinned Odoo 18 reference context that
// godo can honour. It exercises the same XML parsing and field-value conversion
// the data loader uses, so a wrong type or an XML edit that drops the field is
// caught without needing a live Odoo reference.
//
// The full reference contexts and the planned exclusions are documented next to
// each action and in the divergence notes of
// internal/compatdiff/action_window_differential_test.go.
func TestWindowActionContextData(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		recordID string
		module   string
		context  string
	}{
		{
			name:     "contacts action seeds default_is_company",
			path:     "base/data/actions.xml",
			recordID: "action_partners",
			module:   "base",
			context:  "{'default_is_company': True}",
		},
		{
			name:     "crm pipeline action seeds default_type",
			path:     "crm/data/views.xml",
			recordID: "crm_lead_action_pipeline",
			module:   "crm",
			context:  "{'default_type': 'opportunity'}",
		},
	}

	dl := &DataLoader{}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			record, ok := findXMLRecord(t, filepath.Join("..", "..", "modules", tc.path), tc.recordID)
			if !ok {
				t.Fatalf("record %s not found in modules/%s", tc.recordID, tc.path)
			}
			if record.Model != "ir.actions.act_window" {
				t.Fatalf("record %s model = %s, want ir.actions.act_window", tc.recordID, record.Model)
			}

			fields, err := dl.buildRecordFields(context.Background(), record, tc.module)
			if err != nil {
				t.Fatalf("buildRecordFields(%s): %v", tc.recordID, err)
			}
			got, ok := fields["context"].(string)
			if !ok {
				t.Fatalf("record %s context = %#v, want a string", tc.recordID, fields["context"])
			}
			if got != tc.context {
				t.Errorf("record %s context = %q, want %q", tc.recordID, got, tc.context)
			}
		})
	}
}

// findXMLRecord reads one module data file and returns the record with the
// given id, searching both top-level records and <data> blocks like the loader.
func findXMLRecord(t *testing.T, path, id string) (XMLRecord, bool) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var data XMLData
	if err := xml.Unmarshal(content, &data); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	records := append([]XMLRecord{}, data.Records...)
	for _, block := range data.DataBlocks {
		records = append(records, block.Records...)
	}
	for _, record := range records {
		if record.ID == id {
			return record, true
		}
	}
	return XMLRecord{}, false
}
