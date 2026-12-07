<!-- template_id: plan; template_version: 1.3.1 -->
# 评测盲评（eval --judge）实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-07 | Claude | 初稿，消费已批准设计 0.3 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.3：`go run ./scripts/eval --variant a --variant b --judge` 跑完后，每个（任务, 轮次）用 `suga decide` 对按常量种子打乱的匿名候选做一次单选盲评，写 `<out>/judge.jsonl`，`compare.md` 加盲评胜率列与评审 api 分布；评审器失败记 null 不计分母。
- scope freeze：只改 `scripts/eval`（含 README）与 CHANGELOG；不改 suga 运行时代码、`decide` 命令与 `results.jsonl` 格式；设计 D5 列出的 deferred 项不做。
- 暴露度：Full（同设计）。review budget：两轴独立评审（规范轴、规格轴），ledger schema 2.2.0，第 1 轮全 PASS 即止；第 2 轮后仍有 `CORE_BLOCKING` 交用户决定。

## 目标与完成定义

1. 开 `--judge` 时，开跑前预检（variant 2..8、评审配置来源非空、`<out>/judge-home` 建好且有 `config.yaml`、`<bin> decide --help` 退出 0）任一失败即参数错误退出，不写 `results.jsonl`；每个失败分支有经 `run(args)` 的测试。
2. 每个（任务, 轮次）一行 `judge.jsonl`，字段按设计方案 6；`order` 可复现（固定期望排列测试）；评审器失败时 `winner` 为 null 并记 `error`、`code`；无回答、`runTask` 出错或回合出错的候选以 `[无回答]` 参评并记 `missing`。
3. `compare.md` 有“盲评胜率”列（null 不计分母）与 api 分布行；不开 `--judge` 时 `compare.md` 与现在逐字一致。
4. 容器 `go test ./scripts/eval/...`、staticcheck，主机 Windows `go test ./scripts/eval/...` 通过；一次真实运行产出合理的 `judge.jsonl` 与 `compare.md`；合入 main。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）`scripts/eval/` 下的 `main.go`、`judge.go`（新）、`compare.go`、`variant_test.go`、`judge_test.go`（新）、`main_test.go`（新或并入现有测试文件）、`README.md`；`CHANGELOG.md` 的 `[未发布]`。
- 排除：push、发版；理由文本、跨运行对比、单候选打分、`judge_rubric`、`--judge-seed`、材料截断（设计非目标）。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、测试、真实运行验证与合并。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-07-eval-blind-judge-design.md` Draft 0.3，用户 2026-12-07 原话“批准 i8fd 设计 0.2 与 3eae 设计 0.3；suga-fuqg 按你建议先用 md”，含确认轮后的未复核修订；记录见 issue `suga-3eae`。
- 设计评审：`docs/review/2026-12-07-eval-blind-judge/`（第 1 轮与纠正确认轮，ledger PASS）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 匿名候选单选评审 | `internal/cli/decide.go`、`internal/decide` | 是：`suga decide --json --option --state-file -` | eval 侧 exec 调用与输出解析 | DIRECT_REUSE | none | 无：不复制判断逻辑 |
| CAP-02 | 隔离 SUGA_HOME 与环境 | `scripts/eval/main.go` 的 home 复制函数与 `isolatedEnv` | 是 | 评审 home 用同一函数 | DIRECT_REUSE | none | 无 |
| CAP-03 | 不调真实模型的测试替身 | `scripts/eval/variant_test.go` 的 `evalStub` | 是 | 加 `decide` 分支与 `--help` 失败模式 | OWNER_EXTENSION | none | 无：不新建 shell 脚本 |
| CAP-04 | 结果汇总 | `scripts/eval/compare.go` `writeCompare` | 是 | 加列与一行 api 分布 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- Workspace baseline（2026-12-07）：Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`，main HEAD 为本计划提交；`git status` 只允许 `.gofer/tracker/issues.jsonl`。
- 开工：主机 job 运行 `tmp/suga-nb/mkwt.ps1 -Name bj -Branch feat/bj` 建 worktree `.worktrees/bj`（容器内不建、不 prune worktree）。
- 执行方式：T1–T4 顺序在 `.worktrees/bj`、分支 `feat/bj` 上做，同一时刻一个执行者。容器内 git 用 `git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git/worktrees/bj --work-tree=. <子命令>`，不 export `GIT_DIR`/`GIT_WORK_TREE`。
- 验证命令运行目录为 `inhere-tools/suga/.worktrees/bj`，Go 测试带 `TMPDIR=/tmp/sgotmp GOWORK=off`。
- 任务书必带约束：`github.com/gookit/goutil/x/assert` 断言、同一方法多用例用 `t.Run`；关键逻辑加注释；单文件 ≤1000 行；不删无关注释、不重排无关代码；不用 web_fetch；测试不调真实模型。
- fail-closed：
  - 需要改 `internal/`、`pkg/` 或 `decide` 命令行为 → Semantic Amendment，停止并回到计划评审。
  - `scripts/eval/main.go` 改后超过 1000 行 → 把新增内容移入 `judge.go`，仍超则停止报告。
  - 不开 `--judge` 时 `compare.md` 或 `results.jsonl` 输出有任何变化 → 停止修正，不合入。

