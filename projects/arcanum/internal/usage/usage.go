// Package usage keeps a local record of which features are used and which
// errors occur, so the Stats view can show them. Nothing leaves this machine.
//
// Entry points: NewStore and Store.Report.
package usage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"udit.ca/arcanum/internal/atomicfile"
)

const (
	fileName       = "stats.json"
	dayLayout      = "2006-01-02"
	maxErrors      = 200 // distinct source+message groups kept
	maxDurations   = 50  // recent runs kept per cantrip for the median
	maxDays        = 90  // days of per-day totals kept
	maxMessageLen  = 300
	filePerm       = 0o600
	dirPerm        = 0o700
	errorSeparator = "\x00"
)

// Counter is how often something happened and when it last did.
type Counter struct {
	Count int       `json:"count"`
	Last  time.Time `json:"last"`
}

// ErrorGroup is one distinct error, counted.
type ErrorGroup struct {
	Source  string    `json:"source"`
	Message string    `json:"message"`
	Count   int       `json:"count"`
	Last    time.Time `json:"last"`
}

// CantripStats is the record of one cantrip's runs.
type CantripStats struct {
	Runs        int       `json:"runs"`
	Failed      int       `json:"failed"`
	Last        time.Time `json:"last"`
	DurationsMs []int64   `json:"durationsMs"`
}

// data is the persisted form.
type data struct {
	Since    time.Time                `json:"since"`
	Features map[string]*Counter      `json:"features"`
	Errors   map[string]*ErrorGroup   `json:"errors"`
	Cantrips map[string]*CantripStats `json:"cantrips"`
	Days     map[string]int           `json:"days"`
}

// FeatureRow, CantripRow and DayRow are the report's sorted rows.
type (
	// FeatureRow is one feature's usage.
	FeatureRow struct {
		Name string `json:"name"`
		Counter
	}
	// CantripRow is one cantrip's runs, with the median duration worked out.
	CantripRow struct {
		Name     string    `json:"name"`
		Runs     int       `json:"runs"`
		Failed   int       `json:"failed"`
		MedianMs int64     `json:"medianMs"`
		Last     time.Time `json:"last"`
	}
	// DayRow is the number of recorded actions on one day.
	DayRow struct {
		Date  string `json:"date"`
		Count int    `json:"count"`
	}
)

// Report is what the Stats view shows: everything recorded about feature use,
// errors and cantrip runs on this machine.
type Report struct {
	Since    time.Time    `json:"since"`
	Features []FeatureRow `json:"features"`
	Errors   []ErrorGroup `json:"errors"`
	Cantrips []CantripRow `json:"cantrips"`
	Days     []DayRow     `json:"days"`
}

// Store records usage and persists it. It is safe for concurrent use. A nil
// Store ignores every call, so callers need not check for one.
type Store struct {
	mu   sync.Mutex
	path string
	now  func() time.Time
	logf func(format string, args ...any)
	data data
}

// Option sets up a Store before it loads its record.
type Option func(*Store)

// WithLogger sends the Store's log lines, one per call, to logf instead of the
// standard logger.
func WithLogger(logf func(format string, args ...any)) Option {
	return func(s *Store) { s.logf = logf }
}

// NewStore loads the record kept in dir, or starts a new one. With an empty
// dir the record lives in memory only.
func NewStore(dir string, opts ...Option) *Store {
	s := &Store{now: time.Now, logf: log.Printf}
	if dir != "" {
		s.path = filepath.Join(dir, fileName)
	}
	for _, opt := range opts {
		opt(s)
	}
	s.data = s.load()
	return s
}

func (s *Store) blank() data {
	return data{
		Since:    s.now(),
		Features: map[string]*Counter{},
		Errors:   map[string]*ErrorGroup{},
		Cantrips: map[string]*CantripStats{},
		Days:     map[string]int{},
	}
}

// load reads the saved record; a missing file starts afresh. So does one that
// cannot be used, which is kept: see keepAside.
func (s *Store) load() data {
	fresh := s.blank()
	if s.path == "" {
		return fresh
	}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return fresh
	}
	if err != nil {
		s.stopSaving("usage is not being saved: %v", err)
		return fresh
	}
	loaded := fresh
	if err := json.Unmarshal(raw, &loaded); err != nil {
		s.keepAside(err)
		return s.blank()
	}
	return fillMaps(loaded)
}

// keepAside moves a file that could not be parsed out of the way, so that the
// next save does not destroy it.
func (s *Store) keepAside(parseErr error) {
	aside, err := atomicfile.SetAside(s.path, s.now(), filePerm)
	if err != nil {
		s.stopSaving("usage is not being saved: %v; moving %s aside: %v", parseErr, s.path, err)
		return
	}
	s.logf("parsing %s: %v; moved it to %s and started an empty record", s.path, parseErr, aside)
}

// stopSaving keeps the record in memory only, so that nothing writes over a file
// that was not read, and says why.
func (s *Store) stopSaving(format string, args ...any) {
	s.path = ""
	s.logf(format, args...)
}

