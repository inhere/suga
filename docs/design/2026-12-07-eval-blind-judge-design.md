<!-- template_id: design; template_version: 1.2.0 -->
# 评测匿名盲评（eval --judge）设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：用户 2026-12-07 同意方案（原话“1 2 可以”，见 issue `suga-3eae`）：复用 `suga decide`、先不要理由、第一期只比同一次运行的 variant、失败记 null |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：`--variant` 对比时，在确定性 checks 之外给每个任务一个“哪个 variant 的回答更好”的匿名判断，汇总成胜率。
- scope freeze：只改 `scripts/eval`（独立 main 包）与它的 README；不改 suga 运行时、`suga decide` 与配置键。
- review budget：两轴独立评审（规格轴、规范轴），ledger schema 2.2.0，第 1 轮全 PASS 即止；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。
- 暴露度：Full（SR1409）。suga 有公开 release，按此前设计 D10 的先例不入本机工具档；本改动只在评测脚本内，用户运行的 suga 行为不变。

## 背景与目标

现在评测只看确定性 checks（关键词、文件内容、命令退出码）。只读探索、总结类任务只能用 `answer_contains` 判定，两个 variant 都通过时看不出谁的回答更好；`suag-cwyp`（子 agent 价值评测）也需要质量维度。来源：`local/analysis/2026-10-20-harness2-exploration.md` 3.2 节。

用户可见结果：`go run ./scripts/eval --variant a --variant b --judge ...` 跑完后，`<out>/judge.jsonl` 每个任务一行盲评结果，`compare.md` 多一列“盲评胜率”；评审失败的任务记 null，不计入分母。盲评只作辅助指标，不改变 PASS/FAIL。

## 名词

- 候选：同一任务、同一轮（repeat）下各 variant 的最终回答 `Result.Answer`。
- 盲评：把候选按固定种子打乱成 `c1..ck`，评审器只看任务和匿名候选，选出最好的一个。
- 评审器：`suga decide` 单选模式（`--option c1=… --state-file -`）。

## 范围与非目标

- 范围：`--judge` 打开时，每个任务每一轮做一次盲评（k = variant 数，2..8）；结果写 `judge.jsonl`；`compare.md` 加胜率列；任务可选 `judge_rubric` 字段。
- 非目标（deferred）：
  - 理由文本（`<why>`）：`decide` 不产出文本，需要时改用只读 `suga run`，另议。
  - 跨 agent、跨次运行对比（`compare` 子命令）：第二期。
  - 单候选 `--score 1..5` 打分：留给 `suag-cwyp` 立项时做，本期不实现（无使用方，SR1405）。
  - 评审文件产物（diff、工作区文件）：本期只评最终回答。

## 已确认事实与规范

1. 评测入口 `scripts/eval/main.go:136` `run()`，参数在 `main.go:141-163`；`options` 结构 `main.go:28`。
2. `runTaskSet`（`main.go:252`）按 任务 × variant × repeat 跑，每跑完一个就写一行 `results.jsonl`（`main.go:263`），全部跑完后有 variant 时写 `compare.md`（`writeCompare`，`compare.go:13`）。
3. `Result.Answer` 是最后一轮回答（`main.go:106`、`main.go:391`），`Result.Variant` 是 variant 名（`main.go:121`）。
4. `Task` 从 `testdata/tasks/<name>/task.yaml` 读（`task.go:133`）；工作区只放生成文件、仓库快照和运行后注入的 acceptance 目录（`task.go:237-245`），`task.yaml` 本身不进工作区。
5. `suga decide`（`internal/cli/decide.go:71-101`）：问题与选项是可信指令，`--state-file` 材料是不可信数据并脱敏；选项 2..8 个（`internal/decide/decide.go:34`），id 须匹配 `^[a-z0-9_-]{1,32}$`（`decide.go:62`）；材料上限 32KB（`decide.go:31`），超出报错不截断；退出码 0 有结果、1 无结果、2 请求或材料错误；`--json` 输出 `choice/decided_by/probs/api/fallback/ms/in_tokens/out_tokens`（`decide.go:101-114`）。
6. 分析文档要点：候选 ID 用 `sha1(task|k|mode)` 作种子打乱、跨重跑稳定；判定顺序 交付 → 形状 → 对照源材料 → 一致性；长度和打磨不是优点；失败记 None 不计分母；rubric 不进 agent 工作区（harness2-exploration.md:35、73、106、182）。
7. 规范：SR1403/SR1405（最小实现、无使用方不抽象），GR109（写结果文件不吞错误）。

## 总体方案

