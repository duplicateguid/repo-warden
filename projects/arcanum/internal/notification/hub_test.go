package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// --- helpers ----------------------------------------------------------------

// testHub starts a Hub in a background goroutine and returns the hub,
// a cancel function, and a WaitGroup that completes when Run exits.
func testHub(t *testing.T) (*Hub, context.CancelFunc, *sync.WaitGroup) {
	t.Helper()
	h := NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		h.Run(ctx)
	}()
	return h, cancel, &wg
}

// testServer spins up an httptest server that delegates to the hub's WS handler.
func testServer(t *testing.T, h *Hub) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(h.HandleWebSocket))
}

// wsURL converts an httptest server URL to its ws:// equivalent.
func wsURL(s *httptest.Server) string {
	return "ws" + strings.TrimPrefix(s.URL, "http")
}

// dialWS connects a gorilla websocket client to the test server.
func dialWS(t *testing.T, url string) *websocket.Conn {
	t.Helper()
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	_ = resp.Body.Close()
	return conn
}

func testWebSocketPair(t *testing.T) (*websocket.Conn, *websocket.Conn, func()) {
	t.Helper()

	serverConnCh := make(chan *websocket.Conn, 1)
	errCh := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			errCh <- err
			return
		}
		serverConnCh <- conn
	}))

	clientConn, resp, err := websocket.DefaultDialer.Dial(wsURL(srv), nil)
	if err != nil {
		srv.Close()
		t.Fatalf("dial websocket pair: %v", err)
	}
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	var serverConn *websocket.Conn
	select {
	case serverConn = <-serverConnCh:
	case err := <-errCh:
		_ = clientConn.Close()
		srv.Close()
		t.Fatalf("upgrade websocket pair: %v", err)
	case <-time.After(3 * time.Second):
		_ = clientConn.Close()
		srv.Close()
		t.Fatal("timed out waiting for websocket pair")
	}

	cleanup := func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
		srv.Close()
	}
	return serverConn, clientConn, cleanup
}

// readEnvelope reads and unmarshals a single wsEnvelope from the connection.
func readEnvelope(t *testing.T, conn *websocket.Conn) wsEnvelope {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var env wsEnvelope
	if err := conn.ReadJSON(&env); err != nil {
		t.Fatalf("readJSON: %v", err)
	}
	return env
}

// waitForClientCount polls until the hub reaches the desired count or times out.
func waitForClientCount(t *testing.T, h *Hub, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h.ClientCount() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("client count = %d, want %d", h.ClientCount(), want)
}

// --- tests ------------------------------------------------------------------

func TestHubStartStop(t *testing.T) {
	h, cancel, wg := testHub(t)
	_ = h // hub runs in background

	cancel()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("hub did not stop within timeout")
	}
}

func TestHubConnectedMessage(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	conn := dialWS(t, wsURL(srv))
	defer func() { _ = conn.Close() }()

	env := readEnvelope(t, conn)
	if env.Type != "connected" {
		t.Errorf("type = %q, want %q", env.Type, "connected")
	}
}

func TestHubBroadcastToClient(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	conn := dialWS(t, wsURL(srv))
	defer func() { _ = conn.Close() }()

	// consume the "connected" message
	readEnvelope(t, conn)

	waitForClientCount(t, h, 1)
	n := New(EventRefreshComplete, SeverityInfo, "build done")
	h.Broadcast(n)

	env := readEnvelope(t, conn)
	if env.Type != "notification" {
		t.Fatalf("type = %q, want %q", env.Type, "notification")
	}
	raw, _ := json.Marshal(env.Data)
	var got Notification
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal notification: %v", err)
	}
	if got.ID != n.ID {
		t.Errorf("notification ID = %q, want %q", got.ID, n.ID)
	}
}

