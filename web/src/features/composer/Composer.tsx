import { ArrowUp, ChevronDown, FileText, Globe, Lightbulb, Plus, Sparkles, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type DragEvent, type KeyboardEvent } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { FilePart, ModelInfo } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Button } from "../../ui/Button";
import { Menu, MenuGroupLabel, MenuPopup, MenuRadioItem } from "../../ui/Menu";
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
    el.style.height = `${Math.min(240, Math.max(28, el.scrollHeight))}px`;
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

  const canSend = (text.trim().length > 0 || files.length > 0) && !disabled;
  const effortLabel: Record<string, string> = { low: "Low", medium: "Medium", high: "High" };

  return (
    <div
      onDragOver={(e) => {
        e.preventDefault();
        setDragActive(true);
      }}
      onDragLeave={() => setDragActive(false)}
      onDrop={(e) => void handleDrop(e)}
      className={cn(
        "relative rounded-[22px] bg-raised shadow-composer transition-shadow duration-200",
        dragActive && "shadow-[0_0_0_2px_var(--accent),0_10px_32px_-10px_rgba(0,0,0,0.2)]",
      )}
    >
      {showSlashMenu && (
        <div
          data-testid="skill-slash-popover"
          role="listbox"
          className="rise-in absolute bottom-full left-0 z-30 mb-2 w-[340px] overflow-hidden rounded-[14px] bg-raised p-[5px] shadow-popover dark:bg-[#2b2b2a]"
        >
          <div className="px-2.5 pb-1 pt-1.5 text-[11.5px] font-semibold text-fg-3">Skills</div>
          {matchingSkills.map((skill, idx) => (
            <button
              key={skill.dir}
              type="button"
              role="option"
              aria-selected={idx === skillMenuIndex}
              data-testid={`skill-option-${skill.name}`}
              onMouseEnter={() => setSkillMenuIndex(idx)}
              onClick={() => pickSkill(skill.name)}
              className={cn(
                "flex w-full cursor-default items-start gap-2.5 rounded-[9px] px-2.5 py-2 text-left",
                idx === skillMenuIndex && "bg-pressed",
              )}
            >
              <span className="mt-px flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px] bg-accent-soft text-accent">
                <Sparkles className="h-3.5 w-3.5" />
              </span>
              <span className="min-w-0">
                <span className="block text-[13px] font-medium text-fg">{skill.name}</span>
                <span className="mt-0.5 block line-clamp-1 text-[12px] text-fg-2">{skill.description}</span>
              </span>
            </button>
          ))}
        </div>
      )}

      {(selectedSkills.length > 0 || files.length > 0) && (
        <div className="flex flex-wrap items-center gap-1.5 px-3.5 pt-3">
          {selectedSkills.map((name) => (
            <span
              key={name}
              data-testid={`selected-skill-tag-${name}`}
              className="inline-flex h-7 items-center gap-1.5 rounded-full bg-accent-soft pl-2.5 pr-1 text-[12.5px] font-medium text-accent"
            >
              <Sparkles className="h-3.5 w-3.5" />
              {name}
              <button
                type="button"
                aria-label={`Remove skill ${name}`}
                onClick={() => setSelectedSkills((prev) => prev.filter((s) => s !== name))}
                className="flex h-5 w-5 cursor-default items-center justify-center rounded-full hover:bg-accent-soft"
              >
                <X className="h-3 w-3" />
              </button>
            </span>
          ))}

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
        placeholder={enabledSkills.length > 0 ? "Ask anything, or type / for a skill" : "Ask anything"}
        rows={1}
        disabled={disabled}
        className="block w-full resize-none bg-transparent px-[18px] pb-1 pt-[15px] text-[15px] leading-[1.55] tracking-[-0.006em] text-fg outline-none placeholder:text-fg-3 disabled:opacity-50"
      />

      <div className="flex items-center justify-between gap-2 px-2.5 pb-2.5 pt-1.5">
        <div className="flex items-center gap-1">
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

          {canSearch && (
            <button
              type="button"
              data-testid="web-search-toggle"
              aria-pressed={webSearch}
              onClick={() => setWebSearch((v) => !v)}
              className={cn(
                "focus-ring inline-flex h-8 cursor-default items-center gap-1.5 rounded-full px-3 text-[12.5px] font-medium transition-colors duration-150",
                webSearch ? "bg-accent-soft text-accent" : "text-fg-2 hover:bg-hover hover:text-fg",
              )}
            >
              <Globe className="h-[15px] w-[15px]" />
              Search
            </button>
          )}

          {canReason && (
            <Menu.Root>
              <Menu.Trigger
                data-testid="reasoning-effort-select"
                aria-label="Reasoning effort"
                className="focus-ring inline-flex h-8 cursor-default items-center gap-1.5 rounded-full px-3 text-[12.5px] font-medium text-fg-2 transition-colors hover:bg-hover hover:text-fg data-[popup-open]:bg-pressed"
              >
                <Lightbulb className="h-[15px] w-[15px]" />
                <span>Thinking</span>
                <span className="text-fg-3">{effortLabel[reasoningEffort] ?? reasoningEffort}</span>
                <ChevronDown className="h-3 w-3 text-fg-3" />
              </Menu.Trigger>
              <MenuPopup className="min-w-[180px]">
                <MenuGroupLabel>Thinking effort</MenuGroupLabel>
                <Menu.RadioGroup value={reasoningEffort} onValueChange={(v) => setReasoningEffort(String(v))}>
                  {["low", "medium", "high"].map((v) => (
                    <MenuRadioItem key={v} value={v}>
                      {effortLabel[v]}
                    </MenuRadioItem>
                  ))}
                </Menu.RadioGroup>
              </MenuPopup>
            </Menu.Root>
          )}
        </div>

        {isStreaming ? (
          <button
            type="button"
            data-testid="stop-btn"
            onClick={onStop}
            title="Stop generating"
            aria-label="Stop generating"
            className="focus-ring flex h-8 w-8 cursor-default items-center justify-center rounded-full bg-fg text-main transition-transform duration-100 active:scale-95"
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
              "focus-ring flex h-8 w-8 cursor-default items-center justify-center rounded-full transition-[background-color,color,transform] duration-150 active:scale-95",
              canSend ? "bg-fg text-main" : "bg-pressed text-fg-4",
            )}
          >
            <ArrowUp className="h-[17px] w-[17px]" strokeWidth={2.4} />
          </button>
        )}
      </div>
    </div>
  );
}
