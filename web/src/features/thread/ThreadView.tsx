import { useChat } from "@ai-sdk/react";
import { lastAssistantMessageIsCompleteWithApprovalResponses, type UIMessage } from "ai";
import { Check, ChevronLeft, ChevronRight, Copy, Ghost, Pencil, RotateCcw } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { BranchSiblings, ConversationDetail, MessageDTO, ModelRef, RunOptions } from "../../bridge/mygo";
import { ChannelChatTransport } from "../../bridge/transport";
import { generateUUIDv7 } from "../../bridge/uuid";
import { renderMessagePart } from "../../parts/registry";
import { extractSources, type ApprovalDecision, type ArtifactPartData } from "../../parts/types";
import { useSettingsStore } from "../../stores/settingsStore";
import { disabledServersFor } from "../../stores/chatToolsStore";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { greeting, relativeTime } from "../../ui/format";
import { Composer, type ComposerSubmitPayload } from "../composer/Composer";
import { ToolsButton } from "../composer/ToolsButton";

const SUGGESTIONS = [
  { label: "Explain code", text: "Explain what this code does and point out anything risky:\n\n" },
  { label: "Summarize a document", text: "Summarize the attached document in five bullet points, then list open questions." },
  { label: "Draft an email", text: "Draft a short, friendly email to " },
  { label: "Brainstorm", text: "Give me ten different ideas for " },
];

