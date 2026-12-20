# Chat interaction reference

Local commands, keys, steering, `!` local commands, model switching, resume preview and delivery of `suga chat` (or plain `suga`). Defaults of the related config keys (`chat.*`) are in `references/config.md`.

## Step limit (`max_steps`)

- A turn uses at most `max_steps` steps (default 240, counted per turn, not for the whole session); at the cap the model is told to answer directly from the information it already has.
- `run --max-steps N` (N at least 1) overrides the setting for that invocation; the environment variable `SUGA_MAX_STEPS` sits between the two.
- Sub-agents use their own `agents.max_steps`.

## Local commands (`/` at the start of a line; `:` works too)

| Command | Effect |
|---|---|
| `/session` | Show the session ID |
| `/compact` | Start a new segment (see "Segments" in `references/sessions.md`) |
| `/quit` / `/exit` | Quit |
| `/diff` / `/diff N` | Show the full file changes of the latest / the N-th change; worker writes are shown by origin (foreground: `[worker: <description>]` plus the diff; background: only the files are listed when it finishes); `chat.diff: false` turns the preview off, `chat.diff_lines` sets the preview line count |
| `/code` / `/code N` | Expand the folded code block of the previous answer / the N-th code block (in order of appearance; `chat.code_max_lines` controls folding) |
| `/add-dir <absolute dir>[:ro\|:rw]` | Add an authorized directory for this session |
| `/dirs` | List the workspace and all additional directories (permission, and origin: startup flag, environment variable, added during the session, out-of-bounds grant, inherited from an earlier session) |
| `/rm-dir <path>` | Revoke one of the additional directories |
| `/image` | List the images waiting to be sent (see "Attaching images" below) |
| `/image <path>` | Attach an image to the **next** user message (repeatable, order kept) |
| `/image clear` | Clear the images waiting to be sent |
| `/queue` | List the queued messages (queue with `Tab` during a turn) |
| `/queue -d <N>` | Delete the N-th queued message (numbering as in the `/queue` list) |
| `/queue clear` | Clear the queue |
| `/checkpoints [N]` | List the write snapshots; `N` shows only the latest N turns. Worker checkpoints are merged in as `w:<label>` (time-ordered), with a closing hint `/undo w:<label>` |
| `/undo [N] [force]` | Roll back the latest N turns that changed files; `force` also overwrites files changed after the snapshot. `w:<label>` undoes all writes of one worker (`w:<label>.<turn>` undoes only a small part of it); while a worker is running, undoing the main turn is refused |
| `/model` / `/model <provider>/<model>` | Show / switch the main model (see below) |
| `/help` / `/help <command>` | List local commands and keys / show the usage of one command only |
| `/usage` | Show the token, cache and cost totals of this process and the session |
| `/skills [--only-names] [-n N]` | List the skills loaded in this session (name, one-line description, origin project/built-in/user, sorted by name); `--only-names` lists names only, `-n N` shows at most N entries and says how many more there are |
| `/context [--files]` | List what the current context consists of and its estimated tokens (system prompt, tool schemas including the number of deferred/loaded tools, resident sections such as rules/memory index/skills, handoff package, history messages), on the same basis as the `context` trace event; `--files` lists only the files the context has loaded (files read by file_read and rule files, most recently used first) |
| `/tasks [-a\|-k <ID>]` | Background tasks: by default the running ones plus the 10 most recently finished; a worker waiting for approval carries an extra `· 等待审批（N）` (waiting for approval); `-a` all, `-k <ID>` kill (several allowed), `-h` usage |
| `/bg <task>` | Dispatch a read-only fork (see the "Fork" section of `references/tools.md`): it runs in the background with the full context of this conversation and only hands back a conclusion, while the main conversation stays usable. It cannot write files, run commands or go online; it refuses to start, and says why, when a host hook is configured, the context is near its limit, the background tasks are full or agents are not enabled |
| `/go [text]` | Start a push-back chain, at most 10 pushes (see "Finish-up hints" below): without text it pushes the evidence or the unfinished plan steps, with text your words are the request. Only usable at the prompt; during a turn it goes back to the input line |
| `/nudge [auto\|hint\|off]` | Show or switch the finish-up check mode of this session (takes effect on the spot during a turn) |

