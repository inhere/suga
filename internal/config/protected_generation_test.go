package axconfig

import (
	"testing"

	"github.com/gookit/goutil/x/assert"
)

// protectedGeneration1 is the protected key table of generation 1, frozen: the
// patterns every snapshot without a "gen" field already covers. It must never
// change. A key that becomes protected later belongs in protectedPatternSince
// with a bumped protectedGeneration instead (suga-3c27).
var protectedGeneration1 = []string{
	"agents.worker", "chat.ask_outside_dirs",
	"hooks.command", "hooks.commands", "hooks.post_tool_use.name", "hooks.post_tool_use.tools",
	"hooks.pre_tool_use.name", "hooks.pre_tool_use.tools", "hooks.stop_args",
	"log.file", "mcp.servers",
	"memory.project.args", "memory.project.backend", "memory.project.command", "memory.project.trusted",
	"memory.taint_on_spill", "memory.taint_tools",
	"memory.user.args", "memory.user.backend", "memory.user.command", "memory.user.trusted",
	"memory.write", "memory.write_tainted",
	"models.decision", "models.judge", "models.judge_thinking",
	"network.proxy.url",
	"providers.<id>.base_url", "providers.<id>.models.<name>.base_url",
	"providers.<id>.models.<name>.thinking", "providers.<id>.models.<name>.type",
	"providers.<id>.thinking", "providers.<id>.type",
	"rules.file",
	"tasks.max_duration", "tasks.max_output_bytes", "tasks.max_running",
	"tools.allow_write", "tools.approval",
	"tools.approval_rules.always_prefix_tokens", "tools.approval_rules.enabled",
	"tools.approval_rules.persist_ask", "tools.approval_rules.project_trust",
	"tools.ask_on_external_origin", "tools.auto_allow", "tools.dependency_roots", "tools.disabled",
	"tools.interpreters", "tools.origin_judge.enabled", "tools.origin_judge.timeout",
	"tools.protect_changed_files", "tools.read_deny", "tools.read_deny_defaults",
	"tools.read_only_allow", "tools.read_roots",
	"tools.session_message.enabled", "tools.session_message.in_gofer_jobs", "tools.session_message.max_hops",
	"tools.shell", "tools.shell_limits.cpu_time", "tools.shell_limits.memory",
	"tools.shell_limits.off", "tools.shell_limits.processes",
	"tools.shell_timeout_max", "tools.skill_roots", "tools.standards_roots", "tools.task_timeout_max",
	"tools.web_fetch.allow_private", "tools.web_fetch.proxy",
	"workspace",
}

// TestProtectedGenerationRegistry fails when a key becomes protected without
// being registered in protectedPatternSince: an unregistered new protected key
// would be reported as changed to every user right after upgrading.
func TestProtectedGenerationRegistry(t *testing.T) {
	gen1 := make(map[string]bool, len(protectedGeneration1))
	for _, p := range protectedGeneration1 {
		gen1[p] = true
	}
	t.Run("every protected pattern is generation 1 or registered", func(t *testing.T) {
		for _, d := range ProtectedConfigKeys() {
			if gen1[d.Pattern] {
				continue
			}
			since, ok := protectedPatternSince[d.Pattern]
			assert.True(t, ok, "protected pattern "+d.Pattern+" is new: register it in protectedPatternSince and bump protectedGeneration")
			assert.True(t, since > 1 && since <= protectedGeneration, "generation of "+d.Pattern+" is out of range")
		}
	})
	t.Run("registered patterns are not generation 1", func(t *testing.T) {
		for p := range protectedPatternSince {
			assert.False(t, gen1[p], p+" is in generation 1 and must not be registered as newer")
		}
	})
}
