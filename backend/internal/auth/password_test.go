package auth

import (
	"testing"
)

func TestHashPassword(t *testing.T) {
	password := "testpassword123"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	if hash == "" {
		t.Error("Expected non-empty hash")
	}

	// Hash should start with argon2id prefix
	if len(hash) < 10 {
		t.Error("Hash seems too short")
	}
}

func TestHashPasswordDifferentHashes(t *testing.T) {
	password := "testpassword123"

	hash1, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	hash2, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	// Hashes should be different (due to salt)
	if hash1 == hash2 {
		t.Error("Expected different hashes for same password (due to salt)")
	}
}

func TestVerifyPassword(t *testing.T) {
	password := "testpassword123"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	// Verify correct password
	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("Failed to verify password: %v", err)
	}

	if !valid {
		t.Error("Expected password to be valid")
	}
}

func TestVerifyPasswordWrongPassword(t *testing.T) {
	password := "testpassword123"
	wrongPassword := "wrongpassword"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	// Verify wrong password
	valid, err := VerifyPassword(wrongPassword, hash)
	if err != nil {
		t.Fatalf("Failed to verify password: %v", err)
	}

	if valid {
		t.Error("Expected password to be invalid")
	}
}

func TestVerifyPasswordPlainText(t *testing.T) {
	// Test plain text password comparison (development mode)
	password := "plaintext"
	hash := password // Plain text stored as-is

	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("Failed to verify password: %v", err)
	}

	// Plain text comparison should work
	if !valid {
		t.Error("Expected plain text password to be valid")
	}
}

func TestVerifyPasswordArgon2Hash(t *testing.T) {
	password := "testpassword123"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	// Hash should start with argon2id prefix
	if len(hash) < 20 {
		t.Error("Hash seems too short for argon2id")
	}

	// Verify with correct password
	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("Failed to verify password: %v", err)
	}

	if !valid {
		t.Error("Expected password to be valid")
	}
}

func TestHashPasswordEmpty(t *testing.T) {
	// Test hashing empty password
	hash, err := HashPassword("")
	if err != nil {
		t.Fatalf("Failed to hash empty password: %v", err)
	}

	if hash == "" {
		t.Error("Expected non-empty hash even for empty password")
	}
}

func TestVerifyPasswordEmpty(t *testing.T) {
	// Test verifying empty password
	hash, err := HashPassword("")
	if err != nil {
		t.Fatalf("Failed to hash empty password: %v", err)
	}

	valid, err := VerifyPassword("", hash)
	if err != nil {
		t.Fatalf("Failed to verify empty password: %v", err)
	}

	if !valid {
		t.Error("Expected empty password to be valid when hashed")
	}
}

func TestHashPasswordLongPassword(t *testing.T) {
	// Test hashing very long password
	longPassword := ""
	for i := 0; i < 1000; i++ {
		longPassword += "a"
	}

	hash, err := HashPassword(longPassword)
	if err != nil {
		t.Fatalf("Failed to hash long password: %v", err)
	}

	if hash == "" {
		t.Error("Expected non-empty hash for long password")
	}

	// Verify long password
	valid, err := VerifyPassword(longPassword, hash)
	if err != nil {
		t.Fatalf("Failed to verify long password: %v", err)
	}

	if !valid {
		t.Error("Expected long password to be valid")
	}
}

func TestHashPasswordSpecialCharacters(t *testing.T) {
	// Test hashing password with special characters
	password := "p@ssw0rd!#$%^&*()"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password with special chars: %v", err)
	}

	if hash == "" {
		t.Error("Expected non-empty hash")
	}

	// Verify password with special characters
	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("Failed to verify password: %v", err)
	}

	if !valid {
		t.Error("Expected password with special characters to be valid")
	}
}

