package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
	"github.com/gin-gonic/gin"
)

// Product tables are created once per test binary. CREATE TABLE IF NOT EXISTS
// is not safe against a concurrent create of the same name: parallel tests
// that both run it can lose the race inside PostgreSQL with SQLSTATE 23505 on
// pg_type_typname_nsp_index. sync.Once serialises creation and replays the
// recorded error to every caller.
var (
	productTablesOnce sync.Once
	productTablesErr  error
)

func ensureProductTables(ctx context.Context, pool *db.Pool) error {
	productTablesOnce.Do(func() {
		_, productTablesErr = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS product_category (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			parent_id INTEGER REFERENCES product_category(id) ON DELETE SET NULL,
			active BOOLEAN DEFAULT TRUE,
			description TEXT,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS product_uom_categ (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS product_uom (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			category_id INTEGER REFERENCES product_uom_categ(id) ON DELETE SET NULL,
			factor NUMERIC(10, 2) DEFAULT 1.0,
			uom_type VARCHAR(50) DEFAULT 'reference',
			rounding NUMERIC(10, 6) DEFAULT 0.01,
			active BOOLEAN DEFAULT TRUE,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);

		CREATE TABLE IF NOT EXISTS product_product (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			description TEXT,
			list_price NUMERIC(10, 2) DEFAULT 0.0,
			standard_price NUMERIC(10, 2) DEFAULT 0.0,
			categ_id INTEGER REFERENCES product_category(id) ON DELETE SET NULL,
			type VARCHAR(50) DEFAULT 'consu',
			sale_ok BOOLEAN DEFAULT TRUE,
			purchase_ok BOOLEAN DEFAULT TRUE,
			active BOOLEAN DEFAULT TRUE,
			barcode VARCHAR(255),
			default_code VARCHAR(255),
			-- product migration 000002; sale.order.line name defaults read it.
			description_sale TEXT,
			uom_id INTEGER REFERENCES product_uom(id) ON DELETE SET NULL,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		);
	`)
	})
	return productTablesErr
}

// Product models are registered once per test binary. The Exists/Register pair
// is check-then-act on the shared global registry and is not safe when several
// t.Parallel() tests reach it together, so the once serialises it and replays
// the recorded error to every caller. The registrations themselves are
// unchanged and stay idempotent (an already-registered model is skipped).
var (
	productModelsOnce sync.Once
	productModelsErr  error
)

func registerProductModels(reg *registry.Registry) error {
	productModelsOnce.Do(func() {
		if !reg.Exists("product.category") {
			if productModelsErr = reg.Register(registry.NewModel(
				"product.category",
				"product_category",
				"Product Categories",
				"",
				map[string]*registry.Field{
					"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
					"name":        registry.NewField("name", "char", "Category Name", true, false, false, "", "", "", "", nil),
					"parent_id":   registry.NewField("parent_id", "many2one", "Parent Category", false, false, false, "product.category", "", "", "", nil),
					"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
					"description": registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil),
				},
			)); productModelsErr != nil {
				return
			}
		}

		if !reg.Exists("product.uom") {
			if productModelsErr = reg.Register(registry.NewModel(
				"product.uom",
				"product_uom",
				"Unit of Measure",
				"",
				map[string]*registry.Field{
					"id":          registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
					"name":        registry.NewField("name", "char", "Unit of Measure", true, false, false, "", "", "", "", nil),
					"category_id": registry.NewField("category_id", "many2one", "UoM Category", false, false, false, "product.uom.categ", "", "", "", nil),
					"active":      registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
				},
			)); productModelsErr != nil {
				return
			}
		}

		if !reg.Exists("product.product") {
			productModelsErr = reg.Register(registry.NewModel(
				"product.product",
				"product_product",
				"Products",
				"",
				map[string]*registry.Field{
					"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
					"name":           registry.NewField("name", "char", "Product Name", true, false, false, "", "", "", "", nil),
					"description":    registry.NewField("description", "text", "Description", false, false, false, "", "", "", "", nil),
					"list_price":     registry.NewField("list_price", "float", "Sales Price", false, false, false, "", "", "", "", nil),
					"standard_price": registry.NewField("standard_price", "float", "Cost", false, false, false, "", "", "", "", nil),
					"categ_id":       registry.NewField("categ_id", "many2one", "Product Category", false, false, false, "product.category", "", "", "", nil),
					"type":           registry.NewField("type", "selection", "Product Type", false, false, false, "", "", "", "", nil),
					"sale_ok":        registry.NewField("sale_ok", "boolean", "Can be Sold", false, false, false, "", "", "", "", nil),
					"purchase_ok":    registry.NewField("purchase_ok", "boolean", "Can be Purchased", false, false, false, "", "", "", "", nil),
					"active":         registry.NewField("active", "boolean", "Active", false, false, false, "", "", "", "", nil),
					"barcode":        registry.NewField("barcode", "char", "Barcode", false, false, false, "", "", "", "", nil),
					"default_code":   registry.NewField("default_code", "char", "Internal Reference", false, false, false, "", "", "", "", nil),
					"uom_id":         registry.NewField("uom_id", "many2one", "Unit of Measure", false, false, false, "product.uom", "", "", "", nil),
				},
			))
		}
	})
	return productModelsErr
}

// setupProductTestRouter sets up a test router with product models
func setupProductTestRouter(t *testing.T) (*Router, *db.Pool) {
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()

	// Create product tables (once per test binary, safe under t.Parallel)
	ctx := context.Background()
	err := ensureProductTables(ctx, pool)
	if err != nil {
		t.Fatalf("Failed to create product tables: %v", err)
	}

	// Register product models (once per test binary, safe under t.Parallel)
	if err := registerProductModels(reg); err != nil {
		t.Fatalf("Failed to register product models: %v", err)
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	router := NewRouter(engine, pool, reg)
	router.SetupRoutes()

	return router, pool
}

func TestProductCreateWithEmptyNumericFields(t *testing.T) {
	t.Parallel()

	router, _ := setupProductTestRouter(t)

	// Test creating product with empty numeric fields (should not send empty strings)
	payload := map[string]interface{}{
		"name": "Test Product",
		// list_price and standard_price are intentionally omitted (empty)
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	if record["name"] != "Test Product" {
		t.Errorf("Expected name 'Test Product', got '%v'", record["name"])
	}

	// Verify numeric fields are null/0, not empty strings
	if listPrice, exists := record["list_price"]; exists {
		if listPriceStr, ok := listPrice.(string); ok && listPriceStr == "" {
			t.Error("list_price should not be an empty string")
		}
	}
}

func TestProductCreateWithNumericFields(t *testing.T) {
	t.Parallel()

	router, _ := setupProductTestRouter(t)

	// Test creating product with valid numeric fields
	payload := map[string]interface{}{
		"name":           "Test Product",
		"list_price":     100.50,
		"standard_price": 75.25,
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	// Verify numeric fields are set correctly
	// Note: PostgreSQL numeric types may be returned as strings depending on driver/serialization
	listPrice := record["list_price"]
	switch v := listPrice.(type) {
	case float64:
		if v != 100.50 {
			t.Errorf("Expected list_price 100.50, got %f", v)
		}
	case string:
		if v != "100.50" && v != "100.5" {
			t.Errorf("Expected list_price '100.50', got '%s'", v)
		}
	case nil:
		t.Error("list_price field is nil")
	default:
		t.Errorf("list_price has unexpected type %T, value %v", listPrice, listPrice)
	}
}

func TestProductCreateWithMany2OneFields(t *testing.T) {
	t.Parallel()

	router, pool := setupProductTestRouter(t)

	ctx := context.Background()

	// Create a category
	var categoryID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO product_category (name, active)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Category", true).Scan(&categoryID)
	if err != nil {
		t.Fatalf("Failed to create category: %v", err)
	}

	// Test creating product with category
	payload := map[string]interface{}{
		"name":     "Test Product",
		"categ_id": categoryID,
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	// Verify category is set
	if categID, ok := record["categ_id"].(float64); ok {
		if int64(categID) != categoryID {
			t.Errorf("Expected categ_id %d, got %f", categoryID, categID)
		}
	} else {
		t.Error("categ_id should be set")
	}
}

func TestProductCreateWithEmptyMany2OneFields(t *testing.T) {
	t.Parallel()

	router, _ := setupProductTestRouter(t)

	// Test creating product with empty many2one field (should not send empty string)
	payload := map[string]interface{}{
		"name": "Test Product",
		// categ_id is intentionally omitted (empty)
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	// categ_id should be null/nil, not empty string
	if categID, exists := record["categ_id"]; exists {
		if categIDStr, ok := categID.(string); ok && categIDStr == "" {
			t.Error("categ_id should not be an empty string")
		}
	}
}

func TestProductCreateWithInvalidNumericString(t *testing.T) {
	t.Parallel()

	router, _ := setupProductTestRouter(t)

	// Test creating product with empty string for numeric field (should fail validation)
	payload := map[string]interface{}{
		"name":       "Test Product",
		"list_price": "", // Empty string should be rejected
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should fail validation (empty string for numeric field)
	if w.Code == http.StatusCreated {
		t.Error("Expected validation error for empty string in numeric field")
	}
}

func TestProductUpdateWithEmptyNumericFields(t *testing.T) {
	t.Parallel()

	router, pool := setupProductTestRouter(t)

	ctx := context.Background()

	// Create a product with prices
	var productID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO product_product (name, list_price, standard_price)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test Product", 100.50, 75.25).Scan(&productID)
	if err != nil {
		t.Fatalf("Failed to create product: %v", err)
	}

	// Test updating product by omitting numeric fields (should keep existing values)
	payload := map[string]interface{}{
		"name": "Updated Product",
		// list_price and standard_price are intentionally omitted
	}

	body, _ := json.Marshal(payload)
	req := httptest.NewRequest("PUT", "/api/v1/product.product/"+strconv.FormatInt(productID, 10), bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}

	record, ok := response["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in response")
	}

	if record["name"] != "Updated Product" {
		t.Errorf("Expected name 'Updated Product', got '%v'", record["name"])
	}
}

func TestProductFullCRUD(t *testing.T) {
	t.Parallel()

	router, pool := setupProductTestRouter(t)

	ctx := context.Background()

	// Create a category and UoM for the test
	var categoryID int64
	err := pool.QueryRow(ctx, `
		INSERT INTO product_category (name, active)
		VALUES ($1, $2)
		RETURNING id
	`, "Test Category", true).Scan(&categoryID)
	if err != nil {
		t.Fatalf("Failed to create category: %v", err)
	}

	// Step 1: Create product
	createPayload := map[string]interface{}{
		"name":           "Test Product",
		"description":    "Test Description",
		"list_price":     100.50,
		"standard_price": 75.25,
		"categ_id":       categoryID,
		"type":           "product",
		"sale_ok":        true,
		"purchase_ok":    true,
		"active":         true,
		"barcode":        "123456789",
		"default_code":   "PROD-001",
	}

	createBody, _ := json.Marshal(createPayload)
	createReq := httptest.NewRequest("POST", "/api/v1/product.product", bytes.NewBuffer(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createW := httptest.NewRecorder()
	router.engine.ServeHTTP(createW, createReq)

	if createW.Code != http.StatusCreated {
		t.Fatalf("Create failed with status %d: %s", createW.Code, createW.Body.String())
	}

	var createResponse map[string]interface{}
	if err := json.Unmarshal(createW.Body.Bytes(), &createResponse); err != nil {
		t.Fatalf("Failed to parse create response: %v", err)
	}

	createdID, ok := createResponse["id"].(float64)
	if !ok {
		t.Fatal("Expected 'id' in create response")
	}
	id := int64(createdID)

	// Step 2: Read the product
	readReq := httptest.NewRequest("GET", "/api/v1/product.product/"+strconv.FormatInt(id, 10), nil)
	readW := httptest.NewRecorder()
	router.engine.ServeHTTP(readW, readReq)

	if readW.Code != http.StatusOK {
		t.Fatalf("Read failed with status %d: %s", readW.Code, readW.Body.String())
	}

	var readResponse map[string]interface{}
	if err := json.Unmarshal(readW.Body.Bytes(), &readResponse); err != nil {
		t.Fatalf("Failed to parse read response: %v", err)
	}

	record, ok := readResponse["record"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected 'record' in read response")
	}

	if record["name"] != "Test Product" {
		t.Errorf("Expected name 'Test Product', got '%v'", record["name"])
	}

	// Step 3: Update the product
	updatePayload := map[string]interface{}{
		"name":        "Updated Product",
		"list_price":  150.75,
		"description": "Updated Description",
	}

	updateBody, _ := json.Marshal(updatePayload)
	updateReq := httptest.NewRequest("PUT", "/api/v1/product.product/"+strconv.FormatInt(id, 10), bytes.NewBuffer(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	updateW := httptest.NewRecorder()
	router.engine.ServeHTTP(updateW, updateReq)

	if updateW.Code != http.StatusOK {
		t.Fatalf("Update failed with status %d: %s", updateW.Code, updateW.Body.String())
	}

	// Step 4: Verify the update
	readReq2 := httptest.NewRequest("GET", "/api/v1/product.product/"+strconv.FormatInt(id, 10), nil)
	readW2 := httptest.NewRecorder()
	router.engine.ServeHTTP(readW2, readReq2)

	var readResponse2 map[string]interface{}
	json.Unmarshal(readW2.Body.Bytes(), &readResponse2)
	record2 := readResponse2["record"].(map[string]interface{})

	if record2["name"] != "Updated Product" {
		t.Errorf("Expected name 'Updated Product', got '%v'", record2["name"])
	}

	// Step 5: Delete the product
	deleteReq := httptest.NewRequest("DELETE", "/api/v1/product.product/"+strconv.FormatInt(id, 10), nil)
	deleteW := httptest.NewRecorder()
	router.engine.ServeHTTP(deleteW, deleteReq)

	if deleteW.Code != http.StatusOK {
		t.Fatalf("Delete failed with status %d: %s", deleteW.Code, deleteW.Body.String())
	}

	// Verify deletion
	var count int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM product_product WHERE id = $1", id).Scan(&count)
	if err != nil {
		t.Fatalf("Failed to check if record exists: %v", err)
	}

	if count != 0 {
		t.Error("Product should have been deleted")
	}
}
