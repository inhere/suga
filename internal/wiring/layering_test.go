package wiring

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

const chatPkg = "github.com/inhere/suga/internal/chat"

// goListDeps returns the import path list of `go list -f format args...`.
func goListDeps(t *testing.T, format string, args ...string) []string {
	t.Helper()
	cmdArgs := append([]string{"list", "-deps", "-f", format}, args...)
	out, err := exec.Command("go", cmdArgs...).CombinedOutput()
	assert.NoErr(t, err, string(out))
	return strings.Fields(string(out))
}

// TestNoChatDependency keeps the terminal chat front end out of the session
// plumbing: wiring, the ACP server and the public SDK must not reach
// internal/chat, even indirectly, so a host can be built without the terminal UI.
func TestNoChatDependency(t *testing.T) {
	for _, pkg := range []string{
		"github.com/inhere/suga/internal/wiring",
		"github.com/inhere/suga/internal/acpserver",
		"github.com/inhere/suga/pkg/sugasdk",
	} {
		deps := goListDeps(t, "{{.ImportPath}}", pkg)
		assert.True(t, len(deps) > 10) // the list itself worked
		for _, dep := range deps {
			assert.False(t, dep == chatPkg || strings.HasPrefix(dep, chatPkg+"/"), pkg+" must not depend on "+dep)
		}
	}
}

// TestChatAndACPServerIndependent keeps the two front ends from importing each
// other (the check is on direct imports of non-test files).
func TestChatAndACPServerIndependent(t *testing.T) {
	cases := []struct{ pkg, other string }{
		{"github.com/inhere/suga/internal/chat", "github.com/inhere/suga/internal/acpserver"},
		{"github.com/inhere/suga/internal/acpserver", "github.com/inhere/suga/internal/chat"},
	}
	for _, c := range cases {
		out, err := exec.Command("go", "list", "-f", "{{join .Imports \"\\n\"}}", c.pkg).CombinedOutput()
		assert.NoErr(t, err, string(out))
		for _, imp := range strings.Fields(string(out)) {
			assert.False(t, imp == c.other || strings.HasPrefix(imp, c.other+"/"), c.pkg+" must not import "+imp)
		}
	}
}
