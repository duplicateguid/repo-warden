package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/usage"
)

const (
	usageStatsPath  = "/api/stats"
	usageEventsPath = "/api/stats/events"
)

func usageServer(t *testing.T) *Server {
	t.Helper()
	srv := NewWithDeps(&config.Config{ServerPort: 8420}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil })
	t.Cleanup(srv.Close)
	return srv
}

func usageRequest(srv *Server, method, path, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, newLocalRequest(method, path, strings.NewReader(body)))
	return rr
}

func usageReport(t *testing.T, srv *Server, query string) usage.Report {
	t.Helper()
	rr := usageRequest(srv, http.MethodGet, usageStatsPath+query, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("report status = %d, want 200", rr.Code)
	}
	var report usage.Report
	if err := json.Unmarshal(rr.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestHandleUsageEvent(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		wantStatus   int
		wantFeatures int
		wantErrors   int
	}{
		{name: "feature", body: `{"kind":"feature","name":"Repositories view"}`, wantStatus: http.StatusNoContent, wantFeatures: 1},
		{name: "error", body: `{"kind":"error","source":"API","message":"boom"}`, wantStatus: http.StatusNoContent, wantErrors: 1},
		{name: "feature without a name", body: `{"kind":"feature"}`, wantStatus: http.StatusBadRequest},
		{name: "error without a message", body: `{"kind":"error","source":"API"}`, wantStatus: http.StatusBadRequest},
		{name: "unknown kind", body: `{"kind":"other","name":"x"}`, wantStatus: http.StatusBadRequest},
		{name: "not json", body: `{nope`, wantStatus: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := usageServer(t)
			if rr := usageRequest(srv, http.MethodPost, usageEventsPath, tc.body); rr.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rr.Code, tc.wantStatus)
			}
			report := usageReport(t, srv, "")
			if len(report.Features) != tc.wantFeatures || len(report.Errors) != tc.wantErrors {
				t.Errorf("recorded %d features and %d errors, want %d and %d",
					len(report.Features), len(report.Errors), tc.wantFeatures, tc.wantErrors)
			}
		})
	}
}

func TestHandleUsageEvent_ClipsLongNames(t *testing.T) {
	srv := usageServer(t)
	body, _ := json.Marshal(usageEvent{Kind: usageKindFeature, Name: strings.Repeat("n", usageMaxNameLen+40)})
	usageRequest(srv, http.MethodPost, usageEventsPath, string(body))
	if got := len(usageReport(t, srv, "").Features[0].Name); got != usageMaxNameLen {
		t.Errorf("name length = %d, want %d", got, usageMaxNameLen)
	}
}

func TestHandleUsageReport_Days(t *testing.T) {
	tests := []struct {
		query    string
		wantDays int
	}{
		{query: "", wantDays: usageDefaultDays},
		{query: "?days=7", wantDays: 7},
		{query: "?days=0", wantDays: usageDefaultDays},
		{query: "?days=900", wantDays: usageDefaultDays},
		{query: "?days=abc", wantDays: usageDefaultDays},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			if got := len(usageReport(t, usageServer(t), tc.query).Days); got != tc.wantDays {
				t.Errorf("days = %d, want %d", got, tc.wantDays)
			}
		})
	}
}

func TestHandleUsageReset(t *testing.T) {
	srv := usageServer(t)
	srv.recordCantripRuns("fetch", []cantrip.Result{
		{Duration: time.Second},
		{Duration: time.Second, ExitCode: 2},
		{Duration: time.Second, Error: "timed out"},
	})
	rows := usageReport(t, srv, "").Cantrips
	if len(rows) != 1 || rows[0].Runs != 3 || rows[0].Failed != 2 {
		t.Fatalf("cantrips = %+v, want 3 runs with 2 failed", rows)
	}

	if rr := usageRequest(srv, http.MethodDelete, usageStatsPath, ""); rr.Code != http.StatusNoContent {
		t.Fatalf("reset status = %d, want 204", rr.Code)
	}
	if rows := usageReport(t, srv, "").Cantrips; len(rows) != 0 {
		t.Errorf("after reset cantrips = %+v, want none", rows)
	}
}