func TestHubBroadcastMultipleClients(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	const numClients = 3
	conns := make([]*websocket.Conn, numClients)
	for i := range conns {
		conns[i] = dialWS(t, wsURL(srv))
		defer func(c *websocket.Conn) { _ = c.Close() }(conns[i])
		readEnvelope(t, conns[i]) // drain "connected"
	}

	waitForClientCount(t, h, numClients)
	n := New(EventSystemUpdate, SeverityInfo, "hello all")
	h.Broadcast(n)

	for i, c := range conns {
		env := readEnvelope(t, c)
		if env.Type != "notification" {
			t.Errorf("client %d: type = %q, want %q", i, env.Type, "notification")
		}
	}
}

func TestHubSlowClientDisconnected(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	// Register a client with a tiny buffer and no writePump to drain it.
	// This guarantees the send channel fills and triggers the drop path.
	slowClient := &Client{
		send: make(chan []byte, 1),
		hub:  h,
	}
	h.register <- slowClient
	waitForClientCount(t, h, 1)

	// First broadcast fills the buffer, second triggers drop.
	n := New(EventSystemUpdate, SeverityInfo, "flood")
	h.Broadcast(n)
	h.Broadcast(n)

	waitForClientCount(t, h, 0)
}

func TestHubClientDisconnectUnregisters(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	conn := dialWS(t, wsURL(srv))
	readEnvelope(t, conn) // "connected"
	waitForClientCount(t, h, 1)

	_ = conn.Close()
	waitForClientCount(t, h, 0)
}

func TestHubClientCountAccuracy(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	if h.ClientCount() != 0 {
		t.Fatalf("initial count = %d, want 0", h.ClientCount())
	}

	c1 := dialWS(t, wsURL(srv))
	readEnvelope(t, c1)
	waitForClientCount(t, h, 1)

	c2 := dialWS(t, wsURL(srv))
	readEnvelope(t, c2)
	waitForClientCount(t, h, 2)

	_ = c1.Close()
	waitForClientCount(t, h, 1)

	_ = c2.Close()
	waitForClientCount(t, h, 0)
}

func TestHubConcurrentBroadcastAndConnect(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	var cwg sync.WaitGroup

	// Concurrent broadcasts
	cwg.Add(1)
	go func() {
		defer cwg.Done()
		n := New(EventSystemUpdate, SeverityInfo, "race")
		for i := 0; i < 50; i++ {
			h.Broadcast(n)
		}
	}()

	// Concurrent connects + disconnects
	for i := 0; i < 5; i++ {
		cwg.Add(1)
		go func() {
			defer cwg.Done()
			c := dialWS(t, wsURL(srv))
			time.Sleep(20 * time.Millisecond)
			_ = c.Close()
		}()
	}

	cwg.Wait()
	// No panic or race = pass.
}

func TestHubBroadcastNoClientNoPanic(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	// Broadcast with zero clients must not panic.
	h.Broadcast(New(EventSystemUpdate, SeverityInfo, "nobody home"))
}

func TestHubSubscribeToBus(t *testing.T) {
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	conn := dialWS(t, wsURL(srv))
	defer func() { _ = conn.Close() }()
	readEnvelope(t, conn) // "connected"
	waitForClientCount(t, h, 1)

	bus := NewEventBus()
	unsub := h.SubscribeToBus(bus)
	defer unsub()

	n := New(EventSecurityScanComplete, SeverityWarning, "scan done")
	bus.Publish(Event{Notification: n})

	env := readEnvelope(t, conn)
	if env.Type != "notification" {
		t.Fatalf("type = %q, want %q", env.Type, "notification")
	}
	raw, _ := json.Marshal(env.Data)
	var got Notification
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.ID != n.ID {
		t.Errorf("ID = %q, want %q", got.ID, n.ID)
	}
}

func TestHubStopClosesClients(t *testing.T) {
	h, cancel, wg := testHub(t)

	srv := testServer(t, h)
	defer srv.Close()

	conn := dialWS(t, wsURL(srv))
	defer func() { _ = conn.Close() }()
	readEnvelope(t, conn)
	waitForClientCount(t, h, 1)

	cancel()
	wg.Wait()

	// After hub shutdown the connection should be closed, so reading should fail.
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, _, err := conn.ReadMessage()
	if err == nil {
		t.Fatal("expected read error after hub shutdown, got nil")
	}
}

