//go:build !windows

package host

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"udit.ca/arcanum/internal/terminal"
)

const (
	pageWait = 10 * time.Second
	// listens says what it is given, until its terminal is hung up.
	listens = `echo ready; while read -r line; do echo "got $line"; done`
)

// hosted is a session that is served as the process of a job serves one.
type hosted struct {
	t      *testing.T
	host   *Host
	socket string
	// finish ends a wait of Finish, and finished is closed after it.
	finish   context.CancelFunc
	finished chan struct{}
}

func serve(t *testing.T, script string) *hosted {
	t.Helper()
	sess, err := terminal.NewCommandSession(
		terminal.Command{Path: "/bin/sh", Args: []string{"-c", script}, Env: os.Environ()}, t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	// The path of a socket has to be short, which t.TempDir need not be.
	dir, err := os.MkdirTemp("", "h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	h := &hosted{t: t, host: New(sess), socket: filepath.Join(dir, "s"), finished: make(chan struct{})}
	listener, err := net.Listen("unix", h.socket)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- h.host.Serve(listener) }()
	ctx, finish := context.WithCancel(context.Background())
	h.finish = finish
	go func() {
		defer close(h.finished)
		<-sess.Ended()
		h.host.Finish(ctx)
	}()
	t.Cleanup(func() {
		finish()
		_ = sess.Close() // hangs the program up
		<-h.finished
		if err := <-served; err != nil {
			t.Errorf("Serve() = %v", err)
		}
	})
	return h
}

// page is a page that is attached.
type page struct {
	t     *testing.T
	conn  *websocket.Conn
	shown bytes.Buffer
}

func (h *hosted) attach() *page {
	h.t.Helper()
	conn, err := Dial(h.t.Context(), h.socket)
	if err != nil {
		h.t.Fatalf("Dial() = %v", err)
	}
	h.t.Cleanup(func() { _ = conn.Close() })
	p := &page{t: h.t, conn: conn}
	if first := p.next(); first == nil || first.Type != terminal.MessageSession || !strings.Contains(string(first.Data), h.host.sess.ID) {
		h.t.Fatalf("first message = %+v, want the session", first)
	}
	return p
}

// next reads one message, which is nil for output.
func (p *page) next() *terminal.Message {
	p.t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(pageWait)); err != nil {
		p.t.Fatal(err)
	}
	kind, data, err := p.conn.ReadMessage()
	if err != nil {
		p.t.Fatalf("read: %v, after %q", err, p.shown.String())
	}
	if kind == websocket.BinaryMessage {
		p.shown.Write(data)
		return nil
	}
	message := &terminal.Message{}
	if err := json.Unmarshal(data, message); err != nil {
		p.t.Fatalf("message %q: %v", data, err)
	}
	return message
}

func (p *page) until(text string) {
	p.t.Helper()
	for !strings.Contains(p.shown.String(), text) {
		if message := p.next(); message != nil {
			p.t.Fatalf("got %s before %q, after %q", message.Type, text, p.shown.String())
		}
	}
}

// last reads up to the last message, after which the host lets go of the page.
func (p *page) last() *terminal.Message {
	p.t.Helper()
	for {
		message := p.next()
		if message == nil {
			continue
		}
		if kind, data, err := p.conn.ReadMessage(); err == nil {
			p.t.Errorf("got %d %q after the last message", kind, data)
		}
		return message
	}
}

