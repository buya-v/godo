package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// SecurityService defines the interface for security operations in tests
// This avoids an import cycle with the security package
type SecurityService interface {
	LoadAccessRights(ctx context.Context) error
	LoadRecordRules(ctx context.Context) error
}

// SecurityServiceFactory is a function type that creates a SecurityService
// Set this in your test init() to wire up the actual security.Service
var SecurityServiceFactory func(pool *db.Pool) SecurityService

// TestSuite represents a functional test suite
type TestSuite struct {
	T              *testing.T
	DBPool         *db.Pool
	Registry       *registry.Registry
	Security       SecurityService
	Server         *httptest.Server
	Router         *gin.Engine
	HTTPClient     *http.Client
	BaseURL        string
	AuthToken      string
	UserID         int64
	OrganisationID int64
	Fixtures       *FixtureManager
	Assertions     *AssertionHelper
	cleanup        []func()
	mu             sync.Mutex

	// RouterSetupFunc allows tests to inject router setup
	RouterSetupFunc func(*gin.Engine, *db.Pool, *registry.Registry)
}

// TestSuiteConfig configuration for test suite
type TestSuiteConfig struct {
	SetupDatabase bool
	SetupServer   bool
	SetupFixtures bool
	AuthAsAdmin   bool
	Verbose       bool
	Timeout       time.Duration
}

// DefaultTestSuiteConfig returns default configuration
func DefaultTestSuiteConfig() TestSuiteConfig {
	return TestSuiteConfig{
		SetupDatabase: true,
		SetupServer:   false, // Don't setup server by default to avoid import cycle
		SetupFixtures: true,
		AuthAsAdmin:   true,
		Verbose:       false,
		Timeout:       30 * time.Second,
	}
}

// NewTestSuite creates a new functional test suite
func NewTestSuite(t *testing.T, cfg TestSuiteConfig) *TestSuite {
	t.Helper()
	gin.SetMode(gin.TestMode)

	// Load application config (required for JWT and other services)
	if _, err := config.Load(); err != nil {
		// Not fatal - tests can work with defaults
		t.Logf("Warning: could not load config: %v (using defaults)", err)
	}

	suite := &TestSuite{
		T:       t,
		cleanup: make([]func(), 0),
		HTTPClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}

	// Setup database
	if cfg.SetupDatabase {
		suite.setupDatabase()
	}

	// Setup registry
	suite.Registry = registry.GetRegistry()

	// Setup security using factory (if configured)
	if suite.DBPool != nil && SecurityServiceFactory != nil {
		suite.Security = SecurityServiceFactory(suite.DBPool)
		ctx := context.Background()
		suite.Security.LoadAccessRights(ctx)
		suite.Security.LoadRecordRules(ctx)
	}

	// Setup fixtures
	if cfg.SetupFixtures && suite.DBPool != nil {
		suite.Fixtures = NewFixtureManager(suite.DBPool)
	}

	// Setup assertions
	suite.Assertions = NewAssertionHelper(t)

	// Authenticate
	if cfg.AuthAsAdmin && suite.DBPool != nil {
		suite.authenticateAsAdmin()
	}

	return suite
}

// SetupServerWithRouter sets up the test server with a custom router setup function
func (ts *TestSuite) SetupServerWithRouter(setupFunc func(*gin.Engine, *db.Pool, *registry.Registry)) {
	ts.RouterSetupFunc = setupFunc

	router := gin.New()
	router.Use(gin.Recovery())

	// Call the setup function
	if ts.RouterSetupFunc != nil {
		ts.RouterSetupFunc(router, ts.DBPool, ts.Registry)
	}

	// Create test server
	ts.Server = httptest.NewServer(router)
	ts.BaseURL = ts.Server.URL + "/api/v1"
	ts.Router = router

	ts.addCleanup(func() {
		if ts.Server != nil {
			ts.Server.Close()
		}
	})
}

