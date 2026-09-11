package computed

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
	"github.com/jackc/pgx/v5/pgtype"
)

// toFloat64 converts various numeric types to float64
func toFloat64(v interface{}) float64 {
	if v == nil {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int32:
		return float64(val)
	case int64:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(val, 64)
		return f
	case pgtype.Numeric:
		f, _ := val.Float64Value()
		return f.Float64
	default:
		// Handle other types via string conversion
		f, _ := strconv.ParseFloat(fmt.Sprintf("%v", val), 64)
		return f
	}
}

func TestDependencyGraph(t *testing.T) {
	graph := GetGraph()
	graph.Clear()

	// Add dependencies
	graph.AddDependency("total", []string{"price", "quantity"})
	graph.AddDependency("discount", []string{"total"})
	graph.AddDependency("final_price", []string{"total", "discount"})

	// Test GetDependencies
	deps := graph.GetDependencies("total")
	if len(deps) != 2 {
		t.Errorf("Expected 2 dependencies for 'total', got %d", len(deps))
	}

	// Test GetDependents
	dependents := graph.GetDependents("total")
	if len(dependents) != 2 {
		t.Errorf("Expected 2 dependents for 'total', got %d", len(dependents))
	}

	// Test GetAllDependents
	allDependents := graph.GetAllDependents("price")
	if len(allDependents) < 2 {
		t.Errorf("Expected at least 2 dependents for 'price', got %d", len(allDependents))
	}
}

func TestDependencyGraphCircularDependency(t *testing.T) {
	graph := GetGraph()
	graph.Clear()

	// Add circular dependency: A -> B -> C -> A
	graph.AddDependency("A", []string{"B"})
	graph.AddDependency("B", []string{"C"})
	graph.AddDependency("C", []string{"A"})

	// Validate should detect circular dependency
	err := graph.ValidateDependencies()
	if err == nil {
		t.Error("Expected error for circular dependency")
	}
}

func TestDependencyGraphNoCircularDependency(t *testing.T) {
	graph := GetGraph()
	graph.Clear()

	// Add valid dependency chain: A -> B -> C
	graph.AddDependency("A", []string{"B"})
	graph.AddDependency("B", []string{"C"})

	// Validate should pass
	err := graph.ValidateDependencies()
	if err != nil {
		t.Errorf("Expected no error for valid dependencies, got: %v", err)
	}
}

func TestDependencyGraphModelFieldFormat(t *testing.T) {
	graph := GetGraph()
	graph.Clear()

	// Test with model.field format
	graph.AddDependency("res.partner.display_name", []string{"res.partner.name", "res.partner.email"})

	deps := graph.GetDependencies("res.partner.display_name")
	if len(deps) != 2 {
		t.Errorf("Expected 2 dependencies, got %d", len(deps))
	}

	dependents := graph.GetDependents("res.partner.name")
	if len(dependents) != 1 {
		t.Errorf("Expected 1 dependent, got %d", len(dependents))
	}
}

func TestMethodRegistry(t *testing.T) {
	t.Parallel()
	registry := GetMethodRegistry()

	// Register a compute method
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		price := toFloat64(record["price"])
		quantity := toFloat64(record["quantity"])
		return price * quantity, nil
	}

	registry.Register("test.model", "total", computeFunc)

	// Test Get
	fn, ok := registry.Get("test.model", "total")
	if !ok {
		t.Error("Failed to get registered method")
	}

	if fn == nil {
		t.Error("Method function is nil")
	}

	// Test Has
	if !registry.Has("test.model", "total") {
		t.Error("Registry should have 'total' method")
	}

	// Test computation
	ctx := context.Background()
	record := map[string]interface{}{
		"id":       int64(1),
		"price":    float64(10.5),
		"quantity": float64(2),
	}

	result, err := fn(ctx, 1, record)
	if err != nil {
		t.Fatalf("Computation failed: %v", err)
	}

	expected := 21.0
	if result != expected {
		t.Errorf("Expected %f, got %v", expected, result)
	}
}

