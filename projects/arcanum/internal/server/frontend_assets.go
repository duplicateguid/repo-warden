package server

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	headerAcceptEncoding  = "Accept-Encoding"
	headerContentEncoding = "Content-Encoding"
	headerContentLength   = "Content-Length"
	headerVary            = "Vary"

	// A hashed file name changes with its content, so a browser may keep the
	// file for a year without asking again.
	cacheControlImmutable = "public, max-age=31536000, immutable"
)

// hashedAsset matches the names Vite gives the files it builds: assets/ and a
// name ending in an eight-character content hash. Nothing else may be cached as
// immutable, index.html least of all: it carries the auth token.
var hashedAsset = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8}\.[A-Za-z0-9]+$`)

// precompressed lists the encodings the build writes next to an asset, the
// smaller one first.
var precompressed = []struct{ coding, suffix string }{
	{coding: "br", suffix: ".br"},
	{coding: "gzip", suffix: ".gz"},
}

// assetHandler serves the embedded files: the precompressed copy of one where
// the build wrote it and the browser accepts it, the file itself otherwise.
func assetHandler(files fs.FS) http.Handler {
	plain := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if hashedAsset.MatchString(name) {
			w.Header().Set(headerCacheControl, cacheControlImmutable)
		}
		if !serveCompressed(w, r, files, name) {
			plain.ServeHTTP(w, r)
		}
	})
}

// serveCompressed writes a precompressed copy of name and reports whether it
// did. It sets Vary whenever such a copy exists, also when the request does not
// accept it, so that a cache does not hand one browser's answer to another.
func serveCompressed(w http.ResponseWriter, r *http.Request, files fs.FS, name string) bool {
	accepted := r.Header.Get(headerAcceptEncoding)
	for _, c := range precompressed {
		data, err := fs.ReadFile(files, name+c.suffix)
		if err != nil {
			continue
		}
		w.Header().Add(headerVary, headerAcceptEncoding)
		if !acceptsEncoding(accepted, c.coding) {
			continue
		}
		w.Header().Set(headerContentType, mime.TypeByExtension(path.Ext(name)))
		w.Header().Set(headerContentEncoding, c.coding)
		w.Header().Set(headerContentLength, strconv.Itoa(len(data)))
		_, _ = w.Write(data)
		return true
	}
	return false
}

// acceptsEncoding reports whether an Accept-Encoding header names coding with a
// quality above zero.
func acceptsEncoding(header, coding string) bool {
	for part := range strings.SplitSeq(header, ",") {
		token, params, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(token), coding) {
			return quality(params) > 0
		}
	}
	return false
}

// quality reads the q parameter of an Accept-Encoding entry, 1 when it has none.
func quality(params string) float64 {
	value, found := strings.CutPrefix(strings.TrimSpace(params), "q=")
	if !found {
		return 1
	}
	q, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return q
}
