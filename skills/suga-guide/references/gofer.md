# Connecting to gofer

suga provides two Gofer agents: `suga` (a one-shot CLI job) and `suga-acp` (a resident ACP session that supports per-call approval). Both share the same personal session database (`$SUGA_HOME/db/sessions.db`, the `SUGA_HOME` of the user who starts Suga). A Gofer job ID is an execution record, and a suga session ID is a conversation record.

## Prepare the binary

1. In the suga repository run `make install` (it installs to `$(go env GOPATH)/bin`; on Windows, if chat is running that binary, it is renamed out of the way first).
2. Make sure that directory is in the PATH of both the **terminal** and the **Gofer server process**.
3. In a new terminal run `suga version`; the output looks like `suga 0.18.0 (abc1234)`. Gofer's `detect` uses it to probe the version.

## Gofer-side agent configuration (`agents.yaml`)

```yaml
agents:
  suga:
    type: cli-agent
    command: suga
    args: [run, --output-format, stream-json, --append-system-prompt, "{{system_prompt}}", --prompt, "{{prompt}}"]
    interactive_args: [chat]
    session_inject: [--session-id, "{{session_id}}"]
    session_resume: [run, --output-format, stream-json, --resume, "{{session_id}}", --prompt, "{{prompt}}"]
    session_resume_interactive: [chat, --resume, "{{session_id}}"]
    read_only_args: [--read-only]
    output_format: ndjson
    ndjson_keep: [session, turn_start, turn_end, result, error, input_required]
    ndjson_stdout: final_text
    ndjson_stdout_path: result
    transcript_dialect: generic
    inject_process: [suga]
    session_family: suga
    deliver_command: [send, --session, "{{session_id}}"]
    deliver_stdin: true
    detect:
      command: suga
      args: [version]
  suga-acp:
    type: acp-agent
    command: suga
    args: [acp]
    session_family: suga
    acp:
      modes: {read_only: read_only}
      permission_policy: ask
      load_session: true
    detect:
      command: suga
      args: [version]
```

- Check the file with `gofer config validate server`, reload it through the config management flow of the current Gofer service, then confirm both entries are available with `gofer agent list --runner server`.
- To see tool calls/plans in Gofer: add `tool_call`, `tool_result` and `plan` to `ndjson_keep`.
- Adding `--allow-write` to `args` / `session_resume` gives a writable CLI job (run has no per-call confirmation, so it is only suitable for trusted local tasks); use `suga-acp` when you need per-call approval.

## Model and keys

- The model address and authentication are decided by `$SUGA_HOME/config.yaml` / `.env` of **the user who starts suga** (for an array example see `config/config.yaml`; for the meaning of the fields see `references/config.md` and `references/providers.md`).
- Main model precedence `--model` > `SUGA_MODEL` > config `model`; these options **do not accept keys**.
- Do not put keys in the agent argv, the job `--env` or the task text: Gofer persists the job request. Put keys in `$SUGA_HOME/.env` or in stable environment variables available to the Gofer server process.
- `SUGA_HOME` replaces `~/.suga` as the root of config and data; the session database location is decided only by it.

## Read-only and allow

- `--read-only` maps to the ACP `read_only` mode / a read-only run of the CLI: file-writing, command and MCP tools are not added to the executable set.
- The MCP tools a read-only job needs must be listed in `tools.read_only_allow` in the suga config (entries must be written as `server/toolglob`); `tools.auto_allow` does not widen it. **If it is not configured, all MCP calls are rejected**, which is the common reason MCP has no effect in a read-only job.

```yaml
tools:
  auto_allow: ["gofer/gofer_*_list", "gofer/gofer_*_get", "gofer/gofer_work_report"]
  read_only_allow:
    - gofer/gofer_*_list
    - gofer/gofer_*_get
    - gofer/gofer_work_report
    - gofer/gofer_session_list
```

