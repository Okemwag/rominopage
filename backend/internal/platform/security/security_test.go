package security

import (
	"strings"
	"testing"
)

var fast = Hasher{Params: Argon2Params{MemoryKiB: 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}}

func TestPasswordRoundTrip(t *testing.T) {
	t.Parallel()
	hash, err := fast.Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("unexpected encoding %q", hash)
	}
	if ok, _, err := fast.Verify("correct horse battery", hash); !ok || err != nil {
		t.Fatalf("verify correct password: ok=%v err=%v", ok, err)
	}
	if ok, _, err := fast.Verify("wrong horse battery", hash); ok || err != nil {
		t.Fatalf("verify wrong password: ok=%v err=%v", ok, err)
	}
	other, _ := fast.Hash("correct horse battery")
	if other == hash {
		t.Fatal("salts must differ between hashes")
	}
}

func TestVerifyFlagsWeakHash(t *testing.T) {
	t.Parallel()
	hash, _ := fast.Hash("correct horse battery")
	stronger := Hasher{Params: Argon2Params{MemoryKiB: 2048, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}}
	ok, rehash, err := stronger.Verify("correct horse battery", hash)
	if !ok || !rehash || err != nil {
		t.Fatalf("ok=%v rehash=%v err=%v", ok, rehash, err)
	}
}

func TestVerifyRejectsMalformed(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$a$b", "$argon2id$v=18$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=x$YQ$YQ"} {
		if _, _, err := fast.Verify("x", h); err == nil {
			t.Errorf("expected %q to be rejected", h)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	t.Parallel()
	if ValidatePassword("short") == nil || ValidatePassword(strings.Repeat("a", 129)) == nil {
		t.Fatal("length limits not enforced")
	}
	if err := ValidatePassword("ñandú-ñandú"); err != nil { // 11 characters, more bytes
		t.Fatal(err)
	}
}

func TestTokens(t *testing.T) {
	t.Parallel()
	tok, hash, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if !ValidTokenFormat(tok) || !EqualHash(hash, HashToken(tok)) {
		t.Fatal("token round trip failed")
	}
	if ValidTokenFormat("not-a-token") || ValidTokenFormat(tok+"x") {
		t.Fatal("malformed tokens accepted")
	}
	tok2, _, _ := NewToken()
	if tok == tok2 {
		t.Fatal("tokens must be unique")
	}
}

func TestOTP(t *testing.T) {
	t.Parallel()
	code, salt, hash, err := NewOTP()
	if err != nil || len(code) != OTPLength {
		t.Fatalf("code %q err %v", code, err)
	}
	if !VerifyOTP(salt, hash, code) || !VerifyOTP(salt, hash, " "+code+" ") || VerifyOTP(salt, hash, "000000x") {
		t.Fatal("otp verification wrong")
	}
	rc, err := NewRecoveryCode()
	if err != nil || len(rc) != 14 || NormalizeRecoveryCode(" "+strings.ToUpper(rc)) != rc {
		t.Fatalf("recovery code %q err %v", rc, err)
	}
}
