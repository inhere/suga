package host

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

const mod = "github.com/inhere/suga/"

// forbidden are the packages internal/host must not import directly: the
// terminal and transport front ends and what only they use.
var forbidden = []string{
	"internal/chat",
	"internal/acpserver",
	"internal/cli",
	"internal/web",
	"internal/wiring",
	"pkg/chatui/lineedit",
	"pkg/chatui/lineedit/pump",
	"pkg/chatui/termtext",
	"internal/clipboardimage",
}

// TestNoFrontendImports keeps front-end packages out of host's own imports
// (non-test and test files), so a host can be built without a terminal.
func TestNoFrontendImports(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}{{"\n"}}{{join .TestImports "\n"}}{{"\n"}}{{join .XTestImports "\n"}}`, mod+"internal/host").CombinedOutput()
	assert.NoErr(t, err, string(out))
	for _, imp := range strings.Fields(string(out)) {
		for _, bad := range forbidden {
			assert.False(t, imp == mod+bad, "internal/host must not import "+imp)
		}
	}
}

// TestNoChatTransitiveDependency keeps internal/chat out of host's whole
// dependency closure.
func TestNoChatTransitiveDependency(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", mod+"internal/host").CombinedOutput()
	assert.NoErr(t, err, string(out))
	deps := strings.Fields(string(out))
	assert.True(t, len(deps) > 10) // the list itself worked
	for _, dep := range deps {
		assert.False(t, dep == mod+"internal/chat" || strings.HasPrefix(dep, mod+"internal/chat/"), "internal/host must not depend on "+dep)
	}
}
