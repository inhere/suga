package chat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gookit/color"
	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tasks"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// turnEvents is one turn: commentary, a tool call and result, a plan, then the answer.
func turnEvents() []personal.Event {
	return []personal.Event{
		{Kind: "text_delta", Text: "looking"},
		{Kind: "message_stop"},
		{Kind: "tool_call", ToolName: "file_read", Text: `{"path":"a.go"}`},
		{Kind: "tool_result", ToolName: "file_read", Text: "package a\n\nfunc A() {}"},
		{Kind: "tool_call", ToolName: "shell", Text: `{"cmd":"false"}`},
		{Kind: "tool_result", ToolName: "shell", Text: "exit status 1", IsError: true},
		{Kind: "plan", Plan: &native.Plan{Explanation: "two steps", Steps: []native.PlanStep{
			{Step: "read", Status: "completed"}, {Step: "edit", Status: "in_progress"}, {Step: "test", Status: "pending"},
		}}},
		{Kind: "text_delta", Text: "done"},
		{Kind: "message_stop"},
	}
}

func runTurn(r *Renderer, elapsed time.Duration) {
	r.BeginTurn()
	for _, e := range turnEvents() {
		r.Handle(e)
	}
	r.Finish()
	r.Status(personal.RunResult{Usage: agentcore.Usage{InputTokens: 1200, OutputTokens: 34}}, elapsed, 0)
}

// testClock is the local clock chat tests inject into the status line, so the
// end-of-turn time is deterministic: 12:34.
func testClock() time.Time { return time.Date(2026, 10, 13, 12, 34, 0, 0, time.Local) }

// TestRendererLastReply: a continued session shows the model's last reply
// above the first prompt, with a dim label, the usual ▣ marker and the same
// markdown rendering as an answer; long replies are cut to their tail with a
// hint naming the trace command.
func TestRendererLastReply(t *testing.T) {
	t.Run("plain: the label, then the reply with the answer marker", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).LastReply("第一行\n第二行", "sess_1", false)
		assert.Eq(t, "上一次回复：\n▣ 第一行\n第二行\n", out.String())
		assert.StrNotContains(t, out.String(), "\x1b[")
	})
	t.Run("colored: the label is dim", func(t *testing.T) {
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true}).LastReply("回答", "sess_1", false)
		assert.Eq(t, "\x1b[90m上一次回复：\x1b[0m\n\x1b[32m▣\x1b[0m 回答\n", out.String())
	})
	t.Run("markdown on a colored terminal renders the reply", func(t *testing.T) {
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true, Markdown: true}).LastReply("## 标题", "sess_1", false)
		assert.StrContains(t, out.String(), "\x1b[32m▣\x1b[0m \x1b[1;36m标题\x1b[0m\n")
		assert.StrNotContains(t, out.String(), "##")
	})
	t.Run("incomplete adds the note", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).LastReply("回答", "sess_1", true)
		assert.Eq(t, "上一次回复：\n上一回合未正常结束\n▣ 回答\n", out.String())
	})
	t.Run("a long reply shows its last lines with a trace hint", func(t *testing.T) {
		lines := make([]string, replyTailLines+5)
		for i := range lines {
			lines[i] = fmt.Sprintf("line%02d", i+1)
		}
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).LastReply(strings.Join(lines, "\n"), "sess_1", false)
		got := out.String()
		assert.StrContains(t, got, "已截断前 5 行，完整记录见 suga inspect trace sess_1\n")
		assert.StrNotContains(t, got, "line05")
		assert.StrContains(t, got, "▣ line06\n")
		assert.StrContains(t, got, fmt.Sprintf("line%02d\n", replyTailLines+5))
	})
	t.Run("exactly the line limit is shown whole", func(t *testing.T) {
		lines := make([]string, replyTailLines)
		for i := range lines {
			lines[i] = fmt.Sprintf("line%02d", i+1)
		}
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).LastReply(strings.Join(lines, "\n"), "sess_1", false)
		assert.StrContains(t, out.String(), "▣ line01\n")
		assert.StrNotContains(t, out.String(), "已截断")
	})
}

