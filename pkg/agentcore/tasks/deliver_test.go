package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
)

// guard fails the test when fn does not return within 2 s (a deadlock).
func guard(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s: deadlock (no return in 2s)", what)
	}
}

// fakeReporter records what a Mailbox tells its Reporter.
type fakeReporter struct {
	mu       sync.Mutex
	notices  []string
	quiet    []string
	progress []string
}

func (f *fakeReporter) Notify(text string) {
	f.mu.Lock()
	f.notices = append(f.notices, text)
	f.mu.Unlock()
}
func (f *fakeReporter) QuietNotify(text string) {
	f.mu.Lock()
	f.quiet = append(f.quiet, text)
	f.mu.Unlock()
}
func (f *fakeReporter) Progress(text string) {
	f.mu.Lock()
	f.progress = append(f.progress, text)
	f.mu.Unlock()
}
func (f *fakeReporter) Count(string, int)    {}
func (f *fakeReporter) Label(string, string) {}
func (f *fakeReporter) Killed() bool         { return false }
func (f *fakeReporter) lastProgress() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.progress) == 0 {
		return "<none>"
	}
	return f.progress[len(f.progress)-1]
}

// mailboxTask starts a function task that attaches mb and runs until its ctx
// ends; it returns once the Reporter is attached.
func mailboxTask(t *testing.T, m *Manager, ctx context.Context, mb *Mailbox) Info {
	t.Helper()
	attached := make(chan struct{})
	info, err := m.Start(ctx, Spec{Kind: "agent", Summary: "mb", Mailbox: mb, Run: func(ctx context.Context, _ io.Writer, r Reporter) (int, error) {
		mb.Attach(r)
		close(attached)
		<-ctx.Done()
		mb.Close()
		return 0, nil
	}})
	assert.Require(t, assert.NoErr(t, err))
	<-attached
	return info
}

func TestMailboxDeliver(t *testing.T) {
	t.Run("buffers before Bind, hands over in order", func(t *testing.T) {
		mb := NewMailbox()
		for i := 1; i <= 3; i++ {
			st, err := mb.Deliver("m" + strconv.Itoa(i))
			assert.NoErr(t, err)
			assert.Eq(t, DeliverQueuedNotStarted, st)
		}
		var got []string
		refused := mb.Bind(func(text string) (DeliverState, error) { got = append(got, text); return DeliverQueued, nil })
		assert.Empty(t, refused)
		assert.Eq(t, []string{"m1", "m2", "m3"}, got)
		st, err := mb.Deliver("m4") // bound: the receiver answers
		assert.NoErr(t, err)
		assert.Eq(t, DeliverQueued, st)
		assert.Eq(t, []string{"m1", "m2", "m3", "m4"}, got)
	})
	t.Run("the 9th buffered message is ErrQueueFull", func(t *testing.T) {
		mb := NewMailbox()
		for i := 0; i < MailboxCapacity; i++ {
			_, err := mb.Deliver("x")
			assert.NoErr(t, err)
		}
		_, err := mb.Deliver("overflow")
		assert.True(t, errors.Is(err, ErrQueueFull))
	})
	t.Run("what the receiver refuses comes back from Bind", func(t *testing.T) {
		mb := NewMailbox()
		mb.Deliver("keep")
		mb.Deliver("drop")
		mb.Deliver("keep2")
		refused := mb.Bind(func(text string) (DeliverState, error) {
			if text == "drop" {
				return "", ErrQueueFull
			}
			return DeliverQueued, nil
		})
		assert.Eq(t, []string{"drop"}, refused)
	})
	t.Run("Bind racing with Deliver loses and repeats nothing", func(t *testing.T) {
		for round := 0; round < 100; round++ {
			mb := NewMailbox()
			var mu sync.Mutex
			seen := map[string]int{}
			recv := func(text string) (DeliverState, error) {
				mu.Lock()
				seen[text]++
				mu.Unlock()
				return DeliverQueued, nil
			}
			const n = MailboxCapacity
			var wg sync.WaitGroup
			wg.Add(n + 1)
			start := make(chan struct{})
			for i := 0; i < n; i++ {
				go func() {
					defer wg.Done()
					<-start
					if _, err := mb.Deliver(fmt.Sprint("m", i)); err != nil {
						t.Errorf("deliver %d: %v", i, err)
					}
				}()
			}
			go func() { defer wg.Done(); <-start; mb.Bind(recv) }()
			close(start)
			wg.Wait()
			assert.Eq(t, n, len(seen))
			for text, c := range seen {
				if c != 1 {
					t.Fatalf("round %d: %s delivered %d times", round, text, c)
				}
			}
		}
	})
	t.Run("Close returns the unbound buffer and refuses more", func(t *testing.T) {
		mb := NewMailbox()
		mb.Deliver("a")
		mb.Deliver("b")
		assert.Eq(t, []string{"a", "b"}, mb.Close())
		assert.Nil(t, mb.Close()) // repeatable, nothing left
		_, err := mb.Deliver("c")
		assert.True(t, errors.Is(err, ErrTaskClosing))
	})
	t.Run("Manager.Mailbox tells ended and no-mailbox tasks apart", func(t *testing.T) {
		m, ctx := newTestManager(t, Limits{}, nil)
		mb := NewMailbox()
		info := mailboxTask(t, m, ctx, mb)
		got, err := m.Mailbox("s1", info.ID)
		assert.NoErr(t, err)
		assert.True(t, got == mb)
		plain, err := m.Start(ctx, Spec{Kind: "watch", Run: func(ctx context.Context, _ io.Writer, _ Reporter) (int, error) { <-ctx.Done(); return 0, nil }})
		assert.NoErr(t, err)
		_, err = m.Mailbox("s1", plain.ID)
		assert.True(t, errors.Is(err, ErrNotDeliverable))
		_, err = m.Mailbox("s1", "t99")
		assert.True(t, errors.Is(err, ErrUnknownTask))
		_, _ = m.Kill("s1", info.ID)
		_, err = m.Mailbox("s1", info.ID)
		assert.True(t, errors.Is(err, ErrTaskEnded))
	})
}

