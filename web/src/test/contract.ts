// 契约 fixture 的类型化读取入口：fixture 由 Go 侧生成（internal/web/fixture_test.go、
// internal/cli/web_env_fixture_test.go），测试只读不写。
import apiJson from "@/__fixtures__/api.json";
import chatJson from "@/__fixtures__/chat.json";
import envJson from "@/__fixtures__/env.json";
import streamJson from "@/__fixtures__/stream.json";
import type {
  CreateSessionResponse,
  EntriesResponse,
  Entry,
  EnvView,
  EventDetail,
  EventsResponse,
  Info,
  IssueReport,
  ProjectsResponse,
  SendMessageResponse,
  SessionInfo,
  SessionsResponse,
  StopResponse,
  TakeoverResponse,
  TimelineResponse,
  TraceView,
} from "@/api/types";
import { sseFrame } from "@/test/helpers";

export interface ApiFixture {
  info: Info;
  projects: ProjectsResponse;
  sessions: SessionsResponse;
  session: SessionInfo;
  entries: EntriesResponse;
  entry_detail: Entry;
  entry_body: Entry;
  events: EventsResponse;
  event_detail: EventDetail;
  timeline: TimelineResponse;
  issues: IssueReport;
  trace: TraceView;
  empty_session: SessionInfo;
  empty_entries: EntriesResponse;
  empty_events: EventsResponse;
  empty_timeline: TimelineResponse;
  empty_issues: IssueReport;
  empty_trace: TraceView;
}

export interface ChatFixture {
  answer_pending: { ok: boolean };
  create_session: CreateSessionResponse;
  deliver_queued: SendMessageResponse;
  deliver_steered: SendMessageResponse;
  message_queued: SendMessageResponse;
  message_returned: SendMessageResponse;
  message_started: SendMessageResponse;
  message_steered: SendMessageResponse;
  stop_idle: StopResponse;
  stop_stopped: StopResponse;
  takeover: TakeoverResponse;
}

export interface StreamFixtureFrame {
  event: string;
  id?: string;
  data: unknown;
}

export interface StreamFixture {
  frames: StreamFixtureFrame[];
}

export const api = apiJson as unknown as ApiFixture;
export const chat = chatJson as unknown as ChatFixture;
export const stream = streamJson as unknown as StreamFixture;
export const env = envJson as unknown as EnvView;

/** 取指定事件名的所有帧。 */
export function framesOf(event: string): StreamFixtureFrame[] {
  return stream.frames.filter((f) => f.event === event);
}

/** 取第一条指定事件名的帧。 */
export function frameOf(event: string): StreamFixtureFrame {
  const f = stream.frames.find((x) => x.event === event);
  if (!f) throw new Error(`fixture has no ${event} frame`);
  return f;
}

/** 把 fixture 帧编码成真实流格式的 SSE 文本。 */
export function framesToSSE(frames: StreamFixtureFrame[]): string {
  return frames.map((f) => sseFrame(f.event, f.data, f.id)).join("");
}
