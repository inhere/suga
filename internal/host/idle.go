package host

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore/schedule"
)

// idleTaskName names the idle consolidation task (scheduler events, trace).
const idleTaskName = "idle-consolidate"

// Idle is the idle consolidation (design "空闲整理（chat）",
// D5/D6): an Idle task fires idle_after after the last activity and, when the
// last request's context reached idle_min_ratio of the segment threshold,
// starts a new segment in the background (reason idle).
//
// Timing: input, deliveries and :compact Touch it; a turn Pauses it from its
// start until its Stop hook went out, so a turn longer than idle_after never
// triggers it and the quiet time counts from the turn end. A Run or Compact
// arriving while it runs preempts it through the session gate (the runner
// cancels it before its commit point and waits), so chat itself only has to
// keep its status lines tidy.
//
// A nil *Idle (idle_after 0) is valid and does nothing.
type Idle struct {
	runner   *personal.Runner
	sid      string
	minRatio float64
	frontend Frontend
	// onEvent, when set, sees each scheduler event synchronously (tests).
	onEvent func(schedule.Event)
	sched   schedule.Scheduler
	task    schedule.Handle
	// lastInput is the input tokens of the last request (RunResult.LastInputTokens);
	// reset to 0 after a segment break, so only a new turn re-arms the check.
	lastInput atomic.Int64
	// withHold adds the session's lock-hold credential to the scheduler's context
	// (nil: the session holds no lock). The scheduler's context does not derive
	// from the session's, so without it the consolidation would wait for the very
	// lock its own session holds.
	withHold atomic.Pointer[func(context.Context) context.Context]

	// Scheduler events are written by one background goroutine, in order:
	// Touch/Pause/Resume run on the chat loop between a turn and the next
	// prompt, which must not wait for the database.
	eventsMu     sync.Mutex
	eventsClosed bool
	events       chan schedule.Event
	eventsDone   chan struct{}
}

// idleEventBuffer bounds the pending scheduler events; beyond it they are
// dropped (events are best-effort).
const idleEventBuffer = 256

// NewIdle registers the idle task; nil when after <= 0.
// extra scheduler options come first, so the observer here always wins
// (tests pass a fake clock only, and onEvent to see events synchronously).
func NewIdle(runner *personal.Runner, sid string, after time.Duration, minRatio float64,
	frontend Frontend, extra []schedule.Option, onEvent func(schedule.Event)) *Idle {
	if after <= 0 || sid == "" || runner == nil {
		return nil
	}
	if frontend == nil {
		frontend = discardFrontend{}
	}
	c := &Idle{runner: runner, sid: sid, minRatio: minRatio, frontend: frontend, onEvent: onEvent,
		events: make(chan schedule.Event, idleEventBuffer), eventsDone: make(chan struct{})}
	go c.writeEvents()
	opts := append(append([]schedule.Option(nil), extra...), schedule.WithObserver(c.observe))
	c.sched = schedule.New(opts...)
	c.task = c.sched.Idle(idleTaskName, after, c.run)
	return c
}

// SetContext sets how the consolidation's context gets the session's hold
// credential (see Session.Context); nil for none. The scheduler is already
// registered when it is set, so the value is stored atomically for run to load.
func (c *Idle) SetContext(withHold func(context.Context) context.Context) {
	if c != nil && withHold != nil {
		c.withHold.Store(&withHold)
	}
}

// Touch records activity (keyboard input, a delivery, :compact): the quiet
// time starts again.
func (c *Idle) Touch() {
	if c != nil {
		c.sched.Touch()
	}
}

// Pause stops the clock while a turn or :compact runs.
func (c *Idle) Pause() {
	if c != nil {
		c.task.Pause()
	}
}

// Resume restarts the clock from now (the end of a turn or :compact).
func (c *Idle) Resume() {
	if c != nil {
		c.task.Resume()
	}
}

