// 查询封装：TanStack Query hooks 与各只读/对话接口的请求函数。
// 查询键集中在这里；流事件或写操作后由调用方 invalidate 对应键。

import { QueryClient, useInfiniteQuery, useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { apiGet, apiPost } from "./client";
import type {
  AnswerPendingRequest,
  CreateSessionRequest,
  CreateSessionResponse,
  EntriesParams,
  EntriesResponse,
  Entry,
  EntryBody,
  EntryPage,
  EntrySeqsParams,
  EnvView,
  EventDetail,
  EventsParams,
  EventsResponse,
  Info,
  IssueReport,
  ListFilterParams,
  Project,
  ProjectsResponse,
  SendMessageRequest,
  SendMessageResponse,
  SessionEvent,
  SessionInfo,
  SessionListParams,
  SessionListItem,
  SessionsResponse,
  StopResponse,
  TakeoverResponse,
  TimelineResponse,
  TraceView,
} from "./types";

export const queryKeys = {
  info: ["info"] as const,
  // 前缀键：invalidateQueries 用它可以清掉所有过滤参数下的 projects 缓存
  projects: ["projects"] as const,
  projectsFiltered: (params: ListFilterParams) => ["projects", params] as const,
  sessions: (params: SessionListParams) => ["sessions", params] as const,
  session: (id: string) => ["session", id] as const,
  entriesInfinite: (id: string, turns: number) => ["entries", id, "infinite", turns] as const,
  entriesSince: (id: string, sinceSeq: number) => ["entries", id, "since", sinceSeq] as const,
  entryDetail: (id: string, seq: number) => ["entryDetail", id, seq] as const,
  body: (id: string, seq: number) => ["body", id, seq] as const,
  eventDetail: (id: string, eventId: number) => ["eventDetail", id, eventId] as const,
  events: (id: string, params: EventsParams) => ["events", id, params] as const,
  timeline: (id: string, withAgents: boolean) => ["timeline", id, withAgents] as const,
  issues: (id: string, withAgents: boolean) => ["issues", id, withAgents] as const,
  trace: (id: string, params: EntrySeqsParams) => ["trace", id, params] as const,
  env: (id: string) => ["env", id] as const,
};

// ---------- 请求函数 ----------

export const getInfo = () => apiGet<Info>("/api/info");
// GET /api/projects 返回 {projects: [...]}，这里拆成数组供视图直接使用。
export function getProjects(params: ListFilterParams = {}): Promise<Project[]> {
  return apiGet<ProjectsResponse>("/api/projects", {
    active_within: params.active_within,
    hide_run: params.hide_run ? 1 : undefined,
  }).then((r) => r.projects ?? []);
}

// GET /api/sessions 返回 {sessions: [...], next_before?}。
export function getSessions(params: SessionListParams = {}): Promise<SessionListItem[]> {
  return apiGet<SessionsResponse>("/api/sessions", {
    active_within: params.active_within,
    hide_run: params.hide_run ? 1 : undefined,
    cwd: params.cwd,
    q: params.q,
    status: params.status,
    origin: params.origin,
    agents: params.agents ? 1 : undefined,
    errors: params.errors ? 1 : undefined,
    before: params.before,
    limit: params.limit,
  }).then((r) => r.sessions ?? []);
}

export const getSession = (id: string) => apiGet<SessionInfo>(`/api/sessions/${encodeURIComponent(id)}`);

// entries 接口（分页与增量）都返回 {entries: [...], next_before_seq?}。
export function getEntries(id: string, params: EntriesParams = {}): Promise<EntriesResponse> {
  return apiGet<EntriesResponse>(`/api/sessions/${encodeURIComponent(id)}/entries`, params);
}

export function getEntriesPage(id: string, beforeSeq = 0, turns = 20): Promise<EntryPage> {
  return getEntries(id, { before_seq: beforeSeq, turns });
}

export function getEntriesSince(id: string, sinceSeq: number): Promise<Entry[]> {
  return getEntries(id, { since_seq: sinceSeq }).then((r) => r.entries ?? []);
}

export function getEntryDetail(id: string, seq: number): Promise<Entry> {
  return apiGet<Entry>(`/api/sessions/${encodeURIComponent(id)}/entries/${seq}`);
}

export function getEntryBody(id: string, seq: number): Promise<EntryBody> {
  return apiGet<EntryBody>(`/api/sessions/${encodeURIComponent(id)}/entries/${seq}/body`);
}

export function getEventDetail(id: string, eventId: number): Promise<EventDetail> {
  return apiGet<EventDetail>(`/api/sessions/${encodeURIComponent(id)}/events/${eventId}`);
}

// GET /api/sessions/{id}/events 返回 {events: [...]}（eventDTO：started_at、session_id）。
// turn_ids 超过后端 200 个上限时分块请求并合并（按 id 去重排序）。
export async function getEvents(id: string, params: EventsParams = {}): Promise<SessionEvent[]> {
  const ids = params.turn_ids ?? [];
  if (ids.length > 200) {
    const merged: SessionEvent[] = [];
    for (let i = 0; i < ids.length; i += 200) {
      const chunk = ids.slice(i, i + 200);
      const r = await apiGet<EventsResponse>(`/api/sessions/${encodeURIComponent(id)}/events`, {
        after_id: params.after_id,
        with_agents: params.with_agents ? 1 : undefined,
        turn_ids: chunk.join(","),
      });
      merged.push(...(r.events ?? []));
    }
    const byId = new Map<number, SessionEvent>();
    for (const e of merged) byId.set(e.id, e);
    return [...byId.values()].sort((a, b) => a.id - b.id);
  }
  return apiGet<EventsResponse>(`/api/sessions/${encodeURIComponent(id)}/events`, {
    after_id: params.after_id,
    with_agents: params.with_agents ? 1 : undefined,
    turn_ids: ids.length ? ids.join(",") : undefined,
  }).then((r) => r.events ?? []);
}

export function getTimeline(id: string, withAgents = false): Promise<TimelineResponse> {
  return apiGet<TimelineResponse>(`/api/sessions/${encodeURIComponent(id)}/timeline`, {
    with_agents: withAgents ? 1 : undefined,
  });
}

export function getIssues(id: string, withAgents = false): Promise<IssueReport> {
  return apiGet<IssueReport>(`/api/sessions/${encodeURIComponent(id)}/issues`, {
    with_agents: withAgents ? 1 : undefined,
  });
}

export function getTrace(id: string, params: EntrySeqsParams = {}): Promise<TraceView> {
  return apiGet<TraceView>(`/api/sessions/${encodeURIComponent(id)}/trace`, params);
}

export function getEnv(id: string): Promise<EnvView> {
  return apiGet<EnvView>(`/api/sessions/${encodeURIComponent(id)}/env`);
}

export const createSession = (req: CreateSessionRequest) =>
  apiPost<CreateSessionResponse>("/api/sessions", req);

export const sendMessage = (id: string, req: SendMessageRequest) =>
  apiPost<SendMessageResponse>(`/api/sessions/${encodeURIComponent(id)}/messages`, req);

export const answerPending = (id: string, qid: string, req: AnswerPendingRequest) =>
  apiPost<void>(`/api/sessions/${encodeURIComponent(id)}/pending/${encodeURIComponent(qid)}`, req);

export const stopSession = (id: string) =>
  apiPost<StopResponse>(`/api/sessions/${encodeURIComponent(id)}/stop`);

export const takeoverSession = (id: string) =>
  apiPost<TakeoverResponse>(`/api/sessions/${encodeURIComponent(id)}/takeover`);

// ---------- Query 客户端与 hooks ----------

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: 1,
        refetchOnWindowFocus: true,
        staleTime: 5_000,
      },
    },
  });
}

