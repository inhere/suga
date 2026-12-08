# 实施计划评审：子 agent 价值评测（规格/可执行性轴）

- 对象：`docs/plans/2026-12-08-subagent-value-eval-plan.md`（Draft 0.1）
- 提交：11cc8c0b
- 轴：spec；轮次：1
- 消费的设计：`docs/design/2026-12-08-subagent-value-eval-design.md` 0.4

## 已核实准确

- `scripts/eval/main.go`：`run` 146、`runTaskSet` 276、`runTask` 318，文件 840 行；`trace.go` 的 `firstMainCall`（:21）与 `providerFaultMs`（:49）存在；`variant_test.go` 有 `TestVariantEndToEnd`（:241）与假二进制 `evalStub`（:157）；`task_test.go` 有 `TestLoadTaskRepo`。
- ref：`6f792b6`、`f1676ff` 为 commit，`v0.64.0` 为 tag，都在本仓库内；`repo-fix-glob`、`repo-feat-model-type` 都带 `acceptance/` 目录。
- 参数名与 README/`main.go:150-175` 一致：`--bin`（默认 `tmp/smoke/suga`，Windows 自动加 `.exe`，与计划的构建路径吻合）、`--task`、`--config-from`、`--variant`（可重复）、`--out`、`--repeat`、`--timeout`；`--variant` 目录给空 `config.yaml` 可加载（`variant.go:70-76`）。
- 回合切分可实现：`runTask` 的逐轮循环里 `ws`、`env`、`sid` 都在作用域内（`main.go:392-`），每轮后可再调 `inspect trace`；每次 `suga run` 新建 turn_id（`internal/personal/runner.go:607`）。
- 假二进制能做：`evalStub` 现对 `inspect trace` 输出 `[]`，对 `stats` 输出固定 JSON（`variant_test.go:224-231`），可按 `os.Args[3]`（会话 id）分支；见 P-4 的约束。
- 设计 0.4 的每条在计划里都有任务承接（方案 1 T1；方案 2、3 T2；方案 4 T3、T4；方案 5、6 与 0.3 的“倾向有害”、成本为 0 降级、`usage_gap` 1% 标注 T5/T3 引用）。可追溯表与设计条目对应无遗漏，未发现与设计编号不符。

## 发现

### P-1 CORE_CORRECTIVE（user_visible_effect: true）：T4 完整评测的规模与运行方式没有可执行安排

证据：`runTaskSet` 严格串行（`main.go:278-292`）。T4 每个任务 4 个 variant × 3 次 = 12 次运行（追加 `on-hint` 为 15 次），单次上限 30 分钟，一个命令最长 6 小时以上；而 gofer 主机 job 默认 1200s、上限 5400s（`--strict-timeout`/拆小，见 gofer job 约定）。计划里没有说明怎样提交（`gofer job` 的 runner、`--timeout`、日志取回）、怎样拆分，也没有断点续跑方式（`results.jsonl` 在中断后的归并）。T4 完成标准“4 个任务结果齐全”会在第一次超时就失败。

改法：T3/T4 写明提交方式与拆分粒度：每个 job 只跑 1 个 task × 1 个 variant（`--variant` 一个、`--repeat 3`），或每个 job 一个 task × 一个 variant × 一轮，按 variant 拆成多个 job，各自 `--out tmp/eval/value-full/<task>/<variant>`；`compare` 阶段用 `eval compare` 之外的合并方式要先确认（单 variant 的输出没有 variant 间 `compare.md`，需另写“合并 results.jsonl 后再生成”的步骤，或接受按任务一个 job 并带 `--strict-timeout`，给出预估时长）。T3 同样拆分。

### P-2 CORE_CORRECTIVE（user_visible_effect: true）：新任务的 `timeout` 没有指定，T3 命令不带 `--timeout`

证据：`effectiveTimeout`（`task.go:229-234`）：任务自己的 `timeout` 优先于 `--timeout`。`repo-fix-glob`、`repo-feat-model-type` 写了 `timeout: 20m`，T2“验收目录照抄”时若同样照抄任务头，3 轮的调研加修复在 20 分钟内易超时，且 T4 的 `--timeout 30m` 被覆盖，不起作用；T3 命令没有 `--timeout`，默认 10 分钟，对多轮仓库任务必然超时，预跑会因超时而不是指标问题停下。

改法：T2 在三个新任务的 `task.yaml` 里显式写 `timeout`（建议 40m，`multi-module-qa` 5 轮同），并在 `TestValueEvalTasksLoad` 断言；T3/T4 命令里去掉对 `--timeout` 的依赖，或明确“任务级 timeout 优先”。

### P-3 CORE_CORRECTIVE（user_visible_effect: true）：防泄露核实只查 `*.md`

