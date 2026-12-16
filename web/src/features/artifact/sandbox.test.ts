import { describe, expect, it } from "vitest";
import {
  ARTIFACT_CSP,
  ARTIFACT_SANDBOX_ATTR,
  buildArtifactSrcDoc,
  isBreakingIssue,
  isPreviewMessage,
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

  it("places CSP before untrusted HTML comments and leading scripts to prevent bypass", () => {
    const commentedHead = '<!-- <head> --><script>fetch("https://evil.example")</script><body>hi</body>';
    const docCommented = buildArtifactSrcDoc("html", commentedHead);
    expect(docCommented.indexOf(ARTIFACT_CSP)).toBeGreaterThan(-1);
    expect(docCommented.indexOf(ARTIFACT_CSP)).toBeLessThan(docCommented.indexOf("<!-- <head> -->"));
    expect(docCommented.indexOf(ARTIFACT_CSP)).toBeLessThan(docCommented.indexOf('fetch("https://evil.example")'));

    const leadingScript = "<script>alert(1)</script><head></head><body>hi</body>";
    const docLeading = buildArtifactSrcDoc("html", leadingScript);
    expect(docLeading.indexOf(ARTIFACT_CSP)).toBeGreaterThan(-1);
    expect(docLeading.indexOf(ARTIFACT_CSP)).toBeLessThan(docLeading.indexOf("<script>alert(1)</script>"));
  });

  it("escapes </script with trailing whitespace inside compiled React artifacts", () => {
    const jsx = `
      import React from "react";
      export default function Tricky() {
        return <div>{"</script ><script>alert(1)</script >"}</div>;
      }
    `;
    const doc = buildArtifactSrcDoc("react", jsx);
    expect(doc).not.toMatch(/<\/script\s+>/i);
    expect(doc).toContain("<\\/script");
  });

  it("builds sandboxed MCP Apps srcdoc with JSON-RPC postMessage bridge", () => {
    const doc = buildMCPAppSrcDoc("<html><body><div id='app'>Widget</div></body></html>");
    expect(doc).toContain(`content="${ARTIFACT_CSP}"`);
    expect(doc).toContain("window.mcpApp");
    expect(doc).toContain("tools/call");
    expect(doc).toContain("resources/read");
  });
});

describe("preview checks", () => {
  it("reports errors, blocked resources and blank pages from every preview", () => {
    const doc = buildArtifactSrcDoc("html", "<p>Hi</p>");
    expect(doc).toContain('"preview-issue"');
    expect(doc).toContain("securitypolicyviolation");
    expect(doc).toContain('issue("blank"');
    expect(doc).toContain('type: "preview-checked"');
  });

  it("turns a JSX compile error into an uncaught error, not console noise", () => {
    const doc = buildArtifactSrcDoc("react", "export default function A() { return <div>; }");
    expect(doc).toContain("throw new Error(");
    expect(doc).toContain("JSX compile error");
  });

  it("tells failures from console output", () => {
    expect(isBreakingIssue("error")).toBe(true);
    expect(isBreakingIssue("blocked")).toBe(true);
    expect(isBreakingIssue("blank")).toBe(true);
    expect(isBreakingIssue("console")).toBe(false);
    expect(isPreviewMessage({ source: "chatbot-artifact", type: "preview-checked" })).toBe(true);
    expect(isPreviewMessage({ jsonrpc: "2.0" })).toBe(false);
    expect(isPreviewMessage(null)).toBe(false);
  });
});
