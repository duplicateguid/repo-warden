package server

import (
	"reflect"
	"testing"

	"udit.ca/arcanum/internal/notification"
)

func TestServerOptionSetters(t *testing.T) {
	origins := []string{"https://example.test"}
	tests := []struct {
		name string
		opt  ServerOption
		want func(*Server) bool
	}{
		{name: "auth token", opt: WithAuthToken("secret"), want: func(s *Server) bool { return s.authToken == "secret" }},
		{name: "allowed origins", opt: WithAllowedOrigins(origins), want: func(s *Server) bool { return reflect.DeepEqual(s.allowedOrigins, origins) }},
		{name: "hosts pinned", opt: WithHostsPinned(true), want: func(s *Server) bool { return s.hostsPinned }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{}
			tc.opt(srv)
			if !tc.want(srv) {
				t.Fatalf("option %q did not set expected server field", tc.name)
			}
		})
	}
}

func TestServerEventBusAccessors(t *testing.T) {
	bus := notification.NewEventBus()
	srv := &Server{}
	if srv.EventBus() != nil {
		t.Fatal("new server stub should not have an event bus")
	}
	srv.SetEventBus(bus)
	if srv.EventBus() != bus {
		t.Fatal("EventBus did not return bus set by SetEventBus")
	}
}
