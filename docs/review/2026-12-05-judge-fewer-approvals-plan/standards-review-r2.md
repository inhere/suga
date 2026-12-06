# 实施计划评审：用判断模型减少不必要的审批（规范轴，第 2 轮）

- 评审对象：`docs/plans/2026-12-05-judge-fewer-approvals-plan.md` Draft 0.2，commit `d83d3f28`
- 轴：规范轴（中央开发规范 plan-contract / plan-closure / plan 模板 1.3.1，仓库 `AGENTS.md`，工作区约定）
- 轮次：2（闭合轮）
- 思考模式：RIGOROUS；范围：只核对第 1 轮发现的闭合情况与 0.2 新增内容，不重审设计
- 结论：**PASS_WITH_CORRECTIONS**：无开放 `CORE_BLOCKING`；第 1 轮 `CORE_CORRECTIVE` S-1～S-4 全部闭合；新增 `CORE_CORRECTIVE` 1 条（S2-1，`user_visible_effect: false`），`SUGGESTION` 4 条（S2-2～S2-5）
- 机器校验：`idevstd script validate_document --kind plan <plan>` → `ok: true, errors: []`（输出在工作区 `tmp/idev-std/r2-validate.txt`）

## 第 1 轮闭合表

| ID | 类别 | 状态 | 依据（0.2） |
|---|---|---|---|
| S-1 runtime.go 行数上限 | CORE_CORRECTIVE | 闭合 | T3 文件与完成标准改为“净增 ≤8 行且总行数 ≤1000”（第 125、148 行）；fail-closed 增加“超 1000 行先移到 `memory_judge.go`，仍超则停止”（第 79 行）；新增内部字段只占 `Options` 一个字段、类型定义在新文件。当前 988 行，余量足够。T7 未单列 `wc -l`，但 T3 完成标准已可核对，不再要求 |
| S-2 schema 同步 | CORE_CORRECTIVE | 闭合 | T2 文件含 `schema/config.schema.json`，动作含 `make schema`，验证 `-run` 含 `ConfigSchemaUpToDate`，完成标准写明 schema 枚举含 `judge` |
| S-3 feat/nf 追溯与授权 | CORE_CORRECTIVE | 闭合 | 按方案①：“输入与批准证据”引用授权（issue `suag-5qb4`、plan `plan-20261205-214428-af56e8a0` T2），可追溯表加一行指向 T7 与 `decide_judge_cache_test.go`。引用文字非原话，见 S2-3 |
| S-4 完成总结与任务书约束 | CORE_CORRECTIVE | 闭合 | “完成 Gate”加 ≤8 行完成总结六项与 retrospective 提示；“前置检查”加“任务书必带约束”清单（assert/t.Run、注释、≤1000 行、分层与 `TestLayering`、禁删注释与无关重排、禁 web_fetch、`--sync`、不在 GIT_DIR 环境跑测试、只提交自己的文件）；T3 验证含 `./pkg/agentcore/` 的 `Layering`（`pkg/agentcore/layering_test.go:84` `TestLayering` 存在）。遗漏“放开 go.mod/go.sum”一项，本计划预期不加依赖，降为 S2-4 建议 |
| S-5 运行目录相对 Git root | SUGGESTION | 闭合 | 统一声明运行目录为 worktree 根（“即该 worktree 的 Git 根”），各命令去掉 `cd` 前缀 |
| S-6 T6 用主机凭据调用外部模型 | SUGGESTION | 基本闭合 | 人工 Gate 1 写明 T6 调用外部判断模型、凭据不读取不打印。未点明“15 条脱敏真实记忆样本会发给该服务”，见 S2-2 |
| S-7 公开 API fail-closed 边界 | SUGGESTION | 基本闭合 | fail-closed 改为“除 CAP-03 外的 `pkg/agentcore` 公开 API → Semantic Amendment”。CHANGELOG 是否记公开接口新增未写，见 S2-4 |
| S-8 Windows ConPTY ptye2e | SUGGESTION | 未闭合 → 升级为 S2-1 | T4 写“Windows ConPTY 在 T7 随主机 `make smoke-go` 跑”，但 T7 未执行该命令 |
| S-9 ledger schema 与“绑定前询问”用例 | SUGGESTION | 部分闭合 | T3 已加“host 未绑定 → 直接 ask”用例与追溯行；review budget（第 18 行）仍未写 ledger schema 2.2.0。保留为建议，不影响本轮结论 |

