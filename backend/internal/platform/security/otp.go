package security

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math/big"
	"strings"
)

// OTPLength is the number of digits in emailed one-time codes.
const OTPLength = 6

// MaxOTPAttempts bounds guesses per code; 5 guesses of 10^6 keeps the
// success odds of brute force negligible within the short expiry.
const MaxOTPAttempts = 5

// NewOTP returns a uniformly random numeric code with its salt and hash.
func NewOTP() (code string, salt, hash []byte, err error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", nil, nil, err
	}
	code = fmt.Sprintf("%06d", n.Int64())
	salt = make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", nil, nil, err
	}
	return code, salt, HashOTP(salt, code), nil
}

func HashOTP(salt []byte, code string) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(strings.TrimSpace(code)))
	return h.Sum(nil)
}

// VerifyOTP compares a submitted code with a stored salted hash in constant time.
func VerifyOTP(salt, hash []byte, code string) bool {
	return subtle.ConstantTimeCompare(HashOTP(salt, code), hash) == 1
}

// NewRecoveryCode returns a human-friendly single-use code like "k7f3-9qm2-x8pd".
func NewRecoveryCode() (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyz23456789"
	var b strings.Builder
	for i := 0; i < 12; i++ {
		if i > 0 && i%4 == 0 {
			b.WriteByte('-')
		}
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[n.Int64()])
	}
	return b.String(), nil
}

// NormalizeRecoveryCode lowercases and strips spaces so users may type it loosely.
func NormalizeRecoveryCode(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
}
