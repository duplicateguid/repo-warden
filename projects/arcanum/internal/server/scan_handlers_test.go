package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/config"
)

func TestHandleScan_WithPath(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(root string) ([]string, error) {
			return []string{"/some/dir/repo1", "/some/dir/repo2"}, nil
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["found"].(float64)) != 2 {
		t.Fatalf("want found=2, got %v", result["found"])
	}
	if int(result["added"].(float64)) != 2 {
		t.Fatalf("want added=2, got %v", result["added"])
	}
}

func TestHandleScan_AllRoots(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{"/root1"}}
	sc := &mockScanner{
		scan: func(root string) ([]string, error) {
			return []string{"/root1/repo-a"}, nil
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("want 200, got %d", resp.StatusCode)
	}

	var result map[string]any
	decodeJSON(t, resp, &result)
	if int(result["found"].(float64)) != 1 {
		t.Fatalf("want found=1, got %v", result["found"])
	}
}

func TestHandleScan_NoRoots(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", resp.StatusCode)
	}

	var body map[string]string
	decodeJSON(t, resp, &body)
	if body[jsonKeyError] != errNoScanRoots {
		t.Fatalf("want error %q, got %q", errNoScanRoots, body[jsonKeyError])
	}
}

func TestHandleScan_ScanError(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(string) ([]string, error) {
			return nil, errors.New("scan boom")
		},
	}
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, nil)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var result map[string]string
	decodeJSON(t, resp, &result)
	if result[jsonKeyError] != "scan boom" {
		t.Fatalf("want error 'scan boom', got %q", result[jsonKeyError])
	}
}

func TestHandleScan_SaveError(t *testing.T) {
	cfg := &config.Config{ScanRoots: []string{}}
	sc := &mockScanner{
		scan: func(string) ([]string, error) {
			return []string{"/some/dir/repo1"}, nil
		},
	}
	saver := func(*config.Config) error { return errors.New("disk full") }
	g := &mockGit{}
	ts := newTestServer(cfg, g, sc, saver)
	defer ts.Close()

	body := scanBody(t, t.TempDir())
	resp, err := http.Post(ts.URL+"/api/scan", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("want 500, got %d", resp.StatusCode)
	}

	var result map[string]string
	decodeJSON(t, resp, &result)
	if result[jsonKeyError] != errSaveFailed {
		t.Fatalf("want error %q, got %q", errSaveFailed, result[jsonKeyError])
	}
}
