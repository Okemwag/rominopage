package pagination

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRoundTrip(t *testing.T) {
	c := Cursor{Kind: "members", At: time.Date(2026, 12, 5, 8, 0, 0, 123, time.UTC), ID: uuid.New()}
	got, err := Decode(Encode(c), "members")
	if err != nil || got.ID != c.ID || !got.At.Equal(c.At) {
		t.Fatalf("got %+v err %v", got, err)
	}
	if _, err := Decode(Encode(c), "leads"); err == nil {
		t.Fatal("cursor accepted for another listing")
	}
	for _, bad := range []string{"!!", "e30", Encode(Cursor{Kind: "members"})} {
		if _, err := Decode(bad, "members"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParse(t *testing.T) {
	p, err := Parse(url.Values{}, "x")
	if err != nil || p.Limit != DefaultLimit || p.Cursor != nil {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	for _, l := range []string{"0", "101", "abc"} {
		if _, err := Parse(url.Values{"limit": {l}}, "x"); err == nil {
			t.Errorf("limit %s accepted", l)
		}
	}
}
