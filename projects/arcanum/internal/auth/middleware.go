package auth

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

const (
	healthPath  = "/api/health"
	versionPath = "/api/version"
)

// TokenQueryParam is the query parameter that may carry the auth token, as on
// WebSocket URLs, which cannot send an Authorization header.
const TokenQueryParam = "token"

// TokenMetaName is the <meta> element of the dashboard's page that carries the
// auth token.
const TokenMetaName = "arc-auth-token"

// redactedValue replaces a secret in anything written to the log.
const redactedValue = "REDACTED"

// RedactedRequestURI returns the request's path and query for logging, with the
// value of every token parameter replaced. The log file outlives the request and
// is readable by anything that can read the user's files, so the token must not
// reach it. A query that does not parse is dropped whole rather than logged raw.
func RedactedRequestURI(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return r.URL.EscapedPath()
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return r.URL.EscapedPath() + "?" + redactedValue
	}
	if !query.Has(TokenQueryParam) {
		return r.URL.EscapedPath() + "?" + r.URL.RawQuery
	}
	query.Set(TokenQueryParam, redactedValue)
	return r.URL.EscapedPath() + "?" + query.Encode()
}

// AuthMiddleware returns HTTP middleware that validates requests against the
// provided token. Requests to /api/health and /api/version are exempt from authentication.
// The token may be supplied via an Authorization header (Bearer <token>) or
// a "token" query parameter.
func AuthMiddleware(token string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isExemptPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			if extractToken(r) == token {
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		})
	}
}

// isExemptPath returns true for paths that do not require authentication.
// /api/version is exempt (exact match only; /api/version/changelog stays gated)
// so a tab holding a stale per-daemon token can still discover a restarted
// daemon's version. It exposes only the version string and what the platform
// supports, its operating system included. A trailing slash is a different path
// and is not exempt.
func isExemptPath(path string) bool {
	return path == healthPath || path == versionPath
}

// extractToken attempts to read the auth token from the request in priority
// order: Authorization header, query parameter.
func extractToken(r *http.Request) string {
	// 1. Authorization: Bearer <token>
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	// 2. ?token=<token>
	return r.URL.Query().Get(TokenQueryParam)
}