## 已核对且符合的新内容

- 修订记录：0.2 一行如实对应 diff 中的主要语义变化（schema、行数、`CanAsk`、单独构造、门控纯函数、顺序执行、追溯、skill 文档、feat/nf 授权、完成总结、`RecordEvent`、T4 不改 Makefile）；版本随语义变化递增，状态 `Draft 0.2 / 待人工计划批准`。摘要漏列 Gate 1 的 T6 说明与 fail-closed 公开 API 例外两处，属记录完整性小缺口（S2-5）。
- 范围未静默扩大：
  - `AskProbe` 公开可选接口与 `BindableAsker.CanAsk()`：设计 0.3 决策 7 原文“chat 的 asker 增加一个可选的探测接口（能否询问）”，设计“验证”列“能否询问的探测”，属设计范围；CAP-03 写明搜索候选、部分复用的缺口（绑定期间输入源可能已关闭，`internal/chat/ask.go:103-114` 对 `terminal == nil` 与 `s.closed` 都返回 `ErrCannotAsk`）、owner 扩展方式与兼容性；fail-closed 对其余公开 API 改动设 Semantic Amendment。
  - `internal/chat/ask.go` 的 `chatAsker.CanAsk()`：是上述探测接口在 chat 的实现，读取已有 `mu` 守护的 `terminal`/`closed`，不新增依赖；在设计范围内。
  - CAP-04 由新增 `RecordMemoryJudge` 改为直接复用 `Runner.RecordEvent`（`internal/personal/observe.go:611`），缩小了改动面。
- Capability Discovery：三表 heading 与列名不变，`CAP-01`～`CAP-05` 唯一，`NONE` sentinel 合规；新增的 `memoryDecider` 小接口、`memoryJudgeEnabled` 纯函数都在既有 owner（`internal/wiring` 新文件）内，不构成新 Module。表仍闭合（`CAP-01` 搜索候选的小缺口见 S2-4）。
- 波次与全量检查：四波次顺序执行；focused 命令在任务内；波次 2 末 `go test -race ./internal/... ./pkg/...` 一次；完成 Gate（T7）全量 race、staticcheck、`make smoke-go`、Windows `go test ./...` 各一次，符合 SR1407。
- 执行方式：单 worktree、单执行者、git 用参数不用环境变量，规避了共用 index 与 `GIT_DIR` 测试污染；每任务一个提交且下一任务前审查 `diff --stat`。
- 人工 Gate：仍为计划批准、当前执行请求、外部动作三项（本计划无 push/发版），符合最小集合。
- 完成总结：六项齐全，写入 gofer plan 与 issue 评论，附 retrospective 提示。
- `host_or_non_offline_action=REQUIRED` 恰一处，位置正确。

## 新发现

### S2-1 T4 声称 Windows ConPTY 冒烟在 T7 跑，T7 实际没有这一步

