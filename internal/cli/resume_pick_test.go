package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gookit/cliui/interact/backend"
	"github.com/gookit/goutil/x/assert"

	"github.com/inhere/suga/internal/personal"
)

// fakePicker records what the chooser was offered and answers with pick.
type fakePicker struct {
	interactive bool
	pick        string
	err         error
	called      int
	offered     []string
}

func (f *fakePicker) picker() resumePicker {
	return resumePicker{
		interactive: func(io.Reader, io.Writer) bool { return f.interactive },
		choose: func(_ context.Context, _ string, rows []sessionRow, _ io.Reader, _ io.Writer) (string, error) {
			f.called++
			f.offered = nil
			for _, r := range rows {
				f.offered = append(f.offered, r.ID)
			}
			return f.pick, f.err
		},
	}
}

func TestApplyResumePick(t *testing.T) {
	ctx := seedSessions(t)
	pickOpts := func(id string) personalOptions { return personalOptions{ResumeID: id} }
	run := func(mode string, opts personalOptions, f *fakePicker) (personalOptions, string, error) {
		var stderr strings.Builder
		got, err := applyResumePick(ctx, mode, opts, strings.NewReader(""), io.Discard, &stderr, f.picker())
		return got, stderr.String(), err
	}

	t.Run("found id skips the picker", func(t *testing.T) {
		f := &fakePicker{interactive: true, pick: "s01"}
		got, _, err := run("chat", pickOpts("s02"), f)
		assert.NoErr(t, err)
		assert.Eq(t, 0, f.called)
		assert.Eq(t, "s02", got.ResumeID)
	})
	t.Run("missing id without a terminal is left to the normal error", func(t *testing.T) {
		f := &fakePicker{interactive: false, pick: "s01"}
		got, _, err := run("chat", pickOpts("zqschedule"), f)
		assert.NoErr(t, err)
		assert.Eq(t, 0, f.called)
		assert.Eq(t, "zqschedule", got.ResumeID)
	})
	t.Run("keywords match across directories and the choice replaces the id", func(t *testing.T) {
		f := &fakePicker{interactive: true, pick: "s03"}
		got, notice, err := run("chat", pickOpts("zqschedule"), f)
		assert.NoErr(t, err)
		assert.Eq(t, []string{"s03"}, f.offered) // s03 lives in /work/b: --all scope
		assert.Eq(t, "s03", got.ResumeID)
		assert.Eq(t, "", notice)
	})
	t.Run("an id prefix matches", func(t *testing.T) {
		f := &fakePicker{interactive: true, pick: "s10"}
		_, _, err := run("chat", pickOpts("s1"), f) // not an id itself: matches s10 and s11
		assert.NoErr(t, err)
		assert.Contains(t, f.offered, "s10")
		assert.Contains(t, f.offered, "s11")
	})
	t.Run("no match offers this directory's recent sessions with a notice", func(t *testing.T) {
		f := &fakePicker{interactive: true, pick: "s00"}
		got, notice, err := run("chat", pickOpts("zqnothing"), f)
		assert.NoErr(t, err)
		assert.Eq(t, "s00", got.ResumeID)
		assert.Eq(t, []string{"s00", "s02", "s04", "s06", "s08", "s10"}, f.offered)
		assert.Contains(t, notice, "zqnothing")
	})
	t.Run("cancel reports the sentinel", func(t *testing.T) {
		f := &fakePicker{interactive: true, err: errResumePickCancelled}
		_, _, err := run("chat", pickOpts("zqschedule"), f)
		assert.True(t, errors.Is(err, errResumePickCancelled))
	})
	t.Run("run mode, --from and --session-id never pick", func(t *testing.T) {
		f := &fakePicker{interactive: true, pick: "s03"}
		got, _, err := run("run", pickOpts("zqschedule"), f)
		assert.NoErr(t, err)
		assert.Eq(t, "zqschedule", got.ResumeID)
		_, _, err = run("chat", personalOptions{ResumeID: "zqschedule", FromID: "s01"}, f)
		assert.NoErr(t, err)
		_, _, err = run("chat", personalOptions{ResumeID: "zqschedule", SessionID: "x"}, f)
		assert.NoErr(t, err)
		assert.Eq(t, 0, f.called)
	})
}

func TestApplyResumePickNoSessions(t *testing.T) {
	t.Setenv("SUGA_HOME", shortCLIHome(t))
	t.Setenv("SUGA_HOOKS", "off")
	f := &fakePicker{interactive: true, pick: "x"}
	_, err := applyResumePick(context.Background(), "chat", personalOptions{ResumeID: "auto"}, strings.NewReader(""), io.Discard, io.Discard, f.picker())
	assert.Err(t, err)
	assert.Eq(t, "session not found: auto", err.Error())
	var nf personal.SessionNotFoundError
	assert.True(t, errors.As(err, &nf))
	assert.Eq(t, 0, f.called)
}

func TestRunPersonalResumePickCancel(t *testing.T) {
	ctx := seedSessions(t)
	old := defaultResumePicker
	t.Cleanup(func() { defaultResumePicker = old })
	f := &fakePicker{interactive: true, err: errResumePickCancelled}
	defaultResumePicker = f.picker()
	var stderr strings.Builder
	// A cancelled picker returns before anything else (the runtime, chat) starts.
	err := runPersonalWithOptions(ctx, "chat", personalOptions{ResumeID: "zqschedule"}, strings.NewReader(""), io.Discard, &stderr)
	assert.NoErr(t, err)
	assert.Eq(t, 1, f.called)
	assert.Contains(t, stderr.String(), cliText(cliTranslator(), "cli.resume.cancelled"))
}

func TestSessionPickLabel(t *testing.T) {
	r := sessionRow{ID: "s1", Title: "fix  the\nbug", Cwd: "/a/b/c", Pin: "keep"}
	now := r.UpdatedAt.Add(3 * 60 * 60 * 1e9)
	assert.Eq(t, "[keep] fix the bug · 3h ago · …/b/c", sessionPickLabel(r, now))
}

func TestDecodeKeySequence(t *testing.T) {
	cases := []struct {
		name, params string
		final        byte
		want         backend.Key
	}{
		{"up", "", 'A', backend.KeyUp},
		{"down (SS3 and CSI alike)", "", 'B', backend.KeyDown},
		{"shift tab", "", 'Z', backend.KeyShiftTab},
		{"page down", "6", '~', backend.KeyPageDown},
		{"delete", "3", '~', backend.KeyDelete},
		{"unknown is ignored, not Esc", "99", '~', backend.KeyUnknown},
		{"modified arrow is ignored", "1;5", 'X', backend.KeyUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev := decodeKeySequence(c.params, c.final)
			assert.Eq(t, backend.EventKey, ev.Type)
			assert.Eq(t, c.want, ev.Key)
		})
	}
}