// EndTurn remembers the turn's context size and restarts the clock; call it
// after the Stop hook went out, right before waiting for input.
func (c *Idle) EndTurn(result personal.RunResult) {
	if c == nil {
		return
	}
	if result.LastInputTokens > 0 {
		c.lastInput.Store(int64(result.LastInputTokens))
	}
	c.task.Resume()
}

// Compacted notes a segment break by :compact: the old context size no
// longer applies.
func (c *Idle) Compacted() {
	if c != nil {
		c.lastInput.Store(0)
	}
}

// Close cancels the task, waits for a running consolidation to stop and
// flushes the pending scheduler events.
func (c *Idle) Close() {
	if c == nil {
		return
	}
	_ = c.sched.Close()
	c.eventsMu.Lock()
	if !c.eventsClosed {
		c.eventsClosed = true
		close(c.events)
	}
	c.eventsMu.Unlock()
	<-c.eventsDone
}

// run is the Idle task. Its error goes to the scheduler event only.
func (c *Idle) run(ctx context.Context) error {
	threshold := c.runner.ContextThreshold()
	// Below idle_min_ratio of the threshold the segment is cheap to keep.
	if threshold <= 0 || float64(c.lastInput.Load()) < c.minRatio*float64(threshold) {
		return nil
	}
	front := c.frontend
	front.Notice(Notice{Kind: NoticeIdleStatus, Args: map[string]any{"state": "running"}})
	if withHold := c.withHold.Load(); withHold != nil {
		ctx = (*withHold)(ctx)
	}
	out, err := c.runner.ConsolidateIdle(ctx, c.sid)
	switch {
	case err == nil:
		c.lastInput.Store(0)
		front.Notice(Notice{Kind: NoticeIdleStatus, Args: map[string]any{"state": "done", "before": int(out.TokensBefore), "after": int(out.TokensAfter)}})
	case idleQuiet(err):
		// A turn, :compact or exit took over, or there was nothing to do:
		// stay quiet, the scheduler event records it.
	default:
		front.Notice(Notice{Kind: NoticeIdleStatus, Args: map[string]any{"state": "failed", "error": err.Error()}})
	}
	return err
}

// idleQuiet reports the outcomes the person does not need to see.
func idleQuiet(err error) bool {
	return errors.Is(err, personal.ErrBusy) || errors.Is(err, personal.ErrNothingToCompact) ||
		errors.Is(err, context.Canceled)
}

// observe queues a scheduler event for writeEvents; never blocks. An event
// arriving after Close (a late "fired" of a racing timer) is dropped.
func (c *Idle) observe(ev schedule.Event) {
	if c.onEvent != nil {
		c.onEvent(ev)
	}
	c.eventsMu.Lock()
	defer c.eventsMu.Unlock()
	if c.eventsClosed {
		return
	}
	select {
	case c.events <- ev:
	default:
	}
}

// writeEvents writes the queued scheduler events to the events table (kind
// schedule, name = task, status = what happened; attrs.event keeps the raw
// scheduler event). A quiet failure is recorded as skipped (busy, nothing to
// do) or cancelled (preempted, exit) rather than failed.
func (c *Idle) writeEvents() {
	defer close(c.eventsDone)
	for ev := range c.events {
		c.writeEvent(ev)
	}
}

func (c *Idle) writeEvent(ev schedule.Event) {
	status, errText := string(ev.Kind), ""
	if ev.Err != nil {
		errText = ev.Err.Error()
		switch {
		case errors.Is(ev.Err, context.Canceled):
			status = string(schedule.Cancelled)
		case idleQuiet(ev.Err):
			status = string(schedule.Skipped)
		}
	}
	c.runner.RecordEvent(context.Background(), c.sid, personal.HostEvent{
		Kind: store.EventSchedule, Name: ev.Name, Status: status, Duration: ev.Duration, Error: errText,
		Attrs: map[string]any{"event": string(ev.Kind)},
	})
}
