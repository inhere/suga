---
name: suga-guide
description: Guide to installing, configuring and using suga — first-time setup (SUGA_HOME, config.yaml, .env secrets, verification, common errors), the full configuration reference, writing or changing suga's four rule files (approval / output / nudge / language, see references/rules.md), provider and model details, common tasks (write permission and approval, memory, MCP, hooks, sub-agents and agent definitions, background tasks, skills), and connecting to gofer. Read it when the user asks how to configure or use suga, wants to change suga's config.yaml or a rule file, or is troubleshooting a startup error.
---

# suga configuration and usage guide

An operating guide for the model: when the user asks how to install suga, how to configure it, how to connect it to gofer, or wants to change suga's `config.yaml` or troubleshoot configuration and startup errors, follow this file.

## Ground rules (read first)

- suga **only reads** `$SUGA_HOME/config.yaml` and `$SUGA_HOME/.env`; `SUGA_HOME` defaults to `~/.suga`. A `config.yaml` / `.env` in the working directory belongs to the user's project and suga never reads it — to change the configuration, edit those two files under `$SUGA_HOME`; do not put a copy in the project directory.
- Secrets live only in `$SUGA_HOME/.env` (or the process environment); the config file references them with `${VAR}`. **Never read a secret value out and paste it into the conversation**: do not `file_read` `.env` and echo its content, and do not ask the user to send you a secret; mention the variable name only. When the user fills in a secret themselves, have them do it in their own terminal (for example `file_write` the variable name plus a placeholder, or tell them to add it with an editor).
- Before changing the configuration, confirm the real situation instead of going by impression: `suga inspect manifest` (the effective model, thinking level, tools, skills, memory backend and why it was chosen, output limits), `suga run --help`, `suga inspect manifest --json`. When writing or changing a rule file, first read `references/rules.md` and compare with the built-in template using `suga inspect rules <kind> --builtin`. The key names and commands in this file match the current code; when still unsure, read `references/config.md`.
- When writing configuration, **add or change only the keys that are needed**; do not rewrite the whole file: the user may have settings and comments this file does not list.
- A wrongly written value makes suga fail at startup (it does not quietly fall back to a default), so let the user see the real error; do not guess a value to get past it.

## First-time setup wizard (do it in order)

### 1. Decide `SUGA_HOME` and initialize

- The default is `~/.suga`. To use another location, first set `SUGA_HOME` in the environment that starts suga; the configuration, session database, memory and released skills all follow it.
- Run `suga init`. It creates, as needed, the home, a commented `config.yaml` and an `.env` that contains only explanatory comments; existing files are never overwritten. `suga init --force` only backs up and replaces the home's `config.yaml`; `.env` is never changed under any circumstances.
- `version`, `--version` and help commands are pure queries and do not create the home or any file. The first run of a command that needs configuration, such as `chat`, `run`, `acp`, `config` or `models`, also goes through the same initialization gate.

### 2. Check the paths and edit the configuration

```bash
suga config path
suga config get model
suga models
```

- Fill in the provider secrets and private addresses yourself in `$SUGA_HOME/.env`; the generated file contains only comments, and suga never writes any value for you. A `${VAR}` in the configuration refers to `.env` or the process environment.
- `language` controls the user-facing interface text; the values are `auto`, `zh`, `en`, default `auto`. Chinese systems default to Chinese and other systems default to English; common aliases are normalized (for example `en_US` → `en`, `中文` → `zh`). `SUGA_LANGUAGE` takes precedence over the configuration, and a change takes effect after a restart; use `suga inspect manifest` to see the actual language and its source. The interface text currently supports Chinese and English; some prompts meant for the model are still in Chinese and will be handled in a later phase.
- `suga config set <key> <value>` and `unset <key>` change the supported non-secret keys; `get`/`list` show the effective value and its source and mask sensitive values, and `path` shows the home, the configuration, `.env` and the current source.
- When `SUGA_CONFIG` points at an external configuration, the `config` commands write that file and `init --force` refuses to overwrite it; a missing explicit file is not replaced by a newly created home configuration. Windows paths are shown with the native separator of the current shell.
- When you need to configure by hand, refer to the repository's [minimal onboarding template](../../config/onboarding.yaml) and [full field sample](../../config/config.yaml), and do not commit secrets to version control.

