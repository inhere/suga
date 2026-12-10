package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"
)

// The ACP driver (--driver acp): one `suga acp` process per task, driven by the
// acp-go-sdk client. `suga run` has no writable worker sub-agent, so a flow that
// needs workers (the supervisor definition) can only run through ACP or chat.
// Everything after the turns (stats, trace, sub-agent metrics) reuses the run
// driver's code; this file only replaces how a turn is sent and answered.

// acpClient implements acp.Client for the evaluation: it collects the answer of
// the running turn and approves every permission request once.
type acpClient struct {
	mu sync.Mutex
	// answer is the agent text since the last tool call of the turn. A new tool
	// call clears it, so only the text after the last tool call is the answer:
	// the same as the final "result" of `suga run`; narration between tool calls
	// must not reach the judge (it would make checks too lenient). A tool update
	// does not clear it: a call's own updates arrive before the model's next
	// text, and a late one (a background task or worker ending after the final
	// reply) would otherwise wipe the answer.
	answer strings.Builder
}

var _ acp.Client = (*acpClient)(nil)

func (c *acpClient) reset() {
	c.mu.Lock()
	c.answer.Reset()
	c.mu.Unlock()
}

func (c *acpClient) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.TrimSpace(c.answer.String())
}

func (c *acpClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	u := n.Update
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case u.AgentMessageChunk != nil:
		if t := u.AgentMessageChunk.Content.Text; t != nil {
			c.answer.WriteString(t.Text)
		}
	case u.ToolCall != nil:
		c.answer.Reset()
	}
	return nil
}

// RequestPermission answers every request (tool approvals and the approvals of a
// worker's writes alike) with the allow_once option; without one the request is
// cancelled, which the agent treats as a refusal.
func (c *acpClient) RequestPermission(_ context.Context, p acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	for _, o := range p.Options {
		if o.Kind == acp.PermissionOptionKindAllowOnce {
			return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(o.OptionId)}, nil
		}
	}
	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
		Cancelled: &acp.RequestPermissionOutcomeCancelled{Outcome: "cancelled"}}}, nil
}

var errACPUnsupported = errors.New("not supported by the eval ACP client")

func (c *acpClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errACPUnsupported
}
func (c *acpClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errACPUnsupported
}
func (c *acpClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errACPUnsupported
}
func (c *acpClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errACPUnsupported
}
func (c *acpClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errACPUnsupported
}
func (c *acpClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errACPUnsupported
}
func (c *acpClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errACPUnsupported
}
func (c *acpClient) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, errACPUnsupported
}
func (c *acpClient) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return errACPUnsupported
}

const driverACP = "acp"

// checkDriver validates --driver: acp drives suga only and takes none of the
// `suga run` pass-through arguments.
func (o *options) checkDriver() error {
	switch o.driver {
	case "", "run":
		return nil
	case driverACP:
		if o.agent != "suga" {
			return errors.New("--driver acp works only with --agent suga")
		}
		if o.probe {
			return errors.New("--driver acp is exclusive with --probe-prefix")
		}
		if strings.TrimSpace(o.sugaArgs) != "" {
			return errors.New("--suga-args are `suga run` arguments and do not apply to --driver acp")
		}
		return nil
	}
	return fmt.Errorf("unknown --driver %q (run|acp)", o.driver)
}

// acpSession is one running `suga acp` process with its open session.
type acpSession struct {
	sid     string // the session id session/new returned: what `suga inspect` takes
	conn    *acp.ClientSideConnection
	client  *acpClient
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  *os.File
	waited  chan struct{} // closed once cmd.Wait returned
	waitErr error
	once    sync.Once // close runs its steps once
}

