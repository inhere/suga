package personal

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

var timelineBase = time.Date(2026, 11, 30, 9, 0, 0, 0, time.Local)

// tn builds a timeline node at seq (minutes after timelineBase = seq).
func tn(seq int64, kind, turn, text string) timelineNode {
	return timelineNode{Seq: seq, TimelineEntry: native.TimelineEntry{
		At: timelineBase.Add(time.Duration(seq) * time.Minute), Turn: turn, Kind: kind, Text: text}}
}

func tlLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestHandoffTimeline(t *testing.T) {
	t.Run("bounded to the anchor and the newest 11", func(t *testing.T) { // case 16
		var nodes []timelineNode
		for i := int64(1); i <= 20; i++ {
			nodes = append(nodes, tn(i, native.TimelineRequest, "t", fmt.Sprintf("request number %02d", i)))
		}
		lines := tlLines(handoffTimeline(nodes, map[int64]bool{}, ""))
		assert.Require(t, assert.Eq(t, 12, len(lines)))
		assert.StrContains(t, lines[0], "request number 01")
		assert.StrContains(t, lines[1], "request number 10")
		assert.StrContains(t, lines[11], "request number 20")
		assert.Eq(t, "- "+native.TimelineClock(nodes[0].At)+" request request number 01", lines[0])
	})

	t.Run("rune bound keeps the anchor", func(t *testing.T) { // case 17
		long := strings.Repeat("字", 395)
		var nodes []timelineNode
		for i := int64(1); i <= 8; i++ {
			nodes = append(nodes, tn(i, native.TimelineRequest, "t", fmt.Sprintf("%d", i)+long))
		}
		out := handoffTimeline(nodes, nil, "")
		assert.True(t, len([]rune(out)) <= 1600)
		lines := tlLines(out)
		assert.True(t, len(lines) < 8 && len(lines) >= 2)
		assert.StrContains(t, lines[0], " request 1字")
		assert.StrContains(t, lines[len(lines)-1], " request 8字") // newest kept
	})

	t.Run("recent requests are excluded", func(t *testing.T) { // case 18
		nodes := []timelineNode{
			tn(1, native.TimelineRequest, "t1", "the anchor request"),
			tn(2, native.TimelineRequest, "t1", "an older request"),
			tn(3, native.TimelineRequest, "t2", "继续"), // short, not in shown
			tn(4, native.TimelineRequest, "t3", "request shown one"),
			tn(5, native.TimelineRequest, "t4", "request cancelled turn"), // not in shown
			tn(6, native.TimelineRequest, "t5", "request shown two"),
		}
		shown := map[int64]bool{4: true, 6: true}
		out := handoffTimeline(nodes, shown, "")
		assert.StrContains(t, out, "the anchor request")
		assert.StrContains(t, out, "an older request")
		assert.StrContains(t, out, "request cancelled turn")
		assert.NotContains(t, out, "request shown")
		assert.NotContains(t, out, "继续")
		assert.Eq(t, 3, len(tlLines(out)))
	})
	t.Run("a short anchor is kept", func(t *testing.T) {
		nodes := []timelineNode{
			tn(1, native.TimelineRequest, "t1", "ok"),
			tn(2, native.TimelineRequest, "t2", "a real request"),
		}
		out := handoffTimeline(nodes, map[int64]bool{}, "")
		assert.StrContains(t, tlLines(out)[0], " request ok")
		assert.StrContains(t, out, "a real request")
	})
	t.Run("an anchor in shown is not listed", func(t *testing.T) {
		nodes := []timelineNode{
			tn(1, native.TimelineRequest, "t1", "the anchor request"),
			tn(2, native.TimelineMemory, "t1", "add project: x"),
		}
		out := handoffTimeline(nodes, map[int64]bool{1: true}, "")
		assert.NotContains(t, out, "anchor request")
		assert.Eq(t, 1, len(tlLines(out)))
	})
	t.Run("only a shown request: empty", func(t *testing.T) {
		nodes := []timelineNode{tn(1, native.TimelineRequest, "t1", "single request")}
		assert.Eq(t, "", handoffTimeline(nodes, map[int64]bool{1: true}, ""))
		assert.Eq(t, "", handoffTimeline(nil, nil, ""))
	})

	t.Run("plan and the turn's steers are left out", func(t *testing.T) { // case 19
		nodes := []timelineNode{
			tn(1, native.TimelineRequest, "t1", "the anchor request"),
			tn(2, native.TimelinePlan, "t1", "3 步"),
			tn(3, native.TimelineReply, "t1", "a reply"),
			tn(4, native.TimelineSteer, "t1", "steer of an old turn"),
			tn(5, native.TimelineSteer, "t2", "steer of the cut turn"),
			tn(6, native.TimelineSegment, "t2", "换段"),
		}
		out := handoffTimeline(nodes, map[int64]bool{}, "t2")
		assert.NotContains(t, out, " plan ")
		assert.NotContains(t, out, " reply ")
		assert.NotContains(t, out, "steer of the cut turn")
		assert.StrContains(t, out, "steer of an old turn")
		assert.StrContains(t, out, " segment 换段")
	})
}

