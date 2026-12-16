import { describe, expect, it } from "vitest";
import { connectSessionStream, streamEntriesOf, streamEventsOf } from "./stream";
import { sseResponse } from "@/test/helpers";
import { stream, framesOf } from "@/test/contract";

describe("stream fixture contract", () => {
  it("parses every Go-produced frame through connectSessionStream/SSEParser and matches the backend payload shapes", async () => {
    const events: { name: string; payload: unknown }[] = [];
    let done!: () => void;
    const finished = new Promise<void>((resolve) => {
      done = resolve;
    });
    let fetches = 0;
    const ctrl = connectSessionStream({
      sessionId: "s-main-0001",
      fetchImpl: (async () => {
        fetches += 1;
        const body = sseResponse(
          stream.frames.map((f) => `${f.id ? `id: ${f.id}\n` : ""}event: ${f.event}\ndata: ${JSON.stringify(f.data)}\n\n`),
          { close: true },
        );
        return body.response;
      }) as unknown as typeof fetch,
      wait: (_ms, signal) =>
        new Promise<void>((resolve) => {
          if (signal.aborted) resolve();
          else signal.addEventListener("abort", () => resolve(), { once: true });
        }),
      doc: { hidden: false, addEventListener() {}, removeEventListener() {} },
      onEvent: (name, payload) => {
        events.push({ name, payload });
        if (events.length >= stream.frames.length) done();
      },
    });
    await finished;
    ctrl.stop();

    expect(fetches).toBeGreaterThanOrEqual(1);
    expect(events.slice(0, stream.frames.length).map((e) => e.name)).toEqual(stream.frames.map((f) => f.event));

    const byName = (name: string) => events.filter((e) => e.name === name).map((e) => e.payload as Record<string, unknown>);

    // entries / events stored increments
    const entriesPayload = byName("entries")[0];
    const entries = streamEntriesOf(entriesPayload);
    expect(entries.length).toBeGreaterThan(0);
    expect(entries.some((e) => e.truncated === true && e.type === "assistant")).toBe(true);
    const eventsPayload = byName("events")[0];
    const parsedEvents = streamEventsOf(eventsPayload);
    expect(parsedEvents.events.length).toBeGreaterThan(0);
    expect(parsedEvents.timeline.length).toBeGreaterThan(0);
    expect(parsedEvents.events[0]).toHaveProperty("started_at");
    expect(parsedEvents.events[0]).not.toHaveProperty("start");

    // session frames: the full streamSessionPayload and the memory-only liveSession {state}
    const sessions = byName("session")
    expect(sessions).toHaveLength(2);
    const full = sessions[0];
    expect(full).toHaveProperty("session");
    expect(full).toHaveProperty("host");
    expect(full).toHaveProperty("pending_sessions");
    expect(full).toHaveProperty("state");
    const host = full.host as Record<string, unknown>;
    expect(Object.keys(host).sort()).toEqual(["deliverable", "kind", "pid", "state", "takeoverable"]);
    const fullState = full.state as Record<string, unknown>;
    expect(fullState).toHaveProperty("phase", "idle");

    const live = sessions[1];
    expect(Object.keys(live)).toEqual(["state"]);
    const state = live.state as Record<string, unknown>;
    expect(state).toHaveProperty("phase", "waiting");
    expect(state).toHaveProperty("session_id", "s-main-0001");
    expect(state).toHaveProperty("title");
    expect(state).toHaveProperty("model", "gpt-x");
    const waiting = state.waiting as Record<string, unknown>;
    expect(waiting).toEqual({ call_id: "call-1", qid: "q-1" });
    expect(waiting).not.toHaveProperty("question_id");
    const queue = state.queue as Record<string, unknown>;
    expect(queue).toEqual({ deliveries: 3, follow_up: 2, held: 4, steer: 1 });

    // delta frames
    const deltas = byName("delta");
    expect(deltas.map((d) => d.kind)).toEqual(["reasoning", "text"]);
    expect(deltas.every((d) => d.message_id === "m-fixture-1" && typeof d.text === "string")).toBe(true);

    // tool frames
    const tools = byName("tool");
    expect(tools.map((t) => t.status)).toEqual(["running", "ok"]);
    expect(tools[0]).not.toHaveProperty("duration_ms");
    expect(tools[1]).toHaveProperty("duration_ms", 2100);
    expect(tools[0]).toMatchObject({ call_id: "call-1", name: "shell_exec", args_summary: expect.any(String) });

    // turn frames: no turn_id / error; injected present when true; turn_end has status/summary
    const turns = byName("turn");
    expect(turns).toHaveLength(3);
    expect(turns[0]).toMatchObject({ kind: "turn_input", text: "修复解析器", source: "keyboard", merged: 1 });
    expect(turns[1]).toMatchObject({ kind: "turn_input", source: "send:web", injected: true, merged: 2 });
    expect(turns[2]).toMatchObject({ kind: "turn_end", status: "completed", summary: "完成" });
    for (const t of turns) {
      expect(t).not.toHaveProperty("turn_id");
      expect(t).not.toHaveProperty("error");
    }

    // notice frames: no text field, kind + params (+ failure)
    const notices = byName("notice");
    expect(notices).toHaveLength(3);
    expect(notices[0]).toEqual({ kind: "task_finished", params: { n: 1 } });
    expect(notices[1]).toMatchObject({ kind: "register_failed", failure: true, params: { error: "disk full" } });
    expect(notices[2]).toEqual({ kind: "steer_returned", params: { texts: ["别动 vendor", "先跑测试"] } });
    for (const n of notices) expect(n).not.toHaveProperty("text");

    // pending frames: open carries the question, end frames only qid/state (+answer); no other_tab/args
    const pendings = byName("pending");
    expect(pendings).toHaveLength(4);
    const open1 = pendings[0];
    expect(open1).toMatchObject({ qid: "q-1", state: "open", call_id: "call-1", kind: "tool_approval", tool: "shell_exec" });
    expect(Array.isArray(open1.details)).toBe(true);
    expect(open1).not.toHaveProperty("args");
    expect(open1).not.toHaveProperty("other_tab");
    expect(Array.isArray(open1.options)).toBe(true);
    expect(pendings[1]).toEqual({ qid: "q-1", state: "answered", answer: "allow_once" });
    expect(pendings[2]).toMatchObject({ qid: "q-2", state: "open", kind: "rule_persist" });
    expect((pendings[2].options as unknown[]).length).toBe(3);
    expect(pendings[3]).toEqual({ qid: "q-2", state: "cancelled" });
    for (const p of pendings) {
      expect(p.state).not.toBe("other_tab");
      expect(p).not.toHaveProperty("args");
    }

    // The stored frames keep the SSE resume cursor (old auto-refresh marker check).
    expect(framesOf("entries")[0].id).toMatch(/^\d+\.\d+$/);
    expect(framesOf("events")[0].id).toMatch(/^\d+\.\d+$/);
    expect(framesOf("session")[0].id).toMatch(/^\d+\.\d+$/);
    expect(framesOf("delta")[0].id).toBeUndefined();

    // The fixture has all kinds the contract covers.
    expect(framesOf("delta").length).toBe(2);
  });
});
