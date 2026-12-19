package decide

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestLayering keeps the domain package below the application layers: it may
// not depend (even indirectly) on wiring, the CLI or the public SDK, which
// assemble it. Same idea as pkg/agentcore/layering_test.go.
func TestLayering(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", ".").CombinedOutput()
	assert.NoErr(t, err, string(out))
	forbidden := []string{
		"github.com/inhere/suga/internal/wiring",
		"github.com/inhere/suga/internal/cli",
		"github.com/inhere/suga/pkg/sugasdk",
	}
	deps := strings.Fields(string(out))
	assert.True(t, len(deps) > 10) // the list itself worked
	for _, dep := range deps {
		for _, f := range forbidden {
			assert.False(t, dep == f || strings.HasPrefix(dep, f+"/"), "internal/judge/decide must not depend on "+dep)
		}
	}
}
