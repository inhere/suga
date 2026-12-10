# Provider and model configuration details

A model is described by two parts: the "model reference" `<provider>/<model>` and the "provider definition" `providers.<id>`. The old `llm:` config section has been removed (its presence is a startup error). The full list of keys is in `references/config.md`; this page explains the values, the resolution rules and common gateway setups.

## Configuration structure

```yaml
model: deepseek/deepseek-chat

providers:
  deepseek:                      # built-in preset, only override the fields you want to change
    api_key: "${DEEPSEEK_API_KEY}"
  bailian:                       # a custom provider must write type
    type: openai                 # openai | openai-responses | anthropic
    base_url: "${BAILIAN_BASE_URL}"
    api_key: "${BAILIAN_API_KEY}"
    headers:
      x-extra: "value"
    models:
      glm-5:
        context_window: 128000

compact_model: bailian/glm-4-flash
fallback_models:
  - anthropic/claude-sonnet-4-6
```

## Fields

- `providers.<id>.type`: the protocol. `openai` (`/chat/completions`), `openai-responses` (the OpenAI Responses API, `/responses`), `anthropic` (`/v1/messages`). May be omitted for built-in presets; required for custom providers; can also be written on a single model.
- `openai-responses`: the full history is sent every time (`store: false`, `previous_response_id` is not used), the system prompt goes into `instructions`; the thinking level is sent as `reasoning.effort` (`off` sends `none`); reasoning items are saved with tool calls and sent back unchanged; the session id is used as `prompt_cache_key`.
- `providers.<id>.compat`: list of gateway adapter names (optional). Adapters are matched automatically by the base_url domain and the model id (such as `openai`, `commandcode`, `deepseek`); when automatic matching finds none, write the name here to add it.
- `providers.<id>.base_url` / `api_key`: address and key; values support `${VAR}`.
- `providers.<id>.headers`: extra HTTP headers, values support `${VAR}`; `{{session_id}}` is replaced by the current suga session ID (such headers are not sent when there is no session ID); `User-Agent: suga` is sent by default and can be overridden in `headers`.
- `providers.<id>.context_window`: the default context window of all models under this provider (write it once when the gateway uses 1M uniformly).
- `providers.<id>.models.<model>.context_window`: the window of that model. Order of precedence: model level > provider level > inferred from the model name (claude 200k, gpt-4.1 1M, gpt-5 400k, gpt-4o/deepseek 128k, unknown 128k).
- `providers.<id>.max_output_tokens` and `providers.<id>.models.<model>.max_output_tokens`: the output token limit of the model's answer; model level overrides provider level. Command line `--max-output-tokens` > environment variable `SUGA_MAX_OUTPUT_TOKENS` > model level > provider level; when not configured, Anthropic defaults to 32000, and OpenAI chat/completions and Responses send no limit field.
- `providers.<id>.models.<model>.model_id`: the model id actually sent to the provider; when not set, the key name itself is sent. Use it to give a very long upstream id a short name: references, trace, statistics, price and window all use the short name, and only the request uses `model_id`. Referring to it by the full upstream id also maps to this short name.
- `providers.<id>.models.<model>.type` / `base_url`: the model's own protocol and address, overriding the provider's; `api_key` and `headers` still follow the provider's. The same gateway often puts Claude models on an Anthropic endpoint and the other models on an OpenAI-compatible endpoint; in that case write `type: anthropic` and the matching `base_url` only on the Claude models, with no need to split a second provider.
- `providers.<id>.models.<model>.price`: `{input, output, cache_read, cache_write}`, USD price per million tokens; when the provider does not return a cost, `suga inspect stats` and `usage_update` use it to compute the cost.
- `providers.<id>.prompt_cache` (`anthropic` type only, off by default): adds `cache_control` breakpoints (system becomes an array of blocks); some gateways do not accept it.
- `compact_model`: the model used by automatic compaction and `:compact`; the reference rules are the same as `model`; a bare model name uses the main model's provider; when not set, the model of the current turn is used.
- `fallback_models`: the list of models tried in order after the main model fails.

## Thinking level (thinking)

- Values `off`, `minimal`, `low`, `medium`, `high`, `xhigh`, `max`, `auto` (same as omp).
- Precedence: command line `--thinking` (applies to the main model only) > `providers.<id>.models.<model>.thinking` > `providers.<id>.thinking`; when none is set or it is `auto`, no parameter is sent and the provider default is used.
- The `openai` type sends it unchanged as the request field `reasoning_effort`; the supported values differ per provider (for example command-code has `off|low|medium|high|xhigh|max`, OpenAI has `none|minimal|low|medium|high`), and an unsupported value is reported as an error by the provider.
- The `anthropic` type uses extended thinking: Claude 4.6 and later send `thinking: {type: adaptive, display: summarized}` and `output_config.effort` (`minimal` is treated as `low`); 4.5 and earlier send `thinking: {type: enabled, budget_tokens}` (minimal 1024 ... max 31000) with the interleaved-thinking beta header. When a level is set and the request does not specify it, `max_tokens` is 32000. `off`, `auto` and not setting it all send no thinking parameter (some newer models think by default and do not accept turning it off).
- Signed thinking blocks are saved with tool calls and sent back unchanged; the signature is bound to the request prefix, so no history folding is done when the main model is of `anthropic` type (`context.fold_every` has no effect).
- `suga inspect manifest` shows the level in effect for the main model.

