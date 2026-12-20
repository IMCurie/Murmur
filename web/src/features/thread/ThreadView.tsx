import { useChat } from "@ai-sdk/react";
import type { UIMessage } from "ai";
import { Check, ChevronLeft, ChevronRight, Copy, Ghost, History, Pencil, RotateCcw, Wrench } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { BranchSiblings, ConversationDetail, MessageDTO, ModelRef, RunOptions } from "../../bridge/mygo";
import { ChannelChatTransport } from "../../bridge/transport";
import { generateUUIDv7 } from "../../bridge/uuid";
import { renderAssistantParts } from "../../parts/ActivityGroup";
import { renderMessagePart } from "../../parts/registry";
import { extractSources, type ApprovalDecision, type ArtifactPartData } from "../../parts/types";
import { useOutputsStore } from "../../stores/outputsStore";
import { useSettingsStore } from "../../stores/settingsStore";
import { disabledServersFor } from "../../stores/chatToolsStore";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { IconSwap } from "../../ui/IconSwap";
import { greeting, relativeTime } from "../../ui/format";
import { Composer, type ComposerSubmitPayload } from "../composer/Composer";
import { ToolsButton } from "../composer/ToolsButton";
import { buildFixPrompt, failureKey, isFixPrompt, MAX_AUTO_FIX_ATTEMPTS, type PreviewFailure } from "../artifact/autofix";
import { findArtifactDraft } from "../artifact/draft";
import { chatOutputs, NO_OUTPUTS } from "../outputs/chatOutputs";
import { continueAfterApproval } from "./continueAfterApproval";

const SUGGESTIONS = [
  { label: "Explain code", text: "Explain what this code does and point out anything risky:\n\n" },
  { label: "Summarize a document", text: "Summarize the attached document in five bullet points, then list open questions." },
  { label: "Draft an email", text: "Draft a short, friendly email to " },
  { label: "Brainstorm", text: "Give me ten different ideas for " },
];

const RECENT_CARD =
  "focus-ring flex min-w-0 cursor-default flex-col gap-1 rounded-[12px] bg-raised px-3.5 py-3 text-left shadow-raised transition-[background-color,scale] duration-150 ease-[var(--ease-out)] hover:bg-elevated active:scale-[0.98] dark:bg-white/[0.04] dark:hover:bg-white/[0.07]";
