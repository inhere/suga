# 评测对比（variants）

生成：`--variant` 对比，2 个 variant，共 4 条结果。状态含义:
PASS/FAIL=通过/失败判定；TIMEOUT=运行器侧超时（error 含 deadline）；p/n=多轮部分通过。

## variant 总览

| variant | 通过 | 平均 CALLS | 平均 prompt(in+缓存) | 平均未缓存输入 | 总 prompt | 缓存命中% | steady 命中% | steady 复用% | 平均耗时 | 平均 turn/compact/fault | WEB |
|---|---|---|---|---|---|---|---|---|---|---|---|
| a | 1/2 | 7.0 | 1650 | 650 | 3300 | 45.0 | 90.0 | 94.7 | 10.5s | 9.5/0.0/0.0s | off |
| b | 2/2 | 5.0 | 1460 | 410 | 2920 | 70.0 | 90.0 | 94.7 | 7.2s | 6.8/0.1/0.0s | off |

## 按桶命中率（steady = 段内未变上下文，目标 95%）

| bucket | a | b |
|---|---|---|
| segment_start | 0.0 | 0.0 |
| steady | 90.0 | 90.0 |
| overall | 50.0 | 50.0 |

## 按桶前缀复用率（复用 = cache read / 上次可缓存前缀，目标 steady 95%+）

| bucket | a | b |
|---|---|---|
| steady | 94.7 | 94.7 |
| overall | 94.7 | 94.7 |

## 逐任务对比

| task | a | b | 结果不一致 |
|---|---|---|---|
| t1 | 1/2 pass c=7.0 (6-8) p=3300 10.5s (9.0-12.0s) | 2/2 pass c=5.0 (5-5) p=2920 7.2s (7.0-7.5s) | - |
