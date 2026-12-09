package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/gookit/goutil/cflag/capp"
	"github.com/inhere/suga/internal/acpserver"
	"github.com/inhere/suga/internal/agentdef"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/wiring"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

func newACPCommand(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) *capp.Cmd {
	var approve string
	var yolo bool
	acp := capp.NewCmd("acp", "Serve an ACP session over stdio", func(c *capp.Cmd) error {
		if len(c.RemainArgs()) != 0 {
			return fmt.Errorf("suga acp does not accept arguments")
		}
		// The tier is fixed for the whole process: the client cannot change it.
		approval, err := wiring.ResolveApprovalMode(approve, yolo)
		if err != nil {
			return err
		}
		if err := RunPersonalACP(ctx, stdin, stdout, approval); err != nil {
			return fmt.Errorf("acp: %w", err)
		}
		return nil
	})
	acp.SetOutput(stderr)
	acp.StringVar(&approve, "approve", "", approveFlagUsage)
	acp.BoolVar(&yolo, "yolo", false, yoloFlagUsage)
	return acp
}

// RunPersonalACP serves the same persistent personal runner used by CLI over stdio.
// approval is the process-wide tier (suga acp --approve/--yolo; "" = today's
// behaviour).
func RunPersonalACP(ctx context.Context, input io.Reader, output io.Writer, approval tools.ApprovalMode) error {
	// Background tasks belong to the ACP process, not a prompt: each prompt
	// opens its own runtime, while a task keeps running across turns (its end
	// notice goes into the session's next prompt). session/cancel cancels the
	// turn only; tasks still running when the connection closes are killed.
	taskManager, _, err := wiring.NewTaskManager(nil)
	if err != nil {
		return err
	}
	defer taskManager.Close()
	// ContentBlock::Image is declared (design 0.3, ACP second phase) when any
	// model of this configuration can see pictures; initialize happens before
	// any session exists, so the offline catalog decides.
	promptImage, err := promptImageCapability()
	if err != nil {
		return err
	}
	// The UI catalog is resolved once at startup: the notices the server sends
	// the client itself (session/list hints, session/load notes) use it, and each
	// prompt's runtime resolves the same language through wiring.Open.
	translator, _, err := wiring.AssembleTranslator()
	if err != nil {
		return err
	}
	return acpserver.Serve(ctx, input, output, func(ctx context.Context, cwd string, readOnly bool, servers []mcp.ServerSettings, gate acpserver.TurnGate, agent *agentdef.Effective) (acpserver.Runtime, error) {
		workspace, err := filepath.Abs(cwd)
		if err != nil {
			return acpserver.Runtime{}, fmt.Errorf("resolve ACP workspace: %w", err)
		}
		// The agent definitions of this workspace and their resolver (design
		// 2026-12-07 T4): the client selects one before the first prompt, and every
		// later opening gets the cached definition.
		agents, loadAgentFn, err := acpAgents(workspace)
		if err != nil {
			return acpserver.Runtime{}, err
		}
		// A read-only definition narrows the turn like the session's read_only
		// mode: no write tools, memory writes off.
		readOnly = readOnly || (agent != nil && agent.ReadOnly)
		// The gate is both the notification hook and the approval policy. A nil
		// gate (session create/load, no turn) leaves the approver nil, which the
		// approval layer treats as deny-all.
		var hooks []agentcore.Hook
		var approver tools.Approver
		var memoryConfirm wiring.MemoryConfirmFunc
		// A worker of this prompt is judged by the ACP session's own view (design
		// D5): its external-origin set, its policy and the gate as the asker. The
		// session-level state outlives this prompt's runtime, so only the seams are
		// handed over, never the runtime itself.
		workerOptions := wiring.WorkerOptions{Enabled: !readOnly}
		if gate != nil {
			hooks, approver, memoryConfirm = []agentcore.Hook{gate}, gate, gate.ConfirmMemory
			if session, ok := gate.(acpserver.SessionGate); ok {
				workerOptions.Origin, workerOptions.Policy, workerOptions.Asker = session.Origin(), session.WorkerPolicy(), session
			}
		}
		// read_only also limits the memory tool to get/search; memory writes of
		// a tainted session are confirmed through the gate's permission request.
		opts := wiring.Options{Workspace: workspace, RuleCWD: workspace, AllowWrite: !readOnly,
			MemoryReadOnly: readOnly, MemoryConfirm: memoryConfirm, ApprovalMode: approval, Servers: servers, Hooks: hooks, Approver: approver,
			Tasks: taskManager, Worker: workerOptions}
		if agent != nil {
			// The definition's model is the session's model unless the client picked
			// another one (then Resolve already put it in Effective.Model).
			opts.Model = agent.Model
			opts.Agent = wiring.AgentOptions{Name: agent.Name, Source: agent.Source.String(), Tools: agent.Tools, Prompt: agent.Prompt}
		}
		// Every prompt opens its runtime, so every prompt loads the workspace's
		// definitions (design 方案 4): a file changed mid-session changes the next
		// turn's schema, an unchanged set keeps the request prefix. ACP has no
		// --no-project-rules, so no definition is excluded here.
		wiring.EnsureBuiltinAgents()
		dispatch, err := loadDispatchable(workspace)
		if err != nil {
			return acpserver.Runtime{}, err
		}
		opts.Agent.Dispatch = dispatch
		// The session's own model (the client's select, or the one a restored
		// session last used) beats the default and the definition's model on every
		// opening; the server carries it on the context.
		if ref := acpserver.SessionModelFrom(ctx); ref != "" {
			opts.Model = ref
		}
		runtime, err := wiring.Open(ctx, opts)
		if err != nil {
			return acpserver.Runtime{}, err
		}
		wiring.StartTrashPurge() // background, once per process
		registry := runtime.Registry
		lookup := func(name string) agentcore.Tool {
			tool, err := registry.Get(name)
			if err != nil {
				return nil
			}
			return tool
		}
		models := make([]acpserver.ModelOption, 0, len(runtime.ModelOptions()))
		for _, m := range runtime.ModelOptions() {
			models = append(models, acpserver.ModelOption{Ref: m.Ref(), Name: m.Model, Thinking: m.Thinking})
		}
		// The model select and its switch ride on the runtime: CurrentModel reads
		// the runner's live main model, SwitchModel goes through conversation's
		// :model path (wiring.Runtime.SwitchModel) so persistence and trace agree.
		rt := acpserver.Runtime{Runner: runtime.Runner, Close: runtime.Close, LookupTool: lookup,
			Policy: runtime.ACPPolicy, ContextWindow: runtime.ContextWindow, Vision: runtime.VisionGate(),
			Models: models, Translator: runtime.Translator, Agents: agents, LoadAgent: loadAgentFn,
			CurrentModel: func() string {
				provider, model, _, _ := runtime.Runner.ModelSettings()
				if provider == "" || model == "" {
					return ""
				}
				return provider + "/" + model
			},
			SwitchModel: func(ctx context.Context, sessionID, ref string) (string, error) {
				option, err := runtime.SwitchModel(ctx, sessionID, ref)
				if err != nil {
					return "", err
				}
				return option.Ref(), nil
			}}
		return rt, nil
	}, promptImage, acpserver.WithTranslator(translator), acpserver.WithApprovalMode(approval))
}

// promptImageCapability reads the configured providers and model roles and
// reports whether one of the model catalog's entries can see pictures.
func promptImageCapability() (bool, error) {
	providers, err := appconfig.ReadProviders()
	if err != nil {
		return false, err
	}
	settings, err := appconfig.ReadModelSettings("")
	if err != nil {
		return false, err
	}
	return appconfig.AnyVisionModel(providers, settings), nil
}
