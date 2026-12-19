package wiring

// Provider, capability and price/mode builders used by Open.

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	gkconfig "github.com/gookit/config/v2"
	appconfig "github.com/inhere/suga/internal/config"
	"github.com/inhere/suga/internal/judge/stalljudge"
	"github.com/inhere/suga/internal/personal"
	"github.com/inhere/suga/pkg/agentcore"
	"github.com/inhere/suga/pkg/agentcore/api"
	"github.com/inhere/suga/pkg/agentcore/llm"
	"github.com/inhere/suga/pkg/agentcore/tools"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
	"github.com/inhere/suga/pkg/agentcore/tools/native"
)

// buildMainProvider builds the main provider without budget estimation. It is
// kept as the default helper for tests and callers that intentionally assemble
// an unbudgeted provider.
func buildMainProvider(settings appconfig.ModelSettings) (agentcore.Provider, error) {
	return buildMainProviderSpecs(settings.Main, settings.Fallbacks)
}

// buildMainProviderWithEstimate wraps every real provider before it enters the
// fallback pool. This preserves member capabilities and lets pool attempts carry
// their own model's estimated usage into the observer.
func buildMainProviderWithEstimate(settings appconfig.ModelSettings, options personal.EstimateOptions) (agentcore.Provider, error) {
	return buildMainProviderSpecsWithEstimate(settings.Main, settings.Fallbacks, options)
}

func buildMainProviderSpecs(mainSpec appconfig.ModelSpec, fallbacks []appconfig.ModelSpec) (agentcore.Provider, error) {
	return buildMainProviderSpecsWithEstimate(mainSpec, fallbacks, personal.EstimateOptions{Mode: personal.EstimateOff})
}

func buildMainProviderSpecsWithEstimate(mainSpec appconfig.ModelSpec, fallbacks []appconfig.ModelSpec, options personal.EstimateOptions) (agentcore.Provider, error) {
	main, err := buildProviderWithEstimate(mainSpec, options)
	if err != nil {
		return nil, err
	}
	if len(fallbacks) == 0 {
		return main, nil
	}
	providers := []llm.Provider{main}
	for i, spec := range fallbacks {
		fb, err := buildProviderWithEstimate(spec, options)
		if err != nil {
			return nil, fmt.Errorf("fallback_models[%d]: %w", i, err)
		}
		providers = append(providers, fb)
	}
	return llm.NewPool(providers), nil
}

func buildProviderWithEstimate(spec appconfig.ModelSpec, options personal.EstimateOptions) (agentcore.Provider, error) {
	// The global network.proxy selector is resolved once per provider; a bad
	// value fails startup here (see validateNetworkProxy).
	selector, err := networkProxySelector()
	if err != nil {
		return nil, err
	}
	provider, err := appconfig.BuildProviderWithProxy(spec, networkProxyFunc(selector))
	if err != nil {
		return nil, err
	}
	return personal.NewEstimatingProvider(provider, options), nil
}

// buildScenarioProvider builds the provider of one per-scenario model
// (models.idle / models.handoff): an unset scenario (nil spec) returns nil and
// "" — the runtime then falls back to the compact model.
func buildScenarioProvider(spec *appconfig.ModelSpec, options personal.EstimateOptions) (agentcore.Provider, string, error) {
	if spec == nil {
		return nil, "", nil
	}
	built, err := buildProviderWithEstimate(*spec, options)
	if err != nil {
		return nil, "", err
	}
	return built, spec.Model, nil
}

// newOriginJudge reads tools.origin_judge.* (a bad timeout fails startup) and
// returns the judge for originGuard, or nil when it is off. The model is
// models.judge, else models.compact, else the main model (main is already
// built); the provider is built on first use, so a judge that never fires costs
// nothing and a broken judge model only degrades to the plain screen.
func newOriginJudge(settings appconfig.ModelSettings, main agentcore.Provider, estimate personal.EstimateOptions) (*originJudge, error) {
	cfg, err := appconfig.ReadOriginJudgeSettings()
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled {
		return nil, nil
	}
	spec, ok := judgeModelSpec(settings)
	var (
		once     sync.Once
		built    agentcore.Provider
		buildErr error
	)
	return &originJudge{timeout: cfg.Timeout, decision: newDecisionJudge(settings), provider: func() (agentcore.Provider, error) {
		if !ok {
			return main, nil
		}
		once.Do(func() { built, buildErr = buildProviderWithEstimate(spec, estimate) })
		return built, buildErr
	}}, nil
}

