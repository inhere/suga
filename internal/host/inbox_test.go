package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/hooks"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// fakeSource is an InputSource a test drives by hand.
type fakeSource struct {
	lines    chan Input
	activity chan struct{}
	errs     chan error
	acked    int
	complete int
	afterAck *Input
}

func newFakeSource() *fakeSource {
	return &fakeSource{lines: make(chan Input, 1), activity: make(chan struct{}, 1), errs: make(chan error, 1)}
}

func (f *fakeSource) Lines() <-chan Input       { return f.lines }
func (f *fakeSource) Activity() <-chan struct{} { return f.activity }
func (f *fakeSource) Errors() <-chan error      { return f.errs }
func (f *fakeSource) AckActivity() {
	f.acked++
	if f.afterAck != nil {
		f.lines <- *f.afterAck // the reader goes on once the activity is acknowledged
	}
}
func (f *fakeSource) CompleteLine() { f.complete++ }

var _ InputSource = (*fakeSource)(nil)

// fakeStop is a Stop hook wait.
type fakeStop struct {
	done        chan hooks.Result
	interrupted int
	reply       string
}

func newFakeStop() *fakeStop { return &fakeStop{done: make(chan hooks.Result, 1)} }

func (f *fakeStop) Done() <-chan hooks.Result { return f.done }
func (f *fakeStop) Interrupt() string         { f.interrupted++; return f.reply }

func queued(id, line string, hops int) Queued {
	return Queued{Line: line, From: "cli", Injected: true, Settled: make(chan error, 1), ID: id, Hops: hops}
}

func next(t *testing.T, in *Inbox, src InputSource, stop StopWait) (NextResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return in.Next(ctx, src, stop)
}

func TestInboxMergesDeliveriesUpToTheLimit(t *testing.T) {
	in := NewInbox()
	for n := 0; n < 8; n++ {
		_, _, err := in.Enqueue(queued("m"+strconv.Itoa(n), "line"+strconv.Itoa(n), n))
		assert.NoErr(t, err)
	}
	res, err := next(t, in, newFakeSource(), nil)
	assert.NoErr(t, err)
	assert.True(t, res.HasInput)
	// The delivered text is never a command, and rides as a send.
	assert.True(t, res.Input.Injected)
	assert.Eq(t, SourceSend, res.Input.Source)
	assert.Eq(t, "line0\nline1\nline2\nline3\nline4\nline5\nline6\nline7", res.Input.Text)
	assert.Eq(t, 7, res.Input.Hops) // the deepest hop depth of the batch
	assert.Eq(t, 8, len(res.Batch))
	assert.Eq(t, 8, len(res.Notices))
	assert.Eq(t, NoticeDeliveryArrived, res.Notices[0].Kind)
	assert.Eq(t, "line0", res.Notices[0].Args["text"])
	assert.Eq(t, "m3", res.Input.Deliveries[3].ID)
	assert.Eq(t, 0, in.Pending())
}

func TestInboxMergeCap(t *testing.T) {
	in := NewInbox()
	// The queue holds 8; a ninth enqueue is refused while it is full.
	for n := 0; n < 8; n++ {
		_, _, err := in.Enqueue(queued("", "x", 0))
		assert.NoErr(t, err)
	}
	_, _, err := in.Enqueue(queued("", "x", 0))
	assert.ErrIs(t, err, personalprocess.ErrQueueFull)

	// One turn takes the first and drains at most deliveryMergeLimit-1 behind it:
	// a roomier queue (enqueues racing the drain) shows the cap.
	in.deliveries = make(chan Queued, 30)
	for n := 0; n < 15; n++ {
		_, _, err := in.Enqueue(queued("", "n"+strconv.Itoa(n), 0))
		assert.NoErr(t, err)
	}
	first, ok := in.Take()
	assert.True(t, ok)
	var res NextResult
	in.takeDelivery(&res, first)
	assert.Eq(t, deliveryMergeLimit, len(res.Batch))
	assert.Eq(t, 10, len(res.Batch))
	assert.Eq(t, 5, in.Pending())
	assert.Eq(t, "n0\nn1\nn2\nn3\nn4\nn5\nn6\nn7\nn8\nn9", res.Input.Text)
}