func TestMailboxRequests(t *testing.T) {
	t.Run("Withdraw takes an untaken request back, not a taken one", func(t *testing.T) {
		mb := NewMailbox()
		id1, ans1 := mb.Request(ApprovalRequest{Tool: "file_write", Summary: "a.go"})
		id2, ans2 := mb.Request(ApprovalRequest{Tool: "shell_exec", Summary: "ls"})
		_, answer, done, err := mb.Take(id2)
		assert.Require(t, assert.NoErr(t, err))

		assert.False(t, mb.Withdraw(id2, AnswerTimeout)) // being asked: stays
		select {
		case <-done:
			t.Fatal("done closed by a refused Withdraw")
		case a := <-ans2:
			t.Fatalf("taken request got an answer: %+v", a)
		default:
		}
		assert.True(t, mb.Withdraw(id1, AnswerTimeout))
		assert.Eq(t, AnswerTimeout, (<-ans1).Outcome)
		assert.False(t, mb.Withdraw(id1, AnswerTimeout)) // gone
		assert.True(t, answer(ApprovalAnswer{Outcome: AnswerAllow, By: "user"}))
		assert.Eq(t, AnswerAllow, (<-ans2).Outcome)
		<-done
		assert.False(t, answer(ApprovalAnswer{Outcome: AnswerDeny})) // once only
	})
	t.Run("Take claims once; Pending lists the untaken", func(t *testing.T) {
		mb := NewMailbox()
		id1, _ := mb.Request(ApprovalRequest{Tool: "a"})
		id2, _ := mb.Request(ApprovalRequest{Tool: "b", Payload: 7})
		assert.Eq(t, 2, len(mb.Pending()))
		req, _, _, err := mb.Take(id2)
		assert.NoErr(t, err)
		assert.Eq(t, 7, req.Payload)
		assert.Eq(t, "b", req.Tool)
		_, _, _, err = mb.Take(id2)
		assert.True(t, errors.Is(err, ErrRequestUnknown))
		_, _, _, err = mb.Take("nope")
		assert.True(t, errors.Is(err, ErrRequestUnknown))
		assert.Eq(t, 1, len(mb.Pending()))
		assert.Eq(t, id1, mb.Pending()[0].ID)
	})
	t.Run("Close ends every open request", func(t *testing.T) {
		mb := NewMailbox()
		id1, ans1 := mb.Request(ApprovalRequest{Tool: "a"})
		id2, ans2 := mb.Request(ApprovalRequest{Tool: "b"})
		_, answer, done, err := mb.Take(id2)
		assert.Require(t, assert.NoErr(t, err))
		mb.Close()
		assert.Eq(t, AnswerEnded, (<-ans1).Outcome)
		assert.Eq(t, AnswerEnded, (<-ans2).Outcome)
		<-done
		assert.False(t, answer(ApprovalAnswer{Outcome: AnswerAllow})) // too late
		_, _, _, err = mb.Take(id1)
		assert.Error(t, err)
		_, _, _, err = mb.Take(id2)
		assert.Error(t, err)
		_, late := mb.Request(ApprovalRequest{Tool: "c"}) // a late request ends at once
		assert.Eq(t, AnswerEnded, (<-late).Outcome)
	})
}