// startACP starts `suga acp` in ws under ctx (the task's timeout/budget ctx:
// when it ends the process tree is killed), initializes the connection and
// opens a session in ws. stderrPath receives the server's stderr.
func startACP(ctx context.Context, bin, ws string, env []string, stderrPath string) (*acpSession, error) {
	cmd := exec.CommandContext(ctx, bin, "acp")
	cmd.Dir, cmd.Env = ws, env
	cmd.WaitDelay = 5 * time.Second
	prepareACPProcess(cmd) // own process group (unix) so the whole tree can be killed
	stderr, err := os.Create(stderrPath)
	if err != nil {
		return nil, err
	}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		stderr.Close()
		return nil, err
	}
	// The stdout side is an os.Pipe handed to the child as a plain file, so
	// cmd.Wait never has to copy or close it: the SDK's reader sees EOF when the
	// child (and any descendant holding the handle) is gone.
	pr, pw, err := os.Pipe()
	if err != nil {
		stderr.Close()
		return nil, err
	}
	cmd.Stdout = pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		stderr.Close()
		return nil, err
	}
	pw.Close() // the child owns the write end now
	s := &acpSession{client: &acpClient{}, cmd: cmd, stdin: stdin, stderr: stderr, waited: make(chan struct{})}
	go func() {
		s.waitErr = cmd.Wait()
		pr.Close()
		close(s.waited)
	}()
	s.conn = acp.NewClientSideConnection(s.client, stdin, pr)

	if _, err := s.conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		s.close()
		return nil, fmt.Errorf("acp initialize: %w", s.explain(ctx, err))
	}
	created, err := s.conn.NewSession(ctx, acp.NewSessionRequest{Cwd: ws, McpServers: []acp.McpServer{}})
	if err != nil {
		s.close()
		return nil, fmt.Errorf("acp session/new: %w", s.explain(ctx, err))
	}
	s.sid = string(created.SessionId)
	return s, nil
}

// setOption sets one select config option of the session (mode, agent).
func (s *acpSession) setOption(ctx context.Context, id, value string) error {
	_, err := s.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: acp.SessionId(s.sid), ConfigId: acp.SessionConfigId(id), Value: acp.SessionConfigValueId(value)}})
	if err != nil {
		return fmt.Errorf("acp set %s=%s: %w", id, value, s.explain(ctx, err))
	}
	return nil
}

// configure applies the per-task session options before the first prompt:
// read_only mode unless the task allows writes (the ACP default mode writes and
// has the worker enabled), and the variant's agent definition when it has one.
func (s *acpSession) configure(ctx context.Context, allowWrite bool, agent string) error {
	if !allowWrite {
		if err := s.setOption(ctx, "mode", "read_only"); err != nil {
			return err
		}
	}
	if agent != "" {
		return s.setOption(ctx, "agent", agent)
	}
	return nil
}

// prompt sends one turn and returns its answer (the text after the last tool
// call). Any stop reason but end_turn is an error, like a failing `suga run`.
func (s *acpSession) prompt(ctx context.Context, text string) (string, error) {
	s.client.reset()
	res, err := s.conn.Prompt(ctx, acp.PromptRequest{SessionId: acp.SessionId(s.sid), Prompt: []acp.ContentBlock{acp.TextBlock(text)}})
	answer := s.client.text()
	if err != nil {
		return answer, fmt.Errorf("acp prompt: %w", s.explain(ctx, err))
	}
	if res.StopReason != acp.StopReasonEndTurn {
		return answer, fmt.Errorf("acp prompt: stop reason %s", res.StopReason)
	}
	return answer, nil
}

// explain prefers the context's own error (timeout, budget stop) over the
// "connection closed" error the killed process leaves behind, and appends the
// tail of the server's stderr.
func (s *acpSession) explain(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if b, rerr := os.ReadFile(s.stderr.Name()); rerr == nil {
		if tail := strings.TrimSpace(string(b)); tail != "" {
			if len(tail) > 400 {
				tail = tail[len(tail)-400:]
			}
			return fmt.Errorf("%w: %s", err, tail)
		}
	}
	return err
}

// close ends the session's process: stdin EOF asks the server to exit (it kills
// its background tasks), and after a grace period, or when it hangs, the whole
// process tree is killed. It returns after the process is gone (or 10s later
// with a note on stderr, never blocking the run longer).
func (s *acpSession) close() { s.once.Do(s.shutdown) }

func (s *acpSession) shutdown() {
	_ = s.stdin.Close()
	select {
	case <-s.waited:
	case <-time.After(5 * time.Second):
	}
	// Always kill the tree: descendants (shell tasks the agent started) may
	// outlive the server. On a process that already exited this is a no-op.
	killACPTree(s.cmd)
	select {
	case <-s.waited:
	case <-time.After(10 * time.Second):
		fmt.Fprintln(os.Stderr, "eval: warning: suga acp process did not exit after kill")
	}
	_ = s.stderr.Close()
}