// newStallJudge returns the stall judge personal.Runner calls (nil Runner
// config = no judging). It shares judgeModelSpec with the origin judge but not
// its switch: tools.origin_judge.* is not read, agents.nudge_judge is checked by
// the Runner. The provider is built on first use, so a judge that never fires
// costs nothing; a broken judge model makes each call fail, which the Runner
// records as decision=error and does not push.
func newStallJudge(settings appconfig.ModelSettings, main agentcore.Provider, estimate personal.EstimateOptions) func(context.Context, stalljudge.Input) (stalljudge.Verdict, error) {
	spec, ok := judgeModelSpec(settings)
	var (
		once     sync.Once
		built    agentcore.Provider
		buildErr error
	)
	provider := func() (agentcore.Provider, error) {
		if !ok {
			return main, nil
		}
		once.Do(func() { built, buildErr = buildProviderWithEstimate(spec, estimate) })
		return built, buildErr
	}
	decision := newDecisionJudge(settings)
	return func(ctx context.Context, in stalljudge.Input) (stalljudge.Verdict, error) {
		fallback := ""
		if decision != nil {
			ans, inTok, outTok, err := decision.ask(ctx, stalljudge.DecisionState(in), stalljudge.DecisionQuestion())
			if err == nil {
				var v stalljudge.Verdict
				if v, err = stalljudge.FromDecision(ans); err == nil {
					v.InTokens, v.OutTokens = inTok, outTok
					return v, nil
				}
			}
			// ctx is the caller's budget (personal's 20s, or a cancelled turn):
			// when it has ended there is nothing left to fall back with, and the
			// error goes back as it is.
			if cerr := ctx.Err(); cerr != nil {
				return stalljudge.Verdict{}, cerr
			}
			slog.Warn("stall decision model failed; falling back to the chat judge", "err", err)
			fallback = fallbackReason(err)
		}
		p, err := provider()
		if err != nil {
			return stalljudge.Verdict{Fallback: fallback}, err
		}
		v, err := stalljudge.Judge(ctx, p, in)
		v.Fallback = fallback
		return v, err
	}
}

// originJudgeThinking is the thinking level of the judge when models.judge is
// not set and it falls back to models.compact or the main model: a reasoning
// main model at its own level took 10-60s per verdict in the 2026-11-11 eval,
// past the timeout, while minimal judged the same cases alike in about 9s
// (user 2026-11-11: “裁决回退用 minimal、超时 45 秒”). It is low now: providers
// accept different levels and minimal is not universal (command-code takes
// off|low|medium|high|xhigh|max and rejects it, so every verdict failed;
// suga-w4mt), while low is accepted by OpenAI, Claude and command-code alike.
const originJudgeThinking = "low"

// judgeModelSpec picks the judge model: models.judge as configured, else
// models.compact, else the main model, the fallbacks at originJudgeThinking.
// ok is false only when the main spec names no model (settings built without
// one, as in some tests); the caller then uses the main provider as it is.
//
// models.judge_thinking, when set, overrides the level on both paths (it only
// changes the judge's copy of the spec, never the main model's).
func judgeModelSpec(settings appconfig.ModelSettings) (appconfig.ModelSpec, bool) {
	if settings.Judge != nil {
		spec := *settings.Judge
		if settings.JudgeThinking != "" {
			spec.Thinking = settings.JudgeThinking
		}
		return spec, true
	}
	spec := settings.Main
	if settings.Compact != nil {
		spec = *settings.Compact
	}
	if spec.Model == "" {
		return appconfig.ModelSpec{}, false
	}
	spec.Thinking = originJudgeThinking
	if settings.JudgeThinking != "" {
		spec.Thinking = settings.JudgeThinking
	}
	return spec, true
}

