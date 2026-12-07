package contact

import "testing"

func TestNormalizePhone(t *testing.T) {
	for _, c := range []struct{ in, region, want string }{
		{"0712345678", "KE", "+254712345678"},
		{"0712 345 678", "KE", "+254712345678"},
		{"+254 712 345 678", "UG", "+254712345678"},
		{"254712345678", "KE", "+254712345678"},
		{"00254712345678", "KE", "+254712345678"},
		{"0772 123 456", "UG", "+256772123456"},
	} {
		got, err := NormalizePhone(c.in, c.region)
		if err != nil || got != c.want {
			t.Errorf("NormalizePhone(%q, %s) = %q, %v; want %q", c.in, c.region, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "12", "abc", "071234"} {
		if _, err := NormalizePhone(bad, "KE"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestNormalizeEmail(t *testing.T) {
	if got, err := NormalizeEmail("  Amina@Example.COM "); err != nil || got != "amina@example.com" {
		t.Fatalf("got %q %v", got, err)
	}
	for _, bad := range []string{"amina", "amina@localhost", "Amina <a@b.co>"} {
		if _, err := NormalizeEmail(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPhoneDigits(t *testing.T) {
	if phoneDigits("0712 345") != "712345" || phoneDigits("+254-712") != "254712" {
		t.Fatal("phone digits")
	}
}
