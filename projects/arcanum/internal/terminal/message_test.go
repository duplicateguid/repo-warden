package terminal

import (
	"encoding/json"
	"testing"
)

// sized remembers the size that it was given.
type sized struct{ cols, rows uint16 }

func (s *sized) Resize(cols, rows uint16) error {
	s.cols, s.rows = cols, rows
	return nil
}

func TestHandleControl(t *testing.T) {
	tests := []struct {
		name, kind, data string
		want             sized
	}{
		{"a size", "resize", `{"cols":100,"rows":30}`, sized{100, 30}},
		{"no columns", "resize", `{"cols":0,"rows":30}`, sized{}},
		{"no rows", "resize", `{"cols":100}`, sized{}},
		{"more than there can be", "resize", `{"cols":70000,"rows":30}`, sized{}},
		{"no size", "resize", `"big"`, sized{}},
		{"nothing", "resize", ``, sized{}},
		{"another message", "size", `{"cols":100,"rows":30}`, sized{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got sized
			HandleControl(&got, &Message{Type: tt.kind, Data: json.RawMessage(tt.data)})
			if got != tt.want {
				t.Errorf("size = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestErrorMessage(t *testing.T) {
	got, err := json.Marshal(ErrorMessage(`no "agent"`))
	if want := `{"type":"error","data":"no \"agent\""}`; err != nil || string(got) != want {
		t.Errorf("message = %s, %v; want %s", got, err, want)
	}
}