### 3. Write `$SUGA_HOME/config.yaml` (manual fallback when there is no binary)

If `suga init` cannot be run, create a minimal configuration by hand:

```yaml
model: deepseek/deepseek-chat
```

For the full fields and provider options see `references/config.md` and `references/providers.md`; normally prefer having `suga init` generate the template, to avoid copying an outdated full sample.

### 4. Put secrets in `$SUGA_HOME/.env`

```dotenv
BAILIAN_API_KEY=<secret>
BAILIAN_BASE_URL=https://dashscope.aliyuncs.com/compatible-mode/v1
```

- A `${VAR}` in `config.yaml` is expanded from the process environment or `$SUGA_HOME/.env` (only these two places are read).
- See the "Ground rules": do not echo secret values in the conversation; the user can paste them into the file themselves.
- You can also skip `.env` and set these variables in the environment of the process that starts suga (common in the Gofer server scenario).

### 5. Verify

```bash
suga run --prompt "Answer with just the two letters ok"   # single turn, read-only
suga inspect manifest                            # effective model, tools, skills, memory backend
```

If the first command replies normally, the configuration is done. To confirm the model id and thinking level that are sent out, use `suga inspect manifest` (the main model line shows the id actually sent).

To reuse the same session for repeated short conversations in a script, add `--session-id <id> --clear-ctx`: this turn opens a new empty segment on that session (no history and no handoff package; the plan and the loaded deferred tools are cleared; rules, append prompt and model are unchanged; old messages remain searchable). The `turn_end`/`result` events of stream-json carry `context.est_tokens`/`window`/`ratio`, from which you can tell how full the context is.

### 6. How to handle common errors

| Error / symptom | Cause and fix |
|---|---|
| `model is not configured; set \`model: <provider>/<model>\`` | `model` is missing, empty, or overridden by an empty `SUGA_MODEL`. Add `model: <provider>/<model>`. |
| `SUGA_PROVIDER is no longer supported` | Leftover from an old configuration: delete `SUGA_PROVIDER` and use `SUGA_MODEL=<provider>/<model>` or `model:` instead. |
| Startup reports an `llm`-related error | The old `llm:` section has been removed and its presence makes startup fail; change it to `model:` + `providers:` (compare "Migrating from the old configuration" in `references/providers.md`). |
| Provider not defined / the model reports unknown provider | The prefix of `model` is wrong, or there is no such id under `providers:` (mind indentation and case). |
| 401 / 403 / `invalid api key` | The variable is not in `.env`, the variable name does not match the `${VAR}`, or the secret really is invalid. Check the spelling of the variable name, then check whether the kind of secret matches that provider. |
| 404 / `model not found` | `base_url` has an extra or missing version segment (`/v1`, `/chat/completions`); when the model id differs from the upstream, use `providers.<id>.models.<model>.model_id` to specify the id sent in the request. |
| Connection timeout / cannot connect | `base_url` is unreachable or needs a proxy. Note that `tools.web_fetch.proxy` only governs `web_fetch` and does not affect model requests. |
| The context is segmented too early, or the model reports a token overrun | The context window is misjudged: write `providers.<id>.models.<model>.context_window` (or `providers.<id>.context_window`). |
| `tools.allow_write must be a boolean` / `tools.approval must be "ask" or "auto"` / `context.fold_keep must be ...` | The value type is wrong; suga chooses to fail at startup rather than guess. Fix the key named in the error. |
| Writing a file / running a command in chat is refused | chat needs `tools.allow_write: true`; `run` needs `--allow-write`; ACP needs the session mode to be `default`; `--read-only` always takes precedence. |

## How to do common tasks

### Switch the model and thinking level

