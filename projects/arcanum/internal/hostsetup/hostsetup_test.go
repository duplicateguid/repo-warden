package hostsetup

import (
	"errors"
	"os"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/platform"
)

var errRead = errors.New("read failed")

const hostsPath = "/etc/hosts"

// stubReadFile replaces the package's file reader with one backed by an
// in-memory map, so no test ever touches the real /etc or /proc.
func stubReadFile(t *testing.T, files map[string]string, failures map[string]error) {
	t.Helper()

	saved := readFile
	t.Cleanup(func() { readFile = saved })

	readFile = func(path string) ([]byte, error) {
		if err, ok := failures[path]; ok {
			return nil, err
		}
		content, ok := files[path]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(content), nil
	}
}

func TestHostsContainsEntry(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{
			name:    "entry present on its own line",
			content: "127.0.0.1 localhost\n127.0.0.1 arcanum\n",
			want:    true,
		},
		{
			name:    "entry shares a line with other aliases",
			content: "127.0.0.1\tlocalhost arcanum other\n",
			want:    true,
		},
		{
			name:    "entry with trailing comment",
			content: "127.0.0.1 arcanum # added by arc\n",
			want:    true,
		},
		{
			name:    "entry commented out",
			content: "# 127.0.0.1 arcanum\n127.0.0.1 localhost\n",
			want:    false,
		},
		{
			name:    "entry commented out without a space",
			content: "#127.0.0.1 arcanum\n",
			want:    false,
		},
		{
			name:    "different ip",
			content: "192.168.0.5 arcanum\n",
			want:    false,
		},
		{
			name:    "ipv6 loopback only",
			content: "::1 arcanum\n",
			want:    false,
		},
		{
			name:    "hostname is a prefix of another alias",
			content: "127.0.0.1 arcanum.local\n",
			want:    false,
		},
		{
			name:    "loopback without the alias",
			content: "127.0.0.1 localhost\n",
			want:    false,
		},
		{
			name:    "loopback with no aliases at all",
			content: "127.0.0.1\n",
			want:    false,
		},
		{
			name:    "empty file",
			content: "",
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hostsContainsEntry(tc.content); got != tc.want {
				t.Errorf("hostsContainsEntry(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

func TestHostsEntryPresent(t *testing.T) {
	tests := []struct {
		name    string
		content string
		readErr error
		want    bool
	}{
		{name: "entry present", content: "127.0.0.1 arcanum\n", want: true},
		{name: "entry absent", content: "127.0.0.1 localhost\n", want: false},
		{name: "hosts file unreadable", readErr: errRead, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			failures := map[string]error{}
			if tc.readErr != nil {
				failures[hostsPath] = tc.readErr
			}
			stubReadFile(t, map[string]string{hostsPath: tc.content}, failures)

			if got := HostsEntryPresent(); got != tc.want {
				t.Errorf("HostsEntryPresent() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCanBindPrivilegedPort(t *testing.T) {
	tests := []struct {
		name    string
		sysctl  string
		readErr error
		port    int
		want    bool
	}{
		{name: "default threshold blocks 443", sysctl: "1024\n", port: httpsPort, want: false},
		{name: "threshold lowered to 443", sysctl: "443\n", port: httpsPort, want: true},
		{name: "threshold lowered to 443 blocks 80", sysctl: "443\n", port: httpPort, want: false},
		{name: "threshold zero allows everything", sysctl: "0\n", port: httpPort, want: true},
		{name: "threshold with surrounding whitespace", sysctl: "  80  \n", port: httpPort, want: true},
		{name: "garbage content", sysctl: "not-a-number\n", port: httpsPort, want: false},
		{name: "empty content", sysctl: "", port: httpsPort, want: false},
		{name: "read error", readErr: errRead, port: httpsPort, want: false},
		{name: "high port always bindable", sysctl: "1024\n", port: 8420, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			failures := map[string]error{}
			if tc.readErr != nil {
				failures[unprivilegedPortStartPath] = tc.readErr
			}
			stubReadFile(t, map[string]string{unprivilegedPortStartPath: tc.sysctl}, failures)

			if got := CanBindPrivilegedPort(tc.port); got != tc.want {
				t.Errorf("CanBindPrivilegedPort(%d) = %v, want %v", tc.port, got, tc.want)
			}
		})
	}
}

func TestResultReady(t *testing.T) {
	tests := []struct {
		name   string
		result Result
		want   bool
	}{
		{name: "fully set up", result: Result{HostsEntryPresent: true, CanBindPrivileged: true}, want: true},
		{name: "missing hosts entry", result: Result{CanBindPrivileged: true}, want: false},
		{name: "cannot bind", result: Result{HostsEntryPresent: true}, want: false},
		{name: "nothing set up", result: Result{}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.result.Ready(); got != tc.want {
				t.Errorf("Ready() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	tests := []struct {
		name       string
		tlsEnabled bool
		hosts      string
		sysctl     string
		wantPort   int
		wantReady  bool
		wantSteps  int
		stepsMatch []string
	}{
		{
			name:       "https fully set up",
			tlsEnabled: true,
			hosts:      "127.0.0.1 arcanum\n",
			sysctl:     "443\n",
			wantPort:   httpsPort,
			wantReady:  true,
			wantSteps:  0,
		},
		{
			name:      "http fully set up",
			hosts:     "127.0.0.1 localhost arcanum\n",
			sysctl:    "80\n",
			wantPort:  httpPort,
			wantReady: true,
			wantSteps: 0,
		},
		{
			name:       "hosts entry missing only",
			tlsEnabled: true,
			hosts:      "127.0.0.1 localhost\n",
			sysctl:     "443\n",
			wantPort:   httpsPort,
			wantSteps:  1,
			stepsMatch: []string{"/etc/hosts"},
		},
		{
			name:       "privileged port blocked only",
			tlsEnabled: true,
			hosts:      "127.0.0.1 arcanum\n",
			sysctl:     "1024\n",
			wantPort:   httpsPort,
			wantSteps:  2,
			// TLS mode still suggests the 80 threshold, so one privileged
			// action covers both :80 and :443.
			stepsMatch: []string{"ip_unprivileged_port_start=80", "sudo sysctl --system"},
		},
		{
			name:       "nothing set up",
			hosts:      "",
			sysctl:     "1024\n",
			wantPort:   httpPort,
			wantSteps:  3,
			stepsMatch: []string{"/etc/hosts", "ip_unprivileged_port_start=80"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubReadFile(t, map[string]string{
				hostsPath:                 tc.hosts,
				unprivilegedPortStartPath: tc.sysctl,
			}, nil)

			got := Check(tc.tlsEnabled)

			if got.PrivilegedPort != tc.wantPort {
				t.Errorf("PrivilegedPort = %d, want %d", got.PrivilegedPort, tc.wantPort)
			}
			if got.Ready() != tc.wantReady {
				t.Errorf("Ready() = %v, want %v", got.Ready(), tc.wantReady)
			}
			if len(got.ManualSteps) != tc.wantSteps {
				t.Fatalf("ManualSteps = %v, want %d entries", got.ManualSteps, tc.wantSteps)
			}
			joined := strings.Join(got.ManualSteps, "\n")
			for _, want := range tc.stepsMatch {
				if !strings.Contains(joined, want) {
					t.Errorf("ManualSteps %v should mention %q", got.ManualSteps, want)
				}
			}
		})
	}
}

func TestCheckNeverMutatesSystemState(t *testing.T) {
	var readPaths []string
	saved := readFile
	t.Cleanup(func() { readFile = saved })
	readFile = func(path string) ([]byte, error) {
		readPaths = append(readPaths, path)
		return nil, os.ErrNotExist
	}

	result := Check(true)

	if result.Ready() {
		t.Error("Ready() = true, want false when nothing can be read")
	}
	want := map[string]bool{hostsPath: true, unprivilegedPortStartPath: true}
	for _, p := range readPaths {
		if !want[p] {
			t.Errorf("unexpected path read: %q", p)
		}
	}
	if len(readPaths) != 2 {
		t.Errorf("read %d paths, want 2 (%v)", len(readPaths), readPaths)
	}
}

func TestCheckPlatformSupport(t *testing.T) {
	tests := []struct {
		goos            string
		wantUnsupported bool
		wantReads       int
	}{
		{goos: platform.Linux, wantReads: 2},
		{goos: platform.Darwin, wantUnsupported: true},
	}

	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			savedRead, savedCaps := readFile, capabilities
			t.Cleanup(func() { readFile, capabilities = savedRead, savedCaps })
			capabilities = func() platform.Capabilities { return platform.For(tc.goos) }
			reads := 0
			readFile = func(string) ([]byte, error) {
				reads++
				return nil, os.ErrNotExist
			}

			got := Check(true)

			if got.Unsupported != tc.wantUnsupported {
				t.Errorf("Unsupported = %v, want %v", got.Unsupported, tc.wantUnsupported)
			}
			if got.Ready() {
				t.Error("Ready() = true, want false")
			}
			if reads != tc.wantReads {
				t.Errorf("read %d files, want %d", reads, tc.wantReads)
			}
			if hasSteps := len(got.ManualSteps) > 0; hasSteps == tc.wantUnsupported {
				t.Errorf("ManualSteps = %v", got.ManualSteps)
			}
		})
	}
}
