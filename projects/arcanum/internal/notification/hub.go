package notification

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/auth"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 30 * time.Second
	maxMessageSize = 512
	sendBufSize    = 64
)

// wsEnvelope is the top-level JSON wrapper sent over the WebSocket.
//
// Push and Inbox carry the server's two independent decisions about a
// notification. They are separate because they answer different questions and
// deliberately disagree: Inbox ignores channel subscription, so an unsubscribed
// channel is Inbox=true, Push=false — quietened, but never erased from the
// history.
//
// Both are sent because the server is the only party that knows the true
// preference state. A client re-deriving either from its own copy will
// disagree whenever that copy is stale — after a change in another tab, or
// when the preferences request failed and it is reasoning from defaults.
//
// They are omitted on envelopes where the questions do not apply (for example
// "connected"), and an absent flag means "no server opinion" so older clients
// keep working.
type wsEnvelope struct {
	Type string      `json:"type"`
	Data interface{} `json:"data"`
	// Push is the server's decision on whether this may reach the live surfaces
	// at all. Absent means the server expressed no opinion and the client's own
	// check stands alone.
	Push *bool `json:"push,omitempty"`
	// Inbox is the server's decision on whether this belongs in the bell/inbox.
	// It is a separate field from Push because the two are SUPPOSED to disagree:
	// a silent transport signal is `push: true, inbox: false`, which reaches the
	// client so a pane can live-refresh, and is never history.
	//
	// Honoured rather than recomputed because only the server knows the true
	// preference state; a client reasoning from a stale or never-loaded copy
	// disagrees with the query path it is supposed to be a live view of.
	Inbox *bool `json:"inbox,omitempty"`
}

// Client represents a single WebSocket connection managed by the Hub.
type Client struct {
	conn *websocket.Conn
	send chan []byte
	hub  *Hub
}

// Hub maintains the set of active WebSocket clients and broadcasts
// notification messages to all of them.
type Hub struct {
	mu         sync.RWMutex
	clients    map[*Client]bool
	register   chan *Client
	unregister chan *Client
	done       <-chan struct{}
	cancel     context.CancelFunc
	upgrader   websocket.Upgrader
}

// NewHub creates a Hub ready to accept client registrations.
// Call Run to start the event loop.
func NewHub() *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{
		clients:    make(map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		done:       ctx.Done(),
		cancel:     cancel,
		upgrader:   websocket.Upgrader{CheckOrigin: auth.OriginChecker()},
	}
}

// Run starts the main event loop. It blocks until the hub's context is
// cancelled (via Stop) or the provided ctx is cancelled.
// It recovers from panics to prevent the daemon from crashing.
func (h *Hub) Run(ctx context.Context) {
	// Merge the provided context with the hub's own context.
	go func() {
		<-ctx.Done()
		h.cancel()
	}()

	for {
		if !h.tick() {
			return
		}
	}
}

// tick processes one event from the hub's channels. It returns false
// when the hub's context is cancelled. Panics are recovered so the
// event loop survives misbehaving client operations.
func (h *Hub) tick() (cont bool) {
	defer func() {
		if recover() != nil {
			// Log but keep the event loop alive.
			cont = true
		}
	}()

	select {
	case <-h.done:
		h.closeAllClients()
		return false
	case client := <-h.register:
		h.addClient(client)
	case client := <-h.unregister:
		h.removeClient(client)
	}
	return true
}

func (h *Hub) addClient(c *Client) {
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
}

func (h *Hub) removeClient(c *Client) {
	h.mu.Lock()
	_, ok := h.clients[c]
	if ok {
		delete(h.clients, c)
		close(c.send)
	}
	h.mu.Unlock()
}

func (h *Hub) closeAllClients() {
	h.mu.Lock()
	for c := range h.clients {
		close(c.send)
		delete(h.clients, c)
	}
	h.mu.Unlock()
}

// Broadcast serialises n as a notification envelope and sends it to every
// connected client. Slow clients whose send buffer is full are dropped.
//
// No decisions are attached, so the client falls back to its own preference
// check. Use BroadcastWithDecisions when the server has opinions to carry.
func (h *Hub) Broadcast(n Notification) {
	h.broadcastNotification(n, nil, nil)
}

// BroadcastWithDecisions sends n to every connected client tagged with the
// server's two decisions: whether it may be surfaced as a toast or browser
// notification, and whether it belongs in the bell/inbox. The notification is
// delivered whatever they say, because suppressing it here would also suppress
// the client's live inbox update.
func (h *Hub) BroadcastWithDecisions(n Notification, push, inbox bool) {
	h.broadcastNotification(n, &push, &inbox)
}

func (h *Hub) broadcastNotification(n Notification, push, inbox *bool) {
	data, err := json.Marshal(wsEnvelope{Type: "notification", Data: n, Push: push, Inbox: inbox})
	if err != nil {
		return
	}
	h.broadcastRaw(data)
}