// estimateOptionsForBudget disables the estimator when no budget is configured;
// otherwise it applies the resolved budget policy to every provider path.
func estimateOptionsForBudget(tokens int, costUSD float64, mode string, factor float64) personal.EstimateOptions {
	if tokens <= 0 && costUSD <= 0 {
		return personal.EstimateOptions{Mode: personal.EstimateOff}
	}
	if mode == "" {
		mode = personal.EstimateAuto
	}
	if factor <= 0 {
		factor = 1
	}
	return personal.EstimateOptions{Mode: mode, Factor: factor}
}

// configuredModelOptions uses the same canonical catalog projection as the
// offline models command. Runtime-only details such as provider specs and
// output limits are attached after the projection has fixed ref order. The
// model flag is included so an explicit current model is also selectable and
// receives the same current marker in chat.
func configuredModelOptions(model string) ([]ModelOption, map[string]appconfig.ModelSpec, error) {
	providers, err := appconfig.ReadProviders()
	if err != nil {
		return nil, nil, err
	}
	settings, err := appconfig.ReadModelSettings(model)
	if err != nil {
		return nil, nil, err
	}
	switchable, err := appconfig.SwitchableModelSpecs(providers, settings)
	if err != nil {
		return nil, nil, err
	}
	options := make([]ModelOption, 0, len(switchable))
	specs := make(map[string]appconfig.ModelSpec, len(switchable))
	for _, spec := range switchable {
		ref := spec.Ref()
		specs[ref] = spec
		options = append(options, ModelOption{Provider: spec.Provider.ID, Model: spec.Model,
			Thinking: spec.ThinkingLevel(), ContextWindow: appconfig.ContextWindowFor(spec),
			MaxOutputTokens: appconfig.MaxOutputTokensFor(spec)})
	}
	return options, specs, nil
}

// switchableModelSpec looks ref up in the switchable model set (keyed by the
// official "provider/model" ref). A ref that is not a key may still be a
// provider alias (providers.<id>.aliases): it goes through ResolveModel, the one
// reader that knows about aliases, and the official ref it returns is looked up
// again. ok is false when neither matches.
func switchableModelSpec(specs map[string]appconfig.ModelSpec, ref string) (appconfig.ModelSpec, bool) {
	if spec, ok := specs[ref]; ok {
		return spec, true
	}
	// Only a "<prefix>/<model>" reference can name a provider by its alias; a bare
	// name keeps the old behaviour (not switchable) instead of being loose-matched
	// across every provider here.
	if !strings.Contains(ref, "/") {
		return appconfig.ModelSpec{}, false
	}
	providers, err := appconfig.ReadProviders()
	if err != nil {
		return appconfig.ModelSpec{}, false
	}
	resolved, err := appconfig.ResolveModel(ref, providers, "")
	if err != nil {
		return appconfig.ModelSpec{}, false
	}
	spec, ok := specs[resolved.Ref()]
	return spec, ok
}

func appendSystemPrompt(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return os.Getenv("SUGA_APPEND_SYSTEM_PROMPT")
}

func buildPersonalCapabilities(workspace string, dirs *native.AddDirs, allowWrite bool) (defaultCapabilities, error) {
	return buildPersonalCapabilitiesWithServers(context.Background(), workspace, dirs, allowWrite, nil)
}

func buildPersonalCapabilitiesWithServers(ctx context.Context, workspace string, dirs *native.AddDirs, allowWrite bool, servers []mcp.ServerSettings) (defaultCapabilities, error) {
	return buildPersonalCapabilitiesWithServersAndSnapshot(ctx, workspace, dirs, allowWrite, servers, nil)
}

func buildPersonalCapabilitiesWithServersAndSnapshot(ctx context.Context, workspace string, dirs *native.AddDirs, allowWrite bool, servers []mcp.ServerSettings, snapshotter native.Snapshotter) (defaultCapabilities, error) {
	return buildPersonalCapabilitiesWithExtras(ctx, workspace, dirs, allowWrite, servers, snapshotter, nil, native.ReadDenyList{})
}

