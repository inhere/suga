package tools

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

func TestSuggestToolName(t *testing.T) {
	avail := []string{"file_read", "file_write", "file_edit", "shell_exec", "file_list", "file_grep", "web_fetch"}
	t.Run("known aliases from other harnesses", func(t *testing.T) {
		assert.Eq(t, "file_read", suggestToolName("read", avail))
		assert.Eq(t, "file_read", suggestToolName("read_lines", avail))
		assert.Eq(t, "file_write", suggestToolName("write", avail))
		assert.Eq(t, "shell_exec", suggestToolName("shell_command", avail))
		assert.Eq(t, "shell_exec", suggestToolName("Bash", avail))
	})
	t.Run("an alias whose target the session lacks suggests nothing", func(t *testing.T) {
		assert.Eq(t, "", suggestToolName("shell_command", []string{"file_read"}))
	})
	t.Run("the file_ form and small typos", func(t *testing.T) {
		assert.Eq(t, "file_edit", suggestToolName("edit", []string{"file_edit"}))
		assert.Eq(t, "file_grep", suggestToolName("file_grpe", avail))
		assert.Eq(t, "web_fetch", suggestToolName("web_fetc", avail))
	})
	t.Run("unrelated names get no suggestion", func(t *testing.T) {
		assert.Eq(t, "", suggestToolName("write_note", avail))
		assert.Eq(t, "", suggestToolName("deploy", avail))
	})
}