func TestMethodRegistryMultipleFields(t *testing.T) {
	t.Parallel()
	registry := GetMethodRegistry()

	// Register multiple compute methods
	computeTotal := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		price := toFloat64(record["price"])
		quantity := toFloat64(record["quantity"])
		return price * quantity, nil
	}

	computeDiscount := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		total, _ := record["total"].(float64)
		return total * 0.1, nil
	}

	registry.Register("test.model", "total", computeTotal)
	registry.Register("test.model", "discount", computeDiscount)

	// Test both methods
	if !registry.Has("test.model", "total") {
		t.Error("Registry should have 'total' method")
	}

	if !registry.Has("test.model", "discount") {
		t.Error("Registry should have 'discount' method")
	}

	// Test non-existent method
	if registry.Has("test.model", "nonexistent") {
		t.Error("Registry should not have 'nonexistent' method")
	}
}

func TestMethodRegistryStringComputation(t *testing.T) {
	t.Parallel()
	registry := GetMethodRegistry()

	// Register a string computation method
	computeDisplayName := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		name, _ := record["name"].(string)
		email, _ := record["email"].(string)
		if email != "" {
			return name + " <" + email + ">", nil
		}
		return name, nil
	}

	registry.Register("res.partner", "display_name", computeDisplayName)

	ctx := context.Background()
	record := map[string]interface{}{
		"id":    int64(1),
		"name":  "John Doe",
		"email": "john@example.com",
	}

	fn, ok := registry.Get("res.partner", "display_name")
	if !ok {
		t.Fatalf("Failed to get display_name method")
	}

	result, err := fn(ctx, 1, record)
	if err != nil {
		t.Fatalf("Computation failed: %v", err)
	}

	expected := "John Doe <john@example.com>"
	if result != expected {
		t.Errorf("Expected %s, got %v", expected, result)
	}
}

func TestRecomputeManager(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)

	rm := NewRecomputeManager(pool)

	// Mark fields for recomputation
	rm.MarkForRecompute("test.model", "field1", []int64{1, 2, 3})
	rm.MarkForRecompute("test.model", "field2", []int64{2, 3})

	// Check pending
	pending := rm.GetPending()
	if len(pending) != 2 {
		t.Errorf("Expected 2 pending fields, got %d", len(pending))
	}

	// Clear pending
	rm.ClearPending("test.model", "field1")
	pending = rm.GetPending()
	if len(pending) != 1 {
		t.Errorf("Expected 1 pending field after clear, got %d", len(pending))
	}

	// Clear all
	rm.ClearAllPending()
	pending = rm.GetPending()
	if len(pending) != 0 {
		t.Errorf("Expected 0 pending fields after clear all, got %d", len(pending))
	}
}

func TestRecomputeManagerMarkDependents(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	graph := GetGraph()
	graph.Clear()

	// Set up dependency chain
	graph.AddDependency("total", []string{"price", "quantity"})
	graph.AddDependency("discount", []string{"total"})

	rm := NewRecomputeManager(pool)

	// Mark dependents when price changes
	rm.MarkDependents("test.model", "price", []int64{1, 2})

	// Check that total is marked for recomputation
	pending := rm.GetPending()
	if len(pending) == 0 {
		t.Error("Expected pending recomputations after marking dependents")
	}
}

func TestRecomputeManagerMarkDependentsModelField(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	graph := GetGraph()
	graph.Clear()

	// Set up dependency with model.field format
	graph.AddDependency("res.partner.display_name", []string{"res.partner.name", "res.partner.email"})

	rm := NewRecomputeManager(pool)

	// Mark dependents when name changes
	rm.MarkDependents("res.partner", "name", []int64{1, 2})

	// Check that display_name is marked for recomputation
	pending := rm.GetPending()
	if len(pending) == 0 {
		t.Error("Expected pending recomputations after marking dependents")
	}
}