## 波次与依赖

- 波次 1：T1（入口与预检）→ T2（盲评核心）。
- 波次 2：T3（compare.md 与文档）。波次末：`go test ./scripts/eval/...`、staticcheck。
- 波次 3：T4（真实运行验证、主机测试、合并）。

执行者：T1–T3 由子 agent 在 worktree 实施，每个任务一个提交；我在下一个任务开始前审查 diff（先看 `git diff --stat` 的删除行）并跑验证；T4 由我做。

## 任务

### T1 入口改为 run(args) 与 --judge 预检

- 文件: `scripts/eval/main.go`、`scripts/eval/judge.go`（新，先放预检函数）、`scripts/eval/variant_test.go`（`evalStub` 加 `decide` 分支）、`scripts/eval/main_test.go`（新）
- 动作:
  - `main()` 调 `os.Exit(run(os.Args[1:]))` 或保留现有退出方式，`run(args []string)` 内用 `flag.NewFlagSet`；`main.go:167` 的 `flag.Visit` 改为 FlagSet 的 `Visit`。
  - 新参数 `--judge`（bool）、`--judge-config-from`（默认同 `--config-from`）。
  - `judgePreflight(o options) error`：variant 数 2..8；评审配置来源非空（`--fake` 下 `--config-from` 为空时须显式给 `--judge-config-from`）；用现有 home 复制函数建 `<out>/judge-home` 并确认有 `config.yaml`；`<bin> decide --help` 在 `isolatedEnv(<out>/judge-home)` 下退出 0。预检在任何任务运行前调用，失败返回参数错误。
  - `evalStub`：收到 `decide --help` 时按环境变量决定退出 0 或 1；收到 `decide --json` 时读 stdin，按环境变量输出成功行或失败行。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 ./scripts/eval/...`；`run([]string{...})` 用例覆盖 `--judge` 带 0、1、9 个 variant，缺评审配置来源，judge-home 无 `config.yaml`，`decide --help` 失败；每个用例断言返回非 0 且 `<out>/results.jsonl` 不存在；不带 `--judge` 的已有用例全部通过。反向验证：去掉 variant 数检查，对应用例失败（确认破坏后仍能编译）。
- 完成标准: 上述 6 个失败分支有经 `run(args)` 的用例并通过；`go vet` 无新告警。
- 依赖: 无

### T2 盲评核心（judge.go）

- 文件: `scripts/eval/judge.go`、`scripts/eval/judge_test.go`（新）、`scripts/eval/main.go`（`runTaskSet` 末尾一次调用）
- 动作:
  - 收集：`runTaskSet` 全部跑完、`writeCompare` 之前，按 (task, round) 分组；候选判据（设计 D4）：回答为空、`runTask` 出错、任一回合出错 → 以 `[无回答]` 参评并记入 `missing`；不用 `r.Error` 判断。
  - 打乱：variant 按名排序；`sha256("<task>|<round>|<k>|eval-judge-v1")` 前 16 字节拆成两个 uint64 作 `rand.NewPCG` 种子，`rand.New(...).Shuffle`；得到 `order`（c1..ck → variant）。
  - 材料：`{"task": 提示词（多轮按序拼接）, "candidates": {"c1": ..., ...}}` 经 stdin；问题文本按设计方案 4 固定为常量；选项 `c1..ck`。
  - 执行：`<bin> decide --json -q <问题> --option ci=候选i ... --state-file - --timeout 60s`，cwd 与环境为 judge-home 与 `isolatedEnv`。
  - 解析：退出码 0 且 `choice` ∈ `c1..ck` → `winner` 为对应 variant，记 `probs/decided_by/api/fallback/ms/in_tokens/out_tokens`；否则（退出码 1/2、超时、解析失败、choice 越界）`winner` 为 null，记失败行的 `error` 与 `code`（无失败行时记本地错误文本）。
  - 写 `<out>/judge.jsonl` 每组一行；创建或写入失败返回错误，eval 以非 0 退出。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run 'Judge|Shuffle' ./scripts/eval/...`；用例：固定输入的 `order` 等于写死的期望排列（不同 variant 传入顺序结果相同）；`[无回答]` 三种判据；成功行与失败行（退出码 1、2，choice 越界，非 JSON 输出）；`judge.jsonl` 目录不可写时返回错误。反向验证：把排序去掉，固定期望用例失败。
