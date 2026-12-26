package copilotmodels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// acpLine builds a session/new response carrying the given models. The real
// agent emits one JSON-RPC object per line on stdout.
func acpLine(models ...[2]string) string {
	entries := make([]string, 0, len(models))
	for _, m := range models {
		entries = append(entries, fmt.Sprintf(`{"modelId":%q,"name":%q}`, m[0], m[1]))
	}
	return fmt.Sprintf(
		`{"jsonrpc":"2.0","id":2,"result":{"sessionId":"s1","models":{"availableModels":[%s],"currentModelId":"claude-sonnet-5"}}}`,
		strings.Join(entries, ","),
	)
}

// sampleACP mirrors a real session/new response: an initialize reply first,
// then the session/new reply, then streaming notifications.
var sampleACP = strings.Join([]string{
	`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1}}`,
	acpLine(
		[2]string{"claude-sonnet-5", "Claude Sonnet 5"},
		[2]string{"claude-opus-5", "Claude Opus 5"},
		[2]string{"claude-opus-4.8", "Claude Opus 4.8"},
		[2]string{"claude-opus-4.8-fast", "Claude Opus 4.8 Fast"},
		[2]string{"gpt-5.6-sol", "GPT-5.6 Sol"},
		[2]string{"kimi-k2.7-code", "Kimi K2.7 Code"},
	),
	`{"jsonrpc":"2.0","method":"session/update","params":{}}`,
}, "\n")

