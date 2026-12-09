package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestAgentListBuiltin: `suga agent ls --json` through the real command tree
// releases the built-in definitions into $SUGA_HOME/agents and lists them as
// user definitions.
func TestAgentListBuiltin(t *testing.T) {
	setupAddDirsRun(t) // a temporary SUGA_HOME and workspace
	out, err := runCLI(t, context.Background(), "agent", "ls", "--json")
	assert.Require(t, assert.NoErr(t, err))
	var l agentListing
	assert.Require(t, assert.NoErr(t, json.Unmarshal([]byte(out), &l)))
	names := make([]string, 0, len(l.Agents))
	for _, row := range l.Agents {
		names = append(names, row.Name)
		assert.Eq(t, "user", row.Source.Kind, row.Name)
		assert.Eq(t, "", row.Error, row.Name)
		assert.True(t, len([]rune(row.Description)) <= 120, row.Name)
	}
	assert.Eq(t, []string{"architect", "coder", "reviewer", "supervisor"}, names)
	assert.Eq(t, 0, len(l.Errors))
	_, err = os.Stat(filepath.Join(os.Getenv("SUGA_HOME"), "agents", ".suga-builtin.json"))
	assert.NoErr(t, err)
}

// TestInspectManifestWritesNoAgents: the read-only diagnose command never
// releases the built-in definitions (the SUGA_HOME stays as it was).
func TestInspectManifestWritesNoAgents(t *testing.T) {
	root := manifestIsolatedWorkspace(t, nil)
	_ = manifestJSON(t)
	_, err := os.Stat(filepath.Join(root, "home", "agents"))
	assert.True(t, os.IsNotExist(err))
}