// TestRendererToolArgsAreReadable: encoding/json escapes <, > and & as
// \u003c, \u003e and \u0026 (its HTML escaping), which turns the command of a
// shell call such as `gofer issue ready 2>&1 | grep x < in > out` into unreadable
// escapes on the tool line. The line shows the arguments as they were written;
// the events, the transcript and stream-json keep the escaped machine text.
func TestRendererToolArgsAreReadable(t *testing.T) {
	const args = `{"command":"gofer issue ready 2>&1 | Select-Object -First 40 < in > out","timeout":120}`

	t.Run("a shell command is shown as it is", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).Handle(personal.Event{
			Kind: "tool_call", ToolName: "shell_exec", Text: args})
		assert.Eq(t, "$ shell_exec gofer issue ready 2>&1 | Select-Object -First 40 < in > out (timeout 120s)\n", out.String())
		assert.StrNotContains(t, out.String(), `\u00`)
	})

	t.Run("a sub-agent's tool call as well", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, AgentProgress: "full"}).Handle(personal.Event{Kind: "agent_progress", Agent: "survey",
			ToolName: "file_grep", Text: `{"pattern":"a<b>c&d"}`})
		assert.Eq(t, `  · file_grep "a<b>c&d"`+"\n", out.String())
	})

	t.Run("numbers keep their exact form", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).Handle(personal.Event{Kind: "tool_call", ToolName: "t",
			Text: `{"timeout":120,"big":9007199254740993,"ratio":1.50}`})
		// Keys are encoded sorted, like the summary itself was (a map).
		assert.Eq(t, `✦ t {"big":9007199254740993,"ratio":1.50,"timeout":120}`+"\n", out.String())
	})

	t.Run("anything that is not one JSON value is shown as it is", func(t *testing.T) {
		for _, text := range []string{"not json 2>&1", `{"a":1} {"b":"<x>"}`, ""} {
			var out bytes.Buffer
			newRenderer(rendererOptions{Out: &out}).Handle(personal.Event{Kind: "tool_call", ToolName: "t", Text: text})
			want := "✦ t" + map[bool]string{true: " " + text, false: ""}[text != ""] + "\n"
			assert.Eq(t, want, out.String())
		}
	})
}

func TestRendererPlainTurn(t *testing.T) {
	var out, errOut bytes.Buffer
	r := newRenderer(rendererOptions{Out: &out, Err: &errOut, Provider: "opencode", Model: "glm-5", now: testClock})
	runTurn(r, 2340*time.Millisecond)

	// Each model message starts with the ▣ marker; tool and plan lines do not.
	want := strings.Join([]string{
		"▣ looking",
		`▸ file_read a.go`,
		"  ⎿ ok: package a func A() {}",
		`✦ shell {"cmd":"false"}`,
		"  ⎿ error: exit status 1",
		"✦ plan two steps",
		"  ✔ read",
		"  ▶ edit",
		"  ○ test",
		"▣ done",
		"opencode/glm-5 · in 1200 / out 34 tokens · 2.3s · 12:34",
		"",
	}, "\n")
	assert.Eq(t, want, out.String())
	assert.StrNotContains(t, out.String(), "\x1b[")

	t.Run("prompt and error", func(t *testing.T) {
		assert.Eq(t, "❯ ", r.Prompt(false))
		assert.Eq(t, "❯ (可等待外部回复) ", r.Prompt(true))
		r.Error(errors.New("boom"))
		assert.Eq(t, "Error: boom\n", errOut.String())
	})
	t.Run("status without model", func(t *testing.T) {
		var b bytes.Buffer
		newRenderer(rendererOptions{Out: &b, now: testClock}).Status(personal.RunResult{}, 40*time.Millisecond, 0)
		assert.Eq(t, "in 0 / out 0 tokens · 40ms · 12:34\n", b.String())
	})
	t.Run("status ends with the end-of-turn local time", func(t *testing.T) {
		var b bytes.Buffer
		newRenderer(rendererOptions{Out: &b, Model: "m", now: func() time.Time {
			return time.Date(2026, 10, 13, 0, 3, 59, 0, time.Local)
		}}).Status(personal.RunResult{}, time.Second, 0)
		assert.Eq(t, "m · in 0 / out 0 tokens · 1.0s · 00:03\n", b.String())
	})
	t.Run("status shows how full the context is", func(t *testing.T) {
		for _, tc := range []struct {
			name           string
			window, lastIn int
			want           string
		}{
			{"share of the last request", 1000, 550, "ctx 55%"},
			{"rounds down", 1000, 9, "ctx 0%"},
			{"above the window stays honest", 1000, 1050, "ctx 105%"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				var b bytes.Buffer
				newRenderer(rendererOptions{Out: &b, Model: "m", ContextWindow: tc.window, now: testClock}).
					Status(personal.RunResult{Usage: agentcore.Usage{InputTokens: 12, OutputTokens: 3}, LastInputTokens: tc.lastIn}, time.Second, 0)
				assert.Eq(t, "m · in 12 / out 3 tokens · "+tc.want+" · 1.0s · 12:34\n", b.String())
			})
		}
	})
	t.Run("status without a window or a model call omits the share", func(t *testing.T) {
		for _, o := range []rendererOptions{
			{Model: "m", now: testClock},                      // window unknown
			{Model: "m", ContextWindow: 1000, now: testClock}, // no call reported tokens
		} {
			var b bytes.Buffer
			o.Out = &b
			newRenderer(o).Status(personal.RunResult{Usage: agentcore.Usage{InputTokens: 12}}, time.Second, 0)
			assert.Eq(t, "m · in 12 / out 0 tokens · 1.0s · 12:34\n", b.String())
		}
	})
}

