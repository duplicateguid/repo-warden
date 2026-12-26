//go:build linux

package familiar

import (
	"os"
	"strconv"
	"testing"
)

func TestParseStartTime(t *testing.T) {
	// Fields 3 to 21, then starttime and one more.
	const tail = " S 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 4242 99\n"
	tests := []struct {
		name string
		stat string
		want string
		ok   bool
	}{
		{"plain name", "12 (claude)" + tail, "4242", true},
		{"name with spaces and parentheses", "12 (a ) (b)" + tail, "4242", true},
		{"no name", "12 S 1", "", false},
		{"too short", "12 (claude) S 1 2", "", false},
		{"empty", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseStartTime(tt.stat)
			if got != tt.want || ok != tt.ok {
				t.Errorf("parseStartTime = %q, %v, want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestSystemProcessesStartTime(t *testing.T) {
	procs := systemProcesses{}
	start, ok := procs.StartTime(os.Getpid())
	if _, err := strconv.ParseUint(start, 10, 64); !ok || err != nil {
		t.Errorf("StartTime = %q, %v, want clock ticks", start, ok)
	}
	if _, ok := procs.StartTime(1 << 30); ok {
		t.Error("an unused pid has a start time")
	}
}

func TestRegistryChecksTheRunningSystem(t *testing.T) {
	procs := systemProcesses{}
	start, _ := procs.StartTime(os.Getpid())
	tests := []struct {
		name  string
		start string
		live  int
	}{
		{"same process", start, 1},
		{"reused pid", start + "1", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "self.json", `{"pid":`+strconv.Itoa(os.Getpid())+
				`,"sessionId":"`+testID+`","procStart":"`+tt.start+`"}`)
			snap, err := NewRegistry(dir, nil).Sessions()
			if err != nil || len(snap.Sessions) != tt.live {
				t.Errorf("Sessions() = %+v, %v, want %d live", snap, err, tt.live)
			}
		})
	}
}
