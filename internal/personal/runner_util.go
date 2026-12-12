package personal

// Helpers of the personal runner: session lookup, ID validation, transcript and emit.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/inhere/suga/internal/personal/store"
)

// appendTurnInput writes the turn's user lines to the session transcript.
func appendTurnInput(transcript *Transcript, sessionID string, req RunRequest) {
	if req.SystemContext != "" {
		if err := transcript.AppendUser(req.SystemContext, true); err != nil {
			slog.Warn("append personal transcript", "session_id", sessionID, "err", err)
		}
	}
	if !req.Injected {
		for _, s := range req.PreInjected {
			if err := transcript.AppendUser(s.Text, true); err != nil {
				slog.Warn("append personal transcript", "session_id", sessionID, "err", err)
			}
		}
	}
	if req.Prompt != "" {
		// Only the caller knows whether a person typed this prompt.
		if err := transcript.AppendUser(req.Prompt, req.Injected); err != nil {
			slog.Warn("append personal transcript", "session_id", sessionID, "err", err)
		}
	}
}

// clock is the time source of the run time limit (Config.Now; the real clock
// when none was injected).
func (r *Runner) clock() func() time.Time {
	if r.cfg.Now != nil {
		return r.cfg.Now
	}
	return time.Now
}

// markRunning flips the session to running with this turn as last_turn_id and
// returns the fresh session (metadata included).
func (r *Runner) markRunning(ctx context.Context, sessionID, turnID string) (Session, error) {
	fresh, err := r.cfg.Repository.GetSession(ctx, sessionID)
	if err != nil {
		return Session{}, err
	}
	fresh.Status, fresh.LastTurnID, fresh.UpdatedAt = store.SessionRunning, turnID, time.Now().UTC()
	// Sessions created before cwd was recorded pick it up on their next turn.
	if fresh.Cwd == "" {
		fresh.Cwd = r.cfg.Workspace
	}
	if err := r.cfg.Repository.UpdateSessionFields(ctx, fresh); err != nil {
		return fresh, err
	}
	return fresh, nil
}

func (r *Runner) openTranscript(sessionID string) *Transcript {
	if r.cfg.TranscriptDir == "" {
		return nil
	}
	transcript, err := OpenTranscript(r.cfg.TranscriptDir, sessionID)
	if err != nil {
		slog.Warn("open personal transcript", "session_id", sessionID, "err", err)
		return nil
	}
	return transcript
}

func (r *Runner) findSession(ctx context.Context, req RunRequest) (Session, error) {
	if req.SessionID == "" {
		return r.NewSession(ctx, "", req.Prompt)
	}
	model, err := r.LoadSession(ctx, req.SessionID)
	if err == nil {
		// A session created without a title (ACP session/new) takes its
		// first prompt's.
		if model.Title == defaultTitle(model.ID) && !req.Injected {
			if title := SessionTitle(req.Prompt); title != "" {
				if err := r.SetSessionTitle(ctx, model.ID, title); err != nil {
					return Session{}, err
				}
				model.Title = title
			}
		}
		return model, nil
	}
	if req.CreateIfMissing && errors.Is(err, ErrSessionNotFound) {
		if strings.TrimSpace(req.Prompt) == "" {
			return Session{}, fmt.Errorf("prompt is required to create session %q", req.SessionID)
		}
		return r.NewSession(ctx, req.SessionID, req.Prompt)
	}
	return Session{}, err
}

func validateSessionID(id string) error {
	if id == "." || id == ".." || !safeSessionID.MatchString(id) {
		return fmt.Errorf("invalid session ID %q", id)
	}
	return nil
}

// Length bounds of a session id a caller chooses (--session-id, the SDK's
// OpenSession, a handoff's new id). Generated ids (15 characters), gofer's
// injected uuids (36) and xhen's topic-session ids (33) fit; a short id is
// left to the session picker instead, and a long one to a title. Only new ids
// are checked: sessions created earlier with any length still load.
const (
	minCustomSessionIDLen = 12
	maxCustomSessionIDLen = 40
)

// validateNewSessionID checks an id a caller chose for a session it is about
// to create: the characters of validateSessionID plus the length bounds.
func validateNewSessionID(id string) error {
	if err := validateSessionID(id); err != nil {
		return err
	}
	if n := len(id); n < minCustomSessionIDLen || n > maxCustomSessionIDLen {
		return fmt.Errorf("invalid session ID %q: a new session ID must be %d-%d characters (got %d)",
			id, minCustomSessionIDLen, maxCustomSessionIDLen, n)
	}
	return nil
}

func emit(ctx context.Context, sink EmitFunc, event Event) error {
	if sink == nil {
		return nil
	}
	return sink(ctx, event)
}
