# Suga

[![Unit-Tests](https://github.com/inhere/suga/actions/workflows/go.yml/badge.svg)](https://github.com/inhere/suga/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

English | [简体中文](README.zh-CN.md)

> **Status:** suga is currently v0 (0.x). Minor releases may include incompatible changes; see [CHANGELOG.md](CHANGELOG.md).

Suga is a personal coding agent written in Go. One persistent conversation engine serves two interfaces: a terminal CLI (`chat` and one-shot `run`) and an ACP stdio server (`acp`).
[Gofer](https://github.com/inhere/gofer) can launch either one and adds jobs, workers, logs and interactive approval on top.

> The full documentation lives in the reference docs of the built-in skill [suga-guide](skills/suga-guide/SKILL.md) (`references/`, written in Chinese). Suga unpacks it to `~/.suga/skills/suga-guide/` on first run, so you can simply ask chat how to configure suga.

![suga chat demo: reading a project, queueing a message, approving an edit](docs/images/demo.gif)

> Recorded with a fake model so it can be re-recorded; see [docs/demo/README.md](docs/demo/README.md).

## Features

- **Development tools**: read files in line windows, list, grep and find, exact-replacement edits, shell commands (PowerShell on Windows), web fetch and search.
- **Safe by default**: read-only unless writing is enabled; chat asks before writing or running commands; file tools stay in the workspace; web fetches refuse private networks.
- **Persistent sessions**: one SQLite database with resume, automatic compaction, plans, handoff and an event log for tracing and stats.
- **Sub-agents and background tasks**: sub-agents bring back only a report - read-only ones (`explore`, `research`, `fork`) and the writable `worker`, whose calls still need the person's approval; long commands and watchers run in the background and notify the model.
- **Skills**: standard `SKILL.md` skills, listed or searched on demand; a built-in configuration and usage guide, `suga-guide`.
- **MCP**: stdio MCP servers with allowlists and deferred loading for large tool sets.
- **Persistent memory**: user and project memory across sessions, with swappable backends (files, gofer or an external command).
- **History search and output offloading**: full-text search over earlier sessions; oversized tool results are saved aside, the context keeps the head, the tail and a ref.

## Positioning

Suga is deliberately a local-first, single-binary tool. It combines read-only-by-default operation and approvals with persistent sessions, automatic context segmentation, long-session evaluation and regression gates. It can run as an ACP server or be embedded through `pkg/sugasdk`.

It is a good fit when you want a hackable Go agent for local coding work, durable conversations, auditable tool calls, or an embeddable engine. It is not a replacement for a hosted SaaS, a graphical IDE, a multi-project control plane such as Gofer, or a stable v1 API; provider credentials and model access remain your responsibility.

## Install

- **Recommended**: install with [eget](https://github.com/inherelab/eget): `eget install inhere/suga`
- With Go: `go install github.com/inhere/suga/cmd/suga@latest`
- Download an archive from [GitHub Releases](https://github.com/inhere/suga/releases) (a pushed `v*` tag publishes Linux, macOS and Windows builds) and put `suga` on your `PATH`.
- From source (Go 1.26+): `git clone https://github.com/inhere/suga.git && cd suga && make install`
  - Builds (compressing with `upx` when available) and installs to `$(go env GOPATH)/bin`; on Windows it first moves aside a binary that a running chat still uses.
- Make sure the install directory is on the `PATH` of your shell (and of the Gofer server, if used), then check `suga version`.

## Quick start

Details: [references/config.md](skills/suga-guide/references/config.md) (onboarding and configuration commands, Chinese). The detailed built-in guide remains in Chinese; the examples below use the public provider presets and environment variables.

```bash
suga init                                         # create ~/.suga and keep existing files
# Put the key for the provider you choose in ~/.suga/.env:
#   OPENAI_API_KEY=...
#   DEEPSEEK_API_KEY=...
#   ANTHROPIC_API_KEY=...

# OpenAI-compatible official providers (choose one):
suga config set model deepseek/deepseek-chat
# or: suga config set model openai/<model-id>    # an OpenAI model id your account can use

# Anthropic official API (alternative):
# suga config set model anthropic/claude-sonnet-5-5

suga config get model                             # verify the parsed model and source
suga models                                       # list configured models offline; suga config get <key> shows value and source
suga config set tools.allow_write true            # optionally let chat write files and run commands (it still asks first)
suga config set tools.web_fetch.user_agent "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"  # optionally set a browser UA
suga inspect rules output --builtin               # print a built-in rule template
suga chat                                         # start an interactive chat in the current directory
```

The presets `openai`, `deepseek` and `anthropic` already provide their official base URLs. Keep secrets in `$SUGA_HOME/.env`, not in YAML. To enable writing and command execution in chat, set `tools.allow_write: true`; it still asks for approval by default.

- One turn: `suga run --prompt "..."` (read-only); add `--allow-write` to let it write, `--resume <session-id>` to continue.
- `suga -p "..."` without a subcommand means `suga run`.
- Delivery check: `suga run --verify "go test ./..." --prompt "..."` runs the command after the turn and hands failures back to the model.
- Output contract: `--output-schema review.json` makes the final answer JSON that satisfies your schema, or fails explicitly.
- Stopping-too-early check (`agents.nudge`, default `on`) and stall judge (`agents.nudge_judge`) push the model back when a turn ends half done.
- `suga decide` asks the judge models one single-choice question or score and prints one JSON line.

Details: [docs/guide.md#quick-start](docs/guide.md#quick-start)

## Chat

Details: [references/chat.md](skills/suga-guide/references/chat.md) (Chinese)

- Local `:` commands: `:session`, `:compact`, `:diff`, `:undo`, `:model`, `:tasks`, `:go`, `:nudge`, `:help`; each answers `-h`.
- Answers render as terminal markdown (`chat.markdown`, `chat.theme`); a gray metrics line per turn goes off with `chat.status_metrics: false`.
- Input: Up/Down history, Ctrl+R reverse search, Tab completion; `Ctrl+Enter` or `Alt+Enter` for a newline.
- Steering: while the model works, Enter adds a line to the turn, `Tab` queues it for the next one, `Esc` stops the turn.
- `!cmd` runs in the local shell without the model; `!!cmd` also attaches the result to your next message.
- Resume shows the last reply first; `:image <path>` or `Alt+V` attaches a picture to the next message.

Details: [docs/guide.md#chat](docs/guide.md#chat)

## Configuration

Details: [references/config.md](skills/suga-guide/references/config.md) (every key and default), [references/providers.md](skills/suga-guide/references/providers.md) (providers and models) (Chinese)

- Only `$SUGA_HOME/config.yaml` and `$SUGA_HOME/.env` are read (default `~/.suga`), never the working directory's.
- `suga init` is safe to repeat; `suga config get|set|unset|list|path` shows values and sources and keeps YAML comments.
- Credentials go in `.env` and are referenced as `${VAR}`; YAML never takes secret keys.
- `model` is `<provider>/<model>` (`--model` > `SUGA_MODEL` > config); `providers.<id>` takes `type`, `base_url`, `api_key`, `headers`.
- Protected settings (exec, relax, endpoints, judge) change only from a terminal outside suga; chat's banner lists changed keys.
- `language` sets the UI text (`auto`, `zh`, `en`); [schema/config.schema.json](schema/config.schema.json) gives editors key completion.

Details: [docs/guide.md#configuration](docs/guide.md#configuration)

## Tools and permissions

Details: [references/tools.md](skills/suga-guide/references/tools.md) (Chinese)

- Tools: file read/search/write, `web_fetch`/`web_search`, `shell_exec`, `task`, `agent`, `memory`, `skill` and session search.
- Read-only by default: writes need `run --allow-write`, `tools.allow_write: true` in chat or ACP `default` mode; `--read-only` always wins.
- Approval: `tools.approval: ask` asks before writes and shell; `--approve ask|auto|trust` picks the tier; `approval-rules.yaml` holds allow/ask/deny globs.
- Undo: file tools snapshot first; `:undo` in chat or `suga session undo <session>` rolls back; `file_remove` keeps a 7-day trash.
- Credential files such as `.env*` are never read; MCP calls are denied until allowed in `tools.auto_allow`.
- `--add-dir <dir>[:ro|:rw]` adds directories; `shell_exec` with `background: true` runs as a background task.

Details: [docs/guide.md#tools-and-permissions](docs/guide.md#tools-and-permissions)

## Sub-agents

Details: [references/tools.md#子agent](skills/suga-guide/references/tools.md#子agent) (Chinese)

- The `agent` tool hands a task to a sub-agent and brings back only its final report; types are `explore` (default), `research`, `fork` and `worker`.
- `explore`, `research` and `fork` are read-only; `worker` may write and run commands but never gets more permission than the main session.
- `background: true` runs it as a task; `task wait` returns the report, and several can run in parallel.
- Fork (`type: fork`, or `:bg <task>` in chat) starts from this conversation's last request and runs read-only in the background.
- Limits: `agents.max_steps` (30), `agents.max_tokens` (400000), `agents.timeout` (10m); `agents.model` picks another model.
- Each call is a child session: `suga session list --agents` lists them, and their usage counts toward the parent.

Details: [docs/guide.md#sub-agents](docs/guide.md#sub-agents)

## Agent definitions

- A definition is a `<name>.md` file (YAML header plus prompt body); `suga chat --agent <name>` and `suga run --agent <name>` start a session narrowed by it.
- Found in `<workspace>/.suga/agents/` and `$SUGA_HOME/agents/`; a project one shadows a user one; `suga agent ls` lists them.
- A definition only narrows: it can limit `tools`, set `read_only`, pick a configured `model` and append a prompt.
- Built-in `architect`, `coder`, `reviewer` and `supervisor` are released into `$SUGA_HOME/agents/` as ordinary user definitions.
- The `agent` tool can dispatch a definition to a sub-agent (`agent: reviewer`); the sub-agent only ever gets fewer tools.

Details: [docs/guide.md#agent-definitions](docs/guide.md#agent-definitions)

## Skills

Details: [references/sessions.md#skills](skills/suga-guide/references/sessions.md#skills) (Chinese)

- Scanned in order: `<workspace>/.agents/skills`, `<workspace>/skills`, `~/.suga/skills`, `~/.agents/skills`; the first of a name wins.
- The built-in `suga-guide` is unpacked on first run and refreshed on upgrade only while you have not changed its files.
- Beyond `skills.list_max` only names are listed; load one by name or search with `skill(query=…)`; `skills.always_load` keeps a body in every prompt.
- `suga inspect manifest` lists skipped `SKILL.md` files and same-name skills shadowed by an earlier root.

Details: [docs/guide.md#skills](docs/guide.md#skills)

## Resident context

- Every request carries the system prompt plus segment context: environment, rules, memory index, skills list and deferred-tools listing.
- `suga inspect manifest` reports bytes and tokens per part; soft limits (rules 32KB, memory index 8KB, skills 8KB, total 64KB) only warn.
- Rules are hard-capped at 64KB per file and 128KB in total.
- Keep resident text scarce: short rules in `AGENTS.md`, triggered content as a skill, deterministic steps as a script or hook.

Details: [docs/guide.md#resident-context](docs/guide.md#resident-context)

## Memory

Details: [references/sessions.md#记忆](skills/suga-guide/references/sessions.md#记忆) (Chinese)

- The model writes cross-session memory with the `memory` tool: `user`, `feedback`, `project` and `reference` entries.
- User memory lives in `$SUGA_HOME/memory/user`; the project backend (`MEMORY.md`, `.gofer/tracker` or `$SUGA_HOME/projects/<key>`) is auto-picked.
- Every index line carries a one-sentence summary; `suga memory summaries --missing [--fill [--apply]]` fills missing ones.
- `suga memory lint [--scope user|project] [--json]` is a read-only report of duplicate, conflicting and stale entries.
- The index is frozen per segment: what this session writes shows up in the next segment.
- After reading outside content, memory writes need confirmation (`memory.write_tainted`: `ask` default, `judge`, `deny`, `allow`).

Details: [docs/guide.md#memory](docs/guide.md#memory)

## Sessions

Details: [references/sessions.md](skills/suga-guide/references/sessions.md) (Chinese)

- `--session-id` creates or reuses a session, `--resume` requires it to exist (exit code 4 otherwise), `run --from` carries over summary and plan.
- Resuming from another directory asks first; without a terminal use `--allow-cwd-change`.
- Near the context window or on `:compact` a new segment starts with a handoff summary; old segments stay reachable via `session_search` / `recall`.
- An interrupted turn is replayed up to its last complete tool call, with a short recap.
- History folding (`context.fold_at`, off by default) and idle compaction (`context.idle_after`) keep the context small.
- The system prompt holds only stable content; environment, rules, memory index and skills list go into each segment's context message.

Details: [docs/guide.md#sessions](docs/guide.md#sessions)

## Embedding (pkg/sugasdk, experimental)

- `pkg/sugasdk` lets a Go program drive suga in-process: `Open` an engine, `OpenSession`, `Send` a turn and receive `Event`s.
- Experimental: the API may change in a minor release while embedding hosts settle.
- One engine per process (`ErrEngineOpen` on a second `Open`); the data root is guarded.
- SDK sessions record origin `sdk`; hosts that need long-lived sessions use `Engine.Pin`.

Details: [docs/guide.md#embedding-pkgsugasdk-experimental](docs/guide.md#embedding-pkgsugasdk-experimental)

## Using with Gofer

Details: [references/gofer.md](skills/suga-guide/references/gofer.md) (Chinese), [docs/usage/gofer-personal-agent.md](docs/usage/gofer-personal-agent.md)

- Gofer launches `suga run` (CLI jobs) or `suga acp` (persistent sessions with per-call approval through `permission_policy`).
- Agent configuration, read-only and writable runs, stream-json events and the denial contract are covered in the two documents above.

Details: [docs/guide.md#using-with-gofer](docs/guide.md#using-with-gofer)

## Observability

Details: [references/observability.md](skills/suga-guide/references/observability.md) (Chinese)

```text
suga inspect trace <session> [--turn <id>] [--json]   # timeline: model calls, tools, denials, plans
suga inspect trace <session> --analyze | --web        # loop analysis / local web page
suga inspect stats [--session <id>] [--json]          # calls, latency, tokens, cache, cost
suga session list [keywords] [--since 7d] [--agents]  # session list
suga session compact <session> [--json]               # start a new segment now
suga inspect export <session> | suga data gc --older-than 30d  # export / clean up
suga data backup --output <file>.suga-backup.zip      # verified online backup
suga ps | suga inspect manifest                       # running chats / capability manifest
```

- `run --output-format stream-json` emits cumulative `usage` after each model call, `retry` on retries and `wrap_up` on limit endings.
- `trace --transcript` renders a session as plain text that a reviewer or another agent can read.
- Diagnostic logs go to `$SUGA_HOME/logs/suga-<YYYYMMDD>.log`; `SUGA_DEBUG=1` forces debug and also writes to stderr.
- Session subprocesses get `SUGA_SESSION_ID`, `SUGA_SESSION_NAME` and `SUGA_TURN_ID` in their environment.

Details: [docs/guide.md#observability](docs/guide.md#observability)

## Development

```bash
go test -race ./...     # unit tests
make smoke-go            # PTY end-to-end chat tests (test/ptye2e, Linux and Windows ConPTY); make smoke-chat is an alias and also builds tmp/smoke/suga
go run ./scripts/eval --fake --bin tmp/smoke/suga   # task evals, see scripts/eval/README.md
make build-all          # cross-compile to dist/
```

- The eval has multi-turn tasks (`prompts` in `task.yaml`, one session) and reports `first_call_uncached` (FIRST column: uncached input of the first main model call); `--probe-prefix` runs three prefix-cache probes (same workspace, a different workspace, a control with a random nonce in the system prompt); `--agent omp` runs the same tasks on omp for comparison.
- `cmd/suga`: entry point; `internal/cli`: one file per command; `internal/wiring`: builds providers, tools, skills, the system prompt and the runner for CLI and ACP.
- `internal/personal`: turns, segments, handoff and events (`internal/personal/store` is the SQLite store); `internal/chat`: terminal chat; `internal/acpserver`: the ACP server.
- `pkg/agentcore`: the reusable layers below the app, independent of `internal/*` ([README](pkg/agentcore/README.md)): the kernel (model/tool loop, run state, transcript) plus `llm` (providers), `schedule` (in-process After/Every/Idle timers), `tools` (registry, approval, deferred tools), `tools/native` (built-in tools), `tools/mcp` (MCP client), `skills`, `memory` (store interface, governance, router; `memory/files` and `memory/execstore` backends), `redact` (secret and invisible-text cleaning) and `extproc` (exec protocol v1 and credential stripping for external commands).
- Release notes are in [CHANGELOG.md](CHANGELOG.md); design notes and plans are in [docs/](docs/README.md). CI runs tests on Ubuntu and Windows with Go 1.26 and stable. The old control plane (team, cron, orchestrator) is kept at the `v0.1.0` tag.

## License

Suga is distributed under the [MIT License](LICENSE).
