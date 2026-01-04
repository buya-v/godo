package computed

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"godo/internal/testutil"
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
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	ctx := context.Background()
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

	rm := NewRecomputeManager(pool)

	// Try to recompute with non-existent method
	err := rm.Recompute(ctx, "test.model", "test_table", "nonexistent", []int64{1})
	if err == nil {
		t.Error("Expected error for non-existent compute method")
	}
}

func TestRecomputeManagerDependencyChain(t *testing.T) {
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
	pool := testutil.SetupTestDB(t)
	defer testutil.CleanupTestDB(t, pool)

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
