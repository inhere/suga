package wiring

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// ledgerFiles stands in for the native file tools: file_write and file_edit
// write the "content" argument, file_read reads the file and file_remove deletes
// it, each path resolved against root like the real tools do.
type ledgerFiles struct{ root string }

func (f *ledgerFiles) ListTools(context.Context) ([]agentcore.ToolSchema, error) {
	return nil, nil
}

func (f *ledgerFiles) Get(name string) (agentcore.Tool, error) {
	return nil, fmt.Errorf("no tool %q", name)
}

func (f *ledgerFiles) resolve(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(f.root, path)
}

func (f *ledgerFiles) ExecuteTool(_ context.Context, call agentcore.ToolCall) (*agentcore.ToolResult, error) {
	path, _ := call.Arguments["path"].(string)
	abs := f.resolve(path)
	var err error
	switch call.Name {
	case "file_read":
		_, err = os.ReadFile(abs)
	case "file_write", "file_edit":
		content, _ := call.Arguments["content"].(string)
		err = os.WriteFile(abs, []byte(content), 0o644)
	case "file_remove":
		err = os.Remove(abs)
	}
	if err != nil {
		return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, IsError: true, Content: err.Error()}, nil
	}
	return &agentcore.ToolResult{CallID: call.CallID, Name: call.Name, Content: "ok"}, nil
}

// ledgerSession is a ctx that carries session as the calling session.
func ledgerSession(session string) context.Context {
	return api.WithSessionID(context.Background(), session)
}

// ledgerCall builds the call of one file tool.
func ledgerCall(name, path, content string) agentcore.ToolCall {
	args := map[string]any{"path": path}
	if content != "" {
		args["content"] = content
	}
	return agentcore.ToolCall{CallID: "call-1", Name: name, Arguments: args}
}

// ledgerRun runs one call through layer and reports its model-facing text and
// whether the call was refused.
func ledgerRun(t *testing.T, layer *ledgerRegistry, session, name, path, content string) (string, bool) {
	t.Helper()
	res, err := layer.ExecuteTool(ledgerSession(session), ledgerCall(name, path, content))
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NotNil(t, res))
	return res.Content, res.IsError
}

// ledgerLayer builds a ledger layer over the fake file tools in a temp dir. main
// is the layer's partition: "" for the main session, else the parent id of a
// worker (which activates the partition).
func ledgerLayer(t *testing.T, main string) (*ledgerRegistry, *writeLedger, string) {
	t.Helper()
	dir := t.TempDir()
	l := newWriteLedger()
	return l.wrap(&ledgerFiles{root: dir}, main, func(context.Context) string { return dir }), l, dir
}

// ledgerRecordOf returns the last record of path in the partition of main.
func ledgerRecordOf(t *testing.T, l *writeLedger, main, path string) *ledgerRecord {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	part := l.sessions[main]
	assert.Require(t, assert.NotNil(t, part))
	return part.paths[ledgerKey(filepath.Clean(path))]
}

// ledgerContent reads a file the fake tools wrote.
func ledgerContent(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	assert.Require(t, assert.NoErr(t, err))
	return string(data)
}