/** Always two lines tall, so a one-line title's card is as tall as a two-line one's, and the row's height is known before the chats arrive. */
const RECENT_TITLE = "line-clamp-2 min-h-[36px] text-[13px] font-medium leading-[18px] text-fg wrap-anywhere";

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
      <div className="w-full">{composer}</div>
      <div className="mt-3 flex flex-wrap justify-center gap-1.5">
        {SUGGESTIONS.map((sug) => (
          <button
            key={sug.label}
            type="button"
            onClick={() => onSuggest(sug.text)}
            className="focus-ring cursor-default rounded-full px-3 py-1.5 text-[12.5px] text-fg-2 shadow-[0_0_0_0.5px_var(--border-strong)] transition-[background-color,color,scale] duration-150 ease-[var(--ease-out)] hover:bg-hover hover:text-fg active:scale-[0.97]"
          >
            {sug.label}
          </button>
        ))}
      </div>
      {/* The row holds its place before the chats arrive, and when there are none:
          the greeting and composer are centred with it, and would jump if it popped in. */}
      {!temporary && (
        <div className="mt-10 w-full" data-testid="welcome-recent" aria-hidden={recent.length === 0 || undefined}>
          <div className={cn("mb-2 px-1 text-[12px] font-semibold text-fg-3", recent.length === 0 && "invisible")}>Recent chats</div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            {recent.length === 0 ? (
              <div className={cn(RECENT_CARD, "invisible")}>
                <span className={RECENT_TITLE}>&nbsp;</span>
              </div>
            ) : (
              recent.map((c) => (
                <button
                  key={c.id}
                  type="button"
                  title={relativeTime(c.updatedAt)}
                  onClick={() => selectConversation(c.id)}
                  className={RECENT_CARD}
                >
                  <span dir="auto" className={RECENT_TITLE}>
                    {c.title || "Untitled"}
                  </span>
                </button>
              ))
            )}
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
  const openDraft = useUIStore((s) => s.openDraft);
  const setDraft = useUIStore((s) => s.setDraft);
  const previewFailure = useUIStore((s) => s.previewFailure);
  const fixRequest = useUIStore((s) => s.fixRequest);
  const requestFix = useUIStore((s) => s.requestFix);
  const setFixing = useUIStore((s) => s.setFixing);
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
  /** Tool calls whose draft already opened the panel, so closing it sticks. */
  const seenDraftsRef = useRef<Set<string>>(new Set());
  /** A draft opened the panel and its saved artifact has not arrived yet. */
  const draftShownRef = useRef(false);
  /** Artifact versions saved by a reply in this view, not loaded with the chat: only these are fixed without asking. */
  const liveArtifactsRef = useRef<Set<string>>(new Set());
  /** Automatic fix requests sent per artifact id, and the failures already handled. */
  const fixAttemptsRef = useRef<Map<string, number>>(new Map());
  const handledFailuresRef = useRef<Set<string>>(new Set());
  const fixSentRef = useRef(false);
  const [pendingFix, setPendingFix] = useState<PreviewFailure | null>(null);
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
    // A tool call such as create_artifact streams tens of thousands of tiny
    // deltas; rendering the whole thread on each one stalls the window.
    throttle: 50,
    generateId: generateUUIDv7,
    sendAutomaticallyWhen: continueAfterApproval,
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

  // What this chat has made, read and been given, for the header's button and the panel.
  // Published only when it changes, not on every streamed token.
  const setOutputs = useOutputsStore((s) => s.setOutputs);
  const outputs = useMemo(() => chatOutputs(messages), [messages]);
  const outputsKeyRef = useRef("");
  useEffect(() => {
    const key = JSON.stringify(outputs);
    if (key === outputsKeyRef.current) return;
    outputsKeyRef.current = key;
    setOutputs(outputs);
  }, [outputs, setOutputs]);
  useEffect(
    () => () => {
      outputsKeyRef.current = "";
      setOutputs(NO_OUTPUTS);
    },
    [setOutputs],
  );

  useEffect(() => {
    if (hydratedConversationRef.current === conversationId) {
      return;
    }
    hydratedConversationRef.current = conversationId;
    seenArtifactsRef.current.clear();
    liveArtifactsRef.current.clear();
    fixAttemptsRef.current.clear();
    handledFailuresRef.current.clear();
    fixSentRef.current = false;
    setPendingFix(null);
    setFixing(null);
    setEditingMessageId(null);
    if (isDraft) {
      setMessages([]);
      setBranches({});
      setMetaById({});
      return;
    }
    void hydrateConversation(conversationId, true, false);
  }, [conversationId, isDraft, hydrateConversation, setMessages, setFixing]);

  const streamingNow = status === "submitted" || status === "streaming";

  useEffect(() => {
    for (const msg of messages) {
      for (const raw of msg.parts ?? []) {
        const p = raw as Partial<ArtifactPartData>;
        if (p.type === "data-artifact" && p.data?.artifactId) {
          const key = `${p.data.artifactId}@${p.data.version}`;
          if (!seenArtifactsRef.current.has(key)) {
            seenArtifactsRef.current.add(key);
            // Saved versions were marked seen when the chat loaded, so a new one came from a reply here.
            liveArtifactsRef.current.add(key);
            // A new version of the artifact being fixed is the fix; its preview gets checked again.
            if (useUIStore.getState().fixing?.artifactId === p.data.artifactId) setFixing(null);
            // Closing the panel while the artifact was being written means "not now".
            const dismissed = draftShownRef.current && !useUIStore.getState().artifactOpen;
            draftShownRef.current = false;
            if (dismissed) continue;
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
  }, [messages, openArtifact, setFixing]);

  // While the model writes an artifact, show its code in the panel as it arrives.
  useEffect(() => {
    const draft = streamingNow ? findArtifactDraft(messages) : null;
    setDraft(draft);
    // An update opens once it is clear which artifact it changes, or that it rewrites one.
    const ready = draft && (!draft.updating || draft.artifactId || draft.content);
    if (draft && ready && !seenDraftsRef.current.has(draft.toolCallId)) {
      seenDraftsRef.current.add(draft.toolCallId);
      draftShownRef.current = true;
      // Edits to an artifact are shown over its current preview; new content as code.
      openDraft(draft.toolCallId, draft.artifactId ? { artifactId: draft.artifactId, version: 0, title: draft.title, kind: draft.kind } : undefined);
    }
  }, [messages, streamingNow, setDraft, openDraft]);

  useEffect(() => () => setDraft(null), [setDraft]);

  // A broken preview of an artifact made in this session goes back to the model on its own,
  // a few times at most; anything else waits for the user to ask from the panel.
  useEffect(() => {
    const f = previewFailure;
    if (!f || f.conversationId !== conversationId) return;
    const key = failureKey(f);
    if (handledFailuresRef.current.has(key) || !liveArtifactsRef.current.has(key)) return;
    const attempts = fixAttemptsRef.current.get(f.artifactId) ?? 0;
    if (attempts >= MAX_AUTO_FIX_ATTEMPTS) return;
    handledFailuresRef.current.add(key);
    fixAttemptsRef.current.set(f.artifactId, attempts + 1);
    setFixing({ artifactId: f.artifactId, attempt: attempts + 1, auto: true });
    setPendingFix(f);
  }, [previewFailure, conversationId, setFixing]);

  useEffect(() => {
    const f = fixRequest;
    if (!f) return;
    requestFix(null);
    if (f.conversationId !== conversationId) return;
    handledFailuresRef.current.add(failureKey(f));
    setFixing({ artifactId: f.artifactId, attempt: 0, auto: false });
    setPendingFix(f);
  }, [fixRequest, conversationId, requestFix, setFixing]);

  // Send once the reply that saved the artifact has finished.
  useEffect(() => {
    if (!pendingFix || streamingNow || !selectedModelRef.current) return;
    setPendingFix(null);
    fixSentRef.current = true;
    void sendMessage(
      { role: "user", parts: [{ type: "text", text: buildFixPrompt(pendingFix) }] },
      { body: { options: runOptionsRef.current } },
    );
  }, [pendingFix, streamingNow, sendMessage]);

  // A fix reply that ends without a new version leaves the failure to the user.
  useEffect(() => {
    if (streamingNow || pendingFix || !fixSentRef.current) return;
    fixSentRef.current = false;
    setFixing(null);
  }, [streamingNow, pendingFix, setFixing]);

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
                        <EditBox
                          value={editingText}
                          onChange={setEditingText}
                          onCancel={() => setEditingMessageId(null)}
                          onSend={() => void handleSaveEdit(msg, idx)}
                        />
                      ) : fixPromptText(msg) ? (
                        <FixRequest text={fixPromptText(msg)!} />
                      ) : (
                        <div className="max-w-[80%] rounded-[24px] bg-[var(--surface-user-bubble)] px-5 py-3 text-[15px] leading-[1.6] tracking-[-0.006em] text-[var(--text-user-bubble)]">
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
                        {renderAssistantParts(
                          msg.parts ?? [],
                          msg.id,
                          {
                            conversationId,
                            messageId: msg.id,
                            isStreaming: busy,
                            sources,
                            onApproveTool: handleApproveTool,
                            onOpenArtifact: (art) => openArtifact(art),
                            onOpenMCPApp: (app) => openMCPApp(app),
                          },
                          busy,
                          dto && dto.status !== "awaiting-approval" && dto.status !== "streaming" ? dto.durationMs : undefined,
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
                          "flex h-8 items-center gap-1 text-fg-3 transition-opacity duration-150",
                          isUser ? "absolute right-0 top-full -mr-2 mt-1.5" : "-ml-2 mt-1.5",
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
                          <>
                            <ActionButton label="Copy" onClick={() => void handleCopy(msg)}>
                              <IconSwap on={copiedId === msg.id} off={<Copy />} onIcon={<Check className="text-success" />} />
                            </ActionButton>
                            {messages[idx + 1]?.role === "assistant" && (
                              <ActionButton label="Retry" disabled={isStreaming} onClick={() => void handleRegenerate(messages[idx + 1]!.id)}>
                                <History />
                              </ActionButton>
                            )}
                            <ActionButton
                              label="Edit"
                              disabled={isStreaming}
                              onClick={() => {
                                setEditingMessageId(msg.id);
                                setEditingText(messageTextContent(msg));
                              }}
                            >
                              <Pencil />
                            </ActionButton>
                          </>
                        )}

                        {!isUser && (
                          <>
                            <ActionButton label="Copy reply" onClick={() => void handleCopy(msg)}>
                              <IconSwap on={copiedId === msg.id} off={<Copy />} onIcon={<Check className="text-success" />} />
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
    <Button
      variant="ghost"
      size="icon"
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={onClick}
      className="h-8 w-8 rounded-full text-fg-3 [&_svg]:h-4 [&_svg]:w-4"
    >
      {children}
    </Button>
  );
}

/**
 * A sent message opened for editing: a plain field the width of the thread,
 * Return sends it again and Escape puts it back.
 */
function EditBox({
  value,
  onChange,
  onCancel,
  onSend,
}: {
  value: string;
  onChange: (text: string) => void;
  onCancel: () => void;
  onSend: () => void;
}) {
  const ref = useRef<HTMLTextAreaElement | null>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 320)}px`;
  }, [value]);
  useEffect(() => {
    const el = ref.current;
    el?.focus();
    el?.setSelectionRange(el.value.length, el.value.length);
  }, []);
  const canSend = value.trim().length > 0;
  return (
    <div data-testid="edit-message" className="w-full rounded-[28px] bg-[var(--surface-user-bubble)] px-3 pt-4 pb-3">
      <textarea
        ref={ref}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") {
            e.preventDefault();
            onCancel();
          } else if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            if (canSend) onSend();
          }
        }}
        rows={1}
        aria-label="Edit message"
        className="block w-full resize-none bg-transparent px-2.5 text-[15px] leading-[1.6] tracking-[-0.006em] text-[var(--text-user-bubble)] caret-accent outline-none"
      />
      <div className="mt-5 flex justify-end gap-2">
        <button
          type="button"
          onClick={onCancel}
          className="focus-ring h-9 cursor-default rounded-full bg-raised px-4 text-[14px] font-medium text-fg shadow-[inset_0_0_0_1px_var(--border-strong)] transition-[background-color,scale] duration-150 ease-[var(--ease-out)] hover:bg-elevated active:scale-[0.97]"
        >
          Cancel
        </button>
        <button
          type="button"
          onClick={onSend}
          disabled={!canSend}
          className="focus-ring h-9 cursor-default rounded-full bg-accent px-4 text-[14px] font-medium text-accent-fg transition-[opacity,scale] duration-150 ease-[var(--ease-out)] active:scale-[0.97] disabled:opacity-40"
        >
          Send
        </button>
      </div>
    </div>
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

/** The text of a message the app sent to get a broken artifact preview fixed. */
function fixPromptText(msg: UIMessage): string | null {
  const parts = msg.parts ?? [];
  const first = parts[0] as { type?: string; text?: string } | undefined;
  return parts.length === 1 && first?.type === "text" && first.text && isFixPrompt(first.text) ? first.text : null;
}

/** The app asked for the fix, not the user: a quiet note that opens to what was sent. */
function FixRequest({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  const problems = text.split("\n").filter((l) => l.startsWith("- ")).length;
  return (
    <div data-testid="fix-request" className="flex max-w-[80%] flex-col items-end">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className="flex cursor-default items-center gap-2 rounded-full bg-sunken py-1.5 pr-3 pl-2.5 text-[13px] text-fg-2 transition-colors hover:text-fg"
      >
        <Wrench className="h-3.5 w-3.5" />
        <span className="whitespace-nowrap">
          Asked to fix {problems === 1 ? "a preview error" : `${problems} preview errors`}
        </span>
        <ChevronRight className={cn("h-3.5 w-3.5 text-fg-4 transition-transform duration-200", open && "rotate-90")} />
      </button>
      {open && (
        <pre className="mt-2 max-h-64 w-full overflow-auto rounded-[12px] bg-code px-3 py-2.5 font-mono text-[12px] leading-[1.6] whitespace-pre-wrap break-words text-fg-2">
          {text}
        </pre>
      )}
    </div>
  );
}
