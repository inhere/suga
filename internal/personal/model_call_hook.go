package personal

import (
	"context"
	"sync/atomic"

	"github.com/inhere/suga/pkg/agentcore"
)

// modelCallHook counts the model requests of one turn: the stream events of the
// n-th request carry MessageID <turnID>-n (see Runner.Run). It counts in
// BeforeModel because that runs once per request whatever the request streams;
// a provider's retries happen inside the request and do not count.
type modelCallHook struct {
	agentcore.NopHook
	n atomic.Int64
}

// BeforeModel moves the count to the request about to be sent.
func (h *modelCallHook) BeforeModel(context.Context, *agentcore.ModelEvent, *agentcore.Control) error {
	h.n.Add(1)
	return nil
}

// current is the number of the request in progress (1 for the first; 0 only
// before any request, which streams nothing).
func (h *modelCallHook) current() int64 { return h.n.Load() }