// TestRendererInterrupt: an interrupted turn reads 已中断本轮 on the chat output
// (the runner's raw cancellation error never reaches the screen; it goes to
// stderr and the session record instead).
func TestRendererInterrupt(t *testing.T) {
	var out, errOut bytes.Buffer
	newRenderer(rendererOptions{Out: &out, Err: &errOut}).Interrupt()
	assert.Eq(t, zhInterruptNotice+"\n", out.String())
	assert.Eq(t, "", errOut.String())
	assert.StrNotContains(t, out.String(), "context canceled")
}

func TestRendererColoredTurn(t *testing.T) {
	// Force the color library on regardless of the test environment.
	color.ForceColor()
	t.Cleanup(func() { color.RevertColorLevel() })

	var out, errOut bytes.Buffer
	// A 256 color palette, so the assertions do not depend on the color level the
	// test environment reports (chat.colors.mode auto asks the terminal).
	pal, err := newPalette("", map[string]string{colorsKeyMode: colorMode256})
	if err != nil {
		t.Fatal(err)
	}
	r := newRenderer(rendererOptions{Out: &out, Err: &errOut, Color: true, ErrColor: true, Provider: "p", Model: "m", now: testClock, Palette: pal})
	runTurn(r, time.Second)
	got := out.String()

	assert.StrContains(t, got, "\x1b[")
	// A read tool line carries its family color on the symbol and the name, its
	// arguments are dim; the ok label is the status color and its summary the
	// terminal's own foreground; a failed result is red and the status line grey.
	assert.StrContains(t, got, "\x1b[38;5;111m▸ file_read\x1b[0m \x1b[38;5;245ma.go\x1b[0m")
	assert.StrContains(t, got, "\x1b[38;5;71m  ⎿ ok:\x1b[0m package a func A() {}")
	assert.StrContains(t, got, "\x1b[38;5;203m  ⎿ error: exit status 1\x1b[0m")
	assert.StrContains(t, got, "\x1b[38;5;114m✦ shell\x1b[0m \x1b[38;5;245m{\"cmd\":\"false\"}\x1b[0m")
	assert.StrContains(t, got, "\x1b[90mp/m · in 1200 / out 34 tokens · 1.0s · 12:34\x1b[0m")
	assert.StrContains(t, got, "\x1b[32m  ✔ read\x1b[0m")
	assert.Eq(t, "\x1b[36m❯ \x1b[0m", r.Prompt(false))

	r.Error(errors.New("boom"))
	assert.StrContains(t, errOut.String(), "\x1b[31mError: boom\x1b[0m")
}

// TestRendererMarkdown: chat renders the model's markdown on a colored
// terminal; without colors (a pipe, a redirect or NO_COLOR) or with
// chat.markdown off the text is printed exactly as it streams. The ▣ prefix
// stays on the first line of the message in every case.
func TestRendererMarkdown(t *testing.T) {
	color.ForceColor()
	t.Cleanup(func() { color.RevertColorLevel() })

	stream := func(opts rendererOptions) string {
		var out bytes.Buffer
		opts.Out = &out
		r := newRenderer(opts)
		r.Handle(personal.Event{Kind: "text_delta", Text: "## Title\nsee **docs**\n"})
		r.Handle(personal.Event{Kind: "message_stop"})
		r.Finish()
		return out.String()
	}
	const raw = "▣ ## Title\nsee **docs**\n"

	t.Run("terminal with colors", func(t *testing.T) {
		got := stream(rendererOptions{Color: true, Markdown: true})
		assert.StrContains(t, got, "\x1b[32m▣\x1b[0m \x1b[1;36mTitle\x1b[0m\n")
		assert.StrContains(t, got, "see \x1b[1mdocs\x1b[0m\n")
		assert.StrNotContains(t, got, "##")
	})
	t.Run("no colors: the text is raw", func(t *testing.T) {
		assert.Eq(t, raw, stream(rendererOptions{Markdown: true}))
	})
	t.Run("markdown off: the text is raw", func(t *testing.T) {
		assert.StrContains(t, stream(rendererOptions{Color: true}), "\x1b[32m▣\x1b[0m ## Title\nsee **docs**\n")
	})
	t.Run("a final answer that was not streamed", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Color: true, Markdown: true})
		r.Answer("## Title\nsee **docs**")
		assert.Eq(t, "\x1b[32m▣\x1b[0m \x1b[1;36mTitle\x1b[0m\nsee \x1b[1mdocs\x1b[0m\n", out.String())
	})
	t.Run("an answer without markdown", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true}).Answer("## Title")
		assert.Eq(t, "\x1b[32m▣\x1b[0m ## Title\n", out.String())
	})
}

