package auth

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/buya-v/godo/internal/config"
)

var (
	// JWTSecret is the secret key for signing tokens
	// Initialized from configuration
	JWTSecret []byte

	// jwtSecretOnce ensures JWTSecret is initialized only once
	jwtSecretOnce sync.Once

	// TokenExpiration is the token expiration time
	TokenExpiration = 24 * time.Hour
)

// initJWTSecret initializes JWTSecret from environment or configuration
func initJWTSecret() {
	jwtSecretOnce.Do(func() {
		// First check JWT_SECRET environment variable (used by tests)
		if secret := os.Getenv("JWT_SECRET"); secret != "" {
			JWTSecret = []byte(secret)
			return
		}

		// Try to get from config (may not be loaded in tests)
		cfg := config.GetOrNil()
		if cfg != nil && cfg.Security.SecretKey != "" && cfg.Security.SecretKey != "change-me-in-production" {
			JWTSecret = []byte(cfg.Security.SecretKey)
			return
		}

		// Fallback to default if not configured (should not happen in production)
		JWTSecret = []byte("change-me-in-production-secret-key")
	})
}

// GetJWTSecret returns the JWT secret, initializing it if necessary
func GetJWTSecret() []byte {
	initJWTSecret()
	return JWTSecret
}

// Claims represents JWT claims
type Claims struct {
	UserID  int64  `json:"uid"`
	Login   string `json:"login"`
	Email   string `json:"email"`
	jwt.RegisteredClaims
}

// GenerateToken generates a JWT token for a user
func GenerateToken(userID int64, login string, email string) (string, error) {
	expirationTime := time.Now().Add(TokenExpiration)
	
	claims := &Claims{
		UserID: userID,
		Login:  login,
		Email:  email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expirationTime),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
		},
	}
	
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(GetJWTSecret())
	if err != nil {
		return "", err
	}
	
	return tokenString, nil
}

// ValidateToken validates a JWT token and returns the claims
func ValidateToken(tokenString string) (*Claims, error) {
	claims := &Claims{}
	
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("invalid signing method")
		}
		return GetJWTSecret(), nil
	})
	
	if err != nil {
		return nil, err
	}
	
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	
	return claims, nil
}

// ExtractUserID extracts user ID from token
func ExtractUserID(tokenString string) (int64, error) {
	claims, err := ValidateToken(tokenString)
	if err != nil {
		return 0, err
	}
	return claims.UserID, nil
}