func TestInboxDedupesByID(t *testing.T) {
	in := NewInbox()
	queuedNow, _, err := in.Enqueue(queued("a-1", "hello", 0))
	assert.NoErr(t, err)
	assert.False(t, queuedNow)
	state, known := in.DeliveryState("a-1")
	assert.True(t, known)
	assert.Eq(t, personalprocess.StateQueued, state)

	// The same ID again is not queued a second time and reads the first copy's ack.
	again, settled, err := in.Enqueue(queued("a-1", "hello", 0))
	assert.NoErr(t, err)
	assert.True(t, again)
	assert.Nil(t, settled)
	assert.Eq(t, 1, in.Pending())

	// A --wait-processed duplicate gets the first copy's fate when it settles.
	dup := queued("a-1", "hello", 0)
	dup.DeferSettle = true
	_, dupSettled, err := in.Enqueue(dup)
	assert.NoErr(t, err)
	assert.NotNil(t, dupSettled)
	assert.Eq(t, 1, in.Pending())
	first, _ := in.Take()
	in.Settle([]Queued{first}, nil, true)
	select {
	case err := <-dupSettled:
		assert.NoErr(t, err)
	case <-time.After(time.Second):
		t.Fatal("the duplicate was not told the first copy's fate")
	}
	// ... and at once when the fate is already final.
	_, late, err := in.Enqueue(dup)
	assert.NoErr(t, err)
	assert.NoErr(t, <-late)

	// A message with an empty ID is never deduped.
	_, _, _ = in.Enqueue(queued("", "no id", 0))
	_, _, _ = in.Enqueue(queued("", "no id", 0))
	assert.Eq(t, 2, in.Pending())
}

func TestInboxReceipts(t *testing.T) {
	in := NewInbox()
	wait := queued("w-1", "wait", 0)
	deferred := queued("w-2", "deferred", 0)
	deferred.DeferSettle = true
	_, _, _ = in.Enqueue(wait)
	_, _, _ = in.Enqueue(deferred)
	res, err := next(t, in, newFakeSource(), nil)
	assert.NoErr(t, err)
	// --wait learns when the message starts a turn, --wait-processed at the turn's end.
	select {
	case err := <-wait.Settled:
		assert.NoErr(t, err)
	default:
		t.Fatal("--wait was not settled when taken")
	}
	select {
	case <-deferred.Settled:
		t.Fatal("--wait-processed was settled before the turn ended")
	default:
	}
	in.Settle(res.Batch, nil, true)
	assert.NoErr(t, <-deferred.Settled)
	state, _ := in.DeliveryState("w-2")
	assert.Eq(t, personalprocess.StateProcessed, state)

	// A failed turn fails its messages.
	failing := queued("f-1", "fail", 0)
	failing.DeferSettle = true
	_, _, _ = in.Enqueue(failing)
	res, _ = next(t, in, newFakeSource(), nil)
	in.Settle(res.Batch, nil, false)
	assert.ErrIs(t, <-failing.Settled, personalprocess.ErrFailed)
	state, _ = in.DeliveryState("f-1")
	assert.Eq(t, personalprocess.StateFailed, state)

	// What was still queued is discarded at exit.
	left := queued("d-1", "left", 0)
	_, _, _ = in.Enqueue(left)
	assert.Eq(t, 1, in.DiscardQueued())
	assert.ErrIs(t, <-left.Settled, personalprocess.ErrDiscarded)
	state, _ = in.DeliveryState("d-1")
	assert.Eq(t, personalprocess.StateDiscarded, state)
	// ... and nothing is accepted afterwards.
	_, _, err = in.Enqueue(queued("d-2", "late", 0))
	assert.ErrIs(t, err, personalprocess.ErrSessionClosed)
	assert.Eq(t, 0, in.DiscardQueued())
}

func TestInboxHoldAndRelease(t *testing.T) {
	in := NewInbox()
	_, _, _ = in.Enqueue(queued("h-1", "one", 0))
	_, _, _ = in.Enqueue(queued("h-2", "two", 0))
	var heldLines, heldIDs []string
	moved := in.HoldQueued(func(d Queued) {
		heldLines = append(heldLines, d.Line)
		heldIDs = append(heldIDs, d.ID)
	})
	assert.Eq(t, 2, moved)
	assert.Eq(t, []string{"one", "two"}, heldLines)
	assert.Eq(t, 0, in.Pending())
	state, _ := in.DeliveryState("h-1")
	assert.Eq(t, personalprocess.StateHeld, state)

	// The turn that runs the held messages as its context releases them.
	in.Settle(nil, heldIDs, true)
	state, _ = in.DeliveryState("h-2")
	assert.Eq(t, personalprocess.StateProcessed, state)

	// A failed turn does not release them.
	in.RecordDeliveryState("h-3", personalprocess.StateHeld)
	in.Settle(nil, []string{"h-3"}, false)
	state, _ = in.DeliveryState("h-3")
	assert.Eq(t, personalprocess.StateHeld, state)
}

