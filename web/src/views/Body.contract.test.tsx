import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { BodyPage } from "./Body";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";

describe("Body contract (Go fixture)", () => {
  it("loads the full entry body returned by the Go handler", async () => {
    const seq = api.entry_body.seq;
    const fetchMock = routeFetch({
      [`/api/sessions/s-main-0001/entries/${seq}/body`]: () => api.entry_body,
    });
    renderWithQuery(<BodyPage sessionId="s-main-0001" seq={seq} />);
    expect(await screen.findByText(/boom line/)).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
    expect(fetchMock.calls.some((c) => c.url === `/api/sessions/s-main-0001/entries/${seq}/body`)).toBe(true);
    // The hydrated body is the complete text (the list had a stub with full_len).
    expect(api.entry_body.truncated).toBeUndefined();
    expect((api.entry_body.content ?? "").length).toBeGreaterThan(2000);
  });
});