// setupDatabase sets up test database connection
func (ts *TestSuite) setupDatabase() {
	ts.DBPool = SetupTestDB(ts.T)
	ts.addCleanup(func() {
		if ts.DBPool != nil {
			ts.DBPool.Close()
		}
	})
}

// authenticateAsAdmin creates an admin user and authenticates
func (ts *TestSuite) authenticateAsAdmin() {
	ctx := context.Background()

	// Create admin user if not exists
	hashedPassword, err := auth.HashPassword("admin123")
	if err != nil {
		ts.T.Fatalf("Failed to hash password: %v", err)
	}

	var userID int64
	err = ts.DBPool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, is_superuser)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (login) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, "Test Admin", "test_admin", "admin@test.com", hashedPassword, true, true).Scan(&userID)

	if err != nil {
		ts.T.Fatalf("Failed to create admin user: %v", err)
	}

	ts.UserID = userID

	// Generate token
	token, err := auth.GenerateToken(userID, "test_admin", "admin@test.com")
	if err != nil {
		ts.T.Fatalf("Failed to generate token: %v", err)
	}
	ts.AuthToken = token
}

// addCleanup adds a cleanup function
func (ts *TestSuite) addCleanup(fn func()) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.cleanup = append(ts.cleanup, fn)
}

// Cleanup runs all cleanup functions in reverse order
func (ts *TestSuite) Cleanup() {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	for i := len(ts.cleanup) - 1; i >= 0; i-- {
		ts.cleanup[i]()
	}
}

// Request makes an HTTP request to the test server
func (ts *TestSuite) Request(method, path string, body interface{}) *TestResponse {
	var reqBody io.Reader
	if body != nil {
		jsonBytes, err := json.Marshal(body)
		if err != nil {
			ts.T.Fatalf("Failed to marshal request body: %v", err)
		}
		reqBody = bytes.NewReader(jsonBytes)
	}

	url := ts.BaseURL + path
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		ts.T.Fatalf("Failed to create request: %v", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if ts.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+ts.AuthToken)
	}

	resp, err := ts.HTTPClient.Do(req)
	if err != nil {
		ts.T.Fatalf("Request failed: %v", err)
	}

	return NewTestResponse(ts.T, resp)
}

// GET makes a GET request
func (ts *TestSuite) GET(path string) *TestResponse {
	return ts.Request("GET", path, nil)
}

// POST makes a POST request
func (ts *TestSuite) POST(path string, body interface{}) *TestResponse {
	return ts.Request("POST", path, body)
}

// PUT makes a PUT request
func (ts *TestSuite) PUT(path string, body interface{}) *TestResponse {
	return ts.Request("PUT", path, body)
}

// DELETE makes a DELETE request
func (ts *TestSuite) DELETE(path string) *TestResponse {
	return ts.Request("DELETE", path, nil)
}

// CreateRecord helper to create a record
func (ts *TestSuite) CreateRecord(model string, data map[string]interface{}) *TestResponse {
	return ts.POST("/"+model, data)
}

// ReadRecord helper to read a record
func (ts *TestSuite) ReadRecord(model string, id int64) *TestResponse {
	return ts.GET(fmt.Sprintf("/%s/%d", model, id))
}

// UpdateRecord helper to update a record
func (ts *TestSuite) UpdateRecord(model string, id int64, data map[string]interface{}) *TestResponse {
	return ts.PUT(fmt.Sprintf("/%s/%d", model, id), data)
}

// DeleteRecord helper to delete a record
func (ts *TestSuite) DeleteRecord(model string, id int64) *TestResponse {
	return ts.DELETE(fmt.Sprintf("/%s/%d", model, id))
}

// SearchRecords helper to search records
func (ts *TestSuite) SearchRecords(model string, domain []interface{}, fields []string) *TestResponse {
	body := map[string]interface{}{
		"domain": domain,
		"fields": fields,
	}
	return ts.POST("/"+model+"/search_read", body)
}

// TestResponse wraps HTTP response with assertion helpers
type TestResponse struct {
	T          *testing.T
	Response   *http.Response
	Body       []byte
	StatusCode int
	JSON       map[string]interface{}
	JSONArray  []interface{}
}

