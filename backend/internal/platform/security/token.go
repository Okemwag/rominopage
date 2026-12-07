// Package security holds credential primitives: opaque tokens, token hashing
// and Argon2id password hashing (SPEC §12, B§30, A§41).
package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
)

// TokenBytes is the entropy of session, invitation and reset tokens.
const TokenBytes = 32

var ErrMalformedToken = errors.New("security: malformed token")

// NewToken returns a URL-safe random token for the client and its SHA-256
// hash for storage. Only the hash is ever persisted.
func NewToken() (token string, hash []byte, err error) {
	raw := make([]byte, TokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, HashToken(token), nil
}

// HashToken returns the storage hash of a token.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ValidTokenFormat rejects obviously malformed tokens before any database
// lookup.
func ValidTokenFormat(token string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(raw) == TokenBytes
}

// EqualHash compares two hashes in constant time.
func EqualHash(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