// timelineFlow runs n distinct non-short requests through a session.
func timelineFlow(t *testing.T, runner *Runner, sid string, from, n int) string {
	t.Helper()
	for i := from; i < from+n; i++ {
		res, err := runner.Run(context.Background(), RunRequest{SessionID: sid, Prompt: fmt.Sprintf("work item number %d please", i)})
		assert.Require(t, assert.NoErr(t, err))
		sid = res.SessionID
	}
	return sid
}

// withoutTimelineSection drops the timeline section of a package text.
func withoutTimelineSection(text string) string {
	var kept []handoffSection
	for _, sec := range splitHandoffSections(text) {
		if strings.TrimSpace(sec.heading) != timelineSectionTitle {
			kept = append(kept, sec)
		}
	}
	return joinHandoffSections(kept)
}

func timelineBody(pkg string) string { return markdownSection(pkg, timelineSectionTitle) }

func TestSegmentTimeline(t *testing.T) {
	newRunner := func(t *testing.T) (*Runner, *scriptProv, context.Context) {
		repo := openObserveRepo(t)
		prov := &scriptProv{name: "main", normal: func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return finalText(fmt.Sprintf("reply-%d", n))
		}}
		runner := compactRunner(t, repo, prov, nil, func(c *Config) { c.ContextWindow, c.CompactReserveTokens = 100000, 1000 })
		return runner, prov, context.Background()
	}

	t.Run("anchor survives two breaks", func(t *testing.T) { // case 20
		runner, prov, ctx := newRunner(t)
		sid := timelineFlow(t, runner, "", 1, 5)
		_, err := runner.Compact(ctx, sid)
		assert.NoErr(t, err)
		timelineFlow(t, runner, sid, 6, 2)
		_, err = runner.Compact(ctx, sid)
		assert.NoErr(t, err)

		rec := latestSegment(t, runner.cfg.Repository, sid)
		body := timelineBody(rec.Summary)
		assert.Require(t, assert.NotEmpty(t, body))
		assert.StrContains(t, tlLines(strings.TrimSpace(body))[0], "work item number 1 please")
		assert.Eq(t, 1, strings.Count(rec.Summary, timelineSectionTitle))
		// The second summarizer call got the previous package without its timeline.
		assert.Require(t, assert.Eq(t, 2, len(prov.sumReqs)))
		assert.NotContains(t, previousPackage(prov.sumReqs[1]), timelineSectionTitle)
	})

	t.Run("clear: the anchor starts after the clear", func(t *testing.T) {
		runner, _, ctx := newRunner(t)
		sid := timelineFlow(t, runner, "", 1, 3)
		_, err := runner.ClearContext(ctx, sid)
		assert.NoErr(t, err)
		timelineFlow(t, runner, sid, 10, 5)
		_, err = runner.Compact(ctx, sid)
		assert.NoErr(t, err)

		rec := latestSegment(t, runner.cfg.Repository, sid)
		body := strings.TrimSpace(timelineBody(rec.Summary))
		assert.Require(t, assert.NotEmpty(t, body))
		assert.StrContains(t, tlLines(body)[0], "work item number 10 please")
		assert.NotContains(t, body, "work item number 1 please")
		assert.NotContains(t, body, "work item number 2 please")
	})

	t.Run("handoff reuse stays prefix and the package has the section", func(t *testing.T) { // case 22
		repo := openObserveRepo(t)
		prov := &reuseProv{main: func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
			return finalText(fmt.Sprintf("reply-%d", n))
		}, handoff: func(int, *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) { return finalText(reuseBody) }}
		runner := reusedRunner(t, repo, prov)
		sid := timelineFlow(t, runner, "", 1, 5)
		_, err := runner.Compact(context.Background(), sid)
		assert.NoErr(t, err)
		assert.Eq(t, []string{handoffReusePrefix}, handoffReuseAttrs(t, repo, sid))
		rec := latestSegment(t, repo, sid)
		assert.StrContains(t, timelineBody(rec.Summary), "work item number 1 please")
	})
}

