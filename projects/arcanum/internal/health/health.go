// Package health probes a running arcanum daemon over its unauthenticated
// health endpoint.
//
// systemd cannot answer the question this package answers. A Type=simple unit
// is reported active the moment the process is forked, long before the daemon
// has parsed its config or bound a listener, so "active" is not "serving".
// Asking the daemon itself is the only check that proves the service a caller
// is about to rely on is genuinely up — and, because the response body is
// verified, that it is *arcanum* answering rather than whatever else happens
// to hold the port.
//
// Entry points: Probe and ProbeLocal.
package health

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"udit.ca/arcanum/internal/config"
	arctls "udit.ca/arcanum/internal/tls"
)

// Probe tuning. The budget is generous because callers probe immediately after
// asking systemd to start the unit, so the first attempts routinely land before
// the listener exists.
const (
	// RequestTimeout bounds a single health request.
	RequestTimeout = 2 * time.Second
	// Budget is how long Probe keeps retrying before giving up.
	Budget = 6 * time.Second
	// Interval is the gap between attempts.
	Interval = 250 * time.Millisecond
)

// Path is the daemon's unauthenticated health endpoint.
const Path = "/api/health"

// Test seams so callers' tests never sleep or touch a real clock.
var (
	nowFn   = time.Now
	sleepFn = time.Sleep
)

// Probe reports whether an arcanum daemon answers baseURL within the retry
// budget, using a client from Client so that arcanum's own certificate is
// trusted.
func Probe(cfg *config.Config, baseURL string) bool {
	client := Client(cfg)
	deadline := nowFn().Add(Budget)
	for {
		if OK(client, baseURL+Path) {
			return true
		}
		if nowFn().After(deadline) {
			return false
		}
		sleepFn(Interval)
	}
}

// OK reports whether url answers with arcanum's health payload. Any other
// service listening on the port fails the body check even if it happens to
// return 200.
func OK(client *http.Client, url string) bool {
	resp, err := client.Get(url)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var body struct {
		Status string `json:"status"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<12)).Decode(&body) != nil {
		return false
	}
	return body.Status == "ok"
}

// ProbeLocal reports whether this machine's daemon is serving on the address
// it is configured to serve.
func ProbeLocal(cfg *config.Config) bool { return Probe(cfg, LocalBaseURL(cfg)) }

// Client is an HTTP client for probing this machine's arcanum daemon.
//
// It cannot use the default client: arcanum serves a certificate from its own
// CA, and installing that CA into the system trust store is explicitly
// best-effort (and impossible on some hosts). A daemon serving a perfectly good
// health response would then fail every probe on certificate verification
// alone — which, during a migration, would tear down a healthy user service.
// So the arcanum CA and the configured certificate are added to a copy of the
// system pool. Verification is still performed, just against the roots that
// actually signed what this daemon serves.
func Client(cfg *config.Config) *http.Client {
	roots := localRoots(cfg)
	if roots == nil {
		return &http.Client{Timeout: RequestTimeout}
	}
	return &http.Client{
		Timeout: RequestTimeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		},
	}
}

// localRoots is the system trust store plus whatever local arcanum certificate
// authorities exist. It returns nil when there is nothing to add, so the caller
// can fall back to the default transport.
func localRoots(cfg *config.Config) *x509.CertPool {
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}

	tlsDir := config.TLSDir()
	added := false
	// ca.pem is arcanum's own CA; rootCA.pem is mkcert's when it manages the
	// directory. A self-signed configured certificate is its own root, so it is
	// worth adding too.
	for _, path := range []string{
		filepath.Join(tlsDir, "ca.pem"),
		filepath.Join(tlsDir, "rootCA.pem"),
		cfg.TLS.CertFile,
	} {
		if path == "" {
			continue
		}
		pem, readErr := readFileFn(path)
		if readErr != nil {
			continue
		}
		added = pool.AppendCertsFromPEM(pem) || added
	}

	if !added {
		return nil
	}
	return pool
}

// readFileFn is a test seam over reading certificate files.
var readFileFn = os.ReadFile

// ServesLoopback reports whether a daemon bound to addr is reachable on
// 127.0.0.1.
//
// This is what makes the bare `arcanum` URL work or not: the hosts entry maps
// arcanum to 127.0.0.1, so a daemon listening only on, say, 192.168.1.10 is not
// there — advertising the bare URL would send clients to a closed port even
// though every other check passed.
func ServesLoopback(addr string) bool {
	switch strings.TrimSpace(addr) {
	case "", "0.0.0.0", "::", "[::]", "127.0.0.1", "localhost", "::1", "[::1]":
		return true
	}
	return false
}

// LocalBaseURL is the URL this machine's daemon serves on, derived from the
// configured scheme, listen address and port.
func LocalBaseURL(cfg *config.Config) string {
	return fmt.Sprintf("%s://%s:%d", Scheme(cfg), Host(cfg), cfg.ServerPort)
}

// Scheme is http or https depending on the resolved TLS setting.
func Scheme(cfg *config.Config) string {
	if cfg.TLS.ResolveEnabled(arctls.IsWSL()) {
		return "https"
	}
	return "http"
}

// Host maps the configured listen address onto a host usable in a URL. A
// wildcard bind (or no configured address, which the server turns into
// loopback) is reachable as localhost, but a specific address must be used
// verbatim: it is the only address the daemon is listening on, so assuming
// localhost would probe something that is not there.
func Host(cfg *config.Config) string {
	addr := strings.TrimSpace(cfg.ListenAddress)
	switch addr {
	case "", "0.0.0.0", "::", "[::]":
		return "localhost"
	}
	// A bare IPv6 literal needs brackets before it can carry a port.
	if strings.Contains(addr, ":") && !strings.HasPrefix(addr, "[") {
		return "[" + addr + "]"
	}
	return addr
}
