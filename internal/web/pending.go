package web

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/inhere/suga/internal/diffview"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

var (
	// errInvalidReply maps to 400 invalid_reply: the reply is none of the
	// question's options.
	errInvalidReply = errors.New("reply is not one of the question's options")
	// errAnswered maps to 409 answered: the question was answered (another tab
	// was first) or cancelled already.
	errAnswered = errors.New("the question is no longer waiting")
	// errNoPending maps to 404 not_found: this session never asked that question.
	errNoPending = errors.New("no such question")
)

// maxEndedKept bounds the ids remembered as ended (to tell 409 from 404).
const maxEndedKept = 256

// optionDTO is one answer of a question, as the host gave it.
type optionDTO struct {
	Reply    string `json:"reply"`
	Label    string `json:"label"`
	Category string `json:"category,omitempty"`
	Default  bool   `json:"default,omitempty"`
}

// pendingDTO is the pending event: a question that appears (state open, all
// fields) or ends (state answered or cancelled, qid only).
type pendingDTO struct {
	QID     string      `json:"qid"`
	State   string      `json:"state"`            // open | answered | cancelled
	Answer  string      `json:"answer,omitempty"` // the reply of an answered question
	CallID  string      `json:"call_id,omitempty"`
	Kind    string      `json:"kind,omitempty"`
	Tool    string      `json:"tool,omitempty"`
	Details []string    `json:"details,omitempty"`
	Source  string      `json:"source,omitempty"`
	Prompt  string      `json:"prompt,omitempty"`
	Diff    string      `json:"diff,omitempty"`
	Options []optionDTO `json:"options,omitempty"`
}

type pendingItem struct {
	dto     pendingDTO
	replies []string
	answer  chan string // cap 1: Answer never blocks
}

// pendingTable is the web front end's own table of the questions that wait for
// an answer: several can wait at once (parallel tools, a rule_persist after an
// approval), and State.Waiting only names the last. mu is a leaf lock.
type pendingTable struct {
	mu    sync.Mutex
	open  map[string]*pendingItem
	order []string // open ids, oldest first
	ended []string // ended ids, oldest first, capped
}

func (t *pendingTable) init() { t.open = map[string]*pendingItem{} }

// Ask puts the question to the page and waits for the answer. Nothing is held
// while it waits, and a cancelled ctx (turn cancelled, session closing or taken
// over) ends it with tools.ErrAskCancelled. With no page connected it waits
// all the same (the question is replayed to the next page that connects).
func (f *frontend) Ask(ctx context.Context, q tools.Question) (string, error) {
	it := &pendingItem{answer: make(chan string, 1)}
	it.dto = pendingDTO{QID: q.ID, State: "open", CallID: q.CallID, Kind: string(q.Kind), Tool: q.Tool,
		Details: q.Details, Source: q.Source, Prompt: q.Prompt, Diff: f.questionDiff(q)}
	for _, o := range q.Options {
		it.dto.Options = append(it.dto.Options, optionDTO{Reply: o.Reply, Label: o.Label, Category: string(o.Category), Default: o.Default})
		it.replies = append(it.replies, o.Reply)
	}
	t := &f.pend
	t.mu.Lock()
	t.open[q.ID] = it
	t.order = append(t.order, q.ID)
	t.mu.Unlock()
	f.emit("pending", it.dto)

	select {
	case reply := <-it.answer:
		return reply, nil
	case <-ctx.Done():
	}
	t.mu.Lock()
	if _, still := t.open[q.ID]; !still {
		// An answer won the race with the cancellation: honour it.
		t.mu.Unlock()
		return <-it.answer, nil
	}
	t.endLocked(q.ID)
	t.mu.Unlock()
	f.emit("pending", pendingDTO{QID: q.ID, State: "cancelled"})
	return "", tools.ErrAskCancelled
}

// Answer hands a page's reply to the waiting Ask. The reply must equal the
// Reply of one of the question's options (an empty Reply is a valid option);
// otherwise errInvalidReply. The first answer wins: a question already
// answered or cancelled gives errAnswered, one never asked errNoPending.
func (f *frontend) Answer(qid, reply string) error {
	t := &f.pend
	t.mu.Lock()
	it, ok := t.open[qid]
	if !ok {
		ended := slices.Contains(t.ended, qid)
		t.mu.Unlock()
		if ended {
			return errAnswered
		}
		return errNoPending
	}
	if !slices.Contains(it.replies, reply) {
		t.mu.Unlock()
		return errInvalidReply
	}
	t.endLocked(qid)
	it.answer <- reply
	t.mu.Unlock()
	f.emit("pending", pendingDTO{QID: qid, State: "answered", Answer: reply})
	return nil
}

// endLocked moves a question from open to ended. mu is held.
func (t *pendingTable) endLocked(qid string) {
	delete(t.open, qid)
	t.order = slices.DeleteFunc(t.order, func(id string) bool { return id == qid })
	t.ended = append(t.ended, qid)
	if len(t.ended) > maxEndedKept {
		t.ended = t.ended[len(t.ended)-maxEndedKept:]
	}
}

// Pending lists the questions still waiting, oldest first.
func (f *frontend) Pending() []pendingDTO {
	t := &f.pend
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]pendingDTO, 0, len(t.order))
	for _, id := range t.order {
		out = append(out, t.open[id].dto)
	}
	return out
}

// HasPending reports whether any question waits (the session list's amber dot).
func (f *frontend) HasPending() bool {
	f.pend.mu.Lock()
	defer f.pend.mu.Unlock()
	return len(f.pend.order) > 0
}

// openEvents are the pending events of every open question, for a stream that
// just connected.
func (t *pendingTable) openEvents() []streamEvent {
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []streamEvent
	for _, id := range t.order {
		data, err := json.Marshal(t.open[id].dto)
		if err == nil {
			out = append(out, streamEvent{Name: "pending", Data: data})
		}
	}
	return out
}

// questionDiff is the unified diff of the call the question is about, from the
// same diffview construction the terminal shows; empty when there is none. It
// reads the file before the tool runs and holds no lock.
func (f *frontend) questionDiff(q tools.Question) string {
	if len(q.Args) == 0 {
		return ""
	}
	cwd := q.Workspace
	if cwd == "" {
		cwd = f.stateCwd()
	}
	change, ok := diffview.Call(cwd, q.Tool, q.Args)
	if !ok || change == nil {
		return ""
	}
	lines := change.Lines()
	if len(lines) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("--- " + change.Rel + "\n+++ " + change.Rel + "\n")
	for _, l := range lines {
		switch l.Kind {
		case diffview.Add:
			b.WriteString("+")
		case diffview.Del:
			b.WriteString("-")
		case diffview.Context:
			b.WriteString(" ")
		}
		b.WriteString(l.Text + "\n")
	}
	return b.String()
}

func (f *frontend) stateCwd() string {
	f.stMu.Lock()
	defer f.stMu.Unlock()
	return f.state.Cwd
}
