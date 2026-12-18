// API 数据模型：以后端 Go 结构体的 json tag 为准（internal/web/dto.go、stream.go、internal/personal 的
// trace_timeline.go / issues.go / traceweb.go）。字段可选性对应 Go 的 omitempty；没有 omitempty 的字段
// 后端始终输出。前端各视图只通过这些类型访问数据。

export type OriginKind = "chat" | "run" | "acp" | "agent" | "sdk" | "web";
export type HostKind = "none" | "web_self" | "chat" | "web_other" | "acp";

export interface Info {
  version: string;
  suga_home: string;
  start_dir: string;
  lang: string;
  models: string[];
  default_model: string;
  approvals: string[];
}

export interface ModelOption {
  ref: string;
  label?: string;
  default?: boolean;
}

// projectDTO（GET /api/projects 的 projects 项）。
export interface Project {
  cwd: string;
  session_count: number;
  updated_at: string;
  running: boolean;
}

export interface ProjectsResponse {
  projects: Project[];
}

// hostDTO：当前宿主的快照。kind/pid/state/deliverable/takeoverable 来自 Go；
// frontend（T13/T14 的 web_self 扩展）与 pending 目前 Go 端尚未输出，保留可选供后续接口使用。
export interface SessionHost {
  kind: HostKind;
  pid?: number;
  state?: string;
  deliverable: boolean;
  takeoverable: boolean;
  // Go 的 hostDTO 不含 frontend/pending；阶段与待答项由流的 session.state 与 pending 事件带来。
  frontend?: FrontendState;
  pending?: PendingItem[];
}

/** host 字段兼容对象（Go hostDTO）与字符串两种形态（旧假数据/便于实现调整时前端少改）。 */
export type HostField = SessionHost | HostKind;

export function hostKind(host: HostField | undefined | null): HostKind {
  if (!host) return "none";
  if (typeof host === "string") return host;
  return host.kind || "none";
}

export function hostInfo(host: HostField | undefined | null): SessionHost {
  if (!host) return { kind: "none", deliverable: false, takeoverable: false };
  if (typeof host === "string") return { kind: host, deliverable: false, takeoverable: false };
  return { ...host, kind: host.kind || "none" };
}

// usageDTO（会话头 usage；Go 无 omitempty，字段始终输出）。
export interface UsageSummary {
  calls: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  cost_usd: number;
}

// sessionItemDTO（GET /api/sessions 的 sessions 项）。
export interface SessionListItem {
  id: string;
  title: string;
  cwd: string;
  status: string;
  origin: OriginKind | string;
  short_name?: string;
  parent?: string;
  created_at: string;
  updated_at: string;
  host: SessionHost;
  children: number;
  error_count: number;
}

export interface SessionsResponse {
  sessions: SessionListItem[];
  /** 下一页游标；到末页时 Go 省略该字段。 */
  next_before?: string;
}

// sessionHeaderDTO（GET /api/sessions/{id} 与流 session 事件的 session）。
export interface SessionInfo {
  id: string;
  title: string;
  cwd: string;
  status: string;
  origin?: OriginKind | string;
  short_name?: string;
  parent?: string;
  model?: string;
  created_at: string;
  updated_at: string;
  turns: number;
  usage: UsageSummary;
  issue_count: number;
  host: SessionHost;
}

export interface FrontendState {
  phase: "idle" | "turn" | "waiting" | "stop_wait";
  // 只带当前等待的问题（qid/call_id）；完整待答项由 pending 事件带来。
  waiting?: { qid?: string; call_id?: string };
  queue?: { steer?: number; follow_up?: number; deliveries?: number; held?: number };
  tasks?: { running?: number };
  session_id?: string;
  model?: string;
  mode?: string;
  title?: string;
  cwd?: string;
}

export type QuestionKind =
  | "tool_approval"
  | "rule_persist"
  | "outside_dir"
  | "danger"
  | "external_origin"
  | "trash_overflow"
  | "memory_write";

export type OptionCategory = "allow_once" | "allow_always" | "reject_once" | "reject_always" | "choice";

