package cantrip

import (
	"context"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestPrepare(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	tests := map[string]struct {
		ctx     context.Context
		cantrip config.Cantrip
		command string
		ok      bool
		fails   bool
	}{
		"expands":          {cantrip: config.Cantrip{Run: "ls {repo}"}, command: "ls /code/app", ok: true},
		"other repository": {cantrip: config.Cantrip{Run: "ls", Repos: "lib*"}},
		"condition fails":  {cantrip: config.Cantrip{Run: "ls", Condition: "false"}},
		"unsafe":           {cantrip: config.Cantrip{Run: `ls "{repo}"`}, fails: true},
		"stopped":          {ctx: ended, cantrip: config.Cantrip{Run: "ls"}, fails: true},
	}
	orig := runShellFn
	runShellFn = func(context.Context, string, string, []string) (string, int, error) { return "", 1, nil }
	defer func() { runShellFn = orig }()

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			command, ok, err := Prepare(ctx, tt.cantrip, "/code/app", nil)
			if command != tt.command || ok != tt.ok || (err != nil) != tt.fails {
				t.Errorf("Prepare() = %q, %v, %v", command, ok, err)
			}
		})
	}
}
