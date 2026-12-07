<!-- template_id: design; template_version: 1.2.0 -->
# 评测匿名盲评（eval --judge）设计

> 状态：Draft 0.3 / 已批准（用户 2026-12-07 原话“批准 i8fd 设计 0.2 与 3eae 设计 0.3；suga-fuqg 按你建议先用 md”；含确认轮后的未复核修订）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿：用户 2026-12-07 同意方案（原话“1 2 可以”，见 issue `suga-3eae`）：复用 `suga decide`、先不要理由、第一期只比同一次运行的 variant、失败记 null |
| 0.2 | 2026-12-07 | Claude | 第 1 轮两轴评审修订：材料超限不截断、记 null 与原因（S-1、S-4 建议）；variant 超 8 个、缺评审配置来源、评审二进制不支持 decide 时开跑前报参数错误（S-2、S-3、S-5、规范 S-2）；只有评审器失败记 null，无回答的候选以“[无回答]”参评并记 missing（M-1、S-4）；`judge_rubric` 推迟（M-2），判定顺序改为“对照任务提示词中的要求”并写明限制（S-6）；仓库模式事实更正（M-3、S-7）；`judge.jsonl` 写失败报错退出（M-4）；`run(args)` + FlagSet 与参数测试（M-5）；`--judge-seed` 推迟、常量种子、按名排序后打乱、算法写明（规范 S-1、S-4、S-10）；评审 home 位置（规范 S-3）；api 分布（S-9）；Go stub 测试（S-11）；行号与出处更正（S-8、规范 S-5） |
| 0.3 | 2026-12-07 | Claude | 纠正确认轮（第 2 轮两轴 PASS）后的未复核修订：decide 成功行与失败行字段分开，失败记 `error` 与 `code`（S2-1）；预检失败分支要有经 `run(args)` 的测试（M2-1）；预检阶段建好 judge-home 并检查 `config.yaml`（S2-2）；中途出错的 variant 以“[无回答]”参评（S2-3） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：`--variant` 对比时，在确定性 checks 之外给每个任务一个“哪个 variant 的回答更好”的匿名判断，汇总成胜率。
- scope freeze：只改 `scripts/eval`（独立 main 包）与它的 README；不改 suga 运行时、`suga decide` 与配置键。
- review budget：两轴独立评审（规格轴、规范轴），ledger schema 2.2.0，第 1 轮全 PASS 即止；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。
- 暴露度：Full（SR1409）。suga 有公开 release，按 `docs/design/2026-11-29-agent-model-param-design.md` Q3/D10 的先例不入本机工具档；本改动只在评测脚本内，用户运行的 suga 行为不变。

## 背景与目标

现在评测只看确定性 checks（关键词、文件内容、命令退出码）。只读探索、总结类任务只能用 `answer_contains` 判定，两个 variant 都通过时看不出谁的回答更好；`suag-cwyp`（子 agent 价值评测）也需要质量维度。来源：`local/analysis/2026-10-20-harness2-exploration.md` 3.2 节。

用户可见结果：`go run ./scripts/eval --variant a --variant b --judge ...` 跑完后，`<out>/judge.jsonl` 每个（任务, 轮次）一行盲评结果，`compare.md` 多一列“盲评胜率”及评审 api 分布；评审器失败的组记 null，不计入分母。盲评只作辅助指标，不改变 PASS/FAIL。

## 名词

- 候选：同一任务、同一轮（repeat）下各 variant 的最终回答 `Result.Answer`。
- 盲评：把候选按固定种子打乱成 `c1..ck`，评审器只看任务提示词和匿名候选，选出最好的一个。
- 评审器：`--bin` 指向的 suga 的 `decide` 单选模式（`--option c1=… --state-file -`）。
- missing：回答为空的候选，以字面 `[无回答]` 参评。

## 范围与非目标

- 范围：`--judge` 打开时，每个任务每一轮做一次盲评（k = variant 数，2..8）；结果写 `judge.jsonl`；`compare.md` 加胜率列与 api 分布；`run()` 改为可测试的 `run(args)`。
- 非目标（deferred）：
  - 理由文本（`<why>`）：`decide` 不产出文本，需要时改用只读 `suga run`，另议。
  - 跨 agent、跨次运行对比（`compare` 子命令）：第二期。
  - 单候选 `--score 1..5` 打分：留给 `suag-cwyp` 立项时做（无使用方，SR1405）。
  - 任务级 `judge_rubric`：无使用方，同上推迟；推迟后仓库模式下 rubric 进入工作区的风险（事实 4）也随之不存在。
  - `--judge-seed` 换种子抽查位置偏差：第一期用常量种子。
  - 材料截断：第一期超限直接记 null（D3）。
  - 评审文件产物（diff、工作区文件）：本期只评最终回答。

