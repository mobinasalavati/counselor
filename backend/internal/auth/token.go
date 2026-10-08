package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const tokenBytes = 32

// NewToken returns a random 32-byte token (base64url, 43 chars) for a cookie and the
// SHA-256 hash that is stored in the sessions table (spec §7-1: the DB never sees the token).
func NewToken() (token string, hash []byte, err error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("auth: read random: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// HashToken is the lookup key for a presented session token.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// NewAccessToken returns a new student access_token (32 random bytes, base64url; spec §5-1).
func NewAccessToken() (string, error) {
	t, _, err := NewToken()
	return t, err
}

// PlausibleToken reports whether s has exactly the shape NewToken produces (43 canonical
// base64url characters). Cookie values that fail it cannot be a session, so callers can
// answer without touching the database.
// It is also what the student verify-pin rate limiter uses to decide whether an access token may
// own a per-token budget, so every student access_token MUST come from NewAccessToken.
func PlausibleToken(s string) bool {
	if len(s) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return false
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return err == nil && len(b) == tokenBytes
}