func TestInboxStateTableIsBounded(t *testing.T) {
	in := NewInbox()
	for n := 0; n < maxDeliveryStates+5; n++ {
		in.RecordDeliveryState("s-"+strconv.Itoa(n), personalprocess.StateProcessed)
	}
	_, known := in.DeliveryState("s-0")
	assert.False(t, known) // the oldest left the table
	_, known = in.DeliveryState("s-" + strconv.Itoa(maxDeliveryStates+4))
	assert.True(t, known)
}

func TestInboxActivityInterruptsStopWait(t *testing.T) {
	in := NewInbox()
	src := newFakeSource()
	stop := newFakeStop()
	stop.reply = "late reply"
	src.activity <- struct{}{}
	src.afterAck = &Input{Text: "typed", Mode: ModeFollowUp, Source: SourceKeyboard}
	res, err := next(t, in, src, stop)
	assert.NoErr(t, err)
	assert.Eq(t, 1, stop.interrupted)
	assert.Eq(t, 1, src.acked)
	assert.Eq(t, 1, src.complete)
	assert.True(t, res.Interrupted)
	assert.Eq(t, "late reply", res.Lost)
	assert.True(t, res.HasInput)
	assert.Eq(t, "typed", res.Input.Text)
	assert.False(t, res.Input.Injected)
	assert.False(t, res.StopDone)
}

func TestInboxKeyboardErrors(t *testing.T) {
	in := NewInbox()
	// With no Stop wait: the error is returned, the read is over.
	src := newFakeSource()
	src.errs <- io.EOF
	res, err := next(t, in, src, nil)
	assert.ErrIs(t, err, io.EOF)
	assert.False(t, res.HasInput)
	assert.Eq(t, 1, src.complete)

	// While a Stop hook waits it is ended first, and its reply is kept.
	src = newFakeSource()
	stop := newFakeStop()
	stop.reply = "reply"
	boom := errors.New("read failed")
	src.errs <- boom
	res, err = next(t, in, src, stop)
	assert.ErrIs(t, err, boom)
	assert.Eq(t, 1, stop.interrupted)
	assert.True(t, res.Interrupted)
	assert.Eq(t, "reply", res.Lost)
	assert.Eq(t, 0, src.complete)
}

func TestInboxTaskWakeAndStopResult(t *testing.T) {
	in := NewInbox()
	wake := make(chan struct{}, 2)
	notices := []string{"", "task done"}
	in.SetTasks(wake, func() string { s := notices[0]; notices = notices[1:]; return s }, func() bool { return true })
	assert.True(t, in.TaskPending())
	wake <- struct{}{} // the running turn already took this notice: nothing starts
	wake <- struct{}{}
	stop := newFakeStop()
	res, err := next(t, in, newFakeSource(), stop)
	assert.NoErr(t, err)
	assert.Eq(t, "task done", res.Input.Text)
	assert.Eq(t, SourceTask, res.Input.Source)
	assert.True(t, res.Input.Injected)
	assert.True(t, res.Interrupted)
	assert.Eq(t, 1, stop.interrupted)
	assert.Eq(t, NoticeTaskFinished, res.Notices[0].Kind)

	// A Stop hook that blocks supplies the next prompt, injected.
	stop = newFakeStop()
	stop.done <- hooks.Result{Response: hooks.Response{Decision: "block", Reason: "go on", Notice: "heads up"}}
	res, err = next(t, in, newFakeSource(), stop)
	assert.NoErr(t, err)
	assert.True(t, res.StopDone)
	assert.True(t, res.HasInput)
	assert.Eq(t, "go on", res.Input.Text)
	assert.Eq(t, SourceStopHook, res.Input.Source)
	assert.True(t, res.Input.Injected)
	assert.Eq(t, NoticeHookNotice, res.Notices[0].Kind)
	assert.Eq(t, "input", res.Notices[0].Args["via"])

	// A Stop hook that lets the session stop ends the wait without input.
	stop = newFakeStop()
	stop.done <- hooks.Result{}
	res, err = next(t, in, newFakeSource(), stop)
	assert.NoErr(t, err)
	assert.True(t, res.StopDone)
	assert.False(t, res.HasInput)
}

func TestInboxBeginExit(t *testing.T) {
	in := NewInbox()
	_, _, _ = in.Enqueue(queued("e-1", "queued", 0))
	wake := make(chan struct{}, 1)
	wake <- struct{}{}
	in.SetTasks(wake, func() string { return "task" }, nil)
	in.BeginExit()
	in.BeginExit() // idempotent

	// Neither the delivery nor the wake-up is returned any more ...
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	res, err := in.Next(ctx, newFakeSource(), nil)
	assert.ErrIs(t, err, context.DeadlineExceeded)
	assert.False(t, res.HasInput)
	assert.Eq(t, 1, in.Pending())

	// ... the person's input still is ...
	src := newFakeSource()
	src.lines <- Input{Text: "bye"}
	res, err = next(t, in, src, nil)
	assert.NoErr(t, err)
	assert.Eq(t, "bye", res.Input.Text)

	// ... and the queued message is settled as discarded.
	assert.Eq(t, 1, in.DiscardQueued())
}

