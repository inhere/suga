package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// entrySeqs lists the seq of a page's entries.
func entrySeqs(entries []Entry) []int64 {
	out := make([]int64, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Seq)
	}
	return out
}

// seedPageSession writes a session whose log interleaves turns with turn-less
// entries:
//
//	seq 1: handoff (no turn)
//	seq 2-3: turn t1
//	seq 4-5: turn t2
//	seq 6: compaction (no turn)
//	seq 7-8: turn t3
//	seq 9: plan (no turn)
//	seq 10-11: turn t4
func seedPageSession(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db", "sessions.db")
	s, err := Open(path)
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = s.Close() })
	now := time.Now()
	assert.Require(t, assert.NoErr(t, s.CreateSession(context.Background(),
		Session{ID: "s1", Cwd: "/w", CreatedAt: now, UpdatedAt: now})))
	appendAll(t, s, "s1",
		NewEntry{Type: EntryHandoff, JSON: json.RawMessage(`{"reason":"start"}`)},
		NewEntry{TurnID: "t1", Type: EntryUser, JSON: msgJSON(t, api.Message{Role: "user", Content: "q1"})},
		NewEntry{TurnID: "t1", Type: EntryAssistant, JSON: msgJSON(t, api.Message{Role: "assistant", Content: "a1"})},
		NewEntry{TurnID: "t2", Type: EntryUser, JSON: msgJSON(t, api.Message{Role: "user", Content: "q2"})},
		NewEntry{TurnID: "t2", Type: EntryAssistant, JSON: msgJSON(t, api.Message{Role: "assistant", Content: "a2"})},
		NewEntry{Type: EntryCompaction, JSON: json.RawMessage(`{}`)},
		NewEntry{TurnID: "t3", Type: EntryUser, JSON: msgJSON(t, api.Message{Role: "user", Content: "q3"})},
		NewEntry{TurnID: "t3", Type: EntryAssistant, JSON: msgJSON(t, api.Message{Role: "assistant", Content: "a3"})},
		NewEntry{Type: EntryPlan, JSON: json.RawMessage(`{"steps":[]}`)},
		NewEntry{TurnID: "t4", Type: EntryUser, JSON: msgJSON(t, api.Message{Role: "user", Content: "q4"})},
		NewEntry{TurnID: "t4", Type: EntryAssistant, JSON: msgJSON(t, api.Message{Role: "assistant", Content: "a4"})},
	)
	return s, path
}

func TestEntriesPage(t *testing.T) {
	ctx := context.Background()

	t.Run("one turn per page never cuts a turn", func(t *testing.T) {
		s, _ := seedPageSession(t)
		// Walk the whole log one turn at a time and check every page holds whole turns.
		want := []struct {
			seqs []int64
			next int64
		}{
			{[]int64{10, 11}, 10}, // t4
			{[]int64{7, 8, 9}, 7}, // t3 plus the turn-less plan entry in its range
			{[]int64{4, 5, 6}, 4}, // t2 plus the turn-less compaction entry in its range
			{[]int64{2, 3}, 2},    // t1
			{[]int64{1}, 0},       // only the opening handoff is left: done
		}
		before := int64(0)
		for i, w := range want {
			page, err := s.EntriesPage(ctx, "s1", before, 1)
			assert.Require(t, assert.NoErr(t, err))
			assert.Eq(t, w.seqs, entrySeqs(page.Entries), "page %d", i)
			assert.Eq(t, w.next, page.NextBeforeSeq, "page %d cursor", i)
			before = page.NextBeforeSeq
			if before == 0 {
				break
			}
		}
		assert.Eq(t, int64(0), before, "the walk must reach the start of the session")
	})

	t.Run("turn-less entries stay inside the interval", func(t *testing.T) {
		s, _ := seedPageSession(t)
		page, err := s.EntriesPage(ctx, "s1", 0, 2)
		assert.Require(t, assert.NoErr(t, err))
		// Recent two turns: t3 and t4; seq 9 (plan, no turn) sits between them.
		assert.Eq(t, []int64{7, 8, 9, 10, 11}, entrySeqs(page.Entries))
		assert.Eq(t, int64(7), page.NextBeforeSeq)

		page, err = s.EntriesPage(ctx, "s1", 7, 2)
		assert.Require(t, assert.NoErr(t, err))
		// t1 and t2 plus seq 6 (compaction, no turn) before t3.
		assert.Eq(t, []int64{2, 3, 4, 5, 6}, entrySeqs(page.Entries))
		assert.Eq(t, int64(2), page.NextBeforeSeq)
	})

	t.Run("only the opening handoff left returns it once and ends", func(t *testing.T) {
		s, _ := seedPageSession(t)
		page, err := s.EntriesPage(ctx, "s1", 2, 2)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []int64{1}, entrySeqs(page.Entries))
		assert.Eq(t, int64(0), page.NextBeforeSeq)
		assert.Eq(t, EntryHandoff, page.Entries[0].Type)
	})

	t.Run("beforeSeq zero or negative starts from the newest", func(t *testing.T) {
		s, _ := seedPageSession(t)
		// Default turns (20) covers every turn of the fixture at once.
		for _, before := range []int64{0, -1, -100} {
			page, err := s.EntriesPage(ctx, "s1", before, 0)
			assert.Require(t, assert.NoErr(t, err))
			assert.Eq(t, []int64{2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, entrySeqs(page.Entries), "before=%d", before)
			assert.Eq(t, int64(2), page.NextBeforeSeq, "before=%d", before)
		}
	})

	t.Run("an empty session returns an empty page", func(t *testing.T) {
		s := openTemp(t)
		createSession(t, s, "s1", "/w")
		page, err := s.EntriesPage(ctx, "s1", 0, 20)
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, page.Entries, 0)
		assert.Eq(t, int64(0), page.NextBeforeSeq)
	})

	t.Run("OpenReadOnly handle works", func(t *testing.T) {
		_, path := seedPageSession(t)
		ro, err := OpenReadOnly(path)
		assert.Require(t, assert.NoErr(t, err))
		defer ro.Close()
		page, err := ro.EntriesPage(ctx, "s1", 0, 1)
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, []int64{10, 11}, entrySeqs(page.Entries))
		assert.Eq(t, int64(10), page.NextBeforeSeq)
	})
}

