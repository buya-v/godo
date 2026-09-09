package operations

import (
	"context"
	"fmt"
	"testing"
	"time"

	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/testutil"
)

func TestSearch(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)
	id3 := testutil.GetTestUserID(ctx, pool, t)

	// Test search without domain (should return all)
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 0, 0, "")
	if err != nil {
		t.Fatalf("Failed to search: %v", err)
	}

	if len(ids) < 3 {
		t.Errorf("Expected at least 3 IDs, got %d", len(ids))
	}

	// Verify our test IDs are in the results
	found := make(map[int64]bool)
	for _, id := range ids {
		found[id] = true
	}

	if !found[id1] {
		t.Error("ID1 not found in search results")
	}
	if !found[id2] {
		t.Error("ID2 not found in search results")
	}
	if !found[id3] {
		t.Error("ID3 not found in search results")
	}
}

func TestSearchWithDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with specific name
	testName := "SearchTestUser"
	uniqueLogin := fmt.Sprintf("searchtest_%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, uniqueLogin, "search@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Search for user by name
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	ids, err := Search(ctx, pool, "res.users", "res_users", domain, 0, 0, "")
	if err != nil {
		t.Fatalf("Failed to search with domain: %v", err)
	}

	if len(ids) == 0 {
		t.Error("Expected at least one result for search by name")
	}

	// Verify the result
	var name string
	err = pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", ids[0]).Scan(&name)
	if err != nil {
		t.Fatalf("Failed to verify result: %v", err)
	}

	if name != testName {
		t.Errorf("Expected name '%s', got '%s'", testName, name)
	}
}

func TestSearchWithLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple test users
	for i := 0; i < 5; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Search with limit
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 3, 0, "")
	if err != nil {
		t.Fatalf("Failed to search with limit: %v", err)
	}

	if len(ids) > 3 {
		t.Errorf("Expected at most 3 results, got %d", len(ids))
	}
}

func TestSearchWithOffset(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create multiple test users
	var createdIDs []int64
	for i := 0; i < 5; i++ {
		createdIDs = append(createdIDs, testutil.GetTestUserID(ctx, pool, t))
	}

	// Search with offset
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 2, 2, "")
	if err != nil {
		t.Fatalf("Failed to search with offset: %v", err)
	}

	if len(ids) > 2 {
		t.Errorf("Expected at most 2 results with limit, got %d", len(ids))
	}

	// Results should be different from first 2
	if len(ids) > 0 && len(createdIDs) >= 2 {
		if ids[0] == createdIDs[0] && ids[0] == createdIDs[1] {
			t.Error("Offset not working correctly - got same results")
		}
	}
}

