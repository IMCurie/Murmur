import { describe, expect, it } from "vitest";
import {
  ARTIFACT_CSP,
  ARTIFACT_SANDBOX_ATTR,
  buildArtifactSrcDoc,
  buildMCPAppSrcDoc,
  compileReactArtifact,
} from "./sandbox";

describe("Artifact sandbox generator", () => {
  it("enforces sandbox='allow-scripts' without allow-same-origin or allow-top-navigation", () => {
    expect(ARTIFACT_SANDBOX_ATTR).toBe("allow-scripts");
    expect(ARTIFACT_SANDBOX_ATTR).not.toContain("allow-same-origin");
    expect(ARTIFACT_SANDBOX_ATTR).not.toContain("allow-top-navigation");
  });

  it("injects strict CSP and runtime error bridge into HTML artifacts", () => {
    const doc = buildArtifactSrcDoc("html", "<html><head><title>Demo</title></head><body><h1>Hello</h1></body></html>");
    expect(doc).toContain(`content="${ARTIFACT_CSP}"`);
    expect(doc).toContain("connect-src 'none'");
    expect(doc).toContain("default-src 'none'");
    expect(doc).toContain("chatbot-artifact");
    expect(doc).toContain("<h1>Hello</h1>");
  });

  it("compiles React JSX/TSX locally offline via sucrase without CDN scripts", () => {
    const jsx = `
      import React, { useState } from "react";
      export default function Counter() {
        const [count, setCount] = useState<number>(0);
        return <button onClick={() => setCount(count + 1)}>Count: {count}</button>;
      }
    `;
    const compiled = compileReactArtifact(jsx);
    expect(compiled).toContain("createElement");
    expect(compiled).toContain("useState");

    const doc = buildArtifactSrcDoc("react", jsx);
    expect(doc).toContain("__MOUNT_REACT__");
    expect(doc).toContain("connect-src 'none'");
    expect(doc).not.toMatch(/https?:\/\/(unpkg|cdn|esm\.sh)/i);
  });

  it("builds sandboxed MCP Apps srcdoc with JSON-RPC postMessage bridge", () => {
    const doc = buildMCPAppSrcDoc("<html><body><div id='app'>Widget</div></body></html>");
    expect(doc).toContain(`content="${ARTIFACT_CSP}"`);
    expect(doc).toContain("window.mcpApp");
    expect(doc).toContain("tools/call");
    expect(doc).toContain("resources/read");
  });
});
