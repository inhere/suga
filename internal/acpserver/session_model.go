package acpserver

import (
	"context"
	"strings"
)

// sessionModelKey carries the session's main model through the context of an
// OpenRuntime call, so the opener needs no extra parameter.
type sessionModelKey struct{}

// WithSessionModel returns ctx carrying ref ("provider/model"), the main model
// the opened runtime must start with. An empty ref leaves ctx unchanged.
func WithSessionModel(ctx context.Context, ref string) context.Context {
	if ref == "" {
		return ctx
	}
	return context.WithValue(ctx, sessionModelKey{}, ref)
}

// SessionModelFrom is the model WithSessionModel put in ctx ("" = the
// configured default).
func SessionModelFrom(ctx context.Context) string {
	ref, _ := ctx.Value(sessionModelKey{}).(string)
	return ref
}

// restoredModel is the main model a persisted session last used (session meta
// "provider" and "model", kept current by the runner's model switch); "" when
// the meta has none.
func restoredModel(meta map[string]any) string {
	provider, _ := meta["provider"].(string)
	model, _ := meta["model"].(string)
	if provider == "" || model == "" {
		return ""
	}
	return strings.TrimSpace(provider) + "/" + strings.TrimSpace(model)
}

// modelOrCurrent is ref when set, else the model the runtime reports.
func modelOrCurrent(ref string, rt *Runtime) string {
	if ref != "" {
		return ref
	}
	return currentModelOf(rt)
}
