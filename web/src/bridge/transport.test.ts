import type { UIMessage, UIMessageChunk } from "ai";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocalChannel, type BridgeChannel, type ChatbotBridge } from "./client";
import type { SendRequest } from "./mygo";
import { ChannelChatTransport } from "./transport";
import { generateUUIDv7, isUUIDv7 } from "./uuid";

function installMockChatBridge(handlers: {
  send?: (req: SendRequest, out: LocalChannel<unknown>) => Promise<void>;
  attach?: (id: string, from: number, out: LocalChannel<unknown>) => Promise<void>;
  stop?: (id: string) => Promise<void>;
}) {
  const sendCalls: SendRequest[] = [];
  const stopCalls: string[] = [];
  const attachCalls: Array<{ id: string; from: number }> = [];

  const bridge = {
    createChannel: <T = unknown>() => new LocalChannel<T>(),
    isDesktop: () => false,
    chat: {
      activeStates: vi.fn(async () => ({})),
      send: vi.fn(async (req: SendRequest, out: BridgeChannel<unknown>) => {
        sendCalls.push(req);
        if (handlers.send) {
          await handlers.send(req, out as LocalChannel<unknown>);
        }
      }),
      attach: vi.fn(async (id: string, from: number, out: BridgeChannel<unknown>) => {
        attachCalls.push({ id, from });
        if (handlers.attach) {
          await handlers.attach(id, from, out as LocalChannel<unknown>);
        }
      }),
      stop: vi.fn(async (id: string) => {
        stopCalls.push(id);
        if (handlers.stop) {
          await handlers.stop(id);
        }
      }),
    },
  } as unknown as ChatbotBridge;

  window.__CHATBOT_BRIDGE__ = bridge;
  return { sendCalls, stopCalls, attachCalls };
}

async function collectStream(stream: ReadableStream<UIMessageChunk>): Promise<UIMessageChunk[]> {
  const reader = stream.getReader();
  const out: UIMessageChunk[] = [];
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    out.push(value);
  }
  return out;
}

describe("UUIDv7 generator", () => {
  it("generates RFC 9562 UUIDv7 strings matching backend ParseConversationID/ParseMessageID", () => {
    const a = generateUUIDv7(1_735_000_000_000);
    const b = generateUUIDv7(1_735_000_000_000);
    const c = generateUUIDv7(1_735_000_000_005);

    expect(isUUIDv7(a)).toBe(true);
    expect(isUUIDv7(b)).toBe(true);
    expect(isUUIDv7(c)).toBe(true);
    expect(a).not.toBe(b);
    expect(a < b).toBe(true);
    expect(b < c).toBe(true);
    expect(isUUIDv7("not-a-uuid")).toBe(false);
    expect(isUUIDv7("550e8400-e29b-41d4-a716-446655440000")).toBe(false);
  });
});

