package daemon

import (
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// readFile returns the content of path, failing the test if it cannot be read.
func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

// readGzip returns the decompressed content of a gzip file.
func readGzip(t *testing.T, path string) string {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("opening archive %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("archive %s is not valid gzip: %v", path, err)
	}
	defer func() { _ = gz.Close() }()

	data, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("reading archive %s: %v", path, err)
	}
	return string(data)
}

func TestArchivePath(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		index int
		want  string
	}{
		{name: "first archive", path: "/logs/arcanum.log", index: 1, want: "/logs/arcanum.log.1.gz"},
		{name: "last archive", path: "/logs/arcanum.log", index: maxLogBackups, want: "/logs/arcanum.log.4.gz"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := archivePath(tc.path, tc.index); got != tc.want {
				t.Errorf("archivePath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNewRotatingWriter(t *testing.T) {
	t.Run("opens and appends", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "arcanum.log")
		if err := os.WriteFile(path, []byte("existing"), 0o644); err != nil {
			t.Fatalf("seeding log: %v", err)
		}

		w, err := NewRotatingWriter(path)
		if err != nil {
			t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
		}
		t.Cleanup(func() { _ = w.Close() })

		if w.size != int64(len("existing")) {
			t.Errorf("size = %d, want %d", w.size, len("existing"))
		}
		n, err := w.Write([]byte(" more"))
		if err != nil {
			t.Fatalf("Write() unexpected error: %v", err)
		}
		if n != len(" more") {
			t.Errorf("Write() = %d, want %d", n, len(" more"))
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading log: %v", err)
		}
		if string(data) != "existing more" {
			t.Errorf("log = %q, want %q", data, "existing more")
		}
	})

	t.Run("unopenable path", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing", "arcanum.log")

		w, err := NewRotatingWriter(path)
		if err == nil {
			t.Fatal("NewRotatingWriter() expected error, got nil")
		}
		if w != nil {
			t.Errorf("writer = %+v, want nil", w)
		}
	})
}

func TestRotatingWriterClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}

	if err := w.Close(); err != nil {
		t.Fatalf("Close() unexpected error: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Errorf("second Close() = %v, want nil", err)
	}
}

func TestRotatingWriterRotate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	if _, err := w.Write([]byte("first generation")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	if err := w.rotate(); err != nil {
		t.Fatalf("rotate() unexpected error: %v", err)
	}

	if got := readGzip(t, archivePath(path, 1)); got != "first generation" {
		t.Errorf("archive content = %q, want %q", got, "first generation")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("live log missing after rotate: %v", err)
	}
	if info.Size() != 0 {
		t.Errorf("live log size = %d, want 0", info.Size())
	}
	if w.size != 0 {
		t.Errorf("writer size = %d, want 0", w.size)
	}

	if _, err := w.Write([]byte("second generation")); err != nil {
		t.Fatalf("Write() after rotate unexpected error: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading log: %v", err)
	}
	if string(data) != "second generation" {
		t.Errorf("log = %q, want %q", data, "second generation")
	}
}

func TestRotatingWriterWriteRotatesAtThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	if _, err := w.Write([]byte("old data")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	// Pretend the file has reached the threshold rather than writing 10MB.
	w.size = maxLogSize

	if _, err := w.Write([]byte("new data")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}

	if got := readGzip(t, archivePath(path, 1)); got != "old data" {
		t.Errorf("archive content = %q, want %q", got, "old data")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading log: %v", err)
	}
	if string(data) != "new data" {
		t.Errorf("log = %q, want %q", data, "new data")
	}
}

// rotateFailure seeds a filesystem state that makes one rotation step fail.
type rotateFailure struct {
	name    string
	seed    func(t *testing.T, path string)
	wantErr bool
	// wantPreserved is the content the live log must still hold after the
	// failed rotation, before the follow-up write.
	wantPreserved string
}

