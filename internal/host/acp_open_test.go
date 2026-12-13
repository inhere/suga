package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/mock"
	"github.com/inhere/suga/pkg/agentcore/testutil"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// acpOpen is the option set an ACP session opens with: kind acp, a slot of its own
// (AllocSlot), the session lock and the continue check.
func acpOpen(runner *personal.Runner, fe Frontend) OpenOptions {
	return OpenOptions{Runner: runner, Origin: personal.OriginACP, Kind: "acp", Register: true, HoldLock: true, Claim: true, Frontend: fe}
}

// noticeSink records the notices a front end gets.
type noticeSink struct{ notices chan Notice }

func newNoticeSink() *noticeSink { return &noticeSink{notices: make(chan Notice, 16)} }

func (f *noticeSink) Event(Event)     {}
func (f *noticeSink) Notice(n Notice) { f.notices <- n }
func (f *noticeSink) State(State)     {}
func (f *noticeSink) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}

// A kind other than chat takes a slot of its own (AllocSlot): two ACP sessions of
// one process register side by side, and closing one releases only its own slot,
// record, socket and lock.
func TestOpenNonChatKindsTakeSlotsOfTheirOwn(t *testing.T) {
	runner, root := hostRunner(t)
	first, err := Open(testCtx(t), acpOpen(runner, nil))
	assert.Require(t, assert.NoErr(t, err))
	defer first.Close(CloseExit)
	second, err := Open(testCtx(t), acpOpen(runner, nil))
	assert.Require(t, assert.NoErr(t, err))
	defer second.Close(CloseExit)
	assert.True(t, first.slot != second.slot)

	records, err := personalprocess.List(root)
	assert.NoErr(t, err)
	assert.Require(t, assert.Len(t, records, 2))
	slots := map[string]int{}
	for _, record := range records {
		assert.Eq(t, "acp", record.Kind)
		slots[record.SessionID] = record.Slot
	}
	assert.Eq(t, first.slot, slots[first.ID()])
	assert.Eq(t, second.slot, slots[second.ID()])

	first.Close(CloseExit)
	records, err = personalprocess.List(root)
	assert.NoErr(t, err)
	assert.Require(t, assert.Len(t, records, 1))
	assert.Eq(t, second.ID(), records[0].SessionID)
	assert.Eq(t, second.slot, records[0].Slot)
	// The first session's lock is free again, the second's is still held.
	_, release, err := personal.AcquireHold(root, first.ID())
	assert.Require(t, assert.NoErr(t, err))
	assert.NoErr(t, release())
	_, _, err = personal.AcquireHold(root, second.ID())
	assert.Err(t, err)
	// The slot the closed session gave back is the next one handed out.
	third, err := Open(testCtx(t), acpOpen(runner, nil))
	assert.Require(t, assert.NoErr(t, err))
	defer third.Close(CloseExit)
	assert.Eq(t, first.slot, third.slot)
}

// A registration that fails (the process root is a file, not a directory) leaves the
// session open and says so, and gives the slot it reserved back.
func TestOpenRegisterFailureIsANoticeAndReleasesTheSlot(t *testing.T) {
	probe := personalprocess.AllocSlot()
	personalprocess.ReleaseSlot(probe)

	notADir := filepath.Join(testutil.Dir(t), "root-is-a-file")
	assert.Require(t, assert.NoErr(t, os.WriteFile(notADir, []byte("x"), 0o600)))
	repo, err := store.Open(filepath.Join(t.TempDir(), "db", "sessions.db"))
	assert.Require(t, assert.NoErr(t, err))
	t.Cleanup(func() { _ = repo.Close() })
	lockRoot := filepath.Join(testutil.Dir(t), "run")
	runner, err := personal.New(personal.Config{Repository: repo, Provider: mock.NewProvider(mock.Final("ok")), ProcessRoot: notADir, LockRoot: lockRoot})
	assert.Require(t, assert.NoErr(t, err))

	fe := newNoticeSink()
	sess, err := Open(testCtx(t), acpOpen(runner, fe))
	assert.Require(t, assert.NoErr(t, err)) // never fatal
	defer sess.Close(CloseExit)
	select {
	case n := <-fe.notices:
		assert.Eq(t, NoticeRegisterFailed, n.Kind)
		assert.True(t, n.Args["error"] != "")
	case <-time.After(time.Second):
		t.Fatal("no register_failed notice")
	}
	assert.Eq(t, "", sess.Name())
	// The lock is held although nothing registered, and the slot went back.
	_, _, err = personal.AcquireHold(lockRoot, sess.ID())
	assert.Err(t, err)
	got := personalprocess.AllocSlot()
	defer personalprocess.ReleaseSlot(got)
	assert.Eq(t, probe, got)
}

// Bind gives a request's own context the session's credentials: the hold (so a
// Runner of another opening skips the file lock this session holds) and the
// hosted-session mark; it keeps the request's cancellation and ends with the
// session.
func TestSessionBind(t *testing.T) {
	runner, _ := hostRunner(t)
	sess, err := Open(testCtx(t), acpOpen(runner, nil))
	assert.Require(t, assert.NoErr(t, err))
	defer sess.Close(CloseExit)

	type key struct{}
	req, cancelReq := context.WithCancel(context.WithValue(testCtx(t), key{}, "kept"))
	bound, stop := sess.Bind(req)
	defer stop()
	assert.Eq(t, "kept", bound.Value(key{}))
	assert.True(t, personal.HeldIn(bound, sess.ID()))
	by, ok := personal.HostedSessionFrom(bound)
	assert.True(t, ok)
	assert.Eq(t, sess.ID(), by)
	assert.False(t, personal.HeldIn(req, sess.ID())) // the request's own context has none
	assert.NoErr(t, bound.Err())

	cancelReq()
	<-bound.Done()

	// Ending the session ends what is bound to it.
	bound2, stop2 := sess.Bind(testCtx(t))
	defer stop2()
	sess.Close(CloseExit)
	select {
	case <-bound2.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the bound context outlived the session")
	}
}
