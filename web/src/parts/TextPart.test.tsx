import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { normalizeMath, TextPart } from "./TextPart";
import type { PartRenderContext } from "./types";

describe("normalizeMath", () => {
  it("reads \\( \\) as inline math", () => {
    expect(normalizeMath("rank \\( E(\\mathbb{Q}) \\) is finite")).toBe("rank $E(\\mathbb{Q})$ is finite");
  });

  it("reads \\[ \\] on lines of its own as a display, and inside a sentence as inline", () => {
    expect(normalizeMath("So\n\\[\n\\operatorname{ord}_{s=1} L(E,s)\n\\]\nholds.")).toBe("So\n$$\n\\operatorname{ord}_{s=1} L(E,s)\n$$\nholds.");
    expect(normalizeMath("then \\[x^2\\] too")).toBe("then $$x^2$$ too");
  });

  it("leaves code, half-written pairs and escaped brackets alone", () => {
    expect(normalizeMath("`\\(x\\)` and\n```\n\\[y\\]\n```")).toBe("`\\(x\\)` and\n```\n\\[y\\]\n```");
    expect(normalizeMath("streaming \\( E(")).toBe("streaming \\( E(");
    expect(normalizeMath("see \\[1\\]")).toBe("see \\[1\\]");
    expect(normalizeMath("plain $x$ text")).toBe("plain $x$ text");
  });
});

it("renders math a model wrote with \\( \\) and \\[ \\]", async () => {
  const ctx = { sources: [] } as unknown as PartRenderContext;
  const { container, findAllByText } = render(
    <TextPart part={{ type: "text", text: "rank \\(E(\\mathbb{Q})\\) is\n\n\\[\n\\operatorname{ord}_{s=1} L(E,s)\n\\]" } as never} ctx={ctx} />,
  );
  await findAllByText((_, el) => el?.classList.contains("katex") ?? false);
  expect(container.querySelectorAll(".katex").length).toBe(2);
  expect(container.querySelectorAll(".katex-display").length).toBe(1);
  expect(container.textContent).not.toContain("\\(");
});

it("renders \\Sha, which KaTeX does not know by itself", async () => {
  const ctx = { sources: [] } as unknown as PartRenderContext;
  const { container, findAllByText } = render(<TextPart part={{ type: "text", text: "and $|\\Sha(E)|<\\infty$ holds" } as never} ctx={ctx} />);
  await findAllByText((_, el) => el?.classList.contains("katex") ?? false);
  expect(container.querySelector(".katex-error")).toBeNull();
  expect(container.querySelector(".katex")?.textContent).toContain("Ш");
});
