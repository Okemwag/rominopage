package secrets

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func TestVaultRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	v, err := New(base64.StdEncoding.EncodeToString(key))
	if err != nil || v.Development {
		t.Fatalf("new: %v dev=%v", err, v.Development)
	}
	s, err := v.Seal([]byte("page-token"), []byte("org|integration|page_token:1"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(s.Ciphertext, []byte("page-token")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	got, err := v.Open(s, []byte("org|integration|page_token:1"))
	if err != nil || string(got) != "page-token" {
		t.Fatalf("open: %q %v", got, err)
	}
	// A value moved to another row (different aad) must not decrypt.
	if _, err := v.Open(s, []byte("other-org|integration|page_token:1")); err == nil {
		t.Fatal("decrypted with the wrong aad")
	}
	// Another key can't open it either.
	other, _ := New("")
	if _, err := other.Open(s, []byte("org|integration|page_token:1")); err != ErrUnknownKey {
		t.Fatalf("other key: %v", err)
	}
}

func TestVaultRejectsBadKeys(t *testing.T) {
	for _, k := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := New(k); err == nil {
			t.Fatalf("accepted %q", k)
		}
	}
	if v, err := New(""); err != nil || !v.Development {
		t.Fatalf("development vault: %v", err)
	}
}
