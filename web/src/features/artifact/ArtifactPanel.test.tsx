import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ChatbotBridge } from "../../bridge/client";
import { useUIStore } from "../../stores/uiStore";
import { ArtifactPanel } from "./ArtifactPanel";

describe("ArtifactPanel fail-closed postMessage guard", () => {
  afterEach(() => {
    delete window.__CHATBOT_BRIDGE__;
    useUIStore.setState({
      artifactOpen: false,
      activeArtifact: null,
      activeMCPApp: null,
    });
  });

  it("ignores postMessage events when closed or not sent by the app's own frame", async () => {
    const callTool = vi.fn(async () => ({ ok: true }));
    const readResource = vi.fn(async () => ({
      uri: "ui://demo/widget",
      text: "<html><body><div>Widget</div></body></html>",
    }));

    window.__CHATBOT_BRIDGE__ = {
      mcp: { callTool, readResource },
      artifacts: { get: vi.fn() },
    } as unknown as ChatbotBridge;

    useUIStore.setState({
      artifactOpen: false,
      activeArtifact: null,
      activeMCPApp: {
        serverId: "demo-srv",
        resourceUri: "ui://demo/widget",
        title: "Demo Widget",
      },
    });

    render(<ArtifactPanel />);

    act(() => {
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "evil_tool", arguments: {} } },
          source: window,
        }),
      );
    });
    expect(callTool).not.toHaveBeenCalled();

    act(() => {
      useUIStore.getState().openMCPApp({
        serverId: "demo-srv",
        resourceUri: "ui://demo/widget",
        title: "Demo Widget",
      });
    });

    await waitFor(() => {
      expect(screen.getByTestId("artifact-sandbox-iframe")).toBeInTheDocument();
    });

    act(() => {
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { jsonrpc: "2.0", id: 2, method: "tools/call", params: { name: "spoofed_tool", arguments: {} } },
          source: window,
        }),
      );
    });
    expect(callTool).not.toHaveBeenCalled();
  });
});

describe("ArtifactPanel views", () => {
  afterEach(() => {
    delete window.__CHATBOT_BRIDGE__;
    useUIStore.setState({ artifactOpen: false, activeArtifact: null, activeMCPApp: null });
  });

  it("switches between the preview and the source, keeping the preview mounted", async () => {
    const html = "<!doctype html><p>Hello</p>";
    window.__CHATBOT_BRIDGE__ = {
      artifacts: {
        get: vi.fn(async () => ({
          artifact: { id: "a1", conversationId: "c", kind: "html", title: "Page" },
          version: { artifactId: "a1", version: 1, messageId: "m", content: html, createdAt: "" },
        })),
      },
    } as unknown as ChatbotBridge;
    useUIStore.setState({ artifactOpen: true, activeArtifact: { artifactId: "a1", version: 1 }, activeMCPApp: null });

    render(<ArtifactPanel />);
    await waitFor(() => expect(screen.getByTestId("artifact-sandbox-iframe")).toBeTruthy());
    expect(screen.queryByTestId("artifact-code-view")).toBeNull();

    act(() => screen.getByTestId("artifact-tab-code").click());
    expect(screen.getByTestId("artifact-code").textContent).toBe(html);
    expect(screen.getByTestId("artifact-sandbox-iframe").className).toContain("hidden");

    act(() => screen.getByTestId("artifact-tab-preview").click());
    expect(screen.queryByTestId("artifact-code-view")).toBeNull();
  });
});

describe("ArtifactPanel while an artifact is being written", () => {
  afterEach(() => {
    useUIStore.setState({ artifactOpen: false, activeArtifact: null, activeMCPApp: null, draft: null, activeDraftId: null });
  });

  it("renders a page as it is written, with its code a tab away", () => {
    useUIStore.setState({
      artifactOpen: true,
      activeDraftId: "call-1",
      draft: { toolCallId: "call-1", title: "Landing", kind: "html", content: "<main>\n<h1>Hi", edits: 0, updating: false },
    });
    render(<ArtifactPanel />);

    expect(screen.getByTestId("artifact-panel-title").textContent).toBe("Landing");
    expect(screen.getByTestId("artifact-panel-status").textContent).toContain("Writing · 2 lines");
    expect(screen.getByTestId("artifact-live-preview")).toBeTruthy();
    expect(screen.queryByTestId("artifact-code")).toBeNull();

    act(() => screen.getByTestId("artifact-tab-code").click());
    expect(screen.getByTestId("artifact-code").textContent).toBe("<main>\n<h1>Hi");
    expect(screen.queryByTestId("artifact-live-preview")).toBeNull();
  });

  it("shows code for kinds that cannot render until complete", () => {
    useUIStore.setState({
      artifactOpen: true,
      activeDraftId: "call-1",
      draft: { toolCallId: "call-1", title: "Chart", kind: "react", content: "export default function C() {", edits: 0, updating: false },
    });
    render(<ArtifactPanel />);
    expect(screen.getByTestId("artifact-code").textContent).toBe("export default function C() {");
    expect((screen.getByTestId("artifact-tab-preview") as HTMLButtonElement).disabled).toBe(true);

    act(() =>
      useUIStore.setState({
        draft: { toolCallId: "call-1", title: "Chart", kind: "react", content: "export default function C() {\n  return null;\n}", edits: 0, updating: false },
      }),
    );
    expect(screen.getByTestId("artifact-code").textContent).toBe("export default function C() {\n  return null;\n}");
    expect(screen.getByTestId("artifact-panel-status").textContent).toContain("3 lines");
  });

  it("keeps the last code on screen when the stream ends before the artifact is saved", () => {
    useUIStore.setState({
      artifactOpen: true,
      activeDraftId: "call-2",
      draft: { toolCallId: "call-2", title: "Half", content: "<p>", edits: 0, updating: false },
    });
    render(<ArtifactPanel />);
    act(() => useUIStore.setState({ draft: null }));
    act(() => screen.getByTestId("artifact-tab-code").click());
    expect(screen.getByTestId("artifact-code").textContent).toBe("<p>");
    expect(screen.getByTestId("artifact-panel-status").textContent).toContain("not saved");
  });

  it("shows a loading state while a saved artifact is fetched", async () => {
    let resolve: (v: unknown) => void = () => {};
    window.__CHATBOT_BRIDGE__ = {
      artifacts: { get: vi.fn(() => new Promise((r) => (resolve = r))) },
    } as unknown as ChatbotBridge;
    useUIStore.setState({ artifactOpen: true, activeArtifact: { artifactId: "a9", version: 1 } });
    render(<ArtifactPanel />);
    expect(screen.getByTestId("artifact-panel-placeholder").textContent).toContain("Loading artifact");
    await act(async () =>
      resolve({
        artifact: { id: "a9", conversationId: "c", kind: "html", title: "Saved" },
        version: { artifactId: "a9", version: 1, messageId: "m", content: "<p/>", createdAt: "" },
      }),
    );
    expect(screen.getByTestId("artifact-sandbox-iframe")).toBeTruthy();
    delete window.__CHATBOT_BRIDGE__;
  });
});