- In the job environment generally set `SUGA_HOOKS=off` (chat hooks are no longer enabled inside the job), and use `SUGA_APPEND_SYSTEM_PROMPT` or `--append-system-prompt` to provide the reporting hint the job needs (such as "you can report with `gofer work report` / `gofer issue`"). Command-line arguments take precedence; not passing it or passing an empty string both keep the append prompt already saved in the session, and `--clear-append-system-prompt` clears it.

## Common commands

```powershell
# One-shot read-only job
gofer job run --runner server --project <project> --cwd <relative-path> --agent suga --read-only --prompt "check the current project"
gofer job show <job-id>                 # read session_id
gofer job logs <job-id> --stream stdout --tail -n 20
gofer job resume <job-id> --prompt "continue the previous question"

# Resident ACP session (per-call approval)
gofer job run --runner server --project <project> --agent suga-acp --session --read-only --prompt "check the current project"
gofer job say <job-id> "continue the analysis"
gofer job end <job-id>
gofer job resume <job-id> --prompt "continue from the last session"

# Approval
gofer job interactions <job-id>
gofer job answer <job-id> <interaction-id> reject|allow
```

- The `stdout` of a CLI job is the final answer extracted by Gofer; `stderr` keeps the raw NDJSON for troubleshooting.
- `suga send` (`deliver_command` + `deliver_stdin: true` in the agent config) delivers text into a running chat: when busy at most 8 are queued, when idle it enters the next turn; when chat exits the terminal prompts how many were discarded. With `--steer` it is inserted into the turn in progress (with `chat.steering` on by default the model sees it before the next request; when idle, at turn wrap-up, or with the switch off it is still queued, and a full inbox (8 entries) returns `queue_full`); adding `--wait` then waits until the interjection is delivered or begins as a turn of its own (0), and when it is returned (the turn is cancelled/failed, or chat exits first) the exit code is 3.

## Approval and rejection semantics

- Approval is done in the wrapper layer of the tool registry (outer to inner: observe → visibility → approval → tool), shared by CLI and ACP.
- In ACP default mode, write/execute tools and all MCP tools call `session/request_permission` before execution; on rejection the tool does not run, the rejection message is given to the model as a tool error, and the turn continues; each rejection records a denial event, and after 3 cumulative rejections in the same turn the turn ends.
- In the CLI, unauthorized MCP tools and write tools called in read-only mode are all treated as rejected, with a hint on how to enable them (run: `--allow-write`; chat: `tools.allow_write: true`; ACP: change the session mode to `default`).
- stream-json: when a rejection happened in this turn, a line `input_required` with `denied_tools` (de-duplicated tool names) comes before `result`; the `status` of `result` is still `COMPLETED`.
- ACP: when the model completes normally after a rejection `stopReason` is `end_turn`, `refusal` is returned only after 3 cumulative rejections, and a cancelled approval returns `cancelled`; the `tool_call` status of a rejected tool is `failed`.

## worker (writable sub-agent) in gofer

In the ACP `default` mode, suga can offer `type: worker` of `agent` (a writable sub-agent, see "worker" in `references/tools.md`); it is not available in `read_only` mode or with `agents.worker: false`. What is visible on the Gofer side is ordinary tools and permission requests:

- **The title of the approval request stays the tool name** (`file_write`, `shell_exec`...), with no worker prefix, so rules written by Gofer by tool name, such as `ask_tools`, keep working; the origin goes in `_meta.suga.worker` of `session/request_permission`: `task_id`, `request_id`, `description`, `child_session`, `parent_session` (only the fields this question has), and `Locations`/`Content` are computed from the worker's `cwd`.
- **Asking layer by layer**: ACP only receives the `policy` layer (the policy question after a rule `deny`), and the current mode and rules are judged once before and once after asking: if the mode is switched to `read_only` or a `deny` rule is added during the wait, the result is a rejection; the prompt also carries a line saying which worker it comes from.
- **Two kinds not asked here**: a non-hard dangerous delete and an external-source hit are rejected directly under ACP, the same as for the main agent (only chat asks); an ACP background worker has no judging model of its own (the runtime of the prompt that dispatched it is already closed), and an external-source hit is likewise rejected directly.
- **A background worker asks through `task approve`**: the request of a background worker first goes to the main agent, the main agent forwards it with `task approve`, and only then does the client receive a permission request; `task deny` rejects directly. `task approve` also asks a person at the `auto` approval level; the main agent cannot allow it by itself.
- **`permission_policy: off`**: Gofer does not take permission requests, so the worker's writes and `shell_exec` have nobody to approve them either, exactly the same as the main agent's behavior in this mode; entry points other than chat never had "ask a person on the spot".
- **`task send`**: sends a message to a background sub-agent of this session (a worker or a read-only sub-agent), delivered with the sub-agent's next request; usable in both `run` and ACP, but `run` has no worker.

