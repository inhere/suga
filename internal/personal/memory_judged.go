package personal

// Judge-approved memory writes, remembered per session (design 2026-12-07
// judged-memory-visibility). The wiring layer only connects the calls; the
// state lives here so that wiring stays assembly-only.
//
// Flow: the judge layer clears the slot on entry and sets it right before it
// lets a write through; the provenance Record of the successful write matches
// the slot (scope + fingerprint) and notes a "hit"; RecordMemoryEvent turns the
// hit of an add into the table entry and the event attributes.

import (
	"strings"
	"sync"

	"github.com/inhere/suga/pkg/agentcore/memory"
	"github.com/inhere/suga/pkg/agentcore/redact"
)

const (
	// judgedTableCap is the per-session table limit; the oldest entry goes first.
	judgedTableCap = 256
	// judgedTitleMax is the longest title (in runes) put on a trace event.
	judgedTitleMax = 120
)

// judgedKey identifies a memory entry inside one session: scope kind + id.
type judgedKey struct{ scopeKind, id string }

// judgedPending is the one slot per session: the write the judge just allowed.
type judgedPending struct{ scopeKind, fp, title string }

// judgedHit is the write the last Record matched against the slot.
type judgedHit struct {
	key   judgedKey
	title string
}

// judgedSession is the state of one session.
type judgedSession struct {
	pending *judgedPending
	hit     *judgedHit
	table   map[judgedKey]string
	order   []judgedKey // insertion order, for eviction
}

// judgedMemory is guarded by one mutex; calls come from tool goroutines.
type judgedMemory struct {
	mu       sync.Mutex
	sessions map[string]*judgedSession
}

func newJudgedMemory() *judgedMemory { return &judgedMemory{sessions: map[string]*judgedSession{}} }

// of returns the session state, creating it; the caller holds mu.
func (j *judgedMemory) of(session string) *judgedSession {
	s := j.sessions[session]
	if s == nil {
		s = &judgedSession{table: map[judgedKey]string{}}
		j.sessions[session] = s
	}
	return s
}

// drop removes one table entry; the caller holds mu.
func (s *judgedSession) drop(k judgedKey) {
	if _, ok := s.table[k]; !ok {
		return
	}
	delete(s.table, k)
	for i, o := range s.order {
		if o == k {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
}

// put adds an entry, evicting the oldest ones over the cap; the caller holds mu.
func (s *judgedSession) put(k judgedKey, title string) {
	s.drop(k)
	s.table[k] = title
	s.order = append(s.order, k)
	for len(s.order) > judgedTableCap {
		delete(s.table, s.order[0])
		s.order = s.order[1:]
	}
}

// ClearJudgedPending empties the session's pending slot (called on entering the
// judge, so a slot left by a failed write cannot match a later write).
func (r *Runner) ClearJudgedPending(session string) {
	if r == nil || r.rec == nil || r.rec.judged == nil || session == "" {
		return
	}
	j := r.rec.judged
	j.mu.Lock()
	defer j.mu.Unlock()
	j.of(session).pending = nil
}

// SetJudgedPending records the write the judge allows without asking; fp is the
// fingerprint of the sanitized title and body.
func (r *Runner) SetJudgedPending(session, scopeKind, title, fp string) {
	if r == nil || r.rec == nil || r.rec.judged == nil || session == "" {
		return
	}
	j := r.rec.judged
	j.mu.Lock()
	defer j.mu.Unlock()
	j.of(session).pending = &judgedPending{scopeKind: scopeKind, fp: fp, title: title}
}

// MatchJudgedWrite is called by the provenance Record of every successful
// add/replace (Record does not know the action). A slot with the same scope and
// fingerprint makes this write a "hit"; the slot is emptied either way, so it
// is valid for the one write that follows it only.
func (r *Runner) MatchJudgedWrite(session, scopeKind, id, fp string) {
	if r == nil || r.rec == nil || r.rec.judged == nil || session == "" {
		return
	}
	j := r.rec.judged
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.of(session)
	p := s.pending
	s.pending, s.hit = nil, nil
	if p != nil && p.scopeKind == scopeKind && p.fp == fp {
		s.hit = &judgedHit{key: judgedKey{scopeKind, id}, title: p.title}
	}
}

// JudgedMemory reports whether the entry was added by a judge-approved write in
// this session (the chat end line asks it).
func (r *Runner) JudgedMemory(session, scopeKind, id string) bool {
	if r == nil || r.rec == nil || r.rec.judged == nil {
		return false
	}
	j := r.rec.judged
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.sessions[session]
	if s == nil {
		return false
	}
	_, ok := s.table[judgedKey{scopeKind, id}]
	return ok
}

// judgedEventTitle is the title put on the trace event: secrets removed,
// at most judgedTitleMax runes.
func judgedEventTitle(title string) string {
	title = strings.TrimSpace(redact.Secrets(title))
	if r := []rune(title); len(r) > judgedTitleMax {
		return string(r[:judgedTitleMax])
	}
	return title
}

// judgedNote is RecordMemoryEvent's bookkeeping for a memory_write event. An
// add that the last Record matched enters the table and returns the event
// attributes; every other write (unmatched add, replace, remove) removes the
// entry of the same {scope, id}, so a later write of that id is never marked.
func (r *Runner) judgedNote(session string, ev memory.Event) map[string]any {
	if r == nil || r.rec == nil || r.rec.judged == nil || session == "" || ev.Type != memory.EventWrite {
		return nil
	}
	j := r.rec.judged
	j.mu.Lock()
	defer j.mu.Unlock()
	s := j.of(session)
	hit := s.hit
	s.hit = nil
	key := judgedKey{ev.Scope.Kind, ev.ID}
	if ev.Action == memory.ActionAdd && hit != nil && hit.key == key {
		s.put(key, hit.title)
		return map[string]any{"approved_by": "judge", "title": judgedEventTitle(hit.title)}
	}
	s.drop(key)
	return nil
}