describe("ArtifactPanel preview checks", () => {
  const html = "<p>Hi</p>";
  const setup = () => {
    window.__CHATBOT_BRIDGE__ = {
      artifacts: {
        get: vi.fn(async () => ({
          artifact: { id: "a1", conversationId: "c1", kind: "html", title: "Page" },
          version: { artifactId: "a1", version: 3, messageId: "m", content: html, createdAt: "" },
        })),
      },
    } as unknown as ChatbotBridge;
    useUIStore.setState({ artifactOpen: true, activeArtifact: { artifactId: "a1", version: 3 }, previewFailure: null, fixRequest: null, fixing: null });
  };
  const fromFrame = (data: unknown) => {
    const frame = screen.getByTestId("artifact-sandbox-iframe") as HTMLIFrameElement;
    act(() => window.dispatchEvent(new MessageEvent("message", { data, source: frame.contentWindow })));
  };

  afterEach(() => {
    delete window.__CHATBOT_BRIDGE__;
    useUIStore.setState({ artifactOpen: false, activeArtifact: null, previewFailure: null, fixRequest: null, fixing: null });
  });

  it("reports a broken preview once its checks have run, and lets the user ask for a fix", async () => {
    setup();
    render(<ArtifactPanel />);
    await waitFor(() => expect(screen.getByTestId("artifact-sandbox-iframe")).toBeTruthy());

    fromFrame({ source: "chatbot-artifact", type: "preview-issue", kind: "console", message: "noise" });
    fromFrame({ source: "chatbot-artifact", type: "preview-issue", kind: "error", message: "Uncaught TypeError: boom" });
    expect(useUIStore.getState().previewFailure).toBeNull();

    fromFrame({ source: "chatbot-artifact", type: "preview-checked" });
    expect(useUIStore.getState().previewFailure).toEqual({
      conversationId: "c1",
      artifactId: "a1",
      version: 3,
      title: "Page",
      issues: ["Uncaught TypeError: boom"],
      console: ["noise"],
    });
    const banner = screen.getByTestId("artifact-fix-banner");
    expect(banner.getAttribute("data-state")).toBe("failed");
    expect(banner.textContent).toContain("Uncaught TypeError: boom");

    act(() => screen.getByRole("button", { name: /Ask to fix/ }).click());
    expect(useUIStore.getState().fixRequest?.artifactId).toBe("a1");

    act(() => useUIStore.setState({ fixing: { artifactId: "a1", attempt: 1, auto: true } }));
    expect(screen.getByTestId("artifact-fix-banner").getAttribute("data-state")).toBe("fixing");
    expect(screen.getByTestId("artifact-fix-banner").textContent).toContain("Attempt 1 of 2");
  });

  it("ignores reports that do not come from the preview frame, and clears on a clean check", async () => {
    setup();
    useUIStore.setState({ previewFailure: { conversationId: "c1", artifactId: "a1", version: 3, title: "Page", issues: ["old"], console: [] } });
    render(<ArtifactPanel />);
    await waitFor(() => expect(screen.getByTestId("artifact-sandbox-iframe")).toBeTruthy());

    act(() =>
      window.dispatchEvent(
        new MessageEvent("message", { data: { source: "chatbot-artifact", type: "preview-issue", kind: "error", message: "spoof" }, source: window }),
      ),
    );
    fromFrame({ source: "chatbot-artifact", type: "preview-checked" });
    expect(useUIStore.getState().previewFailure).toBeNull();
    expect(screen.queryByTestId("artifact-fix-banner")).toBeNull();
  });
});
