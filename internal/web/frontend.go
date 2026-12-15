package web

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// deltaInterval is how long streamed text is gathered before one delta frame
// is sent.
const deltaInterval = 50 * time.Millisecond

// frontend is the web implementation of host.Frontend (and, through the
// embedded loopFront, host.LoopFront and host.ExitHooks): one per web session.
// It turns what the host reports into the in-memory events of the live stream
// and keeps the questions that wait for a person (pending.go).
//
// Locks. Event, Notice, State and Ask never take loopFront.inMu: the host
// calls them from Session.Submit -> turn.record -> emitState while a Submit
// holds inMu. They use the short, independent locks below, and no callback or
// blocking call is made under any of them. Order: outMu may be taken while
// holding nothing else; stMu, pend.mu, toolMu and retMu are leaves.
type frontend struct {
	*loopFront
	bc  *broadcaster
	log *slog.Logger

	sid atomic.Pointer[string]

	// outMu orders everything published to the stream and guards the delta
	// buffer: a pending delta is always sent before the event that follows it.
	outMu sync.Mutex
	delta deltaBuf
	every time.Duration

	// stMu guards the latest State snapshot.
	stMu     sync.Mutex
	state    stateDTO
	hasState bool

	toolMu    sync.Mutex
	toolStart map[string]time.Time

	// retMu guards the last returned steer text, kept while no page is
	// connected (see returnSteers).
	retMu    sync.Mutex
	returned *streamEvent

	pend pendingTable
}

var _ host.Frontend = (*frontend)(nil)

// deltaBuf is the text of one model call gathered since the last frame.
type deltaBuf struct {
	messageID, kind string
	text            strings.Builder
	armed           bool
}

// newFrontend builds the front end of one web session. bc receives its stream
// events; log may be nil. Call bind with the session id once host.Open
// returned (State carries the id as well and fills it in when bind was not
// called).
func newFrontend(log *slog.Logger, bc *broadcaster) *frontend {
	if log == nil {
		log = slog.Default()
	}
	f := &frontend{loopFront: newLoopFront(log), bc: bc, log: log, every: deltaInterval,
		toolStart: map[string]time.Time{}}
	f.pend.init()
	f.loopFront.onReturnSteers = f.returnSteers
	return f
}

// bind sets the session id the events are published under.
func (f *frontend) bind(sessionID string) {
	if sessionID != "" {
		f.sid.Store(&sessionID)
	}
}

func (f *frontend) sessionID() string {
	if p := f.sid.Load(); p != nil {
		return *p
	}
	return ""
}

// CanAsk is the value of OpenOptions.CanAsk: while the host holds this front
// end a question is always asked, with or without a page looking (it waits
// until someone answers); after the session closed the host no longer asks.
func (f *frontend) CanAsk() bool { return true }

// Submit is loopFront.Submit that also drops the retained returned text: a new
// send means the person has moved on.
func (f *frontend) Submit(text string, mode host.InputMode) (SubmitOutcome, error) {
	out, err := f.loopFront.Submit(text, mode)
	if err == nil {
		f.retMu.Lock()
		f.returned = nil
		f.retMu.Unlock()
	}
	return out, err
}

// emit publishes one stream event after flushing the pending delta text.
func (f *frontend) emit(name string, v any) {
	f.outMu.Lock()
	defer f.outMu.Unlock()
	f.flushLocked()
	f.publishLocked(name, v)
}

// publishLocked marshals and publishes without blocking (the broadcaster drops
// a subscriber whose queue is full). outMu is held.
func (f *frontend) publishLocked(name string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		f.log.Warn("web: stream event not encoded", "event", name, "error", err)
		return
	}
	f.bc.Publish(f.sessionID(), streamEvent{Name: name, Data: data})
}

// flushLocked sends the gathered delta text as one frame. outMu is held.
func (f *frontend) flushLocked() {
	if f.delta.text.Len() == 0 {
		return
	}
	f.publishLocked("delta", deltaDTO{MessageID: f.delta.messageID, Kind: f.delta.kind, Text: f.delta.text.String()})
	f.delta.text.Reset()
}

