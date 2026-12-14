package wiring

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	gkconfig "github.com/gookit/config/v2"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// callerDirsConfig resets the configuration and points the configured
// `workspace` at cfgWorkspace; the rest mirrors the chat session tests.
func callerDirsConfig(t *testing.T, cfgWorkspace string) {
	t.Helper()
	addDirsSessionConfig(t, cfgWorkspace)
	t.Setenv("SUGA_HOME", t.TempDir())
}

// ruleProject makes dir a project root holding an AGENTS.md, and returns the
// file path.
func ruleProject(t *testing.T, dir string) string {
	t.Helper()
	assert.NoErr(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o755))
	file := filepath.Join(dir, personal.DefaultRuleFile)
	assert.NoErr(t, os.WriteFile(file, []byte("rule of "+filepath.Base(dir)+"\n"), 0o644))
	return file
}

// residentRuleFiles lists the project rule files the runtime reads, i.e. the
// ones found from RuleCWD.
func residentRuleFiles(t *testing.T, rt *Runtime) []string {
	t.Helper()
	assert.Require(t, assert.True(t, rt.Resident != nil))
	var paths []string
	for _, f := range rt.Resident(context.Background()).Context.Rules.Files {
		paths = append(paths, f.Path)
	}
	return paths
}

// writeRelative has the file_write tool create name by a relative path, which
// the tool resolves against the runtime's workspace.
func writeRelative(t *testing.T, rt *Runtime, name string) {
	t.Helper()
	_, err := rt.tools.ExecuteTool(context.Background(), api.ToolCall{CallID: "w", Name: "file_write",
		Arguments: map[string]any{"path": name, "content": "x\n"}})
	assert.Require(t, assert.NoErr(t, err))
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestOpenCLICallerDirs covers the session directory of OpenCLI: a Workspace /
// RuleCWD the caller gives is kept, and without them the process-level values
// (the configured workspace, the process directory) apply as before.
func TestOpenCLICallerDirs(t *testing.T) {
	t.Run("caller workspace and rule cwd are kept", func(t *testing.T) {
		cfgWS, ws, ruleDir := t.TempDir(), t.TempDir(), t.TempDir()
		callerDirsConfig(t, cfgWS)
		ruleFile := ruleProject(t, ruleDir)
		t.Chdir(t.TempDir())

		rt := openAddDirsRuntime(t, Options{Workspace: ws, RuleCWD: ruleDir, AllowWrite: true})
		writeRelative(t, rt, "w.txt")
		assert.True(t, fileExists(filepath.Join(ws, "w.txt")))
		assert.False(t, fileExists(filepath.Join(cfgWS, "w.txt")))
		assert.Contains(t, residentRuleFiles(t, rt), ruleFile)
	})

	t.Run("without them the configured workspace and the process directory apply", func(t *testing.T) {
		cfgWS, proc := t.TempDir(), t.TempDir()
		callerDirsConfig(t, cfgWS)
		ruleFile := ruleProject(t, proc)
		t.Chdir(proc)

		rt := openAddDirsRuntime(t, Options{AllowWrite: true})
		writeRelative(t, rt, "w.txt")
		assert.True(t, fileExists(filepath.Join(cfgWS, "w.txt")))
		assert.False(t, fileExists(filepath.Join(proc, "w.txt")))
		files := residentRuleFiles(t, rt)
		// The process directory may be reached through a symlinked spelling.
		assert.Eq(t, 1, countRuleFile(t, files, ruleFile))
	})
}

// countRuleFile counts the paths naming the same file as want.
func countRuleFile(t *testing.T, paths []string, want string) int {
	t.Helper()
	wantInfo, err := os.Stat(want)
	assert.Require(t, assert.NoErr(t, err))
	n := 0
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && os.SameFile(info, wantInfo) {
			n++
		}
	}
	return n
}

// TestOpenCLIApprovalRulesFollowWorkspace: the project approval rules are read
// from the workspace the caller gave, not from the configured one.
func TestOpenCLIApprovalRulesFollowWorkspace(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	rulesFile := filepath.Join(a, ".suga", "approval-rules.yaml")
	assert.NoErr(t, os.MkdirAll(filepath.Dir(rulesFile), 0o755))
	assert.NoErr(t, os.WriteFile(rulesFile, []byte("rules:\n  - tool: file_write\n    path: docs/**\n    action: deny\n"), 0o644))

	open := func(t *testing.T, ws string) *Runtime {
		t.Helper()
		callerDirsConfig(t, t.TempDir())
		t.Chdir(t.TempDir())
		return openAddDirsRuntime(t, Options{Workspace: ws})
	}
	t.Run("the given workspace's rule applies", func(t *testing.T) {
		rt := open(t, a)
		assert.Eq(t, 1, len(rt.approval.RuleSource.Project.Rules))
		assert.Eq(t, 1, len(rt.approval.Rules))
	})
	t.Run("another workspace does not see it", func(t *testing.T) {
		rt := open(t, b)
		assert.Eq(t, 0, len(rt.approval.RuleSource.Project.Rules))
		assert.Eq(t, 0, len(rt.approval.Rules))
	})
}

// TestOpenCLIChatOutsideBoundaryFollowsWorkspace: in chat the outside-directory
// question is judged against the caller's workspace.
func TestOpenCLIChatOutsideBoundaryFollowsWorkspace(t *testing.T) {
	ws, proc := t.TempDir(), t.TempDir()
	assert.NoErr(t, os.WriteFile(filepath.Join(ws, "in.txt"), []byte("inside\n"), 0o644))
	assert.NoErr(t, os.WriteFile(filepath.Join(proc, "out.txt"), []byte("outside\n"), 0o644))
	// The configured workspace is the process directory, so a boundary taken
	// from the configuration would see out.txt as inside.
	callerDirsConfig(t, proc)
	assert.NoErr(t, gkconfig.Set("chat.ask_outside_dirs", true))
	t.Chdir(proc)

	rt, sessionID := openAddDirsChatSession(t, Options{Workspace: ws, ChatMode: true})
	asker := &scriptedAsker{answers: []string{"n"}}
	rt.Asker.Bind(asker)
	ctx := api.WithSessionID(context.Background(), sessionID)
	read := func(path string) error {
		_, err := rt.tools.ExecuteTool(ctx, api.ToolCall{CallID: "r", Name: "file_read", Arguments: map[string]any{"path": path}})
		return err
	}

	assert.NoErr(t, read(filepath.Join(ws, "in.txt")))
	assert.Len(t, asker.questions, 0)
	assert.Err(t, read(filepath.Join(proc, "out.txt")))
	assert.Len(t, asker.questions, 1)
}
