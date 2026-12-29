package background

import (
	"context"
	"errors"
	"testing"

	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Run(m) }

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func TestStopEndsTheContextWithItsCause(t *testing.T) {
	g := NewGroup()
	cause := errors.New("stopping")
	got := make(chan error, 1)
	g.Go(func(ctx context.Context) {
		<-ctx.Done()
		got <- context.Cause(ctx)
	})
	g.Stop(cause)
	if err := <-got; !errors.Is(err, cause) {
		t.Errorf("cause = %v, want %v", err, cause)
	}
	if !g.Go(func(context.Context) {}) {
		t.Error("a stopped group refused work before it was closed")
	}
}

func TestCloseWaitsForWhatRuns(t *testing.T) {
	g := NewGroup()
	release := make(chan struct{})
	for range 2 {
		if !g.Go(func(context.Context) { <-release }) {
			t.Fatal("an open group refused work")
		}
	}
	idle := g.Close()
	if isClosed(idle) || isClosed(g.Close()) {
		t.Fatal("idle while two goroutines run")
	}
	if g.Go(func(context.Context) { t.Error("a closed group ran work") }) {
		t.Error("a closed group took work")
	}
	if g.Context().Err() != nil {
		t.Error("Close ended the context")
	}
	close(release)
	<-idle
}

func TestCloseOfAnIdleGroup(t *testing.T) {
	g := NewGroup()
	ran := make(chan struct{})
	g.Go(func(context.Context) { close(ran) })
	<-ran
	<-g.Close()
	if !isClosed(g.Close()) {
		t.Error("a second Close does not say that the group is idle")
	}
}

func TestWait(t *testing.T) {
	closed := make(chan struct{})
	close(closed)
	never := make(chan struct{})
	over, cancel := context.WithCancel(t.Context())
	cancel()
	tests := []struct {
		name  string
		ctx   context.Context
		ended []<-chan struct{}
		want  bool
	}{
		{name: "nothing to wait for", ctx: over, want: true},
		{name: "all ended", ctx: t.Context(), ended: []<-chan struct{}{closed, closed}, want: true},
		{name: "all ended, and so has the context", ctx: over, ended: []<-chan struct{}{closed}, want: true},
		{name: "one goes on", ctx: over, ended: []<-chan struct{}{closed, never}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Wait(tt.ctx, tt.ended...); got != tt.want {
				t.Errorf("Wait() = %v, want %v", got, tt.want)
			}
		})
	}
}
