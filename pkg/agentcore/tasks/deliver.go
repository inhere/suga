package tasks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// MailboxCapacity is how many messages Deliver buffers before the receiver is
// bound (= personal.steerCapacity, the receiver's own inbox size).
const MailboxCapacity = 8

// DeliverState is how a delivered message was taken.
type DeliverState string

const (
	// DeliverQueuedNotStarted: held, the receiver has not started its first step.
	DeliverQueuedNotStarted DeliverState = "queued_not_started"
	// DeliverQueued: in the receiver's inbox; it reaches the next request.
	DeliverQueued DeliverState = "queued"
)

var (
	// ErrNotDeliverable: the task has no mailbox (a command, a watch, a hook).
	ErrNotDeliverable = errors.New("task cannot take messages")
	// ErrTaskEnded: the task has ended.
	ErrTaskEnded = errors.New("task has ended")
	// ErrTaskClosing: the task is wrapping up and takes nothing more.
	ErrTaskClosing = errors.New("task is closing")
	// ErrQueueFull: the buffer (or the receiver's inbox) is full.
	ErrQueueFull = errors.New("message queue is full")
	// ErrRequestUnknown: no such open request (never filed, taken, answered or withdrawn).
	ErrRequestUnknown = errors.New("unknown approval request")
)

// Outcomes of an ApprovalAnswer.
const (
	AnswerAllow   = "allow"
	AnswerDeny    = "deny"
	AnswerTimeout = "timeout"
	AnswerEnded   = "ended" // the task ended before an answer
)

// ApprovalRequest is a question a running function task files for a person to
// answer (a worker sub-agent's tool call that needs approval). Payload is the
// owner's own data, stored and handed back untouched.
type ApprovalRequest struct {
	ID, Tool, Summary string
	Payload           any
	Created           time.Time
}

// ApprovalAnswer closes a request. Outcome is one of the Answer* values.
type ApprovalAnswer struct{ Outcome, By, Reason string }

// reqEntry is a filed request and its answer channel.
type reqEntry struct {
	req      ApprovalRequest
	answer   chan ApprovalAnswer // capacity 1: the single answer never blocks
	done     chan struct{}       // closed when the request is resolved
	taken    bool
	resolved bool
}

// Mailbox is the channel of one function task: messages from the session in
// (Deliver), approval requests out (Request / Take), and the task's Reporter.
//
// Locks: mu guards the fields and is never held while calling the Reporter
// (the Reporter takes the task's mutex, and a task-side path takes that mutex
// before mu: calling it under mu would invert the order). notifyMu serializes
// the Reporter calls instead, so notices and progress go out in the order the
// state changed; the order is notifyMu -> mu (state read, then released) ->
// Reporter, and notifyMu is never taken inside a Reporter callback.
type Mailbox struct {
	notifyMu sync.Mutex
	mu       sync.Mutex
	r        Reporter
	deliver  func(text string) (DeliverState, error)
	buf      []string
	ended    bool
	reqs     map[string]*reqEntry
	order    []string
	seq      int
	// pending counts the requests nobody has taken yet; read without mu by
	// the task snapshot (Info.Approvals).
	pending atomic.Int32
	// shown is the count last set as progress; guarded by notifyMu. A refresh
	// that would not change it sets nothing: every Progress call wakes a Wait,
	// and a task that never filed a request must not do that.
	shown int
}

// NewMailbox returns an open mailbox with no receiver and no Reporter.
func NewMailbox() *Mailbox { return &Mailbox{reqs: map[string]*reqEntry{}} }

// Attach gives the mailbox the task's Reporter (call it first in the task's
// function); without one Notify and Progress do nothing.
func (b *Mailbox) Attach(r Reporter) {
	b.mu.Lock()
	b.r = r
	b.mu.Unlock()
}

// reporter reads the attached Reporter.
func (b *Mailbox) reporter() Reporter {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.r
}

