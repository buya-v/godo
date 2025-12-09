package auth

import (
	"testing"
	"time"
)

func TestGenerateToken(t *testing.T) {
	userID := int64(1)
	login := "testuser"
	email := "test@example.com"

	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	if token == "" {
		t.Error("Expected non-empty token")
	}

	// Token should be a valid JWT string
	if len(token) < 20 {
		t.Error("Token seems too short to be a valid JWT")
	}
}

func TestValidateToken(t *testing.T) {
	userID := int64(1)
	login := "testuser"
	email := "test@example.com"

	// Generate token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Validate token
	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("Failed to validate token: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, claims.UserID)
	}

	if claims.Login != login {
		t.Errorf("Expected Login '%s', got '%s'", login, claims.Login)
	}

	if claims.Email != email {
		t.Errorf("Expected Email '%s', got '%s'", email, claims.Email)
	}
}

func TestValidateTokenInvalid(t *testing.T) {
	// Test with invalid token
	invalidToken := "invalid.token.string"
	
	_, err := ValidateToken(invalidToken)
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}

func TestValidateTokenEmpty(t *testing.T) {
	// Test with empty token
	_, err := ValidateToken("")
	if err == nil {
		t.Error("Expected error for empty token")
	}
}

func TestValidateTokenTampered(t *testing.T) {
	userID := int64(1)
	login := "testuser"
	email := "test@example.com"

	// Generate token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Tamper with token (add character at end)
	tamperedToken := token + "x"

	_, err = ValidateToken(tamperedToken)
	if err == nil {
		t.Error("Expected error for tampered token")
	}
}

func TestExtractUserID(t *testing.T) {
	userID := int64(42)
	login := "testuser"
	email := "test@example.com"

	// Generate token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Extract user ID
	extractedID, err := ExtractUserID(token)
	if err != nil {
		t.Fatalf("Failed to extract user ID: %v", err)
	}

	if extractedID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, extractedID)
	}
}

func TestExtractUserIDInvalidToken(t *testing.T) {
	// Test with invalid token
	_, err := ExtractUserID("invalid.token")
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}

func TestTokenExpiration(t *testing.T) {
	// Save original expiration
	originalExpiration := TokenExpiration
	defer func() {
		TokenExpiration = originalExpiration
	}()

	// Set very short expiration
	TokenExpiration = 1 * time.Millisecond

	userID := int64(1)
	login := "testuser"
	email := "test@example.com"

	// Generate token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Wait for expiration
	time.Sleep(10 * time.Millisecond)

	// Validate should fail due to expiration
	_, err = ValidateToken(token)
	if err == nil {
		t.Error("Expected error for expired token")
	}
}

func TestTokenClaims(t *testing.T) {
	userID := int64(123)
	login := "john.doe"
	email := "john@example.com"

	// Generate token
	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Validate and check claims
	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("Failed to validate token: %v", err)
	}

	// Check all claims
	if claims.UserID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, claims.UserID)
	}

	if claims.Login != login {
		t.Errorf("Expected Login '%s', got '%s'", login, claims.Login)
	}

	if claims.Email != email {
		t.Errorf("Expected Email '%s', got '%s'", email, claims.Email)
	}

	// Check expiration is set
	if claims.ExpiresAt == nil {
		t.Error("Expected ExpiresAt to be set")
	}

	// Check issued at is set
	if claims.IssuedAt == nil {
		t.Error("Expected IssuedAt to be set")
	}

	// Check not before is set
	if claims.NotBefore == nil {
		t.Error("Expected NotBefore to be set")
	}
}

func TestGenerateTokenDifferentUsers(t *testing.T) {
	// Generate tokens for different users
	user1Token, err := GenerateToken(1, "user1", "user1@test.com")
	if err != nil {
		t.Fatalf("Failed to generate token for user1: %v", err)
	}

	user2Token, err := GenerateToken(2, "user2", "user2@test.com")
	if err != nil {
		t.Fatalf("Failed to generate token for user2: %v", err)
	}

	// Tokens should be different
	if user1Token == user2Token {
		t.Error("Tokens for different users should be different")
	}

	// Validate both tokens
	claims1, err := ValidateToken(user1Token)
	if err != nil {
		t.Fatalf("Failed to validate user1 token: %v", err)
	}

	claims2, err := ValidateToken(user2Token)
	if err != nil {
		t.Fatalf("Failed to validate user2 token: %v", err)
	}

	// Check user IDs are different
	if claims1.UserID == claims2.UserID {
		t.Error("User IDs should be different")
	}
}

