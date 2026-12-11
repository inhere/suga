package api

import "context"

// sessionIDKey is the context key of a session id; unexported so only
// WithSessionID can set the value.
type sessionIDKey struct{}

// turnIDKey is the context key of a turn id; unexported so only WithTurnID can
// set the value.
type turnIDKey struct{}

// WithSessionID marks ctx with the agent session the call belongs to. A
// session id is a runtime concept (who is talking), not a provider one, so it
// lives in the contract package and the layers on top read it from here:
//
//   - llm: the value of llm.SessionIDPlaceholder ("{{session_id}}") in
//     llm.headers and the per-conversation cache key of a request.
//   - tasks: the default session of a call when tasks.Config.Session is nil.
func WithSessionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, sessionIDKey{}, id)
}

// SessionIDFrom returns the session id set by WithSessionID, or "".
func SessionIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(sessionIDKey{}).(string)
	return id
}

// turnPromptKey is the context key of the turn's user request; unexported so
// only WithTurnPrompt can set the value.
type turnPromptKey struct{}

// WithTurnPrompt marks ctx with the user's request of the turn (for an
// injected turn, the latest earlier user request). Layers that judge a call
// against what the person asked read it with TurnPromptFrom.
func WithTurnPrompt(ctx context.Context, prompt string) context.Context {
	return context.WithValue(ctx, turnPromptKey{}, prompt)
}

// TurnPromptFrom returns the prompt set by WithTurnPrompt, or "".
func TurnPromptFrom(ctx context.Context) string {
	prompt, _ := ctx.Value(turnPromptKey{}).(string)
	return prompt
}

// injectedTurnTextKey carries the body of an injected turn (WithInjectedTurnText).
type injectedTurnTextKey struct{}

// WithInjectedTurnText marks ctx with the text of an injected turn (verify
// output, a task notice, a Stop hook reply, a cross-session message): it was
// not typed by the person, so layers that judge a call treat it as untrusted
// material, never as the request (see WithTurnPrompt).
func WithInjectedTurnText(ctx context.Context, text string) context.Context {
	return context.WithValue(ctx, injectedTurnTextKey{}, text)
}

// InjectedTurnTextFrom returns the text set by WithInjectedTurnText, or "" for a
// turn the person typed.
func InjectedTurnTextFrom(ctx context.Context) string {
	text, _ := ctx.Value(injectedTurnTextKey{}).(string)
	return text
}

// userTextsKey carries the lazy list of what the person typed in the session.
type userTextsKey struct{}

// WithUserTexts marks ctx with a function returning every text the person typed
// in the session so far (prompts of earlier and current turns, steers they typed
// into running turns), never text a hook, a task notice or another session
// injected. The external-origin guard does not treat such text as external.
func WithUserTexts(ctx context.Context, fn func() []string) context.Context {
	return context.WithValue(ctx, userTextsKey{}, fn)
}

// UserTextsFrom returns what WithUserTexts set, or nil.
func UserTextsFrom(ctx context.Context) []string {
	fn, _ := ctx.Value(userTextsKey{}).(func() []string)
	if fn == nil {
		return nil
	}
	return fn()
}

// WithTurnID marks ctx with the agent turn the call belongs to. llm.headers
// expands it as "{{turn_id}}" (a gateway tracing one turn of a long session).
func WithTurnID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, turnIDKey{}, id)
}

// TurnIDFrom returns the turn id set by WithTurnID, or "".
func TurnIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(turnIDKey{}).(string)
	return id
}
