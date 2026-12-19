# Full suga configuration reference

This document is the full key table of `$SUGA_HOME/config.yaml` (defaults, accepted values, scope), plus environment variables, the directory layout and common commands. Key names and defaults come from the current code; the repository also has a commented sample file, `config/config.yaml`.

## File locations and precedence

- suga **only loads** `$SUGA_HOME/config.yaml` and `$SUGA_HOME/.env`; `SUGA_HOME` defaults to `~/.suga`. The `config.yaml` / `.env` in the current working directory are not read.
- `SUGA_CONFIG` names the single config file to use (`$SUGA_HOME/config.yaml` is then not read).
- Values in `.env` enter the process environment, for `${VAR}` expansion in the config; `SUGA_HOME` and `SUGA_CONFIG` are the exception and only honor their initial value in the process environment (so `.env` cannot rewrite the data root).
- Main model precedence: `--model` > `SUGA_MODEL` > `model`.
- A value of the wrong type usually causes a **startup error** rather than falling back to the default (e.g. `tools.allow_write`, `tools.approval`, `context.fold_keep`, `memory.write`, `retry.*`, `agents.*`, `tasks.*`).

### Language (`language`)

`language` controls the user-facing interface text of suga. Accepted values are `auto`, `zh` or `en`; the default is `auto`. `auto` uses Chinese on a Chinese system and English elsewhere; you can also set `language: zh` or `language: en` explicitly. Common aliases are normalized on read and save, e.g. `en_US` → `en`, `中文` → `zh`.

The environment variable `SUGA_LANGUAGE` takes precedence over `language` in the config file and is not written back to the YAML. The language is fixed at process start, so suga must be restarted after changing the config or the environment variable. Run `suga inspect manifest` to see the language actually resolved and where it came from.

The current scope is that interface text supports Chinese and English; some prompts shown to the model are still in Chinese and will be handled in a later phase. Example commands:

```bash
suga config set language en_US  # saved as the canonical value en
suga config get language        # show the effective value and its source
SUGA_LANGUAGE=zh suga inspect manifest
```

- Editor completion and validation: `schema/config.schema.json` in the repository is the JSON Schema of `config.yaml` (generated from the key registry; regenerate it with `make schema`); put `# yaml-language-server: $schema=https://raw.githubusercontent.com/inhere/suga/main/schema/config.schema.json` on the first line of the file (files written by `suga init` already have it).

## Models and providers

| Key | Default | Meaning |
|---|---|---|
| `model` | none (required, or use SUGA_MODEL/--model) | Main model, `<provider>/<model>` |
| `compact_model` | unset (uses the model of the current turn) | Model that produces segment summaries (auto compaction, `/compact`); referenced the same way as `model`, a bare id uses the main model's provider; `models.compact` is a synonym, and when both keys are set `models.compact` wins |
| `models.compact` | unset | Synonym of `compact_model`; when both keys are set `models.compact` wins |
| `models.idle` | unset (uses the compact model) | Model dedicated to idle consolidation (the background compaction triggered by `context.idle_after`); referenced the same way as `compact_model`, falls back to the compact model when not configured |
| `models.judge` | unset (compact model, then main model) | Model of the external-origin judge (`tools.origin_judge.*`) and the fallback when `models.decision` gives no answer; referenced as `<provider>/<model>` like `compact_model`. A protected key |
| `models.decision` | unset | Decision model (`type: systemone` provider) asked first in three places: the mid-stop judge (`agents.nudge_judge`), the external-origin judge (`tools.origin_judge.*`), and chat's memory additions from a tainted session (`memory.write_tainted: judge`). On error, short timeout or an unrecognizable answer each falls back to its chat judge; unset uses the chat judges only. A protected key |
| `models.judge_thinking` | unset | Thinking level of the two judge models (the mid-stop judge and the external-source judge); same values as `providers.<id>.thinking` (`off`/`minimal`/`low`/`medium`/`high` etc.; the levels accepted differ per provider, e.g. command-code has no `minimal`, use `off` or `low`). A protected key, changeable only with `suga config set` from a terminal outside suga; when set it overrides `models.judge` and the fallback path (the fallback defaults to `low`, which every provider accepts); when unset behavior is unchanged; it does not affect the main model's level. The output cap of the external-source judge is 2048 tokens; a level the provider does not support is reported as an error by the provider and the judgement is treated as failed |
| `models.handoff` | unset (uses the compact model) | Model dedicated to the `--from` handoff summary; referenced the same way as `compact_model`, falls back to the compact model when not configured; fallback chain for each scenario: `models.<scenario>` → compact model → current turn's model; the actual values are in the Models section of `suga inspect manifest` |
| `fallback_models` | unset | List of models tried in order after the main model fails (after retrying `retry` times first) |
| `providers.<id>` | built-in presets openai / anthropic / deepseek | Provider definition, overriding the preset of the same name field by field; any other id must set `type` |
| `providers.<id>.type` | from the preset; required for other ids | `openai` (`/chat/completions`), `openai-responses` (Responses API `/responses`), `anthropic` (`/v1/messages`) |
| `providers.<id>.compat` | matched automatically by base_url/model id | List of gateway adapter names; add entries here when automatic matching fails |
| `providers.<id>.aliases` | unset | List of aliases (`[cmdc, cc]` or `cmdc,cc`); model references may then be written `<alias>/<model>`; refs, trace, session Meta and `suga models` still show only the official id. A protected key: an alias equal to a provider id, shared by two providers, or containing `/` is a startup error |
| `providers.<id>.base_url` | from the preset | Address, supports `${VAR}` |
| `providers.<id>.api_key` | the preset reads the matching environment variable | Key, supports `${VAR}` |
| `providers.<id>.headers` | `User-Agent: suga` | Additional request headers; values support `${VAR}` and the placeholders `{{session_id}}`, `{{turn_id}}`, `{{model}}`, `{{provider}}` (a header whose value is unavailable is not sent); some gateways (the Codex channel) use the session header to separate upstream sessions and decide whether the prompt cache hits, see the Codex example in `references/providers.md` |
| `providers.<id>.prompt_cache` | `false` | `anthropic` type only: adds `cache_control` breakpoints (system becomes a block array); some gateways do not accept it |
| `providers.<id>.prompt_cache_retention` | unset (API default, a few minutes) | `openai-responses` type only: `in_memory` / `24h`, how long the upstream keeps the prompt cache; a session idle longer than the default TTL needs `24h` to reuse the cache across turns (see the Codex example in `references/providers.md`) |
| `providers.<id>.context_window` | inferred from the model name | Default context window of all models of this provider |
| `providers.<id>.max_output_tokens` | unset (`anthropic` type: 32000; `openai` and `openai-responses` send no limit field) | Output token limit of this provider's models; a model-level value overrides it, and `--max-output-tokens` / `SUGA_MAX_OUTPUT_TOKENS` override both (see `references/providers.md`) |
| `providers.<id>.thinking_style` | unset (guessed from the model name) | Shape of the extended-thinking request of the `anthropic` type: `budget` (`thinking: {type: enabled, budget_tokens}`), `adaptive` (`thinking: {type: adaptive}` plus `output_config.effort`) or `none` (never send thinking parameters); a model-level value overrides it |
| `providers.<id>.stream_required` | `false` | `true` sends every request of this provider's models with `stream=true`, summaries included, for gateways that answer only streamed requests; a model-level value overrides it |
| `providers.<id>.vision` | unset (inferred from the model id) | Whether this provider's models accept images; set `false` for a gateway that rejects image parts. A model-level value overrides it |
| `providers.<id>.thinking` | unset (not sent) | Thinking level (provider-level default). A protected key: used by the judge models when they have no level of their own, changeable only with `suga config set` from a terminal outside suga |
| `providers.<id>.models.<model>.context_window` | inferred from the model name | Context window of this model (precedence: model level > provider level > name inference) |
| `providers.<id>.models.<model>.max_output_tokens` | inherited from the provider | Output token limit of this model; overrides the provider level |
| `providers.<id>.models.<model>.model_id` | unset (the key name is sent) | Model id actually sent in the request, so a short name can refer to a long id |
| `providers.<id>.models.<model>.type` | inherited from the provider | This model's own protocol (a Claude model on the same gateway can use the Anthropic endpoint on its own). A protected key |
| `providers.<id>.models.<model>.base_url` | inherited from the provider | This model's own address. A protected key |
| `providers.<id>.models.<model>.price` | unset | `{input, output, cache_read, cache_write}`, USD per million tokens; `suga inspect stats` uses it to compute cost when the provider does not return one |
| `providers.<id>.models.<model>.price.input` | unset | USD per million input tokens |
| `providers.<id>.models.<model>.price.output` | unset | USD per million output tokens |
| `providers.<id>.models.<model>.price.cache_read` | unset | USD per million cache-read tokens |
| `providers.<id>.models.<model>.price.cache_write` | unset | USD per million cache-write tokens |
| `providers.<id>.models.<model>.thinking` | unset | Thinking level of this model. A protected key (same as above) |
| `providers.<id>.models.<model>.thinking_style` | inherited from the provider | Thinking request shape of this model: `budget` / `adaptive` / `none` (see `providers.<id>.thinking_style`) |
| `providers.<id>.models.<model>.stream_required` | inherited from the provider | `true` / `false`; an explicit `false` overrides a provider-level `true` |
| `providers.<id>.models.<model>.vision` | inherited from the provider, else inferred from the model id | Whether this model accepts images; an explicit `false` overrides the provider level |

