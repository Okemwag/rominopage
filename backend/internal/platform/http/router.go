package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Okemwag/rominopage/backend/internal/platform/http/respond"
	mw "github.com/Okemwag/rominopage/backend/internal/platform/middleware"
	"github.com/Okemwag/rominopage/backend/internal/platform/requestinfo"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type ReadinessChecker interface {
	Check(context.Context) error
}

// Module contributes routes at one or more access levels by implementing any
// of PublicRoutes, UserRoutes and TenantRoutes.
type Module any

type publicRouter interface{ PublicRoutes(chi.Router) }
type userRouter interface{ UserRoutes(chi.Router) }
type tenantRouter interface{ TenantRoutes(chi.Router) }

// externalRouter serves provider webhooks and public forms (ADR 0007 §7):
// no cookies, no browser CSRF check and no app CORS; handlers answer CORS
// themselves where needed.
type externalRouter interface{ ExternalRoutes(chi.Router) }

// streamRouter mounts long-lived streams (SSE): authenticated and
// membership-checked, but without the request deadline (SPEC §9).
type streamRouter interface{ StreamRoutes(chi.Router) }

type Options struct {
	Log               *slog.Logger
	Readiness         ReadinessChecker
	WebOrigins        []string
	RequestTimeout    time.Duration
	MaxBodyBytes      int64
	RateLimitPerSec   float64
	RateLimitBurst    int
	TrustProxyHeaders bool
	// Metrics records request metrics (internal/platform/metrics); optional.
	Metrics func(http.Handler) http.Handler

	// SessionCookie is the name of the browser session cookie (CSRF check).
	SessionCookie string
	// Authenticate attaches the caller's identity when present; never rejects.
	Authenticate func(http.Handler) http.Handler
	// RequireAuth rejects anonymous requests.
	RequireAuth func(http.Handler) http.Handler
	// RequireMembership resolves the tenant principal for organization routes.
	RequireMembership func(http.Handler) http.Handler
	// TenantMiddleware runs after membership resolution (e.g. idempotency).
	TenantMiddleware []func(http.Handler) http.Handler
	Modules          []Module
}

// NewRouter applies middleware in the order of spec §42.2:
// request ID, panic recovery, logging, security headers, body limit, CORS,
// rate limiting, then (from Phase 2) authentication, tenant resolution,
// membership verification and authorization inside the organization routes.
func NewRouter(opts Options) http.Handler {
	router := chi.NewRouter()
	if opts.TrustProxyHeaders {
		// Only behind Google's load balancer (or the web proxy, which forwards
		// its last two entries); otherwise clients choose their rate-limit key.
		router.Use(clientIP)
	}
	if opts.Metrics != nil {
		router.Use(opts.Metrics)
	}
	router.Use(chimw.RequestID, mw.EchoRequestID, requestinfo.Middleware, mw.Recover(opts.Log), mw.AccessLog(opts.Log), mw.SecurityHeaders)
	router.NotFound(notFound)
	router.MethodNotAllowed(methodNotAllowed)

	// Operational probes: unversioned, unauthenticated, not rate limited.
	router.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		respond.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := opts.Readiness.Check(r.Context()); err != nil {
			opts.Log.WarnContext(r.Context(), "readiness failed", "error", err)
			respond.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		respond.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	limiter := mw.NewRateLimiter(opts.RateLimitPerSec, opts.RateLimitBurst)
	router.Route("/v1", func(root chi.Router) {
		// CORS stays at the root so preflights reach it; it only answers the
		// app's own origins, and external handlers answer theirs.
		// Public form and webhook routes skip both: forms answer CORS
		// themselves without credentials and limit per form; webhooks come
		// from a few provider IPs that a per-IP limit would throttle.
		root.Use(mw.MaxBodyBytes(opts.MaxBodyBytes), unlessExternal(mw.CORS(opts.WebOrigins)), unlessExternal(limiter.Middleware))
		root.NotFound(notFound)
		root.MethodNotAllowed(methodNotAllowed)
		root.Group(func(r chi.Router) {
			r.Use(chimw.Timeout(opts.RequestTimeout))
			for _, m := range opts.Modules {
				if e, ok := m.(externalRouter); ok {
					e.ExternalRoutes(r)
				}
			}
		})
		root.Group(func(v1 chi.Router) {
			v1.Use(mw.OriginCheck(opts.WebOrigins, opts.SessionCookie))
			if opts.Authenticate != nil {
				v1.Use(opts.Authenticate)
			}

			// Long-lived streams have no deadline and must not hold a database
			// transaction open for the life of the connection (spec §42.2).
			if opts.RequireAuth != nil && opts.RequireMembership != nil {
				streams := v1.With(opts.RequireAuth, opts.RequireMembership)
				for _, m := range opts.Modules {
					if s, ok := m.(streamRouter); ok {
						s.StreamRoutes(streams)
					}
				}
			}
			// Request/response routes get a deadline.
			v1.Group(func(r chi.Router) {
				r.Use(chimw.Timeout(opts.RequestTimeout))
				r.Get("/system", func(w http.ResponseWriter, r *http.Request) {
					respond.Data(w, r, http.StatusOK, map[string]string{
						"name": "salesflow", "api_version": "v1", "status": "foundation",
					})
				})
				mountModules(r, opts)
			})
		})
	})
	return otelhttp.NewHandler(router, "http.server")
}

func mountModules(r chi.Router, opts Options) {
	for _, m := range opts.Modules {
		if p, ok := m.(publicRouter); ok {
			p.PublicRoutes(r)
		}
	}
	if opts.RequireAuth == nil {
		return
	}
	r.Group(func(r chi.Router) {
		r.Use(opts.RequireAuth)
		for _, m := range opts.Modules {
			if u, ok := m.(userRouter); ok {
				u.UserRoutes(r)
			}
		}
		if opts.RequireMembership == nil {
			return
		}
		r.Route("/organizations/{organization_id}", func(r chi.Router) {
			r.Use(opts.RequireMembership)
			for _, mw := range opts.TenantMiddleware {
				r.Use(mw)
			}
			for _, m := range opts.Modules {
				if t, ok := m.(tenantRouter); ok {
					t.TenantRoutes(r)
				}
			}
		})
	})
}

func notFound(w http.ResponseWriter, r *http.Request) {
	respond.Error(w, r, http.StatusNotFound, respond.CodeNotFound, "The requested resource was not found.")
}

func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	respond.Error(w, r, http.StatusMethodNotAllowed, respond.CodeMethodNotAllowed, "This method is not allowed for the resource.")
}

// externalPrefixes are the routes mounted by ExternalRoutes.
var externalPrefixes = []string{"/v1/public/", "/v1/webhooks/"}

func unlessExternal(m func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		wrapped := m(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range externalPrefixes {
				if strings.HasPrefix(r.URL.Path, p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			wrapped.ServeHTTP(w, r)
		})
	}
}

// clientIP sets RemoteAddr from X-Forwarded-For as Google Cloud load
// balancers write it: "<anything the client sent>, <client>, <load balancer>".
// Entries left of the client are client-controlled, so the second from the
// right is used. A single entry can't have come from the load balancer, so it
// is ignored. Repeated header lines are joined in order before parsing.
func clientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := forwardedClient(strings.Join(r.Header.Values("X-Forwarded-For"), ",")); ip != "" {
			r.RemoteAddr = ip
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedClient(xff string) string {
	parts := strings.Split(xff, ",")
	if len(parts) < 2 {
		return ""
	}
	ip := strings.TrimSpace(parts[len(parts)-2])
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}
