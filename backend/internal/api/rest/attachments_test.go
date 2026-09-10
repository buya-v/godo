package rest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/buya-v/godo/internal/attachment"
)

func TestAttachments(t *testing.T) {
	t.Parallel()
	router, pool := setupTestRouter(t)

	// Initialize attachment service
	attachment.InitAttachmentService(pool, t.TempDir(), true)

	// Create test model table for ir_attachment if not exists
	ctx := context.Background()
	_, _ = pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS ir_attachment (
			id SERIAL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			type VARCHAR(20) DEFAULT 'binary',
			res_model VARCHAR(255),
			res_id INTEGER,
			res_field VARCHAR(255),
			datas BYTEA,
			url TEXT,
			store_fname VARCHAR(255),
			file_size INTEGER DEFAULT 0,
			mimetype VARCHAR(255),
			checksum VARCHAR(255),
			description TEXT,
			company_id INTEGER,
			public BOOLEAN DEFAULT FALSE,
			access_token VARCHAR(255),
			active BOOLEAN DEFAULT TRUE,
			create_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			write_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)
	`)

	// Test UploadModelAttachment (JSON)
	testData := "Hello World"
	encodedData := base64.StdEncoding.EncodeToString([]byte(testData))
	reqBody := map[string]interface{}{
		"name":  "test.txt",
		"datas": encodedData,
	}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest("POST", "/api/v1/res.users/1/attachments", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("UploadModelAttachment: Expected status 201, got %d. Body: %s", w.Code, w.Body.String())
	}

	var uploadResp struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(w.Body.Bytes(), &uploadResp)
	attachmentID := uploadResp.ID

	// Test ListModelAttachments
	req = httptest.NewRequest("GET", "/api/v1/res.users/1/attachments", nil)
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ListModelAttachments: Expected status 200, got %d", w.Code)
	}

	// Test GetAttachment
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/attachments/%d", attachmentID), nil)
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GetAttachment: Expected status 200, got %d", w.Code)
	}

	// Test DownloadAttachment
	req = httptest.NewRequest("GET", fmt.Sprintf("/api/v1/attachments/%d/download", attachmentID), nil)
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DownloadAttachment: Expected status 200, got %d", w.Code)
	}
	if w.Body.String() != testData {
		t.Errorf("Expected content '%s', got '%s'", testData, w.Body.String())
	}

	// Test DeleteAttachment
	req = httptest.NewRequest("DELETE", fmt.Sprintf("/api/v1/attachments/%d", attachmentID), nil)
	w = httptest.NewRecorder()
	router.engine.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("DeleteAttachment: Expected status 200, got %d", w.Code)
	}
}