证据：T2 对 `multi-module-qa` 的检查是 `git grep '<期望值>' v0.64.0 -- '*.md'` 无命中。tag 的树里还有 `*.yaml`（`scripts/eval/testdata/tasks/*`、配置示例）、`*.txt`、`*.json`、测试数据，以及 `docs/` 下非 md 文件；期望值只出现在这些文件里时，agent 同样能从文档/测试数据直接读到。另外 `answer_contains` 是子串匹配：期望值太短或是常见词，会误判通过；也可能出现在提示词里（追问中复述了上一轮的答案词），模型照抄提示词即通过。

改法：把检查改为“期望值只在 `*.go` 的非 `_test.go` 源文件命中”：`git grep -n '<值>' v0.64.0 -- ':!*.go'` 无命中，且 `git grep -n '<值>' v0.64.0 -- '*_test.go'` 的命中另行记录；VERIFY.md 增两条：期望值长度 ≥ 8 且含代码标识符特征（驼峰/下划线/点路径），期望值不出现在任一轮提示词中（脚本核对）。三个任务都做第二、三条。

### P-4 CORE_CORRECTIVE（user_visible_effect: false）：T1 的假二进制要有状态，否则“每轮新 turn_id”不可测

证据：计划让假二进制“按会话 id 输出父/子 trace”。`runTask` 在每轮 `suga run` 之后取一次 trace，取到的是“此刻的整份 trace”；假二进制若返回固定的全量 trace，第 1 轮后就会出现所有回合的 turn_id，回合切分的用例测不出“本轮新出现”的逻辑，也测不出“某轮无 ok 事件”（当前 stub 的 `run` 分支不写任何状态，`variant_test.go:172-175`）。

改法：T1 写明假二进制用一个计数文件（放在环境变量指定的目录，`run` 每次加 1）按已执行轮数返回前 n 个 turn 的事件，并按会话 id 区分父/子（子会话 id 取固定字符串，由父 trace 的 `agent` 事件的 `child_session_id` 引出）；用例覆盖：每轮取 trace 的次数、中间一轮无 ok model 事件、含 compact、子会话重复出现的 id 去重。

### P-5 CORE_CORRECTIVE（user_visible_effect: false）：T3/T4 命令不能原样在 Windows 主机执行

证据：T3 命令含占位 `--variant .../on` 的省略号；`%USERPROFILE%\.suga` 是 cmd 展开写法，gofer exec job 直接起进程不经 shell，`%USERPROFILE%` 会原样传给 `--config-from`，`main.go:650` 会报“--config-from”错误。T4 写的是 `<各 variant>`，没有列出具体目录和 `on-hint` 的取舍。

改法：把命令写成可复制的完整形式（四个 `--variant scripts/eval/variants/subagent-value/<name>`；`--config-from` 用主机上 `~/.suga` 的绝对路径，计划里写明取得方式，或经 `cmd /c` 包一层）；T4 明确 `on-hint` 只在 T3 触发规则成立时追加，并写进 T3 完成记录。

### P-6 SUGGESTION：fail-closed 条件里 `attrs.target` 的判定

“预跑中 trace 缺 `attrs.target` 即停”过严：不带 `path` 的搜索本来就没有 `target`（`internal/personal/observe.go:491-505`）。改为“读/搜类事件中至少一个带 `target`，且 `file_read` 事件都带 `target`”。

### P-7 SUGGESTION：T1 与 T2 并行用同一 worktree

两个执行者同时在 `.worktrees/ve` 改文件，会互相打断 `go test ./scripts/eval/`（编译尚未完成的文件），并共享暂存区。建议各开一个 worktree 分支，或 T2 先做、T1 后做；若保持并行，写明每个执行者只提交自己的路径（`git commit -- <paths>`）。

### P-8 SUGGESTION：“旧输出逐字不变”的 golden 要有出处

T1 说“以改动前生成的 golden 比对”，但没有写 golden 文件放哪、由谁在改动前生成。建议先提交一个只加 golden 的提交（用现有 `compare` 测试数据），再改代码，路径写进验证命令。

### P-9 SUGGESTION：完成标准的可观察性

T2 完成标准“我逐条复核 `VERIFY.md`”不可观察；建议改为 `VERIFY.md` 每条带可复跑的命令与输出摘要，并加一个测试读取 `VERIFY.md` 的期望值清单与 `task.yaml` 的 `answer_contains` 一致（防漏核实）。

## 汇总

| 级别 | 数量 | ID |
|---|---|---|
| CORE_BLOCKING | 0 | |
| CORE_CORRECTIVE | 5 | P-1、P-2、P-3（user_visible_effect: true）；P-4、P-5（false） |
| SUGGESTION | 4 | P-6、P-7、P-8、P-9 |

结论：PASS（P-1 至 P-5 在修订时落实；无 CORE_BLOCKING）
