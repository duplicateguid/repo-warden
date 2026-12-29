package updater

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	taskfilePath = "../../../../taskfile.yml"
	// unsuffixedPlatform is the one whose binary golem names without a suffix.
	unsuffixedPlatform = "linux/amd64"
)

// taskfilePlatforms returns the platforms that build-arcanum in taskfile.yml
// builds a release for.
func taskfilePlatforms(t *testing.T) []string {
	t.Helper()

	content, err := os.ReadFile(filepath.FromSlash(taskfilePath))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("taskfile.yml not available in this build environment")
	}
	if err != nil {
		t.Fatal(err)
	}
	var taskfile struct {
		Tasks struct {
			Build struct {
				Vars struct {
					Always string `yaml:"PLATFORMS"`
					MacOS  string `yaml:"MACOS_PLATFORMS"`
				} `yaml:"vars"`
			} `yaml:"build-arcanum"`
		} `yaml:"tasks"`
	}
	if err := yaml.Unmarshal(content, &taskfile); err != nil {
		t.Fatalf("parsing taskfile.yml: %v", err)
	}
	vars := taskfile.Tasks.Build.Vars
	if vars.Always == "" || vars.MacOS == "" {
		t.Fatalf("build-arcanum has PLATFORMS %q and MACOS_PLATFORMS %q, want both set", vars.Always, vars.MacOS)
	}

	return append(strings.Split(vars.Always, ","), strings.Split(vars.MacOS, ",")...)
}

func TestReleaseAssetsMatchTheTaskfile(t *testing.T) {
	want := map[string]string{}
	for _, platform := range taskfilePlatforms(t) {
		asset := unixBinaryName
		if platform != unsuffixedPlatform {
			asset += "-" + strings.ReplaceAll(platform, "/", "-")
		}
		want[platform] = asset
	}

	if !maps.Equal(releaseAssets, want) {
		t.Errorf("releaseAssets = %v, want %v as built by taskfile.yml", releaseAssets, want)
	}
}