- Every command supports `-h` / `--help` for its usage (argument description and 1–2 examples), e.g. `/queue -h`, `/tasks -h`; `/help <command>` prints the same text. An argument a command does not accept is not ignored; the command's usage is printed instead.
- Commands start with `/`; the old `:` prefix still works (`/quit` and `:quit` are the same). Only names in the command table count after either prefix: a line such as `/d/work/a.go look at this`, `/tmp` or `/ note` is an ordinary message sent to the model.
- Input that starts with a single `:word` (only lowercase letters/digits/hyphens after the `:`) and is not a known command is treated as a "mistyped command": it prints "未知命令 :sessio，是否想用 /session？" (unknown command :sessio, did you mean /session?; up to 3 similar commands by edit distance) and is no longer sent to the model; normal text that starts with a colon, such as `:）`, `: text`, `:中文` or `::1`, is sent as usual.
- The usage text has a single source: the command table in `internal/chat/chat_usage.go` (shared by `/help`, `-h` and Tab completion).

- Directory changes are written into the session, so they apply to later turns of this session and to resumes.
- These commands only take effect from local keyboard input: text delivered by `suga send` or a job runner is always an ordinary message, and a delivered `/add-dir` (or `/quit`) has no effect on the session.
- A command typed during a turn does not steer: `/nudge` and `/queue` take effect on the spot, the others (`/rewind`, `/fork`, `/bg`, `/go`, `/quit`, `/session`, etc.) go back to the input line and run at the next prompt after the turn ends; `Tab` does not queue a command either (only non-command text such as `:)` or `/tmp/x file` is a message as usual).

## Switching the model (`/model`)

- `/model` shows the current provider/model, thinking level, context window and `max_output_tokens`, plus the model keys of `providers.<id>.models` in the config.
- `/model <provider>/<model>` switches the main model from the next turn; Tab completes model names.
- The switch keeps `fallback_models`, is written to the session metadata and recorded as `model_switch` in the trace; `/model` only accepts local keyboard input.
- A resumed session keeps that choice unless `--model` is passed explicitly.

## Attaching images (`/image` and Alt+V)

- `/image <path>` attaches an image to the **next** message: path rules are those of the file tools (workspace, read-only dependency roots, additional directories), with the same validation and scaling as `view_image` (PNG/JPEG/GIF/WebP, long side scaled to `images.max_side`); can be repeated, order kept.
- `Alt+V` reads the system clipboard image directly: with an image it is attached through the same flow as `/image` (a `[已附图 N：宽×高 格式]` note — "image N attached: width×height type" — is shown above the input line); without an image it says "剪贴板里没有图片" (no image on the clipboard); if the model cannot see images it is refused.
- When the current model cannot see images (`vision` not enabled) both ways are refused with a hint to switch using `/model`; sent images are saved to `sessions/<id>/images/` (the database only stores a reference), and old images before the fold boundary in the history are replaced by a text description; when needed, have the model `file_read <Ref>` to read the image (`file_read` reads images; `view_image` is kept only as a hidden alias for one version).
- One-shot attachment from the command line: `suga run --image <path>` (repeatable, order kept) goes through the same validation and scaling, relative paths are resolved against the run's working directory; if the model cannot see images or the image cannot be read it errors out before the turn starts (hint: use `--model` or configure `vision`). `suga send` still delivers text only.

## Input history and completion

- Up/Down history, Ctrl+R incremental reverse search (Enter accepts, Ctrl+G/Esc cancels), and Tab completion of the `:` commands at line start and of the `/add-dir`/`/rm-dir` directories are supported.
- `!` local commands are also recorded in the same history file; delivered messages are not recorded.
- History file: `chat.history`, `chat.history_size` (on by default, at most 1000 entries, the cap counts for the whole file), stored in `$SUGA_HOME/history.jsonl`; only keyboard input is recorded, and it is redacted first. Up/Down by default only walks the entries of the current session (`chat.history_scope: session`; `--resume` back into an old session reaches the inputs it had before), Ctrl-R searches the whole project (the project is the root of the enclosing git repository, or the startup directory when there is no git; starting from a subdirectory counts as the same project), and old records without a session field only appear in Ctrl-R; `chat.history_scope: project` makes both Up/Down and Ctrl-R take the whole project (the old default); `all` puts the current project first and keeps walking into other projects after that.