// buildPersonalCapabilitiesWithExtras is buildPersonalCapabilitiesWithServersAndSnapshot
// with extra, the host's in-process tools (Options.ExtraTools). They are part of
// the main session in every mode; only sub-agents never get them (subagent.go).
func buildPersonalCapabilitiesWithExtras(ctx context.Context, workspace string, dirs *native.AddDirs, allowWrite bool, servers []mcp.ServerSettings, snapshotter native.Snapshotter, extra []api.Tool, readDeny native.ReadDenyList) (defaultCapabilities, error) {
	if allowWrite {
		return buildDefaultCapabilitiesWithExtras(ctx, workspace, dirs, servers, snapshotter, extra, readDeny)
	}
	// Read-only: only the catalog's read tools, and no MCP (ACP read_only
	// sessions must not start MCP servers).
	registry := tools.NewRegistry()
	for _, tool := range native.BuildTools(nativeEnvWithSnapshot(workspace, dirs, snapshotter, readDeny), false) {
		registry.Register(tool)
	}
	if err := registerHostTools(registry, extra); err != nil {
		return defaultCapabilities{}, err
	}
	if err := applyDisabledTools(registry); err != nil {
		return defaultCapabilities{}, err
	}
	return defaultCapabilities{Registry: registry}, nil
}

// buildPersonalCLICapabilitiesWithExtras is the CLI capability build with
// extra, the host's in-process tools (Options.ExtraTools); nil builds the
// historical tool set. Open passes them in.
func buildPersonalCLICapabilitiesWithExtras(ctx context.Context, workspace string, dirs *native.AddDirs, allowWrite bool, servers []mcp.ServerSettings, snapshotter native.Snapshotter, extra []api.Tool, readDeny native.ReadDenyList) (defaultCapabilities, error) {
	if allowWrite {
		return buildDefaultCapabilitiesWithExtras(ctx, workspace, dirs, servers, snapshotter, extra, readDeny)
	}
	built, err := buildPersonalCapabilitiesWithExtras(ctx, workspace, dirs, false, nil, nil, extra, readDeny)
	if err != nil {
		return defaultCapabilities{}, err
	}
	configured, err := appconfig.ReadMCPServerSettings()
	if err != nil {
		_ = built.Close()
		return defaultCapabilities{}, err
	}
	for _, settings := range append(configured, servers...) {
		provider, err := mcpProviderFactory(ctx, settings)
		if err != nil {
			_ = built.Close()
			return defaultCapabilities{}, fmt.Errorf("build mcp provider %q: %w", settings.ID, err)
		}
		if err := provider.RegisterTools(built.Registry); err != nil {
			_ = provider.Close()
			_ = built.Close()
			return defaultCapabilities{}, fmt.Errorf("register mcp tools for %q: %w", settings.ID, err)
		}
		built.recordConflicts(provider)
		built.closers = append(built.closers, provider)
	}
	// The read-only builder already applied tools.disabled; the MCP tools were
	// registered after that, so drop the disabled ones among them here.
	removeDisabledTools(built.Registry, nil)
	return built, nil
}

// priceLookup adapts the configured model prices for personal, which never
// reads global configuration itself.
func priceLookup(settings appconfig.ModelSettings) func(provider, model string) (personal.Price, bool) {
	lookup := settings.PriceLookup()
	return func(provider, model string) (personal.Price, bool) {
		p, ok := lookup(provider, model)
		return personal.Price{Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite}, ok
	}
}

// runMode names the run mode for turn_context events.
func runMode(allowWrite bool) string {
	if allowWrite {
		return personal.ModeAllowWrite
	}
	return personal.ModeReadOnly
}

// toolNameList reads a list of tool names; unset means def, an explicit empty
// list means none. Anything but a list of non-empty strings is a startup
// error.
func toolNameList(key string, def []string) ([]string, error) {
	raw := gkconfig.Get(key)
	if raw == nil {
		return def, nil
	}
	var items []any
	switch value := raw.(type) {
	case []string:
		for _, v := range value {
			items = append(items, v)
		}
	case []any:
		items = value
	default:
		return nil, fmt.Errorf("%s must be a list of tool names", key)
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		name, ok := item.(string)
		if !ok || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("%s must contain non-empty tool names, got %v", key, item)
		}
		names = append(names, strings.TrimSpace(name))
	}
	return names, nil
}
