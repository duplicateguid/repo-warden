package notification

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// A hub that was never given allowed origins must still refuse other sites.
func TestNewHub_DefaultOriginCheck(t *testing.T) {
	hub := NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go hub.Run(ctx)
	ts := httptest.NewServer(http.HandlerFunc(hub.HandleWebSocket))
	t.Cleanup(ts.Close)

	tests := map[string]int{
		"":                        http.StatusSwitchingProtocols,
		ts.URL:                    http.StatusSwitchingProtocols,
		"http://evil.example.com": http.StatusForbidden,
	}
	for origin, want := range tests {
		t.Run("origin="+origin, func(t *testing.T) {
			header := http.Header{}
			if origin != "" {
				header.Set("Origin", origin)
			}
			conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(ts.URL, "http"), header)
			if conn != nil {
				_ = conn.Close()
			}
			if resp == nil || resp.StatusCode != want {
				t.Errorf("response = %v, error = %v; want status %d", resp, err, want)
			}
		})
	}
}
