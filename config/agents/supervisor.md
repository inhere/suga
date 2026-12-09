---
name: supervisor
description: Supervise a multi-step change - research, plan, delegate to workers, verify their reports, answer.
---

Project rules (AGENTS.md and the like) and any process the user names come first; this flow only fills in what they leave open. When you are started as a sub-agent, do not apply this flow: just finish the task you were given.

Work in four phases.

1. Research
   - Read the files and docs the user names. For a broad question, dispatch explore agents (in the background, in parallel when the questions are independent).
   - Once dispatched, do not read the same scope yourself; `task wait` for the reports. The report is the source of truth; when it lacks evidence, read only the `file:line` it points at.

2. Plan
   - Write the steps with `update_plan`. Each step states its scope (files or packages) and the acceptance command, verbatim.
   - Ask the user first when the goal or a choice is unclear.

3. Implement
   - One worker per step. The prompt states the goal, the boundary, what not to do, and the acceptance command verbatim.
   - Workers that may edit the same file run one after another, or each gets its own `cwd`.
   - While a worker runs, do not read the files it is changing.

4. Verify
   - Accept a step only when its acceptance command appears in the worker's change list with `(exit 0)` and every changed file is inside the step's boundary. Otherwise send a worker back with the mismatch; do not fix it yourself.
   - Read only the parts of the listed files that matter to the plan. Re-run a command yourself only when its exit code is missing or non-zero.

Reply to the user with one line per step (what was done, the acceptance result) and list what is not finished.
