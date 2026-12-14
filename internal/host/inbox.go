package host

import (
	"context"
	"strings"
	"sync"

	"github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/pkg/agentcore"
)

// deliveryMergeLimit caps how many queued messages one turn carries (the design's
// "至多 10 条"): the one taken first plus the ones drained behind it.
const deliveryMergeLimit = 10

// StopWait is a Stop hook wait the Inbox may cut short: Done delivers the
// hook's result, Interrupt ends the wait and returns a reply that had already
// been received but not consumed (so the caller can still deliver it).
type StopWait interface {
	Done() <-chan hooks.Result
	Interrupt() string
}

// NextResult is what Inbox.Next hands back: the merged input to run (HasInput),
// or the end of a Stop hook wait (StopDone; with HasInput when the hook supplied
// the next prompt).
type NextResult struct {
	Input    Input
	HasInput bool
	StopDone bool
	// Interrupted reports that typing or a delivery cut a Stop wait short.
	Interrupted bool
	// Lost is the reply Interrupt returned, which the caller must still deliver.
	Lost string
	// Notices are the notifications that belong to this result, in the order the
	// front end shows them.
	Notices []Notice
	// Batch is the queue deliveries the input carries (one, or a merged batch of
	// up to deliveryMergeLimit): each of them gets its receipt when the turn ends
	// (Inbox.Settle).
	Batch []Queued
}

// Inbox merges what can start a turn - the person's input, delivered messages,
// background task wake-ups, the end of a Stop hook wait - and keeps the state
// table of the delivered messages. It has its own lock.
type Inbox struct {
	mu      sync.Mutex
	busy    bool
	closed  bool // set by DiscardQueued/Close: deliveries are refused afterwards (guarded by mu)
	exiting bool
	exit    chan struct{}

	// queueWhenIdle: nothing starts a turn on its own (a front end that only runs
	// a turn when its client asks for one), so a delivery to an idle session is
	// queued as well (guarded by mu).
	queueWhenIdle bool

	deliveries chan Queued
	// deliverySeen and deliveryStates are the message IDs this process took (design
	// session-message-delivery D2/D3): an ID here is not queued twice, and its state
	// is what a status query answers. deliveryOrder is the insertion order, so the
	// oldest ID is the one dropped at maxDeliveryStates. All guarded by mu.
	deliverySeen   map[string]struct{}
	deliveryStates map[string]string
	deliveryOrder  []string
	// deliveryWaiters are the duplicates of a message ID waiting for its fate.
	deliveryWaiters map[string][]chan error
	// taskWake signals a background task end (tasks.wake_on_exit); nil when
	// off. taskNotice takes the pending notices as the text of an injected
	// turn ("" when the running turn already took them).
	taskWake   <-chan struct{}
	taskNotice func() string
	// taskPending reports a task notice waiting without taking it (the go chain's
	// exit); set only with taskWake, since without wake_on_exit chat starts no
	// turn for a notice.
	taskPending func() bool
	// onChange tells the session its queue or task state changed (guarded by mu;
	// called without it).
	onChange func()
}

// NewInbox returns an empty Inbox.
func NewInbox() *Inbox {
	return &Inbox{deliveries: make(chan Queued, 8), exit: make(chan struct{})}
}

// SetOnChange sets the function the Inbox calls, with no lock held, after the
// queue changed (a delivery was queued, taken, held or discarded) or a task end
// woke it; the session sends its State from it.
func (i *Inbox) SetOnChange(fn func()) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.onChange = fn
}

// changed calls the onChange function; the caller holds no lock.
func (i *Inbox) changed() {
	i.mu.Lock()
	fn := i.onChange
	i.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// SetTasks wires the background task wake-up (see the fields of Inbox).
func (i *Inbox) SetTasks(wake <-chan struct{}, notice func() string, pending func() bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.taskWake, i.taskNotice, i.taskPending = wake, notice, pending
}

// TaskPending reports a task notice waiting without taking it; false when chat
// starts no turn for a notice.
func (i *Inbox) TaskPending() bool {
	i.mu.Lock()
	pending := i.taskPending
	i.mu.Unlock()
	return pending != nil && pending()
}

// SetBusy marks a turn start/end.
func (i *Inbox) SetBusy(busy bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.busy = busy
}

// SetQueueWhenIdle says that no turn starts by itself in this session: a message
// delivered while it is idle is queued (for the next turn its front end runs) and
// acknowledged as such, instead of being taken as the start of a turn right away.
func (i *Inbox) SetQueueWhenIdle(queue bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.queueWhenIdle = queue
}

// Busy reports whether a turn is running right now.
func (i *Inbox) Busy() bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.busy
}

