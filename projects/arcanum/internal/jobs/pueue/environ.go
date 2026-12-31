package pueue

import "strings"

const envPath = "PATH"

// allowedVars is the whole environment that pueue, and so every task, gets.
// pueue stores the environment of whoever adds a task in plain text, and prints
// it with the status. So these are names and paths only: never add a variable
// that can hold a token or a key, or a prefix in place of a name.
//
// What a tool needs beyond them, such as the settings of a version manager,
// comes from the login shell that commands run in.
var allowedVars = []string{
	"HOME", envPath,
	"USER", "LOGNAME",
	"LANG", "LANGUAGE", "LC_ALL", "LC_ADDRESS", "LC_COLLATE", "LC_CTYPE",
	"LC_IDENTIFICATION", "LC_MEASUREMENT", "LC_MESSAGES", "LC_MONETARY",
	"LC_NAME", "LC_NUMERIC", "LC_PAPER", "LC_TELEPHONE", "LC_TIME",
	"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR",
	"SSH_AUTH_SOCK",
	"DISPLAY", "WAYLAND_DISPLAY",
	"DBUS_SESSION_BUS_ADDRESS",
}

// allowedEnv returns the allow-listed part of env, with each variable once. As
// in a process, the last value of one that is there twice counts.
func allowedEnv(env []string) []string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		if name, value, ok := strings.Cut(entry, "="); ok {
			values[name] = value
		}
	}
	kept := make([]string, 0, len(allowedVars))
	for _, name := range allowedVars {
		if value, ok := values[name]; ok {
			kept = append(kept, name+"="+value)
		}
	}
	return kept
}

// lookupEnv returns the value of name in env, or nothing.
func lookupEnv(env []string, name string) string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value
		}
	}
	return ""
}