func TestMailboxNotify(t *testing.T) {
	t.Run("Notify wakes a Wait as WaitUpdated, with the notice", func(t *testing.T) {
		m, ctx := newTestManager(t, Limits{}, nil)
		mb := NewMailbox()
		info := mailboxTask(t, m, ctx, mb)
		type res struct {
			info Info
			how  WaitOutcome
		}
		out := make(chan res, 1)
		go func() {
			i, how, _ := m.Wait(ctx, "s1", info.ID, 5*time.Second)
			out <- res{i, how}
		}()
		time.Sleep(50 * time.Millisecond) // let the Wait block
		mb.Notify("worker asks")
		select {
		case r := <-out:
			assert.Eq(t, WaitUpdated, r.how)
			assert.StrContains(t, r.info.Notice, "worker asks")
		case <-time.After(3 * time.Second):
			t.Fatal("Wait did not return on Notify")
		}
	})
	t.Run("progress follows the open requests and is cleared at zero", func(t *testing.T) {
		m, ctx := newTestManager(t, Limits{}, nil)
		mb := NewMailbox()
		info := mailboxTask(t, m, ctx, mb)
		progress := func() string { i, _ := m.Get("s1", info.ID); return i.Progress }
		id1, _ := mb.Request(ApprovalRequest{Tool: "a"})
		id2, _ := mb.Request(ApprovalRequest{Tool: "b"})
		assert.Eq(t, "awaiting approval (2)", progress())
		got, _ := m.Get("s1", info.ID)
		assert.Eq(t, 2, got.Approvals)
		_, answer, _, err := mb.Take(id1)
		assert.NoErr(t, err)
		assert.Eq(t, "awaiting approval (1)", progress())
		assert.True(t, answer(ApprovalAnswer{Outcome: AnswerAllow}))
		assert.True(t, mb.Withdraw(id2, AnswerTimeout))
		assert.Eq(t, "", progress())
		got, _ = m.Get("s1", info.ID)
		assert.Eq(t, 0, got.Approvals)
	})
	t.Run("progress is cleared when the mailbox closes", func(t *testing.T) {
		fr := &fakeReporter{}
		mb := NewMailbox()
		mb.Attach(fr)
		mb.Request(ApprovalRequest{Tool: "a"})
		assert.Eq(t, "awaiting approval (1)", fr.lastProgress())
		mb.Close()
		assert.Eq(t, "", fr.lastProgress())
	})
	t.Run("a task without requests never reports progress", func(t *testing.T) {
		fr := &fakeReporter{}
		mb := NewMailbox()
		mb.Attach(fr)
		mb.Close()
		assert.Empty(t, fr.progress) // a Progress call would wake a task wait
	})
	t.Run("OnNotice may call back into the manager and the mailbox", func(t *testing.T) {
		mb := NewMailbox()
		var m *Manager
		var calls int32
		var mu sync.Mutex
		m, ctx := newTestManager(t, Limits{}, func(i Info) {
			mu.Lock()
			calls++
			mu.Unlock()
			_, _ = m.Get(i.SessionID, i.ID) // t.mu, m.mu
			_ = mb.Pending()                // b.mu
		})
		info := mailboxTask(t, m, ctx, mb)
		mb.Request(ApprovalRequest{Tool: "a"})
		guard(t, "Notify with a re-entrant OnNotice", func() { mb.Notify("go") })
		guard(t, "Notify again", func() { mb.Notify("go") })
		mu.Lock()
		assert.Eq(t, int32(2), calls)
		mu.Unlock()
		_, _ = m.Kill("s1", info.ID)
	})
	t.Run("concurrent requests: the last notice lists them all", func(t *testing.T) {
		m, ctx := newTestManager(t, Limits{MaxRunning: 100}, nil)
		for round := 0; round < 100; round++ {
			mb := NewMailbox()
			info := mailboxTask(t, m, ctx, mb)
			const n = 6
			var wg sync.WaitGroup
			wg.Add(n)
			for i := 0; i < n; i++ {
				go func() {
					defer wg.Done()
					id, _ := mb.Request(ApprovalRequest{Tool: "file_write", Summary: "f" + strconv.Itoa(i)})
					// The text names only this request, as a racing caller's would.
					mb.Notify("request " + id)
				}()
			}
			wg.Wait()
			notices := m.TakeNotices("s1")
			assert.Eq(t, 1, len(notices)) // each notice replaced the one before
			for _, req := range mb.Pending() {
				assert.True(t, regexp.MustCompile(`\b`+req.ID+`\b`).MatchString(notices[0].Notice),
					"round %d: %s missing from %q", round, req.ID, notices[0].Notice)
			}
			assert.Eq(t, n, len(mb.Pending()))
			_, _ = m.Kill("s1", info.ID)
		}
	})
}

func TestQuietNotify(t *testing.T) {
	t.Run("leaves a notice without calling OnNotice, replacing the older one", func(t *testing.T) {
		var mu sync.Mutex
		var woke []string
		m, ctx := newTestManager(t, Limits{}, func(i Info) { mu.Lock(); woke = append(woke, i.Notice); mu.Unlock() })
		mb := NewMailbox()
		info := mailboxTask(t, m, ctx, mb)
		mb.Notify("loud")
		mb.QuietNotify("quiet 1")
		mb.QuietNotify("quiet 2")
		mu.Lock()
		assert.Eq(t, []string{"loud"}, woke) // only Notify called OnNotice
		mu.Unlock()
		notices := m.TakeNotices("s1")
		assert.Eq(t, 1, len(notices))
		assert.Eq(t, "quiet 2", notices[0].Notice)
		assert.Eq(t, info.ID, notices[0].ID)
	})
	t.Run("an empty text leaves nothing", func(t *testing.T) {
		m, ctx := newTestManager(t, Limits{}, nil)
		mb := NewMailbox()
		mailboxTask(t, m, ctx, mb)
		mb.QuietNotify("")
		assert.Empty(t, m.TakeNotices("s1"))
	})
}
