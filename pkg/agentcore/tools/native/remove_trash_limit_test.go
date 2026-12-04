package native

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// bigDir writes dir/f0..f<n-1> of size bytes each into ws.
func bigDir(t *testing.T, ws, dir string, n, size int) {
	t.Helper()
	for i := 0; i < n; i++ {
		p := filepath.Join(ws, dir, "f"+string(rune('a'+i))+".bin")
		assert.NoErr(t, os.MkdirAll(filepath.Dir(p), 0o755))
		assert.NoErr(t, os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644))
	}
}

// approvedRemove runs file_remove through a real approval layer whose
// approver confirms (or not) the permanent delete the way a host does.
func approvedRemove(t *testing.T, tool *FileRemoveTool, confirm bool, args map[string]any) (*api.ToolResult, error) {
	t.Helper()
	reg := tools.NewRegistry()
	reg.Register(tool)
	approver := tools.ApproverFunc(func(ctx context.Context, call api.ToolCall, _ api.Tool) error {
		if o, ok := tool.TrashOverflowOf(call.Arguments); ok && confirm {
			assert.True(t, tools.ConfirmPermanentRemove(ctx, o.Abs))
		}
		return nil
	})
	return tools.NewApproval(reg, approver).ExecuteTool(context.Background(),
		api.ToolCall{CallID: "c", Name: "file_remove", Arguments: args})
}

func TestFileRemoveTrashMaxBytes(t *testing.T) {
	args := map[string]any{"path": "big", "recursive": true}
	t.Run("over the limit without a confirmation is refused and nothing moves", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		tool.SetTrashLimits(1024, 0)
		_, err := runRemove(t, tool, args) // no approval layer: no slot
		assert.Require(t, assert.Err(t, err))
		assert.ErrMsgContains(t, err, "1.2KB")
		assert.ErrMsgContains(t, err, "1KB")
		assert.ErrMsgContains(t, err, "smaller parts")
		_, serr := os.Stat(filepath.Join(ws, "big", "fa.bin"))
		assert.NoErr(t, serr)
		_, serr = os.Stat(tool.trashDir)
		assert.True(t, os.IsNotExist(serr))
	})
	t.Run("an approval layer whose approver did not confirm is refused too", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		tool.SetTrashLimits(1024, 0)
		_, err := approvedRemove(t, tool, false, args)
		assert.ErrMsgContains(t, err, "over the trash limit")
		_, serr := os.Stat(filepath.Join(ws, "big"))
		assert.NoErr(t, serr)
	})
	t.Run("a confirmation deletes for good and leaves the trash empty", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		tool.SetTrashLimits(1024, 0)
		res, err := approvedRemove(t, tool, true, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, res.Content, "removed big permanently")
		assert.StrContains(t, res.Content, "confirmed by the user")
		_, serr := os.Stat(filepath.Join(ws, "big"))
		assert.True(t, os.IsNotExist(serr))
		entries, _ := ListTrash(tool.trashDir, time.Now(), false)
		assert.Len(t, entries, 0)
	})
	t.Run("a confirmation is for the path it was given for", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		bigDir(t, ws, "other", 3, 400)
		tool.SetTrashLimits(1024, 0)
		reg := tools.NewRegistry()
		reg.Register(tool)
		approver := tools.ApproverFunc(func(ctx context.Context, _ api.ToolCall, _ api.Tool) error {
			tools.ConfirmPermanentRemove(ctx, filepath.Join(ws, "other"))
			return nil
		})
		_, err := tools.NewApproval(reg, approver).ExecuteTool(context.Background(),
			api.ToolCall{CallID: "c", Name: "file_remove", Arguments: args})
		assert.ErrMsgContains(t, err, "over the trash limit")
	})
	t.Run("under the limit goes to the trash as before", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 1, 100)
		tool.SetTrashLimits(1024, 0)
		out, err := runRemove(t, tool, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, out, "kept in the trash")
		_, serr := os.Stat(filepath.Join(ws, "big"))
		assert.True(t, os.IsNotExist(serr))
	})
	t.Run("0 means no limit", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		tool.SetTrashLimits(0, 0)
		out, err := runRemove(t, tool, args)
		assert.Require(t, assert.NoErr(t, err))
		assert.StrContains(t, out, "kept in the trash")
		_ = ws
	})
	t.Run("TrashOverflowOf reports size, files and limit", func(t *testing.T) {
		ws, tool := removeFixture(t)
		bigDir(t, ws, "big", 3, 400)
		tool.SetTrashLimits(1024, 0)
		o, ok := tool.TrashOverflowOf(args)
		assert.Require(t, assert.True(t, ok))
		assert.Eq(t, int64(1200), o.Bytes)
		assert.Eq(t, int64(3), o.Files)
		assert.Eq(t, int64(1024), o.Limit)
		assert.Eq(t, "big", o.Rel)
		_, ok = tool.TrashOverflowOf(map[string]any{"path": "a.txt"})
		assert.False(t, ok)
	})
}

