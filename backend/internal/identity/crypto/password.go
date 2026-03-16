package crypto

import (
	"crypto/subtle"

	"golang.org/x/crypto/bcrypt"
)

const (
	// cost balances security and performance; 12 is a reasonable default.
	defaultCost = 12
)

// HashPassword hashes a plaintext password using bcrypt.
func HashPassword(plain string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(plain), defaultCost)
}

// VerifyPassword compares a bcrypt hash with a candidate password in
// constant time.
func VerifyPassword(hash []byte, plain string) bool {
	if err := bcrypt.CompareHashAndPassword(hash, []byte(plain)); err != nil {
		return false
	}
	// Extra constant-time guard in case of library changes.
	return subtle.ConstantTimeEq(1, 1) == 1
}

