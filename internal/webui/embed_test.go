package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gookit/goutil/x/assert"
)

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHandlerFS(t *testing.T) {
	t.Run("placeholder when no index", func(t *testing.T) {
		h, real := HandlerFS(fstest.MapFS{"placeholder.html": {Data: []byte("<p>PLACEHOLDER</p>")}})
		assert.False(t, real)
		rec := get(h, "/")
		assert.Eq(t, 200, rec.Code)
		assert.StrContains(t, rec.Body.String(), "PLACEHOLDER")
		assert.StrContains(t, rec.Header().Get("Content-Type"), "text/html")
	})
	t.Run("placeholder missing file still answers", func(t *testing.T) {
		h, real := HandlerFS(fstest.MapFS{})
		assert.False(t, real)
		assert.Eq(t, 404, get(h, "/").Code)
	})
	t.Run("spa when index present", func(t *testing.T) {
		h, real := HandlerFS(fstest.MapFS{
			"index.html":       {Data: []byte("<p>SPA</p>")},
			"placeholder.html": {Data: []byte("<p>PLACEHOLDER</p>")},
			"assets/app.js":    {Data: []byte("console.log(1)")},
		})
		assert.True(t, real)
		root := get(h, "/")
		assert.StrContains(t, root.Body.String(), "SPA")
		assert.NotContains(t, root.Body.String(), "PLACEHOLDER")
		assert.StrContains(t, get(h, "/assets/app.js").Body.String(), "console.log")
		// client routes fall back to index.html; a missing asset is a 404
		assert.StrContains(t, get(h, "/s/abc").Body.String(), "SPA")
		assert.Eq(t, 404, get(h, "/assets/missing.js").Code)
	})
	t.Run("path traversal does not escape", func(t *testing.T) {
		h, _ := HandlerFS(fstest.MapFS{"index.html": {Data: []byte("SPA")}})
		assert.NotEq(t, 200, get(h, "/../../etc/passwd.txt").Code)
	})
}

func TestEmbed(t *testing.T) {
	sub, err := fs.Sub(distFS, "dist")
	assert.NoErr(t, err)
	_, err = fs.Stat(sub, placeholderFile)
	assert.NoErr(t, err)
	h, _ := Handler()
	rec := get(h, "/")
	assert.Eq(t, 200, rec.Code)
	assert.NotEmpty(t, rec.Body.String())
}
