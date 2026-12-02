package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	csrfTokenSize = 32
)

var ErrInvalidToken = errors.New("invalid token")
var ErrAccessTokenExpired = errors.New("access token expired")

type accessClaims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

type JWTIssuer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewJWTIssuer(secret string, ttl time.Duration) *JWTIssuer {
	return &JWTIssuer{secret: []byte(secret), ttl: ttl, now: time.Now}
}

func (j *JWTIssuer) Issue(userID int64, sessionID string) (string, time.Time, error) {
	now := j.now()
	expiresAt := now.Add(j.ttl)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	})

	signed, err := token.SignedString(j.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

// Parse проверяет подпись и срок действия, возвращает id пользователя и сессии
func (j *JWTIssuer) Parse(tokenString string) (int64, string, error) {

	userID, sessionID, _, err := j.ParseWithExpiry(tokenString)

	return userID, sessionID, err
}

func (j *JWTIssuer) ParseWithExpiry(tokenString string) (int64, string, time.Time, error) {
	var claims accessClaims
	_, err := jwt.ParseWithClaims(tokenString, &claims,
		func(*jwt.Token) (any, error) { return j.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(j.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) && !errors.Is(err, jwt.ErrTokenSignatureInvalid) && !errors.Is(err, jwt.ErrTokenUnverifiable) {
			return 0, "", time.Time{}, fmt.Errorf("%w: %w: %w", ErrInvalidToken, ErrAccessTokenExpired, err)
		}
		return 0, "", time.Time{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}

	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		return 0, "", time.Time{}, fmt.Errorf("%w: bad subject %q", ErrInvalidToken, claims.Subject)
	}
	return userID, claims.SessionID, claims.ExpiresAt.Time, nil
}

func NewRefreshToken() (string, error) {
	return randomString(32, base64.RawURLEncoding.EncodeToString)
}

func NewSessionID() (string, error) {
	return randomString(16, hex.EncodeToString)
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomString(n int, encode func([]byte) string) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random: %w", err)
	}
	return encode(b), nil
}

func NewCSRFToken() (string, error) {
	return randomString(csrfTokenSize, base64.RawURLEncoding.EncodeToString)
}

func ValidCSRFTokenFormat(token string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(decoded) == csrfTokenSize
}