func (h *Hub) broadcastRaw(msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for c := range h.clients {
		select {
		case c.send <- msg:
		default:
			// Client too slow — schedule removal.
			go h.dropClient(c)
		}
	}
}

func (h *Hub) dropClient(c *Client) {
	// Identical to removeClient; kept as a distinct name for call-site clarity
	// (invoked when a client's send buffer is full).
	h.removeClient(c)
}

// ClientCount returns the number of currently connected clients.
func (h *Hub) ClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Stop cancels the hub's context, causing Run to shut down and close all
// client connections. It is safe to call even if Run has not been called.
func (h *Hub) Stop() {
	if h.cancel != nil {
		h.cancel()
	}
}

// SubscribeToBus wires the Hub to an EventBus so that every published
// event is broadcast to all connected WebSocket clients.
// It returns an unsubscribe function.
func (h *Hub) SubscribeToBus(bus *EventBus) func() {
	return h.SubscribeToBusWithPreferences(bus, nil)
}

// PreferenceProvider returns the user's current notification preferences.
// It is consulted at push time so a preference change takes effect on the very
// next event without re-subscribing the hub.
type PreferenceProvider func() Preferences

// SubscribeToBusWithPreferences wires the Hub to an EventBus, consulting prefs
// to decide whether each event may be surfaced as a toast or browser
// notification.
//
// Preferences do NOT decide whether the event is broadcast. This socket is the
// client's only live inbox feed — the bell, the unread count and the panel are
// updated from it, and opening the panel does not refetch — so filtering here
// would make an unsubscribed channel's notifications invisible until a reload.
// That is exactly the audit-trail loss the push-only unsubscribe contract
// exists to prevent, and ShouldShowInInbox ignoring subscription state on the
// query path cannot save a client that only runs that query once on mount.
//
// So every persisted event goes out, carrying BOTH decisions: ShouldPush gates
// the browser/toast path, and ShouldShowInInbox says whether it belongs in the
// bell. The client renders those answers rather than re-deriving them, because
// only the server knows the true preference state — a client reasoning from a
// copy that is stale, or that was never successfully loaded, will disagree with
// the query path it is supposed to be a live view of.
//
// A nil provider attaches no flags at all.
func (h *Hub) SubscribeToBusWithPreferences(bus *EventBus, prefs PreferenceProvider) func() {
	return bus.Subscribe(SubscribeFilter{}, func(e Event) {
		if prefs == nil {
			h.Broadcast(e.Notification)
			return
		}
		p := prefs()
		h.BroadcastWithDecisions(
			e.Notification,
			p.ShouldPush(e.Notification),
			p.ShouldShowInInbox(e.Notification),
		)
	})
}

// --- WebSocket HTTP handler -------------------------------------------------

// SetAllowedOrigins additionally accepts WebSocket connections from origins.
// Without it only same-origin and non-browser clients are accepted. Empty
// entries are ignored. Call it before serving.
func (h *Hub) SetAllowedOrigins(origins ...string) {
	h.upgrader.CheckOrigin = auth.OriginChecker(origins...)
}

// HandleWebSocket upgrades an HTTP request to a WebSocket connection
// and registers the client with the Hub.
func (h *Hub) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	c := &Client{
		conn: conn,
		send: make(chan []byte, sendBufSize),
		hub:  h,
	}
	h.register <- c

	go c.writePump()
	go c.readPump()
}

// --- Client pumps -----------------------------------------------------------

func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		_ = c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, _, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	// Send the "connected" envelope immediately.
	if c.writeEnvelope(wsEnvelope{Type: "connected", Data: struct{}{}}) != nil {
		return
	}

	for {
		select {
		case msg, ok := <-c.send:
			if !c.writeSendMessage(msg, ok) {
				return
			}
		case <-ticker.C:
			if c.writePing() != nil {
				return
			}
		}
	}
}

func (c *Client) writeSendMessage(msg []byte, ok bool) bool {
	if !ok {
		_ = c.writeClose()
		return false
	}
	if c.writeRaw(msg) != nil {
		return false
	}
	return c.drainQueue() == nil
}

func (c *Client) writeEnvelope(env wsEnvelope) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteJSON(env)
}

func (c *Client) writeRaw(msg []byte) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteMessage(websocket.TextMessage, msg)
}

func (c *Client) writeClose() error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteMessage(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
	)
}

func (c *Client) writePing() error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
	return c.conn.WriteMessage(websocket.PingMessage, nil)
}

func (c *Client) drainQueue() error {
	n := len(c.send)
	for i := 0; i < n; i++ {
		msg, ok := <-c.send
		if !ok {
			return c.writeClose()
		}
		if err := c.writeRaw(msg); err != nil {
			return err
		}
	}
	return nil
}