/** The empty-chat screen: a greeting, the composer, starters, and recent chats. */
function Welcome({ composer, onSuggest, temporary }: { composer: ReactNode; onSuggest: (text: string) => void; temporary: boolean }) {
  const recent = useSidebarStore((s) => s.conversations).slice(0, 3);
  const selectConversation = useSidebarStore((s) => s.selectConversation);
  return (
    <div className="flex w-full max-w-[720px] flex-col items-center">
      <h1 className="mb-6 text-center text-[28px] font-semibold tracking-[-0.025em] text-fg" data-testid="welcome-greeting">
        {temporary ? (
          <span className="inline-flex items-center gap-2.5">
            <Ghost className="h-7 w-7 text-fg-3" />
            Temporary chat
          </span>
        ) : (
          greeting()
        )}
      </h1>
      {temporary && (
        <p className="-mt-3 mb-5 text-center text-[13px] text-fg-3">
          It won't appear in your history or search, and is deleted when you leave it.
        </p>
      )}
      <div className="w-full">{composer}</div>
      <div className="mt-3 flex flex-wrap justify-center gap-1.5">
        {SUGGESTIONS.map((sug) => (
          <button
            key={sug.label}
            type="button"
            onClick={() => onSuggest(sug.text)}
            className="focus-ring cursor-default rounded-full px-3 py-1.5 text-[12.5px] text-fg-2 shadow-[0_0_0_0.5px_var(--border-strong)] transition-colors hover:bg-hover hover:text-fg"
          >
            {sug.label}
          </button>
        ))}
      </div>
      {!temporary && recent.length > 0 && (
        <div className="mt-10 w-full" data-testid="welcome-recent">
          <div className="mb-2 px-1 text-[12px] font-semibold text-fg-3">Recent chats</div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            {recent.map((c) => (
              <button
                key={c.id}
                type="button"
                onClick={() => selectConversation(c.id)}
                className="focus-ring flex min-w-0 cursor-default flex-col gap-1 rounded-[12px] bg-raised px-3.5 py-3 text-left shadow-raised transition-colors hover:bg-elevated dark:bg-white/[0.04] dark:hover:bg-white/[0.07]"
              >
                <span dir="auto" className="line-clamp-2 text-[13px] font-medium leading-snug text-fg wrap-anywhere">
                  {c.title || "Untitled"}
                </span>
                <span className="text-[11.5px] text-fg-3">{relativeTime(c.updatedAt)}</span>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function dtoToUIMessage(dto: MessageDTO): UIMessage {
  return {
    id: dto.id,
    role: dto.role,
    parts: (dto.parts ?? []) as UIMessage["parts"],
  };
}

function messageTextContent(msg: UIMessage): string {
  return (msg.parts ?? [])
    .filter((p): p is { type: "text"; text: string } => p.type === "text" && typeof (p as { text?: unknown }).text === "string")
    .map((p) => p.text)
    .join("\n");
}

export interface ThreadViewProps {
  conversationId: string;
  isDraft: boolean;
  onOpenSettings?: (tab?: SettingsTab) => void;
}

export function ThreadView({ conversationId, isDraft, onOpenSettings }: ThreadViewProps) {
  const selectedModel = useSettingsStore((s) => s.selectedModel);
  const settings = useSettingsStore((s) => s.settings);
  const searchKeyConfigured = useSettingsStore((s) => s.searchKeyConfigured);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);
  const getModelInfo = useSettingsStore((s) => s.getModelInfo);

  const markPersisted = useSidebarStore((s) => s.markPersisted);
  const temporary = useSidebarStore((s) => s.temporary);
  const [seed, setSeed] = useState<{ text: string; key: number } | undefined>();
  const loadConversations = useSidebarStore((s) => s.loadConversations);

  const openArtifact = useUIStore((s) => s.openArtifact);
  const openMCPApp = useUIStore((s) => s.openMCPApp);

  const [branches, setBranches] = useState<Record<string, BranchSiblings>>({});
  const [metaById, setMetaById] = useState<Record<string, MessageDTO>>({});
  const [editingMessageId, setEditingMessageId] = useState<string | null>(null);
  const [editingText, setEditingText] = useState("");
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [hydratedId, setHydratedId] = useState<string | null>(null);
  const hydrating = !isDraft && hydratedId !== conversationId;

  const runOptionsRef = useRef<RunOptions>({});
  const selectedModelRef = useRef<ModelRef | null>(selectedModel);
  selectedModelRef.current = selectedModel;
  const allowSessionRef = useRef<Set<string>>(new Set());
  const seenArtifactsRef = useRef<Set<string>>(new Set());
  const hydratedConversationRef = useRef<string | null>(null);
  const bottomRef = useRef<HTMLDivElement | null>(null);

  const transport = useMemo(
    () =>
      new ChannelChatTransport({
        getModel: () => selectedModelRef.current,
        getOptions: () => runOptionsRef.current,
        getNewChat: () => {
          const { temporary: isTemporary, draftSystemPrompt } = useSidebarStore.getState();
          return { temporary: isTemporary, systemPrompt: draftSystemPrompt };
        },
        consumeAllowSession: (approvalId: string) => {
          const had = allowSessionRef.current.has(approvalId);
          allowSessionRef.current.delete(approvalId);
          return had;
        },
      }),
    [],
  );

  const {
    messages,
    setMessages,
    sendMessage,
    regenerate,
    stop,
    resumeStream,
    addToolApprovalResponse,
    status,
    error,
    clearError,
  } = useChat({
    id: conversationId,
    transport,
    generateId: generateUUIDv7,
    sendAutomaticallyWhen: lastAssistantMessageIsCompleteWithApprovalResponses,
    onFinish: () => {
      void loadConversations();
      void hydrateConversation(conversationId, false, true);
    },
    onError: (err) => {
      toast.error(err.message || "Generation failed");
    },
  });

  const hydrateConversation = useCallback(
    async (id: string, allowResume: boolean, preserveIfEmpty = false) => {
      try {
        const detail: ConversationDetail = await api.conversations.get(id);
        const dtoMessages = detail.messages ?? [];
        if (preserveIfEmpty && dtoMessages.length === 0) {
          return;
        }
        setBranches(detail.branches ?? {});
        const meta: Record<string, MessageDTO> = {};
        for (const dto of dtoMessages) {
          meta[dto.id] = dto;
          for (const raw of dto.parts ?? []) {
            const p = raw as Partial<ArtifactPartData>;
            if (p.type === "data-artifact" && p.data?.artifactId) {
              seenArtifactsRef.current.add(`${p.data.artifactId}@${p.data.version}`);
            }
          }
        }
        setMetaById(meta);
        if (detail.model) {
          setSelectedModel(detail.model);
        }
        setMessages(dtoMessages.map(dtoToUIMessage));

        if (
          allowResume &&
          (detail.runState === "starting" ||
            detail.runState === "streaming" ||
            detail.runState === "running-tools")
        ) {
          void resumeStream();
        }
      } catch {
        if (!preserveIfEmpty) {
          setBranches({});
          setMetaById({});
        }
      } finally {
        setHydratedId(id);
      }
    },
    [resumeStream, setMessages, setSelectedModel],
  );

  useEffect(() => {
    if (hydratedConversationRef.current === conversationId) {
      return;
    }
    hydratedConversationRef.current = conversationId;
    seenArtifactsRef.current.clear();
    setEditingMessageId(null);
    if (isDraft) {
      setMessages([]);
      setBranches({});
      setMetaById({});
      return;
    }
    void hydrateConversation(conversationId, true, false);
  }, [conversationId, isDraft, hydrateConversation, setMessages]);

  useEffect(() => {
    for (const msg of messages) {
      for (const raw of msg.parts ?? []) {
        const p = raw as Partial<ArtifactPartData>;
        if (p.type === "data-artifact" && p.data?.artifactId) {
          const key = `${p.data.artifactId}@${p.data.version}`;
          if (!seenArtifactsRef.current.has(key)) {
            seenArtifactsRef.current.add(key);
            openArtifact({
              artifactId: p.data.artifactId,
              version: p.data.version,
              title: p.data.title,
              kind: p.data.kind,
            });
          }
        }
      }
    }
  }, [messages, openArtifact]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [messages.length, status]);

  const handleSubmit = useCallback(
    async (payload: ComposerSubmitPayload) => {
      if (!selectedModelRef.current) {
        toast.error("Configure a provider and model in Settings first.");
        return;
      }
      clearError();
      const off = disabledServersFor(conversationId);
      runOptionsRef.current = {
        webSearch: payload.webSearch || undefined,
        reasoningEffort: payload.reasoningEffort,
        disabledMCPServers: off.length > 0 ? off : undefined,
      };
      markPersisted(conversationId);

      const parts: Array<
        | { type: "text"; text: string }
        | { type: "file"; mediaType: string; filename?: string; url: string }
      > = [];
      if (payload.text) {
        parts.push({ type: "text", text: payload.text });
      }
      for (const f of payload.files) {
        parts.push({
          type: "file",
          mediaType: f.mediaType,
          filename: f.filename,
          url: f.url,
        });
      }

      await sendMessage(
        {
          role: "user",
          parts,
        },
        {
          body: {
            options: runOptionsRef.current,
          },
        },
      );
    },
    [clearError, conversationId, markPersisted, sendMessage],
  );

  const handleApproveTool = useCallback(
    (decision: ApprovalDecision) => {
      if (decision.allowSession) {
        allowSessionRef.current.add(decision.approvalId);
      }
      void addToolApprovalResponse({
        id: decision.approvalId,
        approved: decision.approved,
        reason: decision.reason,
      });
    },
    [addToolApprovalResponse],
  );

  const handleSwitchBranch = async (targetSiblingId: string) => {
    try {
      const detail = await api.conversations.switchBranch(conversationId, targetSiblingId);
      setBranches(detail.branches ?? {});
      const meta: Record<string, MessageDTO> = {};
      for (const dto of detail.messages ?? []) {
        meta[dto.id] = dto;
      }
      setMetaById(meta);
      setMessages((detail.messages ?? []).map(dtoToUIMessage));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to switch branch");
    }
  };

  const handleSaveEdit = async (msg: UIMessage, msgIndex: number) => {
    const trimmed = editingText.trim();
    if (!trimmed) return;
    setEditingMessageId(null);

    const parentId = metaById[msg.id]?.parentId ?? (msgIndex > 0 ? messages[msgIndex - 1]?.id : undefined);
    syncChatTools();
    setMessages(messages.slice(0, msgIndex));
    await sendMessage(
      { text: trimmed },
      {
        body: {
          parentId: parentId ?? undefined,
          options: runOptionsRef.current,
        },
      },
    );
  };

  // Tools switched in the Tools popover apply to edits and regenerations too.
  const syncChatTools = () => {
    const off = disabledServersFor(conversationId);
    runOptionsRef.current = { ...runOptionsRef.current, disabledMCPServers: off.length > 0 ? off : undefined };
  };

  const handleRegenerate = async (assistantMessageId: string) => {
    syncChatTools();
    await regenerate({
      messageId: assistantMessageId,
      body: {
        regenerateId: assistantMessageId,
        model: selectedModelRef.current ?? undefined,
        options: runOptionsRef.current,
      },
    });
  };

  const handleCopy = async (msg: UIMessage) => {
    try {
      await navigator.clipboard.writeText(messageTextContent(msg));
      setCopiedId(msg.id);
      window.setTimeout(() => setCopiedId((prev) => (prev === msg.id ? null : prev)), 1500);
    } catch {
      toast.error("Clipboard copy unavailable");
    }
  };

  const isStreaming = status === "submitted" || status === "streaming";
  const modelInfo = getModelInfo(selectedModel);
  const hasFallbackSearch = Boolean(settings.searchBackend && searchKeyConfigured[settings.searchBackend]);

  const composer = (
    <Composer
      modelInfo={modelInfo}
      hasFallbackSearch={hasFallbackSearch}
      isStreaming={isStreaming}
      disabled={!selectedModel}
      onSubmit={handleSubmit}
      onStop={() => {
        void stop();
      }}
      seed={seed}
      toolsSlot={<ToolsButton chatId={conversationId} onManage={() => onOpenSettings?.("mcp")} />}
    />
  );

  return (
    <div className="relative flex min-w-0 flex-1 flex-col bg-main">
      {messages.length === 0 && !hydrating ? (
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center overflow-y-auto px-6 pb-[12vh]">
          <Welcome composer={composer} temporary={temporary} onSuggest={(text) => setSeed((prev) => ({ text, key: (prev?.key ?? 0) + 1 }))} />
        </div>
      ) : (
        <>
          <div className="scroll-fade-y min-h-0 flex-1 overflow-y-auto">
            <div data-testid="message-list" className="mx-auto flex w-full max-w-[740px] flex-col gap-9 px-8 pb-10 pt-6">
              {messages.map((msg, idx) => {
                const isUser = msg.role === "user";
                const isLast = idx === messages.length - 1;
                const branch = branches[msg.id];
                const dto = metaById[msg.id];
                const sources = extractSources(msg.parts ?? []);
                const isEditing = editingMessageId === msg.id;
                const busy = isLast && isStreaming;

                return (
                  <article
                    key={msg.id}
                    data-testid={`message-${msg.role}-${idx}`}
                    className={cn("group relative flex flex-col", isUser ? "items-end" : "items-start")}
                  >
                    {isUser ? (
                      isEditing ? (
                        <div className="w-full max-w-[85%] rounded-[18px] bg-raised p-3 shadow-composer">
                          <textarea
                            autoFocus
                            value={editingText}
                            onChange={(e) => setEditingText(e.target.value)}
                            rows={3}
                            className="w-full resize-none bg-transparent px-1 text-[15px] leading-relaxed text-fg outline-none"
                          />
                          <div className="mt-2 flex justify-end gap-1.5">
                            <Button variant="ghost" size="sm" onClick={() => setEditingMessageId(null)}>
                              Cancel
                            </Button>
                            <Button variant="primary" size="sm" onClick={() => void handleSaveEdit(msg, idx)}>
                              Save & Send
                            </Button>
                          </div>
                        </div>
                      ) : (
                        <div className="max-w-[80%] rounded-[18px] bg-[var(--surface-user-bubble)] px-4 py-2.5 text-[15px] leading-[1.6] tracking-[-0.006em] text-fg">
                          <div className="space-y-2 whitespace-pre-wrap break-words">
                            {(msg.parts ?? []).map((part, pIdx) =>
                              renderMessagePart(part, `${msg.id}-${pIdx}`, {
                                conversationId,
                                messageId: msg.id,
                                isStreaming: false,
                                sources: [],
                              }),
                            )}
                          </div>
                        </div>
                      )
                    ) : (
                      <div className="w-full min-w-0">
                        {(msg.parts ?? []).map((part, pIdx) =>
                          renderMessagePart(part, `${msg.id}-${pIdx}`, {
                            conversationId,
                            messageId: msg.id,
                            isStreaming: busy,
                            sources,
                            onApproveTool: handleApproveTool,
                            onOpenArtifact: (art) => openArtifact(art),
                            onOpenMCPApp: (app) => openMCPApp(app),
                          }),
                        )}

                        {busy && (msg.parts ?? []).length === 0 && (
                          <div className="text-shimmer text-[14px] font-medium">Thinking…</div>
                        )}

                        {dto?.status === "aborted" && (
                          <div className="mt-3 text-[12px] text-fg-3">Stopped</div>
                        )}

                        {dto?.status === "error" && dto.errorText && (
                          <ErrorNote>{dto.errorText}</ErrorNote>
                        )}
                      </div>
                    )}

                    {!isEditing && !busy && dto?.status !== "awaiting-approval" && (
                      <div
                        className={cn(
                          "flex h-7 items-center gap-0.5 text-fg-3 transition-opacity duration-150",
                          isUser ? "absolute right-0 top-full -mr-1.5 mt-1" : "-ml-1.5 mt-1.5",
                          isLast || (branch && branch.total > 1) ? "opacity-100" : "opacity-0 group-hover:opacity-100",
                        )}
                      >
                        {branch && branch.total > 1 && (
                          <div
                            data-testid={`branch-switcher-${msg.id}`}
                            className="mr-1 inline-flex items-center text-[12px] text-fg-2"
                          >
                            <ActionButton
                              label="Previous branch"
                              disabled={branch.currentIndex <= 0}
                              onClick={() => {
                                const target = branch.siblingIds[branch.currentIndex - 1];
                                if (target) void handleSwitchBranch(target);
                              }}
                            >
                              <ChevronLeft />
                            </ActionButton>
                            <span className="tabular min-w-[28px] text-center">
                              {branch.currentIndex + 1}/{branch.total}
                            </span>
                            <ActionButton
                              label="Next branch"
                              disabled={branch.currentIndex >= branch.total - 1}
                              onClick={() => {
                                const target = branch.siblingIds[branch.currentIndex + 1];
                                if (target) void handleSwitchBranch(target);
                              }}
                            >
                              <ChevronRight />
                            </ActionButton>
                          </div>
                        )}

                        {isUser && (
                          <ActionButton
                            label="Edit message"
                            onClick={() => {
                              setEditingMessageId(msg.id);
                              setEditingText(messageTextContent(msg));
                            }}
                          >
                            <Pencil />
                          </ActionButton>
                        )}

                        {!isUser && (
                          <>
                            <ActionButton label="Copy reply" onClick={() => void handleCopy(msg)}>
                              {copiedId === msg.id ? <Check className="text-success" /> : <Copy />}
                            </ActionButton>
                            <ActionButton label="Regenerate reply" onClick={() => void handleRegenerate(msg.id)}>
                              <RotateCcw />
                            </ActionButton>
                          </>
                        )}
                      </div>
                    )}
                  </article>
                );
              })}

              {error && <ErrorNote>{error.message}</ErrorNote>}

              <div ref={bottomRef} />
            </div>
          </div>
          <div className="mx-auto w-full max-w-[760px] px-8 pb-5">
            {composer}
            {temporary && (
              <p data-testid="temporary-banner" className="mt-2 flex items-center justify-center gap-1.5 text-[11.5px] text-fg-3">
                <Ghost className="h-3 w-3" />
                Temporary chat · not saved to history
              </p>
            )}
          </div>
        </>
      )}

    </div>
  );
}

function ActionButton({
  label,
  onClick,
  disabled,
  children,
}: {
  label: string;
  onClick: () => void;
  disabled?: boolean;
  children: React.ReactNode;
}) {
  return (
    <Button variant="ghost" size="icon" title={label} aria-label={label} disabled={disabled} onClick={onClick} className="text-fg-3">
      {children}
    </Button>
  );
}

function ErrorNote({ children }: { children: React.ReactNode }) {
  return (
    <div className="mt-3 flex gap-2.5 rounded-[12px] bg-[color-mix(in_srgb,var(--danger)_8%,transparent)] px-3.5 py-3 text-[13px] leading-relaxed text-danger">
      <span className="mt-[7px] h-1.5 w-1.5 shrink-0 rounded-full bg-current" />
      <span className="min-w-0 break-words">{children}</span>
    </div>
  );
}
