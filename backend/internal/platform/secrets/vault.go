// Package secrets encrypts provider credentials with envelope encryption
// (SPEC §10, ADR 0007 §6): each secret gets a fresh AES-256-GCM data key,
// which is wrapped by the key-encryption key from CREDENTIALS_KEY.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// ErrUnknownKey: the row was sealed with a key this process doesn't hold.
var ErrUnknownKey = errors.New("secrets: unknown key id")

// developmentSeed derives the key used when CREDENTIALS_KEY is unset outside
// production. It is public by design: never use it for real credentials.
const developmentSeed = "salesflow-development-credentials-key-NOT-SECRET"

type Vault struct {
	keyID string
	kek   cipher.AEAD
	// mac keys Digest; derived from, never equal to, the key-encryption key.
	mac []byte
	// Development is true when the public development key is in use.
	Development bool
}

// New builds a vault from a base64 32-byte key. An empty key gives the
// development vault; callers must refuse that in production (config does).
func New(b64Key string) (*Vault, error) {
	var key []byte
	dev := b64Key == ""
	if dev {
		sum := sha256.Sum256([]byte(developmentSeed))
		key = sum[:]
	} else {
		var err error
		if key, err = base64.StdEncoding.DecodeString(b64Key); err != nil {
			return nil, fmt.Errorf("CREDENTIALS_KEY must be base64: %w", err)
		}
		if len(key) != 32 {
			return nil, errors.New("CREDENTIALS_KEY must decode to 32 bytes")
		}
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	id := sha256.Sum256(append([]byte("kek-id:"), key...))
	m := hmac.New(sha256.New, key)
	m.Write([]byte("salesflow/digest/v1"))
	return &Vault{keyID: hex.EncodeToString(id[:4]), kek: aead, mac: m.Sum(nil), Development: dev}, nil
}

// Digest is a keyed one-way hash for values that are too guessable to hash
// plainly (IP addresses): matching without being reversible by brute force.
func (v *Vault) Digest(parts ...string) []byte {
	m := hmac.New(sha256.New, v.mac)
	for _, p := range parts {
		m.Write([]byte(p))
		m.Write([]byte{0})
	}
	return m.Sum(nil)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Sealed is what gets stored.
type Sealed struct {
	KeyID      string
	WrappedKey []byte
	Ciphertext []byte
}

// Seal encrypts plaintext. aad binds the ciphertext to its row (for example
// organization, integration and name), so a sealed value copied to another
// row will not decrypt.
func (v *Vault) Seal(plaintext, aad []byte) (Sealed, error) {
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return Sealed{}, err
	}
	data, err := newGCM(dek)
	if err != nil {
		return Sealed{}, err
	}
	return Sealed{KeyID: v.keyID, WrappedKey: seal(v.kek, dek, aad), Ciphertext: seal(data, plaintext, aad)}, nil
}

// Open decrypts a sealed value with the same aad it was sealed with.
func (v *Vault) Open(s Sealed, aad []byte) ([]byte, error) {
	if s.KeyID != v.keyID {
		return nil, ErrUnknownKey
	}
	dek, err := open(v.kek, s.WrappedKey, aad)
	if err != nil {
		return nil, err
	}
	data, err := newGCM(dek)
	if err != nil {
		return nil, err
	}
	return open(data, s.Ciphertext, aad)
}

func seal(a cipher.AEAD, plaintext, aad []byte) []byte {
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return a.Seal(nonce, nonce, plaintext, aad)
}

func open(a cipher.AEAD, sealed, aad []byte) ([]byte, error) {
	if len(sealed) < a.NonceSize() {
		return nil, errors.New("secrets: ciphertext too short")
	}
	return a.Open(nil, sealed[:a.NonceSize()], sealed[a.NonceSize():], aad)
}
