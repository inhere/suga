package personal

import (
	"fmt"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// Handoff package timeline section (design D4): a short digest of the session
// that sits after the plan, so a new segment (or a `--from` session) still sees
// how the work began and what happened in between.
const (
	// timelineSectionTitle heads the section; foldPreviousPackage strips it.
	timelineSectionTitle = "## 时间线（精简）"
	// handoffTimelineNodes bounds the section's nodes, the anchor included.
	handoffTimelineNodes = 12
	// handoffTimelineRunes bounds the section's text (runes, newlines included).
	handoffTimelineRunes = 1600
	// timelineMinWindow: below this context window (tokens) a package carries no
	// timeline section; up to 1600 runes would eat too much of a small window.
	timelineMinWindow = 32_000
)

// handoffTimeline renders the section body from nodes (oldest first). shown is
// the seq set of the requests the package lists verbatim already and turnID the
// turn being cut ("" = none). Rules:
//   - the anchor is the first request node, kept even when it is a short
//     request; it is not listed again when shown has it;
//   - the rest are request/steer/memory/segment nodes, minus short requests,
//     minus requests in shown and minus the steers of turnID (the package has
//     them in its own section);
//   - newest nodes win when the node or rune bound is hit; the anchor stays.
//
// It returns "" when nothing is left.
func handoffTimeline(nodes []timelineNode, shown map[int64]bool, turnID string) string {
	var anchor *timelineNode
	for i := range nodes {
		if nodes[i].Kind == native.TimelineRequest {
			anchor = &nodes[i]
			break
		}
	}
	if anchor != nil && shown[anchor.Seq] {
		anchor = nil // the requests section has it already
	}

	var cands []timelineNode
	for _, n := range nodes {
		if anchor != nil && n.Seq == anchor.Seq {
			continue
		}
		switch n.Kind {
		case native.TimelineRequest:
			if shown[n.Seq] || isFillerRequest(n.Text) {
				continue
			}
		case native.TimelineSteer:
			if turnID != "" && n.Turn == turnID {
				continue
			}
		case native.TimelineMemory, native.TimelineSegment:
		default:
			continue
		}
		cands = append(cands, n)
	}

	used, count := 0, 0
	if anchor != nil { // the anchor takes its share first
		used, count = len([]rune(timelineLineText(*anchor)))+1, 1
	}
	from := len(cands) // cands[from:] are kept
	for i := len(cands) - 1; i >= 0 && count < handoffTimelineNodes; i-- {
		size := len([]rune(timelineLineText(cands[i]))) + 1
		if used+size > handoffTimelineRunes {
			break
		}
		used += size
		count++
		from = i
	}

	var lines []string
	if anchor != nil {
		lines = append(lines, timelineLineText(*anchor))
	}
	for _, n := range cands[from:] {
		lines = append(lines, timelineLineText(n))
	}
	return strings.Join(lines, "\n")
}

// timelineLineText renders one node as "- HH:MM kind text".
func timelineLineText(n timelineNode) string {
	return fmt.Sprintf("- %s %s %s", native.TimelineClock(n.At), n.Kind, n.Text)
}
