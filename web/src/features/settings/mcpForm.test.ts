import { describe, expect, it } from "vitest";
import {
  emptyForm,
  formatJson,
  formFromServer,
  formProblem,
  inputFromForm,
  slugifyId,
  splitCommandLine,
  uniqueServerId,
} from "./mcpForm";

describe("splitCommandLine", () => {
  it("splits on whitespace and honours quotes and escapes", () => {
    expect(splitCommandLine("npx -y @modelcontextprotocol/server-filesystem ~/Desktop")).toEqual([
      "npx",
      "-y",
      "@modelcontextprotocol/server-filesystem",
      "~/Desktop",
    ]);
    expect(splitCommandLine(`node "my server.js" --name='a b' path\\ with\\ spaces`)).toEqual([
      "node",
      "my server.js",
      "--name=a b",
      "path with spaces",
    ]);
    expect(splitCommandLine(`run "" x`)).toEqual(["run", "", "x"]);
    expect(splitCommandLine("   ")).toEqual([]);
  });
});

describe("ids", () => {
  it("slugifies names to valid server ids", () => {
    expect(slugifyId("Tavily Search")).toBe("tavily-search");
    expect(slugifyId("  Café / Notes!! ")).toBe("cafe-notes");
    expect(slugifyId("…")).toBe("");
  });
  it("avoids taken ids", () => {
    expect(uniqueServerId("tavily", ["tavily", "tavily-2"])).toBe("tavily-3");
    expect(uniqueServerId("", [])).toBe("server");
  });
});

describe("form ↔ input", () => {
  it("builds a stdio input with one argument per line and drops blank env rows", () => {
    const input = inputFromForm({
      ...emptyForm(),
      name: "FS",
      id: "fs",
      command: " npx ",
      args: "-y\n@scope/server\n\n/path with spaces\n",
      env: [
        { key: "TOKEN", value: "x" },
        { key: " ", value: "ignored" },
      ],
    });
    expect(input.transport).toEqual({
      kind: "stdio",
      command: "npx",
      args: ["-y", "@scope/server", "/path with spaces"],
      env: { TOKEN: "x" },
      cwd: undefined,
    });
  });

  it("builds http auth from headers and falls back to none when they are empty", () => {
    const base = { ...emptyForm(), kind: "http" as const, name: "T", id: "t", url: "https://x.dev/mcp", auth: "headers" as const };
    expect(inputFromForm({ ...base, headers: [{ key: "Authorization", value: "Bearer k" }] }).transport.auth).toEqual({
      kind: "headers",
      headers: { Authorization: "Bearer k" },
    });
    expect(inputFromForm({ ...base, headers: [] }).transport.auth).toEqual({ kind: "none" });
  });

  it("round-trips a saved server", () => {
    const server = {
      id: "legacy",
      name: "Legacy",
      enabled: true,
      autoApprove: true,
      transport: { kind: "sse", url: "https://x.dev/sse", auth: { kind: "headers" as const, headers: { "X-Key": "k" } } },
    };
    expect(inputFromForm(formFromServer(server))).toEqual(server);
  });
});

describe("formProblem", () => {
  const ok = { ...emptyForm(), name: "A", id: "a", command: "npx" };
  it("accepts a complete form", () => {
    expect(formProblem(ok, [], true)).toBeNull();
  });
  it("reports the first problem", () => {
    expect(formProblem({ ...ok, name: "" }, [], true)).toMatch(/Name/);
    expect(formProblem(ok, ["a"], true)).toMatch(/Another server/);
    expect(formProblem(ok, ["a"], false)).toBeNull();
    expect(formProblem({ ...ok, kind: "http", url: "mcp.example.com" }, [], true)).toMatch(/full URL/);
    expect(formProblem({ ...ok, kind: "sse", url: "https://x.dev", auth: "oauth" }, [], true)).toMatch(/OAuth/);
  });
});

describe("formatJson", () => {
  it("re-indents valid JSON and rejects the rest", () => {
    expect(formatJson('{"a":[1,2]}')).toBe('{\n  "a": [\n    1,\n    2\n  ]\n}');
    expect(formatJson("{nope")).toBeNull();
  });
});
