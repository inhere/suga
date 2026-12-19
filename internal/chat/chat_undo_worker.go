package chat

// Worker checkpoints in chat (design D6): the checkpoint turns of a writable
// sub-agent are listed together with the main session's ones, and one worker is
// undone by its label (":undo w:<label>[.<turn>]"). The union of both lists lives
// here so chat_undo.go keeps one listing and one undo flow.

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/i18n"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore/tools"
)

const (
	// workerUndoPrefix starts the label argument of :undo (":undo w:w1").
	workerUndoPrefix = "w:"
	// undoWorkerBusyKey is the refusal of undoing a main-session turn while a
	// worker of the session still writes (its files are not the turn's to restore).
	undoWorkerBusyKey = "cmd.undo.worker.running"
	// undoWorkerRunningKey is the refusal of undoing a worker that still runs.
	undoWorkerRunningKey = "cmd.undo.worker.busy"
)

// runningWorkers lists the workers of this session that this process runs now;
// the test seam replaces the process registry.
var runningWorkers = func(sessionID string) []string { return personal.RunningWorkers(sessionID) }

// workerCheckpointsRead is the test seam of the worker checkpoint read: a chat
// test then needs no snapshot tree on disk.
var workerCheckpointsRead func(s *chatState) ([]personal.WorkerCheckpoint, error)

// workerCheckpoints lists the worker checkpoint turns of this session (design
// D6): read-only, so it works while a turn or a worker still runs.
func (s *chatState) workerCheckpoints() ([]personal.WorkerCheckpoint, error) {
	if workerCheckpointsRead != nil {
		return workerCheckpointsRead(s)
	}
	snapshots, sessionsDir, err := s.undoStore()
	if err != nil {
		return nil, err
	}
	return s.runner.UndoCore(snapshots, sessionsDir).WorkerCheckpoints(s.ctx, s.sessionID)
}

// parseWorkerUndoArg reads the label of ":undo w:<label>[.<turn>]". The label is
// the short name T3 allocated (six characters of the session id, with a -N
// suffix when two workers share the prefix), optionally followed by the turn
// number of a worker with several checkpoints (".2"). ok is false for an empty
// label, a turn number below 1, and a character a label cannot hold.
func parseWorkerUndoArg(field string) (string, bool) {
	label, ok := strings.CutPrefix(field, workerUndoPrefix)
	if !ok {
		return "", false
	}
	label = strings.TrimSpace(label)
	if label == "" {
		return "", false
	}
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '.':
		default:
			return "", false
		}
	}
	// WorkerCheckpoints numbers a multi-turn worker "<label>.<turn>"; a dot is
	// only a turn separator when a positive number follows it.
	base, turn, hasTurn := strings.Cut(label, ".")
	if hasTurn {
		if n, err := strconv.Atoi(turn); err != nil || n < 1 {
			return "", false
		}
	}
	// A label always holds more than dashes (AllocWorkerLabel takes its six
	// characters from the session id); a run of dashes names no worker.
	if !strings.ContainsFunc(base, func(r rune) bool { return r != '-' }) {
		return "", false
	}
	return label, true
}

// runUndoWorker restores the checkpoints of one worker of this session: the plan
// first, then the confirmation, then the restore, like the main-session undo. The
// unit is the worker's own checkpoint, since those are the files it wrote.
func (s *chatState) runUndoWorker(command undoCommand) {
	rows, err := s.workerCheckpoints()
	if err != nil {
		fmt.Fprintln(s.errWriter(), formatCommandError(s.tr(), undoCmd, err))
		return
	}
	selected := selectWorkerRows(rows, command.worker)
	if len(selected) == 0 {
		fmt.Fprintln(s.errWriter(), s.tr().T("cmd.undo.worker.none", map[string]any{"label": cleanText(workerUndoPrefix + command.worker)}))
		return
	}
	fmt.Fprintln(s.source, BuildUndoWorkerPlan(s.tr(), selected, command))
	if appconfig.ChatUndoConfirmEnabled() {
		if s.source.terminal == nil {
			fmt.Fprintln(s.source, s.tr().T("cmd.undo.cancelled.notty"))
			return
		}
		answer, askErr := s.source.Ask(s.ctx, "", s.tr().T(undoConfirmKey))
		if askErr != nil || !undoConfirmed(answer) {
			fmt.Fprintln(s.source, s.tr().T(undoCancelledKey))
			return
		}
	}
	snapshots, sessionsDir, err := s.undoStore()
	if err != nil {
		fmt.Fprintln(s.errWriter(), formatCommandError(s.tr(), undoCmd, err))
		return
	}
	result, err := s.runner.UndoCore(snapshots, sessionsDir).UndoWorker(s.ctx, s.sessionID, command.worker, command.force)
	if err != nil {
		// A worker of this process that still runs is refused by personal
		// (ErrWorkerRunning): the person waits for it or kills its task instead.
		if key := workerUndoErrorKey(err); key != "" {
			fmt.Fprintln(s.errWriter(), s.tr().T(key, map[string]any{"label": cleanText(workerUndoPrefix + command.worker)}))
			return
		}
		fmt.Fprintln(s.errWriter(), formatCommandError(s.tr(), undoCmd, err))
		return
	}
	s.clearNudgeEvidence() // the files it described are changed back
	fmt.Fprintln(s.source, BuildUndoResult(s.tr(), result, workerCheckpointRows(selected)))
}

