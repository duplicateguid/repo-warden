package familiar

import (
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

const (
	fixtureDir = "testdata/registry"
	testID     = "00000000-0000-4000-8000-000000000001"
	testCwd    = "/srv/demo/app"
	testStart  = "777"
)

// fakeProcesses maps each live pid to its start time, which is unknown when
// empty.
type fakeProcesses map[int]string

func (p fakeProcesses) Alive(pid int) bool {
	_, alive := p[pid]
	return alive
}

func (p fakeProcesses) StartTime(pid int) (string, bool) {
	return p[pid], p[pid] != ""
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// entryJSON is a registry file for pid 1 with the given extra members.
func entryJSON(extra string) string {
	return `{"pid":1,"sessionId":"` + testID + `","cwd":"` + testCwd + `"` + extra + `}`
}

func readOne(t *testing.T, content string, procs Processes) Snapshot {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir, "1.json", content)
	snap, err := NewRegistry(dir, procs).Sessions()
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func fixtureProcesses() fakeProcesses {
	// 104 is dead, and 105 started later than its file says.
	return fakeProcesses{101: "5101", 102: "5102", 103: "5103", 105: "9999", 106: "5106"}
}

func TestRegistryReadsFixtures(t *testing.T) {
	started := time.Date(2026, 1, 12, 8, 0, 0, 0, time.UTC)
	want := Snapshot{
		Available: true,
		Skipped:   1,
		Sessions: []Session{
			{
				ID: "00000000-0000-4000-8000-000000000101", Name: "Trim the build log",
				PID: 101, HostSessionID: "local_00000000-0000-4000-8000-0000000000a1",
				Cwd: "/srv/demo/lantern-service", Status: StatusBusy, Origin: OriginClaudeDesktop,
				StatusSince: time.Date(2026, 1, 12, 11, 55, 0, 0, time.UTC), StartedAt: started,
			},
			{
				ID: "00000000-0000-4000-8000-000000000102", Name: "Choose a default theme",
				PID:    102,
				Cwd:    "/srv/demo/lantern-service/.claude/worktrees/theme-picker",
				Status: StatusWaiting, WaitingFor: "permission to run a command", Origin: OriginClaudeCLI,
				StatusSince: time.Date(2026, 1, 12, 11, 57, 0, 0, time.UTC), StartedAt: started,
			},
			{
				ID: "00000000-0000-4000-8000-000000000103", Name: "Sketch a parser",
				PID: 103,
				Cwd: "/srv/demo/scratch", Status: StatusIdle, Origin: OriginUnknown,
				StatusSince: started, StartedAt: started,
			},
		},
	}
	got, err := NewRegistry(fixtureDir, fixtureProcesses()).Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Sessions() = %+v\nwant %+v", got, want)
	}
}

func TestRegistryEntries(t *testing.T) {
	alive := fakeProcesses{1: testStart}
	tests := []struct {
		name    string
		content string
		procs   Processes
		live    int
		skipped int
	}{
		{"matching start", entryJSON(`,"procStart":"777"`), alive, 1, 0},
		{"numeric start", entryJSON(`,"procStart":777`), alive, 1, 0},
		{"reused pid", entryJSON(`,"procStart":"778"`), alive, 0, 0},
		{"numeric reused pid", entryJSON(`,"procStart":778`), alive, 0, 0},
		{"no recorded start", entryJSON(""), alive, 1, 0},
		{"null start", entryJSON(`,"procStart":null`), alive, 1, 0},
		{"unrecognised start form", entryJSON(`,"procStart":"Mon Jan 12 08:00:00 2026"`), alive, 1, 0},
		{"start of another type", entryJSON(`,"procStart":{"ticks":1}`), alive, 1, 0},
		{"unreadable start", entryJSON(`,"procStart":"777"`), fakeProcesses{1: ""}, 1, 0},
		{"dead", entryJSON(""), fakeProcesses{}, 0, 0},
		{"changed field type", entryJSON(`,"name":{"text":"x"},"startedAt":"today"`), alive, 1, 0},
		{"empty file", "", alive, 0, 1},
		{"truncated", `{"pid":1,"sessionId":"`, alive, 0, 1},
		{"not an object", `[1,2]`, alive, 0, 1},
		{"null", `null`, alive, 0, 1},
		{"no pid", `{"sessionId":"x"}`, alive, 0, 1},
		{"negative pid", `{"pid":-1,"sessionId":"x"}`, alive, 0, 1},
		{"pid of another type", `{"pid":"1","sessionId":"x"}`, alive, 0, 1},
		{"no session id", `{"pid":1}`, alive, 0, 1},
		{"oversized", entryJSON(`,"name":"` + strings.Repeat("a", maxEntrySize) + `"`), alive, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := readOne(t, tt.content, tt.procs)
			if len(snap.Sessions) != tt.live || snap.Skipped != tt.skipped {
				t.Errorf("sessions, skipped = %d, %d, want %d, %d", len(snap.Sessions), snap.Skipped, tt.live, tt.skipped)
			}
			if snap.Sessions == nil {
				t.Error("Sessions is nil")
			}
		})
	}
}