- 完成标准: 上述用例通过；`main.go` ≤1000 行；不开 `--judge` 时 `runTaskSet` 行为不变（已有用例通过）。
- 依赖: T1

### T3 compare.md 新列与文档

- 文件: `scripts/eval/compare.go`、`scripts/eval/variant_test.go`（`writeCompare` 调用同步）、`scripts/eval/README.md`、`CHANGELOG.md`
- 动作:
  - `writeCompare` 接收可选盲评汇总：variant 总览加“盲评胜率”列（`胜场 / 有效场次`，null 不计分母），表下一行 api 分布（如 `decision 18 · chat 2 · null 1`）；未开 `--judge` 时传 nil，输出逐字不变。
  - README：用法示例、`judge.jsonl` 字段、限制（评审器只看提示词与回答，看不到仓库或 fixture 内容；材料超 32KB 记 null；同次运行内可能由不同模型评审，看 api 分布；额外模型费用）。
  - CHANGELOG `[未发布]` 加一条。
- 验证: `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 ./scripts/eval/...`；用例：有盲评汇总时列与分布行正确、null 不计分母；nil 时与改动前的期望输出逐字相同。`staticcheck ./scripts/eval/...` 无新告警。
- 完成标准: 用例通过；README 含上述四项限制（grep 可查）。
- 依赖: T2

### T4 真实运行验证、主机测试与合并

- 文件: 无代码改动；验证记录写 `docs/review/2026-12-07-eval-blind-judge/verify.md`
- 动作:
  - 主机经 gofer exec job 在 `.worktrees/bj` 构建当前 suga（不用旧的 `tmp/smoke/suga`），用 2 个 variant 跑 1–2 个小任务加 `--judge`；核对 `judge.jsonl` 每组一行、`order`/`winner`/`api` 合理，`compare.md` 有胜率列与 api 分布。
  - 主机 Windows `go test ./scripts/eval/...`。
  - 主机合并到 main（`-F` 绝对路径，检查 `is_ancestor=0`），核对 CHANGELOG 已发布小节与 tag 逐字一致；清理 worktree 与分支。
- 验证: job 输出与 `verify.md`；`git merge-base --is-ancestor feat/bj main` 为真。
- 完成标准: 真实运行产出符合完成定义 2、3；Windows 测试通过；合入 main。
- 依赖: T3

## 风险与回滚

- 设计 0.3 含纠正确认轮之后的 4 处未复核修订（失败行字段、预检测试、预检建 judge-home、中途出错 variant 以 `[无回答]` 参评），用户已在批准原话中一并批准；本计划 T1、T2 按这 4 处实施并测试。
- 评审器回退到 chat judge 会使同一次运行内评审模型不一致：只在 api 分布中披露，不加开关（设计 S-9 建议未采纳为功能）。
- 真实运行费用：T4 调用主机已有配置中的模型（与日常使用同一服务），只跑 1–2 个小任务；凭据不读取、不打印。
- 回滚：未合入前丢弃 `feat/bj`；合入后 `git revert` 合并提交；`judge.jsonl` 是新文件，旧结果格式不变。

## 人工 Gate

1. 计划批准（本文档），包含 T4 的真实模型调用。
2. 当前执行请求（批准时可一并给出）。
3. 外部动作：本计划不含 push 与发版；如需发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1 复用 decide 单选、不要理由 | T2 | 成功行解析用例 |
| D2 常量种子、按名排序、PCG Shuffle | T2 | 固定期望排列用例、反向验证 |
| D3 超限不截断、记 null | T2、T3 | 失败行（退出码 2）用例、README grep |
| D4 只评审器失败记 null、`[无回答]` 判据 | T2 | 三种判据用例 |
| D6 前提不满足开跑前报错 | T1 | `run(args)` 失败分支用例 |
| D7 预检与 judge-home | T1 | `run(args)` 失败分支用例 |
| 方案 6 `judge.jsonl` 写失败报错（GR109） | T2 | 不可写目录用例 |
| 方案 7 胜率列与 api 分布、无 `--judge` 不变 | T3 | compare 用例 |
| GR110 CLI 经真实分发 | T1 | `run([]string{...})` 用例 |
| 真实运行 | T4 | `verify.md` |

## 完成 Gate 与剩余工作

- 完成 Gate：T1–T4 完成标准全部满足，`verify.md` 记录真实运行结果，合入 main。
- 进入 COMPLETE 时在 gofer plan 与 issue `suga-3eae` 评论写不超过 8 行的完成总结：主旨、最终状态、自主决策、提交数与区间、耗时、剩余项。
- 剩余工作：跨运行对比、单候选打分（`suag-cwyp` 立项时）、理由文本、材料截断；发版待用户授权。
