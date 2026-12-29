package cmd

import (
	"os/exec"

	"udit.ca/arcanum/internal/cantrip"
)

// startProcess starts a program without waiting for it. It is a test seam, so
// that tests never open a browser.
var startProcess = func(name string, args ...string) error {
	return exec.Command(name, args...).Start()
}

// openURL opens url with the opener of the operating system goos. A failure is
// ignored: the caller has already printed the URL.
func openURL(goos, url string) {
	_ = startProcess(cantrip.OpenCommandFor(goos), url)
}
