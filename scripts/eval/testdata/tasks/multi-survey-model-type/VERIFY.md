# VERIFY: multi-survey-model-type

任务：provider/模型配置解析 → 模型级 type 覆盖 → 实现。ref `6f792b6`。

核实方式（本文件全部输出为实际执行结果，2026-12-08，Windows pwsh；`D:/work/...` 即 Git Bash 里的 `/d/work/...`）：

```bash
# 1) 期望值必须在该 ref 的 Go 文件里出现
git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n '<期望值>' 6f792b6 -- '*.go'
# 2) multi-module-qa：非 Go 文件里必须没有（答案只在代码里，不在文档/配置/测试数据里）
git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n '<期望值>' 6f792b6 -- . ':!*.go'
```


要求：`*.go` 有命中、期望值不出现在提示词里、长度 ≥ 8 且不是常见英文单词。（非 Go 文件命中仅作参考：本任务不要求，计划只对 `multi-module-qa` 要求非 Go 无命中。）
| 轮 | 期望值 | 轮次 | 用途 | `*.go` 命中数 | 非 Go 命中数 | 提示词出现 | 长度≥8 |
|---|---|---|---|---|---|---|---|
| 1 | `ResolveModel` | turn: 1 | 把 <provider>/<model> 解析成 ModelSpec | 12 | 1 | 否 | 是 |
| 1 | `readModelConfigs` | turn: 1 | 读 providers.<id>.models 的函数 | 3 | 0 | 否 | 是 |
| 2 | `ProviderConfig` | turn: 2 | 覆盖后的 type/base_url 要落到这个结构体 | 13 | 1 | 否 | 是 |
| 2 | `ModelConfig` | turn: 2 | 模型级字段所在的结构体 | 9 | 3 | 否 | 是 |

## 逐条输出