func TestHandoffFromTimeline(t *testing.T) { // case 23
	repo := openObserveRepo(t)
	prov := &scriptProv{name: "main", normal: func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
		return finalText(fmt.Sprintf("reply-%d", n))
	}}
	runner := compactRunner(t, repo, prov, nil, func(c *Config) { c.ContextWindow, c.CompactReserveTokens = 100000, 1000 })
	ctx := context.Background()
	src := timelineFlow(t, runner, "", 1, 5)
	_, err := runner.Handoff(ctx, HandoffRequest{SourceID: src, NewID: "child-tl-session"})
	assert.NoErr(t, err)
	e, err := repo.LatestEntry(ctx, "child-tl-session", "handoff")
	assert.Require(t, assert.NoErr(t, err))
	assert.Require(t, assert.NotNil(t, e))
	assert.StrContains(t, string(e.JSON), timelineSectionTitle)
	assert.StrContains(t, string(e.JSON), "work item number 1 please")
}

func TestFoldPreviousPackageDropsTimeline(t *testing.T) { // case 21
	prev := "## 当前任务\n修解析器\n\n" + recentRequestsHeading + "\n1. fix it\n\n" + packagePlanHeading + "\n- ▶ a\n\n" +
		timelineSectionTitle + "\n- 09:00 request first\n- 09:01 memory add"
	t.Run("last section", func(t *testing.T) {
		got := foldPreviousPackage(prev, "")
		assert.NotContains(t, got, timelineSectionTitle)
		assert.NotContains(t, got, "09:00 request first")
		assert.NotContains(t, got, "09:01 memory")
		assert.StrContains(t, got, "修解析器")
		assert.StrContains(t, got, recentRequestsHeading+"\n1. fix it")
		assert.True(t, strings.HasSuffix(got, packagePlanHeading+"\n- ▶ a"))
	})
	t.Run("middle section", func(t *testing.T) {
		mid := "## 当前任务\nx\n\n" + timelineSectionTitle + "\n- 09:00 request first\n\n" + packagePlanHeading + "\n- ▶ a"
		// the join keeps a leading newline for the empty preamble section (existing behavior)
		got := strings.TrimPrefix(foldPreviousPackage(mid, ""), "\n")
		assert.Eq(t, "## 当前任务\nx\n\n"+packagePlanHeading+"\n- ▶ a", got)
	})
	t.Run("no timeline: unchanged", func(t *testing.T) {
		in := "## 当前任务\nx\n\n" + packagePlanHeading + "\n- ▶ a"
		assert.Eq(t, in, strings.TrimPrefix(foldPreviousPackage(in, ""), "\n"))
	})
}

func TestRenderPackageTimeline(t *testing.T) {
	got := renderPackage("body", []string{"r1"}, nil, `{"plan":[{"step":"s","status":"pending"}]}`, "- 09:00 request x")
	assert.True(t, strings.HasSuffix(got, packagePlanHeading+"\n- "+planSymbol("pending")+" s\n\n"+timelineSectionTitle+"\n- 09:00 request x"))
	assert.NotContains(t, renderPackage("body", nil, nil, "", ""), timelineSectionTitle)
}

// A small context window gets no timeline section; the threshold itself does.
func TestSegmentTimelineWindowGate(t *testing.T) {
	for _, tc := range []struct {
		window int
		want   bool
	}{{timelineMinWindow - 1, false}, {timelineMinWindow, true}} {
		t.Run(fmt.Sprintf("window_%d", tc.window), func(t *testing.T) {
			repo := openObserveRepo(t)
			prov := &scriptProv{name: "main", normal: func(n int, _ *agentcore.GenerateRequest) (*agentcore.GenerateResult, error) {
				return finalText(fmt.Sprintf("reply-%d", n))
			}}
			runner := compactRunner(t, repo, prov, nil, func(c *Config) { c.ContextWindow, c.CompactReserveTokens = tc.window, 1000 })
			sid := timelineFlow(t, runner, "", 1, 5)
			_, err := runner.Compact(context.Background(), sid)
			assert.NoErr(t, err)
			rec := latestSegment(t, repo, sid)
			assert.Eq(t, tc.want, strings.Contains(rec.Summary, timelineSectionTitle))
		})
	}
}
