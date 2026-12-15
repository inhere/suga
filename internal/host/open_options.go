package host

import (
	"context"
	"errors"
	"time"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore/schedule"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// OpenMode says how Open finds the session it hosts.
type OpenMode int

const (
	// OpenNew creates a new session.
	OpenNew OpenMode = iota
	// OpenResume continues an existing session; a missing one is an error
	// (personal.SessionNotFound).
	OpenResume
	// OpenSessionID continues the session with SessionID when it exists and
	// creates it under that id otherwise.
	OpenSessionID
	// OpenFrom starts a new session that inherits state from From (handoff).
	OpenFrom
)

// Values of OpenInfo.Source, the SessionStart hook's source.
const (
	SourceStartup = "startup"
	SourceResume  = "resume"
)

// OpenInfo describes the session Open settled on; BeforeClaim receives it.
type OpenInfo struct {
	SessionID string
	// Source is SourceResume when an existing session is continued, SourceStartup
	// otherwise (a new session or a handoff).
	Source string
	// Created is true when Open created the session (it has no title yet).
	Created bool
	// StartupTitle is the stored title of a continued session ("" for a new one).
	StartupTitle string
}

// IdleOptions configures the idle consolidation; After 0 turns it off.
type IdleOptions struct {
	After    time.Duration
	MinRatio float64
	// ScheduleOptions are extra scheduler options and Observer sees every
	// scheduler event synchronously (tests inject a fake clock and watch).
	ScheduleOptions []schedule.Option
	Observer        func(schedule.Event)
}

// OpenOptions is everything Open needs to host one session.
type OpenOptions struct {
	// Runner does the session-level work: open, lookup, title, claim, interactive
	// mark.
	Runner *personal.Runner
	// TurnRunner makes the Runner of each turn; nil means every turn uses Runner
	// (chat, run). ACP passes a factory that opens a runtime per turn.
	TurnRunner func(ctx context.Context) (*personal.Runner, func() error, error)
	// Origin is personal.OriginChat, OriginRun, OriginACP or OriginWeb.
	Origin string
	Mode   OpenMode
	// SessionID is the target session (OpenResume, OpenSessionID) or the id of
	// the new session of a handoff (OpenFrom, may be empty); From is the handoff
	// source.
	SessionID, From string
	// NewTitle is the title of a session Open creates.
	NewTitle string
	// Dir is the session's directory: the cwd of its hook events, its registry
	// record, its short name and the PreToolUse gate. Empty is the process
	// directory (os.Getwd), as before.
	Dir string
	// ApprovalMode is the start-up approval tier State.Session.Mode reports
	// ("" when the front end has none).
	ApprovalMode string
	// BeforeClaim runs once the session is settled and before the continue check:
	// chat prints the session id, the context notices and runs SetupSession here.
	// A failure ends Open. nil skips it.
	BeforeClaim func(ctx context.Context, info OpenInfo) error
	// Kind is the registry Kind: "chat", "acp" or "web".
	Kind string
	// Register registers the session in the process registry (`suga ps`,
	// `suga send`), HoldLock takes the session lock for the session's lifetime and
	// Claim runs the continue check of an existing session.
	Register, HoldLock, Claim bool
	// Takeover asks a live owner of a continued session to leave; Interactive
	// marks a continued session as used interactively.
	Takeover, Interactive bool
	// Hooks runs the session's hooks (nil: none); Open records every run as a
	// trace event. StopBackground runs each Stop hook as a background task of
	// Tasks.
	Hooks          sugahooks.Client
	StopBackground bool
	// Tasks are the background tasks of the session; TaskWake signals a task end
	// that should start a turn when the session is idle (nil: never) and
	// OnTaskNotices sees the notices the next turn takes (nil: nobody).
	Tasks         *tasks.Manager
	TaskWake      <-chan struct{}
	OnTaskNotices func([]tasks.Info)
	// Idle configures the idle consolidation (zero value: none).
	Idle IdleOptions
	// Frontend receives every notice; it may also implement ExitHooks and
	// DeliveryHooks.
	Frontend Frontend
	// Asker is the runtime's approval asker; Open binds the session's own asker
	// to it (questions go to Frontend.Ask with an ID, see askBinding) and Close
	// unbinds it. nil binds nothing (ACP, run).
	Asker *tools.BindableAsker
	// CanAsk says, on every question, whether a person can answer it now; nil is
	// false, so the question is refused with tools.ErrCannotAsk and the front
	// end is not called.
	CanAsk func() bool
	// SetCallRewriter installs the pre-decision rewriter of the runtime's approval
	// layer: Open hands it the PreToolUse gate when Hooks carries one. nil
	// installs no gate.
	SetCallRewriter func(tools.CallRewriter)
	// Translator words the PreToolUse refusals the model reads; nil is the
	// Chinese compatibility text.
	Translator i18n.Translator
}

// ExitHooks is what a Frontend implements to take part in Session.Close: it
// reports the state only it holds and performs the steps only it can. The
// inserted messages Run dropped and the hook reply that was never delivered are
// the host's own (counted by Run, the Stop wait Run holds is interrupted by the
// exit itself), so the front end does not report them.
type ExitHooks interface {
	// ExitCounts reports the follow-ups the front end queued and did not run, and
	// whether "!!" results are still pending.
	ExitCounts() (followUps int, localPending bool)
	// ExitStep runs a front-end step at its place in the exit sequence.
	ExitStep(step string)
}

// Exit steps passed to ExitHooks.ExitStep, in the order Close runs them.
const (
	StepUnbindAsker  = "unbind_asker"
	StepRestoreTitle = "restore_title"
	StepCloseInput   = "close_input"
)

// DeliveryHooks lets a Frontend add what only it knows to a delivery.
type DeliveryHooks interface {
	// DeliveryWarning is the text a sender gets when its pictures reach a model
	// that cannot see them ("" for none).
	DeliveryWarning(images int) string
}

// KindChat is the registry Kind of a terminal chat (OpenOptions.Kind), so a
// front end names it without importing the registry package.
const KindChat = personalprocess.KindChat

// KindWeb is the registry Kind of a session a web front end hosts
// (OpenOptions.Kind), so the front end names it without importing the registry
// package.
const KindWeb = personalprocess.KindWeb

var (
	// ErrDiscarded is the settlement of a delivery or inserted message the session
	// dropped (a cancelled turn, an exit).
	ErrDiscarded = personalprocess.ErrDiscarded
	// ErrSessionLive is the continue check's refusal: another live process hosts
	// the session. The ClaimError carries the details; the front end words them.
	ErrSessionLive = errors.New("session is live in another process")
	// ErrTakenOver is the cancel cause of a session another process took over.
	ErrTakenOver = errors.New("session taken over")
)