Thinking level values: `off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, `auto`. Precedence: `--thinking` (applies to the main model only) > model level > provider level; unset or `auto` is not sent. For details and gateway examples see `references/providers.md`.

## Retry and context

| Key | Default | Meaning |
|---|---|---|
| `retry.max_attempts` | `6` | Total attempts for one model request (including the first); `1` disables retry |
| `retry.base_delay` | `1s` | Initial backoff wait (doubles each time, ±20% jitter) |
| `retry.max_delay` | `60s` | Upper bound of the backoff wait (a server `Retry-After` is limited by it too) |
| `retry.reset_after` | `10m` | After this long without failures the wait level returns to `base_delay` |
| `retry.max_elapsed` | `3m` | **Upper bound of the total time of all retries** of one request: once reached, no more retries and the request fails directly (with `fallback_models` configured it is handed to the next model); `off` means no limit |
| `providers.<id>.retry.max_attempts` | inherits `retry.max_attempts` | Total attempts of this provider, overriding the global one |
| `providers.<id>.retry.base_delay` | inherits `retry.base_delay` | Initial backoff wait of this provider |
| `providers.<id>.retry.max_delay` | inherits `retry.max_delay` | Backoff upper bound of this provider |
| `providers.<id>.retry.reset_after` | inherits `retry.reset_after` | Failure-free time after which this provider's wait level resets |
| `providers.<id>.retry.max_elapsed` | inherits `retry.max_elapsed` | Upper bound of the total retry time of one request to this provider |
| `context.fold_every` | `0` (off) | Move the history fold point forward every N steps (e.g. `10`) |
| `context.fold_keep` | `5` (≥1) | How many recent steps stay complete |
| `context.fold_at` | `0` (off; 0..1, `0.5` recommended) | When the estimated size before folding exceeds this fraction of the compaction threshold, folding starts for this segment (and then stays for the segment); with `0` folding starts from the first step by `context.fold_every` only |
| `context.handoff_reuse_prefix` | `false` | When writing the handoff package on a segment change, reuse the last main-loop request of this segment (system prompt, tool table and all messages byte-identical) plus one more instruction, so the provider's prompt cache serves most of the input; off by default (the 2026-10-27 evaluation showed limited savings); with `false` the request is byte-identical to older versions |
| `context.pin_first_user` | `false` | Always include the session's first user request in the segment-change handoff package (verbatim, same per-item cap as below; not repeated if it is already among the recent requests), without counting against `keep_user_words_budget`; by default only recent requests are included |
| `context.keep_user_words_budget` | `0` (bytes) | Independent budget for the user's own words in the handoff package: `0` keeps the original rule (the latest 3, at most 4000 bytes each); above `0`, keep from the newest backwards until it no longer fits (the newest one is cut to fit the budget). Unrelated to the section budgets, and never trimmed away |
| `context.summary_max_tokens` | `0` (no cap) | Output token cap of one summary call; `0` keeps the protocol default. When a summary is cut off by the cap it is asked again with twice the cap (restating the section budgets); if it is still cut off, the more complete of the two is used |
| `context.autocompact_ratio` | unset (`window - reserve`, reserve `min(16000, window/5)`) | Fraction of the context window at which mid-turn compaction (segment change) triggers, `0.3..0.95`, out of range is a configuration error; once set the threshold is `int(window×ratio)`, `0` or unset keeps the default. `context.idle_min_ratio` and `context.fold_at` are both relative to this threshold and follow it automatically; a reserve given explicitly programmatically (Runner `CompactReserveTokens`) takes precedence over it |
| `context.idle_after` | `15m` (`0` off) | chat only: after being idle this long with the context at the threshold ratio, a new segment is started in the background |
| `context.idle_min_ratio` | `0.65` | Context fraction required for idle consolidation (relative to the threshold `window - reserve`; 0..1) |

- Retry covers all providers; triggers: network errors, HTTP 408/429/5xx, a broken response stream.
- A failure in the **connection phase** (DNS, establishing the TCP connection, TLS handshake) means this endpoint is unreachable right now: with `fallback_models` configured only one attempt is made before handing over to the next candidate, and the same endpoint is not retried (with no alternative, `retry` applies as usual); the **request phase** (response-header timeout, 408/429/5xx, stream break) is unchanged. Within the same process, after a candidate's connection fails it is skipped for `60s` (per provider + endpoint), so later steps do not hit the dead endpoint first.
- History folding only changes the request sent to the model (drops the thinking content of earlier steps and replaces string arguments longer than 1000 characters with a description); the stored history is complete; it has no effect when the main model is of `anthropic` type (the signature is bound to the request prefix).

## Request timeouts

| Key | Default | Meaning |
|---|---|---|
| `timeouts.request` | `120s` | Total timeout of one **non-streaming** model request (connection, TLS, response header and reading the body); `off`/`0` means no limit |
| `timeouts.response_header` | `60s` | How long a **streaming** request waits for the response header; `off`/`0` means no limit |
| `timeouts.stream_idle` | normal `120s` / thinking models `300s` | Longest silence between two receptions of data (text, tool arguments and heartbeats all count) in the **streaming body**; on timeout the request is cancelled and requested again as a retryable error (the `retry` event says `stream idle for Ns`); `off`/`0` disables it |
| `providers.<id>.timeouts.request` | inherits `timeouts.request` | Total request timeout of this provider, overriding the global one |
| `providers.<id>.timeouts.response_header` | inherits `timeouts.response_header` | Response-header wait of this provider, overriding the global one |
| `providers.<id>.timeouts.stream_idle` | inherits `timeouts.stream_idle` | Stream idle limit of this provider, overriding the global one |

After a timeout, `retry` decides whether to retry: one request makes at most `retry.max_attempts` attempts and each may wait the full timeout above, so one stall lasts about "timeout × attempts + backoff". With the defaults (response header 60s, `reset_after` 10m), consecutive timeouts back off normally (1s→2s→4s→8s→16s), at worst about 6×60s + 31s ≈ 6.5 minutes. Mind the relative size of the two values: if a timeout is larger than `retry.reset_after`, the backoff level is reset before every attempt (each retry then waits only about `base_delay`). The connection phase (establishing the TCP connection and the TLS handshake) has a fixed `10s` cap (not configurable), timed separately from the timeouts above.

`retry.max_elapsed` is the overall brake on this combination: whether or not the attempts are used up, the total retry time of one request ends when it is reached (3 minutes by default), and the process then wraps up and exits, releasing the session lock, instead of holding it for several more minutes. It is most visible when a provider stays unreachable or a gateway keeps returning 5xx; with `fallback_models` configured the next model takes over.

The streaming body has no overall timeout (a long answer may stream for a long time), but `timeouts.stream_idle` guards the silence "between two receptions of data": beyond it this HTTP request is cancelled and requested again as a retryable stream (text already streamed out is discarded and redone). The default is `120s` for ordinary requests and `300s` for requests carrying thinking parameters (`thinking` / `reasoning_effort` / `reasoning`), because such requests may think without saying anything before the first visible increment.

## `budget.*` (turn / session budget)

The budget is a soft wrap-up limit: when it is reached the model is asked to finish. It is enabled only when `budget.tokens` or `budget.cost_usd` is above `0`. Limits resolve as flag (`--budget-tokens`, `--budget-cost-usd`, `--budget-scope`) > environment (`SUGA_BUDGET_TOKENS`, `SUGA_BUDGET_COST_USD`, `SUGA_BUDGET_SCOPE`) > config; the other keys also have `SUGA_BUDGET_ESTIMATE`, `SUGA_BUDGET_ESTIMATE_FACTOR` and `SUGA_BUDGET_NOTICE_RATIO`. An invalid value is a startup error.

| Key | Default | Meaning |
|---|---|---|
| `budget.tokens` | `0` (no limit) | Token budget (a whole number ≥ 0) |
| `budget.cost_usd` | `0` (no limit) | Cost budget in USD (a number ≥ 0); needs a configured `price` or a provider that returns a cost, otherwise a warning says it cannot take effect |
| `budget.scope` | `turn` | What is counted: `turn` (each turn) or `session` (the whole session) |
| `budget.estimate` | `auto` | `auto` / `on`: when the provider reports no usage, an estimate fills the missing fields; `off`: no estimate (usage then counts as 0, with a warning) |
| `budget.estimate_factor` | `1.0` | Multiplier applied to the estimate (a number > 0) |
| `budget.notice_ratio` | `0.8` | Fraction of the budget at which chat shows a reminder once (a number ≥ 0) |

## `images.*` (image input limits)

Every value must be positive; a non-positive value is a startup error.

| Key | Default | Meaning |
|---|---|---|
| `images.history_turns` | `3` | When history folding is off, how many of the latest assistant steps keep their pictures whole; older pictures are trimmed from the request |
| `images.max_request_count` | `8` | Maximum number of pictures one request may carry |
| `images.max_request_bytes` | `20971520` (20 MiB) | Encoded-size budget of the pictures of one request |
| `images.max_side` | `1568` | Long side in pixels a picture is scaled down to when it is larger |

## `network.proxy.*` (global outbound proxy)

| Key | Default | Meaning |
|---|---|---|
| `network.proxy.url` | unset (no global proxy) | The single proxy address (`http://`, `https://`, `socks5://`, no path); supports `${VAR}`, and an unresolved reference, an invalid scheme or host is a startup error instead of a silent direct connection. May carry credentials, so `suga config get/list` shows it masked. A protected key |
| `network.proxy.sites` | `[]` | Allowlist of hosts that use the proxy; the rest connect directly. Entries: an exact `host`, a suffix `.example.com` (the domain and its subdomains), `host:port`, or `*` (all); an empty list proxies nothing |

`tools.web_fetch.proxy` is the older proxy of `web_fetch` only and applies only when `network.proxy.url` is empty.

## Other top-level keys

