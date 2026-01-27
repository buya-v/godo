package auth

import (
	"testing"
)

// Test VerifyPassword with invalid hash formats to cover error paths

func TestVerifyPasswordInvalidHashFormat(t *testing.T) {
	tests := []struct {
		name     string
		password string
		hash     string
		wantErr  bool
	}{
		{
			name:     "too few parts",
			password: "test",
			hash:     "$argon2id$v=19",
			wantErr:  true,
		},
		{
			name:     "unsupported algorithm",
			password: "test",
			hash:     "$bcrypt$v=19$m=65536,t=1,p=4$c2FsdA$aGFzaA",
			wantErr:  true,
		},
		{
			name:     "invalid version format",
			password: "test",
			hash:     "$argon2id$invalid$m=65536,t=1,p=4$c2FsdA$aGFzaA",
			wantErr:  true,
		},
		{
			name:     "wrong version number",
			password: "test",
			hash:     "$argon2id$v=18$m=65536,t=1,p=4$c2FsdA$aGFzaA",
			wantErr:  true,
		},
		{
			name:     "invalid params format",
			password: "test",
			hash:     "$argon2id$v=19$invalid$c2FsdA$aGFzaA",
			wantErr:  true,
		},
		{
			name:     "invalid salt base64",
			password: "test",
			hash:     "$argon2id$v=19$m=65536,t=1,p=4$!!!invalid!!!$aGFzaA",
			wantErr:  true,
		},
		{
			name:     "invalid hash base64",
			password: "test",
			hash:     "$argon2id$v=19$m=65536,t=1,p=4$c2FsdA$!!!invalid!!!",
			wantErr:  true,
		},
		{
			name:     "extra parts in hash",
			password: "test",
			hash:     "$argon2id$v=19$m=65536,t=1,p=4$c2FsdA$aGFzaA$extra",
			wantErr:  true, // Will fail due to having 7 parts instead of 6
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := VerifyPassword(tt.password, tt.hash)
			if (err != nil) != tt.wantErr {
				t.Errorf("VerifyPassword() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestVerifyPasswordHashLengthMismatch(t *testing.T) {
	// Create a valid-looking hash but with wrong hash length
	// The hash part decodes to a different length than expected
	password := "test"
	// Valid format but hash will be recomputed and compared
	// Using a short hash that will cause length mismatch after decoding
	hash := "$argon2id$v=19$m=65536,t=1,p=4$c2FsdHNhbHRzYWx0$c2hvcnQ"

	valid, err := VerifyPassword(password, hash)
	// This should work but return false (wrong password)
	if err != nil {
		t.Logf("VerifyPassword returned error (expected for length mismatch): %v", err)
	}
	if valid {
		t.Error("Expected password verification to fail")
	}
}

func TestVerifyPasswordCorrectFormat(t *testing.T) {
	// First hash a password
	password := "correctpassword"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	// Verify correct password
	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("VerifyPassword failed: %v", err)
	}
	if !valid {
		t.Error("Expected password to be valid")
	}

	// Verify wrong password
	valid, err = VerifyPassword("wrongpassword", hash)
	if err != nil {
		t.Fatalf("VerifyPassword failed: %v", err)
	}
	if valid {
		t.Error("Expected wrong password to be invalid")
	}
}

func TestVerifyPasswordUnicodePassword(t *testing.T) {
	// Test with unicode password
	password := "пароль密码🔐"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash unicode password: %v", err)
	}

	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("VerifyPassword failed for unicode: %v", err)
	}
	if !valid {
		t.Error("Expected unicode password to be valid")
	}
}

// Test GetJWTSecret initialization
func TestGetJWTSecret(t *testing.T) {
	// GetJWTSecret should return a non-empty secret
	secret := GetJWTSecret()
	if len(secret) == 0 {
		t.Error("Expected non-empty JWT secret")
	}
}

// Test GenerateToken and ValidateToken round-trip
func TestGenerateAndValidateToken(t *testing.T) {
	userID := int64(123)
	login := "testuser"
	email := "test@example.com"

	token, err := GenerateToken(userID, login, email)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	claims, err := ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, claims.UserID)
	}
	if claims.Login != login {
		t.Errorf("Expected Login %s, got %s", login, claims.Login)
	}
	if claims.Email != email {
		t.Errorf("Expected Email %s, got %s", email, claims.Email)
	}
}

func TestValidateTokenInvalidFormats(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{"empty", ""},
		{"garbage", "not.a.token"},
		{"invalid signature", "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1aWQiOjEsImxvZ2luIjoidGVzdCIsImVtYWlsIjoidGVzdEBleGFtcGxlLmNvbSJ9.invalidsignature"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ValidateToken(tt.token)
			if err == nil {
				t.Error("Expected error for invalid token")
			}
		})
	}
}

func TestExtractUserIDRoundTrip(t *testing.T) {
	userID := int64(456)
	token, err := GenerateToken(userID, "user", "user@example.com")
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	extractedID, err := ExtractUserID(token)
	if err != nil {
		t.Fatalf("ExtractUserID failed: %v", err)
	}

	if extractedID != userID {
		t.Errorf("Expected UserID %d, got %d", userID, extractedID)
	}
}

func TestExtractUserIDWithInvalidToken(t *testing.T) {
	_, err := ExtractUserID("invalid.token.here")
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}
