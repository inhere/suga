package personal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestDirKey: the key is what SameDir compares, so different spellings of one
// directory share a key and different directories do not.
func TestDirKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Work")
	assert.Require(t, assert.NoErr(t, os.MkdirAll(dir, 0o755)))

	t.Run("spellings of one directory share a key", func(t *testing.T) {
		key := DirKey(dir)
		assert.Eq(t, key, DirKey(dir+string(filepath.Separator)))
		assert.Eq(t, key, DirKey(filepath.Join(dir, ".", "sub", "..")))
		assert.Neq(t, "", key)
	})

	t.Run("different directories differ and empty stays empty", func(t *testing.T) {
		assert.Neq(t, DirKey(dir), DirKey(dir+"2"))
		assert.Eq(t, "", DirKey("  "))
	})

	t.Run("symlinks resolve to the target's key", func(t *testing.T) {
		link := filepath.Join(filepath.Dir(dir), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Skip("symlinks are not available:", err)
		}
		assert.Eq(t, DirKey(dir), DirKey(link))
	})

	t.Run("case folds only on a case-insensitive file system", func(t *testing.T) {
		// Resolve the base first: Windows Temp may be a short (RUNNER~1) path,
		// and NormalizeDir renders the resolved spelling.
		base := NormalizeDir(dir)
		upper, lower := filepath.Join(base, "ABC"), filepath.Join(base, "abc")
		normU, keyU := normalizeDirKey(upper, true)
		_, keyL := normalizeDirKey(lower, true)
		assert.Eq(t, keyU, keyL)
		// The display form keeps the spelling; only the key is folded.
		assert.Eq(t, upper, normU)
		_, plainU := normalizeDirKey(upper, false)
		_, plainL := normalizeDirKey(lower, false)
		assert.Neq(t, plainU, plainL)
	})

	t.Run("NormalizeDirKey agrees with NormalizeDir and DirKey", func(t *testing.T) {
		norm, key := NormalizeDirKey(dir + string(filepath.Separator))
		assert.Eq(t, NormalizeDir(dir), norm)
		assert.Eq(t, DirKey(dir), key)
	})
}