// Close refuses further deliveries without touching what is queued.
func (i *Inbox) Close() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
}

// BeginExit starts the exit: from now on Next returns neither deliveries nor
// task wake-ups (what is still queued is left for DiscardQueued to settle).
func (i *Inbox) BeginExit() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.exiting {
		return
	}
	i.exiting = true
	close(i.exit)
}

// sources are the channels Next waits on besides the front end's input: nil
// ones for what the exit has switched off.
func (i *Inbox) sources() (wake <-chan struct{}, deliveries <-chan Queued, exit <-chan struct{}) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.exiting {
		return nil, nil, nil
	}
	return i.taskWake, i.deliveries, i.exit
}

// interrupt ends the Stop wait, if any, and keeps the reply it returns.
func (r *NextResult) interrupt(stop StopWait) {
	if stop != nil {
		r.Lost = stop.Interrupt()
	}
	r.Interrupted = true
}

// Next waits for the next input: a line the person completed, a delivered
// message, a background task wake-up, or the end of the Stop hook wait. The
// prompt (and anything else drawn on the terminal) is the front end's, before
// and after the call; src.Activity() cuts the Stop wait short.
//
// Two selects, as before: the first prefers what is already there (the person's
// input, a delivery, a wake-up, chosen among the ready ones by Go's select) over
// the Stop result, the second blocks on all of them.
func (i *Inbox) Next(ctx context.Context, src InputSource, stop StopWait) (NextResult, error) {
	var res NextResult
	var stopDone <-chan hooks.Result
	if stop != nil {
		stopDone = stop.Done()
	}
	for {
		wake, deliveries, exit := i.sources()
		// Prefer a byte already observed by the reader over a simultaneous Stop result.
		select {
		case in := <-src.Lines():
			// A completed line also ends a Stop wait that is still open, so a front
			// end that sends no Activity before its lines (a web client) interrupts
			// it as well; the chat's keys always arrive as Activity first, which has
			// already ended the wait (stop is nil by now), so nothing changes there.
			if stop != nil {
				res.interrupt(stop)
			}
			return i.line(src, res, in), nil
		case <-src.Activity():
			res.interrupt(stop)
			src.AckActivity()
			stop, stopDone = nil, nil
			continue
		case err := <-src.Errors():
			return i.keyboardError(src, res, stop, err)
		case <-wake:
			if done, ok := i.taskWoke(&res, stop); ok {
				return done, nil
			}
			continue
		case delivery := <-deliveries:
			out := i.delivered(&res, stop, delivery)
			i.changed()
			return out, nil
		default:
		}
		select {
		case in := <-src.Lines():
			// A completed line also ends a Stop wait that is still open, so a front
			// end that sends no Activity before its lines (a web client) interrupts
			// it as well; the chat's keys always arrive as Activity first, which has
			// already ended the wait (stop is nil by now), so nothing changes there.
			if stop != nil {
				res.interrupt(stop)
			}
			return i.line(src, res, in), nil
		case <-src.Activity():
			res.interrupt(stop)
			src.AckActivity()
			stop, stopDone = nil, nil
			continue
		case err := <-src.Errors():
			return i.keyboardError(src, res, stop, err)
		case result, ok := <-stopDone:
			if ok && result.Response.Notice != "" {
				res.Notices = append(res.Notices, Notice{Kind: NoticeHookNotice, Args: map[string]any{"text": result.Response.Notice, "via": "input"}})
			}
			res.StopDone = true
			if !ok || result.Err != nil || result.Response.Decision != "block" || result.Response.Reason == "" {
				return res, nil
			}
			res.Input = Input{Text: result.Response.Reason, Mode: ModeFollowUp, Source: SourceStopHook, Injected: true}
			res.HasInput = true
			return res, nil
		case <-wake:
			if done, ok := i.taskWoke(&res, stop); ok {
				return done, nil
			}
			continue
		case delivery := <-deliveries:
			out := i.delivered(&res, stop, delivery)
			i.changed()
			return out, nil
		case <-exit:
			// The exit began while waiting: look again, without deliveries or wake-ups.
			continue
		case <-ctx.Done():
			return res, ctx.Err()
		}
	}
}