func TestRotateFailurePreservesLogAndWriter(t *testing.T) {
	tests := []rotateFailure{
		{
			name: "compression failure",
			seed: func(t *testing.T, path string) {
				t.Helper()
				// A directory at the scratch path makes the archive uncreatable.
				if err := os.Mkdir(path+".rotating", 0o755); err != nil {
					t.Fatalf("seeding scratch directory: %v", err)
				}
			},
			wantErr:       true,
			wantPreserved: "data",
		},
		{
			name: "archive rename failure",
			seed: func(t *testing.T, _ string) {
				t.Helper()
				saved := renameFn
				t.Cleanup(func() { renameFn = saved })
				renameFn = func(string, string) error { return errStub }
			},
			wantErr:       true,
			wantPreserved: "data",
		},
		{
			name:          "no failure",
			seed:          func(t *testing.T, _ string) { t.Helper() },
			wantErr:       false,
			wantPreserved: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "arcanum.log")
			w, err := NewRotatingWriter(path)
			if err != nil {
				t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = w.Close() })

			if _, err := w.Write([]byte("data")); err != nil {
				t.Fatalf("Write() unexpected error: %v", err)
			}
			tc.seed(t, path)

			if err := w.rotate(); (err != nil) != tc.wantErr {
				t.Fatalf("rotate() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got := readFile(t, path); got != tc.wantPreserved {
				t.Errorf("log after rotate = %q, want %q (history must not be lost)", got, tc.wantPreserved)
			}
			if _, statErr := os.Stat(path + ".rotating"); !os.IsNotExist(statErr) {
				t.Errorf("scratch archive left behind, stat err = %v", statErr)
			}
			if _, err := w.Write([]byte("after")); err != nil {
				t.Fatalf("Write() after rotation unexpected error: %v", err)
			}
			if got := readFile(t, path); got != tc.wantPreserved+"after" {
				t.Errorf("log = %q, want %q", got, tc.wantPreserved+"after")
			}
		})
	}
}

// TestWriteSurfacesRotationError checks that a rotation failure reaches the
// caller instead of being dropped, while the payload is still written.
func TestWriteSurfacesRotationError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	if _, err := w.Write([]byte("old data")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	if err := os.Mkdir(path+".rotating", 0o755); err != nil {
		t.Fatalf("seeding scratch directory: %v", err)
	}
	w.size = maxLogSize

	n, err := w.Write([]byte("new data"))
	if err == nil {
		t.Fatal("Write() expected rotation error, got nil")
	}
	if n != len("new data") {
		t.Errorf("Write() = %d, want %d (payload must still be written)", n, len("new data"))
	}
	if got := readFile(t, path); got != "old datanew data" {
		t.Errorf("log = %q, want %q", got, "old datanew data")
	}
}

func TestWriteAfterCloseReportsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close() unexpected error: %v", err)
	}

	n, err := w.Write([]byte("x"))
	if !errors.Is(err, os.ErrClosed) {
		t.Errorf("Write() error = %v, want %v", err, os.ErrClosed)
	}
	if n != 0 {
		t.Errorf("Write() = %d, want 0", n)
	}
}

func TestRotateReopenFailureIsReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "arcanum.log")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatalf("seeding directory: %v", err)
	}
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	if _, err := w.Write([]byte("data")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	// Point the writer at a path whose parent does not exist so reopening fails.
	w.path = filepath.Join(dir, "gone", "arcanum.log")

	if w.rotate() == nil {
		t.Fatal("rotate() expected error, got nil")
	}
	if w.file != nil {
		t.Error("file should be nil after a failed reopen")
	}
	w.size = maxLogSize
	n, err := w.Write([]byte("x"))
	if err == nil {
		t.Fatal("Write() expected the rotation error while the log cannot be reopened, got nil")
	}
	if n != 0 {
		t.Errorf("Write() = %d, want 0", n)
	}
}

