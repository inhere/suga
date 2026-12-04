package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// trashHome is an isolated SUGA_HOME whose trash holds three entries: an
// expired 2000-byte one, and two fresh ones (500 and 300 bytes, the 500-byte one
// 3 days old).
type trashHome struct {
	trash                                  string
	expired, fresh1, fresh2                string
	expiredBytes, fresh1Bytes, fresh2Bytes int64
}

func newTrashHome(t *testing.T) trashHome {
	t.Helper()
	home := shortCLIHome(t)
	t.Setenv("SUGA_HOME", home)
	t.Setenv("SUGA_HOOKS", "off")
	h := trashHome{trash: filepath.Join(home, "trash")}
	mk := func(age time.Duration, size int, origin string) string {
		at := time.Now().UTC().Add(-age)
		dir := filepath.Join(h.trash, at.Format("20060102-150405")+"-aa"+origin)
		assert.NoErr(t, os.MkdirAll(dir, 0o700))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "payload.bin"), []byte(strings.Repeat("x", size)), 0o600))
		raw, _ := json.Marshal(map[string]any{"path": "/w/" + origin, "bytes": size})
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, "origin.json"), raw, 0o600))
		return dir
	}
	h.expired = mk(9*24*time.Hour, 2000, "old")
	h.fresh1 = mk(3*24*time.Hour, 500, "mid")
	h.fresh2 = mk(time.Hour, 300, "new")
	return h
}

func TestDataUsageTrash(t *testing.T) {
	h := newTrashHome(t)
	ctx := context.Background()
	dbPath, err := appconfig.ResolveCoreStorePath()
	assert.Require(t, assert.NoErr(t, err))
	repo, err := store.Open(dbPath)
	assert.Require(t, assert.NoErr(t, err))
	assert.NoErr(t, repo.Close())

	t.Run("json has a trash object", func(t *testing.T) {
		out, err := runCLI(t, ctx, "data", "usage", "--json")
		assert.Require(t, assert.NoErr(t, err))
		var rep store.UsageReport
		assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(out), &rep)))
		assert.Eq(t, h.trash, rep.Trash.Dir)
		assert.Eq(t, 3, rep.Trash.Entries)
		assert.Eq(t, 1, rep.Trash.ExpiredEntries)
		assert.True(t, rep.Trash.ExpiredBytes > 2000) // payload + origin.json
		assert.True(t, rep.Trash.Bytes > rep.Trash.ExpiredBytes)
		assert.Require(t, assert.Len(t, rep.Trash.Largest, 3))
		assert.Eq(t, "/w/old", rep.Trash.Largest[0].Origin)
		assert.StrContains(t, rep.Trash.Suggestion, "suga data gc --apply")
		assert.True(t, rep.TotalBytes >= rep.Trash.Bytes+rep.File.Bytes)
	})
	t.Run("text report has a trash section, largest entries and the hint", func(t *testing.T) {
		out, err := runCLI(t, ctx, "data", "usage")
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, out, "回收区")
		assert.StrContains(t, out, "3 个条目（过期 1 个")
		assert.StrContains(t, out, "回收区里最大的条目")
		assert.StrContains(t, out, "/w/old")
		assert.StrContains(t, out, "suga data gc --apply")
		assert.StrContains(t, out, "+ 回收区")
	})
	t.Run("an empty or missing trash is an empty section", func(t *testing.T) {
		assert.NoErr(t, os.RemoveAll(h.trash))
		out, err := runCLI(t, ctx, "data", "usage", "--json")
		assert.Require(t, assert.NoErr(t, err))
		var rep store.UsageReport
		assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(out), &rep)))
		assert.Eq(t, 0, rep.Trash.Entries)
		assert.Eq(t, "", rep.Trash.Suggestion)
	})
}

func TestDataGCTrash(t *testing.T) {
	ctx := context.Background()
	left := func(h trashHome) (n int) {
		entries, _ := native.ListTrash(h.trash, time.Now(), false)
		return len(entries)
	}
	t.Run("default gc previews the expired entries and deletes nothing", func(t *testing.T) {
		h := newTrashHome(t)
		out, err := runCLI(t, ctx, "data", "gc")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "/w/old")
		assert.StrContains(t, out, "回收区：将删除 1 个条目")
		assert.StrContains(t, out, "--apply")
		assert.Eq(t, 3, left(h))
	})
	t.Run("default gc --apply removes only the expired entries", func(t *testing.T) {
		h := newTrashHome(t)
		out, err := runCLI(t, ctx, "data", "gc", "--apply")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "回收区：已删除 1 个条目")
		assert.Eq(t, 2, left(h))
		_, serr := os.Stat(h.expired)
		assert.True(t, os.IsNotExist(serr))
	})
	t.Run("--trash takes every entry, preview first", func(t *testing.T) {
		h := newTrashHome(t)
		out, err := runCLI(t, ctx, "data", "gc", "--trash")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "将删除 3 个条目")
		assert.StrContains(t, out, "全部条目")
		assert.Eq(t, 3, left(h))
		out, err = runCLI(t, ctx, "data", "gc", "--trash", "--apply")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "已删除 3 个条目")
		assert.Eq(t, 0, left(h))
	})
	t.Run("--trash --older-than takes the entries older than that", func(t *testing.T) {
		h := newTrashHome(t)
		out, err := runCLI(t, ctx, "data", "gc", "--trash", "--older-than", "2d", "--apply")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "已删除 2 个条目") // the 9-day and the 3-day one
		assert.Eq(t, 1, left(h))
		_, serr := os.Stat(h.fresh2)
		assert.NoErr(t, serr)
	})
	t.Run("a held lock skips the removal", func(t *testing.T) {
		h := newTrashHome(t)
		assert.NoErr(t, os.WriteFile(filepath.Join(h.trash, ".purge.lock"), []byte("1"), 0o600))
		out, err := runCLI(t, ctx, "data", "gc", "--trash", "--apply")
		assert.NoErr(t, err)
		assert.StrContains(t, out, "已跳过")
		assert.Eq(t, 3, left(h))
	})
}
