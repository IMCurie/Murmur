import type { ChatRequestOptions, ChatTransport, UIMessage, UIMessageChunk } from "ai";
import { api, type BridgeChannel } from "./client";
import type { ApprovalReply, FilePart, ModelRef, RunOptions, SendRequest } from "./mygo";
import { generateUUIDv7, isUUIDv7 } from "./uuid";

export interface TransportRequestOverrides {
  parentId?: string;
  regenerateId?: string;
  model?: ModelRef;
  skills?: string[];
  options?: RunOptions;
  approvals?: ApprovalReply[];
  trigger?: "submit" | "regenerate" | "continue";
}

export interface ChannelChatTransportConfig {
  getModel: () => ModelRef | null;
  getOptions: () => RunOptions;
  getSkills?: () => string[];
  /** Settings for a conversation that doesn't exist yet; the backend ignores them afterwards. */
  getNewChat?: () => { temporary?: boolean; systemPrompt?: string };
  consumeAllowSession?: (approvalId: string) => boolean;
}

type ToolPartLike = {
  type?: string;
  state?: string;
  approval?: {
    id?: string;
    approved?: boolean;
    reason?: string;
  };
};

function parseChunk(raw: unknown): UIMessageChunk | null {
  if (typeof raw === "string") {
    try {
      return JSON.parse(raw) as UIMessageChunk;
    } catch {
      return null;
    }
  }
  if (raw && typeof raw === "object") {
    return raw as UIMessageChunk;
  }
  return null;
}

function extractUserInput(message: UIMessage): { id: string; text: string; files?: FilePart[] } {
  const texts: string[] = [];
  const files: FilePart[] = [];

  for (const part of message.parts ?? []) {
    if (part.type === "text" && typeof part.text === "string") {
      texts.push(part.text);
    } else if (part.type === "file") {
      const filePart = part as { mediaType?: string; filename?: string; url?: string };
      if (filePart.url && filePart.mediaType) {
        files.push({
          mediaType: filePart.mediaType,
          filename: filePart.filename,
          url: filePart.url,
        });
      }
    }
  }

  return {
    id: isUUIDv7(message.id) ? message.id : generateUUIDv7(),
    text: texts.join("\n"),
    files: files.length > 0 ? files : undefined,
  };
}

function extractRespondedApprovals(
  message: UIMessage,
  consumeAllowSession?: (approvalId: string) => boolean,
): ApprovalReply[] {
  const replies: ApprovalReply[] = [];
  for (const rawPart of message.parts ?? []) {
    const part = rawPart as ToolPartLike;
    if (
      part.state === "approval-responded" &&
      part.approval &&
      typeof part.approval.id === "string" &&
      typeof part.approval.approved === "boolean"
    ) {
      const allowSession = consumeAllowSession ? consumeAllowSession(part.approval.id) : false;
      replies.push({
        approvalId: part.approval.id,
        approved: part.approval.approved,
        reason: part.approval.reason,
        ...(allowSession ? { allowSession: true } : {}),
      });
    }
  }
  return replies;
}

function channelToReadableStream(
  channel: BridgeChannel<unknown>,
  invoke: () => Promise<void>,
  onAbort?: () => void,
  abortSignal?: AbortSignal,
): ReadableStream<UIMessageChunk> {
  return new ReadableStream<UIMessageChunk>({
    start(controller) {
      let finished = false;
      let aborted = false;

      const finish = () => {
        if (finished) return;
        finished = true;
        abortSignal?.removeEventListener("abort", handleAbort);
        try {
          controller.close();
        } catch {
          return;
        }
      };

      const fail = (err: unknown) => {
        if (finished) return;
        finished = true;
        abortSignal?.removeEventListener("abort", handleAbort);
        if (aborted) {
          try {
            controller.close();
          } catch {
            return;
          }
          return;
        }
        try {
          controller.error(err instanceof Error ? err : new Error(String(err)));
        } catch {
          return;
        }
      };

      const handleAbort = () => {
        aborted = true;
        channel.close();
        onAbort?.();
        finish();
      };

      if (abortSignal) {
        if (abortSignal.aborted) {
          handleAbort();
          return;
        }
        abortSignal.addEventListener("abort", handleAbort, { once: true });
      }

      channel.onmessage = (raw) => {
        if (finished) return;
        const chunk = parseChunk(raw);
        if (chunk) {
          try {
            controller.enqueue(chunk);
          } catch {
            channel.close();
          }
        }
      };

      channel.onclose = () => {
        finish();
      };

      invoke()
        .then(() => {
          channel.close();
          finish();
        })
        .catch((err) => {
          channel.close();
          fail(err);
        });
    },
    cancel() {
      channel.close();
      onAbort?.();
    },
  });
}

