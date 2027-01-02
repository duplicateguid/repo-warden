package pueue

import (
	"slices"
	"strings"
	"testing"
)

// wantAllowed is written out rather than taken from the code: a change of the
// list has to be made twice, on purpose.
var wantAllowed = []string{
	"DBUS_SESSION_BUS_ADDRESS",
	"DISPLAY",
	"HOME",
	"LANG",
	"LANGUAGE",
	"LC_ADDRESS",
	"LC_ALL",
	"LC_COLLATE",
	"LC_CTYPE",
	"LC_IDENTIFICATION",
	"LC_MEASUREMENT",
	"LC_MESSAGES",
	"LC_MONETARY",
	"LC_NAME",
	"LC_NUMERIC",
	"LC_PAPER",
	"LC_TELEPHONE",
	"LC_TIME",
	"LOGNAME",
	"PATH",
	"SSH_AUTH_SOCK",
	"USER",
	"WAYLAND_DISPLAY",
	"XDG_CACHE_HOME",
	"XDG_CONFIG_HOME",
	"XDG_DATA_HOME",
	"XDG_RUNTIME_DIR",
	"XDG_STATE_HOME",
}

// forbidden are variables that must never reach pueue.
var forbidden = []string{
	"GH_TOKEN", "GITHUB_TOKEN", "ANTHROPIC_API_KEY", "AWS_SECRET_ACCESS_KEY",
	"AQUA_GLOBAL_CONFIG", "PUEUE_CONFIG_PATH", "LC_SECRET", "XDG_SECRET", "SSH_AUTH_SOCK_TOKEN",
}

const secretValue = "not-for-pueue"

// fullEnviron has every allowed and every forbidden variable, those that the
// stand-ins need as they are.
func fullEnviron(f *fake) []string {
	env := make([]string, 0, len(wantAllowed)+len(forbidden)+2)
	for _, name := range wantAllowed {
		env = append(env, name+"=/value/"+name)
	}
	for _, name := range forbidden {
		env = append(env, name+"="+secretValue)
	}
	return append(env, f.environ()...)
}

func names(env []string) []string {
	var found []string
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		found = append(found, name)
	}
	slices.Sort(found)
	return found
}

func TestJ1_AllowListIsExact(t *testing.T) {
	got := slices.Sorted(slices.Values(allowedVars))
	if !slices.Equal(got, wantAllowed) {
		t.Errorf("allowed variables = %v, want %v", got, wantAllowed)
	}
}

func TestJ1_AddPassesOnlyTheAllowList(t *testing.T) {
	c, f := newRunning(t, emptyStatus)
	c.environ = func() []string { return fullEnviron(f) }
	if _, err := c.Add(t.Context(), GroupCommands, "abc"); err != nil {
		t.Fatal(err)
	}
	// The last call was the add, and each writes the file anew.
	if last := f.calls()[len(f.calls())-1]; last[3] != "add" {
		t.Fatalf("last call = %v", last)
	}
	dump := f.read(envFile)
	if strings.Contains(dump, secretValue) {
		t.Errorf("a forbidden variable reached pueue:\n%s", dump)
	}
	got := names(strings.Split(strings.TrimSpace(dump), "\n"))
	// The shell of the stand-in adds these itself.
	got = slices.DeleteFunc(got, func(name string) bool { return slices.Contains([]string{"PWD", "SHLVL", "_", "OLDPWD"}, name) })
	if !slices.Equal(got, wantAllowed) {
		t.Errorf("environment of pueue add = %v, want %v", got, wantAllowed)
	}
}

func TestAllowedEnv(t *testing.T) {
	tests := map[string]struct {
		env, want []string
	}{
		"the last value counts": {[]string{"PATH=/a", "HOME=/h", "PATH=/b"}, []string{"HOME=/h", "PATH=/b"}},
		"no value is made up":   {[]string{"GH_TOKEN=x", "=C:=C:\\", "broken"}, nil},
		"a value may hold =":    {[]string{"DBUS_SESSION_BUS_ADDRESS=unix:path=/x"}, []string{"DBUS_SESSION_BUS_ADDRESS=unix:path=/x"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := allowedEnv(tt.env); !slices.Equal(got, tt.want) {
				t.Errorf("allowedEnv() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLookupEnv(t *testing.T) {
	t.Parallel()
	env := []string{"PATHS=/no", "PATH=/yes"}
	if got := lookupEnv(env, envPath); got != "/yes" {
		t.Errorf("lookupEnv() = %q", got)
	}
	if got := lookupEnv(nil, envPath); got != "" {
		t.Errorf("lookupEnv() without the variable = %q", got)
	}
}