func TestRegistryMapsStatus(t *testing.T) {
	tests := []struct {
		raw        string
		want       SessionStatus
		waitingFor string
	}{
		{`"busy"`, StatusBusy, ""},
		{`"idle"`, StatusIdle, ""},
		{`"waiting"`, StatusWaiting, "input"},
		{`"compacting"`, StatusIdle, ""},
		{`""`, StatusIdle, ""},
		{`3`, StatusIdle, ""},
	}
	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			snap := readOne(t, entryJSON(`,"waitingFor":"input","status":`+tt.raw), fakeProcesses{1: ""})
			if len(snap.Sessions) != 1 {
				t.Fatalf("got %d sessions", len(snap.Sessions))
			}
			if got := snap.Sessions[0]; got.Status != tt.want || got.WaitingFor != tt.waitingFor {
				t.Errorf("status, waitingFor = %q, %q, want %q, %q", got.Status, got.WaitingFor, tt.want, tt.waitingFor)
			}
		})
	}
}

func TestRegistryListsASessionOnce(t *testing.T) {
	entry := func(pid int, cwd string, updated int) string {
		return `{"pid":` + strconv.Itoa(pid) + `,"sessionId":"` + testID + `","cwd":"` + cwd +
			`","statusUpdatedAt":` + strconv.Itoa(updated) + `}`
	}
	dir := t.TempDir()
	writeFile(t, dir, "1.json", entry(1, testCwd, 2000))
	writeFile(t, dir, "2.json", entry(2, testCwd, 3000))
	writeFile(t, dir, "3.json", entry(3, testCwd, 1000))
	writeFile(t, dir, "4.json", entry(4, testCwd+"-other", 1000))

	snap, err := NewRegistry(dir, fakeProcesses{1: "", 2: "", 3: "", 4: ""}).Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Sessions) != 2 {
		t.Fatalf("got %d sessions, want 2", len(snap.Sessions))
	}
	if got := snap.Sessions[0].StatusSince; !got.Equal(time.UnixMilli(3000)) {
		t.Errorf("kept status of %v, want the latest", got)
	}
}

func TestRegistryIgnoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "1.key", "not a session")
	writeFile(t, dir, "notes.txt", "not a session")
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	snap, err := NewRegistry(dir, fakeProcesses{}).Sessions()
	if err != nil || !snap.Available || snap.Skipped != 0 || len(snap.Sessions) != 0 {
		t.Errorf("Sessions() = %+v, %v, want an empty available snapshot", snap, err)
	}
}

func TestRegistryDoesNotOpenIrregularFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "1.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	snap, err := NewRegistry(dir, fakeProcesses{}).Sessions()
	if err != nil || snap.Skipped != 1 {
		t.Errorf("Sessions() = %+v, %v, want one skipped", snap, err)
	}
}

func TestRegistryCollectsUnreadableAndVanishedFiles(t *testing.T) {
	// A listing from elsewhere stands for files that changed after ReadDir.
	listing, err := fs.ReadDir(fstest.MapFS{"gone.json": {}}, ".")
	if err != nil {
		t.Fatal(err)
	}
	notADir := filepath.Join(t.TempDir(), "file")
	writeFile(t, filepath.Dir(notADir), "file", "")
	tests := []struct {
		name    string
		dir     string
		skipped int
	}{
		{"ended while reading", t.TempDir(), 0},
		{"cannot be opened", notADir, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := Snapshot{}
			NewRegistry(tt.dir, fakeProcesses{}).collect(&snap, listing[0])
			if snap.Skipped != tt.skipped {
				t.Errorf("skipped = %d, want %d", snap.Skipped, tt.skipped)
			}
		})
	}
}

func TestRegistryWithoutADirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "file", "")
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{"missing", filepath.Join(dir, "absent"), false},
		{"unset", "", false},
		{"a file", filepath.Join(dir, "file"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap, err := NewRegistry(tt.path, nil).Sessions()
			if (err != nil) != tt.wantErr {
				t.Errorf("error = %v, want error %v", err, tt.wantErr)
			}
			if snap.Available || snap.Sessions == nil || len(snap.Sessions) != 0 {
				t.Errorf("snapshot = %+v, want unavailable and empty", snap)
			}
		})
	}
}

