<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/brand/suga-logo-horizontal-dark.svg">
    <img src="docs/images/brand/suga-logo-horizontal.svg" alt="suga" width="260">
  </picture>
</p>

# Suga

[![Unit-Tests](https://github.com/inhere/suga/actions/workflows/go.yml/badge.svg)](https://github.com/inhere/suga/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

English | [简体中文](README.zh-CN.md)

> **Status:** suga is currently v0 (0.x). Minor releases may include incompatible changes; see [CHANGELOG.md](CHANGELOG.md).

Suga is a personal coding agent written in Go.

One persistent conversation engine serves a terminal CLI (`chat`, one-shot `run`) and an ACP stdio server (`acp`).

[Gofer](https://github.com/inhere/gofer) can launch either one and adds jobs, workers, logs and interactive approval on top.

> Full documentation: the built-in skill [suga-guide](skills/suga-guide/SKILL.md) (`references/`).
>
> Suga unpacks it to `~/.suga/skills/suga-guide/` on first run, so you can ask chat how to configure suga.

![suga chat demo: reading a project, queueing a message, approving an edit](docs/images/demo.gif)

> Recorded with a fake model so it can be re-recorded; see [docs/demo/README.md](docs/demo/README.md).

## Features

- **Development tools**: line-window reads, list/grep/find, exact-replacement edits, shell (PowerShell on Windows), web fetch and search.
- **Safe by default**: read-only unless enabled; chat asks before writes and commands; web fetches refuse private networks.
- **Persistent sessions**: one SQLite database with resume, automatic compaction, plans, handoff and an event log for tracing and stats.
- **Sub-agents**: read-only `explore`, `research`, `fork` and the writable `worker` bring back only a report.
- **Background tasks**: long commands and watchers run in the background and notify the model when they end.
- **Skills**: standard `SKILL.md` skills, listed or searched on demand; a built-in configuration and usage guide, `suga-guide`.
- **MCP**: stdio MCP servers with allowlists and deferred loading for large tool sets.
- **Persistent memory**: user and project memory across sessions, with swappable backends (files, gofer or an external command).
- **History search and offloading**: full-text search over past sessions; oversized tool results are saved aside with a ref.

## Positioning

Suga is deliberately a local-first, single-binary tool:

- Read-only by default with approvals, persistent sessions and automatic context segmentation.
- Long-session evaluation and regression gates; runs as an ACP server or embeds through `pkg/sugasdk`.

- Good fit: a hackable Go agent for local coding, durable conversations, auditable tool calls, an embeddable engine.
- Not a replacement for a hosted SaaS, a graphical IDE, a control plane such as Gofer, or a stable v1 API.
- Provider credentials and model access remain your responsibility.

## Install

- **Recommended**: install with [eget](https://github.com/inherelab/eget): `eget install inhere/suga`
- With Go: `go install github.com/inhere/suga/cmd/suga@latest`
- Download an archive from [GitHub Releases](https://github.com/inhere/suga/releases) (a pushed `v*` tag publishes Linux, macOS and Windows builds) and put `suga` on your `PATH`.
- From source (Go 1.26+): `git clone https://github.com/inhere/suga.git && cd suga && make install`
  - Installs to `$(go env GOPATH)/bin` (compressed with `upx` when available).
  - On Windows it first moves aside a binary that a running chat still uses.
- Make sure the install directory is on the `PATH` of your shell (and of the Gofer server, if used), then check `suga version`.

## Quick start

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

- The presets `openai`, `deepseek` and `anthropic` already provide their official base URLs.
- Keep secrets in `$SUGA_HOME/.env`, not in YAML.
- `tools.allow_write: true` lets chat write and run commands; it still asks for approval by default.

- One turn: `suga run --prompt "..."` (read-only); add `--allow-write` to let it write, `--resume <session-id>` to continue.
- `suga -p "..."` without a subcommand means `suga run`.
- Delivery check: `suga run --verify "go test ./..." --prompt "..."` runs the command after the turn and hands failures back to the model.
- Output contract: `--output-schema review.json` makes the final answer JSON that satisfies your schema, or fails explicitly.
- Stopping-too-early check (`agents.nudge`, default `on`) and stall judge (`agents.nudge_judge`) push the model back when a turn ends half done.
- `suga decide` asks the judge models one single-choice question or score and prints one JSON line.

Details: [references/config.md](skills/suga-guide/references/config.md) (onboarding and configuration commands)

## Chat

- Local `/` commands (`:` works too): `/session`, `/compact`, `/diff`, `/undo`, `/model`, `/tasks`, `/go`, `/nudge`, `/help`; each answers `-h`.
- Answers render as terminal markdown (`chat.markdown`, `chat.theme`); a gray metrics line per turn goes off with `chat.status_metrics: false`.
- Input: Up/Down history, Ctrl+R reverse search, Tab completion; `Ctrl+Enter` or `Alt+Enter` for a newline.
- Steering: while the model works, Enter adds a line to the turn, `Tab` queues it for the next one, `Esc` stops the turn.
- `!cmd` runs in the local shell without the model; `!!cmd` also attaches the result to your next message.
- Resume shows the last reply first; `/image <path>` or `Alt+V` attaches a picture to the next message.

Details: [references/chat.md](skills/suga-guide/references/chat.md)

## Web UI

`suga web` serves a local web interface for browsing sessions and chatting with suga (one managed instance by default); `-d` runs it in the background, and `suga web status` / `suga web stop` inspect and stop it. `suga inspect trace --web` opens the same interface as a separate foreground page.

```bash
suga web                      # one managed instance: reuse it or start and open it
suga web <session>            # session id, unique id prefix or short name
suga web -d [session]         # start the managed instance in the background
suga web --addr 127.0.0.1:0   # explicit loopback address: a separate instance
suga web --no-open            # only print the URL with its access token
suga web status               # running state, pid, address, hosted sessions and running turns
suga web stop [--force]       # stop normally; --force confirms while turns/input are pending
```

- Loopback only: a non-loopback `--addr` is rejected. Without `--addr`, the default instance is scoped to `SUGA_HOME`, holds `<SUGA_HOME>/run/web.lock` and writes `<SUGA_HOME>/run/web.json` (pid/address/token) once bound; a second launch reuses a reachable instance, or waits briefly while another one starts. An explicit `--addr` starts an independent instance and does not read/write `web.json`.
- `-d` cannot be combined with `--addr`; it spawns the same binary detached (`CREATE_NO_WINDOW` on Windows, `Setsid` on Unix), logs to the suga log file, prints the URL and returns. `status`/`stop` manage the default instance; `stop` without `--force` refuses while turns or queued input are pending, and both `stop` forms use the same graceful shutdown as Ctrl-C. Stopping seals hosted sessions so `suga send`/socket delivery cannot start new turns.
- Browse sessions by project and search them; open conversations, timeline, issues, context, analysis and environment views.
- Chat in the page: new or resumed sessions, streamed replies and tool rows, approvals and memory questions, steer, queue or stop.
- For a session open in terminal chat or another `suga web`: deliver a message or take it over to the web. ACP sessions accept delivery only.
- Dark and light themes follow the system and can be switched manually; desktop, tablet and phone layouts; the UI text is Chinese.
- `make build` and `make install` build and embed the page first (`make web`); `go install` builds a binary with only a placeholder page.

Details: [docs/usage/web.md](docs/usage/web.md)

## Configuration

- Only `$SUGA_HOME/config.yaml` and `$SUGA_HOME/.env` are read (default `~/.suga`), never the working directory's.
- `suga init` is safe to repeat; `suga config get|set|unset|list|path` shows values and sources and keeps YAML comments.
- Credentials go in `.env` and are referenced as `${VAR}`; YAML never takes secret keys.
- `model` is `<provider>/<model>` (`--model` > `SUGA_MODEL` > config); `providers.<id>` takes `type`, `base_url`, `api_key`, `headers`.
- Protected settings (exec, relax, endpoints, judge) change only from a terminal outside suga; chat's banner lists changed keys.
- `language` sets the UI text (`auto`, `zh`, `en`); [schema/config.schema.json](schema/config.schema.json) gives editors key completion.

Details: [references/config.md](skills/suga-guide/references/config.md) (every key and default), [references/providers.md](skills/suga-guide/references/providers.md) (providers and models)

## Tools and permissions

- Tools: file read/search/write, `web_fetch`/`web_search`, `shell_exec`, `task`, `agent`, `memory`, `skill` and session search.
- Read-only by default: writes need `run --allow-write`, `tools.allow_write: true` in chat or ACP `default` mode; `--read-only` always wins.
- Approval: `tools.approval: ask` asks before writes and shell; `--approve ask|auto|trust` picks the tier.
- `approval-rules.yaml` holds allow/ask/deny globs for commands and paths.
- Undo: file tools snapshot first; `/undo` in chat or `suga session undo <session>` rolls back; `file_remove` keeps a 7-day trash.
- Credential files such as `.env*` are never read; MCP calls are denied until allowed in `tools.auto_allow`.
- `--add-dir <dir>[:ro|:rw]` adds directories; `shell_exec` with `background: true` runs as a background task.

Details: [references/tools.md](skills/suga-guide/references/tools.md)

## Sub-agents

- The `agent` tool hands a task to a sub-agent and brings back only its final report; types are `explore` (default), `research`, `fork` and `worker`.
- `explore`, `research` and `fork` are read-only; `worker` may write and run commands but never gets more permission than the main session.
- `background: true` runs it as a task; `task wait` returns the report, and several can run in parallel.
- Fork (`type: fork`, or `/bg <task>` in chat) starts from this conversation's last request and runs read-only in the background.
- Limits: `agents.max_steps` (30), `agents.max_tokens` (400000), `agents.timeout` (10m); `agents.model` picks another model.
- Each call is a child session: `suga session list --agents` lists them, and their usage counts toward the parent.

Details: [references/tools.md#sub-agents](skills/suga-guide/references/tools.md#sub-agents)

## Agent definitions

- A definition is a `<name>.md` file (YAML header plus prompt body); `suga chat --agent <name>` and `suga run --agent <name>` start a session narrowed by it.
- Found in `<workspace>/.suga/agents/` and `$SUGA_HOME/agents/`; a project one shadows a user one; `suga agent ls` lists them.
- A definition only narrows: it can limit `tools`, set `read_only`, pick a configured `model` and append a prompt.
- Built-in `architect`, `coder`, `reviewer` and `supervisor` are released into `$SUGA_HOME/agents/` as ordinary user definitions.
- `--agent` also takes a definition file: `suga chat --agent ./my-agent.md`; `--resume` reloads it from the recorded path.
- The `agent` tool can dispatch a definition to a sub-agent (`agent: reviewer`); the sub-agent only ever gets fewer tools.

Details: [references/tools.md#agent-definitions---agent](skills/suga-guide/references/tools.md#agent-definitions---agent)

## Skills

- Scanned in order: `<workspace>/.agents/skills`, `<workspace>/skills`, `~/.suga/skills`, `~/.agents/skills`; the first of a name wins.
- The built-in `suga-guide` is unpacked on first run and refreshed on upgrade only while you have not changed its files.
- Beyond `skills.list_max` only names are listed; load one by name or search with `skill(query=…)`.
- `skills.always_load` keeps a skill body in every prompt.
- `suga inspect manifest` lists skipped `SKILL.md` files and same-name skills shadowed by an earlier root.

Details: [references/sessions.md#skills](skills/suga-guide/references/sessions.md#skills)

## Resident context

- Every request carries the system prompt plus segment context: environment, rules, memory index, skills list and deferred-tools listing.
- `suga inspect manifest` reports bytes and tokens per part; soft limits (rules 32KB, memory index 8KB, skills 8KB, total 64KB) only warn.
- Rules are hard-capped at 64KB per file and 128KB in total.
- Keep resident text scarce: short rules in `AGENTS.md`, triggered content as a skill, deterministic steps as a script or hook.

Details: [references/sessions.md#system-prompt-and-segment-context](skills/suga-guide/references/sessions.md#system-prompt-and-segment-context)

## Memory

- The model writes cross-session memory with the `memory` tool: `user`, `feedback`, `project` and `reference` entries.
- User memory lives in `$SUGA_HOME/memory/user`; the project backend (`MEMORY.md`, `.gofer/tracker` or `$SUGA_HOME/projects/<key>`) is auto-picked.
- Every index line carries a one-sentence summary; `suga memory summaries --missing [--fill [--apply]]` fills missing ones.
- `suga memory lint [--scope user|project] [--json]` is a read-only report of duplicate, conflicting and stale entries.
- The index is frozen per segment: what this session writes shows up in the next segment.
- After reading outside content, memory writes need confirmation (`memory.write_tainted`: `ask` default, `judge`, `deny`, `allow`).

Details: [references/sessions.md#memory](skills/suga-guide/references/sessions.md#memory)

## Sessions

- `--session-id` creates (12-40 characters) or reuses a session; `--resume` requires it to exist (exit code 4 otherwise).
- In an interactive chat, `--resume <word>` that is no session id opens a searchable session picker (`suga -r auto`).
- `run --from` carries over summary and plan.
- Resuming from another directory asks first; without a terminal use `--allow-cwd-change`.
- Near the context window or on `/compact` a new segment starts with a handoff summary; old segments stay reachable via `session_search` / `recall`.
- An interrupted turn is replayed up to its last complete tool call, with a short recap.
- History folding (`context.fold_at`, off by default) and idle compaction (`context.idle_after`) keep the context small.
- The system prompt holds only stable content; environment, rules, memory index and skills list go into each segment's context message.

Details: [references/sessions.md](skills/suga-guide/references/sessions.md)

## Embedding (pkg/sugasdk, experimental)

- `pkg/sugasdk` lets a Go program drive suga in-process: `Open` an engine, `OpenSession`, `Send` a turn and receive `Event`s.
- Experimental: the API may change in a minor release while embedding hosts settle.
- One engine per process (`ErrEngineOpen` on a second `Open`); the data root is guarded.
- SDK sessions record origin `sdk`; hosts that need long-lived sessions use `Engine.Pin`.

Details: [pkg/sugasdk/doc.go](pkg/sugasdk/doc.go) (package documentation)

## Using with Gofer

- Gofer launches `suga run` (CLI jobs) or `suga acp` (persistent sessions with per-call approval through `permission_policy`).
- Agent configuration, read-only and writable runs, stream-json events and the denial contract are covered in the two documents above.

Details: [references/gofer.md](skills/suga-guide/references/gofer.md), [docs/usage/gofer-personal-agent.md](docs/usage/gofer-personal-agent.md)

## Observability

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
- `trace --web` opens the same page as `suga web` on the session timeline, with a fresh access token per launch.
- Diagnostic logs go to `$SUGA_HOME/logs/suga-<YYYYMMDD>.log`; `SUGA_DEBUG=1` forces debug and also writes to stderr.
- Session subprocesses get `SUGA_SESSION_ID`, `SUGA_SESSION_NAME` and `SUGA_TURN_ID` in their environment.

Details: [references/observability.md](skills/suga-guide/references/observability.md)

## Development

```bash
go test -race ./...     # unit tests
make smoke-go            # PTY end-to-end chat tests (test/ptye2e, Linux and Windows ConPTY); make smoke-chat is an alias and also builds tmp/smoke/suga
go run ./scripts/eval --fake --bin tmp/smoke/suga   # task evals, see scripts/eval/README.md
make build-all          # cross-compile to dist/
```

- Evals: multi-turn tasks, `first_call_uncached` reporting, `--probe-prefix` cache probes and `--agent omp` comparisons; see [scripts/eval/README.md](scripts/eval/README.md).
- `cmd/suga`: entry point; `internal/cli`: one file per command.
- `internal/wiring`: builds providers, tools, skills, the system prompt and the runner for CLI and ACP.
- `internal/personal`: turns, segments, handoff and events; `internal/personal/store` is the SQLite store.
- `internal/chat`: terminal chat; `internal/acpserver`: the ACP server.
- `pkg/agentcore`: the reusable layers below the app (kernel loop, `llm`, `tools`, `skills`, `memory`, …), independent of `internal/*`; see its [README](pkg/agentcore/README.md).
- Release notes: [CHANGELOG.md](CHANGELOG.md); designs and plans: [docs/](docs/README.md). CI tests Ubuntu and Windows with Go 1.26 and stable.
- The old control plane (team, cron, orchestrator) is kept at the `v0.1.0` tag.

## License

Suga is distributed under the [MIT License](LICENSE).
