package personal

import "context"

// hostedSessionKey is the ctx key of the hosted session (see WithHostedSession).
type hostedSessionKey struct{}

// WithHostedSession returns ctx marked with the hosted session: the session a
// host (chat, and later ACP and web) runs a turn for. Everything that runs on
// behalf of that turn, a sub-agent included, recognises "its own session" by
// this id instead of by process: one process may host several sessions. An
// empty id leaves ctx as it is.
func WithHostedSession(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, hostedSessionKey{}, id)
}

// HostedSessionFrom returns the hosted session of ctx, and false when ctx
// carries none (callers then fall back to recognising themselves by process).
func HostedSessionFrom(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(hostedSessionKey{}).(string)
	return id, ok && id != ""
}