export class ChannelChatTransport implements ChatTransport<UIMessage> {
  readonly resumeStreamIsReplay = true;
  private readonly config: ChannelChatTransportConfig;

  constructor(config: ChannelChatTransportConfig) {
    this.config = config;
  }

  async sendMessages(
    options: {
      trigger: "submit-message" | "regenerate-message";
      chatId: string;
      messageId: string | undefined;
      messages: UIMessage[];
      abortSignal: AbortSignal | undefined;
    } & ChatRequestOptions,
  ): Promise<ReadableStream<UIMessageChunk>> {
    const body = (options.body ?? {}) as TransportRequestOverrides;
    const model = body.model ?? this.config.getModel();
    if (!model) {
      throw new Error("No model selected. Configure a provider in Settings first.");
    }

    const conversationId = isUUIDv7(options.chatId) ? options.chatId : generateUUIDv7();
    const lastMessage = options.messages[options.messages.length - 1];
    const reqOptions = body.options ?? this.config.getOptions();

    const req = this.buildSendRequest({
      conversationId,
      aiTrigger: options.trigger,
      messageId: options.messageId,
      messages: options.messages,
      lastMessage,
      model,
      options: reqOptions,
      overrides: body,
    });

    const channel = api.createChannel<unknown>();
    return channelToReadableStream(
      channel,
      () => api.chat.send(req, channel),
      () => {
        void api.chat.stop(conversationId).catch(() => {});
      },
      options.abortSignal,
    );
  }

  async reconnectToStream(
    options: {
      chatId: string;
      abortSignal?: AbortSignal;
    } & ChatRequestOptions,
  ): Promise<ReadableStream<UIMessageChunk> | null> {
    if (!isUUIDv7(options.chatId)) {
      return null;
    }
    const channel = api.createChannel<unknown>();
    return channelToReadableStream(
      channel,
      () => api.chat.attach(options.chatId, 0, channel),
      undefined,
      options.abortSignal,
    );
  }

  private buildSendRequest(params: {
    conversationId: string;
    aiTrigger: "submit-message" | "regenerate-message";
    messageId: string | undefined;
    messages: UIMessage[];
    lastMessage: UIMessage | undefined;
    model: ModelRef;
    options: RunOptions;
    overrides: TransportRequestOverrides;
  }): SendRequest {
    const { conversationId, aiTrigger, messageId, messages, lastMessage, model, options, overrides } = params;

    if (overrides.trigger === "regenerate" || aiTrigger === "regenerate-message") {
      const targetId = overrides.regenerateId ?? messageId ?? lastMessage?.id;
      return {
        conversationId,
        trigger: "regenerate",
        ...(targetId ? { regenerateId: targetId } : {}),
        model,
        options,
      };
    }

    const extractedApprovals =
      overrides.approvals ??
      (lastMessage && lastMessage.role === "assistant"
        ? extractRespondedApprovals(lastMessage, this.config.consumeAllowSession)
        : []);

    if (overrides.trigger === "continue" || extractedApprovals.length > 0) {
      return {
        conversationId,
        trigger: "continue",
        approvals: extractedApprovals,
        model,
        options,
      };
    }

    if (!lastMessage) {
      throw new Error("Cannot submit without a user message.");
    }

    const previousMessage = messages.length >= 2 ? messages[messages.length - 2] : undefined;
    const parentId = overrides.parentId ?? (previousMessage && isUUIDv7(previousMessage.id) ? previousMessage.id : undefined);
    const skills = overrides.skills ?? this.config.getSkills?.() ?? [];
    const newChat = this.config.getNewChat?.() ?? {};

    return {
      conversationId,
      trigger: "submit",
      ...(parentId ? { parentId } : {}),
      userMessage: extractUserInput(lastMessage),
      model,
      ...(skills.length > 0 ? { skills } : {}),
      ...(newChat.temporary ? { temporary: true } : {}),
      ...(newChat.systemPrompt?.trim() ? { systemPrompt: newChat.systemPrompt.trim() } : {}),
      options,
    };
  }
}