func TestInboxBeginExitWhileWaiting(t *testing.T) {
	in := NewInbox()
	src := newFakeSource()
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		_, err := in.Next(ctx, src, nil)
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	in.BeginExit()
	// A delivery arriving after the exit began is not returned by the waiting Next.
	_, _, _ = in.Enqueue(queued("", "late", 0))
	select {
	case err := <-done:
		assert.ErrIs(t, err, context.DeadlineExceeded)
	case <-time.After(3 * time.Second):
		t.Fatal("Next did not return")
	}
	assert.Eq(t, 1, in.Pending())
}

func TestInboxBusyDecidesQueuedAnswer(t *testing.T) {
	in := NewInbox()
	queuedNow, _, _ := in.Enqueue(queued("", "idle", 0))
	assert.False(t, queuedNow) // chat was idle: the message starts a turn at once
	in.SetBusy(true)
	assert.True(t, in.Busy())
	queuedNow, _, _ = in.Enqueue(queued("", "busy", 0))
	assert.True(t, queuedNow)
}

func TestVerifyDeliveryImages(t *testing.T) {
	sessionsDir, sessionID := t.TempDir(), "sess-1"
	data := []byte("picture bytes")
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	ref := store.ImageRef(sha, "image/png")
	dir := store.SessionImagesDir(sessionsDir, sessionID)
	assert.NoErr(t, os.MkdirAll(dir, 0o700))
	assert.NoErr(t, os.WriteFile(filepath.Join(dir, filepath.Base(ref)), data, 0o600))
	good := personalprocess.ImageRef{Ref: ref, SHA256: sha, MediaType: "image/png", Width: 2, Height: 2}

	parts, err := VerifyDeliveryImages(sessionsDir, sessionID, []personalprocess.ImageRef{good})
	assert.NoErr(t, err)
	assert.Eq(t, []agentcore.ImagePart{{Ref: ref, SHA256: sha, MediaType: "image/png", Width: 2, Height: 2}}, parts)

	parts, err = VerifyDeliveryImages(t.TempDir(), sessionID, nil)
	assert.NoErr(t, err)
	assert.Nil(t, parts)

	bad := good
	bad.SHA256 = "00"
	_, err = VerifyDeliveryImages(sessionsDir, sessionID, []personalprocess.ImageRef{bad})
	assert.ErrIs(t, err, personalprocess.ErrImageRejected)

	escape := good
	escape.Ref = "../secret.png"
	_, err = VerifyDeliveryImages(sessionsDir, sessionID, []personalprocess.ImageRef{escape})
	assert.ErrIs(t, err, personalprocess.ErrImageRejected)

	missing := good
	missing.Ref = store.ImageDirName + "/nothing.png"
	_, err = VerifyDeliveryImages(sessionsDir, sessionID, []personalprocess.ImageRef{missing})
	assert.ErrIs(t, err, personalprocess.ErrImageRejected)

	_, err = VerifyDeliveryImages("", sessionID, []personalprocess.ImageRef{good})
	assert.ErrIs(t, err, personalprocess.ErrImageRejected)
}

// A completed line interrupts an open Stop wait on its own: a front end that
// sends no Activity before its lines (a web client) still cuts the wait short.
func TestInboxLineInterruptsStopWait(t *testing.T) {
	t.Run("a line without Activity", func(t *testing.T) {
		in := NewInbox()
		src := newFakeSource()
		stop := newFakeStop()
		stop.reply = "late reply"
		src.lines <- Input{Text: "typed", Mode: ModeFollowUp, Source: SourceKeyboard}
		res, err := next(t, in, src, stop)
		assert.NoErr(t, err)
		assert.Eq(t, 1, stop.interrupted)
		assert.True(t, res.Interrupted)
		assert.Eq(t, "late reply", res.Lost)
		assert.True(t, res.HasInput)
		assert.Eq(t, "typed", res.Input.Text)
		assert.False(t, res.StopDone)
	})

	t.Run("a line without a Stop wait is not an interruption", func(t *testing.T) {
		in := NewInbox()
		src := newFakeSource()
		src.lines <- Input{Text: "typed", Mode: ModeFollowUp, Source: SourceKeyboard}
		res, err := next(t, in, src, nil)
		assert.NoErr(t, err)
		assert.False(t, res.Interrupted)
		assert.Eq(t, "", res.Lost)
	})
}