// TestRotateWithoutOpenFile covers rotation after the writer was closed: the
// data is already on disk, so it must still be archived.
func TestRotateWithoutOpenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	w, err := NewRotatingWriter(path)
	if err != nil {
		t.Fatalf("NewRotatingWriter() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })

	if _, err := w.Write([]byte("closed generation")); err != nil {
		t.Fatalf("Write() unexpected error: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close() unexpected error: %v", err)
	}

	if err := w.rotate(); err != nil {
		t.Fatalf("rotate() unexpected error: %v", err)
	}
	if got := readGzip(t, archivePath(path, 1)); got != "closed generation" {
		t.Errorf("archive content = %q, want %q", got, "closed generation")
	}
}

func TestShiftArchives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "arcanum.log")

	seedArchives(t, path)

	shift, err := shiftArchives(path)
	if err != nil {
		t.Fatalf("shiftArchives() unexpected error: %v", err)
	}
	shift.commit()

	tests := []struct {
		index int
		want  string
	}{
		{index: 2, want: "gen1"},
		{index: 3, want: "gen2"},
		{index: 4, want: "gen3"},
	}
	for _, tc := range tests {
		data, err := os.ReadFile(archivePath(path, tc.index))
		if err != nil {
			t.Fatalf("reading archive %d: %v", tc.index, err)
		}
		if string(data) != tc.want {
			t.Errorf("archive %d = %q, want %q (oldest generation must be discarded)",
				tc.index, data, tc.want)
		}
	}
	if _, err := os.Stat(archivePath(path, 1)); !os.IsNotExist(err) {
		t.Errorf("archive slot 1 should be free after shifting, stat err = %v", err)
	}
	if _, err := os.Stat(archivePath(path, maxLogBackups+1)); !os.IsNotExist(err) {
		t.Error("nothing should be kept beyond maxLogBackups")
	}
}

func TestShiftArchivesWithNoArchives(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "arcanum.log")

	shift, err := shiftArchives(path)
	if err != nil {
		t.Fatalf("shiftArchives() unexpected error: %v", err)
	}
	shift.commit()
	shift.rollback()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("entries = %d, want 0", len(entries))
	}
}

// seedArchives fills every backup slot with a recognisable generation marker.
func seedArchives(t *testing.T, path string) {
	t.Helper()
	for i := 1; i <= maxLogBackups; i++ {
		if err := os.WriteFile(archivePath(path, i), []byte("gen"+strconv.Itoa(i)), 0o644); err != nil {
			t.Fatalf("seeding archive %d: %v", i, err)
		}
	}
}

// assertArchivesIntact checks every slot still holds its original generation.
func assertArchivesIntact(t *testing.T, path string) {
	t.Helper()
	for i := 1; i <= maxLogBackups; i++ {
		data, err := os.ReadFile(archivePath(path, i))
		if err != nil {
			t.Fatalf("reading archive %d: %v", i, err)
		}
		if want := "gen" + strconv.Itoa(i); string(data) != want {
			t.Errorf("archive %d = %q, want %q (backups must survive a failed rotation)",
				i, data, want)
		}
	}
	if _, err := os.Stat(archivePath(path, maxLogBackups) + retiringSuffix); !os.IsNotExist(err) {
		t.Errorf("retired archive left behind, stat err = %v", err)
	}
}

func TestShiftArchivesRollbackRestoresEveryArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	seedArchives(t, path)

	shift, err := shiftArchives(path)
	if err != nil {
		t.Fatalf("shiftArchives() unexpected error: %v", err)
	}
	shift.rollback()

	assertArchivesIntact(t, path)
	if _, err := os.Stat(archivePath(path, maxLogBackups+1)); !os.IsNotExist(err) {
		t.Error("rollback must not leave an archive beyond maxLogBackups")
	}
}

