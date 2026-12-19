package web

import (
	"errors"
	"io"
	"sync"

	"github.com/inhere/suga/internal/host"
)

// maxQueued is the most unrun messages one web session holds: the lines waiting
// in the InputSource plus the follow-ups queued during a turn (design: 20 in
// total).
const maxQueued = 20

var (
	// errQueueFull maps to 429 queue_full.
	errQueueFull = errors.New("input queue is full")
	// errInputBusy maps to 409 input_busy: the previous input is being wrapped up.
	errInputBusy = errors.New("the previous input is still being handled")
	// errHostChanged maps to 409 host_changed: the session is leaving, was taken
	// over or is being released, so the input was not taken.
	errHostChanged = errors.New("the session is not hosted here any more")
)

// inputQueue is the queue state of one web session: the lines the HTTP side
// pushed for the host to read (the InputSource part) and the follow-ups queued
// during a turn (the LoopFront part). Both live under the one leaf lock mu (qMu
// of the design): the lock order is the input lock of loopFront first, mu last,
// and nothing is called while mu is held (the forwarder sends on Lines and the
// session is notified with the lock released).
type inputQueue struct {
	mu        sync.Mutex
	lines     []host.Input
	inflight  bool // the forwarder holds one line it has not handed over yet
	followUps []*host.TurnRequest
	closed    bool

	wake chan struct{} // cap 1: the forwarder has something to take
	out  chan host.Input
	errs chan error
	quit chan struct{}
	// done is signalled by CompleteLine once the host has taken the line
	// the forwarder handed over; the forwarder waits for it before handing
	// the next line, so an in-flight line clears exactly when it is read.
	done chan struct{}
	// stopped is closed when the forwarder goroutine has ended.
	stopped chan struct{}
	once    sync.Once
	act     chan struct{} // never signalled: a web page has no first keystroke
	// notify tells the session the queue length changed; called without mu.
	notify func()
}

func newInputQueue(notify func()) *inputQueue {
	q := &inputQueue{
		wake:    make(chan struct{}, 1),
		out:     make(chan host.Input),
		errs:    make(chan error, 1),
		quit:    make(chan struct{}),
		done:    make(chan struct{}, 1),
		stopped: make(chan struct{}),
		act:     make(chan struct{}),
		notify:  notify,
	}
	go q.forward()
	return q
}

// webInput is the host.InputSource view of the queue.
type webInput struct{ q *inputQueue }

var _ host.InputSource = webInput{}

func (w webInput) Lines() <-chan host.Input  { return w.q.out }
func (w webInput) Activity() <-chan struct{} { return w.q.act }
func (w webInput) Errors() <-chan error      { return w.q.errs }
func (w webInput) AckActivity()              {}
func (w webInput) CompleteLine()             { w.q.completeLine() }

// tell notifies the session of a queue change (never with mu held).
func (q *inputQueue) tell() {
	if q.notify != nil {
		q.notify()
	}
}

// completeLine marks the line the host just took as read: the count drops
// before the next line can be handed over.
func (q *inputQueue) completeLine() {
	q.mu.Lock()
	if !q.inflight {
		q.mu.Unlock()
		return
	}
	q.inflight = false
	q.mu.Unlock()
	q.tell()
	select {
	case q.done <- struct{}{}:
	default:
	}
}

// countLocked is every unrun queued message: the unread lines (queued plus the
// one in the forwarder's hand) and the follow-ups.
func (q *inputQueue) countLocked() int {
	n := len(q.lines) + len(q.followUps)
	if q.inflight {
		n++
	}
	return n
}

func (q *inputQueue) count() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.countLocked()
}

// push queues a line for the host to read; it never blocks.
func (q *inputQueue) push(in host.Input) error {
	q.mu.Lock()
	switch {
	case q.closed:
		q.mu.Unlock()
		return errHostChanged
	case q.countLocked() >= maxQueued:
		q.mu.Unlock()
		return errQueueFull
	}
	q.lines = append(q.lines, in)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
	q.tell()
	return nil
}

// pushFollowUp queues a follow-up of the running turn.
func (q *inputQueue) pushFollowUp(req *host.TurnRequest) error {
	q.mu.Lock()
	switch {
	case q.closed:
		q.mu.Unlock()
		return errHostChanged
	case q.countLocked() >= maxQueued:
		q.mu.Unlock()
		return errQueueFull
	}
	q.followUps = append(q.followUps, req)
	q.mu.Unlock()
	q.tell()
	return nil
}

// takeFollowUp is LoopFront.TakeFollowUp: the oldest queued follow-up.
func (q *inputQueue) takeFollowUp() (*host.TurnRequest, bool) {
	q.mu.Lock()
	if len(q.followUps) == 0 {
		q.mu.Unlock()
		return nil, false
	}
	req := q.followUps[0]
	q.followUps = q.followUps[1:]
	q.mu.Unlock()
	q.tell()
	return req, true
}

// forward hands the queued lines to the host one at a time. It blocks on the
// host's read without holding mu, waits for CompleteLine before handing the
// next line, and ends with close.
func (q *inputQueue) forward() {
	defer close(q.stopped)
	for {
		select {
		case <-q.wake:
		case <-q.quit:
			return
		}
		for {
			q.mu.Lock()
			if len(q.lines) == 0 {
				q.mu.Unlock()
				break
			}
			in := q.lines[0]
			q.lines = q.lines[1:]
			q.inflight = true
			q.mu.Unlock()
			if !q.hand(in) {
				return
			}
		}
	}
}

// hand sends one line to the host and waits until CompleteLine marks it read;
// false means the queue closed and the forwarder must stop.
func (q *inputQueue) hand(in host.Input) bool {
	select {
	case q.out <- in:
		select {
		case <-q.done:
			return true
		case <-q.quit:
			q.mu.Lock()
			q.inflight = false
			q.mu.Unlock()
			return false
		}
	case <-q.quit:
		q.mu.Lock()
		q.inflight = false
		q.mu.Unlock()
		return false
	}
}

// close stops the queue: later pushes fail, the forwarder ends and the host
// reading it gets io.EOF (the only error a web source reports). Idempotent.
func (q *inputQueue) close() {
	q.once.Do(func() {
		q.mu.Lock()
		q.closed = true
		q.mu.Unlock()
		close(q.quit)
		select {
		case q.errs <- io.EOF:
		default:
		}
	})
}
