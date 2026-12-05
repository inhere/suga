//go:build ptye2e

package ptye2e

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestChatTrashLimit: a file_remove of a directory bigger than
// tools.remove.trash_max_bytes (1KB here) is asked about directly, even with
// tools.approval: auto. "y" deletes it for good and the trash stays empty; "n"
// refuses and the files stay. The trace records remove_permanent=confirmed
// for the confirmed call only.
func TestChatTrashLimit(t *testing.T) {
	binary := buildSuga(t)
	const question = `回收区放不下`
	const prompt = `永久删除？不可撤销 \[y/N\]`
	cases := []struct {
		name, answer string
		removed      bool
	}{{"y deletes for good", "y", true}, {"n refuses", "n", false}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := httptest.NewServer(&fakeLLM{Mode: "edit", Delay: 150 * time.Millisecond, RemovePath: "bigdir", RemoveRecursive: true})
			defer server.Close()
			home, ws := t.TempDir(), t.TempDir()
			big := filepath.Join(ws, "bigdir")
			if err := os.MkdirAll(big, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, n := range []string{"a.bin", "b.bin", "c.bin"} {
				if err := os.WriteFile(filepath.Join(big, n), []byte(strings.Repeat("x", 600)), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, env := startChatOpts(t, binary, chatOpts{
				Home: home, Work: ws, URL: server.URL, SetEnv: []string{"HOME=" + home},
				ToolsExtra: "  approval: auto\n  remove:\n    trash_max_bytes: 1KB\n",
			})
			m := s.Mark()
			until(t, s, "❯ prompt", `❯ `, m)
			m = s.Mark()
			s.SendLine("删除 bigdir")
			check(t, "asked directly, size and limit shown",
				s.Expect(question, m, 15*time.Second) && s.Expect(`1\.8KB`, m, 15*time.Second) && s.Expect(prompt, m, 15*time.Second))
			s.SendLine(c.answer)
			check(t, "turn ends", s.Expect(`tokens · `, m, 15*time.Second))
			_, err := os.Stat(big)
			check(t, "directory removed or kept as answered", os.IsNotExist(err) == c.removed)
			entries, _ := os.ReadDir(filepath.Join(home, "trash"))
			check(t, "the trash holds nothing", len(entries) == 0)
			promptReady(t, s, m)

			session := ctrlCTwice(t, s)
			check(t, "session id", session != "")
			if session == "" {
				return
			}
			var calls []map[string]any
			for _, e := range traceEvents(t, binary, ws, env, session) {
				if e["name"] == "file_remove" {
					calls = append(calls, e)
				}
			}
			check(t, "trace: one file_remove event", len(calls) == 1)
			if len(calls) == 1 {
				a := attrs(calls[0])
				if c.removed {
					check(t, "trace: remove_permanent=confirmed", a["remove_permanent"] == "confirmed" && a["approval"] == "user")
				} else {
					check(t, "trace: refused call is a denial", calls[0]["kind"] == "denial" && a["remove_permanent"] == nil)
				}
			}
		})
	}
}
