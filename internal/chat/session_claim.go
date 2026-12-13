package chat

import (
	"context"
	"errors"
	"io"

	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/i18n"
)

// claimRefusal is a localized refusal that still matches its cause with errors.Is
// (personalprocess.ErrSessionLive, ErrTakeoverBusy, ...). The continue check
// itself lives in host (host.ClaimError); chat only words its refusals.
type claimRefusal struct {
	msg   string
	cause error
}

func (e *claimRefusal) Error() string { return e.msg }
func (e *claimRefusal) Unwrap() error { return e.cause }

// claimRefusalOf words a host.ClaimError in the chat's language (the message is
// the catalog entry named after its reason); any other error is returned as it is.
func claimRefusalOf(err error, translator i18n.Translator) error {
	var refused *host.ClaimError
	if !errors.As(err, &refused) {
		return err
	}
	return &claimRefusal{msg: trOf(translator).T("status.session."+refused.Reason, refused.Params), cause: refused.Cause}
}

// reportTakenOver prints the line a chat shows when another process took its
// session over, and reports whether this was why the chat ends.
func reportTakenOver(ctx context.Context, stderr io.Writer, translator i18n.Translator) bool {
	by, ok := host.TakenOverBy(ctx)
	if ok {
		(&termFrontend{tr: translator, w: stderr}).Notice(host.Notice{Kind: host.NoticeTakenOver, Args: map[string]any{"by": by}})
	}
	return ok
}
