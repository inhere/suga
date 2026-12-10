# Observability reference: trace, stats, stream-json and logs

The session timeline, loop analysis, usage and cost statistics, the usage events of `run --output-format stream-json`, and the process log. For usage reporting aimed at Gofer see also `references/gofer.md`.

## Commands

```text
suga inspect trace <session> [--turn <id>] [--json]                                          # timeline: model calls, tools, denials, plan
suga session list [keyword] [-n 10] [--since 7d] [--until 2026-10-01] [--all/--cwd .] [--agents] [--origin <name>] [--json]  # session list, newest first; by default only the chat sessions of the current directory (an old session with no origin record counts as chat), --origin all lists every origin (run/acp/agent/sdk and so on), --origin <name> lists just one; with --agents and no --origin, sub-agent sessions (origin agent) are also listed
suga inspect trace <session> --analyze [--json]                                              # loop analysis: steps, parallel calls, repeated reads, repeated commands, tests after the first pass, sub-agents
suga inspect trace <session> --transcript [--turn <id>] [--no-reasoning] [--max-observation <bytes>] [-o <file>]  # plain-text trace for models/people (see below)
suga inspect trace <session> --web [--addr 127.0.0.1:0]                                      # local web page: timeline (background-task bars, task-notification marks, sub-agent rows and their child-session trace commands), details, context composition, analysis, local environment (Ctrl-C to end)
suga inspect stats [--session <id>] [--since 7d] [--json] # call counts, time, tokens, cache hits
suga inspect export <session> [--redact] [-o <file>]      # export session content and events as jsonl
suga data gc --older-than 30d [--apply]                   # list (default) or delete sessions inactive for a long time
suga data gc --retention [--apply]                        # apply the retention period by origin (chat 180 days / run+ACP+SDK 30 days, report-only by default); a host that keeps SDK sessions long-term should use Engine.Pin
suga data gc [--trash [--older-than 7d]] [--apply]        # recycle area (file_remove): by default lists/cleans expired entries (run alone it does not touch sessions), --trash cleans all, --older-than cleans only those older than that duration; without --apply it only previews
suga data usage [--json] [--top N]                        # read-only: database file / free pages / WAL, the byte composition of entries and events, the full-text index, session directories, the recycle area (entry count, total, expired amount, the largest 3; --json has a trash object)
suga ps                                                   # running chat processes (with short names)
suga inspect manifest [--json] [--model <p/m>]            # model, tools, MCP, skills, memory backend, output limits
```

- `trace --web` opens the session database read-only: it creates no files and runs no migration, and reports an error directly when the database does not exist or is not initialized; the "auto refresh" switch on the page is off by default, and once on it pulls only the new steps (every 5 seconds while a turn is in progress, and it checks for a new turn every 15 seconds when idle).

## The kinds of lines in the `suga inspect trace` timeline