- Temporarily: `suga run --model <provider>/<model> --prompt ...`; a default that bypasses the configuration file: `SUGA_MODEL=<provider>/<model>`.
- Permanently: change `model:`. A cheap model to generate summaries: `compact_model:`; models tried in order when the main model fails: `fallback_models:`.
- Thinking level `off|minimal|low|medium|high|xhigh|max|auto`: command-line `--thinking` (applies only to the main model) > `providers.<id>.models.<model>.thinking` > `providers.<id>.thinking`; when none is set or the value is `auto`, no parameter is sent and the provider default is used. The `openai` type sends `reasoning_effort`, and the `anthropic` type uses extended thinking. See `references/providers.md` for details.
- In interactive `suga chat`, type `/model` to see the current provider/model, thinking, context window, `max_output_tokens` and all configured models; type `/model <provider>/<model>` to switch the main model from the next turn, and model keys support Tab completion. The switch keeps `fallback_models`, is written to the session metadata and recorded as a `model_switch` trace; `--resume` keeps that model unless `--model` is passed explicitly on the command line. Only local keyboard input is accepted.

### Enable write permission and approval

- **chat**: `tools.allow_write: true` enables the file-write and command tools (default false). The default `tools.approval: ask` shows the full command/path in the terminal and asks before every write/shell call (`y` allows once, `a` stops asking for this process, anything else denies); `auto` does not ask.
- **run**: `--allow-write` must be given explicitly (it does not read `tools.allow_write`, which suits task-style jobs); there is no per-call confirmation.
- **ACP**: decided by the session mode (`read_only` / `default`); confirmation goes through the client's `session/request_permission` (on the gofer side it is `permission_policy`).
- `--read-only` always takes precedence. To tighten things: suggest the read-only mode to the user rather than turning approval off.
- Dangerous recursive deletes (`rm -r`, `Remove-Item -Recurse` and the like pointing at `/`, `~`, a drive root, or the workspace and its parent directories) are blocked in every mode, and chat runs one only if you type `yes` by hand.

### Checkpoints and rollback

- By default, `file_write`, `file_edit` and `file_remove` save the original content to `$SUGA_HOME/sessions/<session-id>/snapshots/` before writing. Snapshots do not enter the model context, the transcript or the export; changes made by `shell_exec` are outside the rollback scope, and the semantics of the 7-day recycle area of `file_remove` are unchanged.
- At the chat prompt, use `/checkpoints` to see the list and `/undo` or `/undo N` to roll back the latest file changes; `force` overrides only content conflicts. It asks for confirmation by default, which `chat.undo_confirm: false` turns off. Only local keyboard input is accepted; a delivered message does not trigger these commands.
- From the CLI, use `suga session undo <session> --list [--json]`, or `suga session undo <session> [--turn <id>|-n <count>] [--force] [--yes] [--json]`. The session accepts a unique prefix; a destructive call without a terminal must pass `--yes`. The command does not need a provider, so it can list or roll back even when no model is configured.
- The default limits are 16 MiB per snapshot, 256 MiB per session and 1 GiB globally, keeping 20 completed turns or 7 days. `on_error: deny` refuses file I/O when snapshots are unreliable; `continue` proceeds but marks the change as unrecoverable. The safety boundaries for `shell_exec`, cwd / writable additional-directory changes, conflicts and `--force` are in the rollback chapter of the README.
- After a rollback, the next explicit turn receives a `suga.undo` fact notice; use `suga inspect trace <session> --json` to check the undo events and `attrs.snapshot` on the write-tool events. There is no redo and no built-in ACP undo command, but file writes in ACP/run are still snapshotted as usual.

### chat input history and shortcuts

- By default chat writes local input (including `!` commands) to `$SUGA_HOME/history.jsonl`, each line holding the time, the workspace and the redacted text; `chat.history: false` turns it off, and `chat.history_size` defaults to 1000. Delivered messages are not written.
- `Up`/`Down` browse the history, by default only the entries of the current project (`chat.history_scope`, `project|all`, default `project`; the project is the git repository root it is in; with `all` the current project comes first and the other projects follow once it is exhausted); `Ctrl+R` reverse search works over the same history scope as the browsing, Enter accepts and Ctrl+G/Esc cancels. Tab completion works for a `:` command at the start of the line and for the directory after `/add-dir` / `/rm-dir`.

### Run a local command directly in chat (`!` / `!!`)

