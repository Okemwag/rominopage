package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/app"
	"github.com/Okemwag/rominopage/backend/internal/authorization"
	"github.com/Okemwag/rominopage/backend/internal/identity"
	"github.com/Okemwag/rominopage/backend/internal/lead"
	"github.com/Okemwag/rominopage/backend/internal/organization"
	"github.com/Okemwag/rominopage/backend/internal/pipeline"
	httpapi "github.com/Okemwag/rominopage/backend/internal/platform/http"
	"github.com/Okemwag/rominopage/backend/internal/platform/ids"
	"github.com/Okemwag/rominopage/backend/internal/platform/jobs"
	"github.com/Okemwag/rominopage/backend/internal/platform/mail"
	"github.com/Okemwag/rominopage/backend/internal/platform/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

const webOrigin = "http://localhost:3000"

// Meta app settings for the fake Graph server (acquisition_test.go).
const (
	testMetaAppID  = "test-app"
	testMetaSecret = "test-app-secret"
	testMetaVerify = "test-verify-token"
)

var fastHasher = security.Hasher{Params: security.Argon2Params{MemoryKiB: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}}

var quiet = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))

type services struct {
	identity *identity.Service
	org      *organization.Service
	authz    *authorization.Service
}

func newServices(t *testing.T, e *env) services {
	t.Helper()
	inserter, err := river.NewClient[pgx.Tx](riverpgxv5.New(e.app), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	idSvc, err := identity.NewService(e.app, fastHasher, time.Hour, inserter)
	if err != nil {
		t.Fatal(err)
	}
	return services{identity: idSvc, org: organization.NewService(e.app, inserter, pipeline.Seeder{}, lead.Seeder{}), authz: authorization.NewService(e.app)}
}

// newTenant registers a user and creates an organization they own.
func newTenant(t *testing.T, ctx context.Context, s services, name string) (orgID, userID uuid.UUID) {
	t.Helper()
	user, _, err := s.identity.Register(ctx, identity.RegisterInput{
		Email: "owner-" + ids.New().String()[24:] + "@example.com", Password: "correct horse battery", FullName: name + " Owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	org, err := s.org.Create(ctx, user.ID, organization.CreateInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return org.ID, user.ID
}

// stack is the real router plus a running worker with an in-memory mailer.
type stack struct {
	srv    *httptest.Server
	mailer *recordingMailer
	app    *app.Services
}

// apiServer runs the full app wiring against the test database.
func apiServer(t *testing.T, e *env) *httptest.Server { return newStack(t, e).srv }

func newStack(t *testing.T, e *env) *stack {
	t.Helper()
	inserter, err := river.NewClient[pgx.Tx](riverpgxv5.New(e.app), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	services, err := app.New(e.app, inserter, quiet, app.Config{Hasher: fastHasher, SessionTTL: time.Hour, WebBaseURL: webOrigin,
		MetaAppID: testMetaAppID, MetaAppSecret: testMetaSecret, MetaVerifyToken: testMetaVerify})
	if err != nil {
		t.Fatal(err)
	}
	mailer := &recordingMailer{}
	workers := river.NewWorkers()
	if err := services.RegisterWorkers(workers, mailer); err != nil {
		t.Fatal(err)
	}
	queues, _ := jobs.QueueConfig(nil)
	client, err := river.NewClient(riverpgxv5.New(e.app), &river.Config{Logger: quiet, Workers: workers, Queues: queues,
		FetchCooldown: 20 * time.Millisecond, FetchPollInterval: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.NewRouter(services.RouterOptions(httpapi.Options{
		Log: quiet, Readiness: noopReady{}, WebOrigins: []string{webOrigin},
		RequestTimeout: 10 * time.Second, MaxBodyBytes: 1 << 20, RateLimitPerSec: 1000, RateLimitBurst: 1000,
	})))
	t.Cleanup(func() {
		srv.Close()
		stop, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = client.Stop(stop)
		cancel()
	})
	return &stack{srv: srv, mailer: mailer, app: services}
}

type recordingMailer struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (m *recordingMailer) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

// count is how many emails have been sent so far (the worker appends
// concurrently, so read it under the lock).
func (m *recordingMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// waitFor returns the newest email to `to` whose text matches re, waiting up
// to 10 s for the worker, and the first capture group.
func (m *recordingMailer) waitFor(t *testing.T, to string, re *regexp.Regexp, after int) (string, int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		for i := len(m.sent) - 1; i >= after && i >= 0; i-- {
			if m.sent[i].To == to {
				if g := re.FindStringSubmatch(m.sent[i].Text); g != nil {
					m.mu.Unlock()
					return g[1], i + 1
				}
			}
		}
		m.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no email to %s matching %s", to, re)
	return "", 0
}

var (
	// The code sits on its own line; matching anywhere could pick up digits in
	// an organization name (e.g. "Org 123456") and make tests flaky.
	reCode  = regexp.MustCompile(`(?m)^\s*(\d{6})\s*$`)
	reToken = regexp.MustCompile(`token=([A-Za-z0-9_\-%]+)`)
)

type noopReady struct{}

func (noopReady) Check(context.Context) error { return nil }

// client is a browser-like API client with a cookie jar.
type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, srv *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	// Redirects (the Meta OAuth callback) are inspected, not followed.
	return &client{t: t, base: srv.URL, http: &http.Client{Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type response struct {
	Status int
	Body   map[string]any
	Raw    []byte
	Header http.Header
}

func (c *client) do(method, path string, body any, headers ...string) response {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		req.Header.Set("Origin", webOrigin)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		// Errorf, not Fatal: do runs inside goroutines in the concurrency tests,
		// and FailNow may only be called from the test goroutine.
		c.t.Errorf("%s %s: %v", method, path, err)
		return response{}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := response{Status: res.StatusCode, Raw: raw, Header: res.Header}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

func (r response) data() map[string]any {
	d, _ := r.Body["data"].(map[string]any)
	return d
}

func (r response) list() []any {
	d, _ := r.Body["data"].([]any)
	return d
}

func (r response) code() string {
	c, _ := r.Body["code"].(string)
	return c
}

func expectStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status %d, want %d: %s", r.Status, want, r.Raw)
	}
}
