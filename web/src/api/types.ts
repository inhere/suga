// API 数据模型：按设计“接口”表与计划“接口”一节的形状约定（snake_case JSON）。
// 后端尚未全部实现，这些类型随实现对齐；前端各视图只通过这些类型访问数据。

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

export interface Project {
  path: string;
  name?: string;
  session_count: number;
  updated_at: string;
  running: boolean;
}

export interface SessionHost {
  kind: HostKind;
  pid?: number;
  state?: string;
  deliverable?: boolean;
  takeoverable?: boolean;
  frontend?: FrontendState;
  pending?: PendingItem[];
}

/** host 字段兼容字符串与对象两种形态（便于后端实现调整时前端少改）。 */
export type HostField = SessionHost | HostKind;

export function hostKind(host: HostField | undefined | null): HostKind {
  if (!host) return "none";
  if (typeof host === "string") return host;
  return host.kind || "none";
}

export function hostInfo(host: HostField | undefined | null): SessionHost {
  if (!host) return { kind: "none" };
  if (typeof host === "string") return { kind: host };
  return { ...host, kind: host.kind || "none" };
}

export interface UsageSummary {
  input_tokens?: number;
  output_tokens?: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
  cost_usd?: number;
  duration_ms?: number;
}

export interface SessionListItem {
  id: string;
  short_name?: string;
  title: string;
  cwd: string;
  status: string;
  origin?: OriginKind | string;
  parent_id?: string;
  created_at?: string;
  updated_at: string;
  host: HostField;
  children: number;
  error_count: number;
  has_pending?: boolean;
  model?: string;
}

export interface SessionInfo {
  id: string;
  short_name?: string;
  title: string;
  cwd: string;
  status: string;
  origin?: OriginKind | string;
  parent_id?: string;
  created_at: string;
  updated_at: string;
  turns?: number;
  turn_count?: number;
  model?: string;
  usage?: UsageSummary;
  issues?: number;
  issues_total?: number;
  error_count?: number;
  host: HostField;
  children?: number;
}

export interface FrontendState {
  phase: "idle" | "turn" | "waiting" | "stop_wait";
  waiting?: { qid?: string; question_id?: string; call_id?: string };
  queue?: { steer?: number; follow_up?: number; held?: number };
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

export interface PendingItem {
  qid: string;
  call_id?: string;
  kind: QuestionKind;
  tool?: string;
  details?: string;
  source?: string;
  prompt: string;
  diff?: string;
  args?: string | Record<string, unknown>;
  options: QuestionOption[];
  state?: "open" | "answered" | "other_tab" | "cancelled";
  answer?: string;
}

// ---------- 条目与事件 ----------

export interface Entry {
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
  truncated?: boolean;
  full_len?: number;
  /** 逐字输出（delta）的 message_id；条目落库后据此替换逐字区。 */
  message_id?: string;
}

export interface EntryPage {
  entries: Entry[];
  next_before_seq: number;
}

export interface EntryBody {
  seq: number;
  type?: string;
  content?: string;
  reasoning?: string;
  raw?: unknown;
  truncated?: boolean;
  full_len?: number;
}

export interface EntriesParams {
  before_seq?: number;
  turns?: number;
  since_seq?: number;
}

export interface EntrySeqsParams {
  since_seq?: number;
  since_event?: number;
}

export interface TraceEvent {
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
  session_id: string;
  turn_id?: string;
  event_kind: string;
  name: string;
  status: string;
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
  slowest_tool: string;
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
  session_id: string;
  turn_id?: string;
  event_ids: number[];
  count: number;
  object: string;
  first_line: string;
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

export interface TraceView {
  session: TraceViewSession;
  events: TraceEvent[];
  entries: Entry[];
  analysis: TraceAnalysis;
  delta?: boolean;
}

export type EnvView = Record<string, unknown>;

// ---------- 请求体与响应体 ----------

export interface SessionListParams {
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
  turn_id?: string;
  source?: string;
  merged?: number;
  text?: string;
  status?: string;
  error_kind?: string;
  summary?: string;
  error?: string;
}

export interface PendingPayload extends PendingItem {
  state?: "open" | "answered" | "other_tab" | "cancelled";
}

export interface NoticePayload {
  kind: string;
  params?: Record<string, unknown>;
  text?: string;
}

export interface SessionStreamPayload {
  session?: SessionInfo;
  pending_sessions?: string[];
  state?: FrontendState;
  host?: HostField;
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