func (p *page) send(kind int, data string) {
	p.t.Helper()
	if err := p.conn.WriteMessage(kind, []byte(data)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *page) enter(line string) { p.t.Helper(); p.send(websocket.BinaryMessage, line+"\n") }

func (p *page) resize(size string) {
	p.t.Helper()
	p.send(websocket.TextMessage, `{"type":"resize","data":`+size+`}`)
}

func TestAPageThatComesLaterGetsWhatWasPrinted(t *testing.T) {
	h := serve(t, listens)
	first := h.attach()
	first.until("ready")
	first.enter("one")
	first.until("got one")
	if err := first.conn.Close(); err != nil {
		t.Fatal(err)
	}
	second := h.attach()
	// All of it is one message, from the start.
	if message := second.next(); message != nil {
		t.Fatalf("second message = %+v, want the output", message)
	}
	if got := second.shown.String(); !strings.HasPrefix(got, resetTerminal+"ready") || !strings.Contains(got, "got one") {
		t.Errorf("replay = %q", got)
	}
	second.enter("two")
	second.until("got two")
	if n := strings.Count(second.shown.String(), "got one"); n != 1 {
		t.Errorf("%q is there %d times", "got one", n)
	}
}

// The one before is told, in words, and has no more say in the session.
func TestAPageTakesTheSessionOver(t *testing.T) {
	h := serve(t, listens)
	first := h.attach()
	first.until("ready")
	second := h.attach()
	last := first.last()
	var text string
	if err := json.Unmarshal(last.Data, &text); err != nil || last.Type != terminal.MessageTakenOver || text != takenOverText {
		t.Errorf("last message = %+v, %v", last, err)
	}
	_ = first.conn.WriteMessage(websocket.BinaryMessage, []byte("stray\n")) // it may fail
	second.enter("mine")
	second.until("got mine")
	if strings.Contains(second.shown.String(), "stray") {
		t.Errorf("input of the first page was taken: %q", second.shown.String())
	}
	// It can come back the same way.
	h.attach().until("got mine")
	if last := second.last(); last.Type != terminal.MessageTakenOver {
		t.Errorf("last message of the second = %+v", last)
	}
}

func TestTheSessionEndsWithItsProgram(t *testing.T) {
	h := serve(t, `read -r line; echo bye`)
	p := h.attach()
	p.enter("")
	if last := p.last(); last.Type != terminal.MessageExit {
		t.Errorf("last message = %+v, want exit", last)
	}
	if !strings.Contains(p.shown.String(), "bye") {
		t.Errorf("shown = %q, want the last output", p.shown.String())
	}
	<-h.finished
	if _, err := Dial(t.Context(), h.socket); err == nil {
		t.Error("a page can still attach")
	}
}

// A program that fails at once says why to the page that comes a moment later.
func TestAProgramThatEndsBeforeThePageComes(t *testing.T) {
	h := serve(t, `echo "no such thing"`)
	<-h.host.drained
	p := h.attach()
	if last := p.last(); last.Type != terminal.MessageExit || !strings.Contains(p.shown.String(), "no such thing") {
		t.Errorf("shown = %q, then %+v", p.shown.String(), last)
	}
}

func TestFinishWithoutAPageEndsWithItsContext(t *testing.T) {
	h := serve(t, `exit 0`)
	<-h.host.drained
	begin := time.Now()
	h.finish()
	<-h.finished
	if took := time.Since(begin); took >= firstPage {
		t.Errorf("took %s", took)
	}
}

// What is attached while the host is ending is told so too.
func TestAPageThatComesAsTheSessionEnds(t *testing.T) {
	h := serve(t, listens)
	h.host.mu.Lock()
	h.host.over = true
	h.host.mu.Unlock()
	if last := h.attach().last(); last.Type != terminal.MessageExit {
		t.Errorf("last message = %+v, want exit", last)
	}
}

// A process that the program left holds the terminal, which must not keep the
// session open.
func TestALeftProcessDoesNotHoldTheSession(t *testing.T) {
	h := serve(t, `read -r line; trap "" HUP; sleep 60 & echo left`)
	t.Cleanup(func() { _ = syscall.Kill(-h.host.sess.PID(), syscall.SIGKILL) })
	p := h.attach()
	p.enter("")
	begin := time.Now()
	if last := p.last(); last.Type != terminal.MessageExit || time.Since(begin) > pageWait {
		t.Errorf("last message = %+v after %s", last, time.Since(begin))
	}
}

// saysSizes says that it was told to draw itself again, and its size when it sees
// another. Signals can be lost or come late while it does either, so a test may
// not count on a size that is there for a moment only.
const saysSizes = `trap 'echo drawn.' WINCH
while :; do
	now=$(stty size)
	if [ "$now" != "$last" ]; then echo "size $now."; last=$now; fi
	sleep 0.02
done`

func TestThePageSetsTheSize(t *testing.T) {
	h := serve(t, saysSizes)
	p := h.attach()
	p.until("size 24 80.")
	// The size that it has: the program draws itself again for the new page.
	p.resize(`{"cols":80,"rows":24}`)
	p.until("drawn.")
	p.resize(`{"cols":100,"rows":30}`)
	p.until("size 30 100.")
	// What is no size does no harm, and neither does a message of another kind.
	p.resize(`{"cols":0,"rows":9}`)
	p.send(websocket.TextMessage, `{"type":"other"}`)
	p.send(websocket.TextMessage, `no JSON`)
	p.resize(`{"cols":101,"rows":31}`)
	p.until("size 31 101.")
}

func TestRepaintOfATerminalWithOneRow(t *testing.T) {
	h := serve(t, saysSizes)
	p := h.attach()
	p.until("size 24 80.")
	if err := h.host.sess.Resize(80, 1); err != nil {
		t.Fatal(err)
	}
	p.until("drawn.")
	p.until("size 1 80.")
	p.shown.Reset()
	resized := make(chan struct{})
	go func() {
		defer close(resized)
		h.host.resize(80, 1, true)
	}()
	for done := false; !done; {
		select {
		case <-resized:
			done = true
		case <-time.After(time.Millisecond):
		}
		if _, rows := h.host.sess.Size(); rows == 0 {
			t.Fatal("the terminal was given no rows")
		}
	}
	p.until("drawn.")
	if cols, rows := h.host.sess.Size(); cols != 80 || rows != 1 {
		t.Errorf("size = %d x %d, want 80 x 1", cols, rows)
	}
}

// The page is let go of rather than the input cut in the middle. The session goes
// on.
func TestInputThatIsNotRead(t *testing.T) {
	h := serve(t, `stty raw -echo; echo ready; sleep 60`)
	p := h.attach()
	p.until("ready")
	chunk := strings.Repeat("x", terminal.MaxWaitingInput)
	for range 3 {
		// It fails once the page was let go of.
		_ = p.conn.WriteMessage(websocket.BinaryMessage, []byte(chunk))
	}
	last := p.next()
	if last == nil || last.Type != terminal.MessageError || !strings.Contains(string(last.Data), "Too much input") {
		t.Errorf("last message = %+v", last)
	}
	h.attach().until("ready")
}

func TestARequestThatIsNoPage(t *testing.T) {
	h := serve(t, listens)
	rec := httptest.NewRecorder()
	h.host.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestDialWithoutASession(t *testing.T) {
	if _, err := Dial(t.Context(), filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("Dial() succeeded")
	}
}
