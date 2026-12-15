import { Download, Pencil, Pin, PinOff, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { useSidebarStore } from "../../stores/sidebarStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { ModalDialog } from "../../ui/Dialog";
import { Menu, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { dangerItemClass } from "../../ui/Settings";

const message = (err: unknown, fallback: string) => (err instanceof Error ? err.message : fallback);

export async function exportChat(id: string) {
  try {
    const path = await useSidebarStore.getState().exportConversation(id);
    if (path) toast.success("Exported chat", { description: path });
  } catch (err) {
    toast.error(message(err, "Export failed"));
  }
}

export async function setChatPinned(id: string, pinned: boolean) {
  try {
    await useSidebarStore.getState().setPinned(id, pinned);
  } catch (err) {
    toast.error(message(err, pinned ? "Couldn't pin chat" : "Couldn't unpin chat"));
  }
}

/** The actions of a saved chat, shared by its sidebar row menus and the header's "…" menu. */
export function ConversationMenuItems({
  id,
  title,
  pinned,
  onRename,
}: {
  id: string;
  title: string;
  pinned: boolean;
  onRename?: () => void;
}) {
  const confirmDelete = useUIStore((s) => s.confirmDelete);
  return (
    <>
      <Menu.Item className={menuItemClass} onClick={() => void setChatPinned(id, !pinned)}>
        {pinned ? <PinOff className="h-4 w-4 text-fg-3" /> : <Pin className="h-4 w-4 text-fg-3" />}
        {pinned ? "Unpin" : "Pin"}
      </Menu.Item>
      {onRename && (
        <Menu.Item className={menuItemClass} onClick={onRename}>
          <Pencil className="h-4 w-4 text-fg-3" />
          Rename
        </Menu.Item>
      )}
      <Menu.Item className={menuItemClass} onClick={() => void exportChat(id)}>
        <Download className="h-4 w-4 text-fg-3" />
        Export as Markdown…
      </Menu.Item>
      <MenuSeparator />
      <Menu.Item className={dangerItemClass} onClick={() => confirmDelete({ id, title })}>
        <Trash2 className="h-4 w-4" />
        Delete…
      </Menu.Item>
    </>
  );
}

/** Asks before deleting a chat; mounted once, opened through uiStore.confirmDelete. */
export function DeleteChatDialog() {
  const target = useUIStore((s) => s.pendingDelete);
  const confirmDelete = useUIStore((s) => s.confirmDelete);
  const deleteConversation = useSidebarStore((s) => s.deleteConversation);
  const [busy, setBusy] = useState(false);

  const run = async () => {
    if (!target) return;
    setBusy(true);
    try {
      await deleteConversation(target.id);
      confirmDelete(null);
    } catch (err) {
      toast.error(message(err, "Couldn't delete chat"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ModalDialog
      open={target !== null}
      onOpenChange={(open) => {
        if (!open) confirmDelete(null);
      }}
      title="Delete chat?"
      className="w-[min(92vw,400px)]"
    >
      <p className="mb-4 text-[13px] text-fg-2 wrap-anywhere">
        “{target?.title || "Untitled"}” and its artifacts will be deleted. This can't be undone.
      </p>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={() => confirmDelete(null)}>
          Cancel
        </Button>
        <Button data-testid="confirm-delete-chat" variant="danger" size="sm" className="bg-danger text-white hover:bg-danger hover:brightness-110" disabled={busy} onClick={() => void run()}>
          Delete
        </Button>
      </div>
    </ModalDialog>
  );
}
