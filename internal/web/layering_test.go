package web

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

const mod = "github.com/inhere/suga/"

// forbidden lists what internal/web must not import directly, tests included:
// the other front ends, the runtime assembly and the terminal UI packages. A
// trailing "/..." forbids the whole subtree.
var forbidden = []string{
	"internal/cli",
	"internal/chat",
	"internal/wiring",
	"internal/acpserver",
	"pkg/chatui/...",
}

// forbiddenNonTest is extra: hooks are reached through host.OpenOptions and
// the injected runtime. Tests may use its types to build fake hook clients.
var forbiddenNonTest = []string{
	"internal/hooks",
}

// forbiddenTransitive must not appear anywhere in the dependency closure.
var forbiddenTransitive = []string{
	"internal/chat",
	"internal/wiring",
	"internal/cli",
}

func matches(imp, rule string) bool {
	if base, ok := strings.CutSuffix(rule, "/..."); ok {
		return imp == mod+base || strings.HasPrefix(imp, mod+base+"/")
	}
	return imp == mod+rule
}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := exec.Command("go", append([]string{"list"}, args...)...).CombinedOutput()
	assert.NoErr(t, err, string(out))
	return strings.Fields(string(out))
}

// TestLayeringDirectImports covers non-test, in-package test and external test
// imports against the common list.
func TestLayeringDirectImports(t *testing.T) {
	imps := goList(t, "-f", `{{join .Imports "\n"}}{{"\n"}}{{join .TestImports "\n"}}{{"\n"}}{{join .XTestImports "\n"}}`, mod+"internal/web")
	assert.True(t, len(imps) > 3) // the list itself worked
	for _, imp := range imps {
		for _, bad := range forbidden {
			assert.False(t, matches(imp, bad), "internal/web must not import "+imp)
		}
	}
}

// TestLayeringNonTestImports adds the hooks restriction for production code.
func TestLayeringNonTestImports(t *testing.T) {
	imps := goList(t, "-f", `{{join .Imports "\n"}}`, mod+"internal/web")
	assert.True(t, len(imps) > 3)
	for _, imp := range imps {
		for _, bad := range append(append([]string{}, forbidden...), forbiddenNonTest...) {
			assert.False(t, matches(imp, bad), "internal/web non-test code must not import "+imp)
		}
	}
}

// TestLayeringTransitive checks the closure of production code.
func TestLayeringTransitive(t *testing.T) {
	deps := goList(t, "-deps", "-f", "{{.ImportPath}}", mod+"internal/web")
	assert.True(t, len(deps) > 10)
	for _, dep := range deps {
		for _, bad := range forbiddenTransitive {
			assert.False(t, matches(dep, bad+"/..."), "internal/web must not depend on "+dep)
		}
	}
}

// TestLayeringRuleMatching guards the matcher itself, so a typo in it cannot
// silently turn the checks above into no-ops.
func TestLayeringRuleMatching(t *testing.T) {
	assert.True(t, matches(mod+"internal/chat", "internal/chat"))
	assert.False(t, matches(mod+"internal/chat/sub", "internal/chat"))
	assert.True(t, matches(mod+"pkg/chatui/lineedit/pump", "pkg/chatui/..."))
	assert.True(t, matches(mod+"internal/chat/sub", "internal/chat/..."))
	assert.False(t, matches(mod+"internal/chatty", "internal/chat/..."))
	assert.False(t, matches(mod+"internal/host", "internal/chat/..."))
}
