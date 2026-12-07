package agentdef

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func mkWrite(path, data string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(data), 0o644)
}

func ptr(b bool) *bool { return &b }

func TestResolve(t *testing.T) {
	base := Definition{Name: "a", Model: "p/def", Thinking: "low", Tools: []string{"file_read"}, Prompt: "x"}
	ro := base
	ro.ReadOnly = ptr(true)
	cases := []struct {
		name  string
		def   Definition
		flags Flags
		check func(t *testing.T, e Effective)
		err   string
	}{
		{name: "definition values apply", def: base, check: func(t *testing.T, e Effective) {
			assert.Eq(t, "p/def", e.Model)
			assert.Eq(t, "low", e.Thinking)
			assert.False(t, e.ReadOnly)
			assert.Eq(t, []string{"file_read"}, e.Tools)
			assert.Eq(t, "x", e.Prompt)
		}},
		{name: "command line model and thinking win", def: base, flags: Flags{Model: "p/cli", Thinking: "high"}, check: func(t *testing.T, e Effective) {
			assert.Eq(t, "p/cli", e.Model)
			assert.Eq(t, "high", e.Thinking)
		}},
		{name: "read_only definition", def: ro, check: func(t *testing.T, e Effective) { assert.True(t, e.ReadOnly) }},
		{name: "--read-only narrows further", def: base, flags: Flags{ReadOnly: true}, check: func(t *testing.T, e Effective) { assert.True(t, e.ReadOnly) }},
		{name: "read_only false never widens --read-only", def: Definition{Name: "a", ReadOnly: ptr(false)}, flags: Flags{ReadOnly: true}, check: func(t *testing.T, e Effective) { assert.True(t, e.ReadOnly) }},
		{name: "read_only false is unset", def: Definition{Name: "a", ReadOnly: ptr(false)}, check: func(t *testing.T, e Effective) { assert.False(t, e.ReadOnly) }},
		{name: "allow-write conflicts with read-only definition", def: ro, flags: Flags{AllowWrite: true}, err: "cannot be combined"},
		{name: "allow-write is fine otherwise", def: base, flags: Flags{AllowWrite: true}, check: func(t *testing.T, e Effective) { assert.False(t, e.ReadOnly) }},
		{name: "trust notice, read-only stays", def: ro, flags: Flags{ApproveTrust: true}, check: func(t *testing.T, e Effective) {
			assert.True(t, e.ReadOnly)
			assert.StrContains(t, e.Notice, "takes priority over --approve trust")
		}},
		{name: "trust without read-only: no notice", def: base, flags: Flags{ApproveTrust: true}, check: func(t *testing.T, e Effective) { assert.Eq(t, "", e.Notice) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, err := Resolve(tc.def, tc.flags)
			if tc.err != "" {
				assert.Err(t, err)
				assert.StrContains(t, err.Error(), tc.err)
				return
			}
			assert.NoErr(t, err)
			tc.check(t, e)
		})
	}
}

func TestCheck(t *testing.T) {
	known := func(n string) bool { return n == "file_read" }
	def := Definition{Name: "a", Tools: []string{"file_read", "nope"}, Model: "p/m"}
	t.Run("unknown tool", func(t *testing.T) {
		err := Check(def, Checks{KnownTool: known})
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "unknown tool nope")
	})
	t.Run("model error", func(t *testing.T) {
		def.Tools = []string{"file_read"}
		err := Check(def, Checks{KnownTool: known, Model: func(string) error { return errors.New("is a decision model") }})
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "decision model")
	})
	t.Run("ok", func(t *testing.T) {
		assert.NoErr(t, Check(def, Checks{KnownTool: known, Model: func(string) error { return nil }}))
	})
}
