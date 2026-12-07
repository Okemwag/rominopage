package organization

import "testing"

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Acme Realty Ltd.":    "acme-realty-ltd",
		"  Nairobi  Homes!! ": "nairobi-homes",
		"Ñandú & Co":          "and-co",
		"***":                 "org",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCreateInputNormalize(t *testing.T) {
	in := CreateInput{Name: " Acme ", CountryCode: "ke", Currency: "kes"}
	if err := in.normalize(); err != nil {
		t.Fatal(err)
	}
	if in.Name != "Acme" || in.CountryCode != "KE" || in.Currency != "KES" || in.Timezone != "Africa/Nairobi" {
		t.Fatalf("normalized %+v", in)
	}
	bad := []CreateInput{
		{Name: ""},
		{Name: "x", Slug: "Bad Slug"},
		{Name: "x", Slug: "admin"},
		{Name: "x", Timezone: "Mars/Olympus"},
		{Name: "x", Currency: "KSH1"},
		{Name: "x", Industry: ptr("spaceflight")},
	}
	for _, b := range bad {
		if err := b.normalize(); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}

func ptr(s string) *string { return &s }
