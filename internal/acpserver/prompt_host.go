package acpserver

import (
	"context"
	"errors"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
)

// The parts of an ACP prompt that belong to the host's turn: what the prompt
// hands the per-turn runtime factory, the messages `suga send` left for it and
// the fate of the messages inserted into it.

// promptTurn is what one prompt shares with the TurnRunner factory
// (Agent.turnRunner): the factory reads the permission hook as the gate of the
// runtime it opens and leaves the runtime (and the error of closing it) here for
// the prompt, which needs more of it than the Runner. It travels on the context
// the prompt starts its turn under (withPromptTurn); the host calls the factory
// and the turn on the prompt's own goroutine, so nothing here is shared with
// another one.
type promptTurn struct {
	hook     *permissionHook
	runtime  Runtime
	closeErr error
}

type promptTurnKey struct{}

// withPromptTurn puts the prompt's turn state on ctx.
func withPromptTurn(ctx context.Context, p *promptTurn) context.Context {
	return context.WithValue(ctx, promptTurnKey{}, p)
}

// promptTurnFrom is the prompt's turn state of ctx (nil: the context is not a
// prompt's, e.g. a runtime opened only to read session metadata).
func promptTurnFrom(ctx context.Context) *promptTurn {
	p, _ := ctx.Value(promptTurnKey{}).(*promptTurn)
	return p
}

// takeQueued takes the messages `suga send` queued while the session was idle
// (host.Inbox.TakeQueued) and tells the front end about each of them. The result
// is empty when nothing waited.
func (a *Agent) takeQueued(hosted *host.Session) host.NextResult {
	res, _ := hosted.Inbox().TakeQueued()
	for _, n := range res.Notices {
		hosted.Frontend().Notice(n)
	}
	return res
}

// deliverySteers are the queued messages a prompt's turn carries, as the
// messages of that turn that no person typed: they sit in front of the prompt,
// which stays the client's text only (personal.RunRequest.PreInjected).
func deliverySteers(batch []host.Queued) []personal.Steer {
	if len(batch) == 0 {
		return nil
	}
	out := make([]personal.Steer, 0, len(batch))
	for _, d := range batch {
		out = append(out, personal.Steer{Text: d.Line, Source: "send:" + host.SafeSender(d.From), Images: d.Images})
	}
	return out
}

// settleSteers reports the fate of the messages `suga send --steer` inserted into
// a turn that is over. The ones the model never took (a completed turn handed
// them back, or the turn's input closed first) wait for the next prompt like any
// queued message, so their sender is told they will run; the ones of a cancelled
// or failed turn are discarded (design D4).
func (a *Agent) settleSteers(hosted *host.Session, turn *host.Turn, result personal.RunResult, completed bool) {
	backs := append(append([]personal.Steer(nil), result.ReturnedSteers...), turn.Outcome().Unaccepted()...)
	for _, back := range backs {
		if !completed {
			hosted.SettleSendSteer(back.ID, personalprocess.ErrDiscarded)
			continue
		}
		sender := personal.SteerSender(back.Source)
		_, _, err := hosted.Inbox().Enqueue(host.Queued{Line: back.Text, From: sender, Injected: true, Images: back.Images})
		if err != nil {
			err = errors.Join(personalprocess.ErrDiscarded, err)
		}
		hosted.SettleSendSteer(back.ID, err)
	}
}
