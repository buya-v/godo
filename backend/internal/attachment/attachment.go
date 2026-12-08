package attachment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"

	"github.com/rs/zerolog/log"
)

// AttachmentService manages file attachments
type AttachmentService struct {
	dbPool        *db.Pool
	filestorePath string
	useFilestore  bool
	maxFileSize   int64 // Maximum file size in bytes (0 = unlimited)
}

// Attachment represents a file attachment
type Attachment struct {
	ID             int64
	Name           string
	Type           string // "binary" or "url"
	ResModel       string
	ResID          int64
	ResField       string
	Datas          []byte
	URL            string
	StoreFname     string
	FileSize       int64
	Mimetype       string
	Checksum       string
	Description    string
	OrganisationID *int64
	Public         bool
	AccessToken    string
	// CreateUID is the user who created the attachment (0 = unknown). It is
	// the owner of a parentless attachment (no res_id): the REST handlers let
	// only that user (or a superuser) read or delete one.
	CreateUID int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewAttachmentService creates a new attachment service
func NewAttachmentService(dbPool *db.Pool, filestorePath string, useFilestore bool) *AttachmentService {
	// Create filestore directory if it doesn't exist
	if useFilestore && filestorePath != "" {
		if err := os.MkdirAll(filestorePath, 0755); err != nil {
			log.Warn().Err(err).Str("path", filestorePath).Msg("Failed to create filestore directory")
		}
	}

	return &AttachmentService{
		dbPool:        dbPool,
		filestorePath: filestorePath,
		useFilestore:  useFilestore,
		maxFileSize:   50 * 1024 * 1024, // 50MB default
	}
}

// Create creates a new attachment
func (s *AttachmentService) Create(ctx context.Context, att *Attachment) (int64, error) {
	// Generate the share token of a private attachment first, so a failure
	// leaves nothing behind (no filestore file, no row).
	if !att.Public && att.AccessToken == "" {
		token, err := newAccessToken()
		if err != nil {
			return 0, err
		}
		att.AccessToken = token
	}

	// Calculate checksum for binary attachments
	if att.Type == "binary" && len(att.Datas) > 0 {
		hash := sha256.Sum256(att.Datas)
		att.Checksum = hex.EncodeToString(hash[:])
		att.FileSize = int64(len(att.Datas))

		// Check file size
		if s.maxFileSize > 0 && att.FileSize > s.maxFileSize {
			return 0, fmt.Errorf("file size exceeds maximum allowed (%d bytes)", s.maxFileSize)
		}

		// Check for duplicate by checksum
		existingID, err := s.findByChecksum(ctx, att.Checksum)
		if err == nil && existingID > 0 {
			// File with same content already exists, reuse it
			existing, err := s.GetByID(ctx, existingID)
			if err == nil && existing.StoreFname != "" {
				att.StoreFname = existing.StoreFname
				att.Datas = nil // Don't store duplicate data
			}
		}

		// Store in filestore if enabled and not already stored
		if s.useFilestore && att.StoreFname == "" {
			storeFname, err := s.storeFile(att.Datas, att.Checksum)
			if err != nil {
				log.Warn().Err(err).Msg("Failed to store file in filestore, falling back to database")
			} else {
				att.StoreFname = storeFname
				att.Datas = nil // Clear data as it's stored in filestore
			}
		}
	}

	// Set defaults
	if att.Type == "" {
		att.Type = "binary"
	}
	if att.Mimetype == "" {
		att.Mimetype = "application/octet-stream"
	}

	var id int64
	err := s.dbPool.QueryRow(ctx, `
		INSERT INTO ir_attachment (
			name, type, res_model, res_id, res_field, datas, url, store_fname,
			file_size, mimetype, checksum, description, company_id, public,
			access_token, create_uid, write_uid, create_date, write_date
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $16, NOW(), NOW()
		) RETURNING id
	`,
		att.Name, att.Type, nullString(att.ResModel), nullInt64(att.ResID), nullString(att.ResField),
		att.Datas, nullString(att.URL), nullString(att.StoreFname), att.FileSize,
		att.Mimetype, nullString(att.Checksum), nullString(att.Description),
		att.OrganisationID, att.Public, nullString(att.AccessToken), nullInt64(att.CreateUID),
	).Scan(&id)

	if err != nil {
		return 0, fmt.Errorf("failed to create attachment: %w", err)
	}

	log.Info().
		Int64("id", id).
		Str("name", att.Name).
		Int64("size", att.FileSize).
		Msg("Attachment created")

	return id, nil
}

// GetByID retrieves an attachment by ID
func (s *AttachmentService) GetByID(ctx context.Context, id int64) (*Attachment, error) {
	var att Attachment
	var resModel, resField, url, storeFname, checksum, description, accessToken *string
	var resID, companyID, createUID *int64

	err := s.dbPool.QueryRow(ctx, `
		SELECT id, name, type, res_model, res_id, res_field, datas, url, store_fname,
		       file_size, mimetype, checksum, description, company_id, public,
		       access_token, create_uid, create_date, write_date
		FROM ir_attachment
		WHERE id = $1
	`, id).Scan(
		&att.ID, &att.Name, &att.Type, &resModel, &resID, &resField, &att.Datas,
		&url, &storeFname, &att.FileSize, &att.Mimetype, &checksum, &description,
		&companyID, &att.Public, &accessToken, &createUID, &att.CreatedAt, &att.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("attachment not found: %w", err)
	}

	// Set optional fields
	if resModel != nil {
		att.ResModel = *resModel
	}
	if resID != nil {
		att.ResID = *resID
	}
	if resField != nil {
		att.ResField = *resField
	}
	if url != nil {
		att.URL = *url
	}
	if storeFname != nil {
		att.StoreFname = *storeFname
	}
	if checksum != nil {
		att.Checksum = *checksum
	}
	if description != nil {
		att.Description = *description
	}
	if companyID != nil {
		att.OrganisationID = companyID
	}
	if accessToken != nil {
		att.AccessToken = *accessToken
	}
	if createUID != nil {
		att.CreateUID = *createUID
	}

	return &att, nil
}

// GetData retrieves attachment file data (from filestore or database)
func (s *AttachmentService) GetData(ctx context.Context, id int64) ([]byte, error) {
	att, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// If data is in database
	if len(att.Datas) > 0 {
		return att.Datas, nil
	}

	// If stored in filestore
	if att.StoreFname != "" {
		return s.readFile(att.StoreFname)
	}

	return nil, fmt.Errorf("no data available for attachment %d", id)
}

// GetByResource retrieves attachments for a specific record
func (s *AttachmentService) GetByResource(ctx context.Context, resModel string, resID int64) ([]Attachment, error) {
	rows, err := s.dbPool.Query(ctx, `
		SELECT id, name, type, res_model, res_id, res_field, file_size, mimetype,
		       description, public, create_date, write_date
		FROM ir_attachment
		WHERE res_model = $1 AND res_id = $2
		ORDER BY create_date DESC
	`, resModel, resID)
	if err != nil {
		return nil, fmt.Errorf("failed to get attachments: %w", err)
	}
	defer rows.Close()

	var attachments []Attachment
	for rows.Next() {
		var att Attachment
		var resModel, resField, description *string
		var resID *int64

		if err := rows.Scan(
			&att.ID, &att.Name, &att.Type, &resModel, &resID, &resField,
			&att.FileSize, &att.Mimetype, &description, &att.Public,
			&att.CreatedAt, &att.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan attachment: %w", err)
		}

		if resModel != nil {
			att.ResModel = *resModel
		}
		if resID != nil {
			att.ResID = *resID
		}
		if resField != nil {
			att.ResField = *resField
		}
		if description != nil {
			att.Description = *description
		}

		attachments = append(attachments, att)
	}

	return attachments, nil
}

// Delete deletes an attachment
func (s *AttachmentService) Delete(ctx context.Context, id int64) error {
	att, err := s.GetByID(ctx, id)
	if err != nil {
		return err
	}

	// Delete database record
	result, err := s.dbPool.Exec(ctx, "DELETE FROM ir_attachment WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("failed to delete attachment: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("attachment not found")
	}

	// Check if filestore file is still used by other attachments
	if att.StoreFname != "" {
		var count int
		err := s.dbPool.QueryRow(ctx,
			"SELECT COUNT(*) FROM ir_attachment WHERE store_fname = $1",
			att.StoreFname,
		).Scan(&count)
		if err == nil && count == 0 {
			// No other attachments use this file, delete it
			if err := s.deleteFile(att.StoreFname); err != nil {
				log.Warn().Err(err).Str("file", att.StoreFname).Msg("Failed to delete filestore file")
			}
		}
	}

	log.Info().Int64("id", id).Msg("Attachment deleted")
	return nil
}

// storeFile stores file data in the filestore directory
func (s *AttachmentService) storeFile(data []byte, checksum string) (string, error) {
	if s.filestorePath == "" {
		return "", fmt.Errorf("filestore path not configured")
	}

	// Create subdirectory based on checksum (first 2 chars for distribution)
	subdir := checksum[:2]
	dirPath := filepath.Join(s.filestorePath, subdir)
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return "", fmt.Errorf("failed to create filestore subdirectory: %w", err)
	}

	// Use checksum as filename
	filename := checksum
	filePath := filepath.Join(dirPath, filename)

	// Write file
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	// Return relative path
	return filepath.Join(subdir, filename), nil
}