- **Tool lines**: the exit code (shell), the number of bytes that entered the context, the spill mark and a redacted summary of the arguments; for edits the added/removed line counts (`+added/-removed`); when a person was asked, `approval=user(wait=3.2s)` is shown.
- **`agent` lines** (sub-agent calls): the session it ran, its type, step count (together with the sub-agent's own tool-call count), tokens and cost, and the stop reason, such as `sub=<session> type=explore steps=12 calls=5 in=85k(cache 60k) out=3k cost=$0.0123 stop=final`. The task line of a background sub-agent shows `agent steps=N calls=M`.
- **Model lines**: how many tool calls this reply issued (`calls=N`), `truncated` when cut by the output limit, `retries=N(reason, waited Xs)` when the request was retried, the cached input tokens (`cached=N`), and, when the request did not continue the previous one, the reason and the amount of earlier content resent (`prefix=fold(rebuilt=12k)`; the reasons are fold, segment, system, tools, rewrite).
- **`task` lines** (a background task ended): the kind of task; a watch carries `runs=N changes=M` or the latest status, a Stop hook shows its summary, and an agent task shows the number of steps the sub-agent ran.
- **`context` lines** (one per turn): what the first request of that turn consisted of (system prompt, tools with their count and MCP share, environment, rules, memory index, skills, deferred tools, handoff summary, history, hook injection, the character count of this turn's input) together with the estimated tokens and the window.
- **`hook` lines** (each hook run): the event, the duration, whether it blocked, and the injected context.
- **Turn lines**: the input length and whether it was injected rather than typed by a person.
- **`turn_context` lines** (per turn): the model, the mode, the tool-set hash, the rules and memory-index hashes, and whether it is tainted.
- **Segment lines**: `segment=#N reason=... tokens=before->after`.
- **`schedule` events**: chat idle housekeeping: fired, done, cancelled, skipped.
- **`session recovered` lines**: a session left in `running` by a dead process was recovered to `open` by this run (`turn=` is the id of the turn that had not ended, now recorded as `cancelled`); `chat --resume` and `run --resume` need this to be able to start a new turn.
- **`local_command` lines**: a `!`/`!!` command run at the prompt, outside a turn (`exit=`, the output `bytes=`, `model=next-message` when the result goes to the model with the next message, `cancelled`/`timeout` when it was terminated), with the command itself in square brackets at the end of the line.
- Others: `model_switch` (`:model` switch), `fold` (the fold point moved forward), `session_cwd_changed` (resumed from another directory), `danger=…` (the reason a dangerous delete was blocked).

## `suga inspect trace --analyze`

Derived from the same set of events:

- Steps and parallel steps, the count of each tool and its failures.
- Files read multiple times and the number of read-backs after a write, the number of edits per file, and identical commands run repeatedly.
- The number of test runs and how many ran again after the first pass (output that reported failures does not count as a pass, regardless of exit code).
- Model calls per phase (exploration before the first write, from the first write to the first test pass, after the pass).
- Edit steps and how many of them changed only one place; the number of shell runs with exit code 0 but stderr output.
- Uncached input split by source: content added since the last request, earlier content resent after the prefix broke (by reason), and the part where the prefix could have hit but the provider did not hit (estimated by request size).
- The counts of spills / folds / compactions / model retries, and the slowest few model calls.
- The sub-agent overhead of this session (call count, steps, tool-call count, tokens, cost and time): `agent_calls`, `agent_steps`, `agent_tool_calls`, `agent_input_tokens`, `agent_cache_read_tokens`, `agent_output_tokens`, `agent_cost_usd`, `agent_ms`; `agent_stops` records the distribution of stop reasons.
- When there are background tasks it also adds: the time the loop spent on model and tool calls while tasks were running (`background_overlap_ms`, i.e. the waiting saved; only background commands count, not watches and Stop hooks; overlapping foreground calls are counted once), the count and blocked duration of `task wait`, and how many of those waited immediately after the task started (`immediate_waits`, using background as foreground).
- Added by kind: the number of watch tasks and their run and change counts (`watch_tasks`, `watch_runs`, `watch_changes`), and the number of background Stop hook runs (`stop_hooks`).

## `suga inspect trace --transcript`

Renders the session (or the one turn given by `--turn`) as plain text a model can read: in storage order, one labeled block per record, with a blank line between blocks.

- Labels: `[user]`, `[assistant]`, `[assistant → tool_call <tool>]` (the next line is the argument JSON), `[tool_result <tool> ok|error]` (when a tool result carries no name, the name of the corresponding call is used), `[compaction summary]` (with `first_kept_seq` and the tokens before and after), `[context update]` (lists only the segment-context parts that changed and their byte counts; the body is in later messages), `[plan]`, `[handoff]`, `[image: <ref> W×H]` (the size is omitted when unknown); the assistant's reasoning is a separate `[reasoning]` block, which `--no-reasoning` omits.
- **Truncation applies only to a single tool result**: when it exceeds `--max-observation` bytes (default 10000, and 10000 is also the lower limit; a smaller value is rejected with an error stating the lower limit), it is cut at a UTF-8 character boundary and `…[transcript renderer: 截去 N 字节，完整内容见 suga inspect trace <会话> --json 或 ref entry:<会话>:<seq>]` is appended (the program prints this marker in Chinese; it means "N bytes cut off; for the full content see `suga inspect trace <session> --json` or ref `entry:<session>:<seq>`"). This marker is **added by the renderer and is not part of the tool output**, so do not diagnose from it: cutting too hard makes a model treat the gap as a defect of the execution. User messages, assistant text and summaries are never truncated.
- Bodies moved out to the session file (`sessions/<id>/bodies.jsonl`) are restored before rendering, and only the limit above truncates them; `ref entry:<session>:<seq>` points to the line with the same `seq` in `suga inspect export <session>`.
- `--transcript` is mutually exclusive with `--json` and `--analyze`; `-o <file>` writes a 0600 file instead of printing to stdout; both old and new session ids (`sg_…`/`s_…`/`sess_…`) work.
- Typical use: hand one or several traces to a review agent and let it propose changes by trace moment (see 3.1 and 3.3 of `local/analysis/2026-10-20-harness2-exploration.md`).

## `suga inspect stats`

- Shows the cost per model (returned by the provider, or computed from the configured `price`).
- With `--json` it also has the tool output bytes (`raw_bytes`, `inline_bytes`, `spilled`).
- The cumulative figure for a `--session` = the parent session plus all of its child sessions.

## stream-json usage, retries and wrap-up

- After every model call, `run --output-format stream-json` outputs a `usage` line holding the cumulative values of this run: `input_tokens` (excluding cache), `output_tokens`, `cache_read_tokens`, `cache_write_tokens`, `total_tokens`, `cost_usd`, `tool_calls`. `turn_end` and `result` carry a `usage` of the same name, so the caller can control the budget mid-run.
- When a model request is retried because of a transient failure, a `retry` line is output (`reason`, `attempt`, `wait_ms`, `restart`); `restart: true` means the `message_delta` text previously output for this message is void and will be streamed again from the start. chat shows such a retry as a `↻` notice line, `run` prints it to stderr, and ACP sends it down as a thought block.
- ACP sends `usage_update` at the same moment (see "ACP usage reporting" in the repository's `docs/usage/gofer-personal-agent.md`).
- A turn that ends because of a limit instead of a normal answer carries `wrap_up` on the final `result` line (`"max_steps"` when the step limit is reached; a normal reply does not carry the field); text mode prints that reason to stderr, so a short reply is not mistaken for completion, nor for a timeout.
- `result` can also carry `context` (`used`, `window`, `share`), and the closing line of text mode shows `ctx N%`: both are the input tokens of the last model request of this turn as an integer percentage of the model window (cache tokens included; it can exceed 100 when the window is exceeded); when the window is unknown or this turn had no model call, `context` is omitted and the closing line does not show it.

## Process log

- The process diagnostic log is written only to `$SUGA_HOME/logs/suga.log` (0600, appended to by every run, not rotated) and no longer appears in the terminal: information that a person needs to see is printed by the run itself (session id, model, retries, wrap-up reason), and since Gofer reads stdout as a protocol, free-text log lines would only make the terminal or the job log noisy.
- Only `SUGA_DEBUG=1` turns on debug recording and writes a copy to stderr as well (in a Gofer agent that is `env: {SUGA_DEBUG: "1"}`).
- When the log file cannot be opened, it falls back to stderr in any case.