func TestParseModels(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []Model
	}{
		{
			name:  "extracts available models with display names",
			input: sampleACP,
			want: []Model{
				{ID: "claude-sonnet-5", Name: "Claude Sonnet 5"},
				{ID: "claude-opus-5", Name: "Claude Opus 5"},
				{ID: "claude-opus-4.8", Name: "Claude Opus 4.8"},
				{ID: "claude-opus-4.8-fast", Name: "Claude Opus 4.8 Fast"},
				{ID: "gpt-5.6-sol", Name: "GPT-5.6 Sol"},
				{ID: "kimi-k2.7-code", Name: "Kimi K2.7 Code"},
			},
		},
		{name: "empty input", input: "", want: nil},
		{name: "non-json noise", input: "copilot: command not found", want: nil},
		{
			name:  "ignores responses for other requests",
			input: `{"jsonrpc":"2.0","id":1,"result":{"models":{"availableModels":[{"modelId":"ghost","name":"Ghost"}]}}}`,
			want:  nil,
		},
		{
			name:  "falls back to id when name missing",
			input: acpLine([2]string{"claude-opus-5", "  "}),
			want:  []Model{{ID: "claude-opus-5", Name: "claude-opus-5"}},
		},
		{
			name: "skips duplicates and unsafe identifiers",
			input: acpLine(
				[2]string{"claude-opus-5", "Claude Opus 5"},
				[2]string{"claude-opus-5", "Claude Opus 5"},
				[2]string{"bad; rm -rf /", "Evil"},
			),
			want: []Model{{ID: "claude-opus-5", Name: "Claude Opus 5"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseModels(tt.input)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseModels() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReadACPResponse(t *testing.T) {
	t.Run("returns the session/new line", func(t *testing.T) {
		got, err := readACPResponse(strings.NewReader(sampleACP))
		if err != nil {
			t.Fatalf("readACPResponse() error = %v", err)
		}
		if !strings.Contains(got, "availableModels") {
			t.Errorf("expected the session/new line, got %q", got)
		}
	})

	t.Run("errors when the response never arrives", func(t *testing.T) {
		_, err := readACPResponse(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"))
		if err == nil {
			t.Fatal("expected an error when session/new is never answered")
		}
	})

	t.Run("tolerates blank and malformed lines", func(t *testing.T) {
		in := "\n" + "not json\n" + sampleACP
		if _, err := readACPResponse(strings.NewReader(in)); err != nil {
			t.Fatalf("readACPResponse() error = %v", err)
		}
	})
}

// acpTestCWD is a working directory containing a space, used by the byte-level
// handshake assertions.
const acpTestCWD = "/tmp/work dir"

// decodedRequest is the decoded shape of one outbound JSON-RPC request.
type decodedRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  struct {
		CWD string `json:"cwd"`
	} `json:"params"`
}

// decodeRequestLines splits the handshake output into its two request lines
// and decodes each one, failing the test if the framing is wrong.
func decodeRequestLines(t *testing.T, req string) (decodedRequest, decodedRequest) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(req), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 request lines, got %d", len(lines))
	}
	var first, second decodedRequest
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("initialize line is not valid JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("session/new line is not valid JSON: %v", err)
	}
	return first, second
}

func TestACPRequests(t *testing.T) {
	tests := []struct {
		name string
		cwd  string
	}{
		{name: "plain path with space", cwd: acpTestCWD},
		{name: "quote and backslash", cwd: `C:\work\"quoted" repo`},
		{name: "trailing backslash", cwd: `dir\`},
		{name: "empty", cwd: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, err := acpRequests(tt.cwd)
			if err != nil {
				t.Fatalf("acpRequests() error = %v", err)
			}
			first, second := decodeRequestLines(t, req)
			if first.ID != initializeID || first.Method != methodInitialize || first.JSONRPC != jsonRPCVersion {
				t.Errorf("initialize = %+v", first)
			}
			if second.ID != sessionNewID || second.Method != methodSessionNew || second.JSONRPC != jsonRPCVersion {
				t.Errorf("session/new = %+v", second)
			}
			if second.Params.CWD != tt.cwd {
				t.Errorf("session/new cwd = %q, want %q", second.Params.CWD, tt.cwd)
			}
		})
	}
}

func TestACPRequestsBytes(t *testing.T) {
	const wantInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
		`{"protocolVersion":1,"clientCapabilities":{"fs":{"readTextFile":false,"writeTextFile":false},"terminal":false}}}`
	const wantSessionNew = `{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":"` + acpTestCWD + `","mcpServers":[]}}`

	req, err := acpRequests(acpTestCWD)
	if err != nil {
		t.Fatalf("acpRequests() error = %v", err)
	}
	if want := wantInitialize + "\n" + wantSessionNew + "\n"; req != want {
		t.Errorf("acpRequests() =\n%s\nwant\n%s", req, want)
	}
}

// failMarshalOn makes marshalJSON fail on the nth call (1-based) and restores
// the real encoder when the test ends.
func failMarshalOn(t *testing.T, n int) {
	t.Helper()
	orig := marshalJSON
	t.Cleanup(func() { marshalJSON = orig })
	calls := 0
	marshalJSON = func(v any) ([]byte, error) {
		calls++
		if calls == n {
			return nil, errEncodeFailed
		}
		return orig(v)
	}
}

var errEncodeFailed = errors.New("encode failed")

func TestACPRequestsEncodeError(t *testing.T) {
	tests := []struct {
		name   string
		failOn int
	}{
		{name: "initialize encode fails", failOn: 1},
		{name: "session/new encode fails", failOn: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failMarshalOn(t, tt.failOn)
			if _, err := acpRequests(acpTestCWD); !errors.Is(err, errEncodeFailed) {
				t.Fatalf("acpRequests() error = %v, want errEncodeFailed", err)
			}
		})
	}
}

func TestMarshalRequestError(t *testing.T) {
	tests := []struct {
		name   string
		params any
	}{
		{name: "channel is not encodable", params: make(chan int)},
		{name: "function is not encodable", params: func() {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := marshalRequest(1, methodInitialize, tt.params); err == nil {
				t.Fatal("marshalRequest() error = nil, want an encoding error")
			}
		})
	}
}

func TestIDs(t *testing.T) {
	got := IDs([]Model{{ID: "a"}, {ID: "b"}})
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("IDs() = %v", got)
	}
}

func TestIsValid(t *testing.T) {
	tests := []struct {
		model string
		want  bool
	}{
		{"claude-opus-5", true},
		{"gpt-5.6-sol", true},
		{"auto", true},
		{"", false},
		{"claude; rm -rf /", false},
		{"$(whoami)", false},
		{"model\"; echo pwned; \"", false},
		{"a b", false},
		// A leading dash would be parsed as another CLI option rather than as
		// the value of --model.
		{"--help", false},
		{"-v", false},
		{"--model=x", false},
		{".hidden", false},
		{"_underscore", false},
		{"5-turbo", true},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			if got := IsValid(tt.model); got != tt.want {
				t.Errorf("IsValid(%q) = %v, want %v", tt.model, got, tt.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	available := []Model{
		{ID: Auto, Name: "Auto"},
		{ID: "claude-sonnet-5"}, {ID: "claude-opus-5"}, {ID: "claude-opus-4.8"},
		{ID: "claude-opus-4.8-fast"}, {ID: "gpt-5.6-sol"}, {ID: "gpt-5.4-mini"},
		{ID: "kimi-k3"},
	}

	tests := []struct {
		name        string
		configured  string
		available   []Model
		wantModel   string
		wantChanged bool
	}{
		{"exact match", "claude-opus-5", available, "claude-opus-5", false},
		{"auto is an ordinary available model", "auto", available, Auto, false},
		{"empty becomes the default", "", available, Default, true},
		{"whitespace trimmed", "  claude-opus-5  ", available, "claude-opus-5", true},
		{"stale model upgrades in family", "claude-opus-4.6", available, "claude-opus-5", true},
		{"stale variant prefers same suffix", "claude-opus-4.5-fast", available, "claude-opus-4.8-fast", true},
		{"variant falls back to plain family", "gpt-5.4-turbo", available, "gpt-5.6-sol", true},
		{"lettered version family", "kimi-k2.7-code", available, "kimi-k3", true},
		{"unknown family becomes the default", "llama-9", available, Default, true},
		{"unversioned unknown becomes the default", "mystery", available, Default, true},
		{"unsafe value becomes the default", "evil; rm -rf /", available, Default, true},
		{"empty catalogue becomes the default", "claude-opus-5", nil, Default, true},
		{"auto is dropped when unavailable", "auto", []Model{{ID: "claude-opus-5"}}, Default, true},
		{"default absent falls back to auto", "claude-opus-5",
			[]Model{{ID: Auto}, {ID: "claude-sonnet-5"}}, Auto, true},
		{"empty selection prefers an offered model", "",
			[]Model{{ID: "claude-sonnet-5"}, {ID: Auto}}, Auto, true},
		{"no default or auto uses a surviving model", "mystery",
			[]Model{{ID: "claude-sonnet-5"}}, "claude-sonnet-5", true},
		{"unsafe value without default or auto uses a survivor", "evil; rm -rf /",
			[]Model{{ID: "gpt-5.6-sol"}}, "gpt-5.6-sol", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, changed := Resolve(tt.configured, tt.available)
			if got != tt.wantModel || changed != tt.wantChanged {
				t.Errorf("Resolve(%q) = (%q, %v), want (%q, %v)",
					tt.configured, got, changed, tt.wantModel, tt.wantChanged)
			}
		})
	}
}

func TestListerList(t *testing.T) {
	t.Run("returns parsed models from CLI", func(t *testing.T) {
		l := newTestLister(sampleACP, nil)
		models, src := l.List(context.Background())
		if src != SourceCLI {
			t.Fatalf("source = %v, want SourceCLI", src)
		}
		if len(models) != 6 || models[0].ID != "claude-sonnet-5" || models[0].Name != "Claude Sonnet 5" {
			t.Errorf("unexpected models: %v", models)
		}
	})

	t.Run("falls back when CLI errors", func(t *testing.T) {
		l := newTestLister("", errors.New("copilot not found"))
		models, src := l.List(context.Background())
		if src != SourceFallback {
			t.Errorf("source = %v, want SourceFallback", src)
		}
		if !reflect.DeepEqual(models, fallbackModels) {
			t.Errorf("expected fallback models, got %v", models)
		}
	})

	t.Run("falls back when output unparseable", func(t *testing.T) {
		l := newTestLister("nothing useful here", nil)
		_, src := l.List(context.Background())
		if src != SourceFallback {
			t.Errorf("source = %v, want SourceFallback for unparseable output", src)
		}
	})

	t.Run("caches within TTL", func(t *testing.T) {
		calls := 0
		l := NewLister()
		l.now = time.Now
		l.run = func(context.Context) (string, error) {
			calls++
			return sampleACP, nil
		}
		_, _ = l.List(context.Background())
		_, _ = l.List(context.Background())
		if calls != 1 {
			t.Errorf("expected 1 CLI call, got %d", calls)
		}
	})

	t.Run("re-queries after TTL expiry", func(t *testing.T) {
		calls := 0
		now := time.Now()
		l := NewLister()
		l.now = func() time.Time { return now }
		l.run = func(context.Context) (string, error) {
			calls++
			return sampleACP, nil
		}
		_, _ = l.List(context.Background())
		now = now.Add(2 * DefaultTTL)
		_, _ = l.List(context.Background())
		if calls != 2 {
			t.Errorf("expected 2 CLI calls after TTL expiry, got %d", calls)
		}
	})

	t.Run("serves stale cache when refresh fails", func(t *testing.T) {
		now := time.Now()
		fail := false
		l := NewLister()
		l.now = func() time.Time { return now }
		l.run = func(context.Context) (string, error) {
			if fail {
				return "", errors.New("boom")
			}
			return sampleACP, nil
		}
		_, _ = l.List(context.Background())
		now = now.Add(2 * DefaultTTL)
		fail = true
		models, src := l.List(context.Background())
		if src != SourceStaleCache || len(models) != 6 {
			t.Errorf("expected stale cache, got source=%v models=%v", src, models)
		}
		if src.Authoritative() {
			t.Error("a stale cache must not be authoritative")
		}
	})

	t.Run("SetClock drives cache expiry", func(t *testing.T) {
		calls := 0
		now := time.Now()
		l := NewListerFunc(func(context.Context) (string, error) {
			calls++
			return sampleACP, nil
		})
		l.SetClock(func() time.Time { return now })
		_, _ = l.List(context.Background())
		now = now.Add(2 * DefaultTTL)
		_, _ = l.List(context.Background())
		if calls != 2 {
			t.Errorf("expected 2 CLI calls after the clock advanced, got %d", calls)
		}
	})

	t.Run("invalidate forces re-query", func(t *testing.T) {
		calls := 0
		l := NewLister()
		l.run = func(context.Context) (string, error) {
			calls++
			return sampleACP, nil
		}
		_, _ = l.List(context.Background())
		l.Invalidate()
		_, _ = l.List(context.Background())
		if calls != 2 {
			t.Errorf("expected 2 CLI calls after Invalidate, got %d", calls)
		}
	})
}

func TestNewListerIsWired(t *testing.T) {
	l := NewLister()
	if l.run == nil || l.now == nil || l.ttl != DefaultTTL {
		t.Fatal("NewLister did not initialise its fields")
	}
}

func newTestLister(out string, err error) *Lister {
	l := NewLister()
	l.run = func(context.Context) (string, error) { return out, err }
	return l
}

// withFakeACPAgent swaps the ACP subprocess for a shell script standing in for
// the Copilot CLI, so runCopilotACP is exercised end to end (pipes, handshake,
// early teardown) without requiring a real Copilot install.
func withFakeACPAgent(t *testing.T, script string) {
	t.Helper()
	original := acpCommand
	acpCommand = func(ctx context.Context, dir string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "bash", "-c", script)
		cmd.Dir = dir
		return cmd
	}
	t.Cleanup(func() { acpCommand = original })
}

func TestRunCopilotACP(t *testing.T) {
	t.Run("returns the session/new response", func(t *testing.T) {
		// Emit the canned transcript, then block draining stdin so the agent
		// keeps running after answering, exactly like the real CLI.
		// runCopilotACP is expected to stop reading and tear it down itself.
		transcript := filepath.Join(t.TempDir(), "acp.jsonl")
		if err := os.WriteFile(transcript, []byte(sampleACP+"\n"), 0o600); err != nil {
			t.Fatalf("writing transcript: %v", err)
		}
		withFakeACPAgent(t, "cat "+strconv.Quote(transcript)+"; cat > /dev/null")

		out, err := runCopilotACP(context.Background())
		if err != nil {
			t.Fatalf("runCopilotACP() error = %v", err)
		}
		models := ParseModels(out)
		if len(models) != 6 || models[1].ID != "claude-opus-5" {
			t.Errorf("unexpected models: %v", models)
		}
	})

	t.Run("errors when the agent answers nothing useful and exits", func(t *testing.T) {
		// The brief sleep lets our request land in the pipe before the agent
		// exits, so this exercises the EOF path rather than a write failure.
		withFakeACPAgent(t, `printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'; sleep 0.2; exit 0`)

		if _, err := runCopilotACP(context.Background()); err == nil {
			t.Fatal("expected an error when session/new is never answered")
		}
	})

	t.Run("errors when the agent cannot start", func(t *testing.T) {
		original := acpCommand
		acpCommand = func(ctx context.Context, dir string) *exec.Cmd {
			return exec.CommandContext(ctx, filepath.Join(t.TempDir(), "no-such-binary"))
		}
		t.Cleanup(func() { acpCommand = original })

		if _, err := runCopilotACP(context.Background()); err == nil {
			t.Fatal("expected an error when the agent cannot be started")
		}
	})
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want []int
	}{
		{"4.8", []int{4, 8}},
		{"5", []int{5}},
		{"1.2.3", []int{1, 2, 3}},
		{"4.x", nil},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := parseVersion(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseVersion(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		name string
		a, b []int
		want int
	}{
		{"equal", []int{4, 8}, []int{4, 8}, 0},
		{"equal with trailing zero", []int{5}, []int{5, 0}, 0},
		{"newer major", []int{5}, []int{4, 8}, 1},
		{"older minor", []int{4, 6}, []int{4, 8}, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := compareVersions(tt.a, tt.b)
			if (got > 0) != (tt.want > 0) || (got < 0) != (tt.want < 0) {
				t.Errorf("compareVersions(%v, %v) = %d, want sign of %d", tt.a, tt.b, got, tt.want)
			}
		})
	}
}

func TestSource(t *testing.T) {
	tests := []struct {
		name              string
		src               Source
		wantString        string
		wantAuthoritative bool
	}{
		{"cli is authoritative", SourceCLI, "cli", true},
		{"stale cache is not authoritative", SourceStaleCache, "stale", false},
		{"fallback is not authoritative", SourceFallback, "fallback", false},
		{"unknown behaves like fallback", Source(99), "fallback", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.src.String(); got != tt.wantString {
				t.Errorf("String() = %q, want %q", got, tt.wantString)
			}
			if got := tt.src.Authoritative(); got != tt.wantAuthoritative {
				t.Errorf("Authoritative() = %v, want %v", got, tt.wantAuthoritative)
			}
		})
	}
}
