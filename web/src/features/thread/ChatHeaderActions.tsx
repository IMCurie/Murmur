import { Ghost, Layers, MoreHorizontal, ScrollText } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import { useOutputsStore } from "../../stores/outputsStore";
import { findConversation, useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { Menu, MenuPopup } from "../../ui/Menu";
import { Popover, PopoverPopup } from "../../ui/Popover";
import { Tip } from "../../ui/Tooltip";
import { ConversationMenuItems } from "../sidebar/chatActions";

const iconButton =
  "macos-no-drag focus-ring relative flex h-7 w-7 cursor-default items-center justify-center rounded-[7px] text-fg-2 transition-colors hover:bg-hover hover:text-fg data-[popup-open]:bg-pressed [&_svg]:h-[16px] [&_svg]:w-[16px]";

/** The right side of the chat header: per-chat instructions, temporary mode, and the chat's actions. */
export function ChatHeaderActions() {
  const activeId = useSidebarStore((s) => s.activeConversationId);
  const isDraft = useSidebarStore((s) => s.isDraftConversation);
  const temporary = useSidebarStore((s) => s.temporary);
  const setTemporary = useSidebarStore((s) => s.setTemporary);
  const conv = useSidebarStore((s) => findConversation(s, activeId));
  const pinned = useSidebarStore((s) => s.pinned.some((c) => c.id === activeId));

  return (
    <div className="flex shrink-0 items-center gap-0.5">
      <OutputsButton />
      <InstructionsButton />
      {(isDraft || temporary) && (
        <Tip label={temporary ? (isDraft ? "Temporary chat is on (⌘⇧N)" : "This chat won't be saved") : "Temporary chat (⌘⇧N)"}>
          <button
            type="button"
            data-testid="temporary-toggle"
            aria-label="Temporary chat"
            aria-pressed={temporary}
            disabled={!isDraft}
            onClick={() => setTemporary(!temporary)}
            className={cn(iconButton, temporary && "bg-accent-soft text-accent-text hover:bg-accent-soft hover:text-accent-text", !isDraft && "cursor-default")}
          >
            <Ghost />
          </button>
        </Tip>
      )}
      {conv && !isDraft && (
        <Menu.Root>
          <Menu.Trigger aria-label="Chat actions" data-testid="chat-actions" className={iconButton}>
            <MoreHorizontal />
          </Menu.Trigger>
          <MenuPopup align="end" className="min-w-[210px]">
            <ConversationMenuItems id={conv.id} title={conv.title} pinned={pinned} />
          </MenuPopup>
        </Menu.Root>
      )}
    </div>
  );
}

/** Opens what this chat has made, read and been given; the number is what it has made. */
function OutputsButton() {
  const outputs = useOutputsStore((s) => s.outputs);
  const showing = useUIStore((s) => s.artifactOpen && s.panelView === "outputs");
  const toggleOutputs = useUIStore((s) => s.toggleOutputs);
  const made = outputs.artifacts.length;
  if (!made && !outputs.sites.length && !outputs.attachments.length) return null;
  return (
    <Tip label="This chat">
      <button
        type="button"
        data-testid="outputs-btn"
        aria-label={made ? `This chat: ${made} made` : "This chat"}
        aria-pressed={showing}
        onClick={toggleOutputs}
        className={cn(iconButton, made > 0 && "w-auto gap-1 px-1.5", showing && "bg-pressed text-fg")}
      >
        <Layers />
        {made > 0 && <span className="tabular text-[12px] font-medium">{made}</span>}
      </button>
    </Tip>
  );
}

function InstructionsButton() {
  const activeId = useSidebarStore((s) => s.activeConversationId);
  const isDraft = useSidebarStore((s) => s.isDraftConversation);
  const draftPrompt = useSidebarStore((s) => s.draftSystemPrompt);
  const setDraftPrompt = useSidebarStore((s) => s.setDraftSystemPrompt);
  const loadConversations = useSidebarStore((s) => s.loadConversations);
  const conv = useSidebarStore((s) => findConversation(s, activeId));
  // Temporary chats aren't in the lists, so their instructions live in the draft field.
  const saved = conv ? (conv.systemPrompt ?? "") : draftPrompt;
  const [open, setOpen] = useState(false);
  const [text, setText] = useState(saved);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setText(saved);
  }, [open, saved]);

  const save = async () => {
    const next = text.trim();
    setBusy(true);
    try {
      if (!isDraft) {
        await api.conversations.updateSystemPrompt(activeId, next);
        if (conv) await loadConversations();
      }
      if (isDraft || !conv) setDraftPrompt(next);
      setOpen(false);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Couldn't save instructions");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Tip label="Instructions">
        <Popover.Trigger aria-label="Instructions" data-testid="instructions-btn" className={iconButton}>
          <ScrollText />
          {saved && <span aria-hidden className="absolute right-1 top-1 h-1.5 w-1.5 rounded-full bg-accent" />}
        </Popover.Trigger>
      </Tip>
      <PopoverPopup align="end" className="w-[360px] p-3">
        <div className="mb-2 text-[13px] font-semibold text-fg">Instructions</div>
        <textarea
          autoFocus
          data-testid="instructions-input"
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) void save();
          }}
          rows={6}
          placeholder="You are a concise senior engineer. Answer with code first, then a short explanation."
          className="field w-full resize-none rounded-[8px] px-2.5 py-2 text-[12.5px] leading-relaxed text-fg placeholder:text-fg-3"
        />
        <div className="mt-2 flex items-center justify-end">
          <div className="flex gap-1.5">
            <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
              Cancel
            </Button>
            <Button data-testid="instructions-save" title="Save (⌘↩)" variant="primary" size="sm" disabled={busy || text.trim() === saved.trim()} onClick={() => void save()}>
              Save
            </Button>
          </div>
        </div>
      </PopoverPopup>
    </Popover.Root>
  );
}
