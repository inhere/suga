package personal

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
)

// withTurnRequest marks ctx with the person's request of the turn
// (api.WithTurnPrompt) and, for an injected turn, with its own text as untrusted
// material (api.WithInjectedTurnText, suga-xsvv).
func (r *Runner) withTurnRequest(ctx context.Context, sessionID string, req RunRequest) context.Context {
	ctx = api.WithTurnPrompt(ctx, r.turnPrompt(ctx, sessionID, req))
	// What the person typed in this session, read lazily: the external-origin
	// guard does not count it as external text. The turn's own prompt is in the
	// store already (appendTurnInput), but is added from req in case it is not.
	ctx = api.WithUserTexts(ctx, func() []string {
		texts := r.TypedTexts(ctx, sessionID)
		if !req.Injected && req.Prompt != "" {
			texts = append(texts, req.Prompt)
		}
		return texts
	})
	if req.Injected {
		ctx = api.WithInjectedTurnText(ctx, req.Prompt)
	}
	return ctx
}

// turnPrompt returns the user request a turn acts on. A user turn is its own
// prompt. An injected turn (RunRequest.Injected: a Stop hook reply, a delivery)
// was not typed by a person, so it takes the latest earlier user request of the
// session, read from the store so it also holds after a process restart. Entries
// follow recentRequests' notion of a request (userRequestMessage, rewound
// entries dropped) and additionally exclude messages tagged metaInjected, so a
// chain of injected turns never takes the previous injected text as the
// request. A session without a typed request, or a failed read, gives "".
func (r *Runner) turnPrompt(ctx context.Context, sessionID string, req RunRequest) string {
	if !req.Injected {
		return req.Prompt
	}
	return r.LatestTypedRequest(ctx, sessionID)
}

// LatestTypedRequest is the latest request a person typed in the session (the
// injected branch of turnPrompt, shared with the hosts that judge a turn): it
// skips injected entries and rewound ones. "" without one or on a failed read.
func (r *Runner) LatestTypedRequest(ctx context.Context, sessionID string) string {
	entries, err := r.cfg.Repository.ListEntries(ctx, sessionID, store.EntryFilter{Types: []string{store.EntryUser}})
	if err != nil {
		slog.Warn("turn prompt: list user entries", "session_id", sessionID, "err", err)
		return ""
	}
	masked, err := r.maskedRanges(ctx, sessionID)
	if err != nil {
		slog.Warn("turn prompt: read rewind records", "session_id", sessionID, "err", err)
		return ""
	}
	entries = dropMasked(entries, masked)
	for i := len(entries) - 1; i >= 0; i-- { // newest first
		m, ok := userRequestMessage(entries[i])
		if !ok {
			continue
		}
		if v, _ := m.Metadata[metaInjected].(bool); v {
			continue
		}
		return m.Content
	}
	return ""
}

// TypedTexts returns every text a person typed in the session: prompts of user
// turns and steers typed at the keyboard. Injected turns (hook replies,
// deliveries), task notices, cross-session steers, context updates and
// rewound entries are left out. nil on a failed read.
func (r *Runner) TypedTexts(ctx context.Context, sessionID string) []string {
	entries, err := r.cfg.Repository.ListEntries(ctx, sessionID, store.EntryFilter{Types: []string{store.EntryUser}})
	if err != nil {
		slog.Warn("typed texts: list user entries", "session_id", sessionID, "err", err)
		return nil
	}
	masked, err := r.maskedRanges(ctx, sessionID)
	if err != nil {
		slog.Warn("typed texts: read rewind records", "session_id", sessionID, "err", err)
		return nil
	}
	var out []string
	for _, e := range dropMasked(entries, masked) {
		var m agentcore.Message
		if json.Unmarshal(e.JSON, &m) != nil || m.Role != "user" || isContextUpdate(m) || isSegmentContext(m) {
			continue
		}
		if v, _ := m.Metadata[metaInjected].(bool); v {
			continue
		}
		if isSteerItem(m) {
			if src := steerSourceOf(m); src != SteerSourceKeyboard && src != SteerSourceHeld {
				continue
			}
		} else if isInjectedItem(m) {
			continue
		}
		out = append(out, m.Content)
	}
	return out
}