func TestColorEnabled(t *testing.T) {
	t.Run("tty without NO_COLOR", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		assert.True(t, colorEnabled(true))
	})
	t.Run("NO_COLOR disables", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		assert.False(t, colorEnabled(true))
	})
	t.Run("not a tty", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		assert.False(t, colorEnabled(false))
		assert.False(t, colorEnabledFor(&bytes.Buffer{}))
	})
}

func TestRendererExternalInput(t *testing.T) {
	t.Run("plain", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).External("[gofer web 回复] 你好\n第二行")
		assert.Eq(t, "[gofer web 回复] 你好\n第二行\n", out.String())
	})
	t.Run("colored per line", func(t *testing.T) {
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true}).External("[来自 cli] a\nb")
		got := out.String()
		assert.Eq(t, 2, strings.Count(got, "\x1b[35m"))
		assert.StrContains(t, got, "[来自 cli] a")
		assert.StrContains(t, got, "b")
	})
	t.Run("highlighted per line, filled to the row end", func(t *testing.T) {
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true, HighlightInput: true, HighlightWidth: func() int { return 20 }}).
			External("[来自 cli] a\nb")
		// "[来自 cli] a" is 12 columns wide: both lines are filled to 20.
		want := externalHighlightPrefix + "[来自 cli] a" + "        " + highlightSuffix + "\n" +
			externalHighlightPrefix + "b" + strings.Repeat(" ", 19) + highlightSuffix + "\n"
		assert.Eq(t, want, out.String())
	})
	t.Run("highlight needs colors and the switch", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, HighlightInput: true, HighlightWidth: func() int { return 20 }}).External("[来自 cli] a")
		assert.Eq(t, "[来自 cli] a\n", out.String())
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		out.Reset()
		newRenderer(rendererOptions{Out: &out, Color: true, HighlightWidth: func() int { return 20 }}).External("[来自 cli] a")
		assert.Eq(t, "\x1b[35m[来自 cli] a\x1b[0m\n", out.String())
	})
}

func TestBannerAndExitSummary(t *testing.T) {
	t.Run("banner shows the model", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Provider: "opencode-go", Model: "deepseek-v4-flash"}).Banner()
		assert.StrContains(t, out.String(), "Suga chat · opencode-go/deepseek-v4-flash\n")
	})
	t.Run("banner adds the thinking level and the context window", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Provider: "command-code", Model: "deepseek-v4.1-flash",
			Thinking: "high", ContextWindow: 950000}).Banner()
		assert.StrContains(t, out.String(), "Suga chat · command-code/deepseek-v4.1-flash · thinking high · ctx 950k\n")
	})
	t.Run("banner names both exit commands", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).Banner()
		assert.StrContains(t, out.String(), "/quit、/exit 退出")
	})
	t.Run("banner names the session", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Provider: "fake", Model: "m1"})
		r.SetSessionName("ws-k7")
		r.Banner()
		assert.StrContains(t, out.String(), "Suga chat · fake/m1 · 会话 ws-k7\n")
	})
	t.Run("token counts", func(t *testing.T) {
		for n, want := range map[int]string{512: "512", 128000: "128k", 950000: "950k", 1000000: "1M", 1048576: "1.05M", 200500: "200.5k"} {
			assert.Eq(t, want, formatTokens(n), n)
		}
	})
	t.Run("exit summary", func(t *testing.T) {
		var s chatStats
		s.add(personal.RunResult{Usage: agentcore.Usage{InputTokens: 100, OutputTokens: 20}})
		s.add(personal.RunResult{Usage: agentcore.Usage{InputTokens: 50, OutputTokens: 5},
			SessionUsage: agentcore.Usage{InputTokens: 900, OutputTokens: 80, TotalTokens: 980}})
		var out bytes.Buffer
		s.print(&out, "sess_x", "", 125*time.Second)
		assert.Eq(t, "\n本次 2 轮 · in 150 / out 25 tokens（会话累计 in 900 / out 80） · 运行 2m5s\n续接：suga chat --resume sess_x\n", out.String())
	})
	t.Run("exit summary names the short name", func(t *testing.T) {
		var s chatStats
		s.add(personal.RunResult{Usage: agentcore.Usage{InputTokens: 100, OutputTokens: 20}})
		var out bytes.Buffer
		s.print(&out, "sess_x", "ws-k7", time.Second)
		assert.StrContains(t, out.String(), "\n会话 ws-k7 · 续接：suga chat --resume sess_x\n")
	})
	t.Run("no session no summary", func(t *testing.T) {
		var out bytes.Buffer
		chatStats{}.print(&out, "", "ws-k7", time.Second)
		assert.Eq(t, "", out.String())
	})
	t.Run("elapsed formats", func(t *testing.T) {
		assert.Eq(t, "40ms", FormatElapsed(40*time.Millisecond))
		assert.Eq(t, "2.5s", FormatElapsed(2500*time.Millisecond))
		assert.Eq(t, "1h2m3s", FormatElapsed(time.Hour+2*time.Minute+3*time.Second))
	})
}

