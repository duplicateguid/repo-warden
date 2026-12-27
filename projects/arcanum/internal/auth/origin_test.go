package auth

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const (
	testDevOrigin = "http://localhost:5173"
	wildcardIPv4  = "0.0.0.0"
	lanAddress    = "192.168.1.10"
)

func TestDevOrigin(t *testing.T) {
	tests := []struct{ name, value, want string }{
		{"unset", "", ""},
		{"origin", testDevOrigin, testDevOrigin},
		{"trailing slash, case and space", " HTTP://LocalHost:5173/ ", testDevOrigin},
		{"no scheme", "localhost:5173", ""},
		{"boolean", "true", ""},
		{"wildcard", "*", ""},
		{"other scheme", "file://localhost", ""},
		{"unparsable", "http://[::1", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(DevOriginEnv, tc.value)
			if got := DevOrigin(); got != tc.want {
				t.Errorf("DevOrigin() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsLoopbackHost(t *testing.T) {
	tests := map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "127.0.1.1": true,
		"::1": true, "[::1]": true,
		"": false, wildcardIPv4: false, "::": false, lanAddress: false, "localhost.evil.test": false,
	}
	for host, want := range tests {
		if got := IsLoopbackHost(host); got != want {
			t.Errorf("IsLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestHostMiddleware(t *testing.T) {
	const loopback = "127.0.0.1"
	tests := []struct {
		name, listen, host string
		allowed            bool
	}{
		{"localhost", loopback, "localhost", true},
		{"forwarded port", loopback, "localhost:8443", true},
		{"IPv4 loopback", loopback, "127.0.0.1:8420", true},
		{"IPv6 loopback", loopback, "[::1]:8420", true},
		{"IPv6 loopback without port", loopback, "[::1]", true},
		{"unset listen address", "", "localhost:8420", true},
		{"rebound domain", loopback, "evil.test:8420", false},
		{"loopback prefix domain", loopback, "127.0.0.1.evil.test", false},
		{"dashboard prefix domain", loopback, "arcanum.evil.test", false},
		{"empty host", loopback, "", false},
		{"port only", "", ":8420", false},
		{"LAN address on a loopback listener", loopback, lanAddress, false},
		{"configured LAN address", lanAddress, "192.168.1.10:8420", true},
		{"other LAN address", lanAddress, "192.168.1.11:8420", false},
		{"configured hostname", "vm.lan", "VM.lan:8420", true},
		{"configured IPv6", "[fd00::1]", "[fd00::1]:8420", true},
		{"wildcard IPv4 by address", wildcardIPv4, "192.168.1.10:8420", true},
		{"wildcard IPv6 by address", "::", "[fd00::1]:8420", true},
		{"wildcard by domain", wildcardIPv4, "evil.test:8420", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reached := false
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()
			HostMiddleware(tc.listen, false)(next).ServeHTTP(rec, req)

			wantStatus := http.StatusMisdirectedRequest
			if tc.allowed {
				wantStatus = http.StatusOK
			}
			if reached != tc.allowed || rec.Code != wantStatus {
				t.Errorf("reached = %v, status = %d; want %v, %d", reached, rec.Code, tc.allowed, wantStatus)
			}
		})
	}
}

func TestOriginChecker(t *testing.T) {
	const host = "localhost:8420"
	tests := []struct {
		name, devOrigin, host, origin string
		want                          bool
	}{
		{"no origin", "", host, "", true},
		{"same origin", "", host, "https://localhost:8420", true},
		{"same origin, default port", "", "arcanum", "https://Arcanum", true},
		{"port forward", "", "localhost:8443", "https://localhost:8443", true},
		{"other port", "", host, "http://localhost:3000", false},
		{"other site", "", host, "https://evil.test", false},
		{"opaque origin", "", host, "null", false},
		{"opaque origin, empty host", "", "", "null", false},
		{"unparsable origin", "", host, "http://[::1", false},
		{"dev origin while disabled", "", host, testDevOrigin, false},
		{"dev origin while enabled", testDevOrigin, host, testDevOrigin, true},
		{"other site while dev enabled", testDevOrigin, host, "https://evil.test", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			scheme := schemeHTTP
			if strings.HasPrefix(tc.origin, schemeHTTPS) {
				scheme = schemeHTTPS
			}
			req := httptest.NewRequest(http.MethodGet, scheme+"://localhost/", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set(originHeader, tc.origin)
			}
			if got := OriginChecker(tc.devOrigin)(req); got != tc.want {
				t.Errorf("allowed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestHostMiddleware_AllowedOrigins(t *testing.T) {
	origins := []string{"https://Dash.example.com", "http://proxy.test:9000/", "http://[fd00::1]:8420", "*", "null", "", "http://[::1", "app://desktop"}
	tests := map[string]bool{
		"dash.example.com":         true,
		"DASH.example.com:8443":    true,
		"proxy.test":               true,
		"[fd00::1]:8420":           true,
		"localhost":                true,
		"example.com":              false,
		"dash.example.com.evil.io": false,
		"desktop":                  false,
		"null":                     false,
		"*":                        false,
		"":                         false,
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for host, allowed := range tests {
		t.Run("host="+host, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = host
			rec := httptest.NewRecorder()
			HostMiddleware("127.0.0.1", false, origins...)(next).ServeHTTP(rec, req)
			if got := rec.Code == http.StatusOK; got != allowed {
				t.Errorf("status = %d, want allowed = %v", rec.Code, allowed)
			}
		})
	}
}

func TestOriginChecker_AllowedOrigins(t *testing.T) {
	check := OriginChecker("https://dash.example.com", "", testDevOrigin)
	tests := map[string]bool{
		"https://dash.example.com":      true,
		testDevOrigin:                   true,
		"http://dash.example.com":       false,
		"https://dash.example.com:8443": false,
		"https://evil.test":             false,
		"null":                          false,
	}
	for origin, want := range tests {
		t.Run(origin, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Host = "localhost:8420"
			req.Header.Set(originHeader, origin)
			if got := check(req); got != want {
				t.Errorf("allowed = %v, want %v", got, want)
			}
		})
	}
}

func TestHostMiddleware_DashboardName(t *testing.T) {
	const loopback = "127.0.0.1"
	tests := []struct {
		name, scheme, listen, host string
		pinned                     bool
		origins                    []string
		allowed                    bool
	}{
		{"TLS", schemeHTTPS, loopback, "arcanum", false, nil, true},
		{"TLS, case and port", schemeHTTPS, loopback, "Arcanum:8420", false, nil, true},
		{"plain HTTP, pinned", schemeHTTP, loopback, "arcanum", true, nil, true},
		{"plain HTTP, not pinned", schemeHTTP, loopback, "arcanum", false, nil, false},
		{"plain HTTP, wildcard listener", schemeHTTP, wildcardIPv4, "arcanum:8420", false, nil, false},
		{"plain HTTP, listed origin", schemeHTTP, loopback, "arcanum:8420", false, []string{"http://arcanum:8420"}, true},
		{"plain HTTP, localhost", schemeHTTP, loopback, "localhost:8420", false, nil, true},
	}
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.scheme+"://localhost/", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()
			HostMiddleware(tc.listen, tc.pinned, tc.origins...)(next).ServeHTTP(rec, req)
			if got := rec.Code == http.StatusOK; got != tc.allowed {
				t.Errorf("status = %d, want allowed = %v", rec.Code, tc.allowed)
			}
		})
	}
}

func TestOriginChecker_Scheme(t *testing.T) {
	tests := []struct {
		name, scheme, origin string
		want                 bool
	}{
		{"TLS, https origin", schemeHTTPS, "https://arcanum", true},
		{"TLS, http origin", schemeHTTPS, "http://arcanum", false},
		{"plain, http origin", schemeHTTP, "http://arcanum", true},
		{"plain, https origin", schemeHTTP, "https://arcanum", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.scheme+"://arcanum/", nil)
			req.Header.Set(originHeader, tc.origin)
			if got := OriginChecker()(req); got != tc.want {
				t.Errorf("allowed = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestOpaqueOriginNeverTrusted(t *testing.T) {
	listed := []string{"", opaqueOrigin, " NULL ", testDevOrigin}
	if got := UsableOrigins(listed); !slices.Equal(got, []string{testDevOrigin}) {
		t.Errorf("UsableOrigins() = %q", got)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(originHeader, opaqueOrigin)
	if OriginChecker(listed...)(req) {
		t.Error("a listed null origin was accepted")
	}
}

func TestNamesDashboardHost(t *testing.T) {
	if NamesDashboardHost([]string{testDevOrigin, opaqueOrigin}) {
		t.Error("unrelated origins named the dashboard host")
	}
	if !NamesDashboardHost([]string{"http://arcanum:8420"}) {
		t.Error("listed dashboard origin not recognised")
	}
}