func TestRecomputeManagerRecompute(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_products (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			price DECIMAL(10, 2),
			quantity INTEGER,
			total DECIMAL(10, 2)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	// Insert test record
	var recordID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO test_products (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test Product", 10.5, 2).Scan(&recordID)
	if err != nil {
		t.Fatalf("Failed to insert test record: %v", err)
	}

	// Register compute method
	registry := GetMethodRegistry()
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		// Handle different numeric types from PostgreSQL
		price := toFloat64(record["price"])
		quantity := toFloat64(record["quantity"])
		return price * quantity, nil
	}
	registry.Register("test.product", "total", computeFunc)

	// Recompute
	rm := NewRecomputeManager(pool)
	err = rm.Recompute(ctx, "test.product", "test_products", "total", []int64{recordID})
	if err != nil {
		t.Fatalf("Failed to recompute: %v", err)
	}

	// Verify computed value
	var total float64
	err = pool.QueryRow(ctx, `SELECT total FROM test_products WHERE id = $1`, recordID).Scan(&total)
	if err != nil {
		t.Fatalf("Failed to read computed value: %v", err)
	}

	expected := 21.0
	if total != expected {
		t.Errorf("Expected total %f, got %f", expected, total)
	}
}

func TestRecomputeManagerRecomputeMultipleRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_products2 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			price DECIMAL(10, 2),
			quantity INTEGER,
			total DECIMAL(10, 2)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	// Insert multiple test records
	var id1, id2, id3 int64
	err = pool.QueryRow(ctx, `
		INSERT INTO test_products2 (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Product 1", 10.0, 2).Scan(&id1)
	if err != nil {
		t.Fatalf("Failed to insert record 1: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO test_products2 (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Product 2", 20.0, 3).Scan(&id2)
	if err != nil {
		t.Fatalf("Failed to insert record 2: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO test_products2 (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Product 3", 30.0, 4).Scan(&id3)
	if err != nil {
		t.Fatalf("Failed to insert record 3: %v", err)
	}

	// Register compute method
	registry := GetMethodRegistry()
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		price := toFloat64(record["price"])
		quantity := toFloat64(record["quantity"])
		return price * quantity, nil
	}
	registry.Register("test.product2", "total", computeFunc)

	// Recompute all records
	rm := NewRecomputeManager(pool)
	err = rm.Recompute(ctx, "test.product2", "test_products2", "total", []int64{id1, id2, id3})
	if err != nil {
		t.Fatalf("Failed to recompute: %v", err)
	}

	// Verify computed values
	var total1, total2, total3 float64
	pool.QueryRow(ctx, `SELECT total FROM test_products2 WHERE id = $1`, id1).Scan(&total1)
	pool.QueryRow(ctx, `SELECT total FROM test_products2 WHERE id = $1`, id2).Scan(&total2)
	pool.QueryRow(ctx, `SELECT total FROM test_products2 WHERE id = $1`, id3).Scan(&total3)

	if total1 != 20.0 {
		t.Errorf("Expected total1 %f, got %f", 20.0, total1)
	}
	if total2 != 60.0 {
		t.Errorf("Expected total2 %f, got %f", 60.0, total2)
	}
	if total3 != 120.0 {
		t.Errorf("Expected total3 %f, got %f", 120.0, total3)
	}
}

func TestRecomputeManagerProcessPending(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	// Create test table
	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_products3 (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			price DECIMAL(10, 2),
			quantity INTEGER,
			total DECIMAL(10, 2)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	// Insert test record
	var recordID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO test_products3 (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test Product", 10.5, 2).Scan(&recordID)
	if err != nil {
		t.Fatalf("Failed to insert test record: %v", err)
	}

	// Register compute method
	registry := GetMethodRegistry()
	computeFunc := func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		price := toFloat64(record["price"])
		quantity := toFloat64(record["quantity"])
		return price * quantity, nil
	}
	registry.Register("test.product3", "total", computeFunc)

	// Mark for recomputation
	rm := NewRecomputeManager(pool)
	rm.MarkForRecompute("test.product3", "total", []int64{recordID})

	// Process pending
	err = rm.ProcessPending(ctx, "test.product3", "test_products3", 10)
	if err != nil {
		t.Fatalf("Failed to process pending: %v", err)
	}

	// Verify computed value
	var total float64
	err = pool.QueryRow(ctx, `SELECT total FROM test_products3 WHERE id = $1`, recordID).Scan(&total)
	if err != nil {
		t.Fatalf("Failed to read computed value: %v", err)
	}

	expected := 21.0
	if total != expected {
		t.Errorf("Expected total %f, got %f", expected, total)
	}

	// Verify pending is cleared
	pending := rm.GetPending()
	if len(pending) != 0 {
		t.Errorf("Expected no pending recomputations after processing, got %d", len(pending))
	}
}

func TestRecomputeManagerRecomputeNonExistentMethod(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	rm := NewRecomputeManager(pool)

	// Try to recompute with non-existent method
	err := rm.Recompute(ctx, "test.model", "test_table", "nonexistent", []int64{1})
	if err == nil {
		t.Error("Expected error for non-existent compute method")
	}
}

func TestRecomputeManagerDependencyChain(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	graph := GetGraph()
	graph.Clear()

	// Set up dependency chain: price -> total -> discount -> final_price
	graph.AddDependency("total", []string{"price", "quantity"})
	graph.AddDependency("discount", []string{"total"})
	graph.AddDependency("final_price", []string{"total", "discount"})

	rm := NewRecomputeManager(pool)

	// Mark dependents when price changes
	rm.MarkDependents("test.model", "price", []int64{1, 2})

	// Check that all dependents are marked
	pending := rm.GetPending()
	if len(pending) < 3 {
		t.Errorf("Expected at least 3 pending fields (total, discount, final_price), got %d", len(pending))
	}
}

func TestRecomputeManagerMultipleModels(t *testing.T) {
	pool := testutil.SharedTestDB(t)

	graph := GetGraph()
	graph.Clear()

	// Set up dependencies for different models
	graph.AddDependency("res.partner.display_name", []string{"res.partner.name"})
	graph.AddDependency("res.users.display_name", []string{"res.users.name"})

	rm := NewRecomputeManager(pool)

	// Mark dependents for res.partner
	rm.MarkDependents("res.partner", "name", []int64{1})

	// Check that only res.partner.display_name is marked, not res.users.display_name
	pending := rm.GetPending()
	hasPartnerDisplayName := false
	hasUsersDisplayName := false

	for key := range pending {
		if key == "res.partner.display_name" {
			hasPartnerDisplayName = true
		}
		if key == "res.users.display_name" {
			hasUsersDisplayName = true
		}
	}

	if !hasPartnerDisplayName {
		t.Error("Expected res.partner.display_name to be marked")
	}

	if hasUsersDisplayName {
		t.Error("Expected res.users.display_name NOT to be marked")
	}
}

// newLocalGraph returns a fresh, non-global dependency graph for tests that
// must not race with the global graph.
func newLocalGraph() *DependencyGraph {
	return &DependencyGraph{
		dependencies:      make(map[string][]string),
		dependents:        make(map[string][]string),
		relatedDependents: make(map[string][]RelatedDependency),
	}
}

func newLocalRegistry() *MethodRegistry {
	return &MethodRegistry{methods: make(map[string]ComputeFunc)}
}

func indexOfString(list []string, target string) int {
	for i, s := range list {
		if s == target {
			return i
		}
	}
	return -1
}

func TestDependencyGraphTopologicalOrder(t *testing.T) {
	g := newLocalGraph()
	g.AddDependency("total", []string{"price", "quantity"})
	g.AddDependency("discount", []string{"total"})

	order := g.TopologicalOrder()

	idx := make(map[string]int, len(order))
	for i, key := range order {
		idx[key] = i
	}

	if idx["total"] < idx["price"] {
		t.Errorf("total must come after price, got order %v", order)
	}
	if idx["total"] < idx["quantity"] {
		t.Errorf("total must come after quantity, got order %v", order)
	}
	if idx["discount"] < idx["total"] {
		t.Errorf("discount must come after total, got order %v", order)
	}
}

func TestDependencyGraphTopologicalOrderDeterministic(t *testing.T) {
	g := newLocalGraph()
	g.AddDependency("total", []string{"price", "quantity"})
	g.AddDependency("discount", []string{"total"})
	g.AddDependency("final", []string{"discount"})

	first := g.TopologicalOrder()
	for i := 0; i < 25; i++ {
		got := g.TopologicalOrder()
		if len(got) != len(first) {
			t.Fatalf("unstable length: first=%v got=%v", first, got)
		}
		for j := range first {
			if got[j] != first[j] {
				t.Fatalf("non-deterministic order: first=%v got=%v", first, got)
			}
		}
	}
}

func TestSplitModelField(t *testing.T) {
	cases := []struct {
		key          string
		model, field string
		ok           bool
	}{
		{"test.model.total", "test.model", "total", true},
		{"res.partner.display_name", "res.partner", "display_name", true},
		{"no_dot", "", "", false},
		{".field", "", "", false},
		{"model.", "", "", false},
	}
	for _, tc := range cases {
		model, field, ok := splitModelField(tc.key)
		if model != tc.model || field != tc.field || ok != tc.ok {
			t.Errorf("splitModelField(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.key, model, field, ok, tc.model, tc.field, tc.ok)
		}
	}
}

func TestNormalizeDependency(t *testing.T) {
	cases := []struct {
		model, dep, want string
	}{
		{"test.model", "price", "test.model.price"},
		{"test.model", "other.field", "other.field"},
		{"test.model", "", ""},
	}
	for _, tc := range cases {
		if got := normalizeDependency(tc.model, tc.dep); got != tc.want {
			t.Errorf("normalizeDependency(%q, %q) = %q, want %q", tc.model, tc.dep, got, tc.want)
		}
	}
}

func TestOrderedPendingKeys(t *testing.T) {
	g := newLocalGraph()
	g.AddDependency("total", []string{"price", "quantity"})
	g.AddDependency("discount", []string{"total"})

	rm := &RecomputeManager{
		graph:   g,
		methods: newLocalRegistry(),
		pending: map[string]map[int64]bool{
			"test.model.discount": {1: true},
			"test.model.total":    {1: true},
			"test.model.price":    {1: true},
		},
	}

	keys := rm.orderedPendingKeys()

	if idx := indexOfString(keys, "test.model.price"); idx == -1 {
		t.Fatalf("missing price key: %v", keys)
	}
	if idx := indexOfString(keys, "test.model.total"); idx == -1 {
		t.Fatalf("missing total key: %v", keys)
	}
	if idx := indexOfString(keys, "test.model.discount"); idx == -1 {
		t.Fatalf("missing discount key: %v", keys)
	}

	idxPrice := indexOfString(keys, "test.model.price")
	idxTotal := indexOfString(keys, "test.model.total")
	idxDiscount := indexOfString(keys, "test.model.discount")

	if idxTotal < idxPrice {
		t.Errorf("total must come after price, got %v", keys)
	}
	if idxDiscount < idxTotal {
		t.Errorf("discount must come after total, got %v", keys)
	}
}

// TestRecomputeManagerProcessPendingDependencyOrder verifies that dependent
// computed fields are recomputed after the fields they depend on. If ordering
// were reversed, discount would read a stale (NULL) total and compute 0.
func TestRecomputeManagerProcessPendingDependencyOrder(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	_, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS test_product_order (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255),
			price DECIMAL(10, 2),
			quantity INTEGER,
			total DECIMAL(10, 2),
			discount DECIMAL(10, 2)
		)
	`)
	if err != nil {
		t.Fatalf("Failed to create test table: %v", err)
	}

	var recordID int64
	err = pool.QueryRow(ctx, `
		INSERT INTO test_product_order (name, price, quantity)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Product", 10.0, 2).Scan(&recordID)
	if err != nil {
		t.Fatalf("Failed to insert test record: %v", err)
	}

	graph := newLocalGraph()
	graph.AddDependency("total", []string{"price", "quantity"})
	graph.AddDependency("discount", []string{"total"})

	registry := newLocalRegistry()
	registry.Register("test.product_order", "total", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		return toFloat64(record["price"]) * toFloat64(record["quantity"]), nil
	})
	registry.Register("test.product_order", "discount", func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
		return toFloat64(record["total"]) * 0.1, nil
	})

	rm := &RecomputeManager{
		graph:   graph,
		methods: registry,
		dbPool:  pool,
		pending: make(map[string]map[int64]bool),
	}

	// Mark both fields pending; ordering must still recompute total first.
	rm.MarkForRecompute("test.product_order", "total", []int64{recordID})
	rm.MarkForRecompute("test.product_order", "discount", []int64{recordID})

	if err := rm.ProcessPending(ctx, "test.product_order", "test_product_order", 10); err != nil {
		t.Fatalf("ProcessPending failed: %v", err)
	}

	var total, discount float64
	if err := pool.QueryRow(ctx, `SELECT total, discount FROM test_product_order WHERE id = $1`, recordID).Scan(&total, &discount); err != nil {
		t.Fatalf("Failed to read computed values: %v", err)
	}

	if total != 20.0 {
		t.Errorf("Expected total 20.0, got %f", total)
	}
	if discount != 2.0 {
		t.Errorf("Expected discount 2.0 (total recomputed first), got %f", discount)
	}
}
