package jobs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
)

// daemonAt is the configuration of a daemon that serves handler.
func daemonAt(t *testing.T, handler http.HandlerFunc) *config.Config {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(address.Port())
	if err != nil {
		t.Fatal(err)
	}
	plain := false
	return &config.Config{ListenAddress: address.Hostname(), ServerPort: port, TLS: config.TLSConfig{Enabled: &plain}}
}

func TestNotifyDaemon(t *testing.T) {
	const page = `<html><head><meta name="` + auth.TokenMetaName + `" content="secret"></head></html>`
	tests := map[string]struct {
		page string
		want []string
	}{
		"with a token":    {page, []string{"GET / ", "POST /api/jobs/abc/changed Bearer secret"}},
		"without a token": {"<html></html>", []string{"GET / "}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			cfg := daemonAt(t, func(w http.ResponseWriter, r *http.Request) {
				got = append(got, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization"))
				_, _ = w.Write([]byte(tt.page))
			})
			NotifyDaemon(cfg)(t.Context(), "abc")
			if !slices.Equal(got, tt.want) {
				t.Errorf("requests = %q, want %q", got, tt.want)
			}
		})
	}
}

// Nothing may depend on the daemon.
func TestNotifyDaemonThatDoesNotAnswer(t *testing.T) {
	release := make(chan struct{})
	cfg := daemonAt(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	gone := daemonAt(t, func(http.ResponseWriter, *http.Request) {})
	gone.ServerPort = 1

	begin := time.Now()
	NotifyDaemon(gone)(t.Context(), "abc")
	NotifyDaemon(cfg)(context.WithoutCancel(t.Context()), "abc")
	if took := time.Since(begin); took > 2*notifyTimeout {
		t.Errorf("took %s", took)
	}
}
