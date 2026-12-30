package platform

import (
	"encoding/json"
	"runtime"
	"testing"

	"udit.ca/arcanum/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Run(m) }

func TestFor(t *testing.T) {
	const windows = "windows"
	tests := []struct {
		goos string
		want Capabilities
	}{
		{goos: Linux, want: Capabilities{
			OS: Linux, ServiceManagement: true, InAppUpdate: true, BareURL: true, ZellijReaper: true,
		}},
		{goos: Darwin, want: Capabilities{OS: Darwin}},
		{goos: windows, want: Capabilities{OS: windows}},
		{goos: "", want: Capabilities{}},
	}

	for _, tc := range tests {
		t.Run(tc.goos, func(t *testing.T) {
			if got := For(tc.goos); got != tc.want {
				t.Errorf("For(%q) = %+v, want %+v", tc.goos, got, tc.want)
			}
		})
	}
}

func TestCurrentIsTheRunningSystem(t *testing.T) {
	if got, want := Current(), For(runtime.GOOS); got != want {
		t.Errorf("Current() = %+v, want %+v", got, want)
	}
}

func TestLowPriority(t *testing.T) {
	for goos, want := range map[string]bool{Linux: true, Darwin: false, "": false} {
		if got := For(goos).LowPriority(); got != want {
			t.Errorf("For(%q).LowPriority() = %v, want %v", goos, got, want)
		}
	}
}

// The dashboard reads these names, so a renamed field breaks it.
func TestCapabilitiesJSON(t *testing.T) {
	got, err := json.Marshal(For(Linux))
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"os":"linux","service_management":true,"in_app_update":true,"bare_url":true,"zellij_reaper":true}`
	if string(got) != want {
		t.Errorf("JSON = %s, want %s", got, want)
	}
}
