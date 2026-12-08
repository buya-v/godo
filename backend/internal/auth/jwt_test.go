package auth

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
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

// legacyJWTConstant is the signing key that older godo builds fell back to when
// no secret was configured. It is public in the repository history, so a token
// signed with it must never validate.
const legacyJWTConstant = "change-me-in-production-secret-key"

// resetJWTSecretForTest forces the next GetJWTSecret call to re-resolve the key
// and restores the previous state when the test ends.
func resetJWTSecretForTest(t *testing.T) {
	t.Helper()
	prevSecret := JWTSecret
	t.Cleanup(func() {
		JWTSecret = prevSecret
		jwtSecretOnce = sync.Once{}
		if prevSecret != nil {
			jwtSecretOnce.Do(func() {})
		}
	})
	JWTSecret = nil
	jwtSecretOnce = sync.Once{}
}

func mintWithKey(t *testing.T, key []byte, userID int64) string {
	t.Helper()
	claims := &Claims{
		UserID: userID,
		Login:  "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	return signed
}

// THREAT: anyone who read the public repo mints a token for uid 1 with the old
// constant. With no secret configured (or a known default configured), such a
// token must be rejected.
func TestJWTRejectsTokenSignedWithLegacyConstant(t *testing.T) {
	tests := []struct {
		name      string
		jwtSecret string
	}{
		{name: "no secret configured", jwtSecret: ""},
		{name: "JWT_SECRET set to the legacy constant", jwtSecret: legacyJWTConstant},
		{name: "JWT_SECRET set to the config default", jwtSecret: "change-me-in-production"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("JWT_SECRET", tt.jwtSecret)
			resetJWTSecretForTest(t)

			forged := mintWithKey(t, []byte(legacyJWTConstant), 1)
			claims, err := ValidateToken(forged)
			if err == nil {
				t.Fatalf("token signed with the legacy constant was accepted (uid=%d)", claims.UserID)
			}
			if string(GetJWTSecret()) == legacyJWTConstant {
				t.Fatal("signing key is the legacy constant")
			}

			// A token minted by the server itself still round-trips.
			own, err := GenerateToken(1, "admin", "")
			if err != nil {
				t.Fatalf("GenerateToken: %v", err)
			}
			if _, err := ValidateToken(own); err != nil {
				t.Fatalf("server-minted token rejected: %v", err)
			}
		})
	}
}

// THREAT: dev mode silently falls back to a well-known key. With no secret
// configured the key must be random per process: 32 bytes, never the legacy
// constant, and different on each resolution.
func TestDevelopmentSecretIsNotTheLegacyConstant(t *testing.T) {
	t.Setenv("GODO_DEV", "1")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("SECRET_KEY", "")

	resetJWTSecretForTest(t)
	first := append([]byte(nil), GetJWTSecret()...)
	if string(first) == legacyJWTConstant || string(first) == "change-me-in-production" {
		t.Fatalf("development key is a well-known constant: %q", first)
	}
	if len(first) != 32 {
		t.Fatalf("development key length = %d, want 32 random bytes", len(first))
	}

	// Same process, same key: tokens stay valid for the life of the process.
	if !bytes.Equal(first, GetJWTSecret()) {
		t.Fatal("development key changed within one process")
	}

	// A fresh resolution (a new process) gets a different key.
	resetJWTSecretForTest(t)
	second := GetJWTSecret()
	if bytes.Equal(first, second) {
		t.Fatal("development key is not random: two resolutions produced the same key")
	}
}