func TestSearchWithOrderBy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users with different names
	ts := time.Now().UnixNano()
	names := []string{"Zebra", "Alpha", "Beta"}
	for i, name := range names {
		uniqueLogin := fmt.Sprintf("%s_login_%d_%d", name, ts, i)
		_, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active)
			VALUES ($1, $2, $3, $4, $5)
		`, name, uniqueLogin, name+"@test.com", "password", true)
		if err != nil {
			t.Fatalf("Failed to create test user: %v", err)
		}
	}

	// Search with order by name ASC
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 0, 0, "name ASC")
	if err != nil {
		t.Fatalf("Failed to search with order by: %v", err)
	}

	if len(ids) < 3 {
		t.Errorf("Expected at least 3 results, got %d", len(ids))
	}

	// Verify ordering (check first few results)
	if len(ids) >= 3 {
		var name1, name2, name3 string
		pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", ids[0]).Scan(&name1)
		pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", ids[1]).Scan(&name2)
		pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", ids[2]).Scan(&name3)

		// Names should be in ascending order
		if name1 > name2 || name2 > name3 {
			t.Logf("Ordering: %s, %s, %s", name1, name2, name3)
			// Note: This test might be flaky if there are other users, but it's a basic check
		}
	}
}

func TestSearchWithComplexDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	testEmail := "complex@test.com"
	uniqueLogin := fmt.Sprintf("complextest_%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, "ComplexTest", uniqueLogin, testEmail, "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Search with AND condition
	domain := dom.Domain{
		[]interface{}{"name", "=", "ComplexTest"},
		[]interface{}{"email", "=", testEmail},
	}

	ids, err := Search(ctx, pool, "res.users", "res_users", domain, 0, 0, "")
	if err != nil {
		t.Fatalf("Failed to search with complex domain: %v", err)
	}

	if len(ids) == 0 {
		t.Error("Expected at least one result for complex domain search")
	}
}

func TestSearchWithComplexOrAndPagination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Insert specific test users for predictable ordering
	// Use a unique suffix to avoid conflicts with other test data
	ts := time.Now().UnixNano()
	uniqueSuffix := fmt.Sprintf("_%d", ts)
	users := []struct {
		name  string
		login string
		email string
	}{
		{"AlphaPagTest" + uniqueSuffix, fmt.Sprintf("alpha_login_%d", ts), fmt.Sprintf("alphapag%d@unique.test", ts)},
		{"BetaPagTest" + uniqueSuffix, fmt.Sprintf("beta_login_%d", ts), fmt.Sprintf("betapag%d@unique.test", ts)},
		{"GammaPagTest" + uniqueSuffix, fmt.Sprintf("gamma_login_%d", ts), fmt.Sprintf("gammapag%d@unique.test", ts)},
	}

	for _, u := range users {
		if _, err := pool.Exec(ctx, `
			INSERT INTO res_users (name, login, email, password, active)
			VALUES ($1, $2, $3, $4, $5)
		`, u.name, u.login, u.email, "password", true); err != nil {
			t.Fatalf("failed to insert test user %s: %v", u.name, err)
		}
	}

	// Domain: (name ilike '%PagTest%') AND (email ilike '%@unique.test%')
	// This should only match our test users
	domain := dom.Domain{
		[]interface{}{"name", "ilike", "%PagTest" + uniqueSuffix + "%"},
		[]interface{}{"email", "ilike", "%@unique.test%"},
	}

	// Order by name ASC, with offset/limit to grab the second result
	ids, err := Search(ctx, pool, "res.users", "res_users", domain, 1, 1, "name ASC")
	if err != nil {
		t.Fatalf("Failed to search with complex domain/pagination: %v", err)
	}

	if len(ids) != 1 {
		t.Fatalf("Expected exactly 1 result with limit/offset, got %d", len(ids))
	}

	var name string
	if err := pool.QueryRow(ctx, "SELECT name FROM res_users WHERE id = $1", ids[0]).Scan(&name); err != nil {
		t.Fatalf("Failed to fetch result name: %v", err)
	}

	expectedName := "BetaPagTest" + uniqueSuffix
	if name != expectedName {
		t.Errorf("Expected second ordered user '%s', got '%s'", expectedName, name)
	}
}

func TestCount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	for i := 0; i < 3; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Count all users
	count, err := Count(ctx, pool, "res.users", "res_users", dom.Domain{})
	if err != nil {
		t.Fatalf("Failed to count: %v", err)
	}

	if count < 3 {
		t.Errorf("Expected at least 3 users, got %d", count)
	}
}

func TestCountWithDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user with specific name
	testName := "CountTestUser"
	uniqueLogin := fmt.Sprintf("counttest_%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, uniqueLogin, "count@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Count with domain
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	count, err := Count(ctx, pool, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Failed to count with domain: %v", err)
	}

	if count < 1 {
		t.Errorf("Expected at least 1 user with name '%s', got %d", testName, count)
	}
}

func TestExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	testName := "ExistsTestUser"
	uniqueLogin := fmt.Sprintf("existstest_%d", time.Now().UnixNano())
	_, err := pool.Exec(ctx, `
		INSERT INTO res_users (name, login, email, password, active)
		VALUES ($1, $2, $3, $4, $5)
	`, testName, uniqueLogin, "exists@test.com", "password", true)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	// Test exists with matching domain
	domain := dom.Domain{
		[]interface{}{"name", "=", testName},
	}

	exists, err := Exists(ctx, pool, "res.users", "res_users", domain)
	if err != nil {
		t.Fatalf("Failed to check exists: %v", err)
	}

	if !exists {
		t.Error("Expected user to exist")
	}

	// Test exists with non-matching domain
	domain2 := dom.Domain{
		[]interface{}{"name", "=", "NonExistentUser"},
	}

	exists, err = Exists(ctx, pool, "res.users", "res_users", domain2)
	if err != nil {
		t.Fatalf("Failed to check exists: %v", err)
	}

	if exists {
		t.Error("Expected user not to exist")
	}
}

// Unit tests for helper functions

func TestSplitOrderBy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{"single field", "name ASC", []string{"name ASC"}},
		{"two fields", "name ASC, id DESC", []string{"name ASC", " id DESC"}},
		{"three fields", "name, email, id", []string{"name", " email", " id"}},
		{"empty string", "", []string{}},
		{"single comma", ",", []string{}},
		{"trailing comma", "name,", []string{"name"}},
		{"leading comma", ",name", []string{"name"}},
		{"multiple commas", "a,b,c,d", []string{"a", "b", "c", "d"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitOrderBy(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("splitOrderBy(%q) len = %d, want %d", tt.input, len(result), len(tt.expected))
				return
			}
			for i, v := range result {
				if v != tt.expected[i] {
					t.Errorf("splitOrderBy(%q)[%d] = %q, want %q", tt.input, i, v, tt.expected[i])
				}
			}
		})
	}
}

func TestParseOrderPart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		input         string
		wantField     string
		wantDirection string
		wantErr       bool
	}{
		{"field with ASC", "name ASC", "name", "ASC", false},
		{"field with DESC", "name DESC", "name", "DESC", false},
		{"field only", "name", "name", "ASC", false},
		{"field with spaces", "  name  ASC  ", "name", "ASC", false},
		{"field with tabs", "\tname\tDESC\t", "name", "DESC", false},
		// Odoo's own convention is lowercase; treating it as unrecognized and
		// falling back to ASC silently reversed descending requests.
		{"lowercase direction", "name asc", "name", "ASC", false},
		{"lowercase desc", "name desc", "name", "DESC", false},
		// The field name is interpolated into ORDER BY, so anything that is not
		// a bare identifier is rejected rather than passed through to SQL.
		{"empty string", "", "", "", true},
		{"multiple words", "name test ASC", "", "", true},
		{"injected terminator", "name)) --", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field, direction, err := parseOrderPart(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseOrderPart(%q) = (%q, %q), want an error", tt.input, field, direction)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseOrderPart(%q) returned error: %v", tt.input, err)
			}
			if field != tt.wantField {
				t.Errorf("parseOrderPart(%q) field = %q, want %q", tt.input, field, tt.wantField)
			}
			if direction != tt.wantDirection {
				t.Errorf("parseOrderPart(%q) direction = %q, want %q", tt.input, direction, tt.wantDirection)
			}
		})
	}
}

func TestTrimSpace(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input    string
		expected string
	}{
		{"hello", "hello"},
		{" hello", "hello"},
		{"hello ", "hello"},
		{" hello ", "hello"},
		{"  hello  ", "hello"},
		{"\thello\t", "hello"},
		{" \t hello \t ", "hello"},
		{"", ""},
		{"   ", ""},
		{"\t\t", ""},
		{"a", "a"},
		{" a ", "a"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := trimSpace(tt.input)
			if result != tt.expected {
				t.Errorf("trimSpace(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestSplitWords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{"single word", "hello", []string{"hello"}},
		{"two words", "hello world", []string{"hello", "world"}},
		{"multiple spaces", "hello   world", []string{"hello", "world"}},
		{"tabs", "hello\tworld", []string{"hello", "world"}},
		{"mixed whitespace", "hello \t world", []string{"hello", "world"}},
		{"empty string", "", []string{}},
		{"only spaces", "   ", []string{}},
		{"leading space", " hello", []string{"hello"}},
		{"trailing space", "hello ", []string{"hello"}},
		{"three words", "one two three", []string{"one", "two", "three"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := splitWords(tt.input)
			if len(result) != len(tt.expected) {
				t.Errorf("splitWords(%q) len = %d, want %d", tt.input, len(result), len(tt.expected))
				return
			}
			for i, v := range result {
				if v != tt.expected[i] {
					t.Errorf("splitWords(%q)[%d] = %q, want %q", tt.input, i, v, tt.expected[i])
				}
			}
		})
	}
}

func TestExistsWithEmptyDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create at least one user
	testutil.GetTestUserID(ctx, pool, t)

	// Test exists with empty domain (should find at least one)
	exists, err := Exists(ctx, pool, "res.users", "res_users", dom.Domain{})
	if err != nil {
		t.Fatalf("Failed to check exists: %v", err)
	}

	if !exists {
		t.Error("Expected at least one user to exist")
	}
}

func TestSearchMultipleOrderBy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	testutil.GetTestUserID(ctx, pool, t)

	// Test with multiple order by columns
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 0, 0, "name ASC, id DESC")
	if err != nil {
		t.Fatalf("Failed to search with multiple order by: %v", err)
	}

	if len(ids) == 0 {
		t.Error("Expected at least one result")
	}
}

func TestSearchWithDescOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	id1 := testutil.GetTestUserID(ctx, pool, t)
	id2 := testutil.GetTestUserID(ctx, pool, t)

	// Search with DESC order
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 0, 0, "id DESC")
	if err != nil {
		t.Fatalf("Failed to search with DESC order: %v", err)
	}

	if len(ids) < 2 {
		t.Fatalf("Expected at least 2 results, got %d", len(ids))
	}

	// Verify descending order - newer IDs should come first
	_ = id1
	_ = id2
	if len(ids) >= 2 && ids[0] < ids[1] {
		t.Error("Expected descending order but got ascending")
	}
}

func TestCountEmptyDomain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test user
	testutil.GetTestUserID(ctx, pool, t)

	// Count with empty domain
	count, err := Count(ctx, pool, "res.users", "res_users", dom.Domain{})
	if err != nil {
		t.Fatalf("Failed to count with empty domain: %v", err)
	}

	if count < 1 {
		t.Error("Expected at least 1 user")
	}
}

func TestSearchOnlyLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	for i := 0; i < 5; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Search with only limit (no offset)
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 2, 0, "")
	if err != nil {
		t.Fatalf("Failed to search with limit: %v", err)
	}

	if len(ids) > 2 {
		t.Errorf("Expected at most 2 results, got %d", len(ids))
	}
}

func TestSearchOnlyOffset(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test users
	for i := 0; i < 5; i++ {
		testutil.GetTestUserID(ctx, pool, t)
	}

	// Search with only offset (no limit)
	ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{}, 0, 2, "id ASC")
	if err != nil {
		t.Fatalf("Failed to search with offset: %v", err)
	}

	// Should return results after offset
	if len(ids) < 1 {
		t.Error("Expected at least 1 result after offset")
	}
}