## 已确认事实与规范

1. 评测入口 `scripts/eval/main.go:129` `main()` 调 `run()`（`main.go:136`），`run()` 用全局 `flag` 解析 `os.Args`（`main.go:141-163`），没有测试经过它；`options` 结构 `main.go:29`。
2. `runTaskSet`（`main.go:252`）按 任务 × variant × repeat 跑，每跑完一个就写一行 `results.jsonl`（`main.go:264`），全部跑完后有 variant 时调 `writeCompare`（`main.go:277`，定义 `compare.go:13`，测试调用 `variant_test.go:315`）。
3. `Result.Answer` 是最后一轮回答（`main.go:391`），可能为空；`r.Error` 也会因 `inspect stats` 采集失败而被写（`main.go:396-400`），此时回答完整，所以不能用 `r.Error` 判断候选是否有效。
4. 工作区：fixture 模式复制 `fixture/`；仓库模式用 `archiveRef` 把 ref 的整棵树解包进工作区（`repo.go:24-28`），会包含 `scripts/eval/testdata/tasks/*/task.yaml`。因此 task.yaml 里的字段在仓库模式下对 agent 可见——这是推迟 `judge_rubric` 的另一理由。
5. `suga decide`（`internal/cli/decide.go:71-101`）：问题与选项是可信指令，`--state-file` 材料是不可信数据并脱敏；选项 2..8 个（`internal/decide/decide.go:34`），id 须匹配 `^[a-z0-9_-]{1,32}$`（`decide.go:62`）；材料上限 32KB 按脱敏后的最终序列化字节计（`decide.go:285`），超出报错不截断；退出码 0 有结果、1 无结果、2 请求或材料错误；`--json` 成功行字段含 `choice/decided_by/probs/api/fallback/reason/threshold_checked/ms/in_tokens/out_tokens`；失败时 stdout 也输出一行 JSON，只有 `error/code/api/fallback/ms`（`internal/cli/decide.go:59-65`、`259-264`）。decision 模型自身超时 5s（`internal/wiring/decision_judge.go:22`），失败时回退到 chat judge，同一次运行里各组可能由不同模型评。
6. 测试已有 Go stub 二进制 `evalStub`（`variant_test.go:157`），可加 `decide` 分支，跨 Linux/Windows。
7. 分析文档要点：候选按固定种子打乱、跨重跑稳定；判定顺序 交付 → 形状 → 对照源材料 → 一致性；长度和打磨不是优点；失败记 None 不计分母；rubric 不进 agent 工作区（harness2-exploration.md:35、73、106、182）。
8. 规范：SR1403/SR1405（最小实现、无使用方不抽象），GR109（写结果文件不吞错误），GR110（CLI 经真实分发测试）。

## 总体方案

1. 新增参数：`--judge`（布尔）、`--judge-config-from`（评审器 SUGA_HOME 的配置来源，默认同 `--config-from`）。开跑前校验，任一不满足即参数错误、退出码非 0：variant 数为 2..8；评审配置来源非空（`--fake` 下 `--config-from` 可为空，此时必须显式给 `--judge-config-from`）；`<bin> decide --help` 执行成功（旧版二进制没有 decide）。
2. `runTaskSet` 全部跑完、写 `compare.md` 之前，按 (任务, 轮次) 分组收候选。
3. 每组：variant 先按名字排序，再用 `sha256("<task>|<round>|<k>|eval-judge-v1")` 前 16 字节作 `math/rand/v2` PCG 的两个种子做 `Shuffle`，得到 `c1..ck` 与 variant 的映射；材料 JSON 为 `{"task": <提示词，多轮按序拼接>, "candidates": {"c1": <回答或 "[无回答]">, ...}}`，经 stdin 交给 `<bin> decide --json -q <评审问题> --option c1=候选1 ... --state-file - --timeout 60s`。
4. 评审问题（可信）固定写明判定顺序：“先看是否交付了任务要的东西，再看形状是否符合任务要求，再看是否符合任务提示词中给出的要求和材料，最后看内部是否自洽；长度和措辞打磨不是优点；`[无回答]` 视为未交付”。限制：评审器只看得到提示词，看不到仓库或 fixture 内容，无法核对回答与代码是否一致；README 写明。
5. 结果：评审器退出码 0 且 `choice` 是 `c1..ck` 之一 → 映射回 variant 名记为 winner；评审器失败（退出码 1/2、超时、输出解析失败、choice 不在范围内）→ winner 为 null，`error` 记失败行的 `error`，另记 `code`。候选回答为空不导致 null。
6. 写 `<out>/judge.jsonl`，每组一行：`task, round, k, order（c→variant）, winner, missing（无回答的 variant 名）, probs, decided_by, api, fallback, ms, in_tokens, out_tokens, error`。创建或写入失败返回错误，eval 以非 0 退出（GR109）。不改 `results.jsonl` 的即时写入。
7. `compare.md` 的 variant 总览加“盲评胜率”列：`胜场 / 有效场次`，null 组不计入分母；表下一行列出评审 api 分布（如 `decision 18 · chat 2 · null 1`）。无 `--judge` 时不出现。

