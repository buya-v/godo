package compatlink

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIsValidID(t *testing.T) {
	valid := []string{
		"ORM-008",
		"SEC-001",
		"E2E-PERM-001",
		"APP-CRM-001",
		"TEST-001",
	}
	for _, id := range valid {
		if !IsValidID(id) {
			t.Errorf("expected %q to be a valid capability ID", id)
		}
	}

	invalid := []string{
		"",
		"orm-008", // lowercase prefix is not canonical
		"ORM",     // missing a dash segment
		"-008",    // missing prefix
		"ORM-",    // empty trailing segment
		"8-ORM",   // leading digit
		"ORM 008", // whitespace inside token
	}
	for _, id := range invalid {
		if IsValidID(id) {
			t.Errorf("expected %q to be rejected as a capability ID", id)
		}
	}
}

func TestExtractIDs(t *testing.T) {
	ledger := `# Ledger

| ID | Capability | Evidence | Status | Acceptance |
| --- | --- | --- | --- | --- |
| ORM-008 | Model inheritance | x | Implementing | y |
| SEC-001 | Model ACLs | x | Locally verified | y |

## Update rules
- not a table row
`
	path := filepath.Join(t.TempDir(), "MATRIX.md")
	if err := os.WriteFile(path, []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}

	ids, err := ExtractIDs(path)
	if err != nil {
		t.Fatalf("ExtractIDs: %v", err)
	}

	want := map[string]bool{"ORM-008": true, "SEC-001": true}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("ExtractIDs mismatch\n got: %#v\nwant: %#v", ids, want)
	}
}

func TestExtractIDs_MissingFile(t *testing.T) {
	if _, err := ExtractIDs(filepath.Join(t.TempDir(), "nope.md")); err == nil {
		t.Fatal("expected error for missing ledger file")
	}
}

func TestParseReferences(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "single field",
			body: "Capability ID: ORM-008\n\nDescription here.",
			want: []string{"ORM-008"},
		},
		{
			name: "multiple comma separated",
			body: "Capability IDs: ORM-008, SEC-001",
			want: []string{"ORM-008", "SEC-001"},
		},
		{
			name: "bracketed tag",
			body: "This [APP-CRM-001] adds lead conversion.",
			want: []string{"APP-CRM-001"},
		},
		{
			name: "lowercase normalized",
			body: "capability id: orm-008",
			want: []string{"ORM-008"},
		},
		{
			name: "dedupes field and tag",
			body: "Capability ID: ORM-008\n\nSee [ORM-008].",
			want: []string{"ORM-008"},
		},
		{
			name: "no reference",
			body: "This body has no capability declaration.",
			want: nil,
		},
		{
			name: "ignores prose acronyms without field",
			body: "JSON-RPC endpoints are unaffected.",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseReferences(tt.body)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseReferences mismatch\n got: %#v\nwant: %#v", got, tt.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	valid := map[string]bool{"ORM-008": true, "SEC-001": true}

	t.Run("valid", func(t *testing.T) {
		refs, invalid, missing := Check("Capability ID: ORM-008", valid)
		if missing {
			t.Fatal("expected a reference to be found")
		}
		if len(invalid) != 0 {
			t.Fatalf("unexpected invalid refs: %v", invalid)
		}
		if !reflect.DeepEqual(refs, []string{"ORM-008"}) {
			t.Fatalf("unexpected refs: %v", refs)
		}
	})

	t.Run("missing", func(t *testing.T) {
		_, _, missing := Check("no declaration here", valid)
		if !missing {
			t.Fatal("expected missing reference")
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		refs, invalid, missing := Check("Capability ID: DOES-NOT-EXIST", valid)
		if missing {
			t.Fatal("expected a reference to be found")
		}
		if !reflect.DeepEqual(refs, []string{"DOES-NOT-EXIST"}) {
			t.Fatalf("unexpected refs: %v", refs)
		}
		if !reflect.DeepEqual(invalid, []string{"DOES-NOT-EXIST"}) {
			t.Fatalf("unexpected invalid refs: %v", invalid)
		}
	})
}
