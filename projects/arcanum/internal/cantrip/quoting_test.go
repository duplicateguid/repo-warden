package cantrip

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"udit.ca/arcanum/internal/config"
)

const fleetFile = "cantrips/fleet.yaml"

func TestValidatePlaceholders(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "placeholder_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Template, Reason string }
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("reading cases: %d, %v", len(cases), err)
	}
	for _, tt := range cases {
		t.Run(tt.Name, func(t *testing.T) {
			assertRefusal(t, ValidatePlaceholders(tt.Template), tt.Reason)
		})
	}
}

// assertRefusal wants no error for an empty reason.
func assertRefusal(t *testing.T, err error, reason string) {
	t.Helper()
	if reason == "" {
		if err != nil {
			t.Fatalf("error = %v, want nil", err)
		}
		return
	}
	if !errors.Is(err, errUnsafePlaceholder) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("error = %v, want a refusal holding %q", err, reason)
	}
}

func TestValidatePlaceholders_Message(t *testing.T) {
	want := `{repo.name} is inside quotes; write it outside them, for example echo "== "{repo.name}" =="`
	if err := ValidatePlaceholders("echo '{repo.name}'"); err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestValidateCantrip_BundledFleetCopies(t *testing.T) {
	bundled, err := os.ReadFile(filepath.Join("..", "codex", "registry", fleetFile))
	if err != nil {
		t.Fatal(err)
	}
	plugin, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "plugins", fleetFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(bundled) != string(plugin) {
		t.Error("the two copies of fleet.yaml differ")
	}
	var cantrips map[string]config.Cantrip
	if err := yaml.Unmarshal(plugin, &cantrips); err != nil || len(cantrips) == 0 {
		t.Fatalf("parsing fleet.yaml: %d, %v", len(cantrips), err)
	}
	for name, c := range cantrips {
		if err := ValidateCantrip(c); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, c := range CoreCantrips() {
		if err := ValidateCantrip(c); err != nil {
			t.Errorf("core %s: %v", name, err)
		}
	}
}

// Every refusal must stop the command before a shell sees the repository name.
func TestExecute_Refusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow these characters in directory names")
	}
	control := "aaaaaaaa" + strings.Repeat("\x01", 205) + "\ntouch " + canaryFile + "\n"
	quoted := "a;touch " + canaryFile + ";b"
	tests := []struct {
		name string
		dir  string
		c    config.Cantrip
		want string
	}{
		{name: "control characters in the name", dir: control, c: config.Cantrip{Run: "echo {repo.name}"}, want: "control character"},
		{name: "newline in the path", dir: "a\nb", c: config.Cantrip{Run: "echo {repo}"}, want: "control character"},
		{name: "line separator in the path", dir: "a\u2028b", c: config.Cantrip{Run: "echo {repo.branch}"}, want: "control character"},
		{name: "control character for a condition", dir: "a\nb", c: config.Cantrip{Run: "echo", Condition: "test -d {repo}"}, want: "control character"},
		{name: "quoted placeholder in run", dir: quoted, c: config.Cantrip{Run: "echo '{repo.name}'"}, want: "run: {repo.name} is inside quotes"},
		{name: "quoted placeholder in condition", dir: quoted, c: config.Cantrip{Run: "echo", Condition: `test "{repo}"`}, want: "condition: {repo} is inside quotes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tt.dir)
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			results := Execute(t.Context(), "c", tt.c, []string{dir}, nil)
			if len(results) != 1 || results[0].ExitCode == 0 || !strings.Contains(results[0].Error, tt.want) {
				t.Fatalf("results = %+v, want one refusal holding %q", results, tt.want)
			}
			if _, err := os.Stat(filepath.Join(dir, canaryFile)); !os.IsNotExist(err) {
				t.Errorf("the repository name ran as a command (stat err: %v)", err)
			}
			if tt.c.Condition != "" && CheckCondition(t.Context(), tt.c.Condition, dir, nil) {
				t.Error("CheckCondition() = true for a refused condition")
			}
		})
	}
}

func TestExpandForRepo_Refusals(t *testing.T) {
	// A subpath from the ecosystem scan is refused like the repository itself.
	if _, err := expandForRepo(t.Context(), "echo {repo}", "/w/a\x7fb", nil); err == nil || !strings.Contains(err.Error(), `"/w/a\x7fb"`) {
		t.Errorf("error = %v, want one naming the repository", err)
	}
	if got, err := expandForRepo(t.Context(), "echo hi", "/w/a\nb", nil); err != nil || got != "echo hi" {
		t.Errorf("expandForRepo() = %q, %v, want the template unchanged", got, err)
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "a\u2028b")
	if _, err := expandForRepo(t.Context(), "echo {repo.branch}", dir, nil); err == nil || !strings.Contains(err.Error(), "branch name") {
		t.Errorf("error = %v, want a branch name refusal", err)
	}
	result := executeInDir(t.Context(), "c", config.Cantrip{Run: "echo {repo}"}, "/w/a\nb", nil)
	if result.ExitCode == 0 || result.Error == "" {
		t.Errorf("executeInDir() = %+v, want a refusal", result)
	}
}