func TestStubBodyLen(t *testing.T) {
	ctx := context.Background()

	t.Run("stub length equals the moved entry JSON bytes", func(t *testing.T) {
		s := openTemp(t)
		createSession(t, s, "s1", "/w")
		big := msgJSON(t, bigToolMessage("c1"))
		inline := msgJSON(t, toolMessage())
		appended := appendAll(t, s, "s1",
			NewEntry{TurnID: "t1", Type: EntryUser, JSON: msgJSON(t, api.Message{Role: "user", Content: "run ls"})},
			NewEntry{TurnID: "t1", Type: EntryTool, JSON: big},
			NewEntry{TurnID: "t1", Type: EntryTool, JSON: inline},
		)

		// The page leaves stubs unexpanded; StubBodyLen reports the moved JSON size.
		page, err := s.EntriesPage(ctx, "s1", 0, 1)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, page.Entries, 3))
		stub := page.Entries[1]
		assert.True(t, stub.Stub(), "the big tool entry must be a stub")
		assert.True(t, string(stub.JSON) != string(big), "the page must not expand the stub")
		n, ok := stub.StubBodyLen()
		assert.True(t, ok, "a stub has a body length")
		assert.Eq(t, int64(len(big)), n)

		// The length is the raw entry JSON stored in the body file.
		_, refStr := storedRow(t, s, "s1", appended[1].Seq)
		ref, err := parseBodyRef(refStr)
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Eq(t, ref.Len, n))
		files, err := filepath.Glob(filepath.Join(s.sessionsDir, "s1", "*.jsonl"))
		assert.Require(t, assert.NoErr(t, err))
		assert.Require(t, assert.Len(t, files, 1))
		data, err := os.ReadFile(files[0])
		assert.Require(t, assert.NoErr(t, err))
		assert.Eq(t, len(big), int(ref.Len))
		assert.Eq(t, string(big), string(data[ref.Off:ref.Off+ref.Len]))

		// Inline entries report no moved body.
		_, ok = page.Entries[0].StubBodyLen()
		assert.False(t, ok)
		_, ok = page.Entries[2].StubBodyLen()
		assert.False(t, ok)
	})

	t.Run("hydrated entries report no stub length", func(t *testing.T) {
		s := openTemp(t)
		createSession(t, s, "s1", "/w")
		big := msgJSON(t, bigToolMessage("c1"))
		appendAll(t, s, "s1", NewEntry{TurnID: "t1", Type: EntryTool, JSON: big})
		entries, err := s.ListEntries(ctx, "s1", EntryFilter{})
		assert.Require(t, assert.NoErr(t, err))
		assert.Len(t, entries, 1)
		assert.False(t, entries[0].Stub(), "ListEntries restores the body")
		n, ok := entries[0].StubBodyLen()
		assert.False(t, ok)
		assert.Eq(t, int64(0), n)
		assert.Eq(t, string(big), string(entries[0].JSON))
	})

	t.Run("an unparsable body_ref reports no length", func(t *testing.T) {
		s := openTemp(t)
		createSession(t, s, "s1", "/w")
		big := msgJSON(t, bigToolMessage("c1"))
		appended := appendAll(t, s, "s1", NewEntry{TurnID: "t1", Type: EntryTool, JSON: big})
		for _, bad := range []string{"broken", "1,notanumber,abc", "0,0,abc"} {
			_, err := s.db.ExecContext(ctx, `UPDATE entries SET body_ref = ? WHERE session_id = ? AND seq = ?`,
				bad, "s1", appended[0].Seq)
			assert.Require(t, assert.NoErr(t, err))
			page, err := s.EntriesPage(ctx, "s1", 0, 1)
			assert.Require(t, assert.NoErr(t, err))
			assert.Require(t, assert.Len(t, page.Entries, 1))
			assert.True(t, page.Entries[0].Stub(), "body_ref=%q", bad)
			n, ok := page.Entries[0].StubBodyLen()
			assert.False(t, ok, "body_ref=%q", bad)
			assert.Eq(t, int64(0), n, "body_ref=%q", bad)
		}
	})
}