## Model reference resolution

1. Split only at the first `/`, and the prefix must be a defined provider (a built-in preset or an id under `providers:`).
2. When the prefix is not a defined provider, the whole string is the model name and the default provider is used. For example `meta/llama-3` is a model name, not provider `meta`.
3. Default provider: a bare model name in `--model` / `SUGA_MODEL` and in `compact_model` / `fallback_models` uses the provider of the config `model` and the provider of the main model respectively.
4. Simple matching: when a provider writes `models` and the referenced model is not among them, configured models are searched by part of the name (case-insensitive, matching the key and `model_id`; with a `provider/` prefix only that provider is searched, otherwise all providers that list models, and an exactly identical one is taken alone). A unique match is used (for example `--model haiku` selects `command-code/claude-haiku-5-5`); multiple matches are an error listing the candidates; with no match a warning is printed once to stderr and the name is sent as is (most likely the model name is mistyped). A provider without `models` does no matching and no checking.

Main model precedence: `--model` > `SUGA_MODEL` > config `model`. An undefined provider, a missing model name or no configured model is a startup error.

## base_url joining

- `openai` type: `/chat/completions` is appended to `base_url`.
- `anthropic` type: `/v1/messages` is appended to `base_url`; when `base_url` already ends in `/v1`, `/messages` is appended. Claude uses streaming (SSE) requests.

So write only the root address of the service in the config (such as `https://dashscope.aliyuncs.com/compatible-mode/v1`) and do not add `/chat/completions` yourself.

## Built-in presets

| id | type | Default base_url | Key environment variable |
|---|---|---|---|
| `openai` | openai | `https://api.openai.com/v1` | `OPENAI_API_KEY` |
| `anthropic` | anthropic | `https://api.anthropic.com` | `ANTHROPIC_API_KEY` |
| `deepseek` | openai | `https://api.deepseek.com/v1` | `DEEPSEEK_API_KEY` |

A `providers.<id>` of the same name overrides the preset field by field, and empty fields do not override; `headers` and `models` are replaced as a whole. To use a built-in preset only change `model` and provide the matching environment variable.

## Example: OpenCode Go (a gateway with a session header)

OpenCode Go requires a fixed `x-opencode-session` for each conversation, and provides two endpoints, OpenAI-compatible and Anthropic-compatible:

```yaml
model: opencode-go/deepseek-v4-flash

providers:
  opencode-go:                    # requests .../zen/go/v1/chat/completions
    type: openai
    base_url: "https://opencode.ai/zen/go/v1"
    api_key: "${OPENCODE_API_KEY}"   # written in $SUGA_HOME/.env
    headers:
      x-opencode-session: "{{session_id}}"
  opencode-go-claude:             # requests .../zen/go/v1/messages
    type: anthropic
    base_url: "https://opencode.ai/zen/go"
    api_key: "${OPENCODE_API_KEY}"
    headers:
      x-opencode-session: "{{session_id}}"
```

Afterwards `--model opencode-go-claude/<model>` can be used to switch to the Anthropic endpoint temporarily.

## Example: Codex channel (the session header decides the upstream prompt cache)

