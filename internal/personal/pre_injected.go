package personal

import (
	"context"
	"fmt"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// SteerSourceHeld is the source of a message that is not a person's keyboard
// input but waited for the next turn (a session message held at the
// automatic-reply limit, chat session_message.go).
const SteerSourceHeld = "held"

// PreInjectedMessage is the user message a turn stores for one entry of
// RunRequest.PreInjected: the steering message (SteerMessage, so every reader
// that already tells injected entries apart treats it the same way) that also
// carries metaInjected, the flag "a person did not type this".
func PreInjectedMessage(s Steer) agentcore.Message {
	m := SteerMessage(s)
	m.Metadata[metaInjected] = true
	return m
}

// injectPreMessages stores the turn's PreInjected messages, one entry each, in
// front of the turn's own user message and returns them as context items (the
// same way an undo notice is added to the view, injectUndoNotice): they sit in
// the history before the request, in the order the caller gave, and a later turn
// replays them there. A message that came from elsewhere is never merged into
// the request a person typed, so the stored turn tells them apart (the request
// is read by LatestTypedRequest, turnPrompt, rewind, the handoff package).
func (r *Runner) injectPreMessages(ctx context.Context, sessionID, turnID string, pre []Steer) ([]ctxItem, error) {
	if len(pre) == 0 {
		return nil, nil
	}
	news := make([]store.NewEntry, 0, len(pre))
	msgs := make([]agentcore.Message, 0, len(pre))
	for _, s := range pre {
		m := PreInjectedMessage(s)
		raw, err := store.EncodeMessage(m)
		if err != nil {
			return nil, fmt.Errorf("encode pre-injected message: %w", err)
		}
		news = append(news, store.NewEntry{TurnID: turnID, Type: store.EntryUser, JSON: raw})
		msgs = append(msgs, m)
	}
	entries, err := r.cfg.Repository.AppendEntries(context.WithoutCancel(ctx), sessionID, news...)
	if err != nil {
		return nil, fmt.Errorf("store pre-injected messages: %w", err)
	}
	if len(entries) != len(msgs) {
		return nil, fmt.Errorf("store pre-injected messages: %d entries for %d messages", len(entries), len(msgs))
	}
	items := make([]ctxItem, len(msgs))
	for i, m := range msgs {
		items[i] = ctxItem{msg: m, seq: entries[i].Seq}
	}
	return items, nil
}