// NewTestResponse creates a new test response
func NewTestResponse(t *testing.T, resp *http.Response) *TestResponse {
	t.Helper()

	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("Failed to read response body: %v", err)
	}

	tr := &TestResponse{
		T:          t,
		Response:   resp,
		Body:       body,
		StatusCode: resp.StatusCode,
	}

	// Try to parse as JSON
	if len(body) > 0 {
		var jsonData interface{}
		if err := json.Unmarshal(body, &jsonData); err == nil {
			switch v := jsonData.(type) {
			case map[string]interface{}:
				tr.JSON = v
			case []interface{}:
				tr.JSONArray = v
			}
		}
	}

	return tr
}

// AssertStatus asserts the response status code
func (tr *TestResponse) AssertStatus(expected int) *TestResponse {
	tr.T.Helper()
	if tr.StatusCode != expected {
		tr.T.Errorf("Expected status %d, got %d. Body: %s", expected, tr.StatusCode, string(tr.Body))
	}
	return tr
}

// AssertOK asserts status 200
func (tr *TestResponse) AssertOK() *TestResponse {
	return tr.AssertStatus(http.StatusOK)
}

// AssertCreated asserts status 201
func (tr *TestResponse) AssertCreated() *TestResponse {
	return tr.AssertStatus(http.StatusCreated)
}

// AssertBadRequest asserts status 400
func (tr *TestResponse) AssertBadRequest() *TestResponse {
	return tr.AssertStatus(http.StatusBadRequest)
}

// AssertNotFound asserts status 404
func (tr *TestResponse) AssertNotFound() *TestResponse {
	return tr.AssertStatus(http.StatusNotFound)
}

// AssertUnauthorized asserts status 401
func (tr *TestResponse) AssertUnauthorized() *TestResponse {
	return tr.AssertStatus(http.StatusUnauthorized)
}

// AssertForbidden asserts status 403
func (tr *TestResponse) AssertForbidden() *TestResponse {
	return tr.AssertStatus(http.StatusForbidden)
}

// AssertHasField asserts the JSON response has a field
func (tr *TestResponse) AssertHasField(field string) *TestResponse {
	tr.T.Helper()
	if tr.JSON == nil {
		tr.T.Errorf("Response is not a JSON object")
		return tr
	}
	if _, ok := tr.JSON[field]; !ok {
		tr.T.Errorf("Expected field '%s' not found in response. Got: %v", field, tr.JSON)
	}
	return tr
}

// AssertFieldEquals asserts a JSON field equals expected value
func (tr *TestResponse) AssertFieldEquals(field string, expected interface{}) *TestResponse {
	tr.T.Helper()
	if tr.JSON == nil {
		tr.T.Errorf("Response is not a JSON object")
		return tr
	}
	actual, ok := tr.JSON[field]
	if !ok {
		tr.T.Errorf("Field '%s' not found in response", field)
		return tr
	}
	if !deepEqual(actual, expected) {
		tr.T.Errorf("Field '%s': expected %v (%T), got %v (%T)", field, expected, expected, actual, actual)
	}
	return tr
}

// AssertArrayLength asserts the JSON array length
func (tr *TestResponse) AssertArrayLength(expected int) *TestResponse {
	tr.T.Helper()
	if tr.JSONArray == nil {
		// Check if it's in a "records" field
		if tr.JSON != nil {
			if records, ok := tr.JSON["records"].([]interface{}); ok {
				if len(records) != expected {
					tr.T.Errorf("Expected array length %d, got %d", expected, len(records))
				}
				return tr
			}
		}
		tr.T.Errorf("Response is not a JSON array")
		return tr
	}
	if len(tr.JSONArray) != expected {
		tr.T.Errorf("Expected array length %d, got %d", expected, len(tr.JSONArray))
	}
	return tr
}