// TestArchiveLogPromotionFailureKeepsBackups is the regression guard for a
// failed promotion silently eating retention: the shift must be undone so a
// repeatedly failing rotation cannot discard the history one sweep at a time.
func TestArchiveLogPromotionFailureKeepsBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	if err := os.WriteFile(path, []byte("live"), 0o644); err != nil {
		t.Fatalf("seeding log: %v", err)
	}
	seedArchives(t, path)

	saved := renameFn
	t.Cleanup(func() { renameFn = saved })
	renameFn = func(string, string) error { return errStub }

	if archiveLog(path) == nil {
		t.Fatal("archiveLog() expected error, got nil")
	}

	assertArchivesIntact(t, path)
	if got := readFile(t, path); got != "live" {
		t.Errorf("log = %q, want %q (the live log must survive too)", got, "live")
	}
}

// TestShiftArchivesMidShiftFailureRollsBack is the regression guard for a
// rename error being swallowed: if a slot cannot be shifted, a later rename
// would overwrite the archive still sitting there, so the shift must abort and
// restore every slot instead of committing a half-applied rotation.
func TestShiftArchivesMidShiftFailureRollsBack(t *testing.T) {
	tests := []struct {
		name string
		// failOn is the source slot whose rename fails; maxLogBackups is the
		// aged-out archive moved aside first.
		failOn int
	}{
		{name: "aged out archive", failOn: maxLogBackups},
		{name: "middle slot", failOn: maxLogBackups - 2},
		{name: "newest slot", failOn: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "arcanum.log")
			seedArchives(t, path)

			failing := archivePath(path, tc.failOn)
			saved := renameFn
			t.Cleanup(func() { renameFn = saved })
			renameFn = func(from, to string) error {
				if from == failing {
					return errStub
				}
				return os.Rename(from, to)
			}

			shift, err := shiftArchives(path)
			if !errors.Is(err, errStub) {
				t.Fatalf("shiftArchives() error = %v, want %v", err, errStub)
			}
			// A failed shift must be inert: committing it cannot delete
			// anything, because nothing was retired.
			shift.commit()

			assertArchivesIntact(t, path)
			if _, err := os.Stat(archivePath(path, maxLogBackups+1)); !os.IsNotExist(err) {
				t.Error("a failed shift must not leave an archive beyond maxLogBackups")
			}
		})
	}
}

// TestArchiveLogAbortsWhenShiftFails checks the failure propagates instead of
// promoting the new archive over a retention set that was never shifted.
func TestArchiveLogAbortsWhenShiftFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arcanum.log")
	if err := os.WriteFile(path, []byte("live"), 0o644); err != nil {
		t.Fatalf("seeding log: %v", err)
	}
	seedArchives(t, path)

	failing := archivePath(path, maxLogBackups-1)
	saved := renameFn
	t.Cleanup(func() { renameFn = saved })
	renameFn = func(from, to string) error {
		if from == failing {
			return errStub
		}
		return os.Rename(from, to)
	}

	if err := archiveLog(path); !errors.Is(err, errStub) {
		t.Fatalf("archiveLog() error = %v, want %v", err, errStub)
	}

	assertArchivesIntact(t, path)
	if got := readFile(t, path); got != "live" {
		t.Errorf("log = %q, want %q", got, "live")
	}
	if _, err := os.Stat(path + ".rotating"); !os.IsNotExist(err) {
		t.Errorf("scratch archive left behind, stat err = %v", err)
	}
}

func TestCompressFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "arcanum.log")
	if err := os.WriteFile(src, []byte("compress me"), 0o644); err != nil {
		t.Fatalf("seeding source: %v", err)
	}

	tests := []struct {
		name    string
		src     string
		dest    string
		wantErr bool
	}{
		{name: "success", src: src, dest: filepath.Join(dir, "out.gz")},
		{name: "missing source", src: filepath.Join(dir, "absent.log"), dest: filepath.Join(dir, "a.gz"), wantErr: true},
		{name: "unwritable destination", src: src, dest: filepath.Join(dir, "missing", "b.gz"), wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := compressFile(tc.src, tc.dest)
			if (err != nil) != tc.wantErr {
				t.Fatalf("compressFile() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got := readGzip(t, tc.dest); got != "compress me" {
				t.Errorf("decompressed = %q, want %q", got, "compress me")
			}
		})
	}
}
