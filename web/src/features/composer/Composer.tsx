import { ArrowUp, Brain, Globe, Paperclip, Sparkles, Square, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type DragEvent, type KeyboardEvent } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { FilePart, ModelInfo } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";

export interface ComposerSubmitPayload {
  text: string;
  files: FilePart[];
  skills: string[];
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
}

export function Composer({
  modelInfo,
  hasFallbackSearch,
  isStreaming,
  disabled,
  onSubmit,
  onStop,
}: ComposerProps) {
  const skills = useSkillsStore((s) => s.skills);
  const enabledSkills = useMemo(() => skills.filter((s) => s.enabled), [skills]);

  const [text, setText] = useState("");
  const [files, setFiles] = useState<FilePart[]>([]);
  const [selectedSkills, setSelectedSkills] = useState<string[]>([]);
  const [webSearch, setWebSearch] = useState(false);
  const [reasoningEffort, setReasoningEffort] = useState<string>("medium");
  const [dragActive, setDragActive] = useState(false);
  const [skillMenuIndex, setSkillMenuIndex] = useState(0);

  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  const canSearch = Boolean(modelInfo?.caps.nativeWebSearch || hasFallbackSearch);
  const canReason = Boolean(modelInfo?.caps.reasoning);

  const slashMatch = useMemo(() => {
    const match = text.match(/(?:^|\s)\/([a-z0-9-]*)$/i);
    return match ? match[1] ?? "" : null;
  }, [text]);

  const matchingSkills = useMemo(() => {
    if (slashMatch === null) return [];
    const q = slashMatch.toLowerCase();
    return enabledSkills.filter(
      (s) =>
        !selectedSkills.includes(s.name) &&
        (s.name.toLowerCase().includes(q) || s.description.toLowerCase().includes(q)),
    );
  }, [slashMatch, enabledSkills, selectedSkills]);

  const showSlashMenu = slashMatch !== null && matchingSkills.length > 0;

  useEffect(() => {
    setSkillMenuIndex(0);
  }, [slashMatch]);

  useEffect(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(200, Math.max(44, el.scrollHeight))}px`;
  }, [text]);

  const pickSkill = (skillName: string) => {
    setSelectedSkills((prev) => (prev.includes(skillName) ? prev : [...prev, skillName]));
    setText((prev) => prev.replace(/(?:^|\s)\/[a-z0-9-]*$/i, (m) => (m.startsWith(" ") ? " " : "")));
    textareaRef.current?.focus();
  };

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

    const browserFiles: FilePart[] = [];
    for (const f of droppedFiles) {
      const dataUrl = await new Promise<string>((resolve) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result ?? ""));
        reader.readAsDataURL(f);
      });
      browserFiles.push({
        mediaType: f.type || "application/octet-stream",
        filename: f.name,
        url: dataUrl,
      });
    }
    validateAndAppendFiles(browserFiles);
  };

  const submitCurrent = async () => {
    const trimmed = text.trim();
    if ((!trimmed && files.length === 0) || isStreaming || disabled) return;

    const payload: ComposerSubmitPayload = {
      text: trimmed,
      files,
      skills: selectedSkills,
      webSearch: canSearch ? webSearch : false,
      reasoningEffort: canReason ? reasoningEffort : undefined,
    };

    setText("");
    setFiles([]);
    setSelectedSkills([]);
    await onSubmit(payload);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (showSlashMenu) {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        setSkillMenuIndex((i) => (i + 1) % matchingSkills.length);
        return;
      }
      if (e.key === "ArrowUp") {
        e.preventDefault();
        setSkillMenuIndex((i) => (i - 1 + matchingSkills.length) % matchingSkills.length);
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        const chosen = matchingSkills[skillMenuIndex];
        if (chosen) pickSkill(chosen.name);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        setText((prev) => prev.replace(/\/[a-z0-9-]*$/i, ""));
        return;
      }
    }

    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void submitCurrent();
    }
  };

  return (
    <div className="mx-auto w-full max-w-[720px] px-4 pb-4 pt-2">
      <div
        onDragOver={(e) => {
          e.preventDefault();
          setDragActive(true);
        }}
        onDragLeave={() => setDragActive(false)}
        onDrop={(e) => void handleDrop(e)}
        className={cn(
          "relative rounded-2xl border bg-[var(--surface-main)] shadow-xs transition-colors",
          dragActive
            ? "border-[var(--mygo-accent)] ring-2 ring-[color-mix(in_srgb,var(--mygo-accent)_25%,transparent)]"
            : "border-[var(--border-strong)]",
        )}
      >
        {showSlashMenu && (
          <div
            data-testid="skill-slash-popover"
            role="listbox"
            className="absolute bottom-full left-3 z-30 mb-2 w-80 overflow-hidden rounded-xl border border-[var(--border-strong)] bg-[var(--surface-main)] p-1 shadow-xl"
          >
            <div className="px-2.5 py-1 text-[10.5px] font-semibold uppercase tracking-wide text-[var(--text-muted)]">
              Skills
            </div>
            {matchingSkills.map((skill, idx) => (
              <button
                key={skill.dir}
                type="button"
                role="option"
                aria-selected={idx === skillMenuIndex}
                data-testid={`skill-option-${skill.name}`}
                onClick={() => pickSkill(skill.name)}
                className={cn(
                  "flex w-full cursor-pointer flex-col rounded-lg px-2.5 py-1.5 text-left transition-colors",
                  idx === skillMenuIndex
                    ? "bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)]"
                    : "hover:bg-black/5 dark:hover:bg-white/8",
                )}
              >
                <span className="flex items-center gap-1.5 text-xs font-medium text-[var(--text-primary)]">
                  <Sparkles className="h-3 w-3 text-[var(--mygo-accent)]" />
                  /{skill.name}
                </span>
                <span className="mt-0.5 line-clamp-1 text-[11px] text-[var(--text-secondary)]">
                  {skill.description}
                </span>
              </button>
            ))}
          </div>
        )}

        {(selectedSkills.length > 0 || files.length > 0) && (
          <div className="flex flex-wrap items-center gap-1.5 px-3 pt-2.5">
            {selectedSkills.map((name) => (
              <span
                key={name}
                data-testid={`selected-skill-tag-${name}`}
                className="inline-flex items-center gap-1 rounded-full bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] px-2.5 py-0.5 text-xs font-medium text-[var(--mygo-accent)]"
              >
                <Sparkles className="h-3 w-3" />
                {name}
                <button
                  type="button"
                  aria-label={`Remove skill ${name}`}
                  onClick={() => setSelectedSkills((prev) => prev.filter((s) => s !== name))}
                  className="ml-0.5 cursor-pointer rounded-full p-0.5 hover:bg-black/10"
                >
                  <X className="h-2.5 w-2.5" />
                </button>
              </span>
            ))}

            {files.map((file, idx) => (
              <span
                key={`${file.url}-${idx}`}
                className="inline-flex items-center gap-1 rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-2 py-0.5 text-xs text-[var(--text-primary)]"
              >
                <Paperclip className="h-3 w-3 text-[var(--text-secondary)]" />
                <span className="max-w-[140px] truncate">{file.filename ?? file.mediaType}</span>
                <button
                  type="button"
                  aria-label="Remove attachment"
                  onClick={() => setFiles((prev) => prev.filter((_, i) => i !== idx))}
                  className="ml-0.5 cursor-pointer text-[var(--text-muted)] hover:text-[var(--text-primary)]"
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
          placeholder={
            enabledSkills.length > 0
              ? "Message… (type / for skills, Shift+Enter for newline)"
              : "Message… (Shift+Enter for newline)"
          }
          rows={1}
          disabled={disabled}
          className="w-full resize-none bg-transparent px-3.5 pb-2 pt-3 text-[14px] leading-relaxed text-[var(--text-primary)] placeholder:text-[var(--text-muted)] focus:outline-none disabled:opacity-50"
        />

        <div className="flex items-center justify-between gap-2 px-2.5 pb-2.5">
          <div className="flex items-center gap-1">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => void handlePickFiles()}
              title="Attach files"
              aria-label="Attach files"
            >
              <Paperclip className="h-4 w-4" />
            </Button>

            {canSearch && (
              <Button
                variant="ghost"
                size="xs"
                data-testid="web-search-toggle"
                onClick={() => setWebSearch((v) => !v)}
                className={cn(
                  "gap-1 rounded-full px-2.5",
                  webSearch &&
                    "bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] text-[var(--mygo-accent)] hover:text-[var(--mygo-accent)]",
                )}
              >
                <Globe className="h-3.5 w-3.5" />
                <span>Search</span>
              </Button>
            )}

            {canReason && (
              <label
                data-testid="reasoning-effort-select"
                className="inline-flex items-center gap-1 rounded-full px-2 py-1 text-xs text-[var(--text-secondary)] hover:bg-black/5 dark:hover:bg-white/8"
              >
                <Brain className="h-3.5 w-3.5" />
                <select
                  aria-label="Reasoning effort"
                  value={reasoningEffort}
                  onChange={(e) => setReasoningEffort(e.target.value)}
                  className="cursor-pointer bg-transparent text-xs text-[var(--text-primary)] focus:outline-none"
                >
                  <option value="low">Low</option>
                  <option value="medium">Medium</option>
                  <option value="high">High</option>
                </select>
              </label>
            )}
          </div>

          <div className="flex items-center gap-1.5">
            {isStreaming ? (
              <Button
                variant="danger"
                size="icon"
                data-testid="stop-btn"
                onClick={onStop}
                title="Stop generating"
                aria-label="Stop generating"
                className="h-8 w-8 rounded-full"
              >
                <Square className="h-3.5 w-3.5 fill-current" />
              </Button>
            ) : (
              <Button
                variant="primary"
                size="icon"
                data-testid="send-btn"
                disabled={(!text.trim() && files.length === 0) || disabled}
                onClick={() => void submitCurrent()}
                title="Send message"
                aria-label="Send message"
                className="h-8 w-8 rounded-full"
              >
                <ArrowUp className="h-4 w-4" />
              </Button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
