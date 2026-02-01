package attachment

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/testutil"
)

func TestDetectMimetype(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		expected string
	}{
		{"pdf", "document.pdf", "application/pdf"},
		{"doc", "file.doc", "application/msword"},
		{"docx", "file.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"xls", "data.xls", "application/vnd.ms-excel"},
		{"xlsx", "data.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{"ppt", "slides.ppt", "application/vnd.ms-powerpoint"},
		{"pptx", "slides.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		{"png", "image.png", "image/png"},
		{"jpg", "photo.jpg", "image/jpeg"},
		{"jpeg", "photo.jpeg", "image/jpeg"},
		{"gif", "anim.gif", "image/gif"},
		{"svg", "logo.svg", "image/svg+xml"},
		{"webp", "image.webp", "image/webp"},
		{"txt", "readme.txt", "text/plain"},
		{"csv", "data.csv", "text/csv"},
		{"html", "page.html", "text/html"},
		{"css", "style.css", "text/css"},
		{"js", "script.js", "application/javascript"},
		{"json", "config.json", "application/json"},
		{"xml", "data.xml", "application/xml"},
		{"zip", "archive.zip", "application/zip"},
		{"tar", "archive.tar", "application/x-tar"},
		{"gz", "archive.gz", "application/gzip"},
		{"mp3", "song.mp3", "audio/mpeg"},
		{"mp4", "video.mp4", "video/mp4"},
		{"webm", "video.webm", "video/webm"},
		{"ogg", "audio.ogg", "audio/ogg"},
		{"unknown", "file.xyz", "application/octet-stream"},
		{"no extension", "README", "application/octet-stream"},
		{"uppercase ext", "IMAGE.PNG", "image/png"},
		{"path with dirs", "/path/to/file.pdf", "application/pdf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DetectMimetype(tt.filename)
			if result != tt.expected {
				t.Errorf("DetectMimetype(%q) = %q, want %q", tt.filename, result, tt.expected)
			}
		})
	}
}

func TestGenerateAccessToken(t *testing.T) {
	t.Parallel()

	token1 := generateAccessToken()
	token2 := generateAccessToken()

	if token1 == "" {
		t.Error("generateAccessToken() returned empty string")
	}
	if token2 == "" {
		t.Error("generateAccessToken() returned empty string")
	}
	if token1 == token2 {
		t.Error("Two calls to generateAccessToken() should produce different tokens")
	}
	// Base64 URL encoding of 32 bytes = 44 chars
	if len(token1) < 40 {
		t.Errorf("Token seems too short: %d chars", len(token1))
	}
}

func TestNullString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		isNil    bool
		expected string
	}{
		{"empty string returns nil", "", true, ""},
		{"non-empty string returns value", "hello", false, "hello"},
		{"space is non-empty", " ", false, " "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := nullString(tt.input)
			if tt.isNil {
				if result != nil {
					t.Errorf("nullString(%q) = %v, want nil", tt.input, result)
				}
			} else {
				if result != tt.expected {
					t.Errorf("nullString(%q) = %v, want %q", tt.input, result, tt.expected)
				}
			}
		})
	}
}

func TestNullInt64(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    int64
		isNil    bool
		expected int64
	}{
		{"zero returns nil", 0, true, 0},
		{"positive returns value", 42, false, 42},
		{"negative returns value", -1, false, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := nullInt64(tt.input)
			if tt.isNil {
				if result != nil {
					t.Errorf("nullInt64(%d) = %v, want nil", tt.input, result)
				}
			} else {
				if result != tt.expected {
					t.Errorf("nullInt64(%d) = %v, want %d", tt.input, result, tt.expected)
				}
			}
		})
	}
}

func TestNewAttachmentService(t *testing.T) {
	t.Parallel()
	svc := NewAttachmentService(nil, "", false)
	if svc == nil {
		t.Fatal("NewAttachmentService should return non-nil")
	}
	if svc.maxFileSize != 50*1024*1024 {
		t.Errorf("Default maxFileSize = %d, want %d", svc.maxFileSize, 50*1024*1024)
	}
	if svc.useFilestore {
		t.Error("useFilestore should be false")
	}
}

func TestIntegration_CreateBinaryAttachment(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	att := &Attachment{
		Name:     fmt.Sprintf("test_file_%d.txt", time.Now().UnixNano()),
		Type:     "binary",
		Datas:    []byte("hello world"),
		Mimetype: "text/plain",
	}

	id, err := svc.Create(ctx, att)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if id <= 0 {
		t.Error("Expected positive ID")
	}

	// Clean up
	defer func() {
		_ = svc.Delete(ctx, id)
	}()

	// Verify it was created
	got, err := svc.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.Name != att.Name {
		t.Errorf("Name = %q, want %q", got.Name, att.Name)
	}
	if got.FileSize != 11 {
		t.Errorf("FileSize = %d, want 11", got.FileSize)
	}
	if got.Checksum == "" {
		t.Error("Expected non-empty checksum")
	}
}

func TestIntegration_GetByID_NotFound(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)
	_, err := svc.GetByID(ctx, 999999999)
	if err == nil {
		t.Error("Expected error for nonexistent attachment")
	}
}

