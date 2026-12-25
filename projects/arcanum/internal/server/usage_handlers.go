package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"udit.ca/arcanum/internal/cantrip"
)

const (
	usageDefaultDays = 14
	usageMaxDays     = 90
	usageDaysParam   = "days"
	usageMaxNameLen  = 80

	usageKindFeature = "feature"
	usageKindError   = "error"
)

// usageEvent is one thing the dashboard reports: a feature being used, or an
// error it showed.
type usageEvent struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

// usageDays reads the ?days= window for the per-day totals.
func usageDays(r *http.Request) int {
	days, err := strconv.Atoi(r.URL.Query().Get(usageDaysParam))
	if err != nil || days < 1 || days > usageMaxDays {
		return usageDefaultDays
	}
	return days
}

// clip shortens a reported name so a misbehaving page cannot bloat the record.
func clip(value string) string {
	if len(value) > usageMaxNameLen {
		return value[:usageMaxNameLen]
	}
	return value
}

// handleUsageReport returns everything recorded about feature use, errors and
// cantrip runs on this machine.
func (s *Server) handleUsageReport(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.usage.Report(usageDays(r)))
}

// handleUsageEvent records one event reported by the dashboard.
func (s *Server) handleUsageEvent(w http.ResponseWriter, r *http.Request) {
	var event usageEvent
	if json.NewDecoder(r.Body).Decode(&event) != nil {
		writeJSON(w, http.StatusBadRequest, errorBody(errInvalidJSON))
		return
	}
	switch {
	case event.Kind == usageKindFeature && event.Name != "":
		s.usage.Feature(clip(event.Name))
	case event.Kind == usageKindError && event.Message != "":
		s.usage.Error(clip(event.Source), event.Message)
	default:
		writeJSON(w, http.StatusBadRequest, errorBody("unknown usage event"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUsageReset forgets everything recorded so far.
func (s *Server) handleUsageReset(w http.ResponseWriter, _ *http.Request) {
	s.usage.Reset()
	w.WriteHeader(http.StatusNoContent)
}

// recordCantripRuns notes each run of a cantrip and whether it failed.
func (s *Server) recordCantripRuns(name string, results []cantrip.Result) {
	for _, result := range results {
		s.usage.Cantrip(name, result.Duration, result.ExitCode != 0 || result.Error != "")
	}
}