// AssertContains asserts the response body contains a string
func (tr *TestResponse) AssertContains(substr string) *TestResponse {
	tr.T.Helper()
	if !strings.Contains(string(tr.Body), substr) {
		tr.T.Errorf("Expected response to contain '%s'. Got: %s", substr, string(tr.Body))
	}
	return tr
}

// AssertNoError asserts there's no error field in the response
func (tr *TestResponse) AssertNoError() *TestResponse {
	tr.T.Helper()
	if tr.JSON != nil {
		if errMsg, ok := tr.JSON["error"]; ok {
			tr.T.Errorf("Expected no error, but got: %v", errMsg)
		}
	}
	return tr
}

// CheckFieldEquals checks if a field equals expected value and returns error if not
// Use this in UAT step functions instead of AssertFieldEquals
func (tr *TestResponse) CheckFieldEquals(field string, expected interface{}) error {
	if tr.JSON == nil {
		return fmt.Errorf("response is not a JSON object")
	}

	// Check in "record" field first (for read responses)
	if record, ok := tr.JSON["record"].(map[string]interface{}); ok {
		if actual, exists := record[field]; exists {
			if deepEqual(actual, expected) {
				return nil
			}
			return fmt.Errorf("field '%s': expected %v (%T), got %v (%T)", field, expected, expected, actual, actual)
		}
		return fmt.Errorf("field '%s' not found in record", field)
	}

	// Check in top-level JSON
	if actual, ok := tr.JSON[field]; ok {
		if deepEqual(actual, expected) {
			return nil
		}
		return fmt.Errorf("field '%s': expected %v (%T), got %v (%T)", field, expected, expected, actual, actual)
	}
	return fmt.Errorf("field '%s' not found in response", field)
}

// CheckOK checks if status code is OK (2xx) and returns error if not
func (tr *TestResponse) CheckOK() error {
	if tr.StatusCode < 200 || tr.StatusCode >= 300 {
		return fmt.Errorf("expected status 2xx, got %d: %s", tr.StatusCode, string(tr.Body))
	}
	return nil
}

// GetID extracts and returns the ID from the response
func (tr *TestResponse) GetID() int64 {
	tr.T.Helper()
	if tr.JSON == nil {
		tr.T.Fatal("Response is not a JSON object")
		return 0
	}
	id, ok := tr.JSON["id"]
	if !ok {
		tr.T.Fatal("Response does not contain 'id' field")
		return 0
	}
	switch v := id.(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	default:
		tr.T.Fatalf("ID field is not a number: %T", id)
		return 0
	}
}

// GetRecords extracts records array from response
func (tr *TestResponse) GetRecords() []map[string]interface{} {
	tr.T.Helper()
	if tr.JSON == nil {
		tr.T.Fatal("Response is not a JSON object")
		return nil
	}
	records, ok := tr.JSON["records"]
	if !ok {
		// Maybe it's a direct array
		if tr.JSONArray != nil {
			result := make([]map[string]interface{}, len(tr.JSONArray))
			for i, r := range tr.JSONArray {
				if m, ok := r.(map[string]interface{}); ok {
					result[i] = m
				}
			}
			return result
		}
		return nil
	}
	arr, ok := records.([]interface{})
	if !ok {
		return nil
	}
	result := make([]map[string]interface{}, len(arr))
	for i, r := range arr {
		if m, ok := r.(map[string]interface{}); ok {
			result[i] = m
		}
	}
	return result
}

// deepEqual compares two values for equality
func deepEqual(a, b interface{}) bool {
	// Handle numeric type conversions
	switch av := a.(type) {
	case float64:
		switch bv := b.(type) {
		case float64:
			return av == bv
		case int:
			return av == float64(bv)
		case int64:
			return av == float64(bv)
		}
	case int:
		switch bv := b.(type) {
		case float64:
			return float64(av) == bv
		case int:
			return av == bv
		case int64:
			return int64(av) == bv
		}
	case int64:
		switch bv := b.(type) {
		case float64:
			return float64(av) == bv
		case int:
			return av == int64(bv)
		case int64:
			return av == bv
		}
	}
	return a == b
}