- Type `!<command>` at the prompt: chat runs it directly in the local shell (the same shell, working directory and environment as the model's `shell_exec`), the output is printed live in the terminal, the model is not called, no turn starts, and nothing enters the session context; a non-zero exit code, a timeout (`tools.shell_timeout_max`) or you terminating it each gets one notice line.
- `!!<command>`: runs the same way, and attaches "command + exit code + output (condensed and truncated by the tool-output rules)" before the next message sent to the model; several `!!` accumulate in order, and any not yet sent are discarded when chat exits.
- While it runs, `Ctrl-C` / `Esc` terminates only that command (with its process tree) and chat stays at the prompt; a `!…` typed on the `↳ ` input line during a turn is not run, and that line goes back to the input line.
- Only local keyboard input counts: text starting with `!` in `suga send`/gofer deliveries, `--steer` and Stop hook replies is always treated as an ordinary message. Because it is typed by the user, it bypasses approval and the dangerous-command block, and it also works in a `--read-only` session (that mode restricts only the model's tools). Each run is recorded as a `local_command` in the trace.

### Long-term memory (memory)

- Scopes and backends: `memory.user.backend` (`files` / `exec`), `memory.project.backend` (`files` / `gofer` / `exec`). `exec` must be configured together with `memory.<scope>.command` (optionally `.args`, `.timeout_sec`).
- The automatic selection order when `memory.project.backend` is not set: a `MEMORY.md` at the repository root → `files` (repository mode, entries in `.suga/memory/`); otherwise a `.gofer/tracker` at the repository root → `gofer`; otherwise `files` under `$SUGA_HOME/projects/<key>/memory`. `suga inspect manifest` shows which was chosen and why.
- Write switches: `memory.write: off` makes the memory tool read-only; `memory.write_tainted: ask|judge|deny|allow` decides how a session that has read external content (web pages, MCP, session search and so on) is handled when it writes memory: `judge` applies only in chat (not at the `trust` level) and first has the judge model assess the new memory, writing it directly when it is confident and asking otherwise; rewriting, deleting, copying external content verbatim, and ACP / `run` are the same as `ask`, and `models.decision` must be configured first. Explain the impact to the user before relaxing it.

### MCP servers

```yaml
mcp:
  servers:
    - id: filesystem
      command: npx
      args: [-y, "@modelcontextprotocol/server-filesystem", ./workspace]
      env:
        NODE_ENV: development
  # call_timeout_sec: 120
```

- One-off Claude-style configuration: `suga run --mcp-config <file.json>`; stdio servers look like `{"mcpServers":{"gofer":{"command":"gofer","args":["mcp"]}}}` and Streamable HTTP ones like `{"mcpServers":{"remote":{"type":"http","url":"https://example.test/mcp","headers":{"Authorization":"Bearer ${TOKEN}"}}}}` (`type` may be `http` or `streamable_http`, or be omitted when `url` is given; `${VAR}` in headers expands from the environment or `$SUGA_HOME/.env`, and header values are never logged).
- Allow lists: `tools.auto_allow` (normal runs) and `tools.read_only_allow` (the only one honored with `--read-only`; entries must be written as `server/toolglob`). **When both are empty, every MCP call is refused**, which is the most common reason for "the MCP tool has no effect".
- MCP child processes inherit the startup environment, but `*_API_KEY` / `*_AUTH_TOKEN` and the LLM secret variables suga itself reads are stripped; give them explicitly in each server's `env` when needed.
- With many tools, `tools.deferred` (default `auto`) defers loading the schemas, and the model fetches them back with `tool_search`.

### hooks (chat only)

- Without `hooks.command`, hooks are not enabled; `SUGA_HOOKS=off` turns them all off (this is how the Gofer job environment sets it).

```yaml
hooks:
  command: [gofer, hook, generic, --agent, suga]
  timeout_ms: 3000
  # stop_args: [--wait, "7140"]     # appended to Stop only; must be configured together with stop_wait_sec
  # stop_wait_sec: 7140
  # stop_background: true           # Stop runs as a background task and is not interrupted by typing
  # post_tool_use: {tools: ["*shell*", "*exec*"], name: shell}
  # pre_tool_use: {tools: [shell_exec, file_edit]}   # send PreToolUse before execution; it may deny or rewrite the arguments
```

- Events are one JSON per line on stdin; PostToolUse is not sent unless `hooks.post_tool_use.tools` is configured, and PreToolUse is not sent unless `hooks.pre_tool_use.tools` is configured.
- Three hard rules for PreToolUse: after a hook rewrites the arguments, approval runs again (approval sees the new arguments); a hook timeout, failure, unparsable answer or host hook panic is always executed as a denial (fail closed, the reason goes into the trace); a hook's allow does not bypass the approval mode (read_only, rule deny and protected paths apply as before). See `references/tools.md` for details.

### Sub-agents and background tasks

- Sub-agents (the `agent` tool): `agents.enabled: false` does not register it; `agents.model` lets sub-agents run a cheaper model (written like `model`; a bare id uses the main model's provider); limits `agents.max_steps`(30), `agents.max_tokens`(400000), `agents.timeout`(10m). `explore`, `research` and `fork` are read-only; in write mode there is also `type: worker` (a writable sub-agent: it can write files and run commands, is controlled by the protected `agents.worker` (default true), and exists only in chat / ACP `default` / SDK `AllowWrite`, not in `run`). Every sub-agent type accepts `cwd` to narrow its workspace root. No sub-agent can dispatch another sub-agent.
- Background tasks: pass `background: true` to `shell_exec` (write mode) or to `agent` (any mode); `tasks.max_running`(4), `tasks.max_duration`(2h), `tasks.max_output_bytes`(64MiB), `tasks.wake_on_exit`(true; in chat a task finishing wakes an idle prompt).
- A foreground `shell_exec` that runs longer than `tools.shell_background_after` (default `120s`) is by default turned into a background task; the output produced so far is returned with the tool result, with the task id stated explicitly; when the task completes, the model is woken through the existing notification mechanism. Set `0` to turn it off; `tools.shell_timeout_max` still terminates a task that exceeds the hard limit.
- Resource limits (`tools.shell_limits`): each `shell_exec` and its whole process tree is by default limited by `memory` (`6GiB`) and `processes` (`256`), optionally `cpu_time`; `0` turns off a single item and `off: true` turns them all off. When a limit is exceeded the result states 「超出 suga 的资源限制」 (the program's Chinese text, "exceeded suga's resource limit") explicitly; this is not a sandbox (see `references/tools.md`).

### Agent definitions (`--agent`)

- `suga chat|run --agent <name>` narrows a session with a definition (only removes tools, adds read-only, changes the model, appends a prompt); it may also be the path of a `.md` file; `suga agent ls` lists the available definitions.
- Built-in `architect`, `coder`, `reviewer` (read-only) and `supervisor` (research, plan, dispatch workers, check the change list) are released to `$SUGA_HOME/agents/` at startup; edit the files there, or put a definition of the same name in `<workspace>/.suga/agents/`, to override them.
- The definition format, lookup order, and the continuation and dispatch rules are in the "Agent definitions" section of `references/tools.md`.

### Change suga's rule files (approval / output / nudge / language)

- The full field tables, the three-layer order and replacement semantics, complete examples and verification commands for the four rule files (`approval-rules.yaml`, `output-rules.yaml`, `nudge-rules.yaml`, `lang-rules.yaml`) are in `references/rules.md`; when asked to add or change a rule, read it first and do not write fields from impression.
- Template: `suga inspect rules <kind> --builtin` prints the built-in rules verbatim (edit the closest built-in entry); after changing, verify the effect and the source layer with `suga inspect rules <kind>` (a broken file appears under skipped; make sure that is empty).
- Protected paths: writes to `$SUGA_HOME` and `<workspace>/.suga/` are asked about first in chat/ACP and refused in run / sub-agents (intentional) — show the rule content to the user first and write only after the user agrees.

### Skills and rule files

- Load order: `<workspace>/.agents/skills`, `<workspace>/skills` > `$SUGA_HOME/skills` > `~/.agents/skills`; for the same name the first one wins.
- `$SUGA_HOME/skills/suga-guide` is this skill: suga releases it on first run. The `.suga-builtin.json` in the directory records which files suga wrote and their hashes — once the user has changed any of those files, an upgrade no longer overwrites the directory; a directory of the same name without this marker (the user's own skill) is never touched.
- To write a skill yourself: a directory + `SKILL.md`, with frontmatter of at least `name` and `description` (the description is truncated to 160 bytes and listed in the prompt, so state clearly "when to use it"), and a body that is steps written for the model.
- `skills.list_max`(15) is the upper limit on how many are listed with descriptions; beyond it only the workspace skills are listed (with descriptions) and the rest by name only; `skills.always_load: [name]` or frontmatter `metadata: {always_load: true}` puts the body into the prompt every time (each up to 8000 bytes).
- Project rule files: `rules.file` (default `AGENTS.md`, may be changed to `CLAUDE.md`), one per directory level, read from the Git root down to the cwd, plus `$SUGA_HOME/AGENTS.md`; `--no-project-rules` skips them (for debugging).

### Connect to gofer

- Under Gofer's `agents`, add `suga` (cli-agent, runs one-off jobs) and `suga-acp` (acp-agent, resident session + per-call approval); both kinds of agent use the `$SUGA_HOME` configuration and secrets of the user who starts them.
- A read-only job needs `tools.read_only_allow` added to the suga configuration, otherwise all MCP tools are refused; set `SUGA_HOOKS=off` in the job environment.
- A worker (writable sub-agent) appears only in ACP `default` mode: the title of the permission request is still the tool name, and the source is in `_meta.suga.worker`; a background worker's request must be forwarded by the main agent with `task approve`, and with `permission_policy: off` nobody approves (same as the main agent).
- A full `agents.yaml` example, message delivery, observation and upgrade migration are in `references/gofer.md`.

## Reference documents (read one as needed)

Use the skill tool to read a file in this skill's directory: `skill(name="suga-guide", file="references/config.md")`.

- `references/config.md`: the full configuration reference (all keys, defaults, values, scope), environment variables, directory layout, commands and common flags.
- `references/providers.md`: provider and model details: types, compatibility adapters, address joining, `model_id`, context window, price, thinking levels, `prompt_cache`, model reference resolution, gateway examples, migrating from the old configuration.
- `references/gofer.md`: connecting to gofer: `agents.yaml` configuration, read-only / writable, approval and denial semantics (including the worker's `task approve` and `_meta.suga.worker`), chat message delivery, observation commands, upgrade migration points.
- `references/chat.md`: chat interaction: `:` local commands (`/diff`, `/model`, `/add-dir`/`/dirs`, `/help`/`/usage`/`/tasks`), input history and multi-line input, steering and Esc/Ctrl-C semantics, `!`/`!!` local commands, resume preview and crash recovery, `suga send` delivery. Read it when the user asks how a key or command in chat works.
- `references/tools.md`: tools and permissions: the tool list, write permission and approval, `--add-dir` and out-of-bounds authorization, read-only roots (dependencies / idev-std), dangerous-delete blocking, large-output spilling and output rules, background / watch tasks, the background Stop hook, MCP, sub-agents, agent definitions (`--agent`). Read it when the user asks what a tool can do, why something was refused, or how to allow it.
- `references/rules.md`: the complete reference for suga's four rule files (approval, output, nudge, language): file locations and layering, replacement semantics, per-field tables, one complete example of each, verification commands and protected paths (show the user first, then write). Read it when you or the user need to add or change a rule file.
- `references/sessions.md`: sessions, memory and skills: resume and handoff, resuming from another directory, segment compaction, interrupted turns, history folding, idle housekeeping, prompt structure, memory backends and taint confirmation, skill scanning and loading. Read it when the user asks about session / memory / skill behavior.
- `references/observability.md`: observability: `suga inspect trace` (the kinds of lines, the `--analyze` fields, the plain-text trace and truncation rules of `--transcript`), `suga session list`/`stats`/`export`/`gc`, stream-json `usage`/`retry`/`wrap_up`, process logs and `SUGA_DEBUG`. Read it when investigating a run or looking at usage and cost.

Read `references/config.md` only when you need the default or value range of a specific key, or to answer "can X be configured"; for "how to install, how to change, what to do about an error", the wizard above is usually enough.