func TestRendererBannerToolLine(t *testing.T) {
	t.Run("read only points at tools.allow_write", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Model: "m"}).Banner()
		assert.StrContains(t, out.String(), "工具：只读")
		assert.StrContains(t, out.String(), "tools.allow_write: true")
	})
	t.Run("write tools on", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Model: "m", WriteTools: true}).Banner()
		assert.StrContains(t, out.String(), "执行 shell")
		assert.StrNotContains(t, out.String(), "工具：只读")
	})
}

// TestRendererMemoryWrites: successful memory writes of the turn are listed
// before the status line; failed ones and other tools are not.
func TestRendererMemoryWrites(t *testing.T) {
	var out bytes.Buffer
	r := newRenderer(rendererOptions{Out: &out, Err: &out, Model: "m"})
	r.BeginTurn()
	for _, e := range []personal.Event{
		{Kind: "tool_result", ToolName: "memory", Text: "Saved memory use-tabs (project): Use tabs\nkind: feedback"},
		{Kind: "tool_result", ToolName: "memory", Text: "Updated memory name (user): My name"},
		{Kind: "tool_result", ToolName: "memory", Text: "Removed memory old (project): Old note"},
		{Kind: "tool_result", ToolName: "memory", Text: "Saved memory x (project): denied", IsError: true},
		{Kind: "tool_result", ToolName: "file_read", Text: "Saved memory y (project): not memory"},
	} {
		r.Handle(e)
	}
	r.Status(personal.RunResult{}, time.Second, 0)
	assert.StrContains(t, out.String(), "已记住：Use tabs（project）\n已更新：My name（user）\n已删除：Old note（project）\nm · in 0")
	assert.NotContains(t, out.String(), "denied（")
	assert.NotContains(t, out.String(), "not memory（")

	t.Run("the next turn starts empty", func(t *testing.T) {
		out.Reset()
		r.BeginTurn()
		r.Status(personal.RunResult{}, time.Second, 0)
		assert.NotContains(t, out.String(), "已记住")
	})
}

// TestRendererJudgedMemory: an add the decision model approved gets its own
// wording; unmatched adds, nil lookup, replace and remove keep the old text.
func TestRendererJudgedMemory(t *testing.T) {
	events := []personal.Event{
		{Kind: "tool_result", ToolName: "memory", SessionID: "s1", Text: "Saved memory j1 (project): Judged one"},
		{Kind: "tool_result", ToolName: "memory", SessionID: "s1", Text: "Saved memory a1 (project): Asked one"},
		{Kind: "tool_result", ToolName: "memory", SessionID: "s1", Text: "Updated memory j1 (project): Judged one"},
		{Kind: "tool_result", ToolName: "memory", SessionID: "s1", Text: "Removed memory j1 (project): Judged one"},
	}
	render := func(lookup func(session, scope, id string) bool) string {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, Err: &out, Model: "m", JudgedMemory: lookup})
		r.BeginTurn()
		for _, e := range events {
			r.Handle(e)
		}
		r.Status(personal.RunResult{}, time.Second, 0)
		return out.String()
	}
	t.Run("hit uses the judged wording", func(t *testing.T) {
		out := render(func(session, scope, id string) bool { return session == "s1" && scope == "project" && id == "j1" })
		assert.StrContains(t, out, "已记住（判断放行）：Judged one（project）\n已记住：Asked one（project）\n已更新：Judged one（project）\n已删除：Judged one（project）\n")
	})
	t.Run("nil lookup keeps the old wording", func(t *testing.T) {
		out := render(nil)
		assert.NotContains(t, out, "判断放行")
		assert.StrContains(t, out, "已记住：Judged one（project）")
	})
}

// TestRendererAgentProgress: a sub-agent's tool calls show indented under the
// agent call, its result as usual.
func TestRendererAgentProgress(t *testing.T) {
	var out bytes.Buffer
	r := newRenderer(rendererOptions{Out: &out, Err: &out, AgentProgress: "full"})
	r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", CallID: "c1", Text: `{"description":"find Foo"}`})
	r.Handle(personal.Event{Kind: "agent_progress", CallID: "c1", Agent: "find Foo", ToolName: "file_grep", Text: `{"pattern":"Foo"}`})
	r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "Foo is in a.go:3"})
	assert.Eq(t, strings.Join([]string{
		`◆ agent explore find Foo`,
		`  · file_grep "Foo"`,
		"  ⎿ ok: Foo is in a.go:3",
		"",
	}, "\n"), out.String())
}