1. 新增参数：`--judge`（布尔，需要 `--variant` 至少 2 个，否则报参数错误）、`--judge-config-from`（评审器用的 SUGA_HOME 配置来源，默认同 `--config-from`）、`--judge-seed`（默认空串）。
2. `runTaskSet` 全部跑完、写 `compare.md` 之前，按 (任务, 轮次) 分组收候选，组内候选数 = variant 数。
3. 每组：用 `sha256(task|round|k|seed)` 作种子对 variant 顺序做确定性打乱，得到 `c1..ck` 与 variant 的映射；材料 JSON 为 `{"task": <提示词，多轮时按序拼接>, "candidates": {"c1": <回答>, ...}}`，经 stdin 交给 `suga decide --json -q <评审问题> --option c1=候选1 ... --state-file - --timeout 60s`。
4. 评审问题（可信）固定写明判定顺序“先看是否交付了任务要的东西，再看形状是否符合要求，再看是否与任务给出的材料一致，最后看内部是否自洽；长度和措辞打磨不是优点”，任务有 `judge_rubric` 时附在后面。
5. 结果：退出码 0 且 `choice` 是 `c1..ck` 之一 → 映射回 variant 名记为 winner；其他情况（退出码 1/2、超时、解析失败、某候选为空或运行出错）→ winner 为 null 并记原因。
6. 写 `<out>/judge.jsonl`，每组一行：`task, round, k, seed, order（c→variant）, winner, probs, decided_by, api, fallback, ms, tokens, error`。不改 `results.jsonl` 的即时写入。
7. `compare.md` 的 variant 总览加“盲评胜率”列：`胜场 / 有效场次`，null 组不计入分母；无 `--judge` 时不出现该列。

## 架构

代码组织（同仓库 `scripts/eval` 现有布局）：

- `scripts/eval/judge.go`（新）：分组、打乱、材料构造与截断、执行 `suga decide`、解析结果、写 `judge.jsonl`。
- `scripts/eval/main.go`：注册三个参数，`runTaskSet` 末尾调用一次。
- `scripts/eval/compare.go`：总览表加一列（读 judge 结果）。
- `scripts/eval/task.go`：`Task` 加可选 `judge_rubric`。
- `scripts/eval/judge_test.go`（新）：打乱的确定性、截断、结果映射与 null 规则、胜率分母；用假的 decide 可执行脚本，不调真实模型。
- `scripts/eval/README.md`：用法与注意事项。

## 关键流程

```text
runTaskSet 跑完全部 → 有 --judge？
  否 → 原流程
  是 → 按 (task, round) 分组 → 组内候选全部有回答？
         否 → winner=null, error="missing answer"
         是 → 种子打乱 → 构造材料（超限按 D3 截断）→ exec suga decide
              → 解析 → 写 judge.jsonl 一行
     → writeCompare（含胜率列）
```

评审器的 SUGA_HOME：与 agent 运行一样新建临时目录，只读复制 `--judge-config-from` 的 `config.yaml` 与 `.env`；不叠加任何 variant 的配置，保证各 variant 被同一评审器评判。

## 安全、数据、运维与回滚

- 被评回答是不可信数据，只放 `--state-file` 材料（`decide` 按不可信数据处理并脱敏），不拼进问题。
- rubric 只在 `task.yaml`，不进工作区（事实 4），agent 看不到。
- 评审调用产生额外模型费用，只在显式 `--judge` 时发生。
- 回滚：revert 本次提交；`judge.jsonl` 是新文件，旧的结果文件格式不变。

## 决策

- D1 评审器用 `suga decide` 单选，不要理由文本（用户同意）。
- D2 种子 `sha256(task|round|k|seed)`，同一输入重跑顺序不变；`order` 写进结果便于核对；换 `--judge-seed` 可做位置偏差抽查。
- D3 材料超 32KB：每个候选按 `(32KB − 任务与 JSON 开销) / k` 均分预算，超出的候选保留首尾各一半并在中间插入 `[…截断 N 字节…]`；任务提示词本身超过 8KB 时同样首尾截断；截断后仍超限则该组记 null（`error="material too large"`）。截断事实写进该行 `truncated` 字段。
- D4 失败一律 null、不计分母；不做重试（评审器内部已有模型回退）。
- D5 单候选打分不在本期实现（deferred，见非目标）。
- D6 第一期只比同一次运行的 variant；`--judge` 无 variant 或只有 1 个时报参数错误而不是静默跳过。

## 待确认事项

无。

## 结论与人工计划 Gate

按 D1–D6 实施，预计改动 6 个文件、约 300 行（含测试）。需用户批准本设计后再写计划；本设计不授权实施。
