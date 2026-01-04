package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

// mockSessionStore is a mock implementation of SessionStore for testing
type mockSessionStore struct {
	sessions map[string]*Session
	getErr   error
	setErr   error
	delErr   error
}

func newMockSessionStore() *mockSessionStore {
	return &mockSessionStore{
		sessions: make(map[string]*Session),
	}
}

func (m *mockSessionStore) Get(ctx context.Context, sessionID string) (*Session, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	session, ok := m.sessions[sessionID]
	if !ok {
		return nil, errors.New("session not found")
	}
	return session, nil
}

func (m *mockSessionStore) Set(ctx context.Context, session *Session) error {
	if m.setErr != nil {
		return m.setErr
	}
	m.sessions[session.ID] = session
	return nil
}

func (m *mockSessionStore) Delete(ctx context.Context, sessionID string) error {
	if m.delErr != nil {
		return m.delErr
	}
	delete(m.sessions, sessionID)
	return nil
}

func TestNewSessionManager(t *testing.T) {
	store := newMockSessionStore()
	ttl := 24 * time.Hour

	sm := NewSessionManager(store, ttl)

	if sm == nil {
		t.Error("expected non-nil session manager")
	}
	if sm.store != store {
		t.Error("expected store to be set")
	}
	if sm.defaultTTL != ttl {
		t.Errorf("expected TTL %v, got %v", ttl, sm.defaultTTL)
	}
}

func TestSessionManager_CreateSession(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	session, err := sm.CreateSession(ctx, 123)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected non-nil session")
	}
	if session.UserID != 123 {
		t.Errorf("expected UserID 123, got %d", session.UserID)
	}
	if session.ID == "" {
		t.Error("expected session ID to be generated")
	}
	if session.Data == nil {
		t.Error("expected Data map to be initialized")
	}
	if session.ExpiresAt.Before(session.CreatedAt) {
		t.Error("ExpiresAt should be after CreatedAt")
	}

	// Verify session was stored
	if _, ok := store.sessions[session.ID]; !ok {
		t.Error("session should be stored in store")
	}
}

func TestSessionManager_CreateSession_StoreError(t *testing.T) {
	store := newMockSessionStore()
	store.setErr = errors.New("storage error")
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	session, err := sm.CreateSession(ctx, 123)
	if err == nil {
		t.Error("expected error")
	}
	if session != nil {
		t.Error("expected nil session on error")
	}
}

func TestSessionManager_GetSession(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	// Create a session first
	created, _ := sm.CreateSession(ctx, 123)

	// Retrieve it
	session, err := sm.GetSession(ctx, created.ID)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected non-nil session")
	}
	if session.ID != created.ID {
		t.Errorf("expected ID %s, got %s", created.ID, session.ID)
	}
	if session.UserID != 123 {
		t.Errorf("expected UserID 123, got %d", session.UserID)
	}
}

func TestSessionManager_GetSession_NotFound(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	session, err := sm.GetSession(ctx, "nonexistent")
	if err == nil {
		t.Error("expected error for non-existent session")
	}
	if session != nil {
		t.Error("expected nil session")
	}
}

func TestSessionManager_GetSession_Expired(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	// Create an expired session manually
	expiredSession := &Session{
		ID:        "expired-session",
		UserID:    123,
		CreatedAt: time.Now().Add(-2 * time.Hour),
		ExpiresAt: time.Now().Add(-1 * time.Hour), // Expired 1 hour ago
		Data:      make(map[string]interface{}),
	}
	store.sessions[expiredSession.ID] = expiredSession

	session, err := sm.GetSession(ctx, "expired-session")
	if err != ErrSessionExpired {
		t.Errorf("expected ErrSessionExpired, got %v", err)
	}
	if session != nil {
		t.Error("expected nil session for expired session")
	}

	// Verify expired session was deleted
	if _, ok := store.sessions["expired-session"]; ok {
		t.Error("expired session should be deleted from store")
	}
}

func TestSessionManager_DeleteSession(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	// Create a session first
	created, _ := sm.CreateSession(ctx, 123)

	// Delete it
	err := sm.DeleteSession(ctx, created.ID)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify it's gone
	if _, ok := store.sessions[created.ID]; ok {
		t.Error("session should be deleted from store")
	}
}

func TestSessionManager_DeleteSession_Error(t *testing.T) {
	store := newMockSessionStore()
	store.delErr = errors.New("delete error")
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	err := sm.DeleteSession(ctx, "some-session")
	if err == nil {
		t.Error("expected error")
	}
}

func TestSessionManager_RefreshSession(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	// Create a session
	created, _ := sm.CreateSession(ctx, 123)
	originalExpiry := created.ExpiresAt

	// Wait a bit and refresh
	time.Sleep(10 * time.Millisecond)

	err := sm.RefreshSession(ctx, created.ID)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	// Verify expiration was updated
	refreshed, _ := sm.GetSession(ctx, created.ID)
	if !refreshed.ExpiresAt.After(originalExpiry) {
		t.Error("ExpiresAt should be updated after refresh")
	}
}

func TestSessionManager_RefreshSession_NotFound(t *testing.T) {
	store := newMockSessionStore()
	sm := NewSessionManager(store, time.Hour)
	ctx := context.Background()

	err := sm.RefreshSession(ctx, "nonexistent")
	if err == nil {
		t.Error("expected error for non-existent session")
	}
}

func TestGenerateSessionID(t *testing.T) {
	// Generate multiple session IDs and verify uniqueness
	ids := make(map[string]bool)

	for i := 0; i < 100; i++ {
		id, err := generateSessionID()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if id == "" {
			t.Error("expected non-empty session ID")
		}
		if ids[id] {
			t.Error("session IDs should be unique")
		}
		ids[id] = true
	}
}

func TestSessionError(t *testing.T) {
	err := &SessionError{Message: "test error"}

	if err.Error() != "test error" {
		t.Errorf("expected 'test error', got '%s'", err.Error())
	}
}

func TestErrSessionExpired(t *testing.T) {
	if ErrSessionExpired == nil {
		t.Error("ErrSessionExpired should not be nil")
	}
	if ErrSessionExpired.Error() != "session expired" {
		t.Errorf("expected 'session expired', got '%s'", ErrSessionExpired.Error())
	}
}

func TestSessionStruct(t *testing.T) {
	now := time.Now()
	session := Session{
		ID:        "test-session",
		UserID:    123,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Hour),
		Data: map[string]interface{}{
			"key": "value",
		},
	}

	if session.ID != "test-session" {
		t.Errorf("expected ID 'test-session', got '%s'", session.ID)
	}
	if session.UserID != 123 {
		t.Errorf("expected UserID 123, got %d", session.UserID)
	}
	if session.Data["key"] != "value" {
		t.Errorf("expected Data['key'] = 'value', got %v", session.Data["key"])
	}
}