// selectWorkerRows picks the worker checkpoint turns the label names: the turn
// its "." number selects, or every checkpoint of that worker.
func selectWorkerRows(rows []personal.WorkerCheckpoint, label string) []personal.WorkerCheckpoint {
	var out []personal.WorkerCheckpoint
	for _, row := range rows {
		if row.Label == label {
			return []personal.WorkerCheckpoint{row}
		}
	}
	for _, row := range rows {
		if strings.HasPrefix(row.Label, label+".") {
			out = append(out, row)
		}
	}
	return out
}

// workerCheckpointRows drops the worker part of the selected rows, so the undo
// result renders like any other.
func workerCheckpointRows(rows []personal.WorkerCheckpoint) []personal.Checkpoint {
	out := make([]personal.Checkpoint, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Checkpoint)
	}
	return out
}

// BuildCheckpointsAll renders the merged listing: the main session's turns and
// those of its workers, newest turn first, each worker row naming the :undo that
// takes it back.
func BuildCheckpointsAll(tr i18n.Translator, rows []personal.Checkpoint, workers []personal.WorkerCheckpoint) string {
	if len(rows) == 0 && len(workers) == 0 {
		return tr.T(undoNoHintKey)
	}
	var b strings.Builder
	b.WriteString(tr.T("cmd.undo.checkpoints.header") + "\n")
	totalFiles, totalBytes := 0, int64(0)
	for _, entry := range mergeCheckpointRows(rows, workers) {
		if entry.worker != nil {
			b.WriteString(workerRowText(tr, *entry.worker))
			totalFiles += entry.worker.Files
			totalBytes += entry.worker.Bytes
			continue
		}
		b.WriteString(checkpointRowText(tr, *entry.main))
		totalFiles += entry.main.Files
		totalBytes += entry.main.Bytes
	}
	b.WriteString(checkpointTotalText(tr, totalFiles, totalBytes))
	if hint := workerUndoHint(tr, workers); hint != "" {
		b.WriteString("\n" + hint)
	}
	return b.String()
}

// mergedCheckpoint is one row of the merged listing: a turn of the main session
// or a checkpoint turn of a worker.
type mergedCheckpoint struct {
	main   *personal.Checkpoint
	worker *personal.WorkerCheckpoint
	at     int64
}

// mergeCheckpointRows orders both lists by start time, newest first. The sort is
// stable, so rows of one instant keep the order their list gave them.
func mergeCheckpointRows(rows []personal.Checkpoint, workers []personal.WorkerCheckpoint) []mergedCheckpoint {
	merged := make([]mergedCheckpoint, 0, len(rows)+len(workers))
	for i := range rows {
		merged = append(merged, mergedCheckpoint{main: &rows[i], at: rows[i].StartedAt.UnixNano()})
	}
	for i := range workers {
		merged = append(merged, mergedCheckpoint{worker: &workers[i], at: workers[i].StartedAt.UnixNano()})
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].at > merged[j].at })
	return merged
}