// readFile reads file data from the filestore
func (s *AttachmentService) readFile(storeFname string) ([]byte, error) {
	if s.filestorePath == "" {
		return nil, fmt.Errorf("filestore path not configured")
	}

	filePath := filepath.Join(s.filestorePath, storeFname)
	return os.ReadFile(filePath)
}

// deleteFile deletes a file from the filestore
func (s *AttachmentService) deleteFile(storeFname string) error {
	if s.filestorePath == "" {
		return nil
	}

	filePath := filepath.Join(s.filestorePath, storeFname)
	return os.Remove(filePath)
}

// findByChecksum finds an attachment by its checksum
func (s *AttachmentService) findByChecksum(ctx context.Context, checksum string) (int64, error) {
	var id int64
	err := s.dbPool.QueryRow(ctx,
		"SELECT id FROM ir_attachment WHERE checksum = $1 LIMIT 1",
		checksum,
	).Scan(&id)
	return id, err
}

// Helper functions

// tokenRandom is the entropy source for share tokens; a variable so a test can
// make it fail.
var tokenRandom io.Reader = rand.Reader

// newAccessToken returns a 256-bit random share token. A share token is a
// bearer credential, so when the entropy source fails it returns an error and
// no token: there is no guessable fallback.
func newAccessToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := io.ReadFull(tokenRandom, buf); err != nil {
		return "", fmt.Errorf("failed to generate access token: %w", err)
	}
	return base64.URLEncoding.EncodeToString(buf), nil
}

