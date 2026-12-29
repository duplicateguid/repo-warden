package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/updater"
)

const testServerVersion = "1.2.3"

func TestHandleVersionChangelog(t *testing.T) {
	originalFetchReleaseBody := fetchReleaseBody
	t.Cleanup(func() {
		fetchReleaseBody = originalFetchReleaseBody
	})

	testCases := []struct {
		name        string
		path        string
		serverTag   string
		wantTag     string
		body        string
		fetchErr    error
		wantStatus  int
		wantBody    string
		wantErrBody string
	}{
		{
			name:       "uses query tag",
			path:       "/api/version/changelog?tag=v2.0.0",
			serverTag:  testServerVersion,
			wantTag:    "v2.0.0",
			body:       "release notes",
			wantStatus: http.StatusOK,
			wantBody:   "release notes",
		},
		{
			name:       "defaults to server version",
			path:       "/api/version/changelog",
			serverTag:  testServerVersion,
			wantTag:    testServerVersion,
			body:       "current release notes",
			wantStatus: http.StatusOK,
			wantBody:   "current release notes",
		},
		{
			name:        "returns fetch error",
			path:        "/api/version/changelog?tag=v9.9.9",
			serverTag:   testServerVersion,
			wantTag:     "v9.9.9",
			fetchErr:    errors.New("fetch failed"),
			wantStatus:  http.StatusInternalServerError,
			wantErrBody: "fetch failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotTag string
			fetchReleaseBody = func(_ context.Context, tag string) (string, error) {
				gotTag = tag
				return tc.body, tc.fetchErr
			}

			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithVersion(tc.serverTag))
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			resp, err := http.Get(ts.URL + tc.path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if gotTag != tc.wantTag {
				t.Fatalf("fetchReleaseBody tag = %q, want %q", gotTag, tc.wantTag)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}

			var body map[string]string
			decodeJSON(t, resp, &body)
			if tc.wantErrBody != "" {
				if body[jsonKeyError] != tc.wantErrBody {
					t.Fatalf("error = %q, want %q", body[jsonKeyError], tc.wantErrBody)
				}
				return
			}
			if body["body"] != tc.wantBody {
				t.Fatalf("body = %q, want %q", body["body"], tc.wantBody)
			}
		})
	}
}

func TestHandleForceUpdate(t *testing.T) {
	originalForceUpdate := forceUpdate
	t.Cleanup(func() {
		forceUpdate = originalForceUpdate
	})

	testCases := []struct {
		name            string
		currentVersion  string
		newTag          string
		updateErr       error
		wantStatus      int
		wantRespStatus  string
		wantRespVersion string
		wantErrBody     string
	}{
		{
			name:            "already up to date",
			currentVersion:  testServerVersion,
			wantStatus:      http.StatusOK,
			wantRespStatus:  "up_to_date",
			wantRespVersion: testServerVersion,
		},
		{
			name:            "update applied",
			currentVersion:  testServerVersion,
			newTag:          "v1.2.4",
			updateErr:       updater.ErrUpdateApplied,
			wantStatus:      http.StatusOK,
			wantRespStatus:  "updated",
			wantRespVersion: "v1.2.4",
		},
		{
			name:           "returns update error",
			currentVersion: testServerVersion,
			updateErr:      errors.New("update failed"),
			wantStatus:     http.StatusInternalServerError,
			wantErrBody:    "update failed",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var gotVersion string
			forceUpdate = func(_ context.Context, version string) (string, error) {
				gotVersion = version
				return tc.newTag, tc.updateErr
			}

			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithVersion(tc.currentVersion), WithCapabilities(platform.For(platform.Linux)))
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/update", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if gotVersion != tc.currentVersion {
				t.Fatalf("forceUpdate version = %q, want %q", gotVersion, tc.currentVersion)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}

			var body map[string]string
			decodeJSON(t, resp, &body)
			if tc.wantErrBody != "" {
				if body[jsonKeyError] != tc.wantErrBody {
					t.Fatalf("error = %q, want %q", body[jsonKeyError], tc.wantErrBody)
				}
				return
			}
			if body[jsonKeyStatus] != tc.wantRespStatus {
				t.Fatalf("status body = %q, want %q", body[jsonKeyStatus], tc.wantRespStatus)
			}
			if body["version"] != tc.wantRespVersion {
				t.Fatalf("version body = %q, want %q", body["version"], tc.wantRespVersion)
			}
		})
	}
}

