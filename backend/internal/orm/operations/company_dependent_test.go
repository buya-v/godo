package operations

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

func TestCompanyDependentKey(t *testing.T) {
	if got := companyDependentKey(0); got != "false" {
		t.Errorf("companyDependentKey(0) = %q, want \"false\"", got)
	}
	if got := companyDependentKey(-3); got != "false" {
		t.Errorf("companyDependentKey(-3) = %q, want \"false\"", got)
	}
	if got := companyDependentKey(7); got != "7" {
		t.Errorf("companyDependentKey(7) = %q, want \"7\"", got)
	}
}

func TestDecodeCompanyDependentObject(t *testing.T) {
	cases := []struct {
		name string
		raw  interface{}
		want map[string]interface{}
		ok   bool
	}{
		{"nil", nil, nil, false},
		{"map", map[string]interface{}{"1": "a"}, map[string]interface{}{"1": "a"}, true},
		{"bytes", []byte(`{"1":"a"}`), map[string]interface{}{"1": "a"}, true},
		{"string", `{"1":"a"}`, map[string]interface{}{"1": "a"}, true},
		{"garbage-bytes", []byte(`not-json`), nil, false},
		{"unsupported", 42, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := decodeCompanyDependentObject(tc.raw)
			if ok != tc.ok {
				t.Fatalf("ok = %v, want %v", ok, tc.ok)
			}
			if !tc.ok {
				return
			}
			if got["1"] != tc.want["1"] {
				t.Errorf("got[%q] = %v, want %v", "1", got["1"], tc.want["1"])
			}
		})
	}
}

func TestResolveCompanyDependent(t *testing.T) {
	raw := map[string]interface{}{
		"false": "neutral",
		"1":     "company-one",
		"2":     "company-two",
	}
	if got := resolveCompanyDependent(raw, 1); got != "company-one" {
		t.Errorf("resolve(company 1) = %v, want company-one", got)
	}
	if got := resolveCompanyDependent(raw, 2); got != "company-two" {
		t.Errorf("resolve(company 2) = %v, want company-two", got)
	}
	// Company with no explicit value falls back to the neutral key.
	if got := resolveCompanyDependent(raw, 9); got != "neutral" {
		t.Errorf("resolve(company 9) = %v, want neutral fallback", got)
	}
	if got := resolveCompanyDependent(nil, 1); got != nil {
		t.Errorf("resolve(nil) = %v, want nil", got)
	}
}

func TestEncodeCompanyDependentPatch(t *testing.T) {
	patch, err := encodeCompanyDependentPatch(1, "hello")
	if err != nil {
		t.Fatalf("encodeCompanyDependentPatch returned error: %v", err)
	}
	if patch["1"] != "hello" {
		t.Errorf("patch[%q] = %v, want hello", "1", patch["1"])
	}
	if _, ok := patch["false"]; ok {
		t.Errorf("patch should not contain a neutral key for company 1")
	}

	neutral, err := encodeCompanyDependentPatch(0, "base")
	if err != nil {
		t.Fatalf("encodeCompanyDependentPatch(0) returned error: %v", err)
	}
	if neutral["false"] != "base" {
		t.Errorf("neutral[%q] = %v, want base", "false", neutral["false"])
	}

	// A non-serializable value is rejected before hitting the database.
	if _, err := encodeCompanyDependentPatch(1, make(chan int)); err == nil {
		t.Errorf("expected error for non-serializable value, got nil")
	}
}