// generateAccessToken is newAccessToken for callers that only want the token;
// it returns "" (never a guessable value) when the entropy source fails.
func generateAccessToken() string {
	token, err := newAccessToken()
	if err != nil {
		return ""
	}
	return token
}

func nullString(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func nullInt64(i int64) interface{} {
	if i == 0 {
		return nil
	}
	return i
}

// DetectMimetype detects mimetype from filename
func DetectMimetype(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	mimetypes := map[string]string{
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".xls":  "application/vnd.ms-excel",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".ppt":  "application/vnd.ms-powerpoint",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".gif":  "image/gif",
		".svg":  "image/svg+xml",
		".webp": "image/webp",
		".txt":  "text/plain",
		".csv":  "text/csv",
		".html": "text/html",
		".css":  "text/css",
		".js":   "application/javascript",
		".json": "application/json",
		".xml":  "application/xml",
		".zip":  "application/zip",
		".tar":  "application/x-tar",
		".gz":   "application/gzip",
		".mp3":  "audio/mpeg",
		".mp4":  "video/mp4",
		".webm": "video/webm",
		".ogg":  "audio/ogg",
	}

	if mime, ok := mimetypes[ext]; ok {
		return mime
	}
	return "application/octet-stream"
}

// Global attachment service
var globalAttachmentService *AttachmentService

// InitAttachmentService initializes the global attachment service
func InitAttachmentService(dbPool *db.Pool, filestorePath string, useFilestore bool) {
	globalAttachmentService = NewAttachmentService(dbPool, filestorePath, useFilestore)
}

// GetAttachmentService returns the global attachment service
func GetAttachmentService() *AttachmentService {
	if globalAttachmentService == nil {
		panic("attachment service not initialized")
	}
	return globalAttachmentService
}

// GetAttachmentServiceOrNil returns the global attachment service or nil
func GetAttachmentServiceOrNil() *AttachmentService {
	return globalAttachmentService
}

// CreateFromReader creates an attachment from an io.Reader
func (s *AttachmentService) CreateFromReader(ctx context.Context, name string, reader io.Reader, resModel string, resID int64) (int64, error) {
	data, err := io.ReadAll(reader)
	if err != nil {
		return 0, fmt.Errorf("failed to read data: %w", err)
	}

	att := &Attachment{
		Name:     name,
		Type:     "binary",
		ResModel: resModel,
		ResID:    resID,
		Datas:    data,
		Mimetype: DetectMimetype(name),
	}

	return s.Create(ctx, att)
}
