package personal

import (
	"context"
	"strings"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal/store"
)

// agentRunner is a runner opened with an --agent definition body (AgentMeta
// non-nil is what marks "an agent is in use").
func agentRunner(t *testing.T, repo *store.Store, prov *scriptProv, body, appendText string) *Runner {
	t.Helper()
	return compactRunner(t, repo, prov, nil, func(c *Config) {
		c.AgentPrompt, c.AgentMeta = body, map[string]any{"name": "rev", "source": "project .suga/agents/rev.md"}
		c.AppendSystemPrompt = appendText
	})
}

// TestAgentPromptSection: the definition body is its own section before the
// additional instructions, and the session records the agent.
func TestAgentPromptSection(t *testing.T) {
	repo := openObserveRepo(t)
	prov := okProvider()
	runner := agentRunner(t, repo, prov, "AGENT-BODY", "APPEND-TEXT")
	first, err := runner.Run(context.Background(), RunRequest{Prompt: "one"})
	assert.Require(t, assert.NoErr(t, err))

	seg := segmentText(lastRequest(prov))
	assert.StrContains(t, seg, agentHeading+"\n\nAGENT-BODY")
	assert.StrContains(t, seg, appendHeading+"\n\nAPPEND-TEXT")
	assert.True(t, strings.Index(seg, agentHeading) < strings.Index(seg, appendHeading))
	eff := effectiveOf(t, runner, first.SessionID)
	assert.Eq(t, "AGENT-BODY", eff.AgentPrompt)
	assert.Eq(t, "APPEND-TEXT", eff.AppendPrompt)

	sess, err := runner.LoadSession(context.Background(), first.SessionID)
	assert.NoErr(t, err)
	assert.Eq(t, map[string]any{"name": "rev", "source": "project .suga/agents/rev.md"}, sess.Meta[MetaAgent])

	t.Run("without an agent nothing is written", func(t *testing.T) {
		repo := openObserveRepo(t)
		prov := okProvider()
		plain := compactRunner(t, repo, prov, nil, nil)
		res, err := plain.Run(context.Background(), RunRequest{Prompt: "one"})
		assert.Require(t, assert.NoErr(t, err))
		sess, err := plain.LoadSession(context.Background(), res.SessionID)
		assert.NoErr(t, err)
		_, has := sess.Meta[MetaAgent]
		assert.False(t, has)
		assert.NotContains(t, segmentText(lastRequest(prov)), agentHeading)
	})
}

// TestAgentPromptResume: a resumed session keeps both sections and neither
// overwrites the other; an edited definition arrives as an update.
func TestAgentPromptResume(t *testing.T) {
	repo := openObserveRepo(t)
	prov := okProvider()
	ctx := context.Background()
	first, err := agentRunner(t, repo, prov, "AGENT-V1", "APPEND-1").Run(ctx, RunRequest{Prompt: "one"})
	assert.Require(t, assert.NoErr(t, err))

	t.Run("a runner without an agent keeps the saved body and a new append text does not touch it", func(t *testing.T) {
		other := compactRunner(t, repo, prov, nil, func(c *Config) { c.AppendSystemPrompt = "APPEND-2" })
		_, err := other.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "two"})
		assert.NoErr(t, err)
		eff := effectiveOf(t, other, first.SessionID)
		assert.Eq(t, "AGENT-V1", eff.AgentPrompt)
		assert.Eq(t, "APPEND-2", eff.AppendPrompt)
	})
	t.Run("the same body writes no update", func(t *testing.T) {
		same := agentRunner(t, repo, prov, "AGENT-V1", "")
		before := len(contextUpdateEntries(t, repo, first.SessionID))
		_, err := same.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "three"})
		assert.NoErr(t, err)
		assert.Eq(t, before, len(contextUpdateEntries(t, repo, first.SessionID)))
	})
	t.Run("an edited definition is the latest content", func(t *testing.T) {
		edited := agentRunner(t, repo, prov, "AGENT-V2", "")
		_, err := edited.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "four"})
		assert.NoErr(t, err)
		assert.StrContains(t, updateTexts(lastRequest(prov).Messages), "AGENT-V2")
		eff := effectiveOf(t, edited, first.SessionID)
		assert.Eq(t, "AGENT-V2", eff.AgentPrompt)
		assert.Eq(t, "APPEND-2", eff.AppendPrompt)
	})
	t.Run("an emptied definition clears it", func(t *testing.T) {
		emptied := agentRunner(t, repo, prov, "", "")
		_, err := emptied.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "five"})
		assert.NoErr(t, err)
		assert.StrContains(t, updateTexts(lastRequest(prov).Messages), "agent 定义提示已清除")
		assert.Eq(t, "", effectiveOf(t, emptied, first.SessionID).AgentPrompt)
	})
}

// TestAgentPromptSurvivesSegmentBreaks: compaction, clear-ctx and the resume
// that follows keep the body (it is carried into every new segment).
func TestAgentPromptSurvivesSegmentBreaks(t *testing.T) {
	repo := openObserveRepo(t)
	prov := okProvider()
	ctx := context.Background()
	runner := agentRunner(t, repo, prov, "AGENT-BODY", "APPEND-TEXT")
	first, err := runner.Run(ctx, RunRequest{Prompt: "one"})
	assert.Require(t, assert.NoErr(t, err))

	t.Run("compaction", func(t *testing.T) {
		_, err := runner.Compact(ctx, first.SessionID)
		assert.NoErr(t, err)
		_, err = runner.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "two"})
		assert.NoErr(t, err)
		assert.StrContains(t, segmentText(lastRequest(prov)), "AGENT-BODY")
		assert.StrContains(t, segmentText(lastRequest(prov)), "APPEND-TEXT")
	})
	t.Run("clear-ctx by a runner that carries the agent forward", func(t *testing.T) {
		// A different entry point (no agent of its own) clears: the saved body
		// is carried into the new segment.
		other := compactRunner(t, repo, prov, nil, nil)
		_, err := other.ClearContext(ctx, first.SessionID)
		assert.NoErr(t, err)
		_, err = other.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "three"})
		assert.NoErr(t, err)
		assert.StrContains(t, segmentText(lastRequest(prov)), "AGENT-BODY")
	})
	t.Run("clear-ctx by the agent runner", func(t *testing.T) {
		_, err := runner.ClearContext(ctx, first.SessionID)
		assert.NoErr(t, err)
		_, err = runner.Run(ctx, RunRequest{SessionID: first.SessionID, Prompt: "four"})
		assert.NoErr(t, err)
		assert.StrContains(t, segmentText(lastRequest(prov)), "AGENT-BODY")
	})
	t.Run("a handoff session does not inherit the source's agent", func(t *testing.T) {
		other := compactRunner(t, repo, prov, nil, nil)
		handed, err := other.Handoff(ctx, HandoffRequest{SourceID: first.SessionID})
		assert.Require(t, assert.NoErr(t, err))
		_, err = other.Run(ctx, RunRequest{SessionID: handed.ID, Prompt: "five"})
		assert.NoErr(t, err)
		assert.NotContains(t, segmentText(lastRequest(prov)), "AGENT-BODY")
		_, has := handed.Meta[MetaAgent]
		assert.False(t, has)
	})
}