// fillMaps replaces maps a saved file left null.
func fillMaps(d data) data {
	if d.Features == nil {
		d.Features = map[string]*Counter{}
	}
	if d.Errors == nil {
		d.Errors = map[string]*ErrorGroup{}
	}
	if d.Cantrips == nil {
		d.Cantrips = map[string]*CantripStats{}
	}
	if d.Days == nil {
		d.Days = map[string]int{}
	}
	return d
}

// saveLocked writes the record. A failed write only loses statistics, so it
// is not reported.
func (s *Store) saveLocked() {
	if s.path == "" {
		return
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(s.path), dirPerm) != nil {
		return
	}
	_ = atomicfile.Write(s.path, raw, filePerm)
}

// countDayLocked adds one action to today and drops days past the limit.
func (s *Store) countDayLocked(at time.Time) {
	s.data.Days[at.Format(dayLayout)]++
	if len(s.data.Days) <= maxDays {
		return
	}
	cutoff := at.AddDate(0, 0, -maxDays).Format(dayLayout)
	for day := range s.data.Days {
		if day < cutoff {
			delete(s.data.Days, day)
		}
	}
}

// Feature records one use of a feature.
func (s *Store) Feature(name string) {
	if s == nil || name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.now()
	counter := s.data.Features[name]
	if counter == nil {
		counter = &Counter{}
		s.data.Features[name] = counter
	}
	counter.Count++
	counter.Last = at
	s.countDayLocked(at)
	s.saveLocked()
}

// Error records one occurrence of an error, grouped by source and message.
func (s *Store) Error(source, message string) {
	if s == nil || message == "" {
		return
	}
	if len(message) > maxMessageLen {
		message = message[:maxMessageLen]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := source + errorSeparator + message
	group := s.data.Errors[key]
	if group == nil {
		s.evictOldestErrorLocked()
		group = &ErrorGroup{Source: source, Message: message}
		s.data.Errors[key] = group
	}
	group.Count++
	group.Last = s.now()
	s.saveLocked()
}

// evictOldestErrorLocked makes room for a new error group at the limit.
func (s *Store) evictOldestErrorLocked() {
	if len(s.data.Errors) < maxErrors {
		return
	}
	oldest := ""
	for key, group := range s.data.Errors {
		if oldest == "" || group.Last.Before(s.data.Errors[oldest].Last) {
			oldest = key
		}
	}
	delete(s.data.Errors, oldest)
}

// Cantrip records one run of a cantrip.
func (s *Store) Cantrip(name string, duration time.Duration, failed bool) {
	if s == nil || name == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	at := s.now()
	stats := s.data.Cantrips[name]
	if stats == nil {
		stats = &CantripStats{}
		s.data.Cantrips[name] = stats
	}
	stats.Runs++
	if failed {
		stats.Failed++
	}
	stats.Last = at
	stats.DurationsMs = append(stats.DurationsMs, duration.Milliseconds())
	if len(stats.DurationsMs) > maxDurations {
		stats.DurationsMs = stats.DurationsMs[len(stats.DurationsMs)-maxDurations:]
	}
	s.countDayLocked(at)
	s.saveLocked()
}

// Reset forgets everything recorded so far.
func (s *Store) Reset() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = s.blank()
	s.saveLocked()
}

// Report returns everything recorded, each list sorted most-used or most
// recent first, and the last `days` days of per-day totals, oldest first.
func (s *Store) Report(days int) Report {
	if s == nil {
		return Report{Features: []FeatureRow{}, Errors: []ErrorGroup{}, Cantrips: []CantripRow{}, Days: []DayRow{}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return Report{
		Since:    s.data.Since,
		Features: s.featureRowsLocked(),
		Errors:   s.errorRowsLocked(),
		Cantrips: s.cantripRowsLocked(),
		Days:     s.dayRowsLocked(days),
	}
}

func (s *Store) featureRowsLocked() []FeatureRow {
	rows := make([]FeatureRow, 0, len(s.data.Features))
	for name, counter := range s.data.Features {
		rows = append(rows, FeatureRow{Name: name, Counter: *counter})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

func (s *Store) errorRowsLocked() []ErrorGroup {
	rows := make([]ErrorGroup, 0, len(s.data.Errors))
	for _, group := range s.data.Errors {
		rows = append(rows, *group)
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].Last.Equal(rows[j].Last) {
			return rows[i].Last.After(rows[j].Last)
		}
		return rows[i].Message < rows[j].Message
	})
	return rows
}

func (s *Store) cantripRowsLocked() []CantripRow {
	rows := make([]CantripRow, 0, len(s.data.Cantrips))
	for name, stats := range s.data.Cantrips {
		rows = append(rows, CantripRow{Name: name, Runs: stats.Runs, Failed: stats.Failed, MedianMs: median(stats.DurationsMs), Last: stats.Last})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Runs != rows[j].Runs {
			return rows[i].Runs > rows[j].Runs
		}
		return rows[i].Name < rows[j].Name
	})
	return rows
}

func (s *Store) dayRowsLocked(days int) []DayRow {
	rows := make([]DayRow, 0, max(days, 0))
	today := s.now()
	for offset := days - 1; offset >= 0; offset-- {
		date := today.AddDate(0, 0, -offset).Format(dayLayout)
		rows = append(rows, DayRow{Date: date, Count: s.data.Days[date]})
	}
	return rows
}

func median(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}