type deltaDTO struct {
	MessageID string `json:"message_id"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
}

// addDelta gathers text of one message; a different message or kind sends the
// gathered text first, and the first text after a frame starts the 50ms timer.
func (f *frontend) addDelta(messageID, kind, text string) {
	f.outMu.Lock()
	defer f.outMu.Unlock()
	if f.delta.text.Len() > 0 && (f.delta.messageID != messageID || f.delta.kind != kind) {
		f.flushLocked()
	}
	f.delta.messageID, f.delta.kind = messageID, kind
	f.delta.text.WriteString(text)
	if !f.delta.armed {
		f.delta.armed = true
		time.AfterFunc(f.every, func() {
			f.outMu.Lock()
			f.delta.armed = false
			f.flushLocked()
			f.outMu.Unlock()
		})
	}
}

type toolDTO struct {
	CallID      string `json:"call_id"`
	Name        string `json:"name"`
	ArgsSummary string `json:"args_summary,omitempty"`
	Status      string `json:"status"` // running | ok | error
	DurationMs  int64  `json:"duration_ms,omitempty"`
}

type turnDTO struct {
	Kind string `json:"kind"` // turn_input | turn_end
	// turn_input
	Text     string `json:"text,omitempty"`
	Source   string `json:"source,omitempty"`
	Injected bool   `json:"injected,omitempty"`
	Merged   int    `json:"merged,omitempty"`
	// turn_end
	Status  string `json:"status,omitempty"`
	ErrKind string `json:"error_kind,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// Event forwards the host's events to the stream: runner text and reasoning as
// delta (50ms gathered), tool calls and results as tool, turn_input and
// turn_end as turn. turn_end has this one source (loopFront.TurnEnded only
// logs): the host sends exactly one per turn.
func (f *frontend) Event(e host.Event) {
	switch e.Kind {
	case host.EventTurnInput:
		if e.TurnInput != nil {
			in := e.TurnInput
			f.emit("turn", turnDTO{Kind: "turn_input", Text: in.Text, Source: string(in.Source), Injected: in.Injected, Merged: in.Merged})
		}
	case host.EventTurnEnd:
		if e.TurnEnd != nil {
			t := e.TurnEnd
			f.emit("turn", turnDTO{Kind: "turn_end", Status: t.Status, ErrKind: t.ErrKind, Summary: t.Summary})
		}
	case host.EventRun:
		f.runEvent(e)
	}
}

func (f *frontend) runEvent(e host.Event) {
	r := e.Run
	switch r.Kind {
	case string(api.StreamEventTextDelta):
		f.addDelta(r.MessageID, "text", r.Text)
	case string(api.StreamEventReasoningDelta):
		f.addDelta(r.MessageID, "reasoning", r.Text)
	case "message_stop":
		f.outMu.Lock()
		f.flushLocked()
		f.outMu.Unlock()
	case "tool_call":
		f.toolMu.Lock()
		f.toolStart[r.CallID] = time.Now()
		f.toolMu.Unlock()
		f.emit("tool", toolDTO{CallID: r.CallID, Name: r.ToolName, ArgsSummary: r.Text, Status: "running"})
	case "tool_result":
		var ms int64
		f.toolMu.Lock()
		if at, ok := f.toolStart[r.CallID]; ok {
			ms = time.Since(at).Milliseconds()
			delete(f.toolStart, r.CallID)
		}
		f.toolMu.Unlock()
		status := "ok"
		if r.IsError {
			status = "error"
		}
		f.emit("tool", toolDTO{CallID: r.CallID, Name: r.ToolName, Status: status, DurationMs: ms})
	}
}

type noticeDTO struct {
	Kind   string         `json:"kind"`
	Params map[string]any `json:"params,omitempty"`
	// Failure marks a write failure (register_failed and the like).
	Failure bool `json:"failure,omitempty"`
}

// failureNotices are the notices that report a failed write: they are logged
// at Warn as well as pushed (GR109).
var failureNotices = map[host.NoticeKind]bool{
	host.NoticeRegisterFailed:        true,
	host.NoticeInteractiveMarkFailed: true,
	host.NoticeNameSaveFailed:        true,
	host.NoticeStopBackgroundFailed:  true,
}

// Notice follows the design's table: a write failure is logged and pushed,
// title updates the header (a session event), everything else, including a
// kind this version does not know, is pushed as a notice for the page to show.
func (f *frontend) Notice(n host.Notice) {
	args := safeArgs(n.Args)
	switch {
	case n.Kind == host.NoticeTitle:
		title, _ := n.Args["title"].(string)
		f.stMu.Lock()
		f.state.Title = title
		dto := f.state
		f.stMu.Unlock()
		f.emit("session", liveSession{State: &dto})
	case failureNotices[n.Kind]:
		f.log.Warn("web session host notice", "kind", string(n.Kind), "args", args)
		f.emit("notice", noticeDTO{Kind: string(n.Kind), Params: args, Failure: true})
	default:
		f.emit("notice", noticeDTO{Kind: string(n.Kind), Params: args})
	}
}

// safeArgs makes notice arguments encodable: an error becomes its text, a
// value JSON cannot carry its printed form.
func safeArgs(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if err, ok := v.(error); ok {
			out[k] = err.Error()
			continue
		}
		if _, err := json.Marshal(v); err != nil {
			out[k] = fmt.Sprint(v)
			continue
		}
		out[k] = v
	}
	return out
}