func TestHandleForceUpdateRunsUpdateAppliedHook(t *testing.T) {
	originalForceUpdate := forceUpdate
	t.Cleanup(func() { forceUpdate = originalForceUpdate })

	const newTag = "v1.2.4"
	testCases := []struct {
		name      string
		tag       string
		updateErr error
		wantHook  bool
	}{
		{name: "update applied", tag: newTag, updateErr: updater.ErrUpdateApplied, wantHook: true},
		{name: "already up to date"},
		{name: "update failed", updateErr: errors.New("update failed")},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			forceUpdate = func(context.Context, string) (string, error) { return tc.tag, tc.updateErr }

			applied := make(chan string, 1)
			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, WithVersion(testServerVersion), WithCapabilities(platform.For(platform.Linux)))
			srv.SetUpdateApplied(func(tag string) { applied <- tag })
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			resp, err := http.Post(ts.URL+"/api/update", "", nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()

			if !tc.wantHook {
				select {
				case tag := <-applied:
					t.Fatalf("hook ran with %q, want it not to run", tag)
				case <-time.After(50 * time.Millisecond):
				}
				return
			}
			select {
			case tag := <-applied:
				if tag != newTag {
					t.Fatalf("hook tag = %q, want %q", tag, newTag)
				}
			case <-time.After(time.Second):
				t.Fatal("hook did not run after an applied update")
			}
		})
	}
}

func TestHandleForceUpdateRefusedWhereUnsupported(t *testing.T) {
	originalForceUpdate := forceUpdate
	t.Cleanup(func() { forceUpdate = originalForceUpdate })
	forceUpdate = func(context.Context, string) (string, error) {
		t.Error("the updater ran on a platform without in-app updates")
		return "", nil
	}

	srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithVersion(testServerVersion), WithCapabilities(platform.For(platform.Darwin)))
	srv.SetUpdateApplied(func(string) { t.Error("the restart hook ran without an update") })
	t.Cleanup(srv.Close)

	rec := httptest.NewRecorder()
	srv.handleForceUpdate(rec, httptest.NewRequest(http.MethodPost, "/api/update", nil))

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "`arc update`") {
		t.Errorf("body = %q, want it to name the command to run", rec.Body.String())
	}
}

func TestHandleVersion(t *testing.T) {
	const version = "1.2.3"
	testCases := []struct {
		name string
		opts []TestOption
		want platform.Capabilities
	}{
		{name: "running platform by default", want: platform.Current()},
		{
			name: "linux",
			opts: []TestOption{WithCapabilities(platform.For(platform.Linux))},
			want: platform.For(platform.Linux),
		},
		{
			name: "darwin",
			opts: []TestOption{WithCapabilities(platform.For(platform.Darwin))},
			want: platform.For(platform.Darwin),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := append([]TestOption{WithVersion(version)}, tc.opts...)
			srv := NewWithDeps(&config.Config{}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil }, opts...)
			ts := httptest.NewServer(srv.Handler())
			defer ts.Close()

			resp, err := http.Get(ts.URL + "/api/version")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected 200, got %d", resp.StatusCode)
			}

			var body struct {
				Version      string                `json:"version"`
				Capabilities platform.Capabilities `json:"capabilities"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}
			if body.Version != version {
				t.Errorf("version = %q, want %q", body.Version, version)
			}
			if body.Capabilities != tc.want {
				t.Errorf("capabilities = %+v, want %+v", body.Capabilities, tc.want)
			}
		})
	}
}
