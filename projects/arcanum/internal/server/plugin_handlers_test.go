package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"udit.ca/arcanum/internal/plugin"
)

func TestDecodeInstallRequest(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		wantOK         bool
		wantSource     string
		wantForce      bool
		wantFromSource string
		wantBranch     string
		wantCode       int
		wantError      string
	}{
		{
			name:           "valid request",
			body:           `{"source":"github.com/acme/rune","force":true,"from_source":"acme/plugins","branch":"feature"}`,
			wantOK:         true,
			wantSource:     "github.com/acme/rune",
			wantForce:      true,
			wantFromSource: "acme/plugins",
			wantBranch:     "feature",
			wantCode:       http.StatusOK,
		},
		{
			name:      "malformed json",
			body:      `{nope`,
			wantCode:  http.StatusBadRequest,
			wantError: errInvalidJSON,
		},
		{
			name:      "blank source",
			body:      `{"source":""}`,
			wantCode:  http.StatusBadRequest,
			wantError: "source is required",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			source, opts, ok := decodeInstallRequest(rec, httptest.NewRequest(http.MethodPost, "/plugins", strings.NewReader(tc.body)))

			if ok != tc.wantOK {
				t.Fatalf("ok: got %v want %v (body=%s)", ok, tc.wantOK, rec.Body)
			}
			if rec.Code != tc.wantCode {
				t.Fatalf("status: got %d want %d (body=%s)", rec.Code, tc.wantCode, rec.Body)
			}
			if !tc.wantOK {
				assertResponseErrorContains(t, rec, tc.wantError)
				return
			}
			if source != tc.wantSource || opts.Force != tc.wantForce || opts.FromSource != tc.wantFromSource || opts.Branch != tc.wantBranch {
				t.Fatalf("decoded request: source=%q opts=%+v", source, opts)
			}
		})
	}
}

func TestWritePluginResults(t *testing.T) {
	t.Run("install", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeInstallResult(rec, "rune-name", "1.2.3")

		assertJSONResponse(t, rec, http.StatusCreated, map[string]any{
			"status":  "installed",
			"name":    "rune-name",
			"version": "1.2.3",
		})
	})

	t.Run("update", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writeUpdateResult(rec, &plugin.UpdateResult{
			Name:       "rune-name",
			OldVersion: "1.2.2",
			NewVersion: "1.2.3",
			UpToDate:   false,
			Skipped:    true,
		})

		assertJSONResponse(t, rec, http.StatusOK, map[string]any{
			"name":       "rune-name",
			"oldVersion": "1.2.2",
			"newVersion": "1.2.3",
			"upToDate":   false,
			"skipped":    true,
		})
	})
}

func TestSetPluginEnabled(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantCode  int
		wantBody  map[string]any
		wantError string
	}{
		{name: "success", wantCode: http.StatusOK, wantBody: map[string]any{"status": "enabled"}},
		{name: "manager error", err: errors.New("cannot enable"), wantCode: http.StatusInternalServerError, wantError: "cannot enable"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			var gotName string
			var gotEnabled bool
			setPluginEnabled(rec, func(name string, enabled bool) error {
				gotName = name
				gotEnabled = enabled
				return tc.err
			}, "clusters", true, "enabled")

			if gotName != "clusters" || !gotEnabled {
				t.Fatalf("setEnabled called with name=%q enabled=%v", gotName, gotEnabled)
			}
			if tc.wantError != "" {
				if rec.Code != tc.wantCode {
					t.Fatalf("status: got %d want %d (body=%s)", rec.Code, tc.wantCode, rec.Body)
				}
				assertResponseErrorContains(t, rec, tc.wantError)
				return
			}
			assertJSONResponse(t, rec, tc.wantCode, tc.wantBody)
		})
	}
}

func TestRemovePlugin(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantCode  int
		wantBody  map[string]any
		wantError string
	}{
		{name: "success", wantCode: http.StatusOK, wantBody: map[string]any{"status": "removed"}},
		{name: "manager error", err: errors.New("cannot remove"), wantCode: http.StatusInternalServerError, wantError: "cannot remove"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			var gotName string
			removePlugin(rec, func(name string) error {
				gotName = name
				return tc.err
			}, "clusters")

			if gotName != "clusters" {
				t.Fatalf("remove called with name=%q", gotName)
			}
			if tc.wantError != "" {
				if rec.Code != tc.wantCode {
					t.Fatalf("status: got %d want %d (body=%s)", rec.Code, tc.wantCode, rec.Body)
				}
				assertResponseErrorContains(t, rec, tc.wantError)
				return
			}
			assertJSONResponse(t, rec, tc.wantCode, tc.wantBody)
		})
	}
}

func assertResponseErrorContains(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	message, _ := body["error"].(string)
	if !strings.Contains(message, want) {
		t.Fatalf("error: got %q, want it to contain %q", message, want)
	}
}

func assertJSONResponse(t *testing.T, rec *httptest.ResponseRecorder, wantCode int, wantBody map[string]any) {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("status: got %d want %d (body=%s)", rec.Code, wantCode, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for key, want := range wantBody {
		if got[key] != want {
			t.Fatalf("body[%s]: got %#v want %#v (body=%v)", key, got[key], want, got)
		}
	}
}
