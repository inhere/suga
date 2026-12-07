# agent 定义文件设计 — 规格/可执行性评审（第 2 轮）

- 评审轴：Spec/Executability
- 轮次：2（确认轮，只核对第 1 轮发现与修订是否引入新 CORE_BLOCKING）
- 候选：191d5ff6（docs/design/2026-12-07-agent-definition-files-design.md，Draft 0.2）
- 结论：PASS（S-1 已关闭；无新 CORE_BLOCKING；3 条 SUGGESTION）
- 方式：只读；`git diff d7e5ef59 191d5ff6` 并对照代码。行号按候选文件计。

## 第 1 轮发现核对

- S-1 CORE_BLOCKING：已关闭。`allow_write`/`approve` 删除（:44,:116），第一期无放宽字段。逐项核对（基线 = 同一命令不带 `--agent`）：
  - `tools`：最终集合 = 原集合 − disabled ∩ 白名单（:79），只交不并；子 agent 取交集；延迟工具是已注册工具的可见性（tools/visibility.go），过滤在注册层即覆盖 `tool_search`。
  - `read_only`：`false` 等于不设（:77）；`--allow-write` 遇定义只读报错，`--approve trust` 不改只读（:78，与 run.go:144-147 一致）；trust 推出写权限时 `!opts.ReadOnly` 仍生效（runtime.go:334）。
  - `model`：`ResolveModel` 只绑定 config 已配置 provider 的 base_url（providers.go:478-524），与 `--model`、ACP 模型选择、未受保护的 `model` 键同级，不新增去向（:109）。
  - 提示词：模型本就可经 shell 改写自动加载的 `$SUGA_HOME/AGENTS.md`（personal/rules.go:21-22），定义正文不新增注入能力；且独立 `agent_prompt` 节不覆盖 `append_prompt`（:80）。
  - 恢复重载最新内容：只收窄下不超过基线（:103）；CLI 恢复本就不持久 `--read-only`（run.go:148-162 只读回 model），ACP `session/load` 本就把 mode 重置为 default（acpserver/server.go:269）。
  - ACP：定义只读时 mode 只提供 read_only、`set_mode` 拒绝（:102）；首个 prompt 前可选、之后固定并缓存（:102）。
- S-2：已解决（两阶段校验、late/MCP 名、disabled 交集、子 agent、真实工具名 :70,:79）。
- S-3：已解决（:102）。S-4：已解决（:78,:80,:81；读 Meta 在 cli 装配前）。
- S-5：已解决（事实 1/3 更正 :48,:50；`sessions show` 已删）。S-6/S-7/S-8：已解决（:76-78,:109-110,:125）。

## 发现

### S2-1 SUGGESTION / SECURITY — :103 论断不准，且应写明定义不是防模型的边界
- 证据：:103 称“最新内容不会让恢复的会话获得原会话没有的能力”。反例：原会话靠定义 `read_only: true`，期间另一会话用 shell 删掉该行，恢复后会话可写——不超过基线，但超过原会话。同理，项目同名定义会静默顶替用户自己的只读 reviewer（:76），gofer 非交互 job 无人看启动行。
- 修法：:103 改为“不超过不带 `--agent` 的同一命令”；安全节加一句“定义的收窄是便利预设，不防同机其他会话里有 shell 的模型；硬限制用 `--read-only`/受保护键”。Q3 选项说明同步写出该取舍（B 能发现被改）。
- user_visible_effect: false（文档）；若改 Q3 推荐则 true

### S2-2 SUGGESTION / BUG — 定义 `read_only` 需与 `--read-only` 全部扇出等价
- 证据：`--read-only` 同时驱动 `ReadOnly`、`MemoryReadOnly`（run.go:324-327）、add-dir 收窄（run.go:137、runtime.go:444）；ACP 只读还走 `MemoryReadOnly: readOnly`（cli/acp.go:93）。ACP 改 mode 有两条路：`set_mode` 与 config option（config_options.go:101-112），:102 只点名前者。
- 修法：写明“定义 `read_only: true` ≡ `--read-only` / ACP read_only 模式的全部效果”，`Resolve` 输出直接置这些字段；两条 mode 修改路径都拒绝 default；D6 测试含 memory 只读与 config option 拒绝。
- user_visible_effect: true

### S2-3 SUGGESTION — 合并语义两处小缺口
- `thinking`（:69）不在“收窄”定义（:36）内，提高思考档只放大费用，应在名词或安全节注明与 `--thinking` 同级。
- 模型优先级“会话上次 `:model`”（:78）现只对 chat 生效（run.go:150 `mode == "chat"`）；写明 run 恢复时是否同样读取。
- user_visible_effect: true

## 待确认项评价

- Q1（用途）：真正的范围问题；推荐 A 只主会话合理，最小且 S-2 的子 agent 交集可后补。
- Q2（项目定义首次确认）：真正的信任问题；推荐 A 合理（只收窄 + 显式 `--agent`，与可放宽的 `project_trust` 区分得当），但 S2-1 的同名顶替应在选项里点明。
- Q3（恢复时定义已改）：真正的语义问题；推荐 A 与现有恢复不持久只读的行为一致，可接受；理由需按 S2-1 改写。
