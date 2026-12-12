package process

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// TestSelfSingleSlotCharacterization fixes what "self" means while a process
// holds one slot (chat, slot 0): its own record is skipped by FindLive and
// TakenNames, and another process's record of the same session is not.
func TestSelfSingleSlotCharacterization(t *testing.T) {
	records := []Record{
		{PID: 5, SessionID: "s", Name: "own-aa"},
		{PID: 6, SessionID: "s", Name: "other-bb"},
		{PID: 7, SessionID: "t", Name: "third-cc"},
	}
	t.Run("FindLive skips the own record", func(t *testing.T) {
		got := FindLive(records, "s", 5, 0)
		assert.Len(t, got, 1)
		assert.Eq(t, 6, got[0].PID)
	})
	t.Run("TakenNames skips the own name", func(t *testing.T) {
		taken := TakenNames(records, 5, 0)
		assert.False(t, taken("own-aa"))
		assert.True(t, taken("other-bb"))
		assert.True(t, taken("third-cc"))
	})
}

// TestSelfIsPIDAndSlot: a record of the same process in another slot is not
// "self": the same session there is a conflict, and its name is taken.
func TestSelfIsPIDAndSlot(t *testing.T) {
	records := []Record{
		{PID: 5, Slot: 0, SessionID: "s", Name: "own-aa"},
		{PID: 5, Slot: 1, SessionID: "s", Name: "slot1-bb"},
		{PID: 5, Slot: 2, SessionID: "u", Name: "slot2-cc"},
	}
	t.Run("FindLive keeps the same session in another slot", func(t *testing.T) {
		got := FindLive(records, "s", 5, 0)
		assert.Len(t, got, 1)
		assert.Eq(t, 1, got[0].Slot)
	})
	t.Run("TakenNames excludes only the own slot", func(t *testing.T) {
		taken := TakenNames(records, 5, 0)
		assert.False(t, taken("own-aa"))
		assert.True(t, taken("slot1-bb"))
		assert.True(t, taken("slot2-cc"))
		taken = TakenNames(records, 5, 1)
		assert.True(t, taken("own-aa"))
		assert.False(t, taken("slot1-bb"))
	})
}
