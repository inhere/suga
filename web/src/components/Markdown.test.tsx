import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { Markdown, safeImageUrl, safeLinkUrl } from "./Markdown";

describe("Markdown", () => {
  it("does not render raw HTML script or event handler attributes", () => {
    const { container } = render(
      <Markdown text={'hello <script>window.__pwned = 1</script>\n\n<img src="x" onerror="window.__pwned = 2">'} />,
    );
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("[onerror]")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
  });

  it("does not load external images, keeps alt placeholder", () => {
    const { container } = render(<Markdown text={"![外部图](https://evil.example/a.png)\n\n![同源](/img/a.png)"} />);
    const imgs = [...container.querySelectorAll("img")];
    for (const img of imgs) expect(img.getAttribute("src") ?? "").not.toContain("evil.example");
    expect(container.querySelector('[data-external-image="blocked"]')?.textContent).toContain("外部图");
    expect(imgs.some((i) => i.getAttribute("src") === "/img/a.png")).toBe(true);
  });

  it("allows only same-origin or http/https URLs", () => {
    expect(safeLinkUrl("https://example.com/a")).toBe("https://example.com/a");
    expect(safeLinkUrl("/s/1")).toBe("/s/1");
    expect(safeLinkUrl("javascript:alert(1)")).toBeNull();
    expect(safeLinkUrl("data:text/html,hi")).toBeNull();
    expect(safeLinkUrl("vbscript:msgbox(1)")).toBeNull();
    expect(safeImageUrl("https://evil.example/a.png")).toBeNull();
    expect(safeImageUrl("//evil.example/a.png")).toBeNull();
    expect(safeImageUrl("/local.png")).toBe("/local.png");
  });
});
