package personal

import (
	"fmt"
	"time"

	"github.com/inhere/suga/pkg/agentcore"
)

// maxStepsWrapUp is the request-only instruction used when a turn reaches its
// step limit: the model answers from what it has instead of the turn failing
// and losing the work done so far. It must name the real reason (the step
// limit, not a timeout or an interruption) and make the model state it in the
// report: the reason is what a reader of a short answer needs.
func maxStepsWrapUp(maxSteps int) string {
	if maxSteps <= 0 {
		return ""
	}
	return fmt.Sprintf("已达到本轮的步数上限（%d 步）。不要再调用任何工具，直接根据目前已获得的信息回答。回答开头必须如实写明：本次是本轮步数上限（%d 步）收尾，不得写成超时、被中断或其它原因；然后说明已完成的部分、尚未完成的部分，以及继续时建议的下一步。", maxSteps, maxSteps)
}

// retryInfoOf reads a StreamEventRetry's metadata; nil for other events.
func retryInfoOf(ev agentcore.StreamEvent) *RetryInfo {
	if ev.Kind != agentcore.StreamEventRetry {
		return nil
	}
	info := &RetryInfo{}
	info.Attempt, _ = ev.Metadata["attempt"].(int)
	if ms, ok := ev.Metadata["wait_ms"].(int64); ok {
		info.Wait = time.Duration(ms) * time.Millisecond
	}
	info.Restart, _ = ev.Metadata["restart"].(bool)
	return info
}
