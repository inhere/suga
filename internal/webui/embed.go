// Package webui embeds the built web front end. The dist directory is a build
// product and is not tracked in git except for placeholder.html, which keeps
// the embed directive compilable before the front end has been built.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

const (
	indexFile       = "index.html"
	placeholderFile = "placeholder.html"
)

// Handler serves the embedded dist directory. The bool reports whether it is
// the real page (index.html present) rather than the placeholder.
func Handler() (http.Handler, bool) {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		// "dist" is a literal embedded directory, so this cannot happen.
		panic(err)
	}
	return HandlerFS(sub)
}

// HandlerFS serves fsys as a single page app when it has index.html, and the
// placeholder page otherwise. The bool reports whether it is the real page.
func HandlerFS(fsys fs.FS) (http.Handler, bool) {
	if st, err := fs.Stat(fsys, indexFile); err == nil && !st.IsDir() {
		return spaHandler(fsys), true
	}
	return placeholderHandler(fsys), false
}

func spaHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != indexFile {
			if st, err := fs.Stat(fsys, name); err == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
			// A missing asset must be a 404, not index.html served as script.
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, fsys, indexFile)
	})
}

func placeholderHandler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(fsys, placeholderFile)
		if err != nil {
			http.Error(w, "web UI is not built into this binary", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
}