describe("ChannelChatTransport", () => {
  afterEach(() => {
    delete window.__CHATBOT_BRIDGE__;
  });

  it("submits only the last message with parentId, skills, and streams chunks", async () => {
    const convId = generateUUIDv7();
    const prevAssistantId = generateUUIDv7();
    const latestUserId = generateUUIDv7();

    const { sendCalls } = installMockChatBridge({
      send: async (_req, out) => {
        out.push({ type: "start", messageId: generateUUIDv7() });
        out.push({ type: "text-start", id: "t1" });
        out.push({ type: "text-delta", id: "t1", delta: "Hello world" });
        out.push({ type: "text-end", id: "t1" });
        out.push({ type: "finish", finishReason: "stop" });
      },
    });

    const transport = new ChannelChatTransport({
      getModel: () => ({ provider: "anthropic", model: "claude-sonnet-4-6" }),
      getOptions: () => ({ webSearch: true, reasoningEffort: "high" }),
    });

    const messages: UIMessage[] = [
      { id: generateUUIDv7(), role: "user", parts: [{ type: "text", text: "Older question" }] },
      { id: prevAssistantId, role: "assistant", parts: [{ type: "text", text: "Older answer" }] },
      { id: latestUserId, role: "user", parts: [{ type: "text", text: "Latest question" }] },
    ];

    const stream = await transport.sendMessages({
      trigger: "submit-message",
      chatId: convId,
      messageId: undefined,
      messages,
      abortSignal: undefined,
      body: { skills: ["pdf-writer"] },
    });

    const chunks = await collectStream(stream);
    expect(chunks.map((c) => c.type)).toEqual(["start", "text-start", "text-delta", "text-end", "finish"]);

    expect(sendCalls).toHaveLength(1);
    const sent = sendCalls[0]!;
    expect(sent.conversationId).toBe(convId);
    expect(sent.trigger).toBe("submit");
    expect(sent.parentId).toBe(prevAssistantId);
    expect(sent.userMessage).toEqual({
      id: latestUserId,
      text: "Latest question",
      files: undefined,
    });
    expect(sent.skills).toEqual(["pdf-writer"]);
    expect(sent.options).toEqual({ webSearch: true, reasoningEffort: "high" });
    expect("messages" in sent).toBe(false);
  });

  it("maps regenerate-message to trigger regenerate with regenerateId", async () => {
    const convId = generateUUIDv7();
    const assistantId = generateUUIDv7();
    const { sendCalls } = installMockChatBridge({
      send: async (_req, out) => {
        out.push({ type: "finish", finishReason: "stop" });
      },
    });

    const transport = new ChannelChatTransport({
      getModel: () => ({ provider: "openai", model: "gpt-5" }),
      getOptions: () => ({}),
    });

    const stream = await transport.sendMessages({
      trigger: "regenerate-message",
      chatId: convId,
      messageId: assistantId,
      messages: [{ id: assistantId, role: "assistant", parts: [{ type: "text", text: "Old" }] }],
      abortSignal: undefined,
    });

    await collectStream(stream);
    expect(sendCalls[0]?.trigger).toBe("regenerate");
    expect(sendCalls[0]?.regenerateId).toBe(assistantId);
  });

  it("maps responded tool approvals to trigger continue with allowSession flag", async () => {
    const convId = generateUUIDv7();
    const assistantId = generateUUIDv7();
    const allowSet = new Set(["appr-1"]);

    const { sendCalls } = installMockChatBridge({
      send: async (_req, out) => {
        out.push({ type: "finish", finishReason: "stop" });
      },
    });

    const transport = new ChannelChatTransport({
      getModel: () => ({ provider: "anthropic", model: "claude-sonnet-4-6" }),
      getOptions: () => ({}),
      consumeAllowSession: (id) => {
        const had = allowSet.has(id);
        allowSet.delete(id);
        return had;
      },
    });

    const messages = [
      {
        id: assistantId,
        role: "assistant",
        parts: [
          {
            type: "tool-mcp__fs__read_file",
            toolCallId: "tc-1",
            state: "approval-responded",
            input: { path: "/tmp/a.txt" },
            approval: { id: "appr-1", approved: true },
          },
        ],
      },
    ] as unknown as UIMessage[];

    const stream = await transport.sendMessages({
      trigger: "submit-message",
      chatId: convId,
      messageId: undefined,
      messages,
      abortSignal: undefined,
    });

    await collectStream(stream);
    expect(sendCalls[0]?.trigger).toBe("continue");
    expect(sendCalls[0]?.approvals).toEqual([
      { approvalId: "appr-1", approved: true, reason: undefined, allowSession: true },
    ]);
  });

  it("closes channel and calls ChatService.stop on abortSignal", async () => {
    const convId = generateUUIDv7();
    const capturedChannels: LocalChannel<unknown>[] = [];

    const { stopCalls } = installMockChatBridge({
      send: async (_req, out) => {
        capturedChannels.push(out);
        await new Promise<void>((resolve) => {
          out.onclose = () => resolve();
        });
      },
    });

    const transport = new ChannelChatTransport({
      getModel: () => ({ provider: "anthropic", model: "claude-sonnet-4-6" }),
      getOptions: () => ({}),
    });

    const ac = new AbortController();
    const stream = await transport.sendMessages({
      trigger: "submit-message",
      chatId: convId,
      messageId: undefined,
      messages: [{ id: generateUUIDv7(), role: "user", parts: [{ type: "text", text: "Hi" }] }],
      abortSignal: ac.signal,
    });

    ac.abort();
    const chunks = await collectStream(stream);
    expect(chunks).toEqual([]);
    expect(capturedChannels[0]?.closed).toBe(true);
    expect(stopCalls).toEqual([convId]);
  });

  it("reconnects to active stream via ChatService.attach", async () => {
    const convId = generateUUIDv7();
    const { attachCalls } = installMockChatBridge({
      attach: async (_id, _from, out) => {
        out.push({ type: "text-delta", id: "t1", delta: "resumed" });
      },
    });

    const transport = new ChannelChatTransport({
      getModel: () => ({ provider: "anthropic", model: "claude-sonnet-4-6" }),
      getOptions: () => ({}),
    });

    const stream = await transport.reconnectToStream({ chatId: convId });
    expect(stream).not.toBeNull();
    const chunks = await collectStream(stream!);
    expect(attachCalls).toEqual([{ id: convId, from: 0 }]);
    expect(chunks).toEqual([{ type: "text-delta", id: "t1", delta: "resumed" }]);
  });
});
