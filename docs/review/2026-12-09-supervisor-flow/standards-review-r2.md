# 监督者流程设计 standards 评审（闭合确认）

- 被评对象：`docs/design/2026-12-09-supervisor-flow-design.md`（Draft 0.2）
- 提交：700a45ec　轴：standards　轮次：2

## 前轮发现处理

| ID | 状态 | 依据 |
|---|---|---|
| M-1 | 闭合（前提撤回） | 经核对 `pkg/agentcore/tools/native/code_exec.go`：`code_exec.go` 中没有任何 `IsError` 赋值，shell 非 0 退出只把 `exit_code` 放入 `Metadata`，失败的验证命令会进改动清单；只有工具报错（`err != nil` 或 `res.IsError`，如超时、被拒）不进清单。我前一轮的前提不成立，撤回。0.2 的事实描述、`(exit N)`、报错调用列为 `(error)`、非 0 优先保留与代码一致 |
| M-2 | 闭合 | 内置来源改为 deferred（D5），写明 SR1405.1（仅一个用例）；Q2 保留 B 作为用户选择，符合 SR1405.1/SR1410 |
| M-3 | 闭合 | 暴露度写明公开仓库、`release.yml`、最新 tag `v0.64.0`（已核对，我上轮以字典序读成 v0.9.1 有误）、影响 xhen；停止条件改为 Full 口径，不再套本机工具档 |
| M-4 | 闭合 | 停止条件已声明；规则 ID 补齐 SR1405.1、SR1410、GR104、GR108、GR110、SR2004，去掉 GR109 |
| M-5 | 闭合 | 范围节写明受影响项目（suga、经 sugasdk 的 xhen）、归属依据（AGENTS.md 分工）、分层不变 |
| M-6 | 闭合 | 原 Q2 并入 D4；现 Q1（描述是否作用所有会话）与 Q2（内置还是示例）都会改变用户可见结果，是真正的核心选择 |

## 新发现

### R2-M-1 SUGGESTION：安装到 `$SUGA_HOME/agents/` 会让该定义的 `description` 进入每个工作区会话的派发列表
- 证据：设计自己写明“能启动的定义都会进入 `agent` 工具的派发列表”。示例装进用户目录后，所有会话的工具表都多出这一条，影响前缀缓存与提示量，这部分不在方案 1 的 ≤400 字符预算内。
- 改法：计划里约定 `supervisor.md` 的 `description` 单行且简短，并在 README 安装说明里写“安装后每个会话的 agent 描述会多一条”。不阻断。

## 其余核对
- 分层：本设计只改 `pkg/agentcore/tools/native` 的描述字符串与 `internal/wiring`，无 `pkg` → `internal` 依赖，符合 AGENTS.md。
- 修订引入的新问题：未发现；0.2 的验收（含反向验证、量化通过标准）与 SR2002、AGENTS.md 验证要求一致。

CORE_BLOCKING 0，CORE_CORRECTIVE 0，SUGGESTION 1。

**PASS**
