// Package host holds the front-end-neutral core of a hosted session: the types
// a front end (the terminal chat, the ACP server, later a web UI) and the host
// exchange. It must stay free of any terminal or transport package (see
// layering_test.go); words shown to a person are formatted by the front end,
// never here.
package host

import (
	"context"

	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

// Frontend is what a hosted session talks to. One session binds one Frontend
// at a time.
type Frontend interface {
	// Event receives a runner event (passed through with its MessageID) or a
	// host event (turn_input, turn_end).
	Event(Event)
	// Notice receives a host notification: a kind and its arguments; the front
	// end formats the words.
	Notice(Notice)
	// Ask puts an approval or confirmation question to the person (it is a
	// tools.Asker). It returns tools.ErrCannotAsk when nobody can answer.
	Ask(ctx context.Context, q tools.Question) (string, error)
	// State receives a whole snapshot of the session state, re-sent on change.
	State(State)
}

// EventKind tells which payload of an Event is set.
type EventKind string

const (
	// EventRun carries a runner event in Event.Run.
	EventRun EventKind = "run"
	// EventTurnInput carries the input that actually entered a turn.
	EventTurnInput EventKind = "turn_input"
	// EventTurnEnd closes every turn (normal, cancelled, failed, taken over).
	EventTurnEnd EventKind = "turn_end"
)

// Event is one update from the host to the front end.
type Event struct {
	Kind EventKind
	// Run is the runner's event, passed through unchanged (MessageID included);
	// set when Kind is EventRun.
	Run personal.Event
	// TurnInput is set when Kind is EventTurnInput.
	TurnInput *TurnInput
	// TurnEnd is set when Kind is EventTurnEnd.
	TurnEnd *TurnEnd
}

// TurnInput is the input that actually entered a turn, after merging.
type TurnInput struct {
	Text     string
	Source   Origin
	Injected bool
	// Merged is how many inputs were merged into this turn.
	Merged int
}

// TurnEnd reports how a turn ended.
type TurnEnd struct {
	// Status is the turn's final status (completed, cancelled, failed, ...).
	Status string
	// ErrKind is a coarse error category; empty when the turn did not fail.
	ErrKind string
	// Summary is a short error summary; empty when the turn did not fail.
	Summary string
}

// NoticeKind names a host notification.
type NoticeKind string

const (
	// NoticeDeliveryArrived: a message sent by another session starts a turn.
	NoticeDeliveryArrived NoticeKind = "delivery_arrived"
	// NoticeSteerReturned: inserted messages were handed back (not run in the turn).
	NoticeSteerReturned NoticeKind = "steer_returned"
	// NoticeHookNotice: a hook server returned a notice for the person.
	NoticeHookNotice NoticeKind = "hook_notice"
	// NoticeIdleStatus: the idle consolidation started, finished or failed.
	NoticeIdleStatus NoticeKind = "idle_status"
	// NoticeTaskFinished: a background task ended and its notice starts a turn.
	NoticeTaskFinished NoticeKind = "task_finished"
	// NoticeCompaction: the context was compacted by request.
	NoticeCompaction NoticeKind = "compaction"
	// NoticeTakenOver: another process took the session over.
	NoticeTakenOver NoticeKind = "taken_over"
	// NoticeRegisterFailed: the process record or session socket could not be set up.
	NoticeRegisterFailed NoticeKind = "register_failed"
	// NoticeExitWarning: something was dropped on exit; Args["what"] tells which.
	NoticeExitWarning NoticeKind = "exit_warning"
	// NoticeTookOver: this process took the session over from another one
	// (Args["session"], Args["others"] describe the old owners).
	NoticeTookOver NoticeKind = "took_over"
	// NoticeInteractiveMarkFailed: recording that the session was continued
	// interactively failed (Args["session"], Args["error"]); never fatal.
	NoticeInteractiveMarkFailed NoticeKind = "interactive_mark_failed"
	// NoticeNameSaveFailed: the generated short name could not be stored on the
	// session (Args["name"], Args["error"]); never fatal.
	NoticeNameSaveFailed NoticeKind = "name_save_failed"
	// NoticeNameTaken: the stored short name is in use by another process, so a
	// temporary one is used (Args["stored"], Args["name"]).
	NoticeNameTaken NoticeKind = "name_taken"
	// NoticeSessionQueued: a message of another session reached the reply limit
	// and waits for the person's next input (Args["from_name"], Args["hops"]).
	NoticeSessionQueued NoticeKind = "session_queued"
	// NoticeSteerFull: the running turn's steering inbox is full, so a message
	// sent with --steer was refused.
	NoticeSteerFull NoticeKind = "steer_full"
	// NoticeSteerWaiting: a message of `suga send --steer` was inserted into the
	// running turn and waits for its next model request (Args["text"]).
	NoticeSteerWaiting NoticeKind = "steer_waiting"
	// NoticeSteerDelivered: a model request carried an inserted message
	// (Args["text"]).
	NoticeSteerDelivered NoticeKind = "steer_delivered"
	// NoticeTitle: the session got its title (Args["title"]).
	NoticeTitle NoticeKind = "title"
	// NoticeLostReply: a Stop hook reply that arrived while the wait was being
	// interrupted joins the next turn as context (Args["text"], cut to 200
	// characters).
	NoticeLostReply NoticeKind = "lost_reply"
	// NoticeStopBackgroundFailed: the Stop hook could not start as a background
	// task (no task slot), so the session waits for it instead (Args["error"]).
	NoticeStopBackgroundFailed NoticeKind = "stop_background_failed"
)

// Values of Notice.Args["what"] for NoticeExitWarning.
const (
	ExitDiscardedQueue = "discarded_queue" // queued session messages were discarded (Args["n"])
	ExitHeldSession    = "held_session"    // session messages still held at the reply limit (Args["n"])
	ExitFollowUps      = "follow_ups"      // queued follow-ups were not run (Args["n"])
	ExitSteersDropped  = "steers_dropped"  // inserted messages were not run (Args["n"])
	ExitLocalContext   = "local_context"   // "!!" results were discarded
	ExitLostReply      = "lost_reply"      // a hook reply was not delivered (Args["text"])
)

// Notice is a host notification. Args carry the facts; the words are the front
// end's to format.
type Notice struct {
	Kind NoticeKind
	Args map[string]any
}

// Phase is where the session is in its turn cycle.
type Phase string

const (
	PhaseIdle     Phase = "idle"
	PhaseTurn     Phase = "turn"
	PhaseWaiting  Phase = "waiting"
	PhaseStopWait Phase = "stop_wait"
)

// State is a whole snapshot of what the chat front end reads.
type State struct {
	Phase   Phase
	Waiting Waiting
	Queue   Queue
	Tasks   Tasks
	Session SessionInfo
}

// Waiting names the question a turn is blocked on (empty ID: none).
type Waiting struct {
	ID     string
	CallID string
}

// Queue counts the pending inputs: Steer are the inserted messages the turn has
// not taken yet, FollowUp the front end's queued follow-ups, Deliveries the
// messages of other sessions waiting in the Inbox and Held the session messages
// held at the automatic-reply limit.
type Queue struct{ Steer, FollowUp, Deliveries, Held int }

// Tasks counts the background tasks.
type Tasks struct{ Running int }

// SessionInfo is the session facts the status line uses.
type SessionInfo struct{ ID, Title, Model, Mode, Cwd string }

// InputMode says how a person's input joins the session.
type InputMode string

const (
	ModeFollowUp InputMode = "follow_up"
	ModeSteer    InputMode = "steer"
)

// Origin is where an input came from (see the Source* constants).
type Origin string

const (
	SourceKeyboard Origin = "keyboard"
	SourceSend     Origin = "send"
	SourceTask     Origin = "task"
	SourceFollowUp Origin = "followup"
	SourceStopHook Origin = "stop_hook"
	// SourcePrompt is a request a client made of the session (an ACP prompt).
	SourcePrompt Origin = "prompt"
)

// Delivery names a queued message of another session that an input carries.
type Delivery struct {
	ID   string
	From string
}

// Input is one input offered to the session.
type Input struct {
	Text   string
	Images []agentcore.ImagePart
	Mode   InputMode
	Source Origin
	// Injected marks text that is never parsed as a command.
	Injected bool
	// Hops is the automatic-reply depth of a delivered message.
	Hops       int
	Deliveries []Delivery
}

// Disposition says where a submitted input went.
type Disposition string

const (
	DispositionStarted  Disposition = "started"  // began a new turn
	DispositionQueued   Disposition = "queued"   // waits for the turn to end
	DispositionSteered  Disposition = "steered"  // inserted into the running turn
	DispositionReturned Disposition = "returned" // not accepted by the turn; the text goes back
	DispositionRejected Disposition = "rejected" // the session is not taking input
)

// SubmitResult is the synchronous answer to Submit.
type SubmitResult struct {
	Accepted    bool
	Disposition Disposition
	ID          string
	// Text is the original text when Disposition is DispositionReturned.
	Text string
	// Err is personal.ErrSteerQueueFull when the turn's steering inbox was full
	// (Disposition is then DispositionReturned too).
	Err error
}

// InputSource is what a front end offers the host as its input: lines the
// person completed, activity (a first keystroke), and read errors. The front
// end converts its own key events into these types; the host never imports it.
type InputSource interface {
	// Lines delivers the completed inputs.
	Lines() <-chan Input
	// Activity signals any human activity (chat: the first keystroke).
	Activity() <-chan struct{}
	// Errors delivers keyboard read errors: Ctrl-C at the prompt is
	// ErrInterrupt, end of input is io.EOF; the front end decides to leave.
	Errors() <-chan error
	// AckActivity is called by the host once it has handled an activity.
	AckActivity()
	// CompleteLine is called by the host once it has handled a line.
	CompleteLine()
}