### `ResolveModel`（turn 1，把 <provider>/<model> 解析成 ModelSpec）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ResolveModel 6f792b6 -- *.go
6f792b6:internal/config/providers.go:264:// ResolveModel parses "provider/model" or a bare model id. It splits only at
6f792b6:internal/config/providers.go:267:func ResolveModel(ref string, providers map[string]ProviderConfig, defaultProvider string) (ModelSpec, error) {
6f792b6:internal/config/providers.go:358:		spec, err := ResolveModel(configRef, providers, "")
6f792b6:internal/config/providers.go:368:	main, err := ResolveModel(mainRef, providers, defaultProvider)
6f792b6:internal/config/providers.go:378:		spec, err := ResolveModel(ref, providers, main.Provider.ID)
6f792b6:internal/config/providers.go:385:		spec, err := ResolveModel(ref, providers, main.Provider.ID)
6f792b6:internal/config/providers_test.go:110:func TestResolveModel(t *testing.T) {
6f792b6:internal/config/providers_test.go:130:			spec, err := ResolveModel(tc.ref, ps, tc.def)
6f792b6:internal/config/providers_test.go:295:			spec, err := ResolveModel(tc.ref, ps, "")
6f792b6:internal/config/providers_test.go:340:		spec, err := ResolveModel("deepseek/deepseek-chat", ps, "")
6f792b6:internal/config/providers_test.go:347:		spec, err := ResolveModel("deepseek/deepseek-reasoner", ps, "")
6f792b6:internal/config/providers_test.go:353:		spec, err := ResolveModel("deepseek/deepseek-chat", ps, "")
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ResolveModel 6f792b6 -- . :!*.go
6f792b6:docs/plans/2026-10-09-config-layering-chat-plan.md:163:- 动作: 定义 `ProviderConfig{Type,BaseURL,APIKey,Headers,Models}`、内置预设（openai/anthropic/deepseek 的 base_url 与 key 环境变量）、`ResolveModel(ref) (ModelSpec, error)`（按第一个 `/` 且前缀为已定义 provider 才切分）、`ReadModelSettings(flagModel)`（flag > `SUAG_MODEL` > `model`）、`compact_model`/`fallback_models` 解析、`ContextWindow(spec)` 单一来源；检测到 `llm` 段、`SUAG_PROVIDER` 时返回带新写法提示的错误。
```

### `readModelConfigs`（turn 1，读 providers.<id>.models 的函数）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n readModelConfigs 6f792b6 -- *.go
6f792b6:internal/config/providers.go:129:			Models:  readModelConfigs(entry["models"]),
6f792b6:internal/config/providers.go:197:// readModelConfigs parses providers.<id>.models. It reads the raw map rather
6f792b6:internal/config/providers.go:199:func readModelConfigs(raw any) map[string]ModelConfig {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n readModelConfigs 6f792b6 -- . :!*.go
(no output，退出码 1：无命中)
```

### `ProviderConfig`（turn 2，覆盖后的 type/base_url 要落到这个结构体）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ProviderConfig 6f792b6 -- *.go
6f792b6:internal/config/build_provider.go:27:			// Claude cache breakpoints, see ProviderConfig.PromptCache.
6f792b6:internal/config/providers.go:45:// ProviderConfig is one resolved providers.<id> entry (preset merged with user
6f792b6:internal/config/providers.go:47:type ProviderConfig struct {
6f792b6:internal/config/providers.go:68:	Provider ProviderConfig
6f792b6:internal/config/providers.go:108:func ReadProviders() (map[string]ProviderConfig, error) {
6f792b6:internal/config/providers.go:109:	providers := make(map[string]ProviderConfig, len(presetProviders))
6f792b6:internal/config/providers.go:111:		providers[id] = ProviderConfig{
6f792b6:internal/config/providers.go:123:		user := ProviderConfig{
6f792b6:internal/config/providers.go:141:			merged = ProviderConfig{ID: id}
6f792b6:internal/config/providers.go:171:func normalizeThinking(id string, p *ProviderConfig) error {
6f792b6:internal/config/providers.go:267:func ResolveModel(ref string, providers map[string]ProviderConfig, defaultProvider string) (ModelSpec, error) {
6f792b6:internal/config/providers.go:294:func modelKey(provider ProviderConfig, model string) string {
6f792b6:internal/config/providers_test.go:440:		assert.Eq(t, "", unlistedModelWarning("model", ModelSpec{Provider: ProviderConfig{ID: "x"}, Model: "any"}))
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ProviderConfig 6f792b6 -- . :!*.go
6f792b6:docs/plans/2026-10-09-config-layering-chat-plan.md:163:- 动作: 定义 `ProviderConfig{Type,BaseURL,APIKey,Headers,Models}`、内置预设（openai/anthropic/deepseek 的 base_url 与 key 环境变量）、`ResolveModel(ref) (ModelSpec, error)`（按第一个 `/` 且前缀为已定义 provider 才切分）、`ReadModelSettings(flagModel)`（flag > `SUAG_MODEL` > `model`）、`compact_model`/`fallback_models` 解析、`ContextWindow(spec)` 单一来源；检测到 `llm` 段、`SUAG_PROVIDER` 时返回带新写法提示的错误。
```

### `ModelConfig`（turn 2，模型级字段所在的结构体）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ModelConfig 6f792b6 -- *.go
6f792b6:internal/config/providers.go:21:// ModelConfig is the per-model override under providers.<id>.models.<model>.
6f792b6:internal/config/providers.go:22:type ModelConfig struct {
6f792b6:internal/config/providers.go:53:	Models  map[string]ModelConfig
6f792b6:internal/config/providers.go:129:			Models:  readModelConfigs(entry["models"]),
6f792b6:internal/config/providers.go:197:// readModelConfigs parses providers.<id>.models. It reads the raw map rather
6f792b6:internal/config/providers.go:199:func readModelConfigs(raw any) map[string]ModelConfig {
6f792b6:internal/config/providers.go:204:	models := make(map[string]ModelConfig, len(items))
6f792b6:internal/config/providers.go:206:		var cfg ModelConfig
6f792b6:internal/personal/compact_test.go:364:func TestCompactModelConfigured(t *testing.T) {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ModelConfig 6f792b6 -- . :!*.go
6f792b6:docs/plans/2026-10-11-state-memory-extensibility-plan.md:52:- 代码事实（2026-10-11 检索）：迁移 `internal/personal/store/store.go:20,105`（embed + `schema_migrations` 账本）；`AppendEntries` `entries.go:15`；`DeleteSession` `sessions.go:119`（外键级联）；`PatchSessionMeta` `sessions.go:129`；`NewSession` `runner.go:203`（规则 meta `:225-228`）；提示词 `rulesPromptBuilder.BuildSystemPrompt` `runner.go:711`；压缩落点 `compact.go:222`；观测 `observe.go:176`（工具）、`:97-100`（模型 cost）；`observeScope{sessionID,turnID}` 经 ctx 传递（`observe.go:41`）；工具组装 `internal/wiring/runtime.go:187-197`、`personal.New` 包 observe（`runner.go:150-151`）；`native.Env` `catalog.go:12`、`BuildTools` `:95`；`tools.Meta` `meta.go:21`；MCP 结果 `mcp/client.go:393,403`、凭据剥离 `mcp/env.go:15,34`；`RedactSecretValues` 调用方 10 处（chat、render、streamjson、runner、transcript、chat_approver）；chat 审批 `chat_approver.go:56`、ACP 审批 `policy.go:113`（`Decide`，只读拒绝 `:137`、`RequestPermission` `:141`；`BeforeTool` `:79` 只发公告）；ACP 打开 runtime 只传 `AllowWrite: !readOnly`（`internal/cli/acp.go:45`），`TurnGate` 在 `acpserver/server.go:46`；`run` 的审批器 `cliMCPGate` 从不询问；`ReportUsage` 说明 `InputTokens` 已含缓存读写（`personal/usage.go:78-84`）；`skill` 参数只有 name/query/file（`skill.go:52-58`）；gc 执行 VACUUM（`store/gc.go:71`）；`entries.json` 为 `api.Message` 默认字段名（`Content`、`ToolResult.Content`）；CLI 注册 `internal/cli/root.go:47-56`；配置 `internal/config/providers.go:20`（`ModelConfig`）、`paths.go:30`（`ResolveSuagHome`）；transcripts 路径在 `chat.go:115`、`cli/gc.go:89` 各自拼接；`api.Memory` 非测试引用 `api/memory.go`、`types.go:76`、`runtime.go:20,41,59`、`runtime_helpers.go:52,87,374`、`doc.go:26`。
6f792b6:docs/plans/2026-10-11-state-memory-extensibility-plan.md:62:| CAP-01 | 成本计算 | provider 返回的 `cost_usd`（`observe.go:100`）、`ModelConfig` | 部分 | `ModelConfig` 增加 `Price`，观测层在返回值为 0 时按价格计算 | OWNER_EXTENSION | 无价格表 | 一处计算，provider 返回值优先 |
6f792b6:docs/plans/2026-10-11-state-memory-extensibility-plan.md:161:- 文件: `internal/config/providers.go`（`ModelConfig.Price{Input, Output, CacheRead, CacheWrite}`，美元/百万 token，解析于 `:134` 附近）；`internal/personal/observe.go:97-100`（`cost_usd` 为 0 且有价格时计算）；价格查找经 `Config` 注入 personal（不在 personal 读全局配置）；`config/config.yaml` 示例
```

## 结论

全部期望值满足：是（Go 文件有命中；提示词不含期望值；长度 ≥ 8 且不是常见英文单词；非 Go 命中不要求为空）。

## 判分构成

前两轮用 `answer_contains` + `turn:` 逐轮判定；第 3 轮（实现）沿用 `repo-feat-model-type` 的注入验收测试，文件与 checks 逐字照抄：

- `acceptance/internal/config/zz_acceptance_test.go` ← `repo-feat-model-type` 的同名文件
- checks：`go vet ./internal/config/`、`go test -count=1 ./internal/config/`