export interface QuestionOption {
  reply: string;
  label: string;
  category: OptionCategory;
  default?: boolean;
}

export type PendingState = "open" | "answered" | "cancelled";
/** 页面本地状态：other_tab 只由 409 answered 或流里的 answered 结束帧派生，Go 不发送它。 */
export type PendingViewState = PendingState | "other_tab";

export interface PendingItem {
  qid: string;
  call_id?: string;
  kind: QuestionKind;
  tool?: string;
  details?: string[];
  source?: string;
  prompt: string;
  diff?: string;
  options: QuestionOption[];
  state?: PendingViewState;
  answer?: string;
}

// ---------- 条目与事件 ----------

// entryDTO（entries 列表、增量、流 entries 与 /entries/{seq}/body）。
export interface Entry {
  seq: number;
  turn_id?: string;
  type: string;
  created_at: string;
  role?: string;
  content?: string;
  reasoning?: string;
  call_id?: string;
  tool?: string;
  args?: Record<string, unknown>;
  is_error?: boolean;
  batch?: string;
  notice?: boolean;
  steer?: boolean;
  raw?: unknown;
  truncated?: boolean;
  full_len?: number;
}

// entriesResponse（GET /api/sessions/{id}/entries）；next_before_seq 为 0 时 Go 省略。
export interface EntryPage {
  entries: Entry[];
  next_before_seq?: number;
}

export interface EntriesResponse {
  entries: Entry[];
  next_before_seq?: number;
}

/** 单条全文接口返回的同样是 entryDTO。 */
export type EntryBody = Entry;

export interface EntriesParams {
  before_seq?: number;
  turns?: number;
  since_seq?: number;
}

export interface EntrySeqsParams {
  since_seq?: number;
  since_event?: number;
}

// eventDTO（GET /api/sessions/{id}/events 与流 events 事件）：时间字段是 started_at，
// 带 session_id，没有关联条目列表（关联条目只在时间线行与 TraceView 里）。
export interface SessionEvent {
  id: number;
  session_id?: string;
  turn_id?: string;
  kind: string;
  name: string;
  status: string;
  started_at: string;
  duration_ms: number;
  ttft_ms?: number;
  input_tokens?: number;
  output_tokens?: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
  error?: string;
  attrs?: Record<string, unknown>;
}

export interface EventsResponse {
  events: SessionEvent[];
}

/** 单条事件详情：eventDTO 字段 + 检查器需要的关联条目与任务跳转 id。 */
export interface EventDetail extends SessionEvent {
  entries?: number[];
  launcher_id?: number;
  task_event_id?: number;
}

// webEvent（GET /api/sessions/{id}/trace 的 TraceView.events）：时间字段是 start，带 entries；
// 与 /events 的 eventDTO 是不同形状，分开类型。
export interface TraceViewEvent {
  id: number;
  turn_id?: string;
  kind: string;
  name: string;
  status: string;
  start: string;
  duration_ms: number;
  ttft_ms?: number;
  input_tokens?: number;
  output_tokens?: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
  error?: string;
  attrs?: Record<string, unknown>;
  entries?: number[];
}

// ---------- 时间线（T03） ----------

export type TraceTimelineKind =
  | "turn"
  | "model"
  | "tool"
  | "denial"
  | "agent"
  | "task"
  | "context"
  | "schedule"
  | "hook"
  | "steer"
  | "local_command"
  | "guard"
  | "session"
  | "approval_rule"
  | "memory"
  | "other";

export interface TraceTimelineRow {
  kind: TraceTimelineKind;
  event_id: number;
  session_id?: string;
  turn_id?: string;
  event_kind: string;
  name: string;
  status?: string;
  error?: string;
  source?: string;
  started_at: string;
  duration_ms: number;
  ttft_ms?: number;
  wait_ms?: number;
  issue?: boolean;
  retry?: boolean;
  attrs?: Record<string, unknown>;
  entry_seqs?: number[];
}