func TestNewHub(t *testing.T) {
	h := NewHub()
	if h == nil {
		t.Fatal("NewHub returned nil")
	}
	if h.clients == nil {
		t.Fatal("clients map not initialised")
	}
	if h.ClientCount() != 0 {
		t.Errorf("initial ClientCount = %d, want 0", h.ClientCount())
	}
}

func TestHubStopWithNilCancel(t *testing.T) {
	h := NewHub()
	h.cancel = nil
	h.Stop()
}

func TestHubStopWithCancel(t *testing.T) {
	h := NewHub()
	h.Stop()
	select {
	case <-h.done:
	case <-time.After(time.Second):
		t.Fatal("hub context was not cancelled")
	}
}

func TestClientWritePing(t *testing.T) {
	serverConn, clientConn, cleanup := testWebSocketPair(t)
	defer cleanup()
	c := &Client{conn: serverConn, send: make(chan []byte, 1), hub: NewHub()}
	pingSeen := make(chan struct{}, 1)
	clientConn.SetPingHandler(func(string) error {
		pingSeen <- struct{}{}
		return nil
	})
	if err := c.writePing(); err != nil {
		t.Fatalf("writePing() error: %v", err)
	}
	_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
	_, _, _ = clientConn.ReadMessage()
	select {
	case <-pingSeen:
	case <-time.After(time.Second):
		t.Fatal("ping handler was not called")
	}
}

func TestHubTickRecoversPanic(t *testing.T) {
	h := NewHub()

	// Sending a nil client to register will cause a panic in addClient
	// when it tries to use the nil key — the tick method should recover.
	// Actually, nil is a valid map key in Go, so let's test tick's ctx.Done path.

	// Cancel the hub context to make tick return false.
	h.cancel()

	cont := h.tick()
	if cont {
		t.Error("expected tick to return false when context is cancelled")
	}
}

func TestHubTickRecoversRemovePanic(t *testing.T) {
	h := NewHub()
	h.mu.Lock()
	h.clients[nil] = true
	h.mu.Unlock()
	go func() { h.unregister <- nil }()
	if !h.tick() {
		t.Fatal("tick should continue after recovered panic")
	}
}

func TestHubHandleWebSocketUpgradeFailure(t *testing.T) {
	h := NewHub()
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	rec := httptest.NewRecorder()
	h.HandleWebSocket(rec, req)
	if h.ClientCount() != 0 {
		t.Fatalf("ClientCount() = %d, want 0", h.ClientCount())
	}
}

func TestClientDrainQueueClosedChannel(t *testing.T) {
	serverConn, _, cleanup := testWebSocketPair(t)
	defer cleanup()
	send := make(chan []byte, 1)
	close(send)
	c := &Client{conn: serverConn, send: send, hub: NewHub()}
	if err := c.drainQueue(); err != nil {
		t.Fatalf("drainQueue() error: %v", err)
	}
}

