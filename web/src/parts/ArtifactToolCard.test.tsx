import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useUIStore } from "../stores/uiStore";
import { renderMessagePart } from "./registry";
import type { PartRenderContext } from "./types";

const ctx: PartRenderContext = { conversationId: "c", messageId: "m", isStreaming: true, sources: [] };

function renderPart(part: unknown, c: PartRenderContext = ctx) {
  return render(<>{renderMessagePart(part, "k", c)}</>);
}

describe("ArtifactToolCard", () => {
  afterEach(() => useUIStore.setState({ artifactOpen: false, draft: null, activeDraftId: null, activeArtifact: null }));

  it("appears as soon as the model starts writing, and opens what is being written", () => {
    const content = Array.from({ length: 48 }, (_, i) => `<p>${i}</p>`).join("\n");
    renderPart({ type: "tool-create_artifact", toolCallId: "t1", state: "input-streaming", input: { title: "Landing", kind: "html", content } });
    const card = screen.getByTestId("artifact-streaming");
    expect(card.getAttribute("data-state")).toBe("writing");
    expect(card.getAttribute("aria-busy")).toBe("true");
    expect(card.textContent).toBe("Landing");
    fireEvent.click(card);
    expect(useUIStore.getState()).toMatchObject({ artifactOpen: true, activeDraftId: "t1" });
    expect(card.getAttribute("aria-current")).toBe("true");
  });

  it("becomes the finished artifact in place, which opens that version", () => {
    const onOpenArtifact = vi.fn();
    renderPart(
      {
        type: "tool-create_artifact",
        toolCallId: "t4",
        state: "output-available",
        input: { title: "Landing", content: "<a>\n<b>" },
        output: { artifactId: "landing", version: 1, title: "Landing", kind: "html" },
      },
      { ...ctx, onOpenArtifact },
    );
    const card = screen.getByTestId("artifact-card-landing");
    expect(card.getAttribute("data-state")).toBe("ready");
    expect(card.textContent).toBe("Landing");
    fireEvent.click(card);
    expect(onOpenArtifact).toHaveBeenCalledWith({ artifactId: "landing", version: 1, title: "Landing", kind: "html" });
  });

  it("says which artifact the panel is showing", () => {
    const part = {
      type: "tool-create_artifact",
      toolCallId: "t5",
      state: "output-available",
      input: { title: "Landing", content: "<a>" },
      output: { artifactId: "landing", version: 1, title: "Landing", kind: "html" },
    };
    const { unmount } = renderPart(part);
    expect(screen.queryByTestId("artifact-viewing")).toBeNull();
    unmount();

    useUIStore.setState({ artifactOpen: true, activeDraftId: null, activeArtifact: { artifactId: "landing", version: 1 } });
    renderPart(part);
    const card = screen.getByTestId("artifact-card-landing");
    expect(card.getAttribute("aria-current")).toBe("true");
    expect(screen.getByTestId("artifact-viewing").textContent).toBe("Viewing");
  });

  it("shows an edit as one line while it applies and once it is saved", () => {
    const { unmount } = renderPart({
      type: "tool-update_artifact",
      toolCallId: "t3",
      state: "input-streaming",
      input: { artifactId: "a", edits: [{ old: "x", new: "y" }, { old: "z" }] },
    });
    expect(screen.getByTestId("artifact-streaming").textContent).toContain("Applying 2 edits");
    unmount();

    renderPart({
      type: "tool-update_artifact",
      toolCallId: "t3",
      state: "output-available",
      input: { artifactId: "landing" },
      output: { artifactId: "landing", version: 2, title: "Landing", kind: "html" },
    });
    expect(screen.getByTestId("artifact-update-landing").textContent).toBe("Landing· Updated to v2");
  });

  it("stays a tool row when it fails", () => {
    renderPart({ type: "tool-create_artifact", toolCallId: "t5", state: "output-error", input: {}, errorText: "artifact: content is required" });
    expect(screen.getByTestId("tool-card-create_artifact")).toBeTruthy();
  });
});
