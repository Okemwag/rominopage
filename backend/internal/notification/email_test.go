package notification

import (
	"strings"
	"testing"
)

func TestRenderEmail(t *testing.T) {
	e, err := RenderEmail("verify_email", map[string]string{"Name": "Amina <script>", "Link": "https://app.example/verify-email?token=abc"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.Text, "https://app.example/verify-email?token=abc") || !strings.Contains(e.HTML, "Confirm email") {
		t.Fatalf("missing link or button: %+v", e)
	}
	if strings.Contains(e.HTML, "<script>") {
		t.Fatal("HTML not escaped")
	}
	e, err = RenderEmail("mfa_code", map[string]string{"Name": "A", "Code": "123456", "Purpose": "sign in"})
	if err != nil || !strings.Contains(e.Subject, "123456") || !strings.Contains(e.HTML, "letter-spacing:8px") {
		t.Fatalf("code email: %+v %v", e, err)
	}
	if _, err := RenderEmail("invitation", map[string]string{"OrganizationName": "X"}); err == nil {
		t.Fatal("missing data should fail")
	}
}
