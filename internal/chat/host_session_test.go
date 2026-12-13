package chat

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	sugahooks "github.com/inhere/suga/internal/hooks"
	"github.com/inhere/suga/internal/host"
	"github.com/inhere/suga/internal/personal"
	personalprocess "github.com/inhere/suga/internal/personal/process"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
)

// newTestSession is the host session of a chat state built without Run: it
// shares the input source's Inbox and notices go where chat's own do (the
// renderer, the input source and the error writer).
func newTestSession(t *testing.T, runner *personal.Runner, id string, source *chatInputSource, render *Renderer, out io.Writer) *host.Session {
	t.Helper()
	front := &termFrontend{render: render, w: out}
	if source != nil {
		front.input = source
	}
	sess := host.NewSessionOn(context.Background(), runner, id, front, source.inbox)
	t.Cleanup(func() { sess.Close(host.CloseExit) })
	return sess
}

// deliverMessage and deliverRequested are the session socket's delivery endpoints
// as the tests call them.
func (s *chatState) deliverMessage(mode, text, from, fromName string, hops int, refs []personalprocess.ImageRef) (personalprocess.Delivery, <-chan error, error) {
	return s.sess.Deliver(personalprocess.DeliverRequest{Mode: mode, Text: text, From: from, FromName: fromName, Hops: hops, Images: refs})
}

func (s *chatState) deliverRequested(req personalprocess.DeliverRequest) (personalprocess.Delivery, <-chan error, error) {
	return s.sess.Deliver(req)
}

func (s *chatState) heldSessionCount() int { return s.sess.HeldSessionCount() }

// newTestBackgroundStop is a background Stop over a task manager of its own.
func newTestBackgroundStop(t *testing.T, hooks sugahooks.Client) *host.BackgroundStop {
	t.Helper()
	dir := t.TempDir()
	m := tasks.NewManager(tasks.Config{Output: func(sid, id string) (string, string, error) {
		return filepath.Join(dir, id+".txt"), "out:" + sid + ":" + id, nil
	}})
	t.Cleanup(m.Close)
	return host.NewBackgroundStop(hooks, m, "s1")
}

// The delivery entry points of the input source as the tests call them: the
// receiving side itself is host.Session.EnqueueDelivery, which labels the
// message and queues it in the shared Inbox.

func (s *chatInputSource) Deliver(text, from string) (bool, error) {
	queued, _, err := s.DeliverWait(text, from)
	return queued, err
}

func (s *chatInputSource) DeliverWait(text, from string) (bool, <-chan error, error) {
	return s.DeliverImages(text, from, "", 0, nil)
}

func (s *chatInputSource) DeliverImages(text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	return s.enqueueDelivery("", false, text, from, fromName, hops, images)
}

func (s *chatInputSource) enqueueDelivery(id string, waitProcessed bool, text, from, fromName string, hops int, images []agentcore.ImagePart) (bool, <-chan error, error) {
	if strings.TrimSpace(text) == "" {
		return false, nil, fmt.Errorf("delivery text is empty")
	}
	settled := make(chan error, 1)
	return s.inbox.Enqueue(host.Queued{Line: host.DeliveryLineFor(text, from, fromName), From: from, Injected: true, Settled: settled, Images: images, FromName: fromName, Hops: hops, ID: id, DeferSettle: waitProcessed})
}

func deliveryLine(text, from string) string { return host.DeliveryLine(text, from) }

func deliveryLineFor(text, from, fromName string) string {
	return host.DeliveryLineFor(text, from, fromName)
}

// attachTestState does what Run does once the state exists: the host's delivery
// endpoint reaches the running turn through it, and the front end words what only
// it knows.
func attachTestState(state *chatState) {
	state.sess.Frontend().(*termFrontend).bindState(state)
	state.sess.SetTurnSteerer(state)
}