A gateway that goes through the ChatGPT/Codex backend (such as the `codex` channel of [AxonHub](https://github.com/looplj/axonhub)) uses the **inbound request headers** to decide which upstream session a request belongs to: `Session_id` → `Session-Id` → `X-Codex-Turn-Metadata` → a server-derived session, and if none of them exists it **generates a random uuid for each request** (`llm/transformer/openai/codex/outbound.go`, written into the upstream `Session-Id`/`X-Codex-Window-Id`). The upstream does prompt caching per session, so a client missing the session header makes every request a "new session" and `cached_tokens` is always 0: with the same key and the same channel, Codex CLI gets hits and suga does not, and this is the reason.

suga does not fake a client identity, so add the session header in `providers.<id>.headers` (`{{session_id}}` resolves to the current session id, stable within one session):

```yaml
providers:
  axonhub-codex:
    type: openai-responses              # /responses
    base_url: "http://<gateway>/v1"
    api_key: "${AXONHUB_API_KEY}"
    context_window: 500000
    prompt_cache_retention: 24h         # the cache can still be reused after a long idle period (the default is only a few minutes)
    headers:
      Session-Id: "{{session_id}}"
      Thread-Id: "{{session_id}}"
      Originator: "codex_exec"          # optional: make the gateway treat it as a Codex client
```

Self-check: the `cache_read_tokens` of each model call in `suga inspect trace <session> --json` should be close to `input_tokens` (except the first cold start); without the headers most requests show 0. For a session idle longer than a few minutes also add `prompt_cache_retention: 24h`, otherwise the cache expires with the API's default short TTL.

The summary requests of compaction, idle tidying and the `--from` handoff package carry their own separate cache key (`<session>-compact`), so they do not evict the main conversation's cache entries; this is automatic suga behavior and needs no configuration.

The values of `headers` can also use `{{turn_id}}`, `{{model}}`, `{{provider}}` (for example `X-Session: "{{session_id}}/{{turn_id}}"` or a per-model routing `X-Model: "{{model}}"`); when a placeholder has no value the whole header is not sent, so the gateway never receives an empty routing value.

Note: `providers.<id>.prompt_cache` only takes effect for the `anthropic` type (`cache_control` breakpoints); the caching of OpenAI/Responses is managed automatically by the upstream, and what the client can do is **keep the session and the prefix stable**: the `prompt_cache_key` (the session id) that suga sends itself and the session headers above both belong to this kind. A gateway that does not recognize these two headers usually just ignores them, with no side effects.

## Example: short model names and two protocols on the same gateway

```yaml
model: command-code/deepseek-v4.1-flash

providers:
  command-code:
    type: openai
    base_url: "https://api.commandcode.ai/provider/v1"
    api_key: "${COMMAND_CODE_API_KEY}"
    context_window: 1000000                  # default window of all models of this provider
    thinking: high                           # default thinking level (--thinking can override it temporarily)
    models:
      deepseek-v4.1-flash:                   # the short name used in suga
        model_id: deepseek/deepseek-v4.1-flash  # the id sent in the request
      sonnet:
        type: anthropic                      # overrides the provider's openai
        base_url: "https://<the gateway's Anthropic endpoint>"
        model_id: claude-sonnet-4-5
```

`--model command-code/deepseek-v4.1-flash` (or `--model deepseek-v4.1-flash` when `model` already points to command-code) both request `deepseek/deepseek-v4.1-flash`; `suga inspect manifest` shows the id actually sent on the main-model line.

## Timeouts, retries and common troubleshooting

- Retry (all providers): `retry.max_attempts` (default 6, including the first attempt; `1` turns it off), `retry.base_delay` (`1s`), `retry.max_delay` (`60s`), `retry.reset_after` (`10m`). Triggers: network errors, HTTP 408/429/5xx, a broken response stream. When a stream breaks midway, the whole message is requested again (chat shows a `↻` hint line, stream-json outputs a `retry` line).
- 4xx (except 408/429) and in-stream API errors are not retried; only after the retries are used up does it switch models according to `fallback_models`.
- Suggested troubleshooting order: whether the variable name in `.env` is exactly the same as the `${VAR}` in the config → the path segment of `base_url` (an extra/missing `/v1`) → the model id (use `model_id` if the upstream name differs) → whether the proxy/network is reachable → whether the context window is right.
- `suga inspect manifest` (or `--json`) shows the provider in effect, the model, the id actually sent, the context window and the thinking level; `suga inspect stats` shows usage and cost; `suga inspect trace <session>` shows the cache, retries and failure reasons of each model call.

## Migrating from the old configuration

The old `llm:` section, the provider-selection environment variables and command-line options have been removed, and a startup error occurs if they are still present. The provider name in trace/stats is now the id in the config (the former `claude` becomes `anthropic` or a custom id).

| Old | New |
|---|---|
| `llm.api_type` | `providers.<id>.type` |
| `llm.provider_name` + `llm.model` | `model: <id>/<model>` |
| `llm.api_key` / `llm.base_url` / `llm.headers` | `providers.<id>.api_key` / `base_url` / `headers` |
| `llm.compact_model` | top-level `compact_model: <provider>/<model>` (a bare name keeps the main provider) |
| `llm.context_window` | `providers.<id>.models.<model>.context_window` |
| `SUGA_PROVIDER` / `--provider` | `SUGA_MODEL=<provider>/<model>` / `--model <provider>/<model>` |

Comparison example (old → new):

```yaml
# Old (no longer supported)
llm:
  api_type: openai
  provider_name: bailian
  model: glm-5
  api_key: "${BAILIAN_API_KEY}"
  base_url: "${BAILIAN_BASE_URL}"
  compact_model: glm-4-flash
  context_window: 128000
```

```yaml
# New
model: bailian/glm-5
compact_model: bailian/glm-4-flash
providers:
  bailian:
    type: openai
    api_key: "${BAILIAN_API_KEY}"
    base_url: "${BAILIAN_BASE_URL}"
    models:
      glm-5:
        context_window: 128000
```

The repository's `docs/usage/llm-config-v0.md` is the original document of the same content (this page is rewritten from the user's point of view, and the key names match the code).
