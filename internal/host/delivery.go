package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/internal/personal/store"
	"github.com/inhere/suga/pkg/agentcore"
)

// Queued is one message of another session (or `suga send`) waiting in the
// Inbox for a turn of its own: the line the model reads, the pictures it carries
// and the channel its sender's receipt travels on.
type Queued struct {
	Line string
	// From is the source label the message arrived with.
	From     string
	Injected bool
	// Settled (deliveries only) reports the final fate of a queued delivery: nil once it starts
	// a turn, an error if it is discarded at exit. Buffered(1); nil when nobody waits.
	Settled chan error
	// Images (deliveries only) are the pictures a `suga send --image` message
	// carries; they ride with the turn this delivery starts.
	Images []agentcore.ImagePart
	// FromName and Hops (deliveries of a session message only) are the sender's
	// short name and the automatic-reply depth of the message (design
	// session_message): the turn this delivery starts runs at that depth.
	FromName string
	Hops     int
	// ID is the sender's message ID (design session-message-delivery D1): it names
	// the delivery in the state table a status query reads.
	ID string
	// DeferSettle (a --wait-processed delivery) defers its receipt to the end of the
	// turn that runs it; a --wait delivery is settled when it is taken (Taken).
	DeferSettle bool
}

// Settle reports the delivery's final fate to a waiting sender; never blocks.
func (e Queued) Settle(err error) {
	if e.Settled == nil {
		return
	}
	select {
	case e.Settled <- err:
	default:
	}
}

// Taken reports the moment the host takes the delivery off the queue: a --wait sender
// learns now that its message starts a turn, while a --wait-processed sender waits
// for the end of that turn (Inbox.Settle).
func (e Queued) Taken() {
	if !e.DeferSettle {
		e.Settle(nil)
	}
}

// The message state table of the Inbox (design session-message-delivery
// D1/D4): which IDs this process took, their latest state, the duplicates waiting for
// it, and the exit path that reports what never ran.

// Enqueue is what every delivery entry point runs: it dedupes the message by ID
// and queues it. The caller has labelled the line and checked the text.
func (i *Inbox) Enqueue(d Queued) (bool, <-chan error, error) {
	queued, settled, err := i.enqueue(d)
	if err == nil {
		i.changed()
	}
	return queued, settled, err
}

func (i *Inbox) enqueue(d Queued) (bool, <-chan error, error) {
	id, waitProcessed := d.ID, d.DeferSettle
	// Hold mu across the closed check and the enqueue so DiscardQueued cannot miss a delivery.
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.closed {
		return false, nil, personalprocess.ErrSessionClosed
	}
	if id != "" {
		if i.deliveryStates == nil {
			i.deliveryStates = make(map[string]string)
		}
		if i.deliverySeen == nil {
			i.deliverySeen = make(map[string]struct{})
		}
		if _, seen := i.deliverySeen[id]; seen {
			// A message whose ID this process already took is not queued again (design
			// D2: at most once). The sender reads the ack of the first copy, and a
			// status query names this ID.
			state := i.deliveryStates[id]
			if !waitProcessed {
				// A --wait or plain duplicate reads the first copy's ack only, as before.
				return state == personalprocess.StateQueued || state == personalprocess.StateSteered, nil, nil
			}
			// The duplicate gets the first copy's fate too: at once when it is
			// final, else when the first copy settles. Without a settled channel a
			// --wait-processed sender would read a closed connection ("not online").
			return true, i.duplicateSettledLocked(id, state), nil
		}
		i.deliverySeen[id] = struct{}{}
	}
	queued := i.busy || i.queueWhenIdle || len(i.deliveries) > 0
	select {
	case i.deliveries <- d:
		i.recordDeliveryStateLocked(id, personalprocess.StateQueued)
		return queued, d.Settled, nil
	default:
		// A refused message never entered the queue, so its ID is free again.
		delete(i.deliverySeen, id)
		return true, nil, personalprocess.ErrQueueFull
	}
}

