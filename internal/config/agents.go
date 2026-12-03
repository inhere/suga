package axconfig

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	gkconfig "github.com/gookit/config/v2"
)

// AgentSettings configure sub-agents (agents.*; the agent tool).
type AgentSettings struct {
	// Enabled registers the agent tool (agents.enabled, default true).
	Enabled bool
	// Worker allows the agent tool to start workers - sub-agents that may write
	// files and run shell commands (agents.worker, default true). It widens what
	// a sub-agent may do, so it is a protected key: a suga session cannot change
	// it through `config set`, a human at a terminal outside suga still can.
	Worker bool
	// Model is the sub-agents' model, <provider>/<model> (agents.model; empty:
	// the main model).
	Model string
	// MaxSteps, MaxTokens (uncached input plus output) and Timeout make a
	// sub-agent wrap up its report (agents.max_steps 30, agents.max_tokens
	// 400000, agents.timeout 10m).
	MaxSteps  int
	MaxTokens int
	Timeout   time.Duration
}

// DefaultAgentSettings are the agents.* defaults.
var DefaultAgentSettings = AgentSettings{Enabled: true, Worker: true, MaxSteps: 30, MaxTokens: 400_000, Timeout: 10 * time.Minute}

// ReadNudgeSetting reads agents.nudge (default on): whether a turn that looks
// finished too early is checked (personal.CheckNudge). "on"/"true" and
// "off"/"false" are accepted; off makes every host skip the check.
func ReadNudgeSetting() (bool, error) {
	const key = "agents.nudge"
	if gkconfig.Get(key) == nil {
		return true, nil
	}
	raw := strings.TrimSpace(gkconfig.String(key))
	switch strings.ToLower(raw) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return true, fmt.Errorf("%s must be on or off, got %q", key, raw)
}

// ReadNudgeChatSetting reads agents.nudge_chat (default "hint"): what chat does
// with a hit of the "stopped too early" check at startup - "hint" only shows a
// line, "auto" pushes the model back like run does (keyboard-started turns
// only). Switching it off is agents.nudge's job. An invalid value returns
// "hint" and an error, so chat can report it once and carry on.
func ReadNudgeChatSetting() (string, error) {
	const key = "agents.nudge_chat"
	if gkconfig.Get(key) == nil {
		return "hint", nil
	}
	raw := strings.TrimSpace(gkconfig.String(key))
	switch mode := strings.ToLower(raw); mode {
	case "hint", "auto":
		return mode, nil
	}
	return "hint", fmt.Errorf("%s must be hint or auto, got %q", key, raw)
}

// ReadNudgeJudgeSetting reads agents.nudge_judge (default on): whether run and
// chat's auto mode may ask the judge model if a turn without rule evidence
// stopped half way (personal.Runner.StallFinding). It has no effect while
// agents.nudge is off. An invalid value returns true and an error.
func ReadNudgeJudgeSetting() (bool, error) {
	const key = "agents.nudge_judge"
	if gkconfig.Get(key) == nil {
		return true, nil
	}
	raw := strings.TrimSpace(gkconfig.String(key))
	switch strings.ToLower(raw) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return true, fmt.Errorf("%s must be on or off, got %q", key, raw)
}

// ReadAgentSettings reads agents.*; unset keys take DefaultAgentSettings.
func ReadAgentSettings() (AgentSettings, error) {
	out := DefaultAgentSettings
	if raw := gkconfig.Get("agents.enabled"); raw != nil {
		b, ok := raw.(bool)
		if !ok {
			return out, fmt.Errorf("agents.enabled must be true or false, got %v", raw)
		}
		out.Enabled = b
	}
	if raw := gkconfig.Get("agents.worker"); raw != nil {
		b, ok := raw.(bool)
		if !ok {
			return out, fmt.Errorf("agents.worker must be true or false, got %v", raw)
		}
		out.Worker = b
	}
	out.Model = strings.TrimSpace(gkconfig.String("agents.model"))
	for key, dst := range map[string]*int{"agents.max_steps": &out.MaxSteps, "agents.max_tokens": &out.MaxTokens} {
		if gkconfig.Get(key) == nil {
			continue
		}
		raw := strings.TrimSpace(gkconfig.String(key))
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return out, fmt.Errorf("%s must be a whole number >= 1, got %q", key, raw)
		}
		*dst = n
	}
	if gkconfig.Get("agents.timeout") != nil {
		d, err := parseIdleDuration(strings.TrimSpace(gkconfig.String("agents.timeout")))
		if err != nil || d == 0 {
			if err == nil {
				err = fmt.Errorf("must be above 0")
			}
			return out, fmt.Errorf("agents.timeout: %w", err)
		}
		out.Timeout = d
	}
	return out, nil
}
