// Package requestinfo carries per-request metadata (request ID, client IP,
// user agent) to code that records it, such as audit logs and sessions.
package requestinfo

import (
	"context"
	"net"
	"net/http"
	"net/netip"

	chimw "github.com/go-chi/chi/v5/middleware"
)

type Info struct {
	RequestID string
	IP        *netip.Addr
	UserAgent string
}

type key struct{}

func With(ctx context.Context, info Info) context.Context { return context.WithValue(ctx, key{}, info) }

func From(ctx context.Context) Info {
	info, _ := ctx.Value(key{}).(Info)
	return info
}

// Middleware records Info for every request. Mount after chi's RequestID
// (and RealIP when behind a trusted proxy).
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := Info{RequestID: chimw.GetReqID(r.Context()), UserAgent: truncate(r.UserAgent(), 512)}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if addr, err := netip.ParseAddr(host); err == nil {
			info.IP = &addr
		}
		next.ServeHTTP(w, r.WithContext(With(r.Context(), info)))
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
