package auth

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
)

// DevOriginEnv names the environment variable that opts in to one additional
// browser origin, normally the Vite dev server ("http://localhost:5173"). It is
// unset in normal use: whatever is served at that origin can read the auth
// token, and any local program may claim the port.
const DevOriginEnv = "ARCANUM_DEV_ORIGIN"

const (
	// dashboardHostname is the /etc/hosts name that host setup maps to loopback.
	dashboardHostname = "arcanum"
	localhostName     = "localhost"
	originHeader      = "Origin"
	// opaqueOrigin is what a browser sends for a sandboxed frame or a local
	// file. Any page can produce it, so it can never be trusted.
	opaqueOrigin = "null"
	schemeHTTP   = "http"
	schemeHTTPS  = "https"
)

// UsableOrigins returns origins without empty entries and without the opaque
// "null" origin, which any page on any site can send.
func UsableOrigins(origins []string) []string {
	usable := make([]string, 0, len(origins))
	for _, origin := range origins {
		trimmed := strings.TrimSpace(origin)
		if trimmed != "" && !strings.EqualFold(trimmed, opaqueOrigin) {
			usable = append(usable, origin)
		}
	}
	return usable
}

// NamesDashboardHost reports whether one of origins is an http(s) origin of the
// bare dashboard hostname.
func NamesDashboardHost(origins []string) bool {
	return hostsOf(origins)[dashboardHostname]
}

// DevOrigin returns the origin named by DevOriginEnv in the form browsers send
// it, or "" when the variable is unset or is not an http(s) origin.
func DevOrigin() string {
	u, err := url.Parse(strings.TrimSpace(os.Getenv(DevOriginEnv)))
	if err != nil || u.Host == "" || !isHTTPScheme(u.Scheme) {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// IsLoopbackHost reports whether host, given without a port, is localhost or a
// loopback IP address.
func IsLoopbackHost(host string) bool {
	host = normalizeHost(host)
	if host == localhostName {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// HostMiddleware rejects requests whose Host header does not name this daemon.
// It stops DNS rebinding, where a page on an attacker's domain re-points that
// domain at the daemon and so becomes same-origin with it. Ports are ignored,
// because a forwarded local port may be any port.
//
// The bare dashboard hostname is a name an attacker on the network can answer
// for. It is accepted over TLS, where that attacker has no trusted certificate,
// and otherwise only when namePinned says this machine's hosts file, which the
// browser reads, maps it to loopback.
//
// The hosts of allowedOrigins are accepted as well: those origins may already
// read the auth token through CORS, so this gives them nothing new.
func HostMiddleware(listenAddress string, namePinned bool, allowedOrigins ...string) func(http.Handler) http.Handler {
	listenHost := normalizeHost(listenAddress)
	originHosts := hostsOf(allowedOrigins)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := hostWithoutPort(r.Host)
			trustedName := host == dashboardHostname && (namePinned || r.TLS != nil)
			if !trustedName && !isAllowedHost(host, listenHost) && !originHosts[host] {
				http.Error(w, "unrecognized Host header", http.StatusMisdirectedRequest)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostsOf returns the normalized hosts of the http(s) origins in origins. An
// entry without a host, such as "*" or "null", contributes nothing.
func hostsOf(origins []string) map[string]bool {
	hosts := make(map[string]bool, len(origins))
	for _, origin := range origins {
		u, err := url.Parse(strings.TrimSpace(origin))
		if err != nil || u.Hostname() == "" || !isHTTPScheme(u.Scheme) {
			continue
		}
		hosts[normalizeHost(u.Hostname())] = true
	}
	return hosts
}

func isHTTPScheme(scheme string) bool {
	return scheme == schemeHTTP || scheme == schemeHTTPS
}

// isAllowedHost decides on normalized hosts. A wildcard listener is reachable
// on every address of the machine, so any IP literal is accepted there; that is
// safe because rebinding needs a domain name in the Host header.
func isAllowedHost(host, listenHost string) bool {
	if host == "" {
		return false
	}
	if IsLoopbackHost(host) || host == listenHost {
		return true
	}
	listenIP := net.ParseIP(listenHost)
	return listenIP != nil && listenIP.IsUnspecified() && net.ParseIP(host) != nil
}

// OriginChecker returns a WebSocket CheckOrigin function. It accepts requests
// without an Origin header (non-browser clients), same-origin requests, and
// requests from allowedOrigins, compared exactly as the CORS check does. Empty
// and "null" entries are ignored. Same-origin includes the scheme.
func OriginChecker(allowedOrigins ...string) func(*http.Request) bool {
	allowed := UsableOrigins(allowedOrigins)
	return func(r *http.Request) bool {
		origin := r.Header.Get(originHeader)
		if origin == "" {
			return true
		}
		if slices.Contains(allowed, origin) {
			return true
		}
		u, err := url.Parse(origin)
		return err == nil && u.Host != "" && u.Scheme == requestScheme(r) && strings.EqualFold(u.Host, r.Host)
	}
}

// requestScheme is the scheme the client used to reach this server.
func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return schemeHTTPS
	}
	return schemeHTTP
}

func hostWithoutPort(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return normalizeHost(host)
	}
	return normalizeHost(hostport)
}

// normalizeHost lowercases a host and strips the brackets of an IPv6 literal.
func normalizeHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return host[1 : len(host)-1]
	}
	return host
}