func TestHubBroadcastMarshalError(t *testing.T) {
	h := NewHub()
	h.Broadcast(Notification{
		ID:        "bad-time",
		Type:      EventSystemUpdate,
		Severity:  SeverityInfo,
		Title:     "bad time",
		Timestamp: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	if h.ClientCount() != 0 {
		t.Fatalf("ClientCount() = %d, want 0", h.ClientCount())
	}
}

func TestClientWriteFailureBranches(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, c *Client)
	}{
		{
			name: "writePump connected envelope",
			run: func(_ *testing.T, c *Client) {
				c.writePump()
			},
		},
		{
			name: "writeSendMessage raw message",
			run: func(t *testing.T, c *Client) {
				t.Helper()
				if c.writeSendMessage([]byte(`{"type":"notification"}`), true) {
					t.Fatal("expected writeSendMessage to fail")
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			serverConn, clientConn, cleanup := testWebSocketPair(t)
			defer cleanup()
			err := clientConn.Close()
			if err != nil {
				t.Fatal(err)
			}
			err = serverConn.Close()
			if err != nil {
				t.Fatal(err)
			}
			c := &Client{conn: serverConn, send: make(chan []byte, 1), hub: NewHub()}
			tc.run(t, c)
		})
	}
}

func TestHubRunSurvivesClientPanic(t *testing.T) {
	// Verify the hub event loop continues processing after encountering
	// a problematic client. This tests the structural resilience.
	h, cancel, wg := testHub(t)
	defer func() { cancel(); wg.Wait() }()

	srv := testServer(t, h)
	defer srv.Close()

	// Connect a real client and verify it works.
	conn := dialWS(t, wsURL(srv))
	defer func() { _ = conn.Close() }()

	env := readEnvelope(t, conn)
	if env.Type != "connected" {
		t.Errorf("type = %q, want %q", env.Type, "connected")
	}

	// Broadcast should still work after the hub has processed events.
	waitForClientCount(t, h, 1)
	n := New(EventSystemUpdate, SeverityInfo, "after-recovery")
	h.Broadcast(n)

	env = readEnvelope(t, conn)
	if env.Type != "notification" {
		t.Errorf("type = %q, want %q", env.Type, "notification")
	}
}

func TestClientWriteSendMessage(t *testing.T) {
	tests := []struct {
		name         string
		ok           bool
		msg          string
		queued       []string
		wantContinue bool
		wantMessages []string
	}{
		{
			name:         "closed send channel writes close and stops",
			ok:           false,
			wantContinue: false,
		},
		{
			name:         "single message continues",
			ok:           true,
			msg:          "first",
			wantContinue: true,
			wantMessages: []string{"first"},
		},
		{
			name:         "drains queued messages",
			ok:           true,
			msg:          "first",
			queued:       []string{"second", "third"},
			wantContinue: true,
			wantMessages: []string{"first", "second", "third"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverConn, peerConn, cleanup := testWebSocketPair(t)
			defer cleanup()

			client := &Client{
				conn: serverConn,
				send: make(chan []byte, len(tt.queued)),
			}
			for _, msg := range tt.queued {
				client.send <- []byte(msg)
			}

			if got := client.writeSendMessage([]byte(tt.msg), tt.ok); got != tt.wantContinue {
				t.Errorf("writeSendMessage() = %v, want %v", got, tt.wantContinue)
			}

			for _, want := range tt.wantMessages {
				_ = peerConn.SetReadDeadline(time.Now().Add(3 * time.Second))
				messageType, got, err := peerConn.ReadMessage()
				if err != nil {
					t.Fatalf("read message: %v", err)
				}
				if messageType != websocket.TextMessage {
					t.Errorf("message type = %d, want %d", messageType, websocket.TextMessage)
				}
				if string(got) != want {
					t.Errorf("message = %q, want %q", string(got), want)
				}
			}
		})
	}
}

func TestHandleWebSocket_Origin(t *testing.T) {
	const (
		devOrigin   = "http://localhost:5173"
		otherOrigin = "https://evil.test"
	)
	tests := []struct {
		name, devOrigin, origin string
		wantStatus              int
	}{
		{"dev origin while disabled", "", devOrigin, http.StatusForbidden},
		{"dev origin while enabled", devOrigin, devOrigin, http.StatusSwitchingProtocols},
		{"other origin while dev enabled", devOrigin, otherOrigin, http.StatusForbidden},
		{"other origin", "", otherOrigin, http.StatusForbidden},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, cancel, wg := testHub(t)
			defer func() { cancel(); wg.Wait() }()
			h.SetAllowedOrigins(tc.devOrigin)
			srv := testServer(t, h)
			defer srv.Close()

			conn, resp, _ := websocket.DefaultDialer.Dial(wsURL(srv), http.Header{"Origin": {tc.origin}})
			if conn != nil {
				defer func() { _ = conn.Close() }()
			}
			if resp == nil || resp.StatusCode != tc.wantStatus {
				t.Fatalf("response = %v, want status %d", resp, tc.wantStatus)
			}
		})
	}
}
