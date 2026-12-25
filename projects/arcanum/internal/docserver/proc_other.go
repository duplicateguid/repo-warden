//go:build !linux

package docserver

import "os/exec"

// setChildAttrs is a no-op where parent-death signals are unavailable; the
// server still stops hugo when it shuts down.
func setChildAttrs(_ *exec.Cmd) {}

// terminate ends hugo.
func terminate(cmd *exec.Cmd) {
	_ = cmd.Process.Kill()
}
