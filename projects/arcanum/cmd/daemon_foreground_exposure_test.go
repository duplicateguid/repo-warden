package cmd

import (
	"strings"
	"testing"
)

func TestWarnIfNetworkExposed(t *testing.T) {
	tests := map[string]bool{
		"127.0.0.1": false, "localhost": false, "::1": false, "[::1]": false,
		"0.0.0.0": true, "::": true, "192.168.1.10": true, "vm.lan": true,
	}
	for addr, wantWarning := range tests {
		t.Run(addr, func(t *testing.T) {
			var log strings.Builder
			warnIfNetworkExposed(&log, addr, true)
			if !wantWarning {
				if log.String() != "" {
					t.Errorf("unexpected output %q", log.String())
				}
				return
			}
			for _, want := range []string{"WARNING", addr, "auth token", "terminal"} {
				if !strings.Contains(log.String(), want) {
					t.Errorf("output %q does not mention %q", log.String(), want)
				}
			}
		})
	}
}