// TestRendererAgentProgressModes covers the three chat display modes and keeps
// separate counts for interleaved child descriptions.
func TestRendererAgentProgressModes(t *testing.T) {
	for _, tc := range []struct {
		name, mode        string
		progress, summary bool
	}{
		{name: "summary", mode: "summary", progress: false, summary: true},
		{name: "full", mode: "full", progress: true, summary: false},
		{name: "off", mode: "off", progress: false, summary: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := newRenderer(rendererOptions{Out: &out, AgentProgress: tc.mode})
			r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", CallID: "c1", Text: `{"description":"审计 bug"}`})
			r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", CallID: "c2", Text: `{"description":"读文档"}`})
			r.Handle(personal.Event{Kind: "agent_progress", CallID: "c1", Agent: "审计 bug", ToolName: "file_read"})
			r.Handle(personal.Event{Kind: "agent_progress", CallID: "c2", Agent: "读文档", ToolName: "file_grep"})
			r.Handle(personal.Event{Kind: "agent_progress", CallID: "c1", Agent: "审计 bug", ToolName: "file_find"})
			r.Handle(personal.Event{Kind: "agent_progress", CallID: "c2", Agent: "读文档", ToolName: "file_read"})
			r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "report 1",
				AgentSummary: &personal.AgentSummary{Description: "审计 bug", ToolCalls: 2, Duration: 2 * time.Second}})
			r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c2", Text: "report 2",
				AgentSummary: &personal.AgentSummary{Description: "读文档", ToolCalls: 2, Duration: 3 * time.Second}})
			got := out.String()
			assert.Eq(t, tc.progress, strings.Contains(got, "  · "))
			assert.Eq(t, tc.summary, strings.Contains(got, "● 子 agent 审计 bug：2 次工具调用，耗时 2.0s") &&
				strings.Contains(got, "● 子 agent 读文档：2 次工具调用，耗时 3.0s"))
		})
	}
}

// TestRendererAgentSummaryModel: a sub-agent's completion line names the model
// it ran on - the reported one, or the chat's current model for a synchronous
// call - and the agent call line notes the model in its parentheses. A finished
// background task prints its completion line once, a killed one prints none and
// another display mode prints none.
func TestRendererAgentSummaryModel(t *testing.T) {
	t.Run("a sync sub-agent names the model it ran on", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary"})
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "report",
			AgentSummary: &personal.AgentSummary{Description: "survey", ToolCalls: 2, Duration: 2 * time.Second, Model: "command-code/m2"}})
		assert.StrContains(t, out.String(), "● 子 agent survey：2 次工具调用，耗时 2.0s，模型 command-code/m2")
	})

	t.Run("without a reported model the current model is named", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary", Provider: "command-code", Model: "m2"})
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "report",
			AgentSummary: &personal.AgentSummary{Description: "survey", ToolCalls: 1, Duration: time.Second}})
		assert.StrContains(t, out.String(), "模型 command-code/m2")
	})

	t.Run("the agent call line shows background and the current model", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary", Provider: "command-code", Model: "m2"})
		r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", CallID: "c1", Text: `{"description":"独立检查","background":true}`})
		assert.StrContains(t, out.String(), "◆ agent explore 独立检查 (background, model=command-code/m2)")
	})

	t.Run("a finished background task prints its completion line once", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary"})
		info := tasks.Info{ID: "t1", Kind: "agent", Summary: "agent: survey", Started: time.Now().Add(-2 * time.Second),
			Counters: map[string]int{"tool_calls": 3}, Labels: map[string]string{"agent_done": "1", "model": "command-code/m2"}}
		r.AgentTaskFinished(info)
		r.AgentTaskFinished(info)
		assert.StrContains(t, out.String(), "● 子 agent survey：3 次工具调用，耗时 2.0s，模型 command-code/m2")
		// The later notice consumption prints no second line.
		r.AgentTaskSummaries([]tasks.Info{info})
		assert.Eq(t, 1, strings.Count(out.String(), "子 agent survey"))
	})

	t.Run("a finished background task drops its entry when the task ended", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary"})
		r.agentProgress["c1"] = &agentProgressState{description: "survey", background: true, taskID: "t1"}
		running := tasks.Info{ID: "t1", Kind: "agent", Summary: "agent: survey", Status: tasks.Running, Started: time.Now(),
			Counters: map[string]int{"tool_calls": 2}, Labels: map[string]string{"agent_done": "1", "model": "p/m"}}
		r.AgentTaskFinished(running)
		assert.StrContains(t, out.String(), "子 agent survey")
		r.agentMu.Lock()
		_, kept := r.agentProgress["c1"]
		r.agentMu.Unlock()
		assert.True(t, kept, "the entry stays while the task is still running")

		ended := running
		ended.Status, ended.Ended = tasks.Exited, time.Now()
		r.AgentTaskFinished(ended)
		assert.Eq(t, 1, strings.Count(out.String(), "子 agent survey"))
		r.agentMu.Lock()
		_, kept = r.agentProgress["c1"]
		r.agentMu.Unlock()
		assert.False(t, kept, "the ended task drops its entry")
	})

	t.Run("a killed background task prints no completion line", func(t *testing.T) {
		var out bytes.Buffer
		r := newRenderer(rendererOptions{Out: &out, AgentProgress: "summary"})
		r.AgentTaskFinished(tasks.Info{ID: "t2", Kind: "agent", Summary: "agent: survey",
			Labels: map[string]string{"model": "command-code/m2"}})
		assert.Empty(t, out.String())
	})

	t.Run("another display mode prints no background completion line", func(t *testing.T) {
		for _, mode := range []string{"full", "off"} {
			var out bytes.Buffer
			r := newRenderer(rendererOptions{Out: &out, AgentProgress: mode})
			r.AgentTaskFinished(tasks.Info{ID: "t3", Kind: "agent", Summary: "agent: survey",
				Labels: map[string]string{"agent_done": "1", "model": "command-code/m2"}})
			assert.Empty(t, out.String())
		}
	})
}