// workerRowText is one worker checkpoint row: the counts of the turn listing, the
// label the undo takes ("w:w1") and, while the worker runs, that it waits.
func workerRowText(tr i18n.Translator, row personal.WorkerCheckpoint) string {
	var b strings.Builder
	b.WriteString("  " + tr.T("cmd.undo.checkpoints.worker_row", map[string]any{
		"label":   cleanText(workerUndoPrefix + row.Label),
		"started": row.StartedAt.Local().Format("01-02 15:04"),
		"calls":   row.Calls,
		"files":   row.Files,
		"bytes":   tools.HumanBytes(row.Bytes),
	}))
	if row.Running {
		b.WriteString("  " + tr.T("cmd.undo.state.running"))
	}
	if row.State == personal.SnapshotStateUndone {
		b.WriteString("  " + tr.T("cmd.undo.state.undone"))
	} else if row.State == personal.SnapshotStatePartial {
		b.WriteString("  " + tr.T("cmd.undo.state.partial"))
	}
	b.WriteByte('\n')
	for _, item := range row.Items {
		fmt.Fprintf(&b, "    %s %s%s%s\n", actionLabel(tr, item.Action), cleanText(item.Meta.Rel), sizeSuffix(item.Meta.Size), reasonSuffix(item.Reason))
	}
	return b.String()
}

// workerUndoHint names the commands that undo the listed worker checkpoints; an
// empty listing has nothing to hint.
func workerUndoHint(tr i18n.Translator, workers []personal.WorkerCheckpoint) string {
	labels := workerLabels(workers)
	if len(labels) == 0 {
		return ""
	}
	return tr.T("cmd.undo.checkpoints.worker_hint", map[string]any{"labels": strings.Join(labels, "、")})
}

// workerLabels lists the undo labels of the worker checkpoints in listing order,
// each worker once.
func workerLabels(workers []personal.WorkerCheckpoint) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(workers))
	for _, row := range workers {
		label := workerUndoPrefix + row.Label
		if seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return out
}

// BuildUndoWorkerPlan renders what ":undo w:<label>" would restore: the rows of
// that worker, their items marked like any undo plan (a conflict is skipped
// unless forced).
func BuildUndoWorkerPlan(tr i18n.Translator, rows []personal.WorkerCheckpoint, command undoCommand) string {
	var b strings.Builder
	for i, row := range rows {
		if i == 0 {
			b.WriteString(tr.T("cmd.undo.worker.plan.header", map[string]any{
				"label": cleanText(workerUndoPrefix + row.Label),
				"turn":  cleanText(row.TurnID),
				"force": forceSuffix(tr, command.force),
			}) + "\n")
			b.WriteString(tr.T("cmd.undo.worker.plan.note") + "\n")
		}
		for _, item := range row.Items {
			action, reason := item.Action, item.Reason
			if item.Conflict {
				// A target changed after the snapshot is skipped unless forced, the
				// same rule the main-session plan shows.
				reason = tr.T(undoConflictKey)
				if !command.force {
					action = personal.CheckpointActionSkip
				}
			}
			fmt.Fprintf(&b, "  %s %s%s%s\n", actionLabel(tr, action), cleanText(item.Meta.Rel), sizeSuffix(item.Meta.Size), reasonSuffix(reason))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// workerUndoErrorKey is the catalog key of a refused worker undo: a worker that
// still runs in this process. Every other failure is shown as it is.
func workerUndoErrorKey(err error) string {
	if errors.Is(err, personal.ErrWorkerRunning) {
		return undoWorkerRunningKey
	}
	return ""
}

// workerCheckpointsSince keeps the worker checkpoints that started at or after
// point: those are the ones a rewind to that point left in place.
func workerCheckpointsSince(rows []personal.WorkerCheckpoint, point time.Time) []personal.WorkerCheckpoint {
	out := make([]personal.WorkerCheckpoint, 0, len(rows))
	for _, row := range rows {
		if !row.StartedAt.Before(point) {
			out = append(out, row)
		}
	}
	return out
}

// BuildRewindWorkerNote lists the worker checkpoints a rewind left on disk, with
// the :undo that takes each back (design D6: :rewind does not touch what a worker
// wrote, so it must say what it left behind).
func BuildRewindWorkerNote(tr i18n.Translator, rows []personal.WorkerCheckpoint) string {
	labels := workerLabels(rows)
	if len(labels) == 0 {
		return ""
	}
	return tr.T("cmd.rewind.worker.note", map[string]any{"labels": strings.Join(labels, "、")})
}