## Usage and observation

- stream-json outputs a `usage` line after each model call (cumulative values of this run: `input_tokens` (excluding cache), `output_tokens`, `cache_read_tokens`, `cache_write_tokens`, `total_tokens`, `cost_usd`, `tool_calls`); `turn_end` and `result` carry a `usage` of the same name, and `result` is the final value.
- The `result` line carries `wrap_up` when it ends because of a limit (`"max_steps"` for the step limit), and a normal answer does not carry the field; with `--output-format text` the reason is printed to stderr and stdout still holds only the answer text. The per-turn step limit can be overridden with `run --max-steps N` (N at least 1, you must add it to the agent args yourself) or the environment variable `SUGA_MAX_STEPS` over the config `max_steps` (default 240); sub-agents use `agents.max_steps`.
- ACP sends `usage_update` after each model call and at the end of each turn: the flat top-level keys of `_meta` are the cumulative values of **this run** (Gofer's budget counts by these), with `_meta.run` and `_meta.session` (the session cumulative) attached; the top-level `cost.amount` is the session cumulative; `used`/`size` are the context and window of the latest request.
- Observation commands run on **the host that runs suga** (the `SUGA_HOME` of the Gofer worker user):

```text
suga inspect trace <session> [--turn <id>] [--json] [--analyze]    # timeline, loop analysis
suga inspect trace <session> --web [--addr 127.0.0.1:0]            # local web timeline
suga inspect stats [--session <id>] [--since 7d] [--json]          # usage and cost
suga session list [keyword] [--agents] [--json]                    # session list
suga inspect export <session> [--redact] [-o <file>]               # jsonl export
suga inspect manifest --json                                       # capability manifest
```

## Session handoff and compatibility

- `suga run --from <old-session> --prompt ...`: creates a new session and inherits the source's summary, plan and loaded tools (the source is read-only). The Gofer side currently has no corresponding template variable, so write `--from <session-id>` by hand in the job's agent args.
- A session that does not exist (the `--resume` target or the `--from` source): exit code 4, stderr `session not found: <id>`; interrupted by Ctrl-C/SIGTERM: exit code 130.
- Resuming from another directory: when the session's original directory differs from the current working directory, `run --resume` (including `session_resume` of a Gofer job) exits with code 1 and stderr gives the two directories and two ways to proceed: first `cd <the session's original directory>`, or add `--allow-cwd-change` to args to continue in the current directory (this also changes the session's `sessions.cwd` to the current directory and writes a `session_cwd_changed` to the trace); `chat --resume` (`session_resume_interactive`) asks a three-way choice instead when there is a terminal, and an automated flow should use `--allow-cwd-change`. An old session with no recorded directory is not blocked.
- Databases of old versions (`suag.db`, the `agentcore/` directory) are not read, migrated or deleted: old session IDs cannot be `--resume`d, and old `session_family: suag` sessions registered in Gofer can no longer be woken up either, so a new session must be created.
- If a historical job uses the removed `suag-cli` agent key, it cannot be resumed directly with the current `suga` key.

The repository's `docs/usage/gofer-personal-agent.md` is the complete document on the same topic (including the event line format, internal details and the migration list); this page takes only the parts needed for connecting and using.
