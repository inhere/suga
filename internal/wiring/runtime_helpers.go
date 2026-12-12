// Small helpers used while assembling a runtime.

package wiring

import (
	"strings"

	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// bindFileReadImage hands file_read the picture reader of view_image (design
// 2026-10-23-file-read-images): one instance, so a :model switch and a session
// switch reach the tool that actually reads pictures.
func bindFileReadImage(reg *tools.Registry, img *native.ViewImageTool) {
	if t, err := reg.Get("file_read"); err == nil {
		if fr, ok := t.(*native.FileReadTool); ok {
			fr.SetImagePipeline(img)
		}
	}
}

// forgetRestoredFiles makes the write guard of the session's file tools forget
// files :undo restored: the restore is suga's own write, not an outside change.
func forgetRestoredFiles(reg *tools.Registry) func(paths []string) {
	return func(paths []string) {
		if reg == nil {
			return
		}
		// The three file tools share one guard; one of them may be disabled.
		for _, name := range []string{"file_write", "file_edit", "file_read"} {
			if t, err := reg.Get(name); err == nil {
				if g := native.GuardOf(t); g != nil {
					g.Forget(paths...)
					return
				}
			}
		}
	}
}

// mergeTaintTools returns configured followed by the host's extra names, without
// duplicates and blanks, in a new slice.
func mergeTaintTools(configured, extra []string) []string {
	if len(extra) == 0 {
		return configured
	}
	seen := make(map[string]bool, len(configured)+len(extra))
	merged := make([]string, 0, len(configured)+len(extra))
	for _, name := range append(append([]string(nil), configured...), extra...) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		merged = append(merged, name)
	}
	return merged
}