## 架构

代码组织（同仓库 `scripts/eval` 现有布局）：

- `scripts/eval/judge.go`（新）：预检、分组、打乱、材料构造、执行 decide、解析结果、写 `judge.jsonl`。
- `scripts/eval/main.go`：`main()` 调 `run(os.Args[1:])`，`run` 内用 `flag.NewFlagSet`；注册两个参数，`runTaskSet` 末尾调用一次。现 806 行，约加 30 行。
- `scripts/eval/compare.go`：总览表加列与 api 分布行；`writeCompare` 签名变化同步改 `variant_test.go:315`。
- `scripts/eval/judge_test.go`（新）：打乱的确定性（固定期望排列）、null 规则与 missing、胜率分母、超限 null、`judge.jsonl` 写失败报错；`evalStub` 加 `decide` 分支，不调真实模型。
- `scripts/eval/main_test.go`（新或并入现有）：经 `run([]string{...})` 覆盖 `--judge` 带 0/1/9 个 variant、缺评审配置来源时报参数错误（GR110）。
- `scripts/eval/README.md`：用法、限制、费用。

## 关键流程

```text
参数校验（含 --judge 预检）→ 失败即退出
runTaskSet 跑完全部 → 有 --judge？
  否 → 原流程
  是 → 按 (task, round) 分组 → 空回答替换为 [无回答]、记 missing
     → 排序 + 常量种子打乱 → 构造材料 → exec <bin> decide（stdin）
     → 解析 → 写 judge.jsonl 一行（写失败即返回错误）
     → writeCompare（含胜率列与 api 分布）
```

评审器的 SUGA_HOME：固定为 `<out>/judge-home`，复制 `--judge-config-from` 的 `config.yaml` 与 `.env`（与 agent 运行同一复制函数）；进程 cwd 为该目录，环境用 `isolatedEnv(<out>/judge-home)`（`main.go:518`）；不叠加任何 variant 的配置，各 variant 由同一评审器评判。

## 安全、数据、运维与回滚

- 被评回答是不可信数据，只放 `--state-file` 材料（`decide` 按不可信数据处理并脱敏），不拼进问题。
- `judge.jsonl` 不含回答原文（原文已在 `results.jsonl`）；`<out>/judge-home` 含复制的 `.env`，与现有 agent 临时 home 同等处理（在 `<out>` 下，不进仓库）。
- 评审调用产生额外模型费用，只在显式 `--judge` 时发生。
- 回滚：revert 本次提交；`judge.jsonl` 是新文件，旧的结果文件格式不变。

## 决策

- D1 评审器用 `suga decide` 单选，不要理由文本（用户同意）。
- D2 常量种子 `sha256(task|round|k|eval-judge-v1)`，variant 先按名排序，`math/rand/v2` PCG + `Shuffle`；`order` 写进结果便于核对；换种子抽查位置偏差推迟。
- D3 材料超 32KB 不截断：decide 的上限按脱敏后的序列化字节计，在 eval 侧准确预估需要复刻脱敏，截断还要处理 rune 边界与 JSON 转义；第一期超限的组记 null（`error` 带 decide 失败行的 `error`），`compare.md` 的 null 计数可见。真实任务回答出现超限再做截断。
- D4 只有评审器失败记 null、不计分母，不做重试（评审器内部已有模型回退）；无回答的候选以 `[无回答]` 参评，崩溃的 variant 计负：判据为回答为空、`runTask` 出错或任一回合出错，三者都以 `[无回答]` 参评（回合出错时不用残留的上一轮回答，`main.go:385-391`），并记入 `missing`。
- D5 单候选打分、`judge_rubric`、`--judge-seed` 不在本期（deferred，见非目标）。
- D6 第一期只比同一次运行的 variant；`--judge` 的前提条件（2..8 个 variant、评审配置来源、decide 可用）不满足时开跑前报参数错误，不静默跳过。
- D7 预检（开跑前，任一失败即参数错误、不写 `results.jsonl`）：variant 数 2..8、评审配置来源非空、建好 `<out>/judge-home` 且其中有 `config.yaml`、`<bin> decide --help` 退出 0。每个失败分支都有经 `run(args)` 的测试（`evalStub` 加让 `decide --help` 退出非 0 的模式）。

## 待确认事项

无。

## 结论与人工计划 Gate

按 D1–D6 实施，预计改动 6–7 个文件、约 320 行（含测试）。需用户批准本设计后再写计划；本设计不授权实施。