## Multi-line input

- Under Windows Terminal (1.25 and later) chat requests win32-input-mode before entering line editing (`ESC[?9001h`, config `chat.win32_input_mode: auto|on|off`, `auto` only turns it on when `WT_SESSION` exists): from then on the terminal delivers every key as a record, `Ctrl+Enter`, `Shift+Enter` and `Alt+Enter` all insert a newline in the input, independent of `settings.json`; it is restored (`ESC[?9001l`) when leaving line editing, on Ctrl-C, on leaving chat and around `!` local commands. If the terminal does not know the sequence the keys are still parsed from their original bytes and the behavior is the same as below.
- Otherwise (not Windows Terminal, older terminals, `chat.win32_input_mode: off`): on Windows `Ctrl+J` inserts a newline in the input (Windows Terminal 1.24 also sends `Ctrl+Enter` as a bare LF, confirmed by measuring with `tmp/keyprobe`); on Unix-like terminals use `Alt+Enter` (ESC+Enter), because a bare LF is Enter there.
- Which key reaches the program is decided by the terminal: Windows Terminal keeps `Alt+Enter` for full screen (to use it, rebind or `unbound` it in `settings.json`), `Shift+Enter` usually has the same code as Enter — adding the line `{"keys":"shift+enter","command":{"action":"sendInput","input":"\u001b\r"}}` in Windows Terminal makes it work too.
- `Enter` submits the whole input as one message.
- When the input contains newlines, `Up`/`Down` move the cursor within the lines (keeping the column; if the target line is shorter the cursor lands at its end); pressing `Up` again on the first line (or `Down` on the last line) switches history as usual, and coming back with `Down` restores the whole input.

## Ctrl-C / Ctrl-D at the prompt

- With text on the input line, Ctrl+C only clears that line (no hint, no counting); multi-line input is erased as a whole and the cursor goes back to the start of an empty line.
- On an empty line, one press asks for a second press to confirm; only a second press within 3 seconds quits.
- Ctrl+D quits directly.
- On exit the token usage and the command to resume this session are shown.

## Steering and aborting during a turn (`chat.steering`, on by default)

- While the model works the input line stays usable: the prompt becomes `↳ `, and Enter inserts the sentence into the **running** current turn; the model sees it before its next request (usually right after the tool call result you just saw), and the turn is not interrupted; if the model has already finished its answer, the sentence becomes the next turn.
- `Esc` (or a single `Ctrl-C` when the input line is empty) only aborts this turn — chat keeps running and stays at the prompt, steering that could not be delivered in this turn goes back to the input line for you to press Enter; only two `Ctrl-C` within 3 seconds quit chat.
- With text on the input line `Ctrl-C` only clears that line (as in Claude Code): it neither aborts the turn nor counts towards the two-press quit; on an empty line both meanings are unchanged.
- `Esc` (abort the turn during a turn), `Ctrl-C` at an approval question (cancel the question) and `Ctrl-C` while a local command runs (terminate the command) are all unchanged.
- Keys arrive as bytes, so this does not depend on the console's own Ctrl-C event (ConPTY: Zed, Windows Terminal) — on that path `Ctrl-C` during a turn used to do nothing (suga-nrf2).
- Resident metrics line at the end of a turn (`chat.status_metrics`, on by default): on a color terminal an extra gray line appears under the status line, `cache 82% · ctx 41% · 折叠余量 37% · 后台 2` (the "折叠余量" and "后台" labels mean fold headroom and background) — this turn's cache hit rate (cache read / input tokens), the share of the context window used by the last request, the share still left before the fold is triggered (the segment threshold), and the number of running background tasks. All data comes from the usage and task table of this turn, with no extra model call; items without data are not shown and the whole line is absent when there is no data at all; on a non-terminal or with `NO_COLOR` the output is byte-for-byte the same as before.
- Withdrawing steering: with an empty input line, press `Up` to take back the steering still waiting for delivery: those lines in the output area change to "（已撤回）" (withdrawn), and the text goes back to the input line in its original order, one line per message (cursor at the end); edit and press Enter to steer again; the status line at the end of the turn only counts delivered steering. Steering already taken by a request cannot be withdrawn, and neither can steering from `suga send --steer` (its sender is still waiting for the result).
- During a turn `Tab` **queues the input line until after this turn** (it is not inserted into the current turn, the same queueing semantics as `suga send` without `--steer`): above the input line `[排队] <content>（本轮结束后发送）` (queued, sent after this turn) is shown, after the turn it is sent automatically as the next user message and "（已发送）" (sent) is shown; several can be queued in a row, one per turn in order. `/queue` lists the queued messages, `/queue clear` clears them. When `Ctrl-C` aborts the turn the queued messages are kept and sent after the turn as usual.
- With `chat.steering: false` the old behavior stays during a turn: input goes back to cooked mode, `Ctrl-C` is SIGINT, and interrupting simply exits the whole chat.

