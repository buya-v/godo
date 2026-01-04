package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/argon2"
)

var (
	// ErrInvalidHash is returned when the hash format is invalid
	ErrInvalidHash = errors.New("invalid hash format")
	// ErrIncompatibleVersion is returned when the hash version is incompatible
	ErrIncompatibleVersion = errors.New("incompatible version of argon2")
)

// Argon2 parameters - reduced in development mode for faster login
var (
	argon2Time    uint32 = 1
	argon2Memory  uint32 = 64 * 1024 // 64MB - secure but slow
	argon2Threads uint8  = 4
	argon2KeyLen  uint32 = 32
)

func init() {
	// Use faster (less secure) parameters in development
	if os.Getenv("GO_ENV") == "development" || os.Getenv("GODO_DEV") == "1" {
		argon2Memory = 16 * 1024 // 16MB - faster for development
	}
}

// HashPassword hashes a password using Argon2id
func HashPassword(password string) (string, error) {
	// Generate a random salt
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("failed to generate salt: %w", err)
	}

	// Hash the password
	hash := argon2.IDKey([]byte(password), salt, argon2Time, argon2Memory, argon2Threads, argon2KeyLen)

	// Encode the hash and salt
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)

	// Return the encoded hash
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argon2Memory, argon2Time, argon2Threads, b64Salt, b64Hash), nil
}

// VerifyPassword verifies a password against a hash
// Note: parameter order is (password, hash) to match common conventions
func VerifyPassword(password, hash string) (bool, error) {
	// Remove any leading/trailing whitespace
	hash = strings.TrimSpace(hash)
	
	parts := strings.Split(hash, "$")
	// When splitting a string starting with $, first part is empty
	// So "$argon2id$v=19$..." splits to ["", "argon2id", "v=19", ...]
	// We expect 6 parts: ["", "argon2id", "v=19", "m=65536,t=1,p=4", "salt", "hash"]
	if len(parts) != 6 {
		return false, fmt.Errorf("%w: expected 6 parts, got %d. Hash: %s", ErrInvalidHash, len(parts), hash)
	}

	if parts[1] != "argon2id" {
		return false, fmt.Errorf("unsupported hash algorithm: %s", parts[1])
	}

	var version int
	_, err := fmt.Sscanf(parts[2], "v=%d", &version)
	if err != nil {
		return false, ErrIncompatibleVersion
	}
	if version != argon2.Version {
		return false, ErrIncompatibleVersion
	}

	var m, t uint32
	var p uint8
	_, err = fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p)
	if err != nil {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrInvalidHash
	}

	hashBytes, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, ErrInvalidHash
	}

	// Compute the hash of the password
	otherHash := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(hashBytes)))
	if len(otherHash) != len(hashBytes) {
		return false, ErrInvalidHash
	}

	// Compare hashes in constant time
	return subtle.ConstantTimeCompare(hashBytes, otherHash) == 1, nil
}

