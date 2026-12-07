package mail

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResend(t *testing.T) {
	var got map[string]any
	var gotKey, gotAuth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotAuth = r.Header.Get("Idempotency-Key"), r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":"x"}`))
	}))
	defer srv.Close()
	r := NewResend("re_test", "SalesFlow <hello@example.com>")
	r.BaseURL = srv.URL
	msg := Message{To: "a@example.com", Subject: "Hi", HTML: "<p>Hi</p>", Text: "Hi", IdempotencyKey: "k1"}
	if err := r.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if gotKey != "k1" || gotAuth != "Bearer re_test" || got["subject"] != "Hi" || got["to"].([]any)[0] != "a@example.com" {
		t.Fatalf("request: key=%q auth=%q body=%v", gotKey, gotAuth, got)
	}
	status = http.StatusUnprocessableEntity
	if err := r.Send(context.Background(), msg); !errors.Is(err, ErrPermanent) {
		t.Fatalf("422 should be permanent: %v", err)
	}
	status = http.StatusTooManyRequests
	if err := r.Send(context.Background(), msg); err == nil || errors.Is(err, ErrPermanent) {
		t.Fatalf("429 should be transient: %v", err)
	}
}
