package instructions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnyToolHome(t *testing.T) {
	tests := []struct {
		name string
		// dirs and files are made under the home directory.
		dirs, files []string
		// claude and copilot override the directories, under the home directory.
		claude, copilot string
		want            bool
	}{
		{name: "neither"},
		{name: "claude", dirs: []string{claudeDirName}, want: true},
		{name: "copilot", dirs: []string{copilotDirName}, want: true},
		{name: "a file is not a home", files: []string{claudeDirName}},
		{name: "claude override", dirs: []string{"elsewhere"}, claude: "elsewhere", want: true},
		{name: "copilot override", dirs: []string{"elsewhere"}, copilot: "elsewhere", want: true},
		{name: "override replaces the default", dirs: []string{claudeDirName}, claude: "elsewhere"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			under := func(name string) string {
				if name == "" {
					return ""
				}
				return filepath.Join(home, name)
			}
			for _, dir := range tt.dirs {
				if err := os.Mkdir(under(dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for _, file := range tt.files {
				if err := os.WriteFile(under(file), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			opts := Options{Home: home, ClaudeDir: under(tt.claude), CopilotDir: under(tt.copilot)}
			if got := AnyToolHome(opts); got != tt.want {
				t.Errorf("AnyToolHome() = %v, want %v", got, tt.want)
			}
		})
	}
}
