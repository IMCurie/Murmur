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