// TestCompanyDependentReadWriteRoundTrip exercises the create/write/read paths
// against a PostgreSQL JSONB column and verifies per-company isolation plus the
// neutral fallback.
func TestCompanyDependentReadWriteRoundTrip(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	table := "company_dep_test"
	_, err := pool.Exec(ctx, `DROP TABLE IF EXISTS company_dep_test`)
	if err != nil {
		t.Fatalf("failed to drop test table: %v", err)
	}
	_, err = pool.Exec(ctx, `
		CREATE TABLE company_dep_test (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			note JSONB,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW()
		)`)
	if err != nil {
		t.Fatalf("failed to create test table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS company_dep_test`)
	})

	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
		"note": registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil).SetOrganisationDependent(),
	}
	if err := reg.Register(registry.NewModel("test.company_dep", table, "Company Dependent Test", "", fields)); err != nil {
		t.Fatalf("failed to register test model: %v", err)
	}

	envFor := func(companyID int64) context.Context {
		return env.WithEnv(ctx, env.New(ctx, pool, 1).WithOrganisation(companyID))
	}

	// Create under company 1.
	ctx1 := envFor(1)
	id, err := Create(ctx1, pool, reg, nil, nil, "test.company_dep", table, map[string]interface{}{
		"name": "Record A",
		"note": "company-one-note",
	})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	// The column must hold a per-company map, not a bare scalar.
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT note FROM company_dep_test WHERE id = $1`, id).Scan(&raw); err != nil {
		t.Fatalf("failed to read raw JSONB: %v", err)
	}
	var stored map[string]interface{}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("stored value is not valid JSON: %v", err)
	}
	if stored["1"] != "company-one-note" {
		t.Errorf("stored[%q] = %v, want company-one-note", "1", stored["1"])
	}

	// Read under company 1 returns the company-1 value.
	res1, err := Read(ctx1, pool, reg, "test.company_dep", table, []int64{id}, []string{"name", "note"})
	if err != nil {
		t.Fatalf("Read(company 1) failed: %v", err)
	}
	if res1[0]["note"] != "company-one-note" {
		t.Errorf("Read(company 1).note = %v, want company-one-note", res1[0]["note"])
	}

	// Read under company 2 returns nil (no value, no neutral fallback).
	ctx2 := envFor(2)
	res2, err := Read(ctx2, pool, reg, "test.company_dep", table, []int64{id}, []string{"note"})
	if err != nil {
		t.Fatalf("Read(company 2) failed: %v", err)
	}
	if res2[0]["note"] != nil {
		t.Errorf("Read(company 2).note = %v, want nil", res2[0]["note"])
	}

	// Write under company 2 merges without clobbering company 1.
	if err := Write(ctx2, pool, reg, nil, nil, "test.company_dep", table, []int64{id}, map[string]interface{}{
		"note": "company-two-note",
	}); err != nil {
		t.Fatalf("Write(company 2) failed: %v", err)
	}

	res1, err = Read(ctx1, pool, reg, "test.company_dep", table, []int64{id}, []string{"note"})
	if err != nil {
		t.Fatalf("Read(company 1 after write) failed: %v", err)
	}
	if res1[0]["note"] != "company-one-note" {
		t.Errorf("Read(company 1 after company-2 write).note = %v, want company-one-note", res1[0]["note"])
	}

	res2, err = Read(ctx2, pool, reg, "test.company_dep", table, []int64{id}, []string{"note"})
	if err != nil {
		t.Fatalf("Read(company 2 after write) failed: %v", err)
	}
	if res2[0]["note"] != "company-two-note" {
		t.Errorf("Read(company 2 after write).note = %v, want company-two-note", res2[0]["note"])
	}

	// Write under the neutral company (0) and confirm other companies fall back.
	ctx0 := envFor(0)
	if err := Write(ctx0, pool, reg, nil, nil, "test.company_dep", table, []int64{id}, map[string]interface{}{
		"note": "neutral-note",
	}); err != nil {
		t.Fatalf("Write(neutral) failed: %v", err)
	}
	res3, err := Read(envFor(9), pool, reg, "test.company_dep", table, []int64{id}, []string{"note"})
	if err != nil {
		t.Fatalf("Read(company 9) failed: %v", err)
	}
	if res3[0]["note"] != "neutral-note" {
		t.Errorf("Read(company 9).note = %v, want neutral-note fallback", res3[0]["note"])
	}
}
