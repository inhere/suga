package acpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/coder/acp-go-sdk"
	"github.com/inhere/suga/internal/agentdef"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

// kindACP is the registry Kind of an ACP session (`suga ps`).
const kindACP = "acp"

// acpFrontend is the host.Frontend of one ACP session. The lifecycle part of the
// host core needs only its notices; what the host sends about turns, questions
// and state is not mapped to ACP here.
type acpFrontend struct {
	agent *Agent

	mu sync.Mutex
	id acp.SessionId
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

func (f *acpFrontend) Event(host.Event) {}

// Notice logs what an ACP client cannot be told yet: a session whose registration
// failed works but cannot be delivered to (GR109: the failure is not swallowed).
func (f *acpFrontend) Notice(n host.Notice) {
	if n.Kind == host.NoticeRegisterFailed {
		slog.Warn("acp: session registration failed, the session cannot be delivered to",
			"session", string(f.sessionID()), "err", n.Args["error"])
	}
	if observe := f.agent.onNotice; observe != nil {
		observe(f.sessionID(), n)
	}
}

// Ask cannot reach a person yet: the question is refused like any other
// unanswerable one (the permission hook asks the client itself).
func (f *acpFrontend) Ask(context.Context, tools.Question) (string, error) {
	return "", tools.ErrCannotAsk
}

func (f *acpFrontend) State(host.State) {}

var _ host.Frontend = (*acpFrontend)(nil)

// openHosted opens (mode OpenNew, id "") or continues (OpenResume) the ACP session
// id through host.Open: the session lock is held and the session registered in
// the process registry (kind acp, a slot of its own) until it is closed. runner
// only serves the opening; a turn makes its own through the TurnRunner factory.
// Continuing a session another process (or another connection of this one) has
// open is refused with a host.ClaimError or personal.ErrSessionHeldInProcess.
func (a *Agent) openHosted(runner *personal.Runner, mode host.OpenMode, id string) (*host.Session, error) {
	fe := &acpFrontend{agent: a}
	fe.setID(id)
	// The session outlives the request that opened it: its context must not be the
	// request's, which the connection cancels when the handler returns, and must not
	// carry the request's values either (the connection orders its notifications by
	// them).
	sess, err := host.Open(context.Background(), host.OpenOptions{
		Runner: runner, TurnRunner: a.turnRunner(fe), Origin: personal.OriginACP,
		Mode: mode, SessionID: id,
		BeforeClaim: func(_ context.Context, info host.OpenInfo) error {
			fe.setID(info.SessionID)
			return nil
		},
		Kind: kindACP, Register: true, HoldLock: true, Claim: true,
		Frontend: fe,
	})
	if err != nil {
		return nil, err
	}
	// ACP has no start screen: the session is started (and so, on close, its queue
	// is settled) the moment it is open.
	sess.Start()
	// Nothing starts a turn by itself: a message `suga send` delivers while the
	// session is idle waits (queued) for the next prompt, which carries it.
	sess.Inbox().SetQueueWhenIdle(true)
	watchTakeover(sess)
	return sess, nil
}

// watchTakeover ends a session another process took over: the host cancels its
// context with a host.TakenOverError cause while the session is idle, and this
// goroutine then closes it, which releases the registry slot and the session lock
// the new owner waits for. Any other end of the context (Close) needs nothing.
func watchTakeover(sess *host.Session) {
	ctx := sess.Context()
	go func() {
		<-ctx.Done()
		if _, ok := host.TakenOverBy(ctx); ok {
			sess.Close(host.CloseTakenOver)
		}
	}()
}

// hostSession gives the hosted session of id: the one this connection already
// holds (a repeated session/load or session/resume), or a newly opened one
// (opened is then true; the caller closes it with closeOpened when it fails
// later). refused is the error to answer with when the session cannot be opened.
func (a *Agent) hostSession(runner *personal.Runner, id acp.SessionId) (hosted *host.Session, opened bool, refused error) {
	a.mu.Lock()
	var current *host.Session
	if state := a.sessions[id]; state != nil {
		current = state.host
	}
	a.mu.Unlock()
	if current != nil && !current.Closing() {
		return current, false, nil
	}
	hosted, err := a.openHosted(runner, host.OpenResume, string(id))
	if err != nil {
		return nil, false, a.openRefusal(id, err)
	}
	return hosted, true, nil
}

// closeOpened closes a hosted session this request opened when the request fails
// after the open; a session the connection already had stays open.
func (a *Agent) closeOpened(hosted *host.Session, opened bool) {
	if opened && hosted != nil {
		hosted.Close(host.CloseError)
	}
}

// openRefusal words the refusal of an open the way chat does (the same catalog
// entries as `suga chat --resume`); an error that is not a refusal comes back
// unchanged.
func (a *Agent) openRefusal(id acp.SessionId, err error) error {
	var claim *host.ClaimError
	var text string
	switch {
	case errors.As(err, &claim):
		text = a.tr().T("status.session."+claim.Reason, claim.Params)
	case errors.Is(err, personal.ErrSessionHeldInProcess):
		// This process has the session open already, through another connection.
		text = a.tr().T("status.session."+host.ClaimLive, map[string]any{"session": string(id), "others": fmt.Sprintf("pid %d", os.Getpid())})
	case errors.Is(err, personalprocess.ErrSessionLocked):
		text = err.Error()
	default:
		return err
	}
	return acp.NewRequestError(invalidParamsCode, "invalid params: "+text, map[string]any{"sessionId": id, "reason": text})
}

// takenOverError is the answer to a prompt on a session another process took
// over while it was idle.
func (a *Agent) takenOverError(id acp.SessionId, by string) error {
	text := a.tr().T("status.session.taken_over", map[string]any{"pid": by})
	return acp.NewRequestError(invalidParamsCode, "invalid params: "+text, map[string]any{"sessionId": id, "takenOverBy": by})
}

// turnRunner is host.OpenOptions.TurnRunner of one ACP session: every turn opens
// its own runtime (so a model or mode switch takes effect on the next turn) from
// the session's current state, and closes it when the turn ends. ctx is the
// context the turn derives from: the prompt's own (host.Session.BeginTurnOn),
// which carries the credential of the lock the session holds (a Runner opened
// here has no hold of its own) and, for a prompt, its turn state (promptTurn).
func (a *Agent) turnRunner(fe *acpFrontend) func(ctx context.Context) (*personal.Runner, func() error, error) {
	return func(ctx context.Context) (*personal.Runner, func() error, error) {
		id := fe.sessionID()
		a.mu.Lock()
		state := a.sessions[id]
		if state == nil {
			a.mu.Unlock()
			return nil, nil, acp.NewInvalidParams(map[string]any{"sessionId": id})
		}
		cwd, servers, readOnly, agent, model := state.cwd, state.servers, state.mode == "read_only", state.agent, state.model
		a.mu.Unlock()
		// The gate is the permission hook of the prompt the turn belongs to; without
		// one a runtime opened here denies every tool call (OpenRuntime fails closed).
		var gate TurnGate
		prompted := promptTurnFrom(ctx)
		if prompted != nil {
			gate = prompted.hook
		}
		runtime, err := a.openTurnRuntime(ctx, cwd, readOnly, servers, gate, agent, model)
		if err != nil {
			return nil, nil, err
		}
		if prompted == nil {
			return runtime.Runner, runtime.close, nil
		}
		prompted.runtime = runtime
		return runtime.Runner, func() error {
			prompted.closeErr = runtime.close()
			return prompted.closeErr
		}, nil
	}
}

// openTurnRuntime opens the runtime of one turn on the configured default model;
// the session's own model (client select or restored meta) rides on the context.
func (a *Agent) openTurnRuntime(ctx context.Context, cwd string, readOnly bool, servers []mcp.ServerSettings, gate TurnGate, agent *agentdef.Effective, model string) (Runtime, error) {
	return a.open(WithSessionModel(ctx, model), cwd, readOnly, servers, gate, agent)
}

// Close ends every hosted session of the connection: a running turn is cancelled,
// the registry slots and session locks are released. Serve calls it when the
// connection ends.
func (a *Agent) Close() {
	type open struct {
		hosted *host.Session
		cancel context.CancelFunc
	}
	a.mu.Lock()
	var all []open
	for _, state := range a.sessions {
		all = append(all, open{state.host, state.cancel})
	}
	a.mu.Unlock()
	for _, one := range all {
		if one.cancel != nil {
			one.cancel()
		}
		if one.hosted != nil {
			one.hosted.Close(host.CloseExit)
		}
	}
}