export interface TraceTimelineSummary {
  turns: number;
  model_calls: number;
  tool_calls: number;
  approval_wait_ms: number;
  tool_errors: number;
  model_errors: number;
  retries: number;
  slowest_tool?: string;
  slowest_tool_ms: number;
  cost_usd: number;
}

export interface TimelineResponse {
  rows: TraceTimelineRow[];
  summary: TraceTimelineSummary;
}

// ---------- 问题（T04） ----------

export type IssueCategory =
  | "tool_failed"
  | "shell_exit"
  | "model_failed"
  | "model_retry"
  | "denial"
  | "interrupted"
  | "other";

export interface Issue {
  category: IssueCategory;
  session_id?: string;
  turn_id?: string;
  event_ids?: number[];
  count: number;
  object?: string;
  first_line?: string;
  exit_code?: number;
  attempt?: number;
  fallback?: boolean;
  retry_wait_ms?: number;
  retry_reason?: string;
  at: string;
}

export interface IssueReport {
  issues: Issue[];
  counts: Partial<Record<IssueCategory, number>>;
  total: number;
}

// ---------- 分析（TraceAnalysis 的 JSON 形状） ----------

export interface CountItem {
  name: string;
  count: number;
}

export interface SlowCall {
  step: number;
  duration_ms: number;
  output_tokens: number;
  tool_calls: number;
}

export interface SectionSize {
  name: string;
  bytes: number;
}

export interface SegmentSections {
  segment: number;
  reason?: string;
  bytes: number;
  sections?: SectionSize[];
  changed?: string[];
}

export interface TraceAnalysis {
  model_calls: number;
  tool_calls: number;
  parallel_steps: number;
  max_calls_per_step: number;
  input_tokens: number;
  cache_read_tokens: number;
  output_tokens: number;
  model_ms: number;
  tool_ms: number;
  reasoning_chars: number;
  text_chars: number;
  tools: Record<string, number>;
  tool_errors?: Record<string, number>;
  rereads?: CountItem[];
  reads_after_write: number;
  edits_per_file?: CountItem[];
  shell_runs: number;
  shell_failures: number;
  repeated_commands?: CountItem[];
  test_runs: number;
  test_runs_after_pass: number;
  explore_steps: number;
  write_to_green_steps: number;
  after_green_steps: number;
  edit_steps: number;
  single_edit_steps: number;
  shell_stderr_exit0: number;
  spills: number;
  minimized: number;
  folds: number;
  uncached_input_tokens: number;
  uncached_fresh: number;
  uncached_rebuilt?: Record<string, number>;
  uncached_provider: number;
  prefix_breaks?: Record<string, number>;
  cache_buckets?: Array<Record<string, unknown>>;
  steady_low_hit?: Array<Record<string, unknown>>;
  failed_attempts?: number;
  prefix_reused_tokens: number;
  prefix_reuse_rate: number;
  prefix_reuse_read_tokens: number;
  segment_sections?: SegmentSections[];
  compactions: number;
  retries: number;
  retry_wait_ms: number;
  background_tasks: number;
  background_ms: number;
  watch_tasks: number;
  watch_runs: number;
  watch_changes: number;
  stop_hooks: number;
  background_overlap_ms: number;
  task_waits: number;
  task_wait_ms: number;
  immediate_waits: number;
  slowest?: SlowCall[];
  agent_calls: number;
  agent_steps: number;
  agent_tool_calls: number;
  agent_input_tokens: number;
  agent_cache_read_tokens: number;
  agent_output_tokens: number;
  agent_cost_usd: number;
  agent_ms: number;
  agent_stops?: Record<string, number>;
}

// ---------- TraceView（上下文、分析视图复用旧 /api/session） ----------

export interface TraceViewSession {
  id: string;
  title: string;
  cwd: string;
  status: string;
  created_at: string;
  updated_at: string;
  meta?: Record<string, unknown>;
}

