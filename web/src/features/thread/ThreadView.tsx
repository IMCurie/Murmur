import { useChat } from "@ai-sdk/react";
import NumberFlow from "@number-flow/react";
import { lastAssistantMessageIsCompleteWithApprovalResponses, type UIMessage } from "ai";
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Copy,
  Globe,
  Pencil,
  RotateCcw,
  SlidersHorizontal,
} from "lucide-react";
import { motion } from "motion/react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { BranchSiblings, ConversationDetail, MessageDTO, ModelRef, RunOptions } from "../../bridge/mygo";
import { ChannelChatTransport } from "../../bridge/transport";
import { generateUUIDv7 } from "../../bridge/uuid";
import { renderMessagePart } from "../../parts/registry";
import { extractSources, type ApprovalDecision, type ArtifactPartData } from "../../parts/types";
import { useSettingsStore } from "../../stores/settingsStore";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { ModalDialog } from "../../ui/Dialog";
import { Composer, type ComposerSubmitPayload } from "../composer/Composer";
import { OnboardingCard } from "./OnboardingCard";
import { SourcesDrawer } from "./SourcesDrawer";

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
  onOpenSettingsTab: (tab: SettingsTab) => void;
}

export function ThreadView({ conversationId, isDraft, onOpenSettingsTab }: ThreadViewProps) {
  const selectedModel = useSettingsStore((s) => s.selectedModel);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const settings = useSettingsStore((s) => s.settings);
  const searchKeyConfigured = useSettingsStore((s) => s.searchKeyConfigured);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);
  const getModelInfo = useSettingsStore((s) => s.getModelInfo);

  const markPersisted = useSidebarStore((s) => s.markPersisted);
  const loadConversations = useSidebarStore((s) => s.loadConversations);

  const openArtifact = useUIStore((s) => s.openArtifact);
  const openMCPApp = useUIStore((s) => s.openMCPApp);
  const sourcesDrawerMessageId = useUIStore((s) => s.sourcesDrawerMessageId);
  const setSourcesDrawerMessageId = useUIStore((s) => s.setSourcesDrawerMessageId);
  const pendingFixPrompt = useUIStore((s) => s.pendingFixPrompt);
  const consumeFixPrompt = useUIStore((s) => s.consumeFixPrompt);

  const [branches, setBranches] = useState<Record<string, BranchSiblings>>({});
  const [metaById, setMetaById] = useState<Record<string, MessageDTO>>({});
  const [systemPrompt, setSystemPrompt] = useState("");
  const [systemPromptOpen, setSystemPromptOpen] = useState(false);
  const [editingMessageId, setEditingMessageId] = useState<string | null>(null);
  const [editingText, setEditingText] = useState("");
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [regenModelMenuId, setRegenModelMenuId] = useState<string | null>(null);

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
        setSystemPrompt(detail.conversation.systemPrompt ?? "");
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
    setRegenModelMenuId(null);
    setSourcesDrawerMessageId(null);
    if (isDraft) {
      setMessages([]);
      setBranches({});
      setMetaById({});
      setSystemPrompt("");
      return;
    }
    void hydrateConversation(conversationId, true, false);
  }, [conversationId, isDraft, hydrateConversation, setMessages, setSourcesDrawerMessageId]);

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
      runOptionsRef.current = {
        webSearch: payload.webSearch || undefined,
        reasoningEffort: payload.reasoningEffort,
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
            skills: payload.skills,
            options: runOptionsRef.current,
          },
        },
      );
    },
    [clearError, conversationId, markPersisted, sendMessage],
  );

  useEffect(() => {
    if (!pendingFixPrompt) return;
    const prompt = consumeFixPrompt();
    if (prompt) {
      void handleSubmit({
        text: prompt,
        files: [],
        skills: [],
        webSearch: false,
      });
    }
  }, [pendingFixPrompt, consumeFixPrompt, handleSubmit]);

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

  const handleRegenerate = async (assistantMessageId: string, overrideModel?: ModelRef) => {
    setRegenModelMenuId(null);
    if (overrideModel) {
      setSelectedModel(overrideModel);
    }
    await regenerate({
      messageId: assistantMessageId,
      body: {
        regenerateId: assistantMessageId,
        model: overrideModel ?? selectedModelRef.current ?? undefined,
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

  const handleSaveSystemPrompt = async () => {
    try {
      if (!isDraft) {
        await api.conversations.updateSystemPrompt(conversationId, systemPrompt);
      }
      setSystemPromptOpen(false);
      toast.success("System prompt saved");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save system prompt");
    }
  };

  const isStreaming = status === "submitted" || status === "streaming";
  const modelInfo = getModelInfo(selectedModel);
  const enabledModels = Object.values(modelsByProvider)
    .flat()
    .filter((m) => m.enabled);
  const hasFallbackSearch = Boolean(settings.searchBackend && searchKeyConfigured[settings.searchBackend]);

  const activeSources = useMemo(() => {
    if (!sourcesDrawerMessageId) return [];
    const target = messages.find((m) => m.id === sourcesDrawerMessageId);
    return target ? extractSources(target.parts ?? []) : [];
  }, [messages, sourcesDrawerMessageId]);

  return (
    <div className="relative flex min-w-0 flex-1 flex-col bg-[var(--surface-main)]">
      {!isDraft && (
        <div className="flex items-center justify-end border-b border-[var(--border-subtle)]/60 px-4 py-1">
          <Button
            variant="ghost"
            size="xs"
            onClick={() => setSystemPromptOpen(true)}
            className="text-[11px] text-[var(--text-muted)]"
          >
            <SlidersHorizontal className="h-3 w-3" />
            <span>System Prompt</span>
          </Button>
        </div>
      )}

      <div className="min-h-0 flex-1 overflow-y-auto">
        {messages.length === 0 ? (
          <div className="flex min-h-full items-center justify-center">
            <OnboardingCard onOpenSettingsTab={onOpenSettingsTab} />
          </div>
        ) : (
          <div
            data-testid="message-list"
            className="mx-auto flex w-full max-w-[720px] flex-col gap-6 px-4 py-6"
          >
            {messages.map((msg, idx) => {
              const isUser = msg.role === "user";
              const isLast = idx === messages.length - 1;
              const branch = branches[msg.id];
              const dto = metaById[msg.id];
              const sources = extractSources(msg.parts ?? []);
              const isEditing = editingMessageId === msg.id;

              return (
                <motion.article
                  key={msg.id}
                  data-testid={`message-${msg.role}-${idx}`}
                  initial={{ opacity: 0, y: 6 }}
                  animate={{ opacity: 1, y: 0 }}
                  transition={{ duration: 0.16, ease: "easeOut" }}
                  className={isUser ? "group flex flex-col items-end" : "group flex flex-col items-start"}
                >
                  {isUser ? (
                    <div className="max-w-[85%] rounded-2xl bg-[var(--surface-user-bubble)] px-4 py-2.5 text-[14.5px] leading-relaxed text-[var(--text-primary)]">
                      {isEditing ? (
                        <div className="min-w-[280px] space-y-2">
                          <textarea
                            autoFocus
                            value={editingText}
                            onChange={(e) => setEditingText(e.target.value)}
                            rows={3}
                            className="w-full resize-y rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] p-2 text-sm text-[var(--text-primary)] focus:outline-none"
                          />
                          <div className="flex justify-end gap-1.5">
                            <Button variant="ghost" size="xs" onClick={() => setEditingMessageId(null)}>
                              Cancel
                            </Button>
                            <Button variant="primary" size="xs" onClick={() => void handleSaveEdit(msg, idx)}>
                              Save & Send
                            </Button>
                          </div>
                        </div>
                      ) : (
                        <div className="space-y-1.5 whitespace-pre-wrap">
                          {(msg.parts ?? []).map((part, pIdx) =>
                            renderMessagePart(part, `${msg.id}-${pIdx}`, {
                              conversationId,
                              messageId: msg.id,
                              isStreaming: false,
                              sources: [],
                            }),
                          )}
                        </div>
                      )}
                    </div>
                  ) : (
                    <div className="w-full min-w-0">
                      {(msg.parts ?? []).map((part, pIdx) =>
                        renderMessagePart(part, `${msg.id}-${pIdx}`, {
                          conversationId,
                          messageId: msg.id,
                          isStreaming: isLast && isStreaming,
                          sources,
                          onApproveTool: handleApproveTool,
                          onOpenArtifact: (art) => openArtifact(art),
                          onOpenMCPApp: (app) => openMCPApp(app),
                        }),
                      )}

                      {dto?.status === "aborted" && (
                        <div className="mt-2">
                          <Badge tone="neutral">Stopped</Badge>
                        </div>
                      )}

                      {dto?.status === "error" && dto.errorText && (
                        <div className="mt-2 rounded-lg bg-red-500/10 px-3 py-2 text-xs text-red-600 dark:text-red-400">
                          {dto.errorText}
                        </div>
                      )}
                    </div>
                  )}

                  <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--text-muted)]">
                    {branch && branch.total > 1 && (
                      <div
                        data-testid={`branch-switcher-${msg.id}`}
                        className="inline-flex items-center gap-0.5 rounded-md border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-1 py-0.5 text-[11px] text-[var(--text-secondary)]"
                      >
                        <button
                          type="button"
                          aria-label="Previous branch"
                          disabled={branch.currentIndex <= 0}
                          onClick={() => {
                            const target = branch.siblingIds[branch.currentIndex - 1];
                            if (target) void handleSwitchBranch(target);
                          }}
                          className="cursor-pointer rounded p-0.5 hover:bg-black/5 disabled:opacity-35 dark:hover:bg-white/10"
                        >
                          <ChevronLeft className="h-3 w-3" />
                        </button>
                        <span className="px-1 font-mono text-[10.5px]">
                          {branch.currentIndex + 1}/{branch.total}
                        </span>
                        <button
                          type="button"
                          aria-label="Next branch"
                          disabled={branch.currentIndex >= branch.total - 1}
                          onClick={() => {
                            const target = branch.siblingIds[branch.currentIndex + 1];
                            if (target) void handleSwitchBranch(target);
                          }}
                          className="cursor-pointer rounded p-0.5 hover:bg-black/5 disabled:opacity-35 dark:hover:bg-white/10"
                        >
                          <ChevronRight className="h-3 w-3" />
                        </button>
                      </div>
                    )}

                    {isUser && !isEditing && (
                      <button
                        type="button"
                        aria-label="Edit message"
                        onClick={() => {
                          setEditingMessageId(msg.id);
                          setEditingText(messageTextContent(msg));
                        }}
                        className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 opacity-0 transition-opacity hover:bg-black/5 hover:text-[var(--text-primary)] group-hover:opacity-100 dark:hover:bg-white/8"
                      >
                        <Pencil className="h-3 w-3" />
                        <span>Edit</span>
                      </button>
                    )}

                    {!isUser && !(isLast && isStreaming) && (
                      <>
                        <button
                          type="button"
                          aria-label="Copy reply"
                          onClick={() => void handleCopy(msg)}
                          className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/8"
                        >
                          {copiedId === msg.id ? <Check className="h-3 w-3 text-emerald-500" /> : <Copy className="h-3 w-3" />}
                          <span>{copiedId === msg.id ? "Copied" : "Copy"}</span>
                        </button>

                        <div className="relative">
                          <button
                            type="button"
                            aria-label="Regenerate reply"
                            onClick={() => void handleRegenerate(msg.id)}
                            onContextMenu={(e) => {
                              e.preventDefault();
                              setRegenModelMenuId((cur) => (cur === msg.id ? null : msg.id));
                            }}
                            className="inline-flex cursor-pointer items-center gap-1 rounded px-1.5 py-0.5 hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/8"
                          >
                            <RotateCcw className="h-3 w-3" />
                            <span>Regenerate</span>
                          </button>
                          {enabledModels.length > 1 && (
                            <button
                              type="button"
                              aria-label="Regenerate with another model"
                              onClick={() => setRegenModelMenuId((cur) => (cur === msg.id ? null : msg.id))}
                              className="ml-0.5 cursor-pointer rounded px-1 py-0.5 hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/8"
                            >
                              ▾
                            </button>
                          )}
                          {regenModelMenuId === msg.id && (
                            <div className="absolute left-0 top-full z-30 mt-1 w-56 rounded-xl border border-[var(--border-strong)] bg-[var(--surface-main)] p-1 shadow-xl">
                              {enabledModels.map((m) => (
                                <button
                                  key={`${m.ref.provider}:${m.ref.model}`}
                                  type="button"
                                  onClick={() => void handleRegenerate(msg.id, m.ref)}
                                  className="flex w-full cursor-pointer items-center justify-between rounded-lg px-2 py-1.5 text-left text-xs text-[var(--text-primary)] hover:bg-black/5 dark:hover:bg-white/10"
                                >
                                  <span className="truncate">{m.displayName}</span>
                                  <span className="text-[10px] text-[var(--text-muted)]">{m.ref.provider}</span>
                                </button>
                              ))}
                            </div>
                          )}
                        </div>

                        {sources.length > 0 && (
                          <button
                            type="button"
                            data-testid="sources-pill"
                            onClick={() => setSourcesDrawerMessageId(msg.id)}
                            className="inline-flex cursor-pointer items-center gap-1 rounded-full border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)] hover:text-[var(--text-primary)]"
                          >
                            <Globe className="h-3 w-3 text-[var(--mygo-accent)]" />
                            <span>
                              {sources.length} {sources.length === 1 ? "Source" : "Sources"}
                            </span>
                          </button>
                        )}

                        {dto?.usage && (dto.usage.inputTokens > 0 || dto.usage.outputTokens > 0) && (
                          <span className="ml-1 inline-flex items-center gap-1 font-mono text-[10.5px] text-[var(--text-muted)]">
                            <NumberFlow value={dto.usage.inputTokens} /> in ·{" "}
                            <NumberFlow value={dto.usage.outputTokens} /> out
                          </span>
                        )}
                      </>
                    )}
                  </div>
                </motion.article>
              );
            })}

            {error && (
              <div className="rounded-xl border border-red-500/25 bg-red-500/10 px-3.5 py-2.5 text-xs text-red-600 dark:text-red-400">
                {error.message}
              </div>
            )}

            <div ref={bottomRef} />
          </div>
        )}
      </div>

      <Composer
        modelInfo={modelInfo}
        hasFallbackSearch={hasFallbackSearch}
        isStreaming={isStreaming}
        disabled={!selectedModel}
        onSubmit={handleSubmit}
        onStop={() => {
          void stop();
        }}
      />

      {sourcesDrawerMessageId && activeSources.length > 0 && (
        <SourcesDrawer sources={activeSources} onClose={() => setSourcesDrawerMessageId(null)} />
      )}

      <ModalDialog
        open={systemPromptOpen}
        onOpenChange={setSystemPromptOpen}
        title="Conversation System Prompt"
        description="Applied at the start of every turn in this conversation."
      >
        <textarea
          value={systemPrompt}
          onChange={(e) => setSystemPrompt(e.target.value)}
          rows={5}
          placeholder="You are a helpful assistant…"
          className="w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] p-2.5 text-xs text-[var(--text-primary)] focus:outline-none"
        />
        <div className="mt-3 flex justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={() => setSystemPromptOpen(false)}>
            Cancel
          </Button>
          <Button variant="primary" size="sm" onClick={() => void handleSaveSystemPrompt()}>
            Save
          </Button>
        </div>
      </ModalDialog>
    </div>
  );
}
