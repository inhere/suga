package agentdef

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestParse(t *testing.T) {
	valid := "---\nname: reviewer\ndescription: check changes\nmodel: p/m\nthinking: Low\ntools: [file_read, file_grep, file_read]\nread_only: true\n---\nBe careful.\n"
	t.Run("valid file", func(t *testing.T) {
		def, err := Parse("/x/reviewer.md", []byte(valid))
		assert.NoErr(t, err)
		assert.Eq(t, "reviewer", def.Name)
		assert.Eq(t, "check changes", def.Description)
		assert.Eq(t, "p/m", def.Model)
		assert.Eq(t, "low", def.Thinking)
		assert.Eq(t, []string{"file_read", "file_grep"}, def.Tools)
		assert.True(t, def.IsReadOnly())
		assert.Eq(t, "Be careful.", def.Prompt)
	})
	t.Run("CRLF and BOM", func(t *testing.T) {
		data := "\xef\xbb\xbf---\r\nname: a\r\n---\r\nbody\r\n"
		def, err := Parse("a.md", []byte(data))
		assert.NoErr(t, err)
		assert.Eq(t, "body", def.Prompt)
	})
	t.Run("read_only false is the same as unset", func(t *testing.T) {
		def, err := Parse("a.md", []byte("---\nname: a\nread_only: false\n---\n"))
		assert.NoErr(t, err)
		assert.False(t, def.IsReadOnly())
	})
	bad := []struct{ name, file, data, want string }{
		{"no frontmatter", "a.md", "hello", "must start with ---"},
		{"not closed", "a.md", "---\nname: a\n", "not closed"},
		{"missing name", "a.md", "---\ndescription: x\n---\n", "no name"},
		{"name mismatch", "b.md", "---\nname: a\n---\n", "must equal the file name"},
		{"bad name", "Bad.md", "---\nname: Bad\n---\n", "must match"},
		{"long name", "a.md", "---\nname: " + string(make([]byte, 0)) + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n---\n", "must match"},
		{"unknown field", "a.md", "---\nname: a\nfoo: 1\n---\n", "unknown field foo"},
		{"legacy role", "a.md", "---\nname: a\nrole: x\nexpertise: [y]\n---\n", "expertise (put it in the Markdown body), role (put the role"},
		{"foreign color", "a.md", "---\nname: a\ncolor: red\n---\n", "color (not used by suga"},
		{"relaxing field", "a.md", "---\nname: a\nallow_write: true\n---\n", "allow_write (a definition can only narrow"},
		{"bad thinking", "a.md", "---\nname: a\nthinking: wild\n---\n", "unknown thinking level"},
		{"empty tools", "a.md", "---\nname: a\ntools: []\n---\n", "list is empty"},
		{"bad read_only type", "a.md", "---\nname: a\nread_only: maybe\n---\n", "frontmatter"},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.file, []byte(tc.data))
			assert.Err(t, err)
			assert.StrContains(t, err.Error(), tc.want)
		})
	}
}

func TestLoadAgent(t *testing.T) {
	ws, home := t.TempDir(), t.TempDir()
	write := func(dir, name, data string) {
		path := filepath.Join(dir, name)
		assert.NoErr(t, mkWrite(path, data))
	}
	pa := filepath.Join(ws, ".suga", "agents")
	ua := filepath.Join(home, "agents")
	write(pa, "reviewer.md", "---\nname: reviewer\ndescription: project one\n---\np")
	write(ua, "reviewer.md", "---\nname: reviewer\ndescription: user one\n---\nu")
	write(ua, "writer.md", "---\nname: writer\n---\nw")
	write(ua, "broken.md", "---\nname: broken\nfoo: 1\n---\n")
	write(ua, "notes.txt", "ignored")
	l := Load(Roots(ws, home))
	t.Run("project wins and the shadowed one is recorded", func(t *testing.T) {
		assert.Eq(t, 2, len(l.Defs))
		def, err := l.Find("reviewer")
		assert.NoErr(t, err)
		assert.Eq(t, "project one", def.Description)
		assert.Eq(t, SourceProject, def.Source.Kind)
		assert.Eq(t, ".suga/agents/reviewer.md", def.Source.Path)
		assert.Eq(t, 1, len(l.Shadowed))
		assert.Eq(t, SourceUser, l.Shadowed[0].Source.Kind)
	})
	t.Run("a bad file does not hide the others", func(t *testing.T) {
		_, err := l.Find("writer")
		assert.NoErr(t, err)
		assert.Eq(t, 1, len(l.Errors))
		_, err = l.Find("broken")
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "unknown field foo")
	})
	t.Run("missing", func(t *testing.T) {
		_, err := l.Find("nope")
		assert.Err(t, err)
		assert.StrContains(t, err.Error(), "not found")
	})
	t.Run("no directories", func(t *testing.T) {
		assert.Eq(t, 0, len(Load(Roots(t.TempDir(), t.TempDir())).Defs))
	})
}

func TestIsPath(t *testing.T) {
	for v, want := range map[string]bool{
		"reviewer": false, "my-agent_1": false, "": false,
		"reviewer.md": true, "./x": true, "a/b": true, `a\b`: true, "/abs/x.md": true, `C:\x\y.md`: true,
	} {
		t.Run(v, func(t *testing.T) { assert.Eq(t, want, IsPath(v)) })
	}
}

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) string {
		path := filepath.Join(dir, name)
		assert.NoErr(t, os.WriteFile(path, []byte(data), 0o644))
		return path
	}
	t.Run("absolute path", func(t *testing.T) {
		path := write("scout.md", "---\nname: scout\nread_only: true\n---\nLook.\n")
		def, err := LoadFile(path)
		assert.NoErr(t, err)
		assert.Eq(t, "scout", def.Name)
		assert.True(t, def.IsReadOnly())
		assert.Eq(t, Source{Kind: SourceFile, Path: path}, def.Source)
		assert.Eq(t, "file "+path, def.Source.String())
	})
	t.Run("name must equal the file name", func(t *testing.T) {
		path := write("other.md", "---\nname: scout\n---\n")
		_, err := LoadFile(path)
		assert.ErrMsgContains(t, err, "agent file "+path+": ")
		assert.ErrMsgContains(t, err, "must equal the file name")
	})
	t.Run("relative path is refused", func(t *testing.T) {
		_, err := LoadFile("scout.md")
		assert.ErrMsgContains(t, err, "must be absolute")
	})
	t.Run("missing file", func(t *testing.T) {
		path := filepath.Join(dir, "none.md")
		_, err := LoadFile(path)
		assert.ErrMsgContains(t, err, "agent file "+path+": ")
	})
}
