// Package termtext re-exports the terminal text cleaner of pkg/chatui/termtext
// for internal callers, so the two packages share one implementation (the same
// pattern as internal/output/markdown_alias.go).
package termtext

import chattext "github.com/inhere/suga/pkg/chatui/termtext"

// Cleaner consumes terminal text incrementally. Escape sequences can be split
// across model deltas, so callers must keep one Cleaner for one displayed text
// stream and call Flush when that stream ends.
type Cleaner = chattext.Cleaner

// Clean removes C0/C1 controls and terminal escape sequences from one complete value.
func Clean(value string) string { return chattext.Clean(value) }