| Key | Default | Meaning |
|---|---|---|
| `workspace` | `""` (current working directory) | Workspace root of the file and shell tools |
| `language` | `auto` | Interface language: `auto`, `zh` or `en` (aliases such as `en_US` are normalized); `SUGA_LANGUAGE` takes precedence; see the Language section above |
| `rules.file` | `AGENTS.md` | Name of the project rules file read at each directory level (a file name only, no path), e.g. `CLAUDE.md`; `$SUGA_HOME/AGENTS.md` is always read |
| `max_steps` | `240` (run) | Old global step cap; used as the fallback for chat/run when no mode-specific value is set. `SUGA_MAX_STEPS` can still override it; run can also use `run --max-steps N` |
| `chat.max_steps` | `1000` | Maximum ReAct loop steps for one chat round; can be overridden by `SUGA_CHAT_MAX_STEPS`, then by the global `SUGA_MAX_STEPS` |
| `run.max_steps` | `240` | Maximum ReAct loop steps for one run round; can be overridden by `SUGA_RUN_MAX_STEPS`, `SUGA_MAX_STEPS` and `run --max-steps N` |
| `serpapi_key` | `""` | When configured, `web_search` is registered (supports `${VAR}`) |
| `run.deadline_env` | `""` (off) | Name of an environment variable whose value is this run's deadline (RFC3339). A gofer deadline job injects `GOFER_JOB_DEADLINE`, so configure that; before each model request the current time, the deadline and the remaining time are temporarily appended to the end of the messages (remaining <10% or <5 minutes asks to wrap up soon; past the deadline it says time is up). Not written to the database and not part of the stable prefix; a missing variable or a parse failure is not an error, only a debug log. Applies to `run`, `chat`, ACP and sub-agents alike |
| `transcripts` | on | Session transcripts are written to `$SUGA_HOME/transcripts`; `false` or `"off"` turns them off (the value accepts a boolean or a string) |

## `chat.*` (terminal display, chat only)

