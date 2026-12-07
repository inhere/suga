# 评测匿名盲评设计 — 规格/可执行性评审

- 评审轴：Spec/Executability
- 轮次：1
- 候选：c6213d73（docs/design/2026-12-07-eval-blind-judge-design.md，Draft 0.1）
- 结论：PASS（无 CORE_BLOCKING；7 条 CORE_CORRECTIVE 应在写计划前修进设计）
- 方式：只读，逐条对照代码核实；未运行测试。

## 事实核对摘要

- 属实：`run()` main.go:136、参数 141-163、`runTaskSet` 252、`Result.Answer` 106/391、`Variant` 121、`writeCompare` compare.go:13；
  decide：选项 2..8（decide.go:33-34）、id 规则（decide.go:62）、上限 32KB 且按**脱敏后**最终序列化字节计、超限拒绝不截断（decide.go:29-31、285-287）、
  退出码 0/1/2（cli/decide.go:10-13、109-117）、`--timeout` 默认 30s 最小 1s（cli/decide.go:38-39、149）、`--json` 失败也在 stdout 写一行（cli/decide.go:259-266）。
- 有偏差（见 S-8）：`options` 在 main.go:29（文档 28）；写 results.jsonl 在 main.go:264（文档 263）；事实 4 引用的 task.go:237-245 是 `injectAcceptance`，工作区准备在 repo.go:24-57；
  `--json` 字段还有 `reason`、`threshold_checked`、`score*`（decide.go:101-114），且 chat 回退路径会产出 `reason` 文本（chat.go:66），与“decide 不产出文本”不完全一致。

## 发现

### S-1 CORE_CORRECTIVE / DATA — 首尾截断按字节会切坏 UTF-8，预算未按 decide 的实际计量方式
- 证据：cli/decide.go:219-221 非法 UTF-8 直接 exit 2；decide.go:285 计量的是 `marshalPlain`（不转义 HTML，但 `"`、`\n`、控制字符会转义变长）再经 redact 后的字节；redact 替换（redact.go:31-33）与键冲突后缀 `#2`（decide.go:334-339）都会改变长度。
- 问题：D3 用“(32KB − 开销)/k 均分、首尾各一半”的原始字节预算，含大量换行/引号的回答序列化后可能翻倍；按字节切会落在多字节字符中间，导致整组 exit 2 记 null。
- 修法：截断按 rune 边界（`utf8.RuneStart` 回退）；预算以 `SetEscapeHTML(false)` 的序列化长度计量，目标留余量（如 30KB）并循环收紧至达标；仍依赖 decide exit 2 兜底记 `material too large`。测试加中文/换行密集用例。
- user_visible_effect: true

### S-2 CORE_CORRECTIVE / MISSING_FUNCTION — k>8 未在参数阶段拦截
- 证据：loadVariants（variant.go:40）无数量上限；decide.go:138 选项 >8 拒绝。D6 只规定 <2 报错。
- 问题：9 个以上 variant 时全部任务跑完（有真实费用）后每组都 exit 2 记 null，静默失效。
- 修法：`--judge` 且 variant 数 >8 时在跑任务前报参数错误（与 D6 同处），README 写明。
- user_visible_effect: true

### S-3 CORE_CORRECTIVE / MISSING_FUNCTION — `--fake` 与评审器配置来源未定义
- 证据：main.go:191 `--fake` 时允许 `--config-from` 为空；writeConfig 在 fromDir 为空时写 fake provider（main.go:167-170），需要 fakellm 端口；wiring/decide.go:74 读配置，models.decision 未配时回退 chat judge。
- 问题：`--judge-config-from` 默认“同 --config-from”，在 `--fake` 下为空，设计未说明是报错、走 fakellm（其回复不是 `{"choice":…}`，必然 null）还是别的。
- 修法：明确规则：`--judge` 需要非空的 judge 配置来源（`--judge-config-from` 或 `--config-from`），否则参数错误；`--fake` 下要么禁止 `--judge`，要么要求显式 `--judge-config-from`。
- user_visible_effect: true

### S-4 CORE_CORRECTIVE / BUG — “运行出错”判据会误伤有效候选
- 证据：main.go:396-400 `inspect stats` 失败也写 `r.Error = "stats: …"`，此时 Answer 完整；main.go:260-262 runner 侧错误；main.go:385-391 回合出错时 Answer 可能是前一轮的部分回答。
- 问题：若以 `Result.Error != ""` 判“运行出错”，统计采集失败也会让整组 null；若只看空回答，又会把中途失败的半截回答当候选。
- 修法：设计里写死判据，例如“Answer 为空，或 runTask 返回 err，或回合错误（runErr）”→ null；`stats:` 前缀错误不影响候选。可在 Result 内部加不序列化的标志区分，勿改 results.jsonl 字段。
- user_visible_effect: true

