package cmd

import (
	"strings"
	"testing"
)

const (
	exposureLoopbackAdvice = "Set listen_address to 127.0.0.1 instead."
	exposureTunnelHint     = "tunnel"
)

func TestWarnIfNetworkExposedAdvice(t *testing.T) {
	tests := map[string]struct {
		addr       string
		wantText   string
		wantAbsent string
	}{
		"advises loopback":   {addr: "0.0.0.0", wantText: exposureLoopbackAdvice, wantAbsent: exposureTunnelHint},
		"lan address":        {addr: "192.168.1.10", wantText: exposureLoopbackAdvice, wantAbsent: exposureTunnelHint},
		"loopback is silent": {addr: "127.0.0.1", wantAbsent: exposureLoopbackAdvice},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var log strings.Builder
			warnIfNetworkExposed(&log, tc.addr, true)
			out := log.String()
			if tc.wantText != "" && !strings.Contains(out, tc.wantText) {
				t.Errorf("output %q does not contain %q", out, tc.wantText)
			}
			if tc.wantAbsent != "" && strings.Contains(out, tc.wantAbsent) {
				t.Errorf("output %q should not contain %q", out, tc.wantAbsent)
			}
		})
	}
}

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
