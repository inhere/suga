package tools

import (
	"context"
	"sync"
)

// Permanent-remove confirmation.
//
// file_remove normally moves content into the trash. A delete too big for the
// trash (tools.remove.trash_max_bytes) may only be deleted for good when a
// person said so for that very call. pkg/agentcore cannot depend on the host,
// so the confirmation travels in the call's context: the approval layer puts a
// fresh slot into the context of every call it runs (before the Approver
// decides), a host Approver that got the person's "yes" fills it
// (ConfirmPermanentRemove), and the tool reads it right before it deletes
// (PermanentRemoveConfirmed). A model cannot forge it: it is not part of the
// call arguments. Without an approval layer or without the host's answer the
// slot is absent or empty, so the tool refuses (fail closed): approval turned
// off, an SDK without an Approver, run, a non-interactive ACP client.

type permanentRemoveKey struct{}

// permanentRemoveSlot is the confirmation of one call: the absolute path the
// person agreed to delete permanently.
type permanentRemoveSlot struct {
	mu     sync.Mutex
	target string
}

// withPermanentRemoveSlot returns ctx carrying an empty slot; the approval
// layer calls it once per call.
func withPermanentRemoveSlot(ctx context.Context) context.Context {
	return context.WithValue(ctx, permanentRemoveKey{}, &permanentRemoveSlot{})
}

// ConfirmPermanentRemove records that a person confirmed deleting target (an
// absolute path) permanently in this call. It reports false when ctx has no
// slot (the call does not pass the approval layer), in which case nothing is
// confirmed. Only an Approver may call it, after an explicit yes.
func ConfirmPermanentRemove(ctx context.Context, target string) bool {
	slot, _ := ctx.Value(permanentRemoveKey{}).(*permanentRemoveSlot)
	if slot == nil || target == "" {
		return false
	}
	slot.mu.Lock()
	slot.target = target
	slot.mu.Unlock()
	return true
}

// PermanentRemoveConfirmed reports whether a person confirmed deleting target
// permanently in this call. The target is part of the check, so an answer given
// for one path never lets another one through.
func PermanentRemoveConfirmed(ctx context.Context, target string) bool {
	slot, _ := ctx.Value(permanentRemoveKey{}).(*permanentRemoveSlot)
	if slot == nil || target == "" {
		return false
	}
	slot.mu.Lock()
	defer slot.mu.Unlock()
	return slot.target == target
}

// ReportPermanentRemove records in ctx's approval report that a person
// confirmed a permanent delete of bytes bytes (trace: remove_permanent).
func ReportPermanentRemove(ctx context.Context, bytes int64) {
	if r, _ := ctx.Value(approvalReportKey{}).(*ApprovalReport); r != nil {
		r.PermanentRemove, r.PermanentBytes = true, bytes
	}
}