- 类别：CORE_CORRECTIVE（计划合同“每个任务的精确验证命令/证据”；AGENTS.md“ptye2e 是 Linux 与 Windows ConPTY 同一套”）；`user_visible_effect: false`
- 处置：修订计划
- 证据：T4 验证（第 155 行）写“Windows ConPTY 在 T7 随主机 `make smoke-go` 跑”；T7 动作（第 178 行）主机侧只有 `go test ./...`、合并、`make install`，验证与完成标准也没有主机 `make smoke-go`。按现文执行，会在完成总结中出现一条无人执行的验证声明。仓库已有先例（`docs/plans/2026-11-30-chat-go-nudge-plan.md:310` 主机跑 `go test ./...` 与 `make smoke-go`）。
- 建议修法：T7 动作加“主机 Windows（gofer exec job，只写 `tmp/`）worktree 根 `make smoke-go`（或 `go test -tags ptye2e -count=1 ./test/ptye2e/`）”，验证写退出码 0；或删去 T4 的这句并写明不跑的理由。改动只涉及验证，不需要重开评审轮。

### S2-2 Gate 1 未点明真实记忆样本会发给外部服务

- 类别：SUGGESTION
- 证据：T6 动作“另取会话库 15 条真实新增脱敏后只在 `tmp/` 跑”，这些样本会作为判断材料发给 `models.decision` 的外部服务；Gate 1 只写了凭据调用。
- 建议修法：Gate 1 补半句“含 15 条脱敏后的真实记忆样本，结果只存 `tmp/`，不入库”。

### S2-3 feat/nf 授权引文不是原话

- 类别：SUGGESTION
- 证据：计划第 40 行与可追溯表引号内为“1+2 后再做 3”；issue `suag-5qb4` 评论原文为“下一批做 1+2（decide 耗时、命令检查），之后做 3”。意思一致，但引号内应为原话。
- 建议修法：改为原文或去掉引号写“用户 2026-12-05 在 issue `suag-5qb4` 指定下一批先做 decide 耗时”。

### S2-4 判断模型构造的写法与 CAP-01 搜索候选不一致；任务书约束与 CHANGELOG 两处小缺口

- 类别：SUGGESTION
- 证据：
  - T3 写“用 `newDecisionJudge(settings)`（经 `newDecisionJudgeFn`，即 feat/nf 的缓存）”。feat/nf 后 `newDecisionJudgeFn = cachedDecisionJudge`，该变量注释写明是 Decide 的测试接缝（`internal/wiring/decide.go:29-31`，`decide_test.go` 会改写它），缓存注释也只说明 SDK `Engine.Decide` 的用途。到底调 `newDecisionJudge`、`cachedDecisionJudge` 还是借 Decide 的接缝，文字有两种读法；`CAP-01` 的 searched_candidates 也没列 `decide_judge_cache.go`。
  - 任务书约束漏了第 1 轮列出的“suga job 放开 `go.mod/go.sum`”（本计划预期不加依赖，影响小）。
  - `AskProbe` 是 `pkg/agentcore/tools` 新公开接口，xhen 经 SDK 可见；T5 的 CHANGELOG 未写是否记一笔。
- 建议修法：T3 写明直接调用 `cachedDecisionJudge(settings)`（或 `newDecisionJudge`），不经 Decide 的测试接缝，必要时同步缓存注释；CAP-01 搜索候选补 `decide_judge_cache.go`；任务书补 go.mod/go.sum 一项；T5 CHANGELOG 动作补“公开包新增可选接口 `tools.AskProbe`”。

### S2-5 修订记录摘要漏列两处语义变化

- 类别：SUGGESTION
- 证据：0.2 的 diff 还改了人工 Gate 1（T6 外部调用，对应 S-6）与 fail-closed 公开 API 例外（对应 S-7）、T4 改为仿 `chat_memory_test.go` 的不可信构造，修订记录摘要没有提及。
- 建议修法：下次修订时一并补入摘要；不需单独递增版本。

## 本轮结论

无开放 `CORE_BLOCKING`。第 1 轮 S-1～S-4 已闭合；S2-1 为一处验证缺项，修订后无需再开评审轮（ledger 2.2.0：本轮无 `CORE_BLOCKING`，S2-1 `user_visible_effect: false`，不触发纠正确认轮），修订按“未复核修订”在计划 Gate 披露即可。
