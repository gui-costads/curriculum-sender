// Package web serves the Angular front from the API itself: one binary, one
// origin (no CORS, no proxy). The build is embedded (embed.go); in
// development the front keeps running on ng serve, with its proxy.
package web

import (
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// contentTypes for what ng build writes. Fixed here because Go reads the
// Windows registry for the others, where .js is sometimes text/plain — and
// with nosniff the browser would then refuse to run the app.
var contentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".ico":  "image/x-icon",
	".txt":  "text/plain; charset=utf-8",
}

const notBuilt = "The front is not built into this binary. In curriculum-sender-front, run: npm run build:api — then build the API again.\n"

// New serves the built front in fsys (index.html and its assets at the root).
func New(fsys fs.FS) http.Handler {
	index, err := fs.ReadFile(fsys, "index.html")
	return front{fsys: fsys, index: index, built: err == nil, csp: policy(index)}
}

type front struct {
	fsys  fs.FS
	index []byte
	built bool
	csp   string
}

func (f front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	// The API's unknown routes keep their 404; hidden files (.gitkeep) are
	// not part of the site.
	if name == "api" || strings.HasPrefix(name, "api/") || hidden(name) {
		http.NotFound(w, r)
		return
	}
	if !f.built {
		http.Error(w, notBuilt, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Security-Policy", f.csp)

	if info, err := fs.Stat(f.fsys, name); err == nil && !info.IsDir() && name != "index.html" {
		if t, ok := contentTypes[path.Ext(name)]; ok {
			w.Header().Set("Content-Type", t)
		}
		http.ServeFileFS(w, r, f.fsys, name)
		return
	}
	// A missing asset must not come back as the app: the browser would try
	// to run HTML as a script.
	if path.Ext(name) != "" && name != "index.html" {
		http.NotFound(w, r)
		return
	}
	// Anything else is a route of the app (/vagas/123): Angular's router
	// reads the address once index.html loads.
	w.Header().Set("Content-Type", contentTypes[".html"])
	w.Write(f.index)
}

func hidden(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

var metaCSP = regexp.MustCompile(`(?i)<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"`)

// policy is the header CSP for the front's responses. The browser enforces
// it together with the <meta> that autoCsp writes into index.html, so its
// script-src is the build's own (the hashes of the inline loader scripts
// plus 'strict-dynamic': only those run, and only they load the rest). The
// rest keeps everything to this origin; styles allow inline because Angular
// adds each component's CSS in a <style> element (the front never renders
// HTML from data, so there is no CSS injection point).
func policy(index []byte) string {
	scripts := "script-src 'self'"
	if m := metaCSP.FindSubmatch(index); m != nil {
		for _, directive := range strings.Split(string(m[1]), ";") {
			if d := strings.TrimSpace(directive); strings.HasPrefix(d, "script-src ") {
				scripts = d
			}
		}
	}
	return strings.Join([]string{
		"default-src 'self'",
		scripts,
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data:",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}