// traceEntry（TraceView.entries）：时间字段是 time，没有 truncated/full_len；
// 条目列表接口的 entryDTO 是另一个形状。
export interface TraceViewEntry {
  seq: number;
  turn_id?: string;
  type: string;
  time: string;
  role?: string;
  content?: string;
  reasoning?: string;
  call_id?: string;
  tool?: string;
  args?: Record<string, unknown>;
  is_error?: boolean;
  batch?: string;
  notice?: boolean;
  steer?: boolean;
  raw?: unknown;
}

export interface TraceView {
  session: TraceViewSession;
  events: TraceViewEvent[];
  entries: TraceViewEntry[];
  analysis: TraceAnalysis;
  delta?: boolean;
}

export type EnvView = Record<string, unknown>;

// ---------- 请求体与响应体 ----------

export interface ListFilterParams {
  active_within?: string;
  hide_run?: boolean;
}

export interface SessionListParams extends ListFilterParams {
  cwd?: string;
  q?: string;
  status?: string;
  origin?: string;
  agents?: boolean;
  errors?: boolean;
  before?: string;
  limit?: number;
}

export interface EventsParams {
  after_id?: number;
  with_agents?: boolean;
  /** 只返回这些回合的事件（后端最多 200 个，超过时分块请求）。 */
  turn_ids?: string[];
}

export interface CreateSessionRequest {
  cwd: string;
  model?: string;
  approval?: string;
  text: string;
}

export interface CreateSessionResponse {
  id: string;
}

export type SendMode = "follow_up" | "steer";

export interface SendMessageRequest {
  text: string;
  mode: SendMode;
}

export type Disposition = "steered" | "returned" | "started" | "queued";

export interface SendMessageResponse {
  disposition?: Disposition;
  message_id?: string;
  queue_full?: boolean;
  no_refill?: boolean;
  /** 投递接口（chat/web_other/acp 托管）返回的字段；与 disposition 二选一。 */
  queued?: boolean;
  steered?: boolean;
}

export interface AnswerPendingRequest {
  reply: string;
}

export interface StopResponse {
  stopped: boolean;
}

export interface TakeoverResponse {
  host: HostField;
}

// ---------- 流事件载荷（SSE event 名对应这些形状） ----------

export interface DeltaPayload {
  message_id: string;
  kind: "text" | "reasoning";
  text: string;
}

export interface ToolPayload {
  call_id: string;
  name: string;
  args_summary?: string;
  status?: "running" | "ok" | "error" | "denied" | string;
  duration_ms?: number;
}

export interface TurnPayload {
  kind: "turn_input" | "turn_end";
  source?: string;
  injected?: boolean;
  merged?: number;
  text?: string;
  status?: string;
  error_kind?: string;
  summary?: string;
}

/** 流的 pending 载荷：open 带完整问题字段；结束帧只带 qid/state(?answer)。 */
export interface PendingPayload extends Partial<Omit<PendingItem, "state">> {
  qid: string;
  state?: PendingState;
  answer?: string;
}

export interface NoticePayload {
  kind: string;
  params?: Record<string, unknown>;
  failure?: boolean;
}

// 流 session 事件载荷（streamSessionPayload）：首次与头部变化时带 session/host/pending_sessions
// 与 state；本进程会话的内存事件只带 {state}（LiveSessionPayload）。
export interface SessionStreamPayload {
  session: SessionInfo;
  host: SessionHost;
  pending_sessions: string[];
  state?: FrontendState;
}

/** 内存 session 事件：只有 state，页面合并进已有头部。 */
export interface LiveSessionPayload {
  state: FrontendState;
}

// 流 entries / events 事件载荷（streamEntriesPayload / streamEventsPayload）。
export interface EntriesStreamPayload {
  entries: Entry[];
}

export interface EventsStreamPayload {
  events: SessionEvent[];
  timeline: TraceTimelineRow[];
}

export interface StreamCursor {
  seq: number;
  event: number;
}

export type StreamEventName =
  | "entries"
  | "events"
  | "session"
  | "ping"
  | "delta"
  | "tool"
  | "turn"
  | "pending"
  | "notice";

/** SSE 解析后的单条事件（data 保持原始字符串，由使用方按 event 名解析）。 */
export interface SSEEvent {
  id?: string;
  event?: string;
  data: string;
}
