package rest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

func TestGetWorkflow_ModelNotFound(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/nonexistent.model", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}

	// Just verify we got a 404 - the error format may vary
	_ = json.Unmarshal // used in other tests
}

func TestGetAvailableTransitions_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/abc/transitions", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestExecuteTransition_MissingToState(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	body := `{}`
	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/1/execute",
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestGetWorkflowHistory_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/res.partner/notanumber/history", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

func TestGetWorkflow_NoWorkflowDefined(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	// res.partner likely doesn't have a workflow defined
	req := httptest.NewRequest("GET", "/api/v1/workflow/res.partner", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	// Should return 200 with workflow: null
	if w.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to parse response: %v", err)
	}
	if response["model"] != "res.partner" {
		t.Errorf("Expected model 'res.partner', got %v", response["model"])
	}
}

func TestGetWorkflowHistory_ModelNotFound(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	req := httptest.NewRequest("GET", "/api/v1/workflow/nonexistent.model/1/history", nil)
	req.Header.Set("Authorization", "Bearer admin")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404, got %d", w.Code)
	}
}

func TestExecuteTransition_InvalidID(t *testing.T) {
	t.Parallel()
	router, _ := setupTestRouter(t)

	body := `{"to_state": "confirmed"}`
	req := httptest.NewRequest("POST", "/api/v1/workflow/res.partner/xyz/execute",
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer admin")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected 400, got %d", w.Code)
	}
}

// workflowE2EFixture is a configured draft -> done workflow on a scratch model,
// driven through the REST router exactly as an API client would drive it.
type workflowE2EFixture struct {
	router    *Router
	pool      *db.Pool
	modelName string
	table     string
	recordID  int64
	// token is a numeric Bearer token for an existing res_users row. The
	// engine stamps that id on ir_workflow_history.user_id, whose foreign key
	// the test schema mirrors; "admin" (uid 1) has no row in this database.
	token string
}

// seedWorkflowE2E builds a scratch model plus a real ir_workflow configuration
// whose single draft -> done transition carries the given update_fields effect,
// and registers cleanup that deletes every row it creates.
func seedWorkflowE2E(t *testing.T, effect string) workflowE2EFixture {
	t.Helper()
	router, pool := setupTestRouter(t)
	ctx := context.Background()

	table := fmt.Sprintf("test_wf_rest_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, fmt.Sprintf(`
		CREATE TABLE %s (
			id SERIAL PRIMARY KEY,
			name TEXT,
			state TEXT,
			note TEXT,
			stage TEXT,
			create_date TIMESTAMP DEFAULT NOW(),
			write_date TIMESTAMP DEFAULT NOW(),
			create_uid INTEGER,
			write_uid INTEGER
		)`, table)); err != nil {
		t.Skipf("Skipping: cannot create a scratch table: %v", err)
	}
	t.Cleanup(func() { pool.Exec(context.Background(), "DROP TABLE IF EXISTS "+table) })

	modelName := fmt.Sprintf("test.wf.rest.%d", time.Now().UnixNano())
	fields := map[string]*registry.Field{
		"id":    registry.NewField("id", "integer", "ID", false, true, true, "", "", "", "", nil),
		"name":  registry.NewField("name", "char", "Name", false, false, true, "", "", "", "", nil),
		"state": registry.NewField("state", "selection", "State", false, false, true, "", "", "", "", nil).SetSelection("draft", "Draft", "done", "Done"),
		"note":  registry.NewField("note", "char", "Note", false, false, true, "", "", "", "", nil),
		"stage": registry.NewField("stage", "selection", "Stage", false, false, true, "", "", "", "", nil).SetSelection("draft", "Draft", "done", "Done"),
	}
	if err := router.registry.Register(registry.NewModel(modelName, table, "REST Workflow E2E", "", fields)); err != nil {
		t.Fatalf("failed to register %s: %v", modelName, err)
	}

	var recordID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf(
		"INSERT INTO %s (name, state, note, stage) VALUES ('record', 'draft', 'before', 'draft') RETURNING id",
		table,
	)).Scan(&recordID); err != nil {
		t.Fatalf("failed to insert the record: %v", err)
	}

	var wfID, draftID, doneID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow (name, model, state_field, active)
		VALUES ('REST E2E WF', $1, 'state', true) RETURNING id
	`, modelName).Scan(&wfID); err != nil {
		t.Fatalf("failed to create the workflow: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		pool.Exec(c, "DELETE FROM ir_workflow_history WHERE workflow_id = $1", wfID)
		pool.Exec(c, "DELETE FROM ir_workflow_transition WHERE workflow_id = $1", wfID)
		pool.Exec(c, "DELETE FROM ir_workflow_state WHERE workflow_id = $1", wfID)
		pool.Exec(c, "DELETE FROM ir_workflow WHERE id = $1", wfID)
	})
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'draft', 'Draft', 10, true, false, false) RETURNING id
	`, wfID).Scan(&draftID); err != nil {
		t.Fatalf("failed to create the draft state: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal, fold)
		VALUES ($1, 'done', 'Done', 20, false, true, false) RETURNING id
	`, wfID).Scan(&doneID); err != nil {
		t.Fatalf("failed to create the done state: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO ir_workflow_transition (workflow_id, name, from_state_id, to_state_id, action_type, action_data, sequence, active)
		VALUES ($1, 'Finish', $2, $3, 'update_fields', $4, 10, true)
	`, wfID, draftID, doneID, effect); err != nil {
		t.Fatalf("failed to create the transition: %v", err)
	}

	var userID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM res_users ORDER BY id LIMIT 1").Scan(&userID); err != nil {
		t.Fatalf("failed to find a user for the workflow history foreign key: %v", err)
	}

	return workflowE2EFixture{
		router:    router,
		pool:      pool,
		modelName: modelName,
		table:     table,
		recordID:  recordID,
		token:     strconv.FormatInt(userID, 10),
	}
}

// execute drives POST /api/v1/workflow/<model>/<id>/execute through the router.
func (f workflowE2EFixture) execute(t *testing.T, toState string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"to_state": %q}`, toState)
	req := httptest.NewRequest("POST",
		fmt.Sprintf("/api/v1/workflow/%s/%d/execute", f.modelName, f.recordID),
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.router.engine.ServeHTTP(w, req)
	return w
}

// readRecord reads the state_write column, the success effect's field and the
// failure effect's field.
func (f workflowE2EFixture) readRecord(t *testing.T) (state, note, stage string) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(),
		fmt.Sprintf("SELECT state, note, stage FROM %s WHERE id = $1", f.table), f.recordID,
	).Scan(&state, &note, &stage); err != nil {
		t.Fatalf("failed to read the record: %v", err)
	}
	return state, note, stage
}

