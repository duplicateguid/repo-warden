package cantrip

import (
	"os/exec"
	"runtime"
)

const xclipClipboardCmd = "xclip -selection clipboard"

// ClipboardCommand returns the platform-appropriate command to pipe stdin to clipboard.
func ClipboardCommand() string {
	switch runtime.GOOS {
	case "darwin":
		return "pbcopy"
	case "linux":
		// Wayland first, then X11
		if commandExists("wl-copy") {
			return "wl-copy"
		}
		if commandExists("xclip") {
			return xclipClipboardCmd
		}
		if commandExists("xsel") {
			return "xsel --clipboard --input"
		}
		return xclipClipboardCmd // fallback
	default:
		return xclipClipboardCmd
	}
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// OpenCommand returns the platform-appropriate command to open a URL or file.
func OpenCommand() string {
	switch runtime.GOOS {
	case "darwin":
		return "open"
	case "linux":
		return "xdg-open"
	default:
		return "xdg-open"
	}
}
