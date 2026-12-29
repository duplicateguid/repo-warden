package server

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/plugin"
)

// aspectListEntry is one aspect of GET /api/aspects.
type aspectListEntry struct {
	Name             string             `json:"name"`
	Version          string             `json:"version"`
	ShortDescription string             `json:"shortDescription"`
	Enabled          bool               `json:"enabled"`
	Type             string             `json:"type"`
	Author           string             `json:"author,omitempty"`
	Tabs             []plugin.AspectTab `json:"tabs,omitempty"`
	// Core marks an essential built-in aspect.
	Core bool `json:"core"`
	// Locked marks an aspect that cannot be disabled.
	Locked bool `json:"locked"`
	// Bundled marks an aspect that ships with Arcanum. It cannot be removed,
	// only disabled (unless it is also locked).
	Bundled bool `json:"bundled"`
}

type aspectDetailEntry struct {
	aspectListEntry
	LongDescription string   `json:"longDescription,omitempty"`
	Homepage        string   `json:"homepage,omitempty"`
	Entrypoint      string   `json:"entrypoint"`
	Condition       string   `json:"condition,omitempty"`
	Path            string   `json:"path"`
	EntryFile       string   `json:"entryFile"`
	Examples        []string `json:"examples,omitempty"`
	Source          *srcInfo `json:"source,omitempty"`
}

func (s *Server) handleListAspects(w http.ResponseWriter, _ *http.Request) {
	// `arc aspect` changes the directory from another process. A failed scan
	// leaves the last one.
	_ = s.aspectManager.Reload()
	aspects := s.aspectManager.List()

	entries := make([]aspectListEntry, 0, len(aspects))
	seen := make(map[string]bool, len(aspects))
	for _, a := range aspects {
		entries = append(entries, toAspectListEntry(a))
		seen[a.Manifest.Name] = true
	}

	// Include bundled aspects from the codex registry that weren't discovered
	// on disk (e.g., not yet seeded). This ensures the UI always shows them
	// regardless of filesystem state. Only core ones count as enabled: an
	// optional bundled aspect stays off until the user enables it.
	idx, err := codex.LoadIndex()
	if err == nil {
		for _, a := range idx.Aspects {
			if codex.IsBundledAspect(a.Name) && !seen[a.Name] {
				locked := codex.IsLockedAspect(a.Name)
				entries = append(entries, aspectListEntry{
					Name:             a.Name,
					Version:          "0.0.0",
					ShortDescription: a.Description,
					Enabled:          codex.IsCoreAspect(a.Name), // core aspects ship enabled
					Type:             a.Type,
					Author:           a.Author,
					Core:             codex.IsCoreAspect(a.Name),
					Locked:           locked,
					Bundled:          true,
				})
			}
		}
	}

	w.Header().Set(headerContentType, mimeApplicationJSON)
	_ = json.NewEncoder(w).Encode(map[string]any{"aspects": entries})
}

func (s *Server) handleGetAspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	a, err := s.aspectManager.Get(name)
	if err != nil {
		w.Header().Set(headerContentType, mimeApplicationJSON)
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(errorBody("aspect not found"))
		return
	}

	entry := toAspectDetailEntry(a)
	w.Header().Set(headerContentType, mimeApplicationJSON)
	json.NewEncoder(w).Encode(entry)
}

func (s *Server) handleEnableAspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	setPluginEnabled(w, s.aspectManager.SetEnabled, name, true, "enabled")
	s.applyAspectToggle(name)
}

func (s *Server) handleDisableAspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	// Locked aspects cannot be disabled.
	if codex.IsLockedAspect(name) {
		writeJSON(w, http.StatusForbidden, errorBody("cannot disable locked core aspect"))
		return
	}

	setPluginEnabled(w, s.aspectManager.SetEnabled, name, false, "disabled")
	s.applyAspectToggle(name)
}

// applyAspectToggle makes the server follow an aspect being enabled or disabled.
func (s *Server) applyAspectToggle(name string) {
	if name == codex.FamiliarsAspectName {
		s.syncFamiliarWatcher()
	}
}

func (s *Server) handleInstallAspect(w http.ResponseWriter, r *http.Request) {
	source, opts, ok := decodeInstallRequest(w, r)
	if !ok {
		return
	}

	manifest, err := s.aspectManager.Install(s.changeContext(), source, opts)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeInstallResult(w, manifest.Name, manifest.Version)
}

func (s *Server) handleRemoveAspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	// Bundled aspects (core or optional) cannot be removed: they are re-seeded
	// from the binary on every start. Optional ones can be disabled instead.
	if codex.IsBundledAspect(name) {
		writeJSON(w, http.StatusForbidden, errorBody("cannot remove a bundled aspect — disable it instead"))
		return
	}

	removePlugin(w, s.aspectManager.Remove, name)
}

func (s *Server) handleUpdateAspect(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	result, err := s.aspectManager.Update(s.changeContext(), name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errorBody(err.Error()))
		return
	}

	writeUpdateResult(w, result)
}

// handleAspectBundle serves the entrypoint bundle for an aspect.
func (s *Server) handleAspectBundle(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	a, err := s.aspectManager.Get(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if a.EntryFile == "" {
		http.Error(w, "aspect has no bundle", http.StatusNotFound)
		return
	}

	http.ServeFile(w, r, a.EntryFile)
}

// handleAspectAsset serves static assets from an aspect's directory.
func (s *Server) handleAspectAsset(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	a, err := s.aspectManager.Get(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	path, err := plugin.ResolveAssetPath(a.Dir, chi.URLParam(r, "*"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// ServeContent, unlike ServeFile, does not redirect a request for index.html
	// to its directory, which is not served.
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func toAspectListEntry(a *plugin.DiscoveredAspect) aspectListEntry {
	return aspectListEntry{
		Name:             a.Manifest.Name,
		Version:          a.Manifest.Version,
		ShortDescription: a.Manifest.ShortDescription,
		Enabled:          a.Manifest.IsEnabled(),
		Type:             a.Manifest.Type,
		Author:           a.Manifest.Author,
		Tabs:             a.Manifest.Tabs,
		Core:             a.Core,
		Locked:           codex.IsLockedAspect(a.Manifest.Name),
		Bundled:          codex.IsBundledAspect(a.Manifest.Name),
	}
}

func toAspectDetailEntry(a *plugin.DiscoveredAspect) aspectDetailEntry {
	entry := aspectDetailEntry{
		aspectListEntry: toAspectListEntry(a),
		LongDescription: a.Manifest.LongDescription,
		Homepage:        a.Manifest.Homepage,
		Entrypoint:      a.Manifest.Entrypoint,
		Condition:       a.Manifest.Condition,
		Path:            a.Dir,
		EntryFile:       a.EntryFile,
		Examples:        a.Manifest.Examples,
	}
	if a.Manifest.Source != nil {
		entry.Source = &srcInfo{
			Type: a.Manifest.Source.Type,
			URL:  a.Manifest.Source.URL,
		}
	}
	return entry
}
