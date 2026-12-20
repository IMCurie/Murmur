import { ArrowUp, Check, FileText, Globe, Lightbulb, Plus, X } from "lucide-react";
import { useEffect, useRef, useState, type ClipboardEvent, type DragEvent, type KeyboardEvent, type ReactNode } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { FilePart, ModelInfo } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { Button } from "../../ui/Button";
import { useLastKnown } from "../../ui/lastKnown";
import { Menu, MenuPopup } from "../../ui/Menu";
import { cn } from "../../ui/cn";
import { Tip } from "../../ui/Tooltip";
import { EffortMeter, toolButton } from "./toolbar";

const EFFORTS: Record<string, { level: 1 | 2 | 3; label: string; hint: string }> = {
  low: { level: 1, label: "Low", hint: "Answers right away" },
  medium: { level: 2, label: "Medium", hint: "Thinks a little first" },
  high: { level: 3, label: "High", hint: "Thinks longest" },
};

export interface ComposerSubmitPayload {
  text: string;
  files: FilePart[];
  webSearch: boolean;
  reasoningEffort?: string;
}

export interface ComposerProps {
  modelInfo?: ModelInfo;
  hasFallbackSearch: boolean;
  isStreaming: boolean;
  disabled?: boolean;
  onSubmit: (payload: ComposerSubmitPayload) => Promise<void> | void;
  onStop: () => void;
  /** Extra controls after the built-in ones, like the per-chat Tools button. */
  toolsSlot?: ReactNode;
  /** Replaces the text and focuses the input whenever `key` changes. */
  seed?: { text: string; key: number };
}

function readAsDataURL(f: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result ?? ""));
    reader.onerror = () => reject(reader.error ?? new Error(`Couldn't read ${f.name}`));
    reader.readAsDataURL(f);
  });
}

/** Browser File objects (pasted or dropped without a path) as attachment parts. */
async function browserFileParts(files: File[]): Promise<FilePart[]> {
  return Promise.all(
    files.map(async (f, i) => ({
      mediaType: f.type || "application/octet-stream",
      // Screenshots paste as "image.png"; number them so several stay distinguishable.
      filename: f.name && f.name !== "image.png" ? f.name : `Pasted image ${i + 1}.${(f.type.split("/")[1] ?? "png").replace("jpeg", "jpg")}`,
      url: await readAsDataURL(f),
    })),
  );
}

