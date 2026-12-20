import type { UIMessage } from "ai";
import { describe, expect, it } from "vitest";
import { continueAfterApproval } from "./continueAfterApproval";

const reply = (...parts: unknown[]): UIMessage[] => [{ id: "a", role: "assistant", parts: [{ type: "step-start" }, ...parts] } as UIMessage];
const call = (id: string, state: string) => ({ type: "tool-run_command", toolCallId: id, state, input: {}, approval: { id: `ap-${id}`, approved: true } });

describe("continueAfterApproval", () => {
  it("goes on once every call waiting for leave has it", () => {
    expect(continueAfterApproval({ messages: reply(call("a", "approval-responded")) })).toBe(true);
    expect(continueAfterApproval({ messages: reply(call("a", "approval-responded"), call("b", "approval-requested")) })).toBe(false);
  });

  it("is not held by a call that needed no leave and was left unrun", () => {
    const fetch = { type: "tool-web_fetch", toolCallId: "f", state: "input-available", input: { url: "https://example.com" } };
    expect(continueAfterApproval({ messages: reply(fetch, call("a", "approval-responded")) })).toBe(true);
  });

  it("waits for a decision, and looks only at the last step", () => {
    expect(continueAfterApproval({ messages: reply(call("a", "approval-requested")) })).toBe(false);
    expect(continueAfterApproval({ messages: reply(call("a", "approval-responded"), { type: "step-start" }, call("b", "output-available")) })).toBe(false);
    expect(continueAfterApproval({ messages: [{ id: "u", role: "user", parts: [] }] })).toBe(false);
  });
});
