package webform

import "testing"

// One visitor gets a burst of 10 per form; only when client IPs are real.
func TestSubmissionLimits(t *testing.T) {
	h := NewHandler(nil, nil, true)
	for i := range 10 {
		if !h.allow("form-key-0000000001", "203.0.113.9") {
			t.Fatalf("submission %d refused", i+1)
		}
	}
	if h.allow("form-key-0000000001", "203.0.113.9") {
		t.Fatal("11th submission from one visitor allowed")
	}
	if !h.allow("form-key-0000000001", "203.0.113.10") {
		t.Fatal("another visitor refused")
	}
	// Behind an untrusted proxy every visitor shares one address: only the
	// per-form cap applies, so one busy visitor can't block the rest.
	h = NewHandler(nil, nil, false)
	for i := range 50 {
		if !h.allow("form-key-0000000002", "10.0.0.1") {
			t.Fatalf("submission %d refused without proxy trust", i+1)
		}
	}
}