## `!` local commands

- `!git status`: runs directly through the local shell (the same shell, working directory and environment as the model's `shell_exec`, no question asked) and shows the output live, without calling the model at all.
- `!!<command>`: runs the same way and attaches the result (command, exit code, output; the output is slimmed and truncated by the tool-result rules) to the context of the next message for the model. Several `!!` accumulate in order; unsent ones are discarded when chat exits.
- A non-zero exit code, a timeout (`tools.shell_timeout_max`) and being terminated by you are noted on a separate line.
- Ctrl-C or Esc during execution only terminates that command (with its process tree), chat stays at the prompt.
- A `!` command typed on the `↳ ` input line of a running turn is not executed; that line goes back to the input line.
- A `--read-only` session can run them too: that mode only restricts the model's tools, not your own shell.
- Every execution records a `local_command` in the trace.

## Resume preview and crash recovery

- When resuming an existing session (`--resume <id>`, or `--session-id <id>` pointing at an existing session), before the first prompt the last model reply with body text of that session is shown: a dim "上一次回复：" (last reply:) tells it apart; if too long only the last 100 lines are shown together with a `suga inspect trace` command; when the last turn was interrupted or failed a sentence "上一回合未正常结束" (the last turn did not end normally) is added. Display only: no model call, no session entry.
- After a process is force-killed (kill -9, crash) the session stays in `running`; at the first prompt input after resuming it is first restored to `open` (shows "上一回合异常中断，已恢复会话" — the last turn was interrupted abnormally, session restored — and the interrupted turn is recorded as `cancelled`) and then a new turn starts normally. Behavior is unchanged when a live process is running that session: it is still refused.
- For the checks when resuming from another directory see `references/sessions.md`.

## Delivery (`suga send`)

- `suga send --session <s> <text>` (or `--text <text>`, one of the two) delivers text into a running chat.
- `<s>` can be a session ID, an ID prefix or a short name: every chat takes a name of the form `<working directory name>-<two random characters>` when it registers (directory name lowercased, only `[a-z0-9-]` kept, e.g. `suga-k7`); the banner and `suga ps` both show it; the name is stored in the session metadata and kept on resume (if another live process holds it, a temporary one is used and explained in the terminal).
- When a selector matches several processes (exit code 2; usually the same session open in two windows), the error lists every candidate with pid, short name, start time and cwd, and nothing is delivered to a guessed one: close the extra window. `chat --resume` refuses to open a session that is already live elsewhere unless `--takeover` is given (see `references/sessions.md`).
- Match priority: full ID > short name > ID prefix; when several processes match the exit code is 2.
- `--steer` inserts the text into the **ongoing** turn (with `chat.steering` on by default): the model sees it before its next request, the same path as a sentence typed at the `↳ ` prompt. When the session is idle, `chat.steering: false` or the turn is ending, the text waits for the next turn as an ordinary delivery and the client prints "未插入当前回合，已排队" (not inserted into the current turn, queued); when the steering inbox of the ongoing turn is full (8 entries) `queue_full` is returned.
- `--wait` returns 0 when the steering is delivered to the model or starts running as its own turn; when the steering is returned (its turn was cancelled/failed, or chat exited first) the exit code is 3.
- With neither of the two arguments: the text waits for its own turn.
- `--id <message ID>` names the message and `--wait-processed` waits for its final state (without an ID one is generated and printed, in the form `id: <ID>`): a repeated ID is not enqueued again within the same receiver process ("at most once"), and the receipt writes `状态：processed` (state: processed; the turn completed), `状态：held` (state: held; a failed turn hands the messages it held over to the user's next turn, with no automatic retry) or `状态：failed` (state: failed; the turn failed/was cancelled, exit code 3; being dropped when the receiver exits is also exit code 3). Without these two arguments the output and exit code are byte-for-byte the same as before.
- When the receiver is idle, queued messages (at most 10) are merged into **one** turn: each one still carries its own origin label, the turn counts by the largest hop count among them, and attached images come along. When the delivery turn fails, messages not yet taken go to `sessionHeld` and are handled together at the user's next input (the terminal says "已排队" — queued).
- The `action=status` of `session_message` (parameters `to` + `id`) can look up the state of a message afterwards (`queued`/`steered`/`processed`/`failed`/`held`/`discarded`); after the receiver restarted or changed process it returns "未知" (unknown).
- Text delivered in any mode is only an ordinary message and is never taken as a command (`/add-dir`, `/quit`, `!cmd` …).

## Sub-agent progress (`chat.agent_progress`)

- Default `summary`: the tool calls of sub-agents are not printed one by one; the waiting status line shows the number of running ones and their call counts by description, and when a sub-agent finishes the total call count and duration are shown next to the result. Several parallel sub-agents are counted separately by name. Background forks (`type: fork` / `/bg`) are also `agent` tasks and are shown with the same counting and summary; their notification at the end carries the report (in full up to 4000 characters, beyond that only the first 12 lines).
- `full` keeps the per-call `  · <tool> <argument summary>` lines (the arguments are again a per-tool summary, unregistered tools still show JSON); `off` hides the per-call progress and the summary, but the call line and the result line of the agent tool itself are unchanged.
- The summary of a foreground sub-agent follows the agent tool result; for a `background: true` sub-agent the summary is shown before the background-task completion notification. The terminal status line reuses the existing spinner/steering line, and over-long content is cut to the terminal width.
## Worker (writable sub-agent) in chat

A worker is `type: worker` of `agent` (see "worker" in `references/tools.md`), and chat is the only entry that asks a person about its calls.

- **Question**: a write/execute call of a foreground worker is asked in chat on the spot, with the origin label `[worker: <description>]` before the question and the diff this call would cause below it; the options are the same as for the main agent's own question (`y`, `a`/`d`, "allow this text for this session", `yes` for dangerous commands, `[r]/[w]/[n]` for outside directories).
- **Background worker**: the request first notifies the main agent (`worker 子 agent 有待批准的请求，它在等回答：` — "worker sub-agent has requests awaiting approval, it is waiting for an answer:", listing request id, layer and tool one by one), and the main agent hands it over with `task approve` / `task deny`; after it is answered, the question is again asked in chat, and the task in the prompt is the worker's task.
- **`/checkpoints`**: worker checkpoints are merged with the main session's checkpoints as `w:<label>` and sorted by time, with a final line hinting at the labels that can be undone (`撤销某个 worker 的写入：w:w1 (/undo w:<标签>)` — "undo the writes of a worker: ...").
- **`/undo w:<label>[.<turn>]`**: only restores the files this worker wrote, the main session's own changes stay untouched; the label is the first 6 characters of its child session ID (with `sg_` removed), with a `-2`, `-3` suffix on collisions, and `.<turn>` takes its n-th turn. Undoing a worker that is still running is refused (wait for it to finish or `/tasks -k` first), and `/undo` of the main turn is also refused while a worker is running; `/rewind` is still blocked by running background tasks as before, and after it runs the worker checkpoints that still exist after the rewind point are listed together with a hint `/undo w:<label>`.
- **`/tasks`**: a worker row waiting for approval carries `· 等待审批（N）` (waiting for approval), and it can be terminated with `-k` at any time (in-flight requests are voided with it).
- **`/diff`**: writes of a foreground worker are shown as a diff by origin `[worker: <description>]`; a background worker, when it finishes, only lists the files it wrote according to the task label `files`.

## Startup hint and tool call lines

- The startup hint lists only the commands used every turn (`/session`, `/compact`, `/diff`, `/quit`/`/exit`, `/help` and the newline key); `/add-dir`/`/dirs`/`/rm-dir`, `/checkpoints`, `/undo` work and complete as before, see `/help` for the full list.
- The first line of a tool call shows content per tool instead of the argument JSON: `file_read` shows the path (several separated by `, `, with `:from-to` appended when offset/limit are present), `shell_exec` shows the command itself (multi-line shows only the first line with `…` added, with a short note when timeout/background/every/watch_paths are present), `file_write` path plus bytes/lines, `file_edit` path plus the number of edits, `file_remove`/`view_image` the path, `file_list` directory and depth, `file_find` pattern plus directory, `file_grep` the `"pattern"` plus directory/glob, `file_symbols`/`file_refs` the symbol (with path), `web_fetch` the URL, `web_search`/`tool_search`/`session_search` the query, `recall` the ref, `skill` the skill name, `memory` the action plus title, `agent` the sub-agent type plus the task (noting background), `session_message` `list` or `→ <peer> "<first line of text>"`.
- Paths inside the workspace are shown relative (those outside the workspace and under read-only dependency roots stay as they are); tools without a registered summary (such as `update_plan` and MCP tools), arguments that cannot be parsed, or an empty summary still show the original argument JSON.
- The summary and the JSON are truncated at the same width (`callArgsLimit`), and sensitive values go through `redact` too; the progress lines of sub-agents (`chat.agent_progress: full`) use the same summaries. Display only: `run`, stream-json, ACP, trace and transcript still carry the full argument JSON.

## Finish-up hints (`agents.nudge`)

- After a turn ends normally, suga looks at the evidence the turn left according to two rules: N1 files were changed but `shell_exec` was not run afterwards, or the session plan still has unfinished items; N2 the answer ends by saying "next I will go ... / let me first run ... / I'll check…" without a tool call (ending with a question does not count).
- chat **only hints** by default: on a hit a gray hint line is shown under the answer (`⚠ 最后修改 a.py 之后没有运行测试/构建等检查命令；结尾说接下来我去跑测试 · /go 让模型继续` — "after the last change to a.py no test/build check command was run; the ending says next I will go run the tests · /go lets the model continue"; every piece of evidence is stripped of control sequences and cut to 120 characters), and the same hint is written to the `nudge` event of the trace (`action=hinted`); whether to continue is up to you.
- `/go`: lets the model continue. Without text, if the last turn has evidence, the evidence (the `[收工检查]` — "[finish-up check]" — that is byte-for-byte the same as a `run` push-back) is pushed to the model as one turn, otherwise the unfinished steps of the plan are pushed; if neither exists it shows "没有可继续的内容" (nothing to continue); with text (such as `/go 批准实施` "go ahead and implement", `/go 继续` "continue") your words are the request as they are, and the unfinished plan steps and the evidence of the last turn are attached as a separate `[suga 附]` message ("[suga note]"), not entering the timeline or the "most recent user request". Evidence expires at the start of a new turn and after `/compact`/`/rewind`/`/undo`; typing `/go` during a turn goes back to the input line.
- **The `/go` push-back chain**: `/go` (with or without text alike) opens a chain; after each turn in the chain ends it automatically decides to push again or stop, at most 10 pushes (a `/go` without text counts as the 1st). The push-back content is taken in this order: rule evidence (not limited by the bucket cap of auto), the unfinished steps of this chain's plan, the `continue` of the `stall` judgment; under `/nudge off` only plan steps are used. Every automatic push shows a light-blue line `↻ /go 自动推回（第 N/M 次）：<evidence>` ("/go automatic push-back (N/M): ..."; N counts only the chain's own pushes; a `/go` without text takes the 1st of the 10, in which case M is 9). Stop reasons (shown as `⏹ /go 已停止：<reason>（自动推回 N 次）` — "/go stopped: <reason> (N automatic pushes)" — and the trace records a `nudge` event with `name=go`, `action=go_stopped`, `reason` and `pushes`): `cancelled` (Esc etc.; not shown when chat exits), `failed`, `cut` (truncated/wrap-up/yield/empty answer), `user` (steering, Tab queueing, `/nudge` changing the mode during the turn), `pending` (a delivery or a task notification that wakes chat is pending), `denied` (a tool call was refused), `asks` (the answer ends with a question or waits for input), `plan_done` (all of this chain's plan is complete; an old plan that was already complete when the chain opened and was not touched does not count), `limit`, `no_progress` (2 consecutive turns without progress: with a chain plan the completed step count or step list is looked at, without a plan whether there was a successful tool call), `judge_done`/`judge_wait`/`judge_error`, `done` (nothing to continue). After the chain stops auto does not push again until your next keyboard input.
- `/nudge [auto|hint|off]`: without an argument it shows the current mode and its source (config/this session). `hint` only hints (default); `auto` pushes back automatically on **the turn chain you opened from the keyboard** like `run` does (same caps as `run`: promise 2 times, `unverified_write` and `plan_open` 1 time together; no push when the answer ends with a question, when there is steering or Tab queueing, or for turns opened by deliveries/Stop replies/session messages; before pushing it interrupts the wait of the Stop hook and merges the reply into the push-back turn; a push-back turn can be Ctrl-C'd, and after cancellation or failure there is no further push); `off` does no check and writes no trace. `/nudge` during a turn takes effect on the spot. `agents.nudge off` takes precedence over everything, and then `/nudge auto` has no effect. The starting mode is decided by `agents.nudge_chat` (`hint`/`auto`, default `hint`).
- `run` injects one turn to push the model back (N2 at most 2 times, N1 at most 1 time, N1 skipped with `--verify`), `agents.nudge off` turns all of it off; chat push-back only happens with `/go` (a push-back chain) or `/nudge auto`.
- **Stopped-midway judgment** (`agents.nudge_judge`, default `on`): under `/nudge auto`, when the rules have no evidence to push, the turn has a successful tool call, the answer does not end with a question and you have nothing queued or steered, after the answer is displayed a small model is asked to judge whether the model just stated a next step and stopped (spinner "判断是否中途停下…" — judging whether it stopped midway…). Only a `continue` verdict pushes back (kind `stall`, sharing the cap of 2 with N2); a timeout (20 seconds), an error, `done`/`wait` do not push back. With `chat.steering` on, Esc or a single Ctrl-C cancels the judgment without leaving chat; if during the judgment Tab queueing, steering or `/nudge` changes the mode, the push-back is abandoned and only the hint line is shown (the evidence is left for `/go`). With `chat.steering` off keys cannot be read during the judgment, and a single Ctrl-C is SIGINT and quits chat. Hint mode and ACP do not judge. The thinking level of the judge model can be overridden with the protected `models.judge_thinking` (the external-origin verdict uses it too). The judge model (`models.judge`, else `models.compact`, else the main model) is sent the redacted request, about the last 600 characters of the answer and the tool summary.
- `/go` without text, with no evidence and no unfinished plan: if the session already has turns it sends the generic "[继续] 请接着上一回合没做完的工作继续；已经做完时说明结果后结束。" ("[continue] please carry on with the work left unfinished in the last turn; if it is done, state the result and finish."; trace rule `go-continue`, counted against the cap of 2 of N2); a new session without turns yet still shows "没有可继续的内容".

## Notifications and terminal display

For the notification at the end of a long turn or while waiting for approval (`chat.notify`, `chat.notify_after`), markdown rendering, the spinner, input highlighting, the terminal title and other display switches see the `chat.*` section of `references/config.md`.

## Code blocks and tables

- The Markdown colors of chat follow `chat.theme` (`references/config.md` has the full description): dark uses the default palette (headings bold cyan `1;36`, inline code bright yellow `93`), light is a set for light terminal backgrounds (headings bold blue `1;34`, inline code magenta `35`, code keywords blue `34`, and the light gray `90` of quotes and code fences changes to the normal foreground color).
- Code blocks are colored by fence language (`chat.code_highlight`, on by default): comments, strings, numbers and keywords in four classes with 16-color ANSI, everything else keeps the terminal's own color; go/python/javascript・typescript/shell/json/yaml/sql/rust/java/c・cpp and their common aliases are supported. While streaming it colors line by line, a block comment continues across lines, inline strings and line comments do not cross lines; an unknown language, a non-terminal or `NO_COLOR` gets no coloring.
- After a code block exceeds `chat.code_max_lines` (default 40, `0` means no folding) lines it prints no more, and at the end hints `… 还有 N 行（/code 查看全部）` ("... N more lines (/code shows all)"); `/code` expands the most recent folded block, `/code N` expands the N-th block of the previous answer.
- GFM tables (header row + `|---|` separator row) are aligned by display width (a Chinese character counts as 2 columns), the header is bold and the separator uses `─`; a table wider than the terminal is output as is, without truncation.