export const queryClient = createQueryClient();

export function useInfo() {
  return useQuery({ queryKey: queryKeys.info, queryFn: getInfo, staleTime: 60_000 });
}

export function useProjects(params: ListFilterParams = {}) {
  return useQuery({ queryKey: queryKeys.projectsFiltered(params), queryFn: () => getProjects(params), refetchOnWindowFocus: true });
}

export function useSessions(params: SessionListParams = {}) {
  return useQuery({ queryKey: queryKeys.sessions(params), queryFn: () => getSessions(params), refetchOnWindowFocus: true });
}

export function useSession(id: string | undefined) {
  return useQuery({
    queryKey: queryKeys.session(id ?? ""),
    queryFn: () => getSession(id as string),
    enabled: !!id,
  });
}

export function useEntriesInfinite(id: string | undefined, turns = 5) {
  return useInfiniteQuery({
    queryKey: queryKeys.entriesInfinite(id ?? "", turns),
    queryFn: ({ pageParam }) => getEntriesPage(id as string, pageParam, turns),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.next_before_seq && last.next_before_seq > 0 ? last.next_before_seq : undefined),
    enabled: !!id,
  });
}

export function useEntryDetail(id: string | undefined, seq: number | undefined) {
  return useQuery({
    queryKey: queryKeys.entryDetail(id ?? "", seq ?? 0),
    queryFn: () => getEntryDetail(id as string, seq as number),
    enabled: !!id && seq !== undefined,
  });
}

