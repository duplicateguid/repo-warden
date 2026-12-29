package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/plugin"
)

// runeListEntry is one rune of GET /api/runes.
type runeListEntry struct {
	Name             string   `json:"name"`
	Version          string   `json:"version"`
	ShortDescription string   `json:"shortDescription"`
	Enabled          bool     `json:"enabled"`
	Locked           bool     `json:"locked"`
	Author           string   `json:"author,omitempty"`
	Source           *srcInfo `json:"source,omitempty"`
	Subcommands      []string `json:"subcommands,omitempty"`
}

type srcInfo struct {
	Type string `json:"type"`
	URL  string `json:"url,omitempty"`
}

type runeDetailEntry struct {
	runeListEntry
	LongDescription string            `json:"longDescription,omitempty"`
	Homepage        string            `json:"homepage,omitempty"`
	Command         string            `json:"command"`
	Parent          string            `json:"parent,omitempty"`
	Path            string            `json:"path"`
	BinaryPath      string            `json:"binaryPath"`
	Examples        []string          `json:"examples,omitempty"`
	Platforms       []plugin.Platform `json:"platforms,omitempty"`
}

type installRequest struct {
	Source     string `json:"source"`
	Force      bool   `json:"force,omitempty"`
	FromSource string `json:"from_source,omitempty"`
	Branch     string `json:"branch,omitempty"`
}

func (s *Server) handleListRunes(w http.ResponseWriter, _ *http.Request) {
	plugins := s.runeManager.List()

	entries := make([]runeListEntry, 0, len(plugins))
	seen := make(map[string]bool, len(plugins))
	for _, p := range plugins {
		entries = append(entries, toRuneListEntry(p))
		seen[p.Manifest.Name] = true
	}

	// Include core runes from the codex registry that weren't discovered on
	// disk (e.g., binary not yet installed). This ensures the UI always shows
	// core runes regardless of whether their command binary is present.
	idx, err := codex.LoadIndex()
	if err == nil {
		for _, r := range idx.Runes {
			if codex.IsCoreRune(r.Name) && !seen[r.Name] {
				entries = append(entries, runeListEntry{
					Name:             r.Name,
					Version:          "0.0.0",
					ShortDescription: r.Description,
					Enabled:          true,
					Locked:           codex.IsLockedRune(r.Name),
					Author:           r.Author,
					Source:           &srcInfo{Type: "core"},
				})
			}
		}
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]any{"runes": entries})
}

func (s *Server) handleGetRune(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	p, err := s.runeManager.Get(name)
	if err != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(errorBody("rune not found"))
		return
	}

	entry := toRuneDetailEntry(p)
	w.Header().Set(headerContentType, mimeApplicationJSON)
	json.NewEncoder(w).Encode(entry)
}

func (s *Server) handleEnableRune(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	setPluginEnabled(w, s.runeManager.SetEnabled, name, true, "enabled")
}

func (s *Server) handleDisableRune(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	if codex.IsLockedRune(name) {
		writeJSON(w, http.StatusForbidden, errorBody("rune "+name+" is locked and cannot be disabled"))
		return
	}

	setPluginEnabled(w, s.runeManager.SetEnabled, name, false, "disabled")
}

func (s *Server) handleInstallRune(w http.ResponseWriter, r *http.Request) {
	source, opts, ok := decodeInstallRequest(w, r)
	if !ok {
		return
	}

	manifest, err := s.runeManager.Install(s.changeContext(), source, opts)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeInstallResult(w, manifest.Name, manifest.Version)
}

func (s *Server) handleRemoveRune(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	removePlugin(w, s.runeManager.Remove, name)
}

func (s *Server) handleUpdateRune(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	result, err := s.runeManager.Update(s.changeContext(), name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeUpdateResult(w, result)
}

func toRuneListEntry(p *plugin.DiscoveredPlugin) runeListEntry {
	entry := runeListEntry{
		Name:             p.Manifest.Name,
		Version:          p.Manifest.Version,
		ShortDescription: p.Manifest.ShortDescription,
		Enabled:          p.Manifest.IsEnabled(),
		Locked:           codex.IsLockedRune(p.Manifest.Name),
		Author:           p.Manifest.Author,
	}
	if p.Manifest.Source != nil {
		entry.Source = &srcInfo{
			Type: p.Manifest.Source.Type,
			URL:  p.Manifest.Source.URL,
		}
	}
	if len(p.Manifest.Subcommands) > 0 {
		subs := make([]string, 0, len(p.Manifest.Subcommands))
		for _, s := range p.Manifest.Subcommands {
			subs = append(subs, s.Name)
		}
		entry.Subcommands = subs
	}
	return entry
}

func toRuneDetailEntry(p *plugin.DiscoveredPlugin) runeDetailEntry {
	return runeDetailEntry{
		runeListEntry:   toRuneListEntry(p),
		LongDescription: p.Manifest.LongDescription,
		Homepage:        p.Manifest.Homepage,
		Command:         p.Manifest.Command,
		Parent:          p.Manifest.Parent,
		Path:            p.Dir,
		BinaryPath:      p.BinaryPath,
		Examples:        p.Manifest.Examples,
		Platforms:       p.Manifest.Platforms,
	}
}