func TestFileRemoveTrashMaxTotal(t *testing.T) {
	t.Run("the oldest entries are evicted, the new one stays", func(t *testing.T) {
		ws, tool := removeFixture(t)
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		tool.now = func() time.Time { return base }
		tool.SetTrashLimits(0, 1300) // an entry is 400 bytes of content plus its origin.json
		for i, name := range []string{"d1", "d2", "d3"} {
			bigDir(t, ws, name, 1, 400)
			tool.now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
			_, err := runRemove(t, tool, map[string]any{"path": name, "recursive": true})
			assert.Require(t, assert.NoErr(t, err))
		}
		entries, err := ListTrash(tool.trashDir, base.Add(time.Hour), true)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, entries, 2)) // three entries do not fit: the first is gone
		assert.Eq(t, filepath.Join(ws, "d2"), entries[0].Origin)
		assert.Eq(t, filepath.Join(ws, "d3"), entries[1].Origin)
	})
	t.Run("a single entry over the total is kept", func(t *testing.T) {
		ws, tool := removeFixture(t)
		tool.SetTrashLimits(0, 100)
		bigDir(t, ws, "d1", 1, 400)
		_, err := runRemove(t, tool, map[string]any{"path": "d1", "recursive": true})
		assert.Require(t, assert.NoErr(t, err))
		entries, _ := ListTrash(tool.trashDir, time.Now(), false)
		assert.Len(t, entries, 1)
	})
	t.Run("0 means no limit", func(t *testing.T) {
		ws, tool := removeFixture(t)
		tool.SetTrashLimits(0, 0)
		for _, name := range []string{"d1", "d2"} {
			bigDir(t, ws, name, 1, 400)
			_, err := runRemove(t, tool, map[string]any{"path": name, "recursive": true})
			assert.Require(t, assert.NoErr(t, err))
		}
		entries, _ := ListTrash(tool.trashDir, time.Now(), false)
		assert.Len(t, entries, 2)
	})
}

func TestPurgeExpiredTrash(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	mk := func(t *testing.T, dir string, at time.Time) string {
		p := filepath.Join(dir, at.Format(trashStampLayout)+"-abc123")
		assert.NoErr(t, os.MkdirAll(p, 0o700))
		assert.NoErr(t, os.WriteFile(filepath.Join(p, "f"), []byte("data"), 0o600))
		return p
	}
	t.Run("expired entries go, fresh ones and strangers stay", func(t *testing.T) {
		dir := t.TempDir()
		old := mk(t, dir, now.Add(-TrashRetention-time.Hour))
		fresh := mk(t, dir, now.Add(-time.Hour))
		assert.NoErr(t, os.MkdirAll(filepath.Join(dir, "notes"), 0o700))
		removed, ran := PurgeExpiredTrash(dir, now)
		assert.True(t, ran)
		assert.Eq(t, 1, removed)
		_, err := os.Stat(old)
		assert.True(t, os.IsNotExist(err))
		_, err = os.Stat(fresh)
		assert.NoErr(t, err)
		_, err = os.Stat(filepath.Join(dir, "notes"))
		assert.NoErr(t, err)
		_, err = os.Stat(filepath.Join(dir, trashLockName))
		assert.True(t, os.IsNotExist(err)) // the lock is released
	})
	t.Run("a held lock skips the purge", func(t *testing.T) {
		dir := t.TempDir()
		old := mk(t, dir, now.Add(-TrashRetention-time.Hour))
		assert.NoErr(t, os.WriteFile(filepath.Join(dir, trashLockName), []byte("1"), 0o600))
		removed, ran := PurgeExpiredTrash(dir, now)
		assert.False(t, ran)
		assert.Eq(t, 0, removed)
		_, err := os.Stat(old)
		assert.NoErr(t, err)
	})
	t.Run("a stale lock is taken over", func(t *testing.T) {
		dir := t.TempDir()
		old := mk(t, dir, now.Add(-TrashRetention-time.Hour))
		lock := filepath.Join(dir, trashLockName)
		assert.NoErr(t, os.WriteFile(lock, []byte("1"), 0o600))
		past := time.Now().Add(-time.Hour)
		assert.NoErr(t, os.Chtimes(lock, past, past))
		removed, ran := PurgeExpiredTrash(dir, now)
		assert.True(t, ran)
		assert.Eq(t, 1, removed)
		_, err := os.Stat(old)
		assert.True(t, os.IsNotExist(err))
	})
	t.Run("a missing trash directory is nothing to do", func(t *testing.T) {
		removed, _ := PurgeExpiredTrash(filepath.Join(t.TempDir(), "none"), now)
		assert.Eq(t, 0, removed)
	})
}

func TestHumanBytes(t *testing.T) {
	assert.Eq(t, "512B", HumanBytes(512))
	assert.Eq(t, "1KB", HumanBytes(1024))
	assert.Eq(t, "1.2KB", HumanBytes(1200))
	assert.Eq(t, "256MB", HumanBytes(256<<20))
	assert.Eq(t, "3GB", HumanBytes(3<<30))
}
