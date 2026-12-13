import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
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

  it("ignores postMessage events when closed or switched to code mode", async () => {
    const callTool = vi.fn(async () => ({ ok: true }));
    const readResource = vi.fn(async () => ({
      uri: "ui://demo/widget",
      text: "<html><body><div>Widget</div></body></html>",
    }));

    window.__CHATBOT_BRIDGE__ = {
      mcp: { callTool, readResource },
      artifacts: {
        get: vi.fn(),
        listVersions: vi.fn(async () => []),
        listByConversation: vi.fn(async () => []),
      },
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
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { source: "chatbot-artifact", type: "runtime-error", message: "spoofed when closed" },
          source: window,
        }),
      );
    });

    expect(callTool).not.toHaveBeenCalled();
    expect(screen.queryByTestId("artifact-error-banner")).not.toBeInTheDocument();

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

    fireEvent.click(screen.getByTestId("artifact-tab-code"));
    expect(screen.getByTestId("artifact-code-view")).toBeInTheDocument();
    expect(screen.queryByTestId("artifact-sandbox-iframe")).not.toBeInTheDocument();

    act(() => {
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "code_mode_tool", arguments: {} } },
          source: null,
        }),
      );
      window.dispatchEvent(
        new MessageEvent("message", {
          data: { source: "chatbot-artifact", type: "runtime-error", message: "spoofed in code mode" },
          source: null,
        }),
      );
    });

    expect(callTool).not.toHaveBeenCalled();
    expect(screen.queryByTestId("artifact-error-banner")).not.toBeInTheDocument();
  });
});