// TestChatWatchTaskNotices: the notice watcher prints a finished background
// agent's completion line as soon as its notice arrives, and stops when the
// chat is done.
func TestChatWatchTaskNotices(t *testing.T) {
	out := &lockedBuffer{}
	r := newRenderer(rendererOptions{Out: out, AgentProgress: "summary"})
	s := &chatState{ctx: context.Background(), render: r}
	events := make(chan tasks.Info, 1)
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.watchTaskNotices(events, done)
	}()
	events <- tasks.Info{ID: "t1", Kind: "agent", Summary: "agent: survey", Started: time.Now(),
		Labels: map[string]string{"agent_done": "1", "model": "command-code/m2"}}
	for deadline := time.Now().Add(2 * time.Second); !strings.Contains(out.String(), "子 agent survey") && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
	}
	close(done)
	<-stopped
	assert.StrContains(t, out.String(), "子 agent survey：")
	assert.StrContains(t, out.String(), "模型 command-code/m2")
	assert.Eq(t, 1, strings.Count(out.String(), "子 agent survey"))
}

// TestRendererAgentStatusLifecycle: the status line counts a sub-agent only
// while it runs. A failed sub-agent (an error result without a summary), the end
// of the turn and the end of a background agent's task all end its entry, and
// progress of a call the renderer does not know never starts one.
func TestRendererAgentStatusLifecycle(t *testing.T) {
	agentCall := func(callID string, background bool) personal.Event {
		text := `{"description":"survey"}`
		if background {
			text = `{"description":"survey","background":true}`
		}
		return personal.Event{Kind: "tool_call", ToolName: "agent", CallID: callID, Text: text}
	}

	t.Run("a failed result ends the entry", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(agentCall("c1", false))
		assert.StrContains(t, r.agentStatusLabel(), "survey")
		// A sub-agent that failed: an error result without any summary.
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "sub-agent failed", IsError: true})
		assert.Eq(t, zhSpinnerLabel, r.agentStatusLabel())
	})

	t.Run("the end of the turn ends the entries no task backs", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(agentCall("c1", false))
		r.Handle(agentCall("c2", false))
		r.Handle(personal.Event{Kind: "agent_progress", CallID: "c2", Agent: "survey", ToolName: "file_grep"})
		r.EndTurnAgents() // a cancelled turn leaves no tool result at all
		assert.Eq(t, zhSpinnerLabel, r.agentStatusLabel())
	})

	t.Run("progress of an unknown call adds nothing", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(personal.Event{Kind: "agent_progress", CallID: "gone", Agent: "ghost", ToolName: "file_grep"})
		assert.Eq(t, zhSpinnerLabel, r.agentStatusLabel())
	})

	t.Run("a provider without call ids falls back to the description", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", Text: `{"description":"survey"}`})
		r.Handle(personal.Event{Kind: "agent_progress", Agent: "survey", ToolName: "file_grep"})
		assert.StrContains(t, r.agentStatusLabel(), "survey 1 次调用")
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", Text: "report",
			AgentSummary: &personal.AgentSummary{Description: "survey", ToolCalls: 1}})
		assert.Eq(t, zhSpinnerLabel, r.agentStatusLabel())
	})

	t.Run("the same description stays two entries", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(agentCall("c1", false))
		r.Handle(agentCall("c2", false))
		assert.StrContains(t, r.agentStatusLabel(), "子 agent：2 个运行中")
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "report",
			AgentSummary: &personal.AgentSummary{Description: "survey", ToolCalls: 1, Duration: time.Second}})
		assert.StrContains(t, r.agentStatusLabel(), "子 agent：1 个运行中")
	})

	t.Run("a background agent follows its task", func(t *testing.T) {
		running := true
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary", AgentTasks: func() []tasks.Info {
			if !running {
				return nil
			}
			return []tasks.Info{{ID: "t1", Kind: "agent", Summary: "agent: survey", Status: tasks.Running}}
		}})
		r.Handle(agentCall("c1", true))
		r.Handle(personal.Event{Kind: "tool_result", ToolName: "agent", CallID: "c1", Text: "[background agent task t1 started]",
			AgentSummary: &personal.AgentSummary{Description: "survey", Background: true, TaskID: "t1"}})
		assert.StrContains(t, r.agentStatusLabel(), "survey")
		// The task ended or was killed: gone from the manager, gone from the line,
		// whether or not its notice was ever delivered.
		running = false
		assert.Eq(t, zhSpinnerLabel, r.agentStatusLabel())
	})

	t.Run("a running agent task is counted without an entry", func(t *testing.T) {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary", AgentTasks: func() []tasks.Info {
			return []tasks.Info{{ID: "t2", Kind: "agent", Summary: "agent: survey", Status: tasks.Running}}
		}})
		assert.StrContains(t, r.agentStatusLabel(), "survey 0 次调用")
	})
}

