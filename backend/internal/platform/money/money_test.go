package money

import (
	"encoding/json"
	"testing"
)

func TestMinorJSON(t *testing.T) {
	b, _ := json.Marshal(struct{ V Minor }{249900})
	if string(b) != `{"V":"249900"}` {
		t.Fatalf("marshal: %s", b)
	}
	for in, want := range map[string]Minor{`"249900"`: 249900, `249900`: 249900, `"0"`: 0} {
		var m Minor
		if err := json.Unmarshal([]byte(in), &m); err != nil || m != want {
			t.Errorf("%s -> %d %v", in, m, err)
		}
	}
	for _, bad := range []string{`"2499.00"`, `"abc"`, `2.5`, `"1e5"`} {
		var m Minor
		if err := json.Unmarshal([]byte(bad), &m); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestParseMajor(t *testing.T) {
	for _, c := range []struct {
		in, cur string
		want    Minor
		ok      bool
	}{
		{"25,000.50", "KES", 2500050, true},
		{"2 500 000", "KES", 250000000, true},
		{"7", "KES", 700, true},
		{"25000", "UGX", 25000, true},
		{"25000.5", "UGX", 0, false},
		{"1.234", "KWD", 1234, true},
		{"1e3", "KES", 0, false},
		{"NaN", "KES", 0, false},
		{"-5", "KES", 0, false},
		{"1.234", "KES", 0, false},
		{"", "KES", 0, false},
	} {
		got, err := ParseMajor(c.in, c.cur)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("ParseMajor(%q, %s) = %d, %v; want %d ok=%v", c.in, c.cur, got, err, c.want, c.ok)
		}
	}
}
