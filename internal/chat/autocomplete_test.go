package chat

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/chatui/lineedit"
)

func TestChatCompletion(t *testing.T) {
	t.Run("unique and multiple commands", func(t *testing.T) {
		source := &chatInputSource{output: &bytes.Buffer{}}
		line, pos, ok := completeCandidates(source, ":se", []string{":session"})
		assert.True(t, ok)
		assert.Eq(t, ":session", line)
		assert.Eq(t, len(line), pos)
		line, pos, ok = completeCandidates(source, ":", []string{":session", ":compact"})
		assert.True(t, ok)
		assert.Eq(t, ":", line)
		assert.Eq(t, 1, pos)
		line, pos, ok = completeCandidates(source, ":model f", []string{":model fake/m1", ":model fake/m2"})
		assert.True(t, ok)
		assert.Eq(t, ":model fake/m", line)
		assert.Eq(t, len(line), pos)
	})

	t.Run("multiple candidates complete their common prefix first", func(t *testing.T) {
		var out bytes.Buffer
		source := &chatInputSource{output: &out}
		refs := [][]string{{"command-code/alpha", "command-code/beta"}}
		line, pos, ok := completeTyped(source, nil, refs, "/model comma")
		assert.True(t, ok)
		assert.Eq(t, "/model command-code/", line)
		assert.Eq(t, len(line), pos)
		assert.Eq(t, 0, out.Len())
		line, pos, ok = completeTyped(source, nil, refs, "/model command-code/")
		assert.True(t, ok)
		assert.Eq(t, "/model command-code/", line)
		assert.Eq(t, len(line), pos)
		assert.Contains(t, out.String(), "/model command-code/alpha")
		assert.Contains(t, out.String(), "/model command-code/beta")
	})

	t.Run("directory with spaces", func(t *testing.T) {
		dir := t.TempDir()
		child := filepath.Join(dir, "folder with space")
		assert.NoErr(t, os.Mkdir(child, 0o700))
		source := &chatInputSource{output: &bytes.Buffer{}}
		line, pos, ok := completePath(source, dir, ":add-dir "+dir+string(os.PathSeparator)+"fol", ":add-dir", dir+string(os.PathSeparator)+"fol")
		assert.True(t, ok)
		assert.Eq(t, ":add-dir "+child+string(os.PathSeparator), line)
		assert.Eq(t, len(line), pos)
	})

	t.Run("relative directory is resolved from workspace", func(t *testing.T) {
		workspace := t.TempDir()
		child := filepath.Join(workspace, "tm-dir")
		assert.NoErr(t, os.Mkdir(child, 0o700))
		source := &chatInputSource{output: &bytes.Buffer{}}
		line, _, ok := completePath(source, workspace, ":add-dir tm", ":add-dir", "tm")
		assert.True(t, ok)
		assert.Eq(t, ":add-dir "+child+string(os.PathSeparator), line)
	})
}

func TestChatCompletionIsInstalledOnTerminalSource(t *testing.T) {
	source := &chatInputSource{output: &bytes.Buffer{}}
	source.terminal = lineedit.NewTerminal(&bytes.Buffer{}, "❯ ")
	installCompletion(source, nil, []string{"fake/m1", "fake/m2"})
	line, pos, ok := source.terminal.AutoCompleteCallback(":se", len(":se"), '\t')
	assert.True(t, ok)
	assert.Eq(t, ":session", line)
	assert.Eq(t, len(line), pos)
	line, pos, ok = source.terminal.AutoCompleteCallback(":model f", len(":model f"), '\t')
	assert.True(t, ok)
	assert.Eq(t, ":model fake/m", line)
	assert.Eq(t, len(line), pos)
	line, pos, ok = source.terminal.AutoCompleteCallback(":check", len(":check"), '\t')
	assert.True(t, ok)
	assert.Eq(t, ":checkpoints", line)
	assert.Eq(t, len(line), pos)
}

func TestSlashCommandPrefix(t *testing.T) {
	t.Run("canonical form", func(t *testing.T) {
		assert.Eq(t, ":quit", canonCommandLine("/quit"))
		assert.Eq(t, ":quit", canonCommandLine(":quit"))
		assert.Eq(t, ":session --pin", canonCommandLine("/session --pin"))
		assert.Eq(t, ":help model", canonCommandLine("/help model"))
	})
	t.Run("not a command stays a message", func(t *testing.T) {
		for _, line := range []string{"/d/work/a.go 这个文件", "/unknown", "/tmp", "/ 说明", "/", "//quit", "quit"} {
			assert.Eq(t, line, canonCommandLine(line), line)
			assert.False(t, isTableCommand(line), line)
		}
	})
	t.Run("table command either prefix", func(t *testing.T) {
		for _, line := range []string{"/quit", ":quit", "/session --pin", ":session --pin", "/help model"} {
			assert.True(t, isTableCommand(line), line)
		}
	})
	t.Run("tab queue only for messages", func(t *testing.T) {
		assert.False(t, queuesFollowUp("/se"))
		assert.False(t, queuesFollowUp("/session --p"))
		assert.False(t, queuesFollowUp("/"))
		assert.True(t, queuesFollowUp("/tmp/x 文件"))
		assert.True(t, queuesFollowUp("/d/work/a.go"))
	})
	t.Run("completion after slash", func(t *testing.T) {
		var out bytes.Buffer
		source := &chatInputSource{output: &out}
		line, pos, ok := completeTyped(source, nil, nil, "/sess")
		assert.True(t, ok)
		assert.Eq(t, "/session", line)
		assert.Eq(t, len(line), pos)
		line, _, ok = completeTyped(source, nil, nil, ":sess")
		assert.True(t, ok)
		assert.Eq(t, ":session", line)
		line, _, ok = completeTyped(source, nil, nil, "/")
		assert.True(t, ok)
		assert.Eq(t, "/", line)
		assert.Contains(t, out.String(), "/session")
		assert.NotContains(t, out.String(), ":session")
		_, _, ok = completeTyped(source, nil, nil, "/tmp/x")
		assert.False(t, ok)
	})
	t.Run("help names after slash help", func(t *testing.T) {
		var out bytes.Buffer
		source := &chatInputSource{output: &out}
		// "/help sess" completes to a bare name, never ":session" on a "/" line.
		line, _, ok := completeTyped(source, nil, nil, "/help sess")
		assert.True(t, ok)
		assert.Eq(t, "/help session", line)
		// The ":" spelling keeps offering ":" names.
		line, _, ok = completeTyped(source, nil, nil, ":help :sess")
		assert.True(t, ok)
		assert.Eq(t, ":help :session", line)
	})
}