export function Composer({
  modelInfo,
  hasFallbackSearch,
  isStreaming,
  disabled,
  onSubmit,
  onStop,
  toolsSlot,
  seed,
}: ComposerProps) {
  const [text, setText] = useState("");
  const [files, setFiles] = useState<FilePart[]>([]);
  const [webSearch, setWebSearch] = useState(false);
  const [reasoningEffort, setReasoningEffort] = useState<string>("medium");
  const [dragActive, setDragActive] = useState(false);

  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    if (!seed) return;
    setText(seed.text);
    const el = textareaRef.current;
    if (el) {
      el.focus();
      el.setSelectionRange(seed.text.length, seed.text.length);
    }
  }, [seed]);

  const canSearch = Boolean(modelInfo?.caps.nativeWebSearch || hasFallbackSearch);
  const canReason = Boolean(modelInfo?.caps.reasoning);
  // Until settings and models arrive the chips lay out as they did last time, so the
  // ones after them don't jump right when they appear.
  const settingsLoaded = useSettingsStore((s) => s.loaded);
  const showSearch = useLastKnown("composer.search", canSearch, settingsLoaded);
  const showReason = useLastKnown("composer.reason", canReason, settingsLoaded);

  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(240, Math.max(28, el.scrollHeight))}px`;
  }, [text]);

  const validateAndAppendFiles = (incoming: FilePart[]) => {
    const accepted: FilePart[] = [];
    for (const file of incoming) {
      if (file.mediaType.startsWith("image/") && modelInfo && !modelInfo.caps.vision) {
        toast.warning(`${modelInfo.displayName} does not support image attachments.`);
        continue;
      }
      if (file.mediaType === "application/pdf" && modelInfo && !modelInfo.caps.pdf) {
        toast.warning(`${modelInfo.displayName} does not support PDF attachments.`);
        continue;
      }
      accepted.push(file);
    }
    if (accepted.length > 0) {
      setFiles((prev) => [...prev, ...accepted]);
    }
  };

  const handlePickFiles = async () => {
    try {
      const picked = await api.attachments.pickFiles();
      if (picked && picked.length > 0) {
        validateAndAppendFiles(picked);
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to attach files");
    }
  };

  const handleDrop = async (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    setDragActive(false);
    const droppedFiles = Array.from(e.dataTransfer.files);
    if (droppedFiles.length === 0) return;

    const nativePaths = droppedFiles
      .map((f) => (f as File & { path?: string }).path)
      .filter((p): p is string => typeof p === "string" && p.length > 0);

    if (nativePaths.length > 0) {
      try {
        const added = await api.attachments.addFiles(nativePaths);
        validateAndAppendFiles(added ?? []);
        return;
      } catch (err) {
        toast.error(err instanceof Error ? err.message : "Failed to add dropped files");
        return;
      }
    }

    try {
      validateAndAppendFiles(await browserFileParts(droppedFiles));
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to add dropped files");
    }
  };

  const handlePaste = (e: ClipboardEvent<HTMLTextAreaElement>) => {
    const pasted = Array.from(e.clipboardData.files);
    if (pasted.length === 0) return;
    // Files on the clipboard become attachments; plain text still pastes normally.
    e.preventDefault();
    browserFileParts(pasted)
      .then(validateAndAppendFiles)
      .catch((err) => toast.error(err instanceof Error ? err.message : "Failed to attach pasted files"));
  };

  const submitCurrent = async () => {
    const trimmed = text.trim();
    if ((!trimmed && files.length === 0) || isStreaming || disabled) return;

    const payload: ComposerSubmitPayload = {
      text: trimmed,
      files,
      webSearch: canSearch ? webSearch : false,
      reasoningEffort: canReason ? reasoningEffort : undefined,
    };

    setText("");
    setFiles([]);
    await onSubmit(payload);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void submitCurrent();
    }
  };

  const canSend = (text.trim().length > 0 || files.length > 0) && !disabled;

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragActive(true);
      }}
      onDragLeave={() => setDragActive(false)}
      onDrop={(e) => void handleDrop(e)}
      className={cn(
        // A container: in a narrow window the toolbar's labels give way to their icons.
        "@container relative rounded-[22px] bg-raised shadow-composer transition-shadow duration-200",
        dragActive && "shadow-[0_0_0_2px_var(--accent),0_10px_32px_-10px_rgba(0,0,0,0.2)]",
      )}
    >
      {files.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 px-3.5 pt-3">
          {files.map((file, idx) => (
            <span
              key={`${file.url}-${idx}`}
              className="inline-flex h-9 items-center gap-2 rounded-[10px] bg-sunken pl-2 pr-1 text-[12.5px] text-fg"
            >
              <span className="flex h-6 w-6 items-center justify-center rounded-[6px] bg-raised text-fg-2 shadow-raised">
                <FileText className="h-3.5 w-3.5" />
              </span>
              <span className="max-w-[160px] truncate">{file.filename ?? file.mediaType}</span>
              <button
                type="button"
                aria-label="Remove attachment"
                onClick={() => setFiles((prev) => prev.filter((_, i) => i !== idx))}
                className="flex h-5 w-5 cursor-default items-center justify-center rounded-full text-fg-3 hover:bg-hover hover:text-fg"
              >
                <X className="h-3 w-3" />
              </button>
            </span>
          ))}
        </div>
      )}

      <textarea
        ref={textareaRef}
        data-testid="composer-input"
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={handleKeyDown}
        onPaste={handlePaste}
        placeholder="Ask anything"
        rows={1}
        disabled={disabled}
        className="block w-full resize-none bg-transparent px-[18px] pb-1 pt-[15px] text-[15px] leading-[1.55] tracking-[-0.006em] text-fg caret-accent outline-none placeholder:text-fg-3 disabled:opacity-50"
      />

      <div className="flex items-center justify-between gap-2 px-2.5 pb-2.5 pt-1.5">
        <div className="flex min-w-0 items-center gap-1">
          <Button
            variant="ghost"
            size="icon"
            onClick={() => void handlePickFiles()}
            title="Attach files"
            aria-label="Attach files"
            className="h-8 w-8 rounded-full [&_svg]:h-[17px] [&_svg]:w-[17px]"
          >
            <Plus />
          </Button>

          {showSearch && (
            <Tip label={webSearch ? "Web search is on" : "Search the web"}>
              <button
                type="button"
                data-testid="web-search-toggle"
                aria-label="Search the web"
                aria-pressed={webSearch}
                onClick={() => setWebSearch((v) => !v)}
                className={cn(
                  toolButton,
                  "relative w-8",
                  webSearch ? "text-accent-text hover:bg-hover" : "text-fg-2 hover:bg-hover hover:text-fg",
                )}
              >
                <Globe className="h-[17px] w-[17px]" />
                {/* On is said twice, by color and by a dot, so it reads without color too. */}
                {webSearch && <span aria-hidden className="absolute right-[6px] top-[6px] h-1.5 w-1.5 rounded-full bg-accent ring-2 ring-raised" />}
              </button>
            </Tip>
          )}

          {showReason && (
            <Menu.Root>
              <Tip label={`Thinking: ${EFFORTS[reasoningEffort]?.label ?? reasoningEffort}`}>
                <Menu.Trigger
                  data-testid="reasoning-effort-select"
                  aria-label={`Thinking: ${EFFORTS[reasoningEffort]?.label ?? reasoningEffort}`}
                  data-state={reasoningEffort === "high" ? "on" : "off"}
                  className={cn(
                    toolButton,
                    "gap-[5px] pl-2 pr-2.5 data-[popup-open]:bg-pressed",
                    // Thinking hard is the one level that counts as switched on, like Search.
                    reasoningEffort === "high" ? "text-accent-text hover:bg-hover" : "text-fg-2 hover:bg-hover hover:text-fg",
                  )}
                >
                  <Lightbulb className="h-[17px] w-[17px]" />
                  <EffortMeter level={EFFORTS[reasoningEffort]?.level ?? 2} on={reasoningEffort === "high"} />
                </Menu.Trigger>
              </Tip>
              <MenuPopup className="w-[232px]">
                <Menu.RadioGroup value={reasoningEffort} onValueChange={(v) => setReasoningEffort(String(v))}>
                  {Object.entries(EFFORTS).map(([v, e]) => (
                    <Menu.RadioItem
                      key={v}
                      value={v}
                      closeOnClick
                      className="flex cursor-default select-none items-center gap-3 rounded-[7px] px-2.5 py-[7px] outline-none data-[highlighted]:bg-pressed"
                    >
                      <span className="flex w-[18px] justify-center text-fg-2">
                        <EffortMeter level={e.level} />
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block text-[13px] text-fg">{e.label}</span>
                        <span className="block text-[12px] text-fg-3">{e.hint}</span>
                      </span>
                      <Menu.RadioItemIndicator className="flex items-center text-fg">
                        <Check className="h-3.5 w-3.5" strokeWidth={2.4} />
                      </Menu.RadioItemIndicator>
                    </Menu.RadioItem>
                  ))}
                </Menu.RadioGroup>
              </MenuPopup>
            </Menu.Root>
          )}
          {toolsSlot}
        </div>

        {isStreaming ? (
          <button
            type="button"
            data-testid="stop-btn"
            onClick={onStop}
            title="Stop generating"
            aria-label="Stop generating"
            className="focus-ring flex h-8 w-8 shrink-0 cursor-default items-center justify-center rounded-full bg-accent text-accent-fg transition-transform duration-150 ease-[var(--ease-out)] active:scale-[0.97]"
          >
            <span className="h-[10px] w-[10px] rounded-[2.5px] bg-current" />
          </button>
        ) : (
          <button
            type="button"
            data-testid="send-btn"
            disabled={!canSend}
            onClick={() => void submitCurrent()}
            title="Send (Return)"
            aria-label="Send message"
            className={cn(
              "focus-ring flex h-8 w-8 shrink-0 cursor-default items-center justify-center rounded-full transition-[background-color,color,scale] duration-150 ease-[var(--ease-out)] active:scale-[0.97]",
              canSend ? "bg-accent text-accent-fg" : "bg-pressed text-fg-4",
            )}
          >
            <ArrowUp className="h-[17px] w-[17px]" strokeWidth={2.4} />
          </button>
        )}
      </div>
    </div>
  );
}