func (f workflowE2EFixture) historyCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := f.pool.QueryRow(context.Background(), `
		SELECT COUNT(*) FROM ir_workflow_history WHERE model = $1 AND record_id = $2`,
		f.modelName, f.recordID).Scan(&count); err != nil {
		t.Fatalf("failed to count workflow history: %v", err)
	}
	return count
}

// The row's criterion asks for end-to-end evidence through a configured
// transition. godo has no workflow UI, so the REST execute endpoint is the
// outermost surface an operator (or the future UI) drives; this test seeds the
// ir_workflow configuration the way an operator would and posts to it.
func TestExecuteTransition_EndToEnd_MovesStateAndEffect(t *testing.T) {
	f := seedWorkflowE2E(t, `{"note": "effect-applied"}`)

	w := f.execute(t, "done")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from execute, got %d: %s", w.Code, w.Body.String())
	}

	state, note, _ := f.readRecord(t)
	if state != "done" {
		t.Errorf("state = %q after execute, want %q", state, "done")
	}
	if note != "effect-applied" {
		t.Errorf("note = %q after execute, want %q; the update_fields effect did not run", note, "effect-applied")
	}
	if count := f.historyCount(t); count != 1 {
		t.Errorf("history has %d rows after execute, want 1", count)
	}
}

// The same path with an effect that fails: the HTTP call must report the error
// and the transaction must leave the state, the effect's field and the history
// table exactly as they were.
func TestExecuteTransition_EndToEnd_RollsBackOnEffectFailure(t *testing.T) {
	f := seedWorkflowE2E(t, `{"stage": "archived"}`)

	w := f.execute(t, "done")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 from execute with a failing effect, got %d: %s", w.Code, w.Body.String())
	}

	state, note, stage := f.readRecord(t)
	if state != "draft" {
		t.Errorf("state = %q after a failed effect, want %q; the state write was not rolled back", state, "draft")
	}
	if stage != "draft" {
		t.Errorf("stage = %q after a failed effect, want %q; the effect partially applied", stage, "draft")
	}
	if note != "before" {
		t.Errorf("note = %q after a failed effect, want %q; an unrelated field moved", note, "before")
	}
	if count := f.historyCount(t); count != 0 {
		t.Errorf("history has %d rows after a failed effect, want 0; the transition was recorded despite failing", count)
	}
}
