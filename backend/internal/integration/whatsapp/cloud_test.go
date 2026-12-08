package whatsapp

import (
	"errors"
	"net"
	"net/url"
	"testing"

	"github.com/Okemwag/rominopage/backend/internal/conversation"
	"github.com/Okemwag/rominopage/backend/internal/integration/meta"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want conversation.Class
	}{
		{&requestError{err: &net.OpError{Op: "dial", Err: errors.New("refused")}}, conversation.Transient},
		{errors.New("read: connection reset"), conversation.UnknownOutcome},
		{&meta.Error{Status: 429, Code: 130429}, conversation.RateLimited},
		{&meta.Error{Status: 400, Code: 131056}, conversation.RateLimited},
		{&meta.Error{Status: 401, Code: 190}, conversation.AuthorizationRequired},
		{&meta.Error{Status: 403, Code: 200}, conversation.AuthorizationRequired},
		{&meta.Error{Status: 500, Code: 131000}, conversation.UnknownOutcome},
		{&meta.Error{Status: 400, Code: 131026}, conversation.InvalidRequest},
		{&meta.Error{Status: 400, Code: 131047}, conversation.InvalidRequest},
	}
	for _, c := range cases {
		if got := classify(c.err).Class; got != c.want {
			t.Errorf("%v: got %s, want %s", c.err, got, c.want)
		}
	}
}

func TestMediaHost(t *testing.T) {
	c := NewClient("a", "b")
	for raw, want := range map[string]bool{
		"https://lookaside.fbsbx.com/whatsapp_business/attachments/?mid=1": true,
		"http://lookaside.fbsbx.com/x":                                     false,
		"https://fbsbx.com.evil.example/x":                                 false,
		"https://evil.example/lookaside.fbsbx.com":                         false,
		"https://graph.facebook.com/v26.0/123":                             true,
	} {
		u, _ := url.Parse(raw)
		if got := c.mediaHost(u); got != want {
			t.Errorf("%s: got %v", raw, got)
		}
	}
}

func TestTranslate(t *testing.T) {
	in := translate(rawMessage{From: "254711000111", ID: "wamid.1", Timestamp: "1700000000", Type: "image",
		Image: &media{ID: "m1", MimeType: "image/jpeg", Caption: "My ID"}, Context: struct {
			ID string `json:"id"`
		}{ID: "wamid.0"}}, "Achieng")
	if in.MediaID != "m1" || in.Text != "My ID" || in.ReplyToID != "wamid.0" || in.ProfileName != "Achieng" || in.Timestamp.Unix() != 1700000000 {
		t.Fatalf("image: %+v", in)
	}
	b := translate(rawMessage{Type: "button", Button: &struct {
		Text string `json:"text"`
	}{Text: "Yes please"}}, "")
	if b.Type != "interactive" || b.Text != "Yes please" {
		t.Fatalf("button: %+v", b)
	}
}

func TestReceiptClass(t *testing.T) {
	for code, want := range map[int]conversation.Class{
		130429: conversation.RateLimited, 131056: conversation.RateLimited,
		131005: conversation.AuthorizationRequired, 190: conversation.AuthorizationRequired,
		131026: conversation.InvalidRequest, 131047: conversation.InvalidRequest,
	} {
		if got := receiptClass(code); got != want {
			t.Errorf("receiptClass(%d) = %s, want %s", code, got, want)
		}
	}
}
