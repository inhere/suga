import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { AnalysisView } from "./Analysis";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";

describe("Analysis contract (Go fixture)", () => {
  it("lists all analysis groups with the Go-computed background/watch/stop/agent numbers", async () => {
    routeFetch({ "/api/sessions/s-main-0001/trace": () => api.trace });
    renderWithQuery(<AnalysisView sessionId="s-main-0001" />);
    expect(await screen.findByText("回合")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");

    // Old check: background task numbers are shown.
    for (const label of ["后台任务", "后台耗时", "后台重叠", "任务等待次数", "任务等待耗时", "立即等待"]) {
      expect(screen.getAllByText(label).length).toBeGreaterThan(0);
    }
    // Old check: watch and Stop hook numbers.
    for (const label of ["观测任务", "观测运行", "观测变化", "Stop hook"]) {
      expect(screen.getAllByText(label).length).toBeGreaterThan(0);
    }
    const valOf = (label: string) => screen.getAllByText(label)[0].nextElementSibling?.textContent ?? "";
    expect(valOf("观测任务")).toBe("1");
    expect(valOf("观测运行")).toBe("5");
    expect(valOf("观测变化")).toBe("2");
    expect(valOf("Stop hook")).toBe("1");

    // Old check: sub-agent numbers and stop reasons.
    for (const label of ["子 agent 调用", "子 agent 步数", "子 agent 工具调用", "子 agent 输入 token", "子 agent 费用", "子 agent 耗时", "子 agent 停止原因"]) {
      expect(screen.getAllByText(label).length).toBeGreaterThan(0);
    }
    expect(valOf("子 agent 调用")).toBe("2");
    expect(valOf("子 agent 步数")).toBe("19");
    expect(valOf("子 agent 工具调用")).toBe("8");
    expect(valOf("子 agent 停止原因")).toContain("final 1");

    // Tool failure rate is computed from AnalyzeTrace's tools/tool_errors.
    const row = screen.getByText("shell_exec").closest("tr")!;
    expect(row.textContent).toContain("50%");
    expect(screen.getByText("失败尝试")).toBeTruthy();
    expect(screen.getByText("总费用")).toBeTruthy();
  });

  it("renders the empty Go trace fixture without [object ...]", async () => {
    routeFetch({ "/api/sessions/s-empty-0001/trace": () => api.empty_trace });
    renderWithQuery(<AnalysisView sessionId="s-empty-0001" />);
    expect(await screen.findByText("回合")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
});