### S-5 CORE_CORRECTIVE / MISSING_FUNCTION — 评审器调用的二进制、cwd 与预检未定义
- 证据：设计只写“exec suga decide”；被测 `--bin` 默认 tmp/smoke/suga（main.go:141），可能是没有 decide 子命令的旧版本；ReadModelSettings 走 gkconfig（config/providers.go:657+），cwd 下的项目配置是否参与需确认。
- 问题：旧二进制要到全部任务跑完后才每组失败；cwd 未定可能叠加仓库内项目配置，破坏“同一评审器”前提。
- 修法：写明用 `bin decide`（或单独 `--judge-bin`），任务开跑前做一次预检（如 `bin decide --help` 或 2 选项空材料的 exit 2 校验）；评审进程 cwd 设为评审临时 home，env 用 `isolatedEnv(judgeHome)`，不叠加 `--suga-set`/variant；临时 home 位置写明（如 `<out>/judge-home`）。
- user_visible_effect: true

### S-6 CORE_CORRECTIVE / DATA — 判定顺序要求“对照源材料”，但材料里没有源材料
- 证据：设计“总体方案 3/4”：材料只有 task 提示词与候选回答；仓库/fixture 内容不在材料中（repo.go:24-31）。
- 问题：评审器无法核对“与任务给出的材料一致”，该条只能退化为“与提示词一致”，对只读探索类任务的事实错误不可判，可能偏向措辞自信的回答。
- 修法：问题文本改成“与任务提示词给出的信息一致”，或允许 task.yaml 提供 `judge_reference`（可信参考要点，进问题而非 state）；至少在非目标与 README 中写明此限制。
- user_visible_effect: true

### S-7 CORE_CORRECTIVE / DATA — 事实 4“task.yaml 不进工作区”在仓库模式下不总成立
- 证据：repo.go:27 仓库模式 `git archive <ref>` 整个 suga 仓库，包含 scripts/eval/testdata/tasks/*/task.yaml；现有任务 ref 早于 rubric（如 repo-fix-glob ref f1676ff），故当前无泄漏。
- 问题：将来 ref 晚于加 rubric 的提交时，agent 能在工作区读到所有任务的 `judge_rubric`。
- 修法：事实 4 改为“fixture 模式不进；仓库模式取决于 ref”，并在 README 规定 rubric 不得含答案，或仓库模式解包后删除 `scripts/eval/testdata/tasks`。
- user_visible_effect: false

### S-8 SUGGESTION — 事实行号与 decide 输出描述修正
- 证据：见“事实核对摘要”偏差项。
- 修法：更正行号；事实 5 补 `reason`（仅 chat 回退有值）与 `threshold_checked`；可把 `reason` 一并写进 judge.jsonl（零成本，便于抽查），不改变 D1。
- user_visible_effect: false

### S-9 SUGGESTION — 回退路径对盲评一致性的影响
- 证据：wiring/decide.go:79-104 models.decision 未配置或失败即回退 chat judge；decisionTimeout=5s（wiring/decision_judge.go:22），30KB 材料下 System One 超时回退的概率不低。
- 问题：同一次运行中不同组可能由不同模型判定，胜率混合了两种评审器。
- 修法：compare.md 胜率旁注明 `api` 分布（systemone n / chat n）；可选 `--judge-no-fallback` 透传 `--no-fallback`。D4“不重试”保留。
- user_visible_effect: true

### S-10 SUGGESTION — 打乱算法与位置偏差
- 问题：D2 只给出种子构成，未写由 sha256 到排列的算法；k=2 时每组仅一个顺序。
- 修法：写明“取 sha256 前 16 字节作 math/rand/v2 PCG 种子，`Shuffle`”之类具体算法并加固定期望值测试；可在 README 说明用两个 `--judge-seed` 各跑一次比较胜率差即位置偏差抽查。repeat 分组按 (task, round) 配对可行（Result.Repeat，main.go:297），说明不同 round 种子不同即可。
- user_visible_effect: false

### S-11 SUGGESTION — 测试方案落地方式
- 证据：现有测试已用 Go 编写的 stub suga 二进制（variant_test.go:157-189 `evalStub`、segment_test.go:206），并直接调用 `runTaskSet`（variant_test.go:230）与 `writeCompare`（variant_test.go:315）。
- 问题：设计写“假的 decide 可执行脚本”，shell 脚本在 Windows 主机跑 `go test` 不可移植；`writeCompare` 签名变化需同步改 variant_test.go:315。
- 修法：在 evalStub 上加 `decide` 分支（按环境变量返回 choice/exit 1/exit 2/坏 JSON），或把执行函数做成包级变量注入；打乱、截断、胜率分母做纯函数单测；保留一个无 `--judge` 的回归断言 compare.md 列不变。
- user_visible_effect: false

## 数据流与兼容性

- results.jsonl 即时写入不变、judge.jsonl 新文件、无 `--judge` 不出新列：可实现，对现有输出无破坏。`eval compare` 子命令（main.go:137）只读 results.jsonl，不受影响，设计可写明第二期再接入。
- judge.jsonl 写失败须返回错误（GR109），设计已约束；建议评审在 compare.md 写入前完成并在逐组写入后 flush。
