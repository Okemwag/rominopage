// Package meta is the Meta Lead Ads adapter (E13; SPEC §10; ADR 0007 §8):
// OAuth, pages and lead forms, verified webhooks and reconciliation.
// Provider JSON stays inside this package.
package meta

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// GraphVersion is pinned; bump deliberately after reading Meta's changelog.
const GraphVersion = "v26.0"

// Scopes requested at connect: list pages, subscribe them to leadgen
// webhooks, read forms and retrieve leads.
var Scopes = []string{"pages_show_list", "pages_read_engagement", "pages_manage_metadata", "pages_manage_ads", "leads_retrieval"}

// Graph is a minimal Graph API client. BaseURL and DialogURL are fields so
// tests can point them at a fake server.
type Graph struct {
	AppID, AppSecret string
	BaseURL          string // https://graph.facebook.com/v26.0
	DialogURL        string // https://www.facebook.com/v26.0/dialog/oauth
	HTTP             *http.Client
}

func NewGraph(appID, appSecret string) *Graph {
	return &Graph{AppID: appID, AppSecret: appSecret,
		BaseURL:   "https://graph.facebook.com/" + GraphVersion,
		DialogURL: "https://www.facebook.com/" + GraphVersion + "/dialog/oauth",
		// Graph never redirects API calls; following one could carry the
		// access token to another host.
		HTTP: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Configured reports whether an app ID and secret are set.
func (g *Graph) Configured() bool { return g != nil && g.AppID != "" && g.AppSecret != "" }

// Error is a Graph API error.
type Error struct {
	Status  int
	Code    int    `json:"code"`
	Subcode int    `json:"error_subcode"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("graph: %d code=%d subcode=%d: %s", e.Status, e.Code, e.Subcode, e.Message)
}

// AuthError reports a revoked or expired token or a missing permission: the
// integration must be reconnected, and retrying won't help.
func AuthError(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	return e.Code == 190 || e.Code == 102 || e.Code == 10 || (e.Code >= 200 && e.Code < 300)
}

// AuthURL is the Facebook Login dialog the user is sent to.
func (g *Graph) AuthURL(redirectURI, state string) string {
	v := url.Values{"client_id": {g.AppID}, "redirect_uri": {redirectURI}, "state": {state},
		"response_type": {"code"}, "scope": {strings.Join(Scopes, ",")}}
	return g.DialogURL + "?" + v.Encode()
}

func (g *Graph) proof(token string) string {
	m := hmac.New(sha256.New, []byte(g.AppSecret))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

// call performs a Graph request. Tokens go in the query with appsecret_proof,
// never in logs: errors carry Graph's message only.
func (g *Graph) call(ctx context.Context, method, path string, params url.Values, token string, out any) error {
	if params == nil {
		params = url.Values{}
	}
	if token != "" {
		params.Set("access_token", token)
		params.Set("appsecret_proof", g.proof(token))
	}
	base, err := url.Parse(g.BaseURL)
	if err != nil {
		return err
	}
	target := base.JoinPath(path)
	if strings.HasPrefix(path, "https://") || strings.HasPrefix(path, "http://") {
		// A paging "next" link: only ever follow it on the Graph host.
		if target, err = url.Parse(path); err != nil || target.Host != base.Host || target.Scheme != base.Scheme {
			return errors.New("graph: refusing a paging link to another host")
		}
	}
	var body io.Reader
	if method == http.MethodGet {
		q := target.Query()
		for k, v := range params {
			q[k] = v
		}
		target.RawQuery = q.Encode()
	} else {
		body = strings.NewReader(params.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := g.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("graph: %s %s: %w", method, path, redact(err))
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var env struct {
			Error *Error `json:"error"`
		}
		if json.Unmarshal(raw, &env) == nil && env.Error != nil {
			env.Error.Status = res.StatusCode
			return env.Error
		}
		return &Error{Status: res.StatusCode, Message: http.StatusText(res.StatusCode)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// redact drops the URL (which carries the token) from transport errors.
func redact(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("%s: %w", ue.Op, ue.Err)
	}
	return err
}

// ExchangeCode turns the OAuth code into a long-lived user token.
func (g *Graph) ExchangeCode(ctx context.Context, code, redirectURI string) (token string, expires time.Time, err error) {
	var short struct {
		AccessToken string `json:"access_token"`
	}
	if err := g.call(ctx, http.MethodGet, "/oauth/access_token", url.Values{"client_id": {g.AppID}, "client_secret": {g.AppSecret},
		"redirect_uri": {redirectURI}, "code": {code}}, "", &short); err != nil {
		return "", time.Time{}, err
	}
	var long struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := g.call(ctx, http.MethodGet, "/oauth/access_token", url.Values{"grant_type": {"fb_exchange_token"}, "client_id": {g.AppID},
		"client_secret": {g.AppSecret}, "fb_exchange_token": {short.AccessToken}}, "", &long); err != nil {
		return "", time.Time{}, err
	}
	if long.ExpiresIn > 0 {
		expires = time.Now().Add(time.Duration(long.ExpiresIn) * time.Second)
	}
	return long.AccessToken, expires, nil
}

// Me is the connecting Facebook user.
func (g *Graph) Me(ctx context.Context, token string) (id, name string, err error) {
	var me struct{ ID, Name string }
	err = g.call(ctx, http.MethodGet, "/me", url.Values{"fields": {"id,name"}}, token, &me)
	return me.ID, me.Name, err
}

// Page is a Facebook page the user manages, with its page token.
type Page struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AccessToken string `json:"access_token"`
}

// Pages lists the user's pages. Page tokens from a long-lived user token
// don't expire.
func (g *Graph) Pages(ctx context.Context, userToken string) ([]Page, error) {
	var out []Page
	next := "/me/accounts"
	params := url.Values{"fields": {"id,name,access_token"}, "limit": {"100"}}
	for i := 0; next != "" && i < 10; i++ {
		var res struct {
			Data   []Page `json:"data"`
			Paging struct {
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := g.call(ctx, http.MethodGet, next, params, userToken, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Data...)
		next, params = res.Paging.Next, nil
	}
	return out, nil
}

// SubscribePage subscribes the app to the page's leadgen webhooks.
func (g *Graph) SubscribePage(ctx context.Context, pageID, pageToken string) error {
	var res struct {
		Success bool `json:"success"`
	}
	if err := g.call(ctx, http.MethodPost, "/"+url.PathEscape(pageID)+"/subscribed_apps",
		url.Values{"subscribed_fields": {"leadgen"}}, pageToken, &res); err != nil {
		return err
	}
	if !res.Success {
		return errors.New("graph: page subscription was not confirmed")
	}
	return nil
}

// Question is one field of a lead form.
type Question struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

// Form is a lead form on a page.
type Form struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	Questions []Question `json:"questions"`
}

func (g *Graph) Forms(ctx context.Context, pageID, pageToken string) ([]Form, error) {
	var out []Form
	next := "/" + url.PathEscape(pageID) + "/leadgen_forms"
	params := url.Values{"fields": {"id,name,status,questions"}, "limit": {"100"}}
	for i := 0; next != "" && i < 10; i++ {
		var res struct {
			Data   []Form `json:"data"`
			Paging struct {
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := g.call(ctx, http.MethodGet, next, params, pageToken, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Data...)
		next, params = res.Paging.Next, nil
	}
	return out, nil
}

// Lead is one lead form submission.
type Lead struct {
	ID           string
	CreatedTime  time.Time
	FormID       string
	AdID         string
	AdName       string
	AdsetID      string
	CampaignID   string
	CampaignName string
	Platform     string
	Fields       []Answer
}

// Answer is one submitted field; multi-value answers are joined.
type Answer struct {
	Name, Value string
}

type rawLead struct {
	ID           string `json:"id"`
	CreatedTime  string `json:"created_time"`
	FormID       string `json:"form_id"`
	AdID         string `json:"ad_id"`
	AdName       string `json:"ad_name"`
	AdsetID      string `json:"adset_id"`
	CampaignID   string `json:"campaign_id"`
	CampaignName string `json:"campaign_name"`
	Platform     string `json:"platform"`
	FieldData    []struct {
		Name   string   `json:"name"`
		Values []string `json:"values"`
	} `json:"field_data"`
}

func (r rawLead) lead() Lead {
	l := Lead{ID: r.ID, FormID: r.FormID, AdID: r.AdID, AdName: r.AdName, AdsetID: r.AdsetID, CampaignID: r.CampaignID,
		CampaignName: r.CampaignName, Platform: r.Platform}
	// Graph uses "2026-12-07T06:00:00+0000".
	for _, layout := range []string{"2006-01-02T15:04:05-0700", time.RFC3339} {
		if t, err := time.Parse(layout, r.CreatedTime); err == nil {
			l.CreatedTime = t
			break
		}
	}
	for _, f := range r.FieldData {
		l.Fields = append(l.Fields, Answer{Name: f.Name, Value: strings.Join(f.Values, ", ")})
	}
	return l
}

const leadFields = "id,created_time,form_id,ad_id,ad_name,adset_id,campaign_id,campaign_name,platform,field_data"

// GetLead fetches one lead by its leadgen ID.
func (g *Graph) GetLead(ctx context.Context, leadgenID, pageToken string) (Lead, error) {
	var r rawLead
	err := g.call(ctx, http.MethodGet, "/"+url.PathEscape(leadgenID), url.Values{"fields": {leadFields}}, pageToken, &r)
	return r.lead(), err
}

// FormLeads lists a form's leads created after since (reconciliation).
// complete reports whether every page was read (no paging link left).
func (g *Graph) FormLeads(ctx context.Context, formID, pageToken string, since time.Time, maxPages int) (leads []Lead, complete bool, err error) {
	filter := fmt.Sprintf(`[{"field":"time_created","operator":"GREATER_THAN","value":%s}]`, strconv.FormatInt(since.Unix(), 10))
	next := "/" + url.PathEscape(formID) + "/leads"
	params := url.Values{"fields": {leadFields}, "filtering": {filter}, "limit": {"100"}}
	var out []Lead
	for i := 0; next != "" && i < maxPages; i++ {
		var res struct {
			Data   []rawLead `json:"data"`
			Paging struct {
				Next string `json:"next"`
			} `json:"paging"`
		}
		if err := g.call(ctx, http.MethodGet, next, params, pageToken, &res); err != nil {
			return nil, false, err
		}
		for _, r := range res.Data {
			out = append(out, r.lead())
		}
		next, params = res.Paging.Next, nil
	}
	return out, next == "", nil
}

// VerifySignature checks X-Hub-Signature-256 ("sha256=<hex>") over the raw
// body in constant time.
func VerifySignature(appSecret string, body []byte, header string) bool {
	sig, ok := strings.CutPrefix(header, "sha256=")
	if !ok || appSecret == "" {
		return false
	}
	want, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	m := hmac.New(sha256.New, []byte(appSecret))
	m.Write(body)
	return hmac.Equal(m.Sum(nil), want)
}
