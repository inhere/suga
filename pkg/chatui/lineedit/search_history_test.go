package lineedit

import (
	"fmt"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// searchLen counts the entries of the Ctrl-R search list.
func searchLen(tm *Terminal) int {
	tm.lock.Lock()
	defer tm.lock.Unlock()
	n := 0
	for {
		if _, ok := tm.searchHistory.NthPreviousEntry(n); !ok {
			return n
		}
		n++
	}
}

func TestTerminal_SetSearchHistory(t *testing.T) {
	t.Run("ctrl-r finds a line the up/down list lacks", func(t *testing.T) {
		tm, mem := newMem("❯ ", 0)
		tm.SetHistory([]string{"mine"})
		tm.SetSearchHistory([]string{"other needle", "mine"})
		mem.in = append(mem.in, "\x12needle\r")
		line, err := tm.ReadLine()
		assert.NoErr(t, err)
		assert.Eq(t, "other needle", line)
	})
	t.Run("up still walks only the up/down list", func(t *testing.T) {
		tm, mem := newMem("❯ ", 0)
		tm.SetHistory([]string{"mine"})
		tm.SetSearchHistory([]string{"other", "mine"})
		mem.in = append(mem.in, "\x1b[A\x1b[A\r")
		line, err := tm.ReadLine()
		assert.NoErr(t, err)
		assert.Eq(t, "mine", line)
	})
	t.Run("without it ctrl-r uses the up/down list", func(t *testing.T) {
		tm, mem := newMem("❯ ", 0)
		tm.SetHistory([]string{"alpha needle"})
		mem.in = append(mem.in, "\x12needle\r")
		line, err := tm.ReadLine()
		assert.NoErr(t, err)
		assert.Eq(t, "alpha needle", line)
	})
	t.Run("new lines join both lists but not no-history reads", func(t *testing.T) {
		tm, mem := newMem("❯ ", 0)
		tm.SetHistory(nil)
		tm.SetSearchHistory([]string{"old"})
		mem.in = append(mem.in, "typed\r")
		_, err := tm.ReadLine()
		assert.NoErr(t, err)
		assert.Eq(t, 1, historyLen(tm))
		assert.Eq(t, 2, searchLen(tm))
		mem.in = append(mem.in, "secret\r")
		_, err = tm.ReadLineNoHistory()
		assert.NoErr(t, err)
		assert.Eq(t, 1, historyLen(tm))
		assert.Eq(t, 2, searchLen(tm))
	})
	t.Run("capacity is not cut to the up/down default", func(t *testing.T) {
		tm, _ := newMem("❯ ", 0)
		var entries []string
		for i := 0; i < 1500; i++ {
			entries = append(entries, fmt.Sprintf("line %d", i))
		}
		tm.SetSearchHistory(entries)
		assert.Eq(t, 1500, searchLen(tm))
		entry, ok := tm.searchHistory.NthPreviousEntry(1499)
		assert.True(t, ok)
		assert.Eq(t, "line 0", entry)
	})
}