// stateDTO is the session state the page shows next to the stored header
// (the "state" of the session event).
type stateDTO struct {
	SessionID string     `json:"session_id,omitempty"`
	Phase     string     `json:"phase"` // idle | turn | waiting | stop_wait
	Waiting   waitingDTO `json:"waiting"`
	Queue     queueDTO   `json:"queue"`
	Tasks     tasksDTO   `json:"tasks"`
	Title     string     `json:"title,omitempty"`
	Model     string     `json:"model,omitempty"`
	Mode      string     `json:"mode,omitempty"`
	Cwd       string     `json:"cwd,omitempty"`
}

type tasksDTO struct {
	Running int `json:"running"`
}

type waitingDTO struct {
	QID    string `json:"qid,omitempty"`
	CallID string `json:"call_id,omitempty"`
}

type queueDTO struct {
	Steer      int `json:"steer"`
	FollowUp   int `json:"follow_up"`
	Deliveries int `json:"deliveries"`
	Held       int `json:"held"`
}

// liveSession is the in-memory session event: only the part the front end
// knows (the page merges it into the header it has).
type liveSession struct {
	State *stateDTO `json:"state"`
}

// State keeps the latest snapshot and pushes it as a session event. It takes
// only stMu, never loopFront.inMu (the host calls it from inside Submit).
func (f *frontend) State(st host.State) {
	dto := stateDTO{
		Phase:   string(st.Phase),
		Waiting: waitingDTO{QID: st.Waiting.ID, CallID: st.Waiting.CallID},
		Queue:   queueDTO{Steer: st.Queue.Steer, FollowUp: st.Queue.FollowUp, Deliveries: st.Queue.Deliveries, Held: st.Queue.Held},
		Tasks:   tasksDTO{Running: st.Tasks.Running}, SessionID: st.Session.ID,
		Title: st.Session.Title, Model: st.Session.Model, Mode: st.Session.Mode, Cwd: st.Session.Cwd,
	}
	f.stMu.Lock()
	f.state, f.hasState = dto, true
	f.stMu.Unlock()
	if f.sessionID() == "" {
		f.bind(st.Session.ID)
	}
	f.emit("session", liveSession{State: &dto})
}

// StateSnapshot is the latest State the host reported; false before the first.
func (f *frontend) StateSnapshot() (stateDTO, bool) {
	f.stMu.Lock()
	defer f.stMu.Unlock()
	return f.state, f.hasState
}

// returnSteers receives the texts a cancelled or failed turn hands back. They
// are pushed as a steer_returned notice; with no page connected the last one is
// kept until a page connects (replay) or the next send, so the text is not
// lost. (A steer that comes back with SubmitOutcome.NoRefill is a different
// path: it runs after the turn and never reaches here.)
func (f *frontend) returnSteers(texts []string) {
	if len(texts) == 0 {
		return
	}
	data, err := json.Marshal(noticeDTO{Kind: string(host.NoticeSteerReturned), Params: map[string]any{"texts": texts}})
	if err != nil {
		f.log.Warn("web: returned text not encoded", "error", err)
		return
	}
	ev := streamEvent{Name: "notice", Data: data}
	if f.bc.subscribers(f.sessionID()) > 0 {
		f.outMu.Lock()
		f.flushLocked()
		f.bc.Publish(f.sessionID(), ev)
		f.outMu.Unlock()
		return
	}
	f.retMu.Lock()
	f.returned = &ev
	f.retMu.Unlock()
}

// replay is what a stream that just connected gets again: every open question
// and the retained returned text (taken: it is not sent twice).
func (f *frontend) replay() []streamEvent {
	out := f.pend.openEvents()
	f.retMu.Lock()
	if f.returned != nil {
		out = append(out, *f.returned)
		f.returned = nil
	}
	f.retMu.Unlock()
	return out
}