// TestRendererAgentCallDetails: the arguments of an agent tool call carry the
// description, the name of the dispatched agent definition and the background
// flag.
func TestRendererAgentCallDetails(t *testing.T) {
	for _, tc := range []struct {
		name        string
		text        string
		description string
		agent       string
		background  bool
	}{
		{name: "without a definition", text: `{"description":"survey"}`, description: "survey"},
		{name: "with a definition", text: `{"description":"survey","agent":"reviewer"}`, description: "survey", agent: "reviewer"},
		{name: "background with a definition", text: `{"description":" survey ","agent":" reviewer ","background":true}`, description: "survey", agent: "reviewer", background: true},
		{name: "not json", text: "survey"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			description, agent, background := agentCallDetails(tc.text)
			assert.Eq(t, tc.description, description)
			assert.Eq(t, tc.agent, agent)
			assert.Eq(t, tc.background, background)
		})
	}
}

// TestRendererAgentStatusDefinition: the status line names the dispatched agent
// definition after the sub-agent's description, and keeps exactly the earlier
// label when the call named no definition.
func TestRendererAgentStatusDefinition(t *testing.T) {
	label := func(text string) string {
		r := newRenderer(rendererOptions{Out: io.Discard, AgentProgress: "summary"})
		r.Handle(personal.Event{Kind: "tool_call", ToolName: "agent", CallID: "c1", Text: text})
		r.Handle(personal.Event{Kind: "agent_progress", CallID: "c1", Agent: "survey", ToolName: "file_grep"})
		return r.agentStatusLabel()
	}

	t.Run("without a definition the label is the earlier wording", func(t *testing.T) {
		got := label(`{"description":"survey"}`)
		assert.StrContains(t, got, "survey 1 次调用")
		assert.NotContains(t, got, "·")
	})

	t.Run("with a definition the name follows the description", func(t *testing.T) {
		assert.StrContains(t, label(`{"description":"survey","agent":"reviewer"}`), "survey · reviewer 1 次调用")
	})

	t.Run("the description truncates before the name", func(t *testing.T) {
		description := strings.Repeat("调", 30)
		got := label(`{"description":"` + description + `","agent":"reviewer"}`)
		assert.StrContains(t, got, strings.Repeat("调", 23)+"… · reviewer 1 次调用")
	})
}

// TestRendererLoopGuardLine: the loop guard's reminder is one gray line of its
// own (it never colors the tool_result line above it).
func TestRendererLoopGuardLine(t *testing.T) {
	var out bytes.Buffer
	r := newRenderer(rendererOptions{Out: &out})
	r.Handle(personal.Event{Kind: "tool_call", ToolName: "file_read", Text: `{"path":"a.go"}`})
	r.Handle(personal.Event{Kind: "tool_result", ToolName: "file_read", Text: "package a"})
	r.Handle(personal.Event{Kind: "loop_guard", ToolName: "file_read", Text: "↻ 重复调用 file_read ×3，已提醒模型"})
	got := out.String()
	assert.Eq(t, 1, strings.Count(got, "↻ 重复调用"), got)
	assert.StrContains(t, got, "↻ 重复调用 file_read ×3，已提醒模型")
}

// TestRendererGoPush: a go chain push line is light blue, apart from the gray
// hints, and plain without color.
func TestRendererGoPush(t *testing.T) {
	t.Run("colored", func(t *testing.T) {
		color.ForceColor()
		t.Cleanup(func() { color.RevertColorLevel() })
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out, Color: true}).GoPush("↻ :go 自动推回（第 1/9 次）：x")
		assert.StrContains(t, out.String(), "\x1b[94m↻ :go 自动推回（第 1/9 次）：x\x1b[0m")
	})
	t.Run("plain", func(t *testing.T) {
		var out bytes.Buffer
		newRenderer(rendererOptions{Out: &out}).GoPush("↻ x")
		assert.Eq(t, "↻ x\n", out.String())
	})
}
