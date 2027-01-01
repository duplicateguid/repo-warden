package terminal

import "encoding/json"

// The types of the messages that go to a page as text, besides its output, which
// is binary.
const (
	// MessageSession is the first one, with the id of the session.
	MessageSession = "session"
	// MessageExit says that the program has ended. It is the last one.
	MessageExit = "exit"
	// MessageError has the reason why the page gets no more. It is the last one.
	MessageError = "error"
	// MessageTakenOver says that another page has attached to a hosted session,
	// which goes on there. It is the last one, and its data says so in words.
	MessageTakenOver = "taken_over"

	// messageResize is what a page sends to set the size of its terminal.
	messageResize = "resize"
)

// Message is a control message of a terminal's socket.
type Message struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

// TextMessage is a message with text for its data.
func TextMessage(kind, text string) Message {
	data, _ := json.Marshal(text) // a string always can be
	return Message{Type: kind, Data: data}
}

// ErrorMessage is a MessageError with its reason.
func ErrorMessage(text string) Message { return TextMessage(MessageError, text) }

// Resizer is the part of a Session that control messages need.
type Resizer interface {
	Resize(cols, rows uint16) error
}

// HandleControl does what a message of the page asks for. One that is not known
// is ignored.
func HandleControl(sess Resizer, m *Message) {
	if cols, rows, ok := m.Size(); ok {
		_ = sess.Resize(cols, rows) // a session that has closed has no size
	}
}

// Size is the size that a message asks for, if it does.
func (m *Message) Size() (cols, rows uint16, ok bool) {
	if m.Type != messageResize {
		return 0, 0, false
	}
	var size struct {
		Cols uint16 `json:"cols"`
		Rows uint16 `json:"rows"`
	}
	if json.Unmarshal(m.Data, &size) != nil || size.Cols == 0 || size.Rows == 0 {
		return 0, 0, false
	}
	return size.Cols, size.Rows, true
}
