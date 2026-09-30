package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// FunctionalTestContext provides context for functional tests
type FunctionalTestContext struct {
	DBPool         *db.Pool
	Registry       *registry.Registry
	Server         *httptest.Server
	LogCapture     *LogCapture
	ServerLogs     *ServerLogCapture
	HTTPClient     *http.Client
	BaseURL        string
	AuthToken      string
	UserID         int64
	OrganisationID int64
}

// SetupFunctionalTest sets up a complete functional test environment
func SetupFunctionalTest(t *testing.T) *FunctionalTestContext {
	t.Helper()

	ctx := context.Background()

	// Setup database
	dbPool := SharedTestDB(t)

	// Setup registry
	reg := SetupTestRegistry(t)

	// Setup log capture
	logCapture := NewLogCapture()
	logCapture.Start()

	// Setup server log capture
	serverLogs := NewServerLogCapture("godo-backend")

	// Create HTTP client
	httpClient := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
		},
	}

	// Create test context (without server for now - will be set up if needed)
	testCtx := &FunctionalTestContext{
		DBPool:     dbPool,
		Registry:   reg,
		LogCapture: logCapture,
		ServerLogs: serverLogs,
		HTTPClient: httpClient,
		BaseURL:    "http://localhost:8081/api/v1", // Will be updated if test server is created
	}

	// Create test user and get auth token
	userID, token, err := testCtx.createTestUser(ctx, t)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}
	testCtx.UserID = userID
	testCtx.AuthToken = token

	// Create test company
	companyID, err := testCtx.createTestCompany(ctx, t)
	if err != nil {
		t.Fatalf("Failed to create test company: %v", err)
	}
	testCtx.OrganisationID = companyID

	return testCtx
}

// Cleanup cleans up the functional test context
func (ftc *FunctionalTestContext) Cleanup(t *testing.T) {
	t.Helper()

	if ftc.Server != nil {
		ftc.Server.Close()
	}

	if ftc.LogCapture != nil {
		ftc.LogCapture.Stop()
	}

	// SharedTestDB pool is not closed here; it is reused across tests
}

// createTestUser creates a test user and returns ID and auth token
func (ftc *FunctionalTestContext) createTestUser(ctx context.Context, t *testing.T) (int64, string, error) {
	t.Helper()

	// Create user in database
	var userID int64
	err := ftc.DBPool.QueryRow(ctx, `
		INSERT INTO res_users (name, login, email, password, active, is_superuser)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`, "Test User", fmt.Sprintf("test_%d", time.Now().Unix()), "test@example.com", "hashed_password", true, true).Scan(&userID)

	if err != nil {
		return 0, "", fmt.Errorf("failed to create test user: %w", err)
	}

	// For functional tests, we'll use a simple token
	// In real implementation, this would use JWT
	token := fmt.Sprintf("test_token_%d", userID)

	return userID, token, nil
}

// createTestCompany creates a test company
func (ftc *FunctionalTestContext) createTestCompany(ctx context.Context, t *testing.T) (int64, error) {
	t.Helper()

	var companyID int64
	err := ftc.DBPool.QueryRow(ctx, `
		INSERT INTO res_company (name, email, active)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test Company", "company@example.com", true).Scan(&companyID)

	if err != nil {
		return 0, fmt.Errorf("failed to create test company: %w", err)
	}

	return companyID, nil
}

// MakeRequest makes an HTTP request with authentication
func (ftc *FunctionalTestContext) MakeRequest(method, endpoint string, body interface{}) (*http.Response, error) {
	var reqBody []byte
	var err error

	if body != nil {
		reqBody, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
	}

	url := ftc.BaseURL + endpoint
	var bodyReader io.Reader
	if reqBody != nil {
		bodyReader = bytes.NewReader(reqBody)
	}
	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if ftc.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+ftc.AuthToken)
	}

	if ftc.OrganisationID > 0 {
		req.URL.Query().Add("company_id", fmt.Sprintf("%d", ftc.OrganisationID))
	}

	return ftc.HTTPClient.Do(req)
}

// AssertResponseStatus asserts the response status code
func (ftc *FunctionalTestContext) AssertResponseStatus(t *testing.T, resp *http.Response, expectedStatus int) {
	t.Helper()
	if resp.StatusCode != expectedStatus {
		body := ftc.readResponseBody(resp)
		t.Errorf("Expected status %d, got %d. Response: %s", expectedStatus, resp.StatusCode, body)
		ftc.LogCapture.PrintLogs(t)
	}
}

// AssertResponseJSON asserts the response is valid JSON
func (ftc *FunctionalTestContext) AssertResponseJSON(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	var data map[string]interface{}
	body := ftc.readResponseBody(resp)
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Errorf("Response is not valid JSON: %v. Body: %s", err, body)
		ftc.LogCapture.PrintLogs(t)
		return nil
	}
	return data
}

// readResponseBody reads the response body
func (ftc *FunctionalTestContext) readResponseBody(resp *http.Response) string {
	if resp.Body == nil {
		return ""
	}
	defer resp.Body.Close()

	var buf []byte
	buf = make([]byte, 1024)
	n, _ := resp.Body.Read(buf)
	return string(buf[:n])
}

// CaptureServerLogs captures server logs from Docker container
func (ftc *FunctionalTestContext) CaptureServerLogs(ctx context.Context, since time.Duration) error {
	// This would use docker exec or API to get logs
	// For now, it's a placeholder
	return nil
}

// ReviewLogs prints all captured logs for review
func (ftc *FunctionalTestContext) ReviewLogs(t *testing.T) {
	t.Helper()

	t.Log("=== Functional Test Log Review ===")

	// Print application logs
	if ftc.LogCapture != nil {
		t.Log("--- Application Logs ---")
		ftc.LogCapture.PrintLogs(t)
	}

	// Print server logs
	if ftc.ServerLogs != nil {
		t.Log("--- Server Logs ---")
		ftc.ServerLogs.PrintLogs(t)
	}

	t.Log("=== End Log Review ===")
}

// ReviewErrors prints only error logs
func (ftc *FunctionalTestContext) ReviewErrors(t *testing.T) {
	t.Helper()

	if ftc.LogCapture == nil {
		return
	}

	errors := ftc.LogCapture.GetErrors()
	if len(errors) == 0 {
		t.Log("No errors found in logs")
		return
	}

	t.Log("=== Error Review ===")
	ftc.LogCapture.PrintErrors(t)
	t.Log("=== End Error Review ===")
}
