package acpserver

import (
	"context"
	"log/slog"
	"sync"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
)

// acpFrontend is the host.Frontend of one ACP session: everything the host says
// about the session (what the model streams, what a tool call did, a notice, a
// question) leaves the ACP server through it. What a notice or an event cannot
// reach the client with (it went away) is counted and reported once, not per
// message.
//
// Event mapping (host event -> ACP session update):
//
//	text_delta       -> agent_message_chunk (messageId)
//	reasoning_delta  -> agent_thought_chunk (messageId)
//	tool_call        -> tool_call (pending; kind, title, locations, diff, rawInput)
//	tool_result      -> tool_call_update (completed/failed, with the result content)
//	turn_input       -> user_message_chunk (inputs that are not the prompt itself)
//	Notice           -> notice (client declared session.notices) or agent_thought_chunk
//
// The state snapshot (State) is not mapped; turn_end is the prompt's own response.
type acpFrontend struct {
	agent *Agent

	mu sync.Mutex
	id acp.SessionId
	// ready is set once the client knows the session id (the response of
	// session/new or session/load went out): nothing is pushed before.
	ready bool
	// prompt and promptCtx are the running prompt's turn state and context; the
	// events of its turn go out under that context, so a session/cancel ends
	// them with the turn. Without a prompt, notices go out under their own.
	prompt    *promptTurn
	promptCtx context.Context
	// textSent records that the running prompt streamed answer text.
	textSent bool
	// warned and dropped: the first send failure is logged, later ones counted
	// and reported when the session closes (GR109).
	warned  bool
	dropped int
}

func (f *acpFrontend) setID(id string) {
	f.mu.Lock()
	f.id = acp.SessionId(id)
	f.mu.Unlock()
}

func (f *acpFrontend) sessionID() acp.SessionId {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.id
}

// markReady allows pushes to the client: it knows the session now.
func (f *acpFrontend) markReady() {
	f.mu.Lock()
	f.ready = true
	f.mu.Unlock()
}

// beginPrompt binds the running prompt: its turn state and the context its
// events are sent under.
func (f *acpFrontend) beginPrompt(ctx context.Context, p *promptTurn) {
	f.mu.Lock()
	f.prompt, f.promptCtx, f.textSent = p, ctx, false
	f.mu.Unlock()
}

// endPrompt unbinds the prompt once its turn is over.
func (f *acpFrontend) endPrompt() {
	f.mu.Lock()
	f.prompt, f.promptCtx = nil, nil
	f.mu.Unlock()
}

// answerSent reports that the running prompt streamed answer text.
func (f *acpFrontend) answerSent() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.textSent
}

// current is the running prompt's state and the context to send under.
func (f *acpFrontend) current() (*promptTurn, context.Context, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ctx := f.promptCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return f.prompt, ctx, f.ready
}

// send pushes one session update. A failure is not an error of the turn: the
// client may be gone, which the prompt's own response will show.
func (f *acpFrontend) send(update acp.SessionUpdate) {
	_, ctx, ready := f.current()
	conn := f.agent.connection()
	if conn == nil || !ready {
		return
	}
	f.noteFailure(ctx, conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: f.sessionID(), Update: update}))
}

// noteFailure records a failed send: the first one is logged, the later ones
// only counted. A cancelled turn is not a lost client and is not counted.
func (f *acpFrontend) noteFailure(ctx context.Context, err error) {
	if err == nil || ctx.Err() != nil {
		return
	}
	f.mu.Lock()
	first := !f.warned
	f.warned = true
	if !first {
		f.dropped++
	}
	f.mu.Unlock()
	if first {
		slog.Warn("acp: sending to the client failed; later failures of this session are counted and reported when it closes",
			"session", string(f.sessionID()), "err", err)
	}
}

// Event sends what a run event or a host event means to the client (see the
// mapping table on acpFrontend).
func (f *acpFrontend) Event(e host.Event) {
	switch e.Kind {
	case host.EventRun:
		f.runEvent(e.Run)
	case host.EventTurnInput:
		// The prompt's own text is the client's request; what else entered the turn
		// (a message of another session, a task's wake-up) is told as a user message.
		if in := e.TurnInput; in != nil && in.Source != host.SourcePrompt && in.Text != "" {
			f.send(acp.UpdateUserMessageText(in.Text))
		}
	}
}

func (f *acpFrontend) runEvent(ev personal.Event) {
	prompt, ctx, ready := f.current()
	switch ev.Kind {
	case "text_delta":
		if ev.Text == "" {
			return
		}
		f.mu.Lock()
		f.textSent = true
		f.mu.Unlock()
		update := acp.UpdateAgentMessageText(ev.Text)
		update.AgentMessageChunk.MessageId = messageID(ev.MessageID)
		f.send(update)
	case "reasoning_delta":
		if ev.Text == "" {
			return
		}
		update := acp.UpdateAgentThoughtText(ev.Text)
		update.AgentThoughtChunk.MessageId = messageID(ev.MessageID)
		f.send(update)
	case "tool_call":
		if prompt != nil && ready {
			f.noteFailure(ctx, prompt.hook.announce(ctx, ev))
		}
	case "tool_result":
		if prompt != nil && ready {
			f.noteFailure(ctx, prompt.hook.finish(ctx, ev))
		}
	}
}

// messageID is the messageId of a chunk: unset without one.
func messageID(id string) *acp.MessageId {
	if id == "" {
		return nil
	}
	m := acp.MessageId(id)
	return &m
}

// Notice logs what an ACP client cannot act on and tells the client what it
// should know: a session whose registration failed works but cannot be delivered
// to (GR109: the failure is not swallowed). The client gets a notice update when
// it declared session.notices, a thought otherwise.
func (f *acpFrontend) Notice(n host.Notice) {
	if n.Kind == host.NoticeRegisterFailed {
		slog.Warn("acp: session registration failed, the session cannot be delivered to",
			"session", string(f.sessionID()), "err", n.Args["error"])
	}
	if observe := f.agent.onNotice; observe != nil {
		observe(f.sessionID(), n)
	}
	text := formatNotice(f.agent.tr(), n)
	if text.Title == "" {
		return
	}
	if f.agent.clientNotices() {
		f.send(acp.SessionUpdate{Notice: &acp.SessionUpdateNotice{Title: text.Title, Severity: text.Severity}})
		return
	}
	f.send(acp.UpdateAgentThoughtText(text.Title + "\n"))
}

func (f *acpFrontend) State(host.State) {}

// ExitCounts: an ACP session keeps no queue of its own beyond the host's.
func (f *acpFrontend) ExitCounts() (followUps, steersDropped int, localPending bool) {
	return 0, 0, false
}

// ExitLostReply: ACP runs no Stop hook, so no reply is waiting.
func (f *acpFrontend) ExitLostReply() string { return "" }

// ExitStep reports, as the last step of the exit sequence, the sends this
// session lost to a client that went away.
func (f *acpFrontend) ExitStep(step string) {
	if step != host.StepCloseInput {
		return
	}
	f.mu.Lock()
	dropped := f.dropped
	f.mu.Unlock()
	if dropped > 0 {
		slog.Warn("acp: updates of the session could not be sent to the client", "session", string(f.sessionID()), "count", dropped)
	}
}

var _ host.Frontend = (*acpFrontend)(nil)
var _ host.ExitHooks = (*acpFrontend)(nil)