export function useEntryBody(id: string | undefined, seq: number | undefined) {
  return useQuery({
    queryKey: queryKeys.body(id ?? "", seq ?? 0),
    queryFn: () => getEntryBody(id as string, seq as number),
    enabled: !!id && seq !== undefined,
  });
}

export function useEventDetail(id: string | undefined, eventId: number | undefined) {
  return useQuery({
    queryKey: queryKeys.eventDetail(id ?? "", eventId ?? 0),
    queryFn: () => getEventDetail(id as string, eventId as number),
    enabled: !!id && eventId !== undefined,
  });
}

export function useEvents(id: string | undefined, params: EventsParams = {}, opts: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: queryKeys.events(id ?? "", params),
    queryFn: () => getEvents(id as string, params),
    enabled: !!id && (opts.enabled ?? true),
  });
}

export function useTimeline(id: string | undefined, withAgents = false) {
  return useQuery({
    queryKey: queryKeys.timeline(id ?? "", withAgents),
    queryFn: () => getTimeline(id as string, withAgents),
    enabled: !!id,
  });
}

export function useIssues(id: string | undefined, withAgents = false) {
  return useQuery({
    queryKey: queryKeys.issues(id ?? "", withAgents),
    queryFn: () => getIssues(id as string, withAgents),
    enabled: !!id,
  });
}

export function useTrace(id: string | undefined, params: EntrySeqsParams = {}) {
  return useQuery({
    queryKey: queryKeys.trace(id ?? "", params),
    queryFn: () => getTrace(id as string, params),
    enabled: !!id,
  });
}

export function useEnv(id: string | undefined) {
  return useQuery({
    queryKey: queryKeys.env(id ?? ""),
    queryFn: () => getEnv(id as string),
    enabled: !!id,
  });
}

export function useSendMessage(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (req: SendMessageRequest) => sendMessage(id, req),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.session(id) });
    },
  });
}

export function useAnswerPending(id: string) {
  return useMutation({
    mutationFn: ({ qid, reply }: { qid: string; reply: string }) => answerPending(id, qid, { reply }),
  });
}

export function useStopSession(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => stopSession(id),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.session(id) });
    },
  });
}

export function useTakeover(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => takeoverSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.session(id) });
    },
  });
}

export function useCreateSession() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: createSession,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["sessions"] });
      void qc.invalidateQueries({ queryKey: queryKeys.projects });
    },
  });
}
