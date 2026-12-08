package auth

import (
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/buya-v/godo/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/rs/zerolog/log"
)

var (
	// JWTSecret is the secret key for signing tokens
	// Initialized from configuration
	JWTSecret []byte

	// jwtSecretOnce ensures JWTSecret is initialized only once
	jwtSecretOnce sync.Once

	// TokenExpiration is the token expiration time
	TokenExpiration = 24 * time.Hour

	errNoSigningKey = errors.New("no JWT signing key available")
)

// initJWTSecret resolves the signing key once per process: JWT_SECRET first,
// then SECRET_KEY / security.secret_key from the loaded config. There is no
// constant fallback. When neither holds a usable secret (only possible in
// development mode or in tests and tools, because the server refuses to start
// otherwise; see config.Validate), a random 32-byte key is generated, so the
// key is never guessable.
func initJWTSecret() {
	jwtSecretOnce.Do(func() {
		secret := os.Getenv("JWT_SECRET")
		if secret == "" {
			if cfg := config.GetOrNil(); cfg != nil {
				secret = cfg.Security.SecretKey
			}
		}
		if !config.IsInsecureSecret(secret) {
			JWTSecret = []byte(secret)
			return
		}

		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			// Without randomness there is no safe key. Leave JWTSecret empty:
			// GenerateToken and ValidateToken then refuse every token.
			log.Error().Err(err).Msg("Cannot generate a random JWT signing key; all tokens will be refused")
			JWTSecret = nil
			return
		}
		JWTSecret = key
		log.Warn().Msg("No JWT signing secret configured: using a random per-process key. Tokens will not survive a restart. Set SECRET_KEY to keep sessions across restarts.")
	})
}

// GetJWTSecret returns the JWT secret, initializing it if necessary
func GetJWTSecret() []byte {
	initJWTSecret()
	return JWTSecret
}

// Claims represents JWT claims
type Claims struct {
	UserID int64  `json:"uid"`
	Login  string `json:"login"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

// GenerateToken generates a JWT token for a user
func GenerateToken(userID int64, login string, email string) (string, error) {
	key := GetJWTSecret()
	if len(key) == 0 {
		return "", errNoSigningKey
	}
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
	tokenString, err := token.SignedString(key)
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
		key := GetJWTSecret()
		if len(key) == 0 {
			return nil, errNoSigningKey
		}
		return key, nil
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
