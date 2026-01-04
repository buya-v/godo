package auth

import (
	"testing"
)

func TestVerifyAdminPassword(t *testing.T) {
	// Generate a fresh hash for "admin" password to test verification
	password := "admin"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("Failed to hash password: %v", err)
	}

	valid, err := VerifyPassword(password, hash)
	if err != nil {
		t.Fatalf("Error verifying password: %v", err)
	}

	if !valid {
		t.Error("Password verification failed for 'admin' password")
	}
}
