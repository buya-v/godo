package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"
)

// Session represents a user session
type Session struct {
	ID        string
	UserID    int64
	CreatedAt time.Time
	ExpiresAt time.Time
	Data      map[string]interface{}
}

// SessionStore defines session storage interface
type SessionStore interface {
	Get(ctx context.Context, sessionID string) (*Session, error)
	Set(ctx context.Context, session *Session) error
	Delete(ctx context.Context, sessionID string) error
}

// SessionManager manages user sessions
type SessionManager struct {
	store       SessionStore
	defaultTTL  time.Duration
}

// NewSessionManager creates a new session manager
func NewSessionManager(store SessionStore, defaultTTL time.Duration) *SessionManager {
	return &SessionManager{
		store:      store,
		defaultTTL: defaultTTL,
	}
}

// CreateSession creates a new session for a user
func (sm *SessionManager) CreateSession(ctx context.Context, userID int64) (*Session, error) {
	sessionID, err := generateSessionID()
	if err != nil {
		return nil, err
	}
	
	now := time.Now()
	session := &Session{
		ID:        sessionID,
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(sm.defaultTTL),
		Data:      make(map[string]interface{}),
	}
	
	if err := sm.store.Set(ctx, session); err != nil {
		return nil, err
	}
	
	return session, nil
}

// GetSession retrieves a session
func (sm *SessionManager) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	session, err := sm.store.Get(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	
	// Check if expired
	if time.Now().After(session.ExpiresAt) {
		sm.store.Delete(ctx, sessionID)
		return nil, ErrSessionExpired
	}
	
	return session, nil
}

// DeleteSession deletes a session
func (sm *SessionManager) DeleteSession(ctx context.Context, sessionID string) error {
	return sm.store.Delete(ctx, sessionID)
}

// RefreshSession refreshes a session expiration
func (sm *SessionManager) RefreshSession(ctx context.Context, sessionID string) error {
	session, err := sm.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}
	
	session.ExpiresAt = time.Now().Add(sm.defaultTTL)
	return sm.store.Set(ctx, session)
}

func generateSessionID() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(bytes), nil
}

var ErrSessionExpired = &SessionError{Message: "session expired"}

type SessionError struct {
	Message string
}

func (e *SessionError) Error() string {
	return e.Message
}

