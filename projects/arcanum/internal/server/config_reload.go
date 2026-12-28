package server

import (
	"fmt"
	"time"

	"udit.ca/arcanum/internal/config"
)

// configSource tracks config.yaml on disk so the daemon can pick up edits made
// by another process. The `arc` CLI (`arc scan`, `arc cantrip add`, …) writes
// the file directly; without this the daemon keeps serving its startup copy
// and its next save silently discards the CLI's change, which is why a scan
// from the terminal used to need `arc daemon restart` to show up.
type configSource struct {
	load    func() (*config.Config, error)
	modTime func() time.Time
	seen    time.Time
}

// newConfigSource starts tracking from the file's current state, which is the
// state the caller has just loaded.
func newConfigSource(load func() (*config.Config, error), modTime func() time.Time) *configSource {
	return &configSource{load: load, modTime: modTime, seen: modTime()}
}

// markSeen records that the file on disk now matches the live config (the
// daemon has just saved it). Safe on a nil source.
func (c *configSource) markSeen() {
	if c != nil {
		c.seen = c.modTime()
	}
}

// changed reports the file's modification time when it differs from the last
// state the daemon saw.
func (c *configSource) changed() (time.Time, bool) {
	if c == nil {
		return time.Time{}, false
	}
	now := c.modTime()
	return now, !now.IsZero() && !now.Equal(c.seen)
}

// reloadConfigIfChanged folds an external edit of config.yaml into the live
// config. It is called on the read paths the dashboard polls and before every
// daemon-side save.
func (s *Server) reloadConfigIfChanged() {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.reloadConfigIfChangedLocked()
}

// reloadConfigIfChangedLocked is reloadConfigIfChanged for callers that already
// hold cfgMu. The loaded config replaces the live one in place, so every holder
// of the *config.Config pointer sees it. A file that is blank or cannot be
// parsed (for example one caught mid-write) is left for the next call to retry.
func (s *Server) reloadConfigIfChangedLocked() {
	stamp, changed := s.cfgSource.changed()
	if !changed {
		return
	}
	loaded, err := s.cfgSource.load()
	if err != nil {
		_, _ = fmt.Fprintf(s.logWriter, "config: ignoring external change, reload failed: %v\n", err)
		return
	}
	*s.cfg = *loaded
	s.cfgSource.seen = stamp
	s.applyRunningConfigLocked()
	_, _ = fmt.Fprintf(s.logWriter, "config: reloaded after an external change\n")
}