// Notify leaves text as a notice of the task (Reporter.Notify), then sets the
// progress to the open request count. The notice lists every request still
// waiting: a request the text does not name is appended, so concurrent
// requests cannot leave a notice that misses one (a newer notice replaces the
// older, so the last one must hold the whole set).
func (b *Mailbox) Notify(text string) {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	b.mu.Lock()
	r := b.r
	text = b.withPendingLocked(text)
	b.mu.Unlock()
	if r == nil {
		return
	}
	r.Notify(text)
	b.progressLocked(r, true) // the update wakes a Wait on the task
}

// QuietNotify leaves a notice that does not wake the host (Reporter.QuietNotify).
func (b *Mailbox) QuietNotify(text string) {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if r := b.reporter(); r != nil {
		r.QuietNotify(text)
	}
}

// withPendingLocked appends a line for each untaken request text does not name.
func (b *Mailbox) withPendingLocked(text string) string {
	for _, id := range b.order {
		e := b.reqs[id]
		if e == nil || e.taken || namesID(text, e.req.ID) {
			continue
		}
		text += fmt.Sprintf("\n- request %s: %s %s", e.req.ID, e.req.Tool, e.req.Summary)
	}
	return text
}

// namesID reports whether text names id as a whole word (r1 is not in "r10").
func namesID(text, id string) bool {
	for rest := text; ; {
		i := strings.Index(rest, id)
		if i < 0 {
			return false
		}
		before := i == 0 || !isIDChar(rest[i-1])
		after := i+len(id) == len(rest) || !isIDChar(rest[i+len(id)])
		if before && after {
			return true
		}
		rest = rest[i+1:]
	}
}