// TestWriteLedger covers the process write ledger (D7): the activation rule, the
// read-before-write check, the partition of the main session and of its workers,
// the recreated and undone paths.
func TestWriteLedger(t *testing.T) {
	t.Run("an inactive partition passes through", func(t *testing.T) {
		layer, _, dir := ledgerLayer(t, "")
		path := filepath.Join(dir, "a.txt")
		text, refused := ledgerRun(t, layer, "s1", "file_write", path, "one")
		assert.False(t, refused, text)
		// Another session writes without reading: no partition, no refusal.
		text, refused = ledgerRun(t, layer, "s2", "file_write", path, "two")
		assert.False(t, refused, text)
		assert.Eq(t, "two", ledgerContent(t, path))
	})

	t.Run("a write without a read is refused", func(t *testing.T) {
		layer, l, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "a.txt")
		text, refused := ledgerRun(t, layer, "w1", "file_write", path, "first")
		assert.False(t, refused, text)
		assert.Len(t, ledgerRecordOf(t, l, "main", path).state, 64)
		// file_remove is a write too, so w2 may not delete what it has not read.
		text, refused = ledgerRun(t, layer, "w2", "file_remove", path, "")
		assert.True(t, refused, text)
		assert.Contains(t, text, "worker w1")
		assert.Contains(t, text, "read it before you write")
		assert.FileExists(t, path)
		text, refused = ledgerRun(t, layer, "w2", "file_read", path, "")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "second")
		assert.False(t, refused, text)
		assert.Eq(t, "second", ledgerContent(t, path))
	})

	t.Run("a read before the other write does not count", func(t *testing.T) {
		layer, _, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "a.txt")
		text, refused := ledgerRun(t, layer, "w1", "file_write", path, "v1")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, layer, "w2", "file_read", path, "")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, layer, "w1", "file_write", path, "v2")
		assert.False(t, refused, text)
		// w2 read v1 only: it has to read the v2 of w1 before writing.
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "w2")
		assert.True(t, refused, text)
		assert.Contains(t, text, "worker w1")
	})

	t.Run("the main session is constrained as well", func(t *testing.T) {
		dir := t.TempDir()
		l := newWriteLedger()
		root := func(context.Context) string { return dir }
		worker := l.wrap(&ledgerFiles{root: dir}, "main", root)
		mainLayer := l.wrap(&ledgerFiles{root: dir}, "", root)
		path := filepath.Join(dir, "a.txt")
		text, refused := ledgerRun(t, worker, "w1", "file_write", path, "worker")
		assert.False(t, refused, text)
		// Both layers use one partition: the main session must read first.
		text, refused = ledgerRun(t, mainLayer, "main", "file_write", path, "main")
		assert.True(t, refused, text)
		assert.Contains(t, text, "worker w1")
		text, refused = ledgerRun(t, mainLayer, "main", "file_read", path, "")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, mainLayer, "main", "file_write", path, "main")
		assert.False(t, refused, text)
		// And the worker must read what the main session wrote.
		text, refused = ledgerRun(t, worker, "w1", "file_write", path, "again")
		assert.True(t, refused, text)
		assert.Contains(t, text, "the main session")
	})

	t.Run("two sessions of one layer use their own partition", func(t *testing.T) {
		dir := t.TempDir()
		l := newWriteLedger()
		l.Activate("a")
		l.Activate("b")
		layer := l.wrap(&ledgerFiles{root: dir}, "", func(context.Context) string { return dir })
		text, refused := ledgerRun(t, layer, "b", "file_write", "shared.txt", "b")
		assert.False(t, refused, text)
		// b's write is in b's partition only, so a writes without reading.
		text, refused = ledgerRun(t, layer, "a", "file_write", "shared.txt", "a")
		assert.False(t, refused, text)
		assert.Eq(t, "a", ledgerContent(t, filepath.Join(dir, "shared.txt")))
		l.mu.Lock()
		partitions := len(l.sessions)
		_, inA := l.sessions["a"].paths[ledgerKey(filepath.Join(dir, "shared.txt"))]
		_, inB := l.sessions["b"].paths[ledgerKey(filepath.Join(dir, "shared.txt"))]
		l.mu.Unlock()
		assert.Eq(t, 2, partitions)
		assert.True(t, inA)
		assert.True(t, inB)
		// Each session keeps its own last write for the shared path.
		text, refused = ledgerRun(t, layer, "a", "file_write", "shared.txt", "again")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, layer, "b", "file_write", "shared.txt", "again")
		assert.False(t, refused, text)
	})

	t.Run("a file another process deleted can be recreated", func(t *testing.T) {
		layer, _, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "gone.txt")
		text, refused := ledgerRun(t, layer, "w1", "file_write", path, "one")
		assert.False(t, refused, text)
		// D7 exception: the record still says w1 wrote it, the file is gone.
		assert.Require(t, assert.NoErr(t, os.Remove(path)))
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "two")
		assert.False(t, refused, text)
		assert.Eq(t, "two", ledgerContent(t, path))
	})

	t.Run("a path an undo deleted can be created again", func(t *testing.T) {
		layer, l, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "created.txt")
		text, refused := ledgerRun(t, layer, "w1", "file_write", path, "one")
		assert.False(t, refused, text)
		// Undoing the creation deletes the file; the observer names the child
		// session, which is bound to its parent by that first write.
		assert.Require(t, assert.NoErr(t, os.Remove(path)))
		l.MarkUndone("w1", []string{path})
		rec := ledgerRecordOf(t, l, "main", path)
		assert.Eq(t, ledgerUndoWriter, rec.writer)
		assert.Eq(t, ledgerDeleted, rec.state)
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "two")
		assert.False(t, refused, text)
		assert.Eq(t, "two", ledgerContent(t, path))
	})

	t.Run("a path an undo restored needs a read", func(t *testing.T) {
		layer, l, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "restored.txt")
		text, refused := ledgerRun(t, layer, "w1", "file_write", path, "new")
		assert.False(t, refused, text)
		// The undo puts the previous content back and reports the path.
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, []byte("old"), 0o644)))
		l.MarkUndone("w1", []string{path})
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "w2")
		assert.True(t, refused, text)
		assert.Contains(t, text, "an undo")
		text, refused = ledgerRun(t, layer, "w2", "file_read", path, "")
		assert.False(t, refused, text)
		text, refused = ledgerRun(t, layer, "w2", "file_write", path, "w2")
		assert.False(t, refused, text)
		assert.Eq(t, "w2", ledgerContent(t, path))
	})
}

// TestWriteLedgerConcurrent is the atomicity check of D7: 50 rounds of two
// sessions writing one path at the same time, each round refused for exactly one
// of them because the check and the write of a round cannot interleave.
func TestWriteLedgerConcurrent(t *testing.T) {
	for round := 0; round < 50; round++ {
		layer, _, dir := ledgerLayer(t, "main")
		path := filepath.Join(dir, "race.txt")
		var wg sync.WaitGroup
		start := make(chan struct{})
		refusals := make(chan bool, 2)
		for _, session := range []string{"w1", "w2"} {
			wg.Add(1)
			go func(session string) {
				defer wg.Done()
				<-start
				res, err := layer.ExecuteTool(ledgerSession(session), ledgerCall("file_write", path, session))
				if err != nil {
					t.Errorf("round %d session %s: %v", round, session, err)
					refusals <- false
					return
				}
				refusals <- res.IsError
			}(session)
		}
		close(start)
		wg.Wait()
		close(refusals)
		refused := 0
		for r := range refusals {
			if r {
				refused++
			}
		}
		assert.Eq(t, 1, refused, "round", round)
	}
}
