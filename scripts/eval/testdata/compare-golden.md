# 评测对比（variants）

生成：`--variant` 对比，2 个 variant，共 4 条结果。状态含义:
PASS/FAIL=通过/失败判定；TIMEOUT=运行器侧超时（error 含 deadline）；p/n=多轮部分通过。

## variant 总览

| variant | 通过 | 平均 CALLS | 平均 prompt(in+缓存) | 平均未缓存输入 | 总 prompt | 缓存命中% | steady 命中% | steady 复用% | 平均耗时 | 平均 turn/compact/fault | WEB |
|---|---|---|---|---|---|---|---|---|---|---|---|
| v1 | 2/2 | 4.0 | 105 | 80 | 210 | 16.5 | - | - | 6.0s | 5.5/0.2/0.1s | off |
| v2 | 1/2 | 3.0 | 85 | 55 | 170 | 21.5 | - | - | 3.5s | 3.2/0.0/0.0s | off |

## 逐任务对比

| task | v1 | v2 | 结果不一致 |
|---|---|---|---|
| task-a | pass c=5 p=150 8.0s | pass c=4 p=140 6.0s | - |
| task-b | pass c=3 p=60 4.0s | timeout c=2 p=30 1.0s | **是** |