func isIDChar(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// refreshProgress sets the progress to the open request count (empty at zero),
// in notifyMu like the notices so the two keep one order.
func (b *Mailbox) refreshProgress() {
	b.notifyMu.Lock()
	defer b.notifyMu.Unlock()
	if r := b.reporter(); r != nil {
		b.progressLocked(r, false)
	}
}

// progressLocked needs notifyMu; force sets it even when the count is as shown.
func (b *Mailbox) progressLocked(r Reporter, force bool) {
	n := int(b.pending.Load())
	if n == b.shown && !force {
		return
	}
	b.shown = n
	if n > 0 {
		r.Progress("awaiting approval (" + strconv.Itoa(n) + ")")
	} else {
		r.Progress("")
	}
}

// Deliver hands a message to the task. Before Bind it is buffered (up to
// MailboxCapacity, then ErrQueueFull) and the state is DeliverQueuedNotStarted;
// after Bind the receiver decides. After Close: ErrTaskClosing.
func (b *Mailbox) Deliver(text string) (DeliverState, error) {
	b.mu.Lock()
	if b.ended {
		b.mu.Unlock()
		return "", ErrTaskClosing
	}
	if fn := b.deliver; fn != nil {
		b.mu.Unlock()
		return fn(text)
	}
	defer b.mu.Unlock()
	if len(b.buf) >= MailboxCapacity {
		return "", ErrQueueFull
	}
	b.buf = append(b.buf, text)
	return DeliverQueuedNotStarted, nil
}

// Bind sets the receiver and hands it the buffered messages in order; the ones
// it refuses are returned. The hand-off and the switch to direct delivery
// happen under one lock hold: a Deliver racing with Bind either lands in the
// buffer (handed over here) or goes straight to fn after the buffer, never both
// and never neither.
func (b *Mailbox) Bind(fn func(text string) (DeliverState, error)) (refused []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ended || fn == nil {
		return nil
	}
	for _, text := range b.buf {
		if _, err := fn(text); err != nil {
			refused = append(refused, text)
		}
	}
	b.buf = nil
	b.deliver = fn
	return refused
}

// Close ends the mailbox: every open request is answered AnswerEnded (taken
// ones too, their done channel closes), later Deliver calls fail with
// ErrTaskClosing, and the messages never handed to a receiver are returned.
// Calling it again returns nil.
func (b *Mailbox) Close() []string {
	b.mu.Lock()
	b.ended = true
	for _, id := range b.order {
		if e := b.reqs[id]; e != nil {
			resolveLocked(e, ApprovalAnswer{Outcome: AnswerEnded, By: "system"})
		}
	}
	b.reqs, b.order = map[string]*reqEntry{}, nil
	b.pending.Store(0)
	left := b.buf
	b.buf = nil
	b.mu.Unlock()
	b.refreshProgress()
	return left
}

// resolveLocked answers e once and closes done.
func resolveLocked(e *reqEntry, a ApprovalAnswer) {
	if e.resolved {
		return
	}
	e.resolved = true
	e.answer <- a
	close(e.done)
}

// Request files a request and returns its id (set when req.ID is empty) and
// the channel its single answer arrives on. On an ended mailbox the answer is
// AnswerEnded at once.
func (b *Mailbox) Request(req ApprovalRequest) (id string, answer <-chan ApprovalAnswer) {
	b.mu.Lock()
	b.seq++
	if req.ID == "" {
		req.ID = "r" + strconv.Itoa(b.seq)
	}
	if req.Created.IsZero() {
		req.Created = time.Now()
	}
	e := &reqEntry{req: req, answer: make(chan ApprovalAnswer, 1), done: make(chan struct{})}
	if b.ended {
		resolveLocked(e, ApprovalAnswer{Outcome: AnswerEnded, By: "system"})
		b.mu.Unlock()
		return req.ID, e.answer
	}
	b.reqs[req.ID] = e
	b.order = append(b.order, req.ID)
	b.pending.Add(1)
	b.mu.Unlock()
	b.refreshProgress()
	return req.ID, e.answer
}

// Take claims an open request for answering: its content, a function that
// delivers the answer (false when the request was resolved meanwhile, e.g. by
// Close), and a channel closed when it is resolved. A request can be taken
// once; a taken request is no longer pending nor withdrawable.
func (b *Mailbox) Take(id string) (ApprovalRequest, func(ApprovalAnswer) bool, <-chan struct{}, error) {
	b.mu.Lock()
	e := b.reqs[id]
	if e == nil || e.taken {
		ended := b.ended
		b.mu.Unlock()
		if ended {
			return ApprovalRequest{}, nil, nil, fmt.Errorf("%w %q", ErrTaskEnded, id)
		}
		return ApprovalRequest{}, nil, nil, fmt.Errorf("%w %q", ErrRequestUnknown, id)
	}
	e.taken = true
	b.pending.Add(-1)
	b.mu.Unlock()
	b.refreshProgress()
	answer := func(a ApprovalAnswer) bool {
		b.mu.Lock()
		if e.resolved {
			b.mu.Unlock()
			return false
		}
		resolveLocked(e, a)
		delete(b.reqs, id)
		b.mu.Unlock()
		b.refreshProgress()
		return true
	}
	return e.req, answer, e.done, nil
}

// Withdraw removes a request nobody has taken yet, answering it with outcome
// (By "system"), and reports true. A taken request stays (false): someone is
// asking it, its answer is still coming.
func (b *Mailbox) Withdraw(id, outcome string) bool {
	b.mu.Lock()
	e := b.reqs[id]
	if e == nil || e.taken {
		b.mu.Unlock()
		return false
	}
	resolveLocked(e, ApprovalAnswer{Outcome: outcome, By: "system"})
	delete(b.reqs, id)
	b.pending.Add(-1)
	b.mu.Unlock()
	b.refreshProgress()
	return true
}

// Pending lists the requests nobody has taken yet, oldest first.
func (b *Mailbox) Pending() []ApprovalRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []ApprovalRequest
	for _, id := range b.order {
		if e := b.reqs[id]; e != nil && !e.taken {
			out = append(out, e.req)
		}
	}
	return out
}

// Mailbox returns the mailbox of one of the session's running tasks:
// ErrUnknownTask, ErrTaskEnded (it has ended) or ErrNotDeliverable (it has no
// mailbox).
func (m *Manager) Mailbox(sessionID, id string) (*Mailbox, error) {
	t, err := m.get(sessionID, id)
	if err != nil {
		return nil, err
	}
	if t.mailbox == nil {
		return nil, fmt.Errorf("%w: %s", ErrNotDeliverable, id)
	}
	if t.status() != Running {
		return nil, fmt.Errorf("%w: %s", ErrTaskEnded, id)
	}
	return t.mailbox, nil
}