func TestRegistryUnreadableDirectoryIsAvailable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("permissions do not stop this user")
	}
	snap, err := NewRegistry(dir, nil).Sessions()
	if err == nil || !snap.Available {
		t.Errorf("Sessions() = %+v, %v, want an error from an available registry", snap, err)
	}
}

func TestRegistryConcurrentUse(t *testing.T) {
	registry := NewRegistry(fixtureDir, fixtureProcesses())
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			snap, err := registry.Sessions()
			if err != nil || len(snap.Sessions) != 3 {
				t.Errorf("Sessions() = %d sessions, %v", len(snap.Sessions), err)
			}
		})
	}
	wg.Wait()
}

func TestSystemProcessesAlive(t *testing.T) {
	// Above the largest pid any supported system hands out.
	const unusedPID = 1 << 30
	procs := NewRegistry("", nil).procs
	if !procs.Alive(os.Getpid()) {
		t.Error("this process is not alive")
	}
	if procs.Alive(unusedPID) {
		t.Error("an unused pid is alive")
	}
}

func TestDefaultRegistryDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err := DefaultRegistryDir()
	if want := filepath.Join(home, ".claude", "sessions"); err != nil || got != want {
		t.Errorf("DefaultRegistryDir() = %q, %v, want %q", got, err, want)
	}
}

func TestDefaultRegistryDirWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	if got, err := DefaultRegistryDir(); err == nil {
		t.Errorf("DefaultRegistryDir() = %q, want an error", got)
	}
}

// A time past the year 9999 cannot be marshalled, so it is dropped.
func TestRegistryDropsOutOfRangeTimes(t *testing.T) {
	tests := []struct {
		name     string
		millis   int64
		wantZero bool
	}{
		{"last representable", maxMillis, false},
		{"past the year 9999", maxMillis + 1, true},
		{"largest", math.MaxInt64, true},
		{"negative", -1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := strconv.FormatInt(tt.millis, 10)
			snap := readOne(t, entryJSON(`,"statusUpdatedAt":`+value+`,"startedAt":`+value), fakeProcesses{1: ""})
			if len(snap.Sessions) != 1 {
				t.Fatalf("sessions = %+v", snap.Sessions)
			}
			s := snap.Sessions[0]
			if s.StatusSince.IsZero() != tt.wantZero || s.StartedAt.IsZero() != tt.wantZero {
				t.Errorf("times = %v, %v", s.StatusSince, s.StartedAt)
			}
			if _, err := json.Marshal(s); err != nil {
				t.Errorf("marshal: %v", err)
			}
		})
	}
}

func TestRegistryHostSessionID(t *testing.T) {
	const app = "local_7c8db907-0000-4000-8000-000000000001"
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"the app's form", `"` + app + `"`, app},
		{"longest", `"local_` + strings.Repeat("a", 64) + `"`, "local_" + strings.Repeat("a", 64)},
		{"too long", `"local_` + strings.Repeat("a", 65) + `"`, ""},
		{"no id", `"local_"`, ""},
		{"another prefix", `"session_1"`, ""},
		{"a second parameter", `"local_1&source=x"`, ""},
		{"a path", `"local_1/../new"`, ""},
		{"a trailing newline", `"local_1\n"`, ""},
		{"a leading scheme", `"javascript:local_1"`, ""},
		{"another type", `1`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := readOne(t, entryJSON(`,"hostSessionId":`+tt.raw), fakeProcesses{1: ""})
			if len(snap.Sessions) != 1 {
				t.Fatalf("got %d sessions", len(snap.Sessions))
			}
			if got := snap.Sessions[0]; got.HostSessionID != tt.want || got.PID != 1 {
				t.Errorf("host session id, pid = %q, %d, want %q, 1", got.HostSessionID, got.PID, tt.want)
			}
		})
	}
}

// A terminal process on a session of the desktop app does not hide the app.
func TestAddSessionKeepsHostSessionID(t *testing.T) {
	app := Session{ID: testID, HostSessionID: "local_1", StatusSince: time.UnixMilli(1000)}
	cli := Session{ID: testID, StatusSince: time.UnixMilli(2000)}
	for _, order := range [][]Session{{app, cli}, {cli, app}} {
		var snap Snapshot
		for _, s := range order {
			addSession(&snap, s)
		}
		if len(snap.Sessions) != 1 {
			t.Fatalf("got %d sessions", len(snap.Sessions))
		}
		if got := snap.Sessions[0]; got.HostSessionID != app.HostSessionID || !got.StatusSince.Equal(cli.StatusSince) {
			t.Errorf("kept %+v", got)
		}
	}
}
