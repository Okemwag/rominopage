// Package notification renders transactional emails and stores in-app
// notifications (SPEC §2; B§27 via A§27).
package notification

import (
	"bytes"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

// Email is a rendered message.
type Email struct{ Subject, HTML, Text string }

type emailTemplate struct {
	subject string
	heading string
	body    string // text/template; also rendered into HTML paragraphs
	button  string // label; requires .Link
}

var emailTemplates = map[string]emailTemplate{
	"verify_email": {
		subject: "Confirm your email for SalesFlow",
		heading: "Confirm your email",
		body:    "Hi {{.Name}},\n\nConfirm this email address to finish setting up your SalesFlow account. The link expires in 48 hours.",
		button:  "Confirm email",
	},
	"password_reset": {
		subject: "Reset your SalesFlow password",
		heading: "Reset your password",
		body:    "Hi {{.Name}},\n\nSomeone asked to reset the password for this account. If it was you, choose a new password below. The link expires in 1 hour.\n\nIf you didn't ask, ignore this email; your password stays the same.",
		button:  "Choose a new password",
	},
	"mfa_code": {
		subject: "Your SalesFlow code: {{.Code}}",
		heading: "Your verification code",
		body:    "Hi {{.Name}},\n\nUse this code to {{.Purpose}}:\n\n{{.Code}}\n\nIt expires in 10 minutes. Never share it; SalesFlow staff will never ask for it.",
	},
	"invitation": {
		subject: "{{.InviterName}} invited you to {{.OrganizationName}} on SalesFlow",
		heading: "Join {{.OrganizationName}}",
		body:    "{{.InviterName}} invited you to join {{.OrganizationName}} on SalesFlow as {{.RoleName}}.\n\nThe invitation expires in 7 days.",
		button:  "Accept invitation",
	},
	"contact_verification": {
		subject: "Your verification code from {{.OrganizationName}}",
		heading: "Confirm your email address",
		body:    "{{.OrganizationName}} is confirming this email address for their records. Share this code with them only if you expected it:\n\n{{.Code}}\n\nIt expires in 30 minutes.",
	},
	"task_reminder": {
		subject: "Reminder: {{.Title}}",
		heading: "Task reminder",
		body:    "Hi {{.Name}},\n\n{{.Title}} is due {{.Due}}.",
		button:  "Open task",
	},
	"appointment_reminder": {
		subject: "Upcoming: {{.Title}} at {{.Starts}}",
		heading: "Appointment reminder",
		body:    "Hi {{.Name}},\n\n{{.Title}} starts {{.Starts}}{{if .Location}} at {{.Location}}{{end}}.",
		button:  "Open calendar",
	},
}

// RenderEmail renders a template with data. data must contain "Link" when
// the template has a button.
func RenderEmail(name string, data map[string]string) (Email, error) {
	t, ok := emailTemplates[name]
	if !ok {
		return Email{}, fmt.Errorf("notification: unknown email template %q", name)
	}
	subject, err := renderText(t.subject, data)
	if err != nil {
		return Email{}, err
	}
	heading, _ := renderText(t.heading, data)
	body, err := renderText(t.body, data)
	if err != nil {
		return Email{}, err
	}
	text := body
	if t.button != "" {
		text += "\n\n" + t.button + ": " + data["Link"]
	}
	text += "\n\n— SalesFlow"

	var html bytes.Buffer
	err = emailLayout.Execute(&html, map[string]any{
		"Heading": heading, "Paragraphs": strings.Split(body, "\n\n"), "Button": t.button, "Link": data["Link"], "Code": data["Code"],
	})
	return Email{Subject: subject, HTML: html.String(), Text: text}, err
}

func renderText(tpl string, data map[string]string) (string, error) {
	t, err := texttemplate.New("t").Option("missingkey=error").Parse(tpl)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

var emailLayout = htmltemplate.Must(htmltemplate.New("layout").Parse(`<!doctype html>
<html><body style="margin:0;padding:0;background:#0a0a0c;font-family:-apple-system,Segoe UI,Helvetica,Arial,sans-serif;color:#e5e5e5">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:32px 16px">
<tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#111114;border:1px solid #26262b;border-radius:16px;padding:32px">
<tr><td style="font-size:18px;font-weight:600;color:#fafafa;padding-bottom:24px">SalesFlow</td></tr>
<tr><td style="font-size:22px;font-weight:600;color:#fafafa;padding-bottom:16px">{{.Heading}}</td></tr>
{{range .Paragraphs}}{{if eq . $.Code}}<tr><td style="padding:8px 0 16px"><span style="display:inline-block;font-size:30px;letter-spacing:8px;font-weight:700;color:#fafafa;background:#1c1c22;border-radius:10px;padding:12px 18px">{{.}}</span></td></tr>{{else}}<tr><td style="font-size:15px;line-height:1.6;color:#a3a3a3;padding-bottom:12px">{{.}}</td></tr>{{end}}{{end}}
{{if .Button}}<tr><td style="padding:16px 0"><a href="{{.Link}}" style="display:inline-block;background:#3b82f6;color:#ffffff;text-decoration:none;font-weight:600;font-size:15px;padding:12px 22px;border-radius:8px">{{.Button}}</a></td></tr>
<tr><td style="font-size:12px;color:#737373;word-break:break-all">Or paste this link into your browser: {{.Link}}</td></tr>{{end}}
</table>
<p style="font-size:12px;color:#525252;margin-top:16px">You received this email because of activity on SalesFlow.</p>
</td></tr></table></body></html>`))
