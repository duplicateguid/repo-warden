package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	writeJSON(w, http.StatusCreated, map[string]string{"key": "value"})

	if w.Code != http.StatusCreated {
		t.Fatalf("want 201, got %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("want Content-Type application/json, got %q", ct)
	}

	var result map[string]string
	if err := json.NewDecoder(w.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result["key"] != "value" {
		t.Fatalf("want key=value, got %q", result["key"])
	}
}

func TestErrorBody(t *testing.T) {
	got := errorBody("test")
	if got[jsonKeyError] != "test" {
		t.Fatalf("want error=test, got %v", got)
	}
}

func TestOrEmpty(t *testing.T) {
	tests := []struct {
		name string
		list []int
		want string
	}{
		{"nil", nil, "[]"},
		{"empty", []int{}, "[]"},
		{"filled", []int{1, 2}, "[1,2]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(orEmpty(tt.list))
			if err != nil || string(got) != tt.want {
				t.Errorf("got %s, %v; want %s", got, err, tt.want)
			}
		})
	}
}