// DeliveryDuplicate reports whether id is already known to this process. For a
// --wait-processed duplicate it also returns the channel that follows the first
// message's fate (final at once, else when that message settles), as Enqueue's
// duplicate branch does. A new ID returns dup=false.
func (i *Inbox) DeliveryDuplicate(id string, waitProcessed bool) (state string, settled <-chan error, dup bool) {
	if id == "" {
		return "", nil, false
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if _, seen := i.deliverySeen[id]; !seen {
		return "", nil, false
	}
	state = i.deliveryStates[id]
	if !waitProcessed {
		return state, nil, true
	}
	return state, i.duplicateSettledLocked(id, state), true
}

// duplicateSettledLocked returns the channel a --wait-processed duplicate waits
// on for id's fate: it carries the state's error at once when the state is
// final, else the waiter is woken when the first message settles. i.mu held.
func (i *Inbox) duplicateSettledLocked(id, state string) <-chan error {
	dup := make(chan error, 1)
	if err, final := deliveryStateErr(state); final {
		dup <- err
		return dup
	}
	if i.deliveryWaiters == nil {
		i.deliveryWaiters = make(map[string][]chan error)
	}
	i.deliveryWaiters[id] = append(i.deliveryWaiters[id], dup)
	return dup
}

// maxDeliveryStates is how many message IDs the state table keeps: a long chat must
// not grow it without bound, and an ID older than that is reported as unknown (the
// same answer a restarted chat gives).
const maxDeliveryStates = 1000

// RecordDeliveryState remembers the state of one message ID for a status query
// (`session_message action=status`, design D3).
func (i *Inbox) RecordDeliveryState(id, state string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.recordDeliveryStateLocked(id, state)
}

// recordDeliveryStateLocked is RecordDeliveryState with mu held.
func (i *Inbox) recordDeliveryStateLocked(id, state string) {
	if id == "" {
		return
	}
	if i.deliveryStates == nil {
		i.deliveryStates = make(map[string]string)
	}
	if i.deliverySeen == nil {
		i.deliverySeen = make(map[string]struct{})
	}
	if _, known := i.deliveryStates[id]; !known {
		i.deliveryOrder = append(i.deliveryOrder, id)
		// The oldest ID leaves the table (and the dedupe set) once the cap is reached.
		for len(i.deliveryOrder) > maxDeliveryStates {
			oldest := i.deliveryOrder[0]
			i.deliveryOrder = i.deliveryOrder[1:]
			delete(i.deliveryStates, oldest)
			delete(i.deliverySeen, oldest)
		}
	}
	i.deliveryStates[id] = state
	// An ID recorded here (a held or steered message) was taken by this process
	// too: a retry of it must not be queued or inserted a second time.
	i.deliverySeen[id] = struct{}{}
	// Duplicates of this ID waiting for its fate learn it now.
	if err, final := deliveryStateErr(state); final {
		for _, ch := range i.deliveryWaiters[id] {
			select {
			case ch <- err:
			default:
			}
		}
		delete(i.deliveryWaiters, id)
	}
}

// deliveryStateErr maps a recorded message state to the error a settled channel
// carries for it (nil processed, ErrHeld, ErrFailed, ErrDiscarded); final is
// false while the message has not reached such a state.
func deliveryStateErr(state string) (err error, final bool) {
	switch state {
	case personalprocess.StateProcessed:
		return nil, true
	case personalprocess.StateHeld:
		return personalprocess.ErrHeld, true
	case personalprocess.StateFailed:
		return personalprocess.ErrFailed, true
	case personalprocess.StateDiscarded:
		return personalprocess.ErrDiscarded, true
	}
	return nil, false
}

// DeliveryState answers the state of one message ID of this process: ok=false for an
// ID it never saw (the restart case a sender must be told about).
func (i *Inbox) DeliveryState(id string) (string, bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	state, ok := i.deliveryStates[id]
	return state, ok
}

// DiscardQueued refuses further deliveries and fails every message still queued (its sender,
// if waiting, learns it was not delivered). It returns how many were dropped.
func (i *Inbox) DiscardQueued() int {
	n := i.discardQueued()
	if n > 0 {
		i.changed()
	}
	return n
}

// PendingDeliveries is the number of queued deliveries not yet taken.
func (i *Inbox) PendingDeliveries() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.deliveries)
}

func (i *Inbox) discardQueued() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.closed = true
	n := 0
	for {
		select {
		case event := <-i.deliveries:
			i.recordDeliveryStateLocked(event.ID, personalprocess.StateDiscarded)
			event.Settle(personalprocess.ErrDiscarded)
			n++
		default:
			return n
		}
	}
}

// Settle reports the fate of the messages a turn carried (design D2):
// a completed turn processed every one of them (heldIDs are the messages an earlier
// failure held for this turn, which it just ran as its context); a failed or
// cancelled turn failed them instead. What is still queued is the caller's to
// hold (HoldQueued) once it knows the failure is no exit.
func (i *Inbox) Settle(deliveries []Queued, heldIDs []string, completed bool) {
	for _, delivery := range deliveries {
		if completed {
			i.RecordDeliveryState(delivery.ID, personalprocess.StateProcessed)
			delivery.Settle(nil)
			continue
		}
		i.RecordDeliveryState(delivery.ID, personalprocess.StateFailed)
		delivery.Settle(personalprocess.ErrFailed)
	}
	if completed {
		for _, id := range heldIDs {
			i.RecordDeliveryState(id, personalprocess.StateProcessed)
		}
	}
}