// TakeQueued takes the deliveries waiting in the queue, without blocking, for a
// turn the front end starts itself: up to deliveryMergeLimit of them merge into
// one input exactly as Next merges them (ok=false: nothing waits, or the exit
// has begun).
func (i *Inbox) TakeQueued() (res NextResult, ok bool) {
	_, deliveries, _ := i.sources()
	select {
	case first := <-deliveries:
		i.takeDelivery(&res, first)
		i.changed()
		return res, true
	default:
		return res, false
	}
}

// line is a line the person completed.
func (i *Inbox) line(src InputSource, res NextResult, in Input) NextResult {
	src.CompleteLine()
	res.Input, res.HasInput = in, true
	return res
}

// keyboardError is a keyboard read error. While a Stop hook is waiting it ends
// the wait: the read that produced the error is over (the front end's reader
// returns after delivering it), so no read is in flight any more and reporting
// "again" would wait for an event nobody produces. The error goes to the
// front end instead, which ends chat on the EOF of an input that ended while a
// Stop hook was still waiting (a pipe at its end, a closed stdin: suga-b8ag),
// asks to leave on Ctrl-C and reports any other error.
func (i *Inbox) keyboardError(src InputSource, res NextResult, stop StopWait, err error) (NextResult, error) {
	if stop != nil {
		res.interrupt(stop)
		return res, err
	}
	src.CompleteLine()
	return res, err
}

// taskWoke handles a background task end while the host waits: its notice
// starts a turn. ok=false when the running turn already took the notice.
func (i *Inbox) taskWoke(res *NextResult, stop StopWait) (NextResult, bool) {
	i.mu.Lock()
	notice := i.taskNotice
	i.mu.Unlock()
	text := ""
	if notice != nil {
		text = notice()
	}
	// A task ended (the wake-up): the running count changed whether or not its
	// notice is still there to start a turn.
	i.changed()
	if text == "" {
		return NextResult{}, false
	}
	if stop != nil {
		res.interrupt(stop)
	}
	res.Notices = append(res.Notices, Notice{Kind: NoticeTaskFinished, Args: map[string]any{"text": text}})
	res.Input = Input{Text: text, Mode: ModeFollowUp, Source: SourceTask, Injected: true}
	res.HasInput = true
	return *res, true
}

// delivered turns the delivery just taken off the queue into a result.
func (i *Inbox) delivered(res *NextResult, stop StopWait, first Queued) NextResult {
	if stop != nil {
		res.interrupt(stop)
	}
	// The messages queued behind it merge into this turn.
	i.takeDelivery(res, first)
	return *res
}

// takeDelivery turns the delivery just taken off the queue, plus up to
// deliveryMergeLimit-1 messages queued behind it, into one turn's input (design D3).
// Each line keeps its own source label, the pictures ride together and the turn runs
// at the deepest hop depth of the batch.
func (i *Inbox) takeDelivery(res *NextResult, first Queued) {
	batch := []Queued{first}
	lines := []string{first.Line}
	images := append([]agentcore.ImagePart(nil), first.Images...)
	hops := first.Hops
drain:
	for len(batch) < deliveryMergeLimit {
		select {
		case next := <-i.deliveries:
			batch = append(batch, next)
			lines = append(lines, next.Line)
			images = append(images, next.Images...)
			if next.Hops > hops {
				hops = next.Hops
			}
		default:
			break drain
		}
	}
	deliveries := make([]Delivery, 0, len(batch))
	for _, delivery := range batch {
		// A --wait sender learns now that its message starts a turn; a
		// --wait-processed one waits for the turn's own end instead
		// (Inbox.Settle).
		delivery.Taken()
		res.Notices = append(res.Notices, Notice{Kind: NoticeDeliveryArrived, Args: map[string]any{"text": delivery.Line}})
		deliveries = append(deliveries, Delivery{ID: delivery.ID, From: delivery.From})
	}
	res.Input = Input{Text: strings.Join(lines, "\n"), Images: images, Mode: ModeFollowUp, Source: SourceSend,
		Injected: first.Injected, Hops: hops, Deliveries: deliveries}
	res.HasInput = true
	res.Batch = batch
}