func TestIntegration_GetByResource(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	resModel := fmt.Sprintf("test.model.%d", time.Now().UnixNano())
	resID := int64(42)

	att := &Attachment{
		Name:     "resource_attachment.txt",
		Type:     "binary",
		ResModel: resModel,
		ResID:    resID,
		Datas:    []byte("data"),
		Mimetype: "text/plain",
	}

	id, err := svc.Create(ctx, att)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = svc.Delete(ctx, id)
	}()

	attachments, err := svc.GetByResource(ctx, resModel, resID)
	if err != nil {
		t.Fatalf("GetByResource() error = %v", err)
	}
	if len(attachments) < 1 {
		t.Error("Expected at least 1 attachment")
	}
}

func TestIntegration_DeleteAttachment(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	att := &Attachment{
		Name:     fmt.Sprintf("delete_test_%d.txt", time.Now().UnixNano()),
		Type:     "binary",
		Datas:    []byte("to be deleted"),
		Mimetype: "text/plain",
	}

	id, err := svc.Create(ctx, att)
	if err != nil {
		t.Fatal(err)
	}

	err = svc.Delete(ctx, id)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	_, err = svc.GetByID(ctx, id)
	if err == nil {
		t.Error("Expected error when getting deleted attachment")
	}
}

func TestGetAttachmentServiceOrNil(t *testing.T) {
	// Save and restore global
	old := globalAttachmentService
	defer func() { globalAttachmentService = old }()

	globalAttachmentService = nil
	if svc := GetAttachmentServiceOrNil(); svc != nil {
		t.Error("Expected nil when not initialized")
	}

	globalAttachmentService = &AttachmentService{}
	if svc := GetAttachmentServiceOrNil(); svc == nil {
		t.Error("Expected non-nil when initialized")
	}
}

func TestIntegration_GetData(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	att := &Attachment{
		Name:     fmt.Sprintf("getdata_test_%d.txt", time.Now().UnixNano()),
		Type:     "binary",
		Datas:    []byte("get data content"),
		Mimetype: "text/plain",
	}

	id, err := svc.Create(ctx, att)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	defer func() {
		_ = svc.Delete(ctx, id)
	}()

	data, err := svc.GetData(ctx, id)
	if err != nil {
		t.Fatalf("GetData() error = %v", err)
	}
	if string(data) != "get data content" {
		t.Errorf("GetData() = %q, want %q", string(data), "get data content")
	}
}

func TestIntegration_GetData_NotFound(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	_, err := svc.GetData(ctx, 999999999)
	if err == nil {
		t.Error("Expected error for nonexistent attachment")
	}
}

func TestIntegration_CreateFromReader(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)

	reader := strings.NewReader("reader content here")
	name := fmt.Sprintf("reader_test_%d.pdf", time.Now().UnixNano())

	id, err := svc.CreateFromReader(ctx, name, reader, "test.model", 42)
	if err != nil {
		t.Fatalf("CreateFromReader() error = %v", err)
	}
	defer func() {
		_ = svc.Delete(ctx, id)
	}()

	got, err := svc.GetByID(ctx, id)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.Name != name {
		t.Errorf("Name = %q, want %q", got.Name, name)
	}
	if got.Mimetype != "application/pdf" {
		t.Errorf("Mimetype = %q, want 'application/pdf'", got.Mimetype)
	}
	if got.ResModel != "test.model" {
		t.Errorf("ResModel = %q, want 'test.model'", got.ResModel)
	}
	if got.ResID != 42 {
		t.Errorf("ResID = %d, want 42", got.ResID)
	}
}

func TestIntegration_FileSizeLimit(t *testing.T) {
	t.Parallel()
	pool := testutil.SharedTestDB(t)
	ctx := context.Background()

	svc := NewAttachmentService(pool, "", false)
	svc.maxFileSize = 10 // 10 bytes limit

	att := &Attachment{
		Name:     fmt.Sprintf("big_file_%d.txt", time.Now().UnixNano()),
		Type:     "binary",
		Datas:    []byte("this is definitely more than 10 bytes"),
		Mimetype: "text/plain",
	}

	_, err := svc.Create(ctx, att)
	if err == nil {
		t.Error("Expected error for file exceeding size limit")
	}
}

func TestNewAttachmentService_WithFilestore(t *testing.T) {
	t.Parallel()
	svc := NewAttachmentService(nil, "/tmp/test_filestore", true)
	if svc == nil {
		t.Fatal("NewAttachmentService should return non-nil")
	}
	if !svc.useFilestore {
		t.Error("useFilestore should be true")
	}
}

func TestInitAttachmentService(t *testing.T) {
	old := globalAttachmentService
	defer func() { globalAttachmentService = old }()

	InitAttachmentService(nil, "", false)
	if globalAttachmentService == nil {
		t.Error("Expected globalAttachmentService to be set")
	}
}

func TestGetAttachmentService_Panic(t *testing.T) {
	old := globalAttachmentService
	defer func() { globalAttachmentService = old }()

	globalAttachmentService = nil
	defer func() {
		if r := recover(); r == nil {
			t.Error("Expected panic when globalAttachmentService is nil")
		}
	}()
	GetAttachmentService()
}