// HoldQueued is the failure barrier (design D2): the messages a failed turn
// never took leave the queue as held, handed to hold one by one, so the person's
// next turn carries them instead of a retry loop with the sender. It returns how
// many were moved.
func (i *Inbox) HoldQueued(hold func(Queued)) int {
	moved := i.holdQueued(hold)
	if moved > 0 {
		i.changed()
	}
	return moved
}

func (i *Inbox) holdQueued(hold func(Queued)) int {
	moved := 0
	for {
		select {
		case delivery := <-i.deliveries:
			i.RecordDeliveryState(delivery.ID, personalprocess.StateHeld)
			delivery.Settle(personalprocess.ErrHeld)
			hold(delivery)
			moved++
		default:
			return moved
		}
	}
}

// Take pops the oldest queued delivery without blocking.
func (i *Inbox) Take() (Queued, bool) {
	select {
	case d := <-i.deliveries:
		i.changed()
		return d, true
	default:
		return Queued{}, false
	}
}

// Pending is how many deliveries wait in the queue.
func (i *Inbox) Pending() int { return len(i.deliveries) }

// Receiving images of a `suga send --image` message (design send --image D1/D3).
//
// The sender writes every picture into this session's own images directory and
// the request names it by reference only, so the receiver checks each file
// before the picture enters the message: it must live below the session's images
// directory and its bytes must still hash to the sha256 the sender named. One
// bad reference refuses the whole message - a turn that silently answers without
// a picture is worse than a delivery the sender can repeat.

// maxDeliveredImageBytes bounds what a verified file may hold; a stored image is
// already limited when written, this catches a corrupt one.
const maxDeliveredImageBytes = 20 << 20

// VerifyDeliveryImages turns the references of one delivery into image parts
// that carry no bytes (the request view reads them back from the session
// directory, images.go). It fails with ErrImageRejected for a reference that
// escapes the images directory, a missing file, or a sha256 mismatch.
func VerifyDeliveryImages(sessionsDir, sessionID string, refs []personalprocess.ImageRef) ([]agentcore.ImagePart, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	if sessionsDir == "" || sessionID == "" {
		return nil, fmt.Errorf("%w: 本会话没有图片目录", personalprocess.ErrImageRejected)
	}
	imagesDir := store.SessionImagesDir(sessionsDir, sessionID)
	parts := make([]agentcore.ImagePart, 0, len(refs))
	for i, ref := range refs {
		path, ok := deliveredImagePath(imagesDir, ref.Ref)
		if !ok {
			return nil, fmt.Errorf("%w: 第 %d 张图片的引用 %q 不在本会话的图片目录里", personalprocess.ErrImageRejected, i+1, ref.Ref)
		}
		data, err := readDeliveredImage(path)
		if err != nil {
			return nil, fmt.Errorf("%w: 第 %d 张图片（%s）读取失败：%v", personalprocess.ErrImageRejected, i+1, ref.Ref, err)
		}
		if ref.SHA256 == "" || imageDigest(data) != ref.SHA256 {
			return nil, fmt.Errorf("%w: 第 %d 张图片（%s）的内容与声明的 sha256 不一致", personalprocess.ErrImageRejected, i+1, ref.Ref)
		}
		mediaType := ref.MediaType
		if mediaType == "" {
			mediaType = store.MediaTypeForRef(ref.Ref)
		}
		parts = append(parts, agentcore.ImagePart{Ref: ref.Ref, SHA256: ref.SHA256, MediaType: mediaType,
			Width: ref.Width, Height: ref.Height})
	}
	return parts, nil
}

// deliveredImagePath resolves a reference below the session's images directory;
// an absolute path, a ".." or anything outside images/ is refused.
func deliveredImagePath(imagesDir, ref string) (string, bool) {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(ref)))
	if ref == "" || filepath.IsAbs(ref) || !strings.HasPrefix(clean, store.ImageDirName+"/") {
		return "", false
	}
	return filepath.Join(imagesDir, filepath.FromSlash(filepath.Base(clean))), true
}

// readDeliveredImage reads one file, bounded by maxDeliveredImageBytes so a
// corrupt file cannot be read whole.
func readDeliveredImage(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxDeliveredImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDeliveredImageBytes {
		return nil, fmt.Errorf("图片文件超过 %d 字节", maxDeliveredImageBytes)
	}
	return data, nil
}

// imageDigest is the sha256 hex of one picture (the name the store gives it).
func imageDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
