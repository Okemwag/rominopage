package conversation

import (
	"bytes"
	"testing"
)

func TestRenderTemplate(t *testing.T) {
	comps := []byte(`[{"type":"HEADER","text":"x"},{"type":"BODY","text":"Hi {{1}}, viewing on {{ 2 }}."}]`)
	got, err := renderTemplate(comps, []string{"Achieng", "Saturday"})
	if err != nil || got != "Hi Achieng, viewing on Saturday." {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := renderTemplate(comps, []string{"only one"}); err == nil {
		t.Fatal("wrong parameter count accepted")
	}
	if _, err := renderTemplate(comps, []string{"a", "line\nbreak"}); err == nil {
		t.Fatal("line break accepted")
	}
}

func TestSniff(t *testing.T) {
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{1}, 32)...)
	zip := append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0}, 32)...)
	cases := []struct {
		data           []byte
		declared, name string
		want           string
	}{
		{jpeg, "application/pdf", "x.pdf", "image/jpeg"},
		{[]byte("%PDF-1.7 hello"), "", "a.pdf", "application/pdf"},
		{zip, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "a.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{zip, "", "a.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{[]byte("MZ\x90\x00binary"), "application/pdf", "run.pdf", "application/octet-stream"},
		{[]byte("<html><script>"), "text/plain", "a.txt", "text/html"},
	}
	for _, c := range cases {
		if got := sniff(c.data, c.declared, c.name); got != c.want {
			t.Errorf("%s (%s): got %s, want %s", c.name, c.declared, got, c.want)
		}
		if _, ok := attachmentTypes[sniff(c.data, c.declared, c.name)]; ok != (c.want != "application/octet-stream" && c.want != "text/html") {
			t.Errorf("%s allowed = %v", c.name, ok)
		}
	}
}

func TestPreview(t *testing.T) {
	if p := preview("text", "Hello\n\n  there", nil); p != "Hello there" {
		t.Fatalf("%q", p)
	}
	if p := preview("image", "", &Attachment{Filename: "plan.jpg"}); p != "📎 plan.jpg" {
		t.Fatalf("%q", p)
	}
}
