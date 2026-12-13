import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatbotBridge } from "../bridge/client";
import { SourcesDrawer } from "../features/thread/SourcesDrawer";
import { partRenderers, renderMessagePart, toolRenderers } from "./registry";
import { injectCitationLinks } from "./TextPart";
import { safeHttpUrl, type PartRenderContext } from "./types";

function makeCtx(overrides: Partial<PartRenderContext> = {}): PartRenderContext {
  return {
    conversationId: "01950000-0000-7000-8000-000000000001",
    messageId: "01950000-0000-7000-8000-000000000002",
    isStreaming: false,
    sources: [
      { sourceId: "s1", url: "https://example.com/docs", title: "Example Docs" },
    ],
    ...overrides,
  };
}

describe("partRenderers and toolRenderers registries", () => {
  afterEach(() => {
    delete window.__CHATBOT_BRIDGE__;
  });

  it("exposes declarative registry tables matching design.md 6.4", () => {
    expect(partRenderers.text).toBeDefined();
    expect(partRenderers.reasoning).toBeDefined();
    expect(partRenderers["source-url"]).toBeNull();
    expect(partRenderers["step-start"]).toBeNull();
    expect(partRenderers.file).toBeDefined();
    expect(partRenderers["data-artifact"]).toBeDefined();

    expect(toolRenderers.load_skill).toBeDefined();
    expect(toolRenderers.read_skill_file).toBeDefined();
    expect(toolRenderers.run_command).toBeDefined();
  });

  it("injects inline citation links outside code fences and renders clickable citation badge", () => {
    const sources = [{ sourceId: "1", url: "https://example.com/docs", title: "Example Docs" }];
    const transformed = injectCitationLinks("See docs [1] and `code [1]`.", sources);
    expect(transformed).toContain("[1](https://citation.local/1)");
    expect(transformed).toContain("`code [1]`");

    render(<>{renderMessagePart({ type: "text", text: "Answer with citation [1]." }, "p1", makeCtx())}</>);
    const badge = screen.getByTestId("citation-badge-1");
    expect(badge).toHaveAttribute("href", "https://example.com/docs");
  });

  it("blocks non-http(s) javascript: URLs in citation badges and SourcesDrawer", () => {
    expect(safeHttpUrl("https://example.com/ok")).toBe("https://example.com/ok");
    expect(safeHttpUrl("http://localhost:8080/a")).toBe("http://localhost:8080/a");
    expect(safeHttpUrl("javascript:alert(1)")).toBeNull();
    expect(safeHttpUrl("data:text/html,<script>alert(1)</script>")).toBeNull();

    const unsafeSources = [
      { sourceId: "bad", url: "javascript:alert(1)", title: "Malicious" },
    ];
    render(
      <>
        {renderMessagePart(
          { type: "text", text: "See unsafe source [1]." },
          "unsafe-p",
          makeCtx({ sources: unsafeSources }),
        )}
        <SourcesDrawer sources={unsafeSources} onClose={() => {}} />
      </>,
    );

    const badge = screen.getByTestId("citation-badge-1");
    expect(badge.tagName).toBe("SPAN");
    expect(badge).not.toHaveAttribute("href");

    const drawerItem = screen.getByTestId("source-item-1");
    expect(drawerItem.tagName).toBe("DIV");
    expect(drawerItem).not.toHaveAttribute("href");
  });

  it("renders ToolCard approval actions and calls onApproveTool", () => {
    const onApproveTool = vi.fn();
    const part = {
      type: "tool-mcp__filesystem__write_file",
      toolCallId: "tc-1",
      state: "approval-requested",
      input: { path: "/tmp/demo.txt", content: "hi" },
      approval: { id: "appr-99" },
    };

    render(<>{renderMessagePart(part, "t1", makeCtx({ onApproveTool }))}</>);

    fireEvent.click(screen.getByRole("button", { name: "Allow" }));
    expect(onApproveTool).toHaveBeenLastCalledWith({ approvalId: "appr-99", approved: true });

    fireEvent.click(screen.getByRole("button", { name: "Allow for this chat" }));
    expect(onApproveTool).toHaveBeenLastCalledWith({
      approvalId: "appr-99",
      approved: true,
      allowSession: true,
    });

    fireEvent.click(screen.getByRole("button", { name: "Deny" }));
    expect(onApproveTool).toHaveBeenLastCalledWith({
      approvalId: "appr-99",
      approved: false,
      reason: "Denied by user",
    });
  });

  it("renders SkillChip for load_skill and read_skill_file", () => {
    render(
      <>
        {renderMessagePart(
          {
            type: "tool-load_skill",
            toolCallId: "s1",
            state: "output-available",
            input: { name: "docx-builder" },
            output: { name: "docx-builder" },
          },
          "sk1",
          makeCtx(),
        )}
      </>,
    );

    expect(screen.getByTestId("skill-chip-docx-builder")).toHaveTextContent("Used skill: docx-builder");
  });

  it("renders CommandCard with stdout, truncation badge, and workspace Open/Reveal actions", () => {
    const openFile = vi.fn(async () => {});
    const revealFile = vi.fn(async () => {});
    window.__CHATBOT_BRIDGE__ = {
      workspace: { openFile, revealFile },
    } as unknown as ChatbotBridge;

    const part = {
      type: "tool-run_command",
      toolCallId: "cmd-1",
      state: "output-available",
      input: { command: "python3 report.py" },
      output: {
        stdout: "generated report.docx",
        stderr: "",
        exitCode: 0,
        truncated: true,
        changedFiles: [{ path: "report.docx", size: 2048 }],
      },
    };

    render(<>{renderMessagePart(part, "c1", makeCtx())}</>);
    expect(screen.getByText("Truncated")).toBeInTheDocument();

    fireEvent.click(screen.getByText("python3 report.py"));
    expect(screen.getByText("generated report.docx")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(openFile).toHaveBeenCalledWith("01950000-0000-7000-8000-000000000001", "report.docx");

    fireEvent.click(screen.getByRole("button", { name: "Reveal in Finder" }));
    expect(revealFile).toHaveBeenCalledWith("01950000-0000-7000-8000-000000000001", "report.docx");
  });

  it("renders ArtifactCard and opens artifact on click", () => {
    const onOpenArtifact = vi.fn();
    render(
      <>
        {renderMessagePart(
          {
            type: "data-artifact",
            data: { artifactId: "art-1", version: 2, title: "Snake Game", kind: "html" },
          },
          "a1",
          makeCtx({ onOpenArtifact }),
        )}
      </>,
    );

    fireEvent.click(screen.getByTestId("artifact-card-art-1"));
    expect(onOpenArtifact).toHaveBeenCalledWith({
      artifactId: "art-1",
      version: 2,
      title: "Snake Game",
      kind: "html",
    });
  });
});
