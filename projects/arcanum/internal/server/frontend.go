package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"udit.ca/arcanum/internal/auth"
)

// serveFrontend serves the embedded frontend assets or falls back to a message.
func (s *Server) serveFrontend(r chi.Router) {
	if frontendFS != nil {
		assets := assetHandler(frontendFS)
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			// Try to serve the file directly
			path := strings.TrimPrefix(r.URL.Path, "/")
			if path == "" {
				path = fileIndexHTML
			}

			// For index.html, inject auth token
			if path == fileIndexHTML || r.URL.Path == "/" {
				s.serveIndexWithToken(w)
				return
			}

			// Check if file exists in the embedded FS
			if f, err := frontendFS.Open(path); err == nil {
				f.Close()
				assets.ServeHTTP(w, r)
				return
			}

			// SPA fallback: serve index.html for unmatched routes
			s.serveIndexWithToken(w)
		})
	} else {
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(headerContentType, "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprint(w, `<!DOCTYPE html><html><body>
				<h1>Arcanum Dashboard</h1>
				<p>Frontend not embedded. Run <code>pnpm build</code> and rebuild the Go binary.</p>
				<p>For development, run <code>pnpm dev</code> separately and use the Vite dev server.</p>
			</body></html>`)
		})
	}
}

// serveIndexWithToken reads index.html from the embedded FS and injects the
// auth token as a meta tag before serving. The token changes on every daemon
// start, so the document must never be reused from a browser cache: a tab
// restored after a reboot would otherwise carry the previous daemon's token.
func (s *Server) serveIndexWithToken(w http.ResponseWriter) {
	data, err := fs.ReadFile(frontendFS, fileIndexHTML)
	if err != nil {
		http.Error(w, "index.html not found", http.StatusInternalServerError)
		return
	}

	html := string(data)
	if s.authToken != "" {
		tokenMeta := fmt.Sprintf(`<meta name="%s" content="%s"></head>`, auth.TokenMetaName, s.authToken)
		html = strings.Replace(html, "</head>", tokenMeta, 1)
	}

	w.Header().Set(headerContentType, "text/html; charset=utf-8")
	w.Header().Set(headerCacheControl, cacheControlNoStore)
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, html)
}

// frontendFS is set by embed.go when the frontend is built and embedded.
var frontendFS fs.FS

// SetFrontendFS allows setting the frontend filesystem (called from embed.go).
func SetFrontendFS(f fs.FS) {
	frontendFS = f
}