| Key | Default | Meaning |
|---|---|---|
| `chat.agent_progress` | `summary` | Sub-agent progress display: `summary` summarizes the call count per description on the waiting status line and shows the elapsed time at the end; `full` shows every tool call; `off` shows no progress (the agent tool line and result are still shown) |
| `chat.spinner` | `true` | While waiting for model output show "思考中… Ns" (zh UI text; "thinking… Ns" in the English UI), cleared before body text/tool calls/approval questions; not shown during a turn while `chat.steering` is on (the input line is always present, to avoid fighting over the same line; tool-call lines, the answer and the input line itself still show that work is going on) |
| `chat.steering` | `true` | The input line stays usable while a turn is in progress: the prompt is `↳ `, Enter inserts the content into the current turn (delivered before the model's next request; if the model has already finished answering it becomes the next turn), Esc or one Ctrl-C aborts only this round (undelivered interjections return to the input line), two Ctrl-C within 3 seconds quit chat. Keys arrive as bytes and do not depend on the console's Ctrl-C event, so it works in ConPTY (Zed, Windows Terminal) too; effective only when the input is a terminal; when off, cooked mode is restored during turns, and `Ctrl-C` is SIGINT and exits at once |
| `chat.highlight_input` | `true` | The line submitted at the prompt (including pasted multi-line input) and externally delivered messages (`suga send`, Stop hook replies, task notifications) get a low-saturation background over the whole line, to tell them from model answers; the two have different background colors |
| `chat.notify` | `auto` | Notification when a long turn ends or an approval is waiting: `auto` (OSC 9 in Windows Terminal, BEL otherwise), `bell`, `osc9`, `off` |
| `chat.notify_after` | `60s` | Notify when a turn ends after reaching this duration |
| `chat.terminal_title` | `true` | Set the terminal window/tab title to `suga · <short name> · <session title>` (the session title is the existing one when resuming, for a new session the first message, cut to 30 characters): on start the terminal's original title is saved first (`ESC[22;0t`), on exit it is cleared and restored (`ESC[23;0t`; clearing is the fallback for terminals without a title stack). Control characters in the title (including ESC/BEL/C1) are stripped to avoid escape-sequence injection |
| `chat.status_metrics` | `true` | At the end of a turn, one more gray persistent metrics line under the status line: `cache 82% · ctx 41% · 折叠余量 37% · 后台 2` (zh UI text; the English UI prints "fold headroom 37% · bg 2"; this turn's cache hit rate = cache read / input tokens; the fraction of the context window used by the last request; the fraction left before folding (the segment threshold) triggers; the number of running background tasks). Items without data are not shown, and with no data at all the whole line does not appear; `false` / `"off"` turns it off |
| `chat.thinking_preview` | `true` | While the model is thinking, the waiting line shows the newest part of its thinking text after the token count (`⠋ 思考中… 12s · 850 tokens · …latest thinking`), on one line, cut to the terminal width, never written to the scrollback and cleared when the answer, a tool call or the end of the turn arrives; thinking tokens are counted either way (estimate until provider usage arrives). `false` / `"off"` shows the token count only; no text without a known terminal width |
| `chat.history` | `true` | Local chat input history is saved in `$SUGA_HOME/history.jsonl`; only keyboard input is recorded and it is redacted first (`!` local commands are recorded too, delivered messages are not) |
| `chat.history_size` | `1000` | Maximum number of input history entries saved (counted over the whole history.jsonl; after filtering by project the entries available to the current project may be fewer) |
| `chat.history_scope` | `session` | Which entries Up/Down navigation takes: `session` (default) takes only the current session's input, Ctrl-R still searches the whole project, and old records without a session field enter only Ctrl-R; `project` makes both Up/Down and Ctrl-R take only the current project's (the project is the git repository root of the start directory, or the start directory when there is no git; starting in a subdirectory counts as the same project, and both comparison and recording use the repository root); `all` restores the old behavior (current project first, then continue through other projects). The start directory stored in old records is lifted to the repository root by the same rule before comparing, so the history file needs no migration |
| `chat.diff` | `true` | File change preview; `false` turns it off (`/diff` / `/diff N` shows the full change) |
| `chat.diff_lines` | `20` | Maximum lines shown in the change preview (beyond that it suggests `/diff` to see everything) |
| `chat.code_highlight` | `true` | Code blocks are colored line by line by the fence language (four classes: comments, strings, numbers, keywords; 16-color ANSI); with `false`, an unknown language, a non-terminal or `NO_COLOR` they are shown as is |
| `chat.code_max_lines` | `40` | Maximum lines shown for one code block; the rest is folded with the hint `… 还有 N 行（/code 查看全部）` (the zh text of "… N more lines (/code shows all)"); `0` does not fold |
| `chat.theme` | `auto` | Palette used for Markdown and code coloring in chat: `auto` judges by the background color in the last segment of the environment variable `COLORFGBG` (`7` or `15` means a light background → light, anything else or unset → dark), `dark`/`light` set it directly; the environment variable `SUGA_THEME` (dark/light) takes precedence over the config, and an invalid config value is a startup error |
| `chat.colors` | see below | Colors of chat's own lines (tool calls, tool results, plans, hints): `style` is `symbol` (color only the marker) / `name` (default, marker and tool name) / `line` (the whole line), `mode` is `auto`/`ansi`/`256`/`truecolor`/`off`; every other key is one color: `read` (file_read/file_grep/... read class), `write` (file_write/file_edit/file_remove), `shell` (shell_exec), `net` (web_fetch/web_search), `agent`, `meta` (session/memory/skill/plan), `ok` (the `⎿ ok:` label), `error` (failed results), `dim` (arguments and hints). Color notation: 16-color names (`blue`, `bright-cyan`, `purple`, `gray`), `256:NNN`, `#rrggbb`, `default` (the terminal's own foreground). Each tool family also has a fixed symbol (`▸` read, `✎` write, `$` command, `⇄` network, `◆` sub-agent, `✦` session/plan), and with `NO_COLOR` or `mode: off` the symbols are what tell them apart. An unknown key, unknown color or invalid style/mode is a startup error, the original color is not silently kept |
| `chat.ask_outside_dirs` | `true` | When a file tool goes outside the workspace, read-only roots and added directories, ask `[r] 只读 [w] 读写 [n] 拒绝` (zh text of `[r] Read-only [w] Read-write [n] Deny`) and, once granted, write the directory into the session; when off, an out-of-bounds call is refused directly |
| `chat.win32_input_mode` | `auto` | Native `Ctrl+Enter` newline under Windows Terminal: `auto` requests win32-input-mode (`ESC[?9001h`) only when `WT_SESSION` exists, `on` always requests it, `off` disables it (`Ctrl+J`/`Alt+Enter` still insert a newline). `ESC[?9001l` is restored when leaving line editing, on Ctrl-C, on exiting chat and around `!` local commands; when the terminal does not recognize the sequence, keys are still parsed from their original bytes |
| `chat.markdown` | `true` | Render the model's Markdown in the terminal; `false` / `"off"` shows the exact model text |
| `chat.paste_max_lines` | `6` (≥1) | A bracketed paste with more lines than this is written to a temporary workspace file and the model receives its path |
| `chat.paste_max_chars` | `1280` (≥1) | Same for a paste with more Unicode characters than this |
| `chat.undo_confirm` | `true` | `/undo` asks for confirmation before it changes files; `false` / `"off"` skips the question |

The switch keys in the table above (`chat.markdown`, `chat.spinner`, `chat.steering`, `chat.highlight_input`, `chat.terminal_title`, `chat.status_metrics`, `chat.thinking_preview`, `chat.history`, `chat.diff`, `chat.ask_outside_dirs`, `chat.code_highlight`) all accept a boolean or a string (`"off"` / `"false"` turns off). `chat.agent_progress` is not a switch and accepts only `summary`, `full`, `off`; `chat.notify` accepts `auto`, `bell`, `osc9`, `off`, and `chat.win32_input_mode` accepts `auto`, `on`, `off`. `chat.markdown`, `chat.spinner`, `chat.highlight_input`, `chat.terminal_title`, `chat.status_metrics` and `chat.code_highlight` take effect only on a color terminal: with a non-terminal, redirected output or `NO_COLOR` the text is shown as is, with no escape added. `chat.steering` only requires the input to be a terminal.

## `tools.*`

| Key | Default | Meaning / scope |
|---|---|---|
| `tools.allow_write` | `false` | **chat only**: enables the file-writing and command tools. `run` needs `--allow-write`; ACP follows the session mode; `--read-only` takes precedence |
| `tools.approval` | `ask` | **chat only**: with `ask`, every non-read-only, non-MCP tool call is asked about in the terminal first; `auto` does not ask. Without a terminal, tools that need confirmation are refused |
| `tools.approval_rules.enabled` | `true` | Enables the unified rule judgement; `false` falls back to the old approval path |
| `tools.approval_rules.always_prefix_tokens` | `2` (≥1) | Number of prefix tokens chat's `a`/`always` saves for a safe shell command |
| `tools.approval_rules.persist_ask` | `true` | Whether to ask about writing back to the user-level/project-level rule file after chat's `a`/`d` |
| `tools.approval_rules.project_trust` | `{}` | Absolute workspace path to the SHA-256 of the rule file; allow entries of an untrusted project are ignored |
| `tools.ask_on_external_origin` | `true` | External-origin screen: a write/execute call whose arguments carry 40 or more bytes copied verbatim from this session's web, search, MCP or external-memory results is stopped even with `tools.approval: auto`; chat asks once, run / ACP / sub-agents refuse (see `references/tools.md`). `false` turns the screen off |
| `tools.origin_judge.enabled` | `true` | Lets a judge model decide a call the external-origin screen stopped, before anyone is asked: `allow` runs it (rules and ordinary approval still apply), `deny` refuses it, `ask` (or no verdict: error, timeout, unparsable reply) falls back to the plain screen (chat asks, elsewhere refused). The model is `models.decision` first, then `models.judge` → compact model → main model; every hit is judged on its own (verdicts are not cached). `false` keeps the plain screen. A protected key: changeable only with `suga config set` from a terminal outside suga |
| `tools.origin_judge.timeout` | `45s` | Budget of one judgement (a positive Go duration; a non-positive or invalid value is a startup error). The decision model has its own short timeout inside it; when the budget runs out there is no further fallback. A protected key |
| `tools.deferred` | `auto` | Deferred loading of MCP tool schemas: `auto` (deferred when the schemas exceed about 10% of the context window), `always`, `never`; deferred tools are fetched back with `tool_search`. `never` also turns off native deferral |
| `tools.deferred_native` | `never` | On-demand loading of built-in tools: `auto` (the 9 low-frequency tools: `agent`, `file_symbols`, `memory`, `recall`, `session_search`, `session_message`, `skill`, `suga_manifest`, `web_fetch`), `never`, or a list of built-in tool names. The names in the list must be built-in tools; `tool_search`, hidden aliases and host tools are not allowed in the list |
| `tools.deferred_apply` | `segment` | When a loaded tool enters the tool table (native only; MCP stays immediately in the table): `segment` (enters the table only on a segment change; within the segment the resident `tool_call {name, arguments}` calls a loaded tool), `immediate` (enters the table on load; each load invalidates the prefix cache once) |
| `tools.preferred` | `[]` | List of preferred-tool declarations: each entry has `name`, `kind` (the executable name for `command`, or the `mcp.servers` id for `mcp`) and `when` (the applicable scenario). Available entries are written into the environment description, missing ones are not listed; `command` entries are listed only in a writable session in which `shell_exec` is registered; `mcp` entries are not deferred but not auto-allowed either (see "Preferred tools" in references/tools.md) |
| `tools.session_message.enabled` | `true` | Whether to offer the model `session_message` (lists and sends messages to other chat sessions under the same `SUGA_HOME`; a protected key); `SUGA_SESSION_MESSAGE=off` turns it off for a process tree |
| `tools.session_message.max_hops` | `3` | Depth limit of automatic replies between two sessions: a received message no longer starts a turn by itself at this depth (a protected key) |
| `tools.session_message.in_gofer_jobs` | `false` | **gofer jobs only** (the process environment has `GOFER_JOB_ID`): whether `session_message` is still offered to the model. A job only runs `suga run` and registers no local message endpoint (only chat registers one), so a message sent to chat cannot come back, hence it is not offered by default. To offer it inside a job set `true` explicitly; `tools.session_message.enabled: false` or `SUGA_SESSION_MESSAGE=off` remains the global off and takes precedence (not offered even with `in_gofer_jobs: true`), and conversely `SUGA_SESSION_MESSAGE` cannot override it. When not offered, a model call gets a refusal message explaining why |
| `tools.snapshots.enabled` | `true` | Whether to save a pre-write snapshot for `file_write`, `file_edit`, `file_remove`; turning it off only stops new snapshots and does not delete existing snapshots or commands |
| `tools.snapshots.max_file_bytes` | `16777216` (16 MiB) | Cap of the pre-write content kept per call; beyond it the write goes ahead as usual but is marked unrecoverable |
| `tools.snapshots.max_session_bytes` | `268435456` (256 MiB) | Cap of snapshot content for one session |
| `tools.snapshots.max_global_bytes` | `1073741824` (1 GiB) | Global cap of snapshot content under `$SUGA_HOME/sessions` |
| `tools.snapshots.keep_turns` | `20` | Number of completed checkpoint turns kept; open/incomplete turns are not cleaned up by count |
| `tools.snapshots.keep_days` | `7` | Maximum days a completed checkpoint is kept |
| `tools.snapshots.on_error` | `deny` | `deny` refuses before file I/O when snapshot storage, cleanup or state is uncertain; `continue` allows the write but marks it unrecoverable |
| `tools.max_output_bytes` | `8000` | Cap of one tool result inlined into the session; beyond it the redacted original is stored in `$SUGA_HOME/sessions/<id>/outputs/` and the session keeps only the ref plus 2000 bytes each of head and tail |
| `tools.max_spill_bytes` | `1048576` (1 MiB) | Cap of the raw output of one tool call (including MCP) |
| `tools.spill.max_bytes` | `1073741824` (1 GiB) | Logical byte quota of `$SUGA_HOME/sessions/**/outputs` (`.gz` counted by pre-compression bytes); beyond it a new spill returns an error and keeps only head and tail, and old outputs are **not** deleted automatically; `0` sets no quota |
| `tools.spill.max_age` | `90d` | Age at which an output becomes evictable (only a report/gc candidate; files are not deleted on the write path) |
| `tools.spill.compress_after` | `7d` | `suga data compress-spill` compresses `.txt` files whose mtime is older than this and whose session is inactive (writes `.txt.gz.tmp` first, renames after verifying decompression, finally deletes the `.txt`; the ref is unchanged) |
| `tools.spill.compression` | `gzip` | `off` disables compression; the reading side always supports `.txt`/`.txt.gz` |
| `tools.spill.on_quota` | `refuse` | Refuse to write new output when over quota (only `refuse` is supported) |
| `tools.spill.keep_days` | `0` | Additional eviction rule by days; `0` uses only `max_age` |
| `tools.parallel_reads` | `true` | Several local read calls (file_read/list/grep/find) in the same reply run concurrently |
| `tools.remove.trash_max_bytes` | `256MB` | Byte cap for one `file_remove` move into the trash (`KB`/`MB`/`GB` suffix or a byte count; `0`/`off` means no limit). Beyond it the item does not go into the trash; instead the user is asked directly "永久删除？不可撤销 [y/N]" (zh text of "Delete permanently? Irreversible [y/N]"; also asked under `tools.approval: auto` and `trust`; background workers go through `task approve`), `y` deletes permanently (`/undo` shows it was permanently deleted, trace records `remove_permanent=confirmed`), `n`/timeout refuses; for `run`, ACP, the SDK's Approver and when approval is off altogether it is always refused, and the result states the size and the cap and suggests splitting it smaller |
| `tools.remove.trash_max_total` | `2GB` | Cap of the total trash size (`0`/`off` means no limit). After each move in, if exceeded, entries are evicted from oldest to newest by deletion time (the one just moved in is not evicted); `/undo` for an evicted entry reports "回收区条目已过期或不存在" (zh text of "trash entry expired or does not exist") |
| `tools.read_page_bytes` | `32768` | Bytes per page of `file_read` (it paginates itself and is not limited by `max_output_bytes`) |
| `tools.minimize_output` | `true` | Tidy shell results before they enter the context (strip colors, fold repeated lines, trim test/build/git/grep output by the output rules); the original stays under a ref |
| `tools.loop_guard` | `true` | Loop-call detection: the key is "tool + normalized arguments + result digest (whether it errored and a hash of the result body)", and a changed result does not count as a repeat. When one turn has the same key 3 times in a row (R1) or 4 times in total (R2), or the same `shell_exec` command fails 3 times (R3; edits in between still count, while a successful `file_edit`/`file_write`/`file_remove` resets the R1/R2 counts, so rerunning after a fix is not a false alarm), a reminder is appended to the end of that result (change approach or stop and explain why), trace records a `loop_guard` event (`rule` is `R1`/`R2`/`R3`) and chat shows one gray hint line; the same group is reminded at most 2 times per turn (`update_plan`/`session_message`/`agent` are not counted) |
| `agents.nudge` | `on` | Finish-line check (applies to the main agent's turns): `on`/`off`. After a turn ends normally, rules of several kinds judge whether it stopped early: `unverified_write`: a change was not verified (after the last successful `file_edit`/`file_write`/`file_remove` of a non-ignored file in this turn — documents such as `*.md`, `*.txt`, `docs/**` are ignored by default — there is no call of a check tool whose command matches the rule's `check_command`); `plan_open`: the session plan still has pending/in_progress items; `promise`: the turn ends promising to continue yet stops (the last message has no tool call, and the last ~300 characters match a promise phrase; ending with a question does not count). The rules can be adjusted with `nudge-rules.yaml` (see "Finish-line check rules" below). `run` injects a `[收工检查]` (finish-line check) turn to push back (limited per kind: promise at most 2 times, `unverified_write` and `plan_open` together at most 1 time, and with `--verify` these two kinds are skipped), `chat` by default shows only one gray hint line (with a `/go` hint; `/go` pushes back once, and `/nudge auto` pushes back automatically on a turn chain started from the keyboard), ACP only writes trace (the `nudge` event carries the rule name and kind). Not checked when the turn errored/yielded/was cancelled/is wrapping up |
| `agents.nudge_judge` | `on` | Mid-stop judge (the chat `/go` chain also asks it when neither the rules nor this chain's plan have anything to push, not subject to the promise quota): `on`/`off`, effective only while `agents.nudge` is on, validated on write. When the rules have no evidence to push, `run` and chat's auto mode let a small model judge whether a turn that "ends with a statement, had successful tool calls in this turn, and does not end with a question" is unfinished, and only `continue` pushes back (kind `stall`, sharing the 2 per run with promise, and `--verify` does not skip it); a timeout (fixed 20 seconds), an error or a wrong format does not push back; hint mode and ACP do not judge. The judge model: `models.judge`, else `models.compact`, else the main model (with `low` reasoning effort); a redacted request (≤2 KiB), the last ~600 characters of the reply, the number of tool calls and the tool names and outcomes of the last 5 are sent to its provider; usage is written to the trace's `nudge`/`judge` events and is not counted against the session budget. Writing `stall-judge` in `nudge-rules.yaml` has no effect. In chat, while `chat.steering` is on, Esc/a single Ctrl-C cancels the judge; when it is off a single Ctrl-C quits chat |
| `agents.nudge_chat` | `hint` | Finish-line check mode when chat starts: `hint` (hint only) / `auto` (push back automatically on a turn chain started from the keyboard, with the same cap as `run`); validated on write, an invalid value is rejected. Turn the check off with `agents.nudge off`; switch temporarily within a session with `/nudge` |
| `tools.shell` | `""` (Windows: pwsh first, else powershell; others: sh) | Shell used by `shell_exec` (command name or path) |
| `tools.interpreters` | auto-detected | Script interpreters on PATH are detected at startup (default candidates `python3`, `python`, `node`): detected once per process and cached (`--version`, 2-second timeout); hits are written into the environment section (writable mode) with a hint to prefer writing scripts and running them. `false` (or `off`) turns it off; a list of names or absolute paths is also accepted, e.g. `[python, C:\Python312\python.exe]` (absolute paths are only checked with `--version`, as you chose). On Windows, auto-detection skips the Store aliases under `%LOCALAPPDATA%\Microsoft\WindowsApps` (running them only jumps to the Store or prints no version), while the Store package's own install directory (`C:\Program Files\WindowsApps\...`) is not affected |
| `tools.shell_timeout_max` | `600` | Upper bound in seconds of one foreground `shell_exec` `timeout` (default per call 120) |
| `tools.task_timeout_max` | `3600` | Hard cap in seconds of a background `shell_exec` task; cannot be smaller than `tools.shell_timeout_max` |
| `tools.shell_background_after` | `120s` | A foreground `shell_exec` that runs longer than `tools.shell_background_after` becomes a background task; the foreground hard cap is `tools.shell_timeout_max` and the background hard cap is `tools.task_timeout_max`. |
| `tools.shell_limits.memory` | `6GiB` | Memory cap of one `shell_exec` and its whole process tree (`2GiB`, `512MiB` or a byte count); `0`/`off` means no limit. On Windows it is the Job Object's per-process and whole-tree commit limit, on Unix `RLIMIT_DATA` |
| `tools.shell_limits.processes` | `256` | Number of processes the process tree may have at the same time (Windows `ActiveProcessLimit`); `0` means no limit. On Unix it is `RLIMIT_NPROC`, counted per user, and suga uses "the current user's process count + this value"; it has no effect on Unix without `/proc` |
| `tools.shell_limits.cpu_time` | no limit | Per-process CPU time cap (e.g. `10m` or seconds, Windows `PerProcessUserTimeLimit`, Unix `RLIMIT_CPU`); `0` means no limit. On Unix a process killed by it usually leaves no output trace, and the result may only have the exit code (see `references/tools.md`) |
| `tools.shell_limits.off` | `false` | With `true` all three items above are turned off and commands have no resource limits (see the resource limits section of `references/tools.md` for details; this is not a sandbox) |
| `tools.dependency_roots` | `true` | Automatically recognize read-only directories outside the workspace (Go module cache, `GOROOT/src`, Rust crate sources) |
| `tools.standards_roots` | `true` | Automatically recognize the idev-std release directory (`IDEV_STD_RELEASES_ROOT` / `INHERE_DEV_STANDARDS_ROOT`) and the `tmp/idev-std` load-output directory of the bound workspace; `false` turns it off |
| `tools.read_roots` | `[]` | List of extra read-only directories (absolute paths, `~` supported). Affects only file_read/list/grep/find. To affect only one session use `--add-dir <dir>` or `SUGA_ADD_DIRS` (`:rw` for writable) |
| `tools.skill_roots` | `true` | Treat the skill directories outside the workspace (`$SUGA_HOME/skills`, `~/.agents/skills`) as read-only roots so a skill's references can be read without an approval question. A protected key |
| `tools.read_deny` | `[]` | Extra file patterns no read tool ever returns (absolute, starting with `**/`, `~` or `$SUGA_HOME`; a leading `!` makes an exception, the last match wins); a malformed pattern is a startup error. A protected key |
| `tools.read_deny_defaults` | `true` | Enables the built-in deny list (`**/.env` except `.env.example`/`.sample`/`.template`, `~/.ssh/**`, `~/.aws/credentials`, `~/.gnupg/**`, `~/.netrc`, `~/.docker/config.json`, `~/.git-credentials`, `~/.config/gh/hosts.yml`, `~/.kube/config`, `~/.npmrc`, `~/.pypirc`, `$SUGA_HOME/.env`). A protected key |
| `tools.protect_changed_files` | `true` | `file_write` / `file_edit` refuse to overwrite a file that was changed on disk since the tools last read or wrote it. A protected key |
| `tools.disabled` | `[]` | Tool names the runtime does not offer to the model at all (not registered, so absent from the tool list, `tool_search` and the manifest); a single name string is accepted like a one-element list. A protected key |
| `tools.web_fetch.allow_private` | `false` | Allow `web_fetch` to access private-network/local addresses |
| `tools.web_fetch.proxy` | `""` | Proxy of `web_fetch` (`http://`, `https://`, `socks5://`); affects only web_fetch, not model requests |
| `tools.web_fetch.user_agent` | `""` | User-Agent sent by `web_fetch`; empty = `suga-web-fetch/1.0`, can be changed to a browser UA, e.g. `Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36` |
| `tools.auto_allow` | `[]` | MCP allow list (normal runs), entries `server/toolglob` (a bare `toolglob` is also accepted and matches any server) |
| `tools.read_only_allow` | `[]` | The **only** allow list used with `--read-only`; entries must be written as `server/toolglob` |

### Approval rule files

The rule bodies do not go into `config.yaml`; they are read from `$SUGA_HOME/approval-rules.yaml` and `<workspace>/.suga/approval-rules.yaml` respectively; `tools.approval_rules.*` (`enabled`, `always_prefix_tokens`, `persist_ask`, `project_trust`) are its settings, see the `tools.*` table in this document. The full field table of an entry (`tool`/`command`/`path`/`action`/`modes`), the matching and fail-closed semantics, the trust gate for project allow entries and complete examples are in the approval section of `references/rules.md` — do not maintain a copy here. When chat's `a`/`d` creates a session rule, `u` writes a user-level rule and `p` writes a project-level deny; ACP's `allow_always`/`reject_always` are kept only in the current process state. After writing, check with `suga inspect rules approval` and the Approval rules section of `suga inspect manifest` (path, number of effective entries, hash/trust and the reason for ignoring); `suga inspect trace <session> --json` shows `approval_rule_persist`. `enabled: false` can fall back to the old path.

Output rules: the built-in rules are split into files by language/tool (`suga inspect rules output --builtin` prints each original) → `$SUGA_HOME/output-rules.yaml` → `<workspace>/.suga/output-rules.yaml` (same name replaces, a new name is appended, `enabled: false` turns it off). Capability overview: drop lines, fold noise, rewrite by regex (`replace`), merge by capture key (`group_by`), keep the first and last N lines (`head`/`tail`); you can set a lower processing threshold for yourself with `min_bytes`/`min_saving` (by default under 600 bytes is left alone, and it is given up if it saves less than 20%); the tidied result is handed to the model only if it is shorter than the original and reaches the saving threshold. **The full field table (including `match_output`, `block`, `count`/`sum`, `fold`, `summary`) and the execution order are in the output tidying section of `references/rules.md`**; after changing, check with `suga inspect rules output` or the `Output rules` section of `suga inspect manifest` (effective rules and their source layer; skipped files are listed in `output_rule_skips`).

Finish-line check rules: built-in rules (`promise-zh`, `promise-en`: phrases at the end of an answer promising to continue; `unverified-write`: a change was not verified; `plan-open`: the session plan still has unfinished items) → `$SUGA_HOME/nudge-rules.yaml` → `<workspace>/.suga/nudge-rules.yaml` (same name replaces the whole rule, a new name is appended, `enabled: false` turns it off; when the config omits kind, the kind of the built-in rule of the same name is kept). There are exactly three kinds (`promise` / `unverified_write` / `plan_open`); the config can only tune parameters, add phrases and toggle, not write arbitrary logic; **the field table (`patterns`/`write_tools`/`check_tools`/`check_command`) and complete examples are in the finish-line check section of `references/rules.md`**. A bad regex, an unknown kind, a new rule missing kind or a parse failure is reported with the file path and rule name, and the whole file is skipped — after changing, check with `suga inspect rules nudge` (effective rules are listed by name, kind and source layer, and a bad file appears under skipped).

## `store.*`

| Setting | Default | Description |
|---|---|---|
| `store.body_inline_bytes` | `1024` | When a tool result body exceeds this many bytes it is moved out of the database and written to `$SUGA_HOME/sessions/<id>/bodies.jsonl` (a database renamed before v0.40 still uses `tools.jsonl`); the database keeps only metadata, a short preview and the file offset, and reads fetch it back transparently; `0` keeps everything in the database. The old name `store.tool_body_inline_bytes` was removed in v0.41.0: when loading the config it warns once and ignores the key (not an error; old config files still start normally). Before rolling back to an old version run `suga data bodies --undo` |

## `gc.*`
| Setting | Default | Description |
|---|---|---|
| `gc.retention.interactive` | `180d` | Retention period of `suga data gc --retention` for interactive sessions: created by chat, resumed by chat (`used_interactively`), and historical sessions without `meta.origin`. `0` means this class is not cleaned |
| `gc.retention.noninteractive` | `30d` | Same as above, for sessions created by non-interactive entry points (`meta.origin` is `run`, `acp`, `agent`, `sdk`). `0` means this class is not cleaned |

Durations accept days (`180d`, `30d`), Go durations (`4320h`) or seconds. `suga data gc --retention` only reports by default (per class the number of sessions, number of entries and estimated bytes) and deletes only with `--apply`; active sessions, run registrations, locked sessions and pinned sessions are always skipped, and the deletion itself does not VACUUM (run `suga data vacuum` to reclaim disk space). If a host needs to keep SDK sessions long term, use `Engine.Pin`.

## `mcp.*`

| Key | Default | Meaning |
|---|---|---|
| `mcp.servers` | `[]` | Default MCP server list; each entry has `id`, `command`, `args`, `env` (stdio) or `id`, `url`, `headers`, `transport` (streamable_http) |
| `mcp.startup_timeout_sec` | `30` | Timeout (seconds) of one server's initialize + tools/list discovery, so a slow server cannot extend the startup of the others |
| `mcp.call_timeout_sec` | `120` | Timeout of one MCP tool call (seconds) |

On the command line `--mcp-config <Claude-style JSON>` can also attach servers temporarily (repeatable; stdio entries use `command`/`args`/`env`, Streamable HTTP entries use `type` (`http` or `streamable_http`, or omitted with a `url`) plus `url`/`headers`, and both may share one file; `${VAR}` in headers expands from the environment or `$SUGA_HOME/.env`). MCP subprocesses inherit the startup environment, but `*_API_KEY` / `*_AUTH_TOKEN` and the LLM key variables suga reads are stripped.

## `skills.*`

| Key | Default | Meaning |
|---|---|---|
| `skills.list_max` | `15` | Maximum number of skills listed with descriptions; beyond it only workspace skills are listed (with descriptions) and the rest by name only (names total at most 3000 bytes) |
| `skills.always_load` | `[]` | List of skill names whose body enters the prompt every time (equivalent to `metadata: {always_load: true}` in SKILL.md), at most 8000 bytes per body |

Scan root order: `<workspace>/.agents/skills`, `<workspace>/skills` → `$SUGA_HOME/skills` → `~/.agents/skills`; for the same name the first one wins.

## `agents.*` (sub-agents)

| Key | Default | Meaning |
|---|---|---|
| `agents.enabled` | `true` | Whether to register the `agent` tool |
| `agents.worker` | `true` | Whether sub-agents may write files and run commands with `type: worker` (a protected key). Effective only in write mode (chat, ACP `default`, SDK `AllowWrite`); `--read-only` and `suga run` have no worker; with `false`, `worker` no longer appears in the `agent` `type`, for chat, ACP and the SDK alike (see "worker" in `references/tools.md`) |
| `agents.model` | unset (the session's own model) | Model used by sub-agents, written like `model` (a bare id uses the main model's provider) |
| `agents.max_steps` | `30` | Step cap, after which wrapping up is requested (not affected by `SUGA_MAX_STEPS` / `run --max-steps`) |
| `agents.max_tokens` | `400000` | Cap of uncached input + output, after which wrapping up is requested |
| `agents.timeout` | `10m` | Soft time limit (followed by a 60-second grace period) |

## `tasks.*` (background tasks)

| Key | Default | Meaning |
|---|---|---|
| `tasks.max_running` | `4` | Number of tasks running at the same time per session |
| `tasks.max_duration` | `2h` | Longest run time of one task |
| `tasks.max_output_bytes` | `67108864` (64 MiB) | Cap of a task output file |
| `tasks.wake_on_exit` | `true` | While chat waits for input, notifications that a task ended or a watched result changed wake it up and start a turn |

## `memory.*`

| Key | Default | Meaning |
|---|---|---|
| `memory.write` | `auto` | `auto` lets the memory tool write; `off` makes the tool read-only as a whole |
| `memory.write_tainted` | `ask` | When a session that has read external content writes memory: `ask` (chat asks / ACP sends a permission request / run refuses), `judge` (chat only and not `trust`: the judge model `models.decision` first judges which memory should be added, writes directly when confident and asks otherwise; rewriting, deleting and copying external content behave like `ask`, as do the other entry points), `deny`, `allow` |
| `memory.taint_tools` | `[]` | Additional tools that mark the session as tainted (every result counts) |
| `memory.taint_on_spill` | `[shell_exec]` | Tools that taint the session only when the output is spilled to a file; an explicit empty list turns it off |
| `memory.user.trusted` | `false` | With `true`, memory get/search results of the user scope do not count as external origin (not recorded, do not taint the session). protected |
| `memory.project.trusted` | `[]` | List of trusted repository root directories (absolute paths, whole-root match). When the current repository root is in the list, get/search results of the project scope do not count as external origin. protected |
| `memory.user.backend` | `files` | `files` (`$SUGA_HOME/memory/user`) or `exec` |
| `memory.project.backend` | automatic (see below) | `files`, `gofer` or `exec` |
| `memory.<scope>.command` | none (required for `exec`) | External command, for `<scope>` = `user` and `project`. A protected key |
| `memory.<scope>.args` | `[]` | External command arguments (a list of strings). A protected key |
| `memory.<scope>.timeout_sec` | unset (10 seconds) | Timeout in seconds of one external command call (a positive integer) |

Selection order when `memory.project.backend` is unset: the repository root has `MEMORY.md` → `files` (repository mode, entries in `.suga/memory/<id>.md`, which can be committed with the project); otherwise the repository root has `.gofer/tracker` → `gofer`; otherwise `files` at `$SUGA_HOME/projects/<key>/memory` (`<key>` = repository directory name + a short path hash). `suga inspect manifest` shows the result and the reason. An embedding host can pin a session's project memory scope with `sugasdk.SessionOptions.ProjectMemoryKey`; when non-empty `$SUGA_HOME/projects/<key>/memory` is always used, and the repository, gofer and this config are not read.

### Trusted memory (`memory.user.trusted`, `memory.project.trusted`)

Untrusted by default: memory results read from the gofer / exec backend are marked as external origin, so the session is marked tainted, and when the model copies text from them into a write/execute call it must ask the human first (`tools.ask_on_external_origin`). Once they are registered as trusted, the memory results of those repositories (or of the user scope) are treated like the `files` backend: no external origin is recorded, the session is not tainted, and copying no longer asks.

- **Registration basis**: register the git root of the repository the session is in, taken from the result of `git rev-parse --show-toplevel` (case-insensitive on Windows); absolute paths, registered repository by repository. A parent directory does not cover nested repositories (only whole-root matching, no prefix matching), so for a multi-repository workspace on this machine each repository root must be registered separately.
- **Not effective for worktrees**: the git root of a git worktree (including a gofer `--worktree` job) is its own directory, and the registration of the main repository does not cover it.
- **`config set` replaces the list as a whole**: `suga config set memory.project.trusted '["/path/a", "/path/b"]'` replaces the whole block, so when appending write out the existing items too.
- **Check that it is in effect**: the memory section of `suga inspect manifest` (old alias `suga manifest`; add `--json` to see the field `trusted`) gives the actual judgement `trusted=true/false` for each scope; when the registered value does not match the git root (case, symlinks, short paths) it silently has no effect, and this output is the authority.
- **Rollback**: delete the key, or `memory.project.trusted: []`, `memory.user.trusted: false`, and the default external-origin judgement is immediately back; old versions ignore these two keys as unknown keys, and the behavior is likewise untrusted by default.
- **Risk**: after a trusted backend has been written with malicious instructions by another agent (or any party able to write to that backend), suga no longer has the external-origin protection, and copy-and-execute is left with only `tools.approval` and the approval rules; writing memory after reading trusted memory no longer asks for confirmation either. Mark only backends you write to yourself as trusted.
- **Exception**: when `memory` is listed in `memory.taint_tools` or `memory.taint_on_spill`, reading it taints the session as before (the external origin is still not recorded).

## `hooks.*` (chat only)

| Key | Default | Meaning |
|---|---|---|
| `hooks.command` | unset (not enabled) | Hook command, an argv list (not through a shell); the event JSON is written to stdin |
| `hooks.commands` | unset | List of extra hook entries, each with only `command` (argv, not through a shell) and an optional `timeout_ms` (defaults to `hooks.timeout_ms`, then to `3000`); effective together with `hooks.command` (with `hooks.command` unset and only this configured, hooks are enabled as well); they receive SessionStart, UserPromptSubmit, Stop, SessionEnd (Interrupt when a foreground Stop is interrupted), do not receive PreToolUse/PostToolUse and cannot wait; a protected key, `suga config set hooks.commands '[{command: [x], timeout_ms: 10000}]'` replaces the whole block |
| `hooks.timeout_ms` | `3000` | Timeout of ordinary events |
| `hooks.stop_args` | `[]` | Appended to the Stop event argv only; **must** be configured together with `stop_wait_sec`, otherwise Stop ends at `timeout_ms` |
| `hooks.stop_wait_sec` | unset | When set, Stop waits at most `stop_wait_sec+2` seconds |
| `hooks.stop_background` | `false` | Run Stop as a background task (typing, delivery and task wake-ups do not interrupt it); its timeout is then limited by `tasks.max_duration`, unless `stop_wait_sec` is set |
| `hooks.post_tool_use.tools` | `[]` (not sent) | Send PostToolUse only for tools matching these globs |
| `hooks.post_tool_use.name` | unset | When set, the tool name in the PostToolUse event is changed to it |
| `hooks.pre_tool_use.tools` | `[]` (not sent) | Send PreToolUse **before execution** only for tools matching these globs (it can refuse or rewrite the arguments) |
| `hooks.pre_tool_use.name` | unset | When set, the tool name in the PreToolUse event is changed to it |

Events: SessionStart, UserPromptSubmit, PreToolUse, PostToolUse, Stop, SessionEnd, Interrupt. Entries of `hooks.commands` take part only in SessionStart, UserPromptSubmit, Stop, SessionEnd and the Interrupt on interruption; PreToolUse/PostToolUse are sent only to `hooks.command`. Stop first runs the immediate entries in order; as soon as one returns block, the waiting entries are skipped, and the reasons of several blocks are joined with a blank line. `SUGA_HOOKS=off` turns everything off.

## `log.*` (process log)

| Key | Default | Meaning |
|---|---|---|
| `log.level` | `info` | Minimum level recorded: `debug`, `info`, `warn`, `error`; `debug` also writes records to stderr under `log.stderr: auto` |
| `log.file` | `$SUGA_HOME/logs/suga.log` | Log path; the file actually written has the date added before the extension, e.g. `suga-20261020.log` (all processes of the same day append to the same file). `off` turns the file log off |
| `log.stderr` | `auto` | `auto` also writes stderr only in debug (i.e. `SUGA_DEBUG` non-empty or `log.level: debug`); `always` always writes; `never` does not write (when the log file cannot be opened it still falls back to stderr, to avoid silence) |
| `log.max_size` | `10485760` (10MB) | After a single log file reaches this many bytes it is rotated and the current file is reopened |
| `log.keep` | `5` | Number of rotated files kept (cleaned by count, files modified within the last 30 seconds are left alone); `0` does not clean |
| `log.compress` | `false` | gzip-compress the old rotated files (`*.gz`) |

- Rotation uses `github.com/gookit/rotatefile`, in the by-size + `ModeCreate` mode: on rotation the current file is renamed to `<name>_<seq>.log` and `<name>.log` is reopened; the date in the file name lets processes of the same day naturally write the same file and switch files across days. Many processes (chat and the several run/ACP processes started by gofer) appending at the same time is normal: one record is one write, so lines do not interleave; when one process rotates, other processes still hold the old file handle and their lines keep landing in the rotated file (not lost), and on a write failure this process rebuilds the writer and retries once. Windows allows renaming only when all handles allow deletion (Go's `os.OpenFile` does not), so when several suga processes hold the log at the same time some rotations are skipped (the file keeps growing until one rename succeeds) and no lines are lost; when no process holds it for long (the common single chat) rotation works normally.
- A bad value (such as `log.level: loud`, `log.max_size: 10MB`) is a startup error that names the key.
- Log records live in `$SUGA_HOME/logs/` and do not enter the session database; records made while running a turn carry the `session_id` and `turn_id` attributes, so they can be aligned with `suga trace`.

## Onboarding, initialization and config commands

### `suga init`

For first-time configuration, run this first:

```bash
suga init
```

It creates, as needed, `$SUGA_HOME` (default `~/.suga`), a 0600 commented `config.yaml` and a 0600 `.env` containing only explanatory comments. The template has no `NAME=value` assignment at all; the user writes keys and private addresses into `.env` and references them in the YAML with `${NAME}`. An existing `config.yaml` or `.env` is never overwritten, and `.env` is not backed up.

`--force` applies only to `config.yaml` under home: it first creates a `.bak.<timestamp>` backup with a UTC timestamp and then writes the onboarding template; it still does not touch `.env`. With `SUGA_CONFIG` set, the config commands take that external file as the source, `init --force` refuses to overwrite (exit code 2), and a missing explicit config file is not silently rewritten into the home config. On Windows paths use the platform-native separator.

`version`, `--version`, `-V` and help commands do not initialize and do not create directories or files. `chat`, `run`, `acp`, `config`, `models` and the other commands that need configuration run the same safe-initialization gate before loading the config; the first-time notice goes to stderr, so it does not pollute `run --output-format stream-json` or the protocol stdout of ACP.

### `suga config`

The config commands only maintain the YAML config source and do not modify environment variables:

```text
suga config get <key>       # effective value and source; sensitive values masked
suga config set <key> <value>
suga config unset <key>
suga config list             # one line per key: `key = value  (source)`, in a stable order
suga config path             # home/config/.env/source
```

- `list` starts with `# config file: <path>` (plus `# env file: <path>` when a `.env` exists) and prints one line per key; the source (`config`, `default`, `env:NAME`; `config:<path>` for a value from another file) is at the end. Problems are marked with a `! ` prefix (colored on a terminal unless `NO_COLOR` is set) and counted by cause in a final `# problems: N` line (with `(M keys affected)` when one cause flags several keys); the exit code stays 0. A problem is a key in the file that suga does not know (free-form maps such as `headers`, `chat.colors` or `price` are not flagged), a value that fails to read or validate (the error replaces the value; the same error is printed once), or a legacy section such as `llm:`. `get` output is unchanged.

```
# config file: /home/me/.suga/config.yaml
  agents.timeout = 10m0s  (default)
  model = openai/env  (env:SUGA_MODEL)
  providers.openai.api_key = <set>  (config)
! bogus_key = unknown key (not read by suga)
# problems: 1
```

- `get` honors the existing precedence of defaults, config file and environment variables; when `SUGA_MODEL` overrides `model` the source `env:SUGA_MODEL` is shown.
- `set`/`unset` accept only writable keys in the registry and validate type and semantics with the existing typed reader; writing `api_key`, token, password, secret and similar secret keys into the YAML is refused. Change `.env` instead, and do not put secrets on the command line or in the config file.
- String-list keys (such as `tools.auto_allow`, `fallback_models`, `tools.read_roots`) have two ways to write the value, with the same result written to the file (a block-style YAML list):
  - Comma separated: `suga config set tools.auto_allow 'a/b, c/*'` (spaces around each item are trimmed, an empty item is an error);
  - YAML inline list: `suga config set tools.auto_allow '["a/b", "c/*"]'`, suited to copying a list straight from `config.yaml`; every item must be a string (`[1]`, `[[a/b]]`, `[""]` are all errors), and items with spaces need quotes.
  A value starting with `[` is parsed as a YAML list; a parse failure or a non-string item exits with 2 and writes no file.
- The YAML AST write-back changes only the target node and keeps comments, key order, inline comments and the original line breaks; each `set`/`unset` keeps only the latest `<config>.bak`, and on failure the original file stays unchanged.
- When `SUGA_CONFIG` exists, `get`/`set`/`unset`/`list` use the explicit file; `path` always shows home, the actual config, `.env` and `source`. Config input/type/policy errors exit with 2, read or disk-write errors exit with 1.

### `suga models`

`models` is a fully offline local model projection:

```bash
suga models
suga models --json
```

It only reads the local config and lists the built-in provider namespaces, the configured models and the current/compact/fallback roles, and outputs the `switchable` scope shared with chat's `/model`. It does not construct a provider, start MCP or hooks, or request a remote model catalog; `suga inspect manifest` is still responsible for the full capability diagnosis, and chat's `/model` is still a session-level switch that does not write the config.

### Command exit codes and the manual alternative

Success is 0; ordinary filesystem failures of initialization and config read/write are 1; initialization protection, unknown keys, read-only/secret keys, and type or argument errors are 2. When the binary cannot be run, you can create a minimal config by hand following the repository's [onboarding.yaml](../../../config/onboarding.yaml) and then set the provider per [providers.md](providers.md); do not commit `.env` or real secrets.

## Environment variables

| Variable | Meaning |
|---|---|
| `SUGA_HOME` | Data and config root, default `~/.suga` (the session database `$SUGA_HOME/db/sessions.db` etc. are all under it) |
| `IDEV_STD_RELEASES_ROOT` | Release directory of idev-std; when it points to an existing directory it serves as a read-only root while `tools.standards_roots` is on |
| `INHERE_DEV_STANDARDS_ROOT` | Compatibility environment variable of `IDEV_STD_RELEASES_ROOT`, same effect |
| `SUGA_CONFIG` | Path of the single config file to use (replaces `$SUGA_HOME/config.yaml`) |
| `SUGA_MODEL` | Main model, `<provider>/<model>`; overridden by `--model`, overrides the config `model` |
| `SUGA_HOOKS` | `off` turns off chat hooks entirely |
| `SUGA_APPEND_SYSTEM_PROMPT` | Default appended system prompt (the command line `--append-system-prompt` takes precedence; when non-empty it also overrides the one saved with the session) |
| `SUGA_DEBUG` | When non-empty turns on debug logging and **also writes stderr** (including the `DEBUG MODE ENABLED` line and the `log_file` path); by default, per the `log.*` config, only `$SUGA_HOME/logs/suga-<date>.log` is written and the terminal stays clean |
| `SUGA_PROVIDER` | **Removed**: a startup error if it still has a value, use `SUGA_MODEL=<provider>/<model>` instead |
| `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` / `DEEPSEEK_API_KEY` | Default key variables of the three built-in presets |
| `{VAR}` | The values of `api_key`, `base_url`, `headers` in the config support `${VAR}`, taken from the process environment or `$SUGA_HOME/.env` |

Do not put keys in command-line arguments (they are persisted in process lists and job request records); put them in `.env` or the process environment.

### Variables suga exports to child processes

The child processes a session runs (`shell_exec` and its background/watch tasks, chat's `!cmd`/`!!cmd` local commands, and the `hooks.command` and `hooks.commands` entries of chat hooks) get the current session information in their environment; the values are taken at each execution, so a `/model` switch, a sub-agent's session and several sessions in one ACP process each get the current one.

| Variable | Meaning |
|---|---|
| `SUGA_SESSION_ID` | Current session id (the same as used by `suga session list` and `suga inspect trace`; inside a sub-agent it is the sub-agent's own session id) |
| `SUGA_SESSION_NAME` | Short session name (the name registered in `$SUGA_HOME/run/`, such as `suga-k7`); not set when the session has no short name (run/ACP sessions usually have none) |
| `SUGA_TURN_ID` | Current turn id (the turn in which the tool call is); not set outside a turn (such as the `SessionStart` hook, chat local commands) |

- A variable of the same name already in the parent process is overwritten; one the parent process does not have (for example a session without a short name) is not inherited, so a nested suga does not read the outer session's value.
- `GOFER_SESSION_ID` is not set or modified by suga: it belongs to gofer and is passed through as is.
- Chat hooks additionally carry `session_id` in the JSON on stdin (format unchanged).

## Directory layout (under `$SUGA_HOME`)

| Path | Content |
|---|---|
| `config.yaml`, `.env` | Config and secrets |
| `db/sessions.db` | All sessions (a single SQLite database, WAL) |
| `sessions/<session-id>/outputs/` | Spilled large tool outputs (`recall` reads them with `out:<session>:<hex>`) |
| `sessions/<session-id>/tools.jsonl` | Tool result bodies moved out of the database (each line `seq` + sha256 + the original JSON; the database keeps only a stub and reads fetch it back transparently; always included in backups and deleted together when the session is deleted) |
| `sessions/<session-id>/snapshots/` | Sensitive pre-write snapshots of the file tools; kept per session, turn and call, and not entering the context, transcript or export |
| `memory/user/` | User-level memory (files backend) |
| `projects/<key>/memory/` | Project memory (files backend, non-repository mode) |
| `trash/` | Trash of `file_remove` (kept 7 days, `origin.json` records the origin; at process start expired entries are cleaned in the background and `.purge.lock` ensures only one process cleans at a time; `suga data usage` counts it, `suga data gc [--trash]` cleans it) |
| `run/` | chat process registration and locks (used by `suga ps`, `suga send`; the `name` in a process record is the short session name `<directory name>-xy`, such as `suga-k7`) |
| `skills/` | Released built-in skills and the user's own skills |
| `agents/` | Released built-in agent definitions (`architect`, `coder`, `reviewer`, `supervisor`; `.suga-builtin.json` records the hashes at release time) and the user's own definitions |
| `transcripts/` | chat session transcripts (`transcripts: false` turns them off) |
| `logs/suga-<YYYYMMDD>.log` | Process log (0600, append): the file name carries the date, it is rotated by `log.max_size`, and rotated files are kept per `log.keep`; by default only the file is written, in debug (`SUGA_DEBUG` or `log.level: debug`) stderr is written too, and `log.file: off` turns it off |
| `AGENTS.md` | User-level project rules (read in addition to the rules file of each level) |
| `output-rules.yaml` | User-level output tidying rules |
| `nudge-rules.yaml` | User-level finish-line check rules |

## Commands and common flags

```text
suga                      # equivalent to suga chat (interactive conversation)
suga chat [--resume <id>|--session-id <id>] [--model <p/m>] [--thinking <level>] [--add-dir <dir>[:ro|:rw]] [--agent <name|path.md>]
                          # when resuming from another directory: with a terminal it asks to choose one of three (switch to the original directory / current directory / cancel);
                          # without a terminal it fails by default, --allow-cwd-change continues in the current directory directly
suga run --prompt "..."   # single turn; [--allow-write] [--read-only] [--model] [--thinking]
suga -p "..."             # same as above: with no subcommand, having -p/--prompt in the options means run (e.g. suga --yolo -m x -p "...")
                          # [--session-id <id>] [--resume <id>] [--from <id>]
                          # [--output-format text|stream-json] [--mcp-config <file>]
                          # [--append-system-prompt <text>] [--clear-append-system-prompt]
                          # [--no-project-rules] [--injected] [--max-steps <N>] [--agent <name|path.md>]
                          # [--verify <command>] [--verify-rounds <N, 1-5>] [--verify-timeout <10m>]
                          # [--add-dir <absolute dir>[:ro|:rw]] (repeatable; SUGA_ADD_DIRS also works)
                          # [--allow-cwd-change] (continue in the current directory when the session's original directory differs from it)
suga acp                                      # serve over ACP stdio (for clients such as gofer)
suga agent ls [--json]                        # agent definitions: name, source, dispatchable or not, validation errors (built-in definitions are released first)
suga send --session <id|short name|prefix> --text <text>   # send text to a running chat (--wait waits until it really starts)
suga ps                                       # running chat processes (the second column is the short name)
suga session list [keyword] [-n 10] [--since 7d] [--cwd .] [--agents] [--origin <name>] [--json]
suga inspect trace <session> [--turn <id>] [--json] [--analyze] [--web]
suga session undo <session> --list [--json]
suga session undo <session> [--turn <id>|-n <count>] [--force] [--yes] [--json]
suga inspect stats [--session <id>] [--since 7d] [--json]
suga inspect export <session> [--redact] [-o <file>]
suga data gc --older-than 30d [--apply]
suga data gc --retention [--apply]
suga data gc [--trash [--older-than 7d]] [--apply]
suga data bodies [--status|--move|--undo|--check|--remove-files]
suga data vacuum
suga data usage [--json] [--top N]
suga inspect manifest [--json] [--model <p/m>] [--thinking <level>]
suga version
```

Commands inside chat: `/session` (session ID), `/compact` (start a new segment), `/quit` / `/exit` (quit). Exit codes: session does not exist `4`, interrupted `130`, otherwise `1`.

`suga session undo` does not depend on a provider, and the session argument accepts a full ID or a unique prefix. `--list` is read-only; destructive operations require `--yes` when stdin is not a terminal, and `--force` only overrides content conflicts. Exit codes: `0` fully restored or an idempotent no-op, `3` no snapshot / partially restored / unrecoverable files, `4` session does not exist, `5` session busy, `1` argument, cancellation or other errors. `--json` outputs the checkpoint list or the rollback result. Chat's `/checkpoints` and `/undo [N] [force]` accept only input typed at the local prompt; shell_exec is only listed and not rolled back, and a change of cwd or of a writable added directory makes old snapshots unrecoverable.

## Delivery check and output contract of `suga run`

- **Delivery check** (`run` only): `suga run --verify "go test ./..." --prompt "..."` runs this command in the session workspace (the same shell as `shell_exec`) after a turn ends normally; if it fails, a turn is injected to hand it back to the model to fix.
  - `--verify-rounds N` (default 2, 1–5) limits the number of fix rounds; `--verify-timeout D` (default 10m) limits one run, and a timeout counts as failure.
  - The command is supplied by the caller and does not go through approval; cancelling the run kills its process tree. Not checked when the turn failed, yielded or was cancelled.
  - Visibility: in text mode stderr gets one line `verify #1: go test ./... → exit 1 (12.3s)`, and if it never passes a tail summary follows (stdout is still the answer); stream-json gets an extra line `{"type":"verify",…}` and the result line an extra `"verify":{"passed":…,"rounds":…}`; trace has a `verify` event.
- **Output contract** (`run` only): `--output-schema <file|-|inline JSON>` requires the final answer to be a JSON value satisfying the caller's JSON Schema, otherwise it fails explicitly.
  - The schema is compiled before the session is created; a syntax error, a top level that is not object/boolean, more than 32 KiB, an external `$ref` or an unknown `$schema` are all usage errors (exit code 2, no session created).
  - The schema is placed only in the temporary context at the end of this request and is not stored in the session (resuming does not inherit it); the system prompt and tool schemas are unchanged.
  - The judgement is at the very end of the pipeline (turn → background tasks → finish-line check → `--verify` → contract); when unsatisfied, one correction turn carrying only the validation errors is injected.
  - Extraction order: the whole answer → code blocks (first `json`, then untagged, later ones preferred) → a balanced `{...}`/`[...]` in the text; the first one that satisfies wins; numbers are not rounded through float64.
  - `format` is only an annotation, assert with `pattern`/`enum`. When the contract fails stdout is still the answer (in text mode stderr gets an extra line `[output schema] ...`), exit code 6.
- **`run` exit codes**: `0` done (check passed or no `--verify` given), `1` turn failed, `2` usage error, `4` the resumed session does not exist, `5` `--verify` still fails after several rounds, `6` output contract not satisfied, `130` interrupted.
- **One-shot judgement `suga decide`**: `suga decide -q "Should this message be taken on?" --option accept=yes --option ignore=no --state-file msg.txt --json` lets the judge model pick one of the options, or score with `--score 1..5`; it outputs one line of JSON (the option or expected score, probability, path, elapsed time), creates no session and writes no database.
