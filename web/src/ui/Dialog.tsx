import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { X } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "./cn";

export interface ModalDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  children: ReactNode;
  className?: string;
}

export function ModalDialog({ open, onOpenChange, title, children, className }: ModalDialogProps) {
  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Backdrop className="fixed inset-0 z-50 bg-black/20 transition-opacity duration-200 ease-[var(--ease-out)] data-[ending-style]:duration-150 data-[ending-style]:opacity-0 data-[starting-style]:opacity-0 dark:bg-black/45" />
        <BaseDialog.Popup
          className={cn(
            "fixed left-1/2 top-1/2 z-50 w-[min(92vw,540px)] -translate-x-1/2 -translate-y-1/2 rounded-[14px] bg-raised p-5 shadow-popover transition-[opacity,transform] duration-200 ease-[var(--ease-out)] focus:outline-none data-[ending-style]:duration-150 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 data-[starting-style]:scale-[0.97] data-[starting-style]:opacity-0",
            className,
          )}
        >
          <div className="mb-3 flex items-start justify-between gap-3">
            <BaseDialog.Title className="text-[14px] font-semibold tracking-[-0.01em] text-fg">
              {title}
            </BaseDialog.Title>
            <BaseDialog.Close
              aria-label="Close dialog"
              className="-mr-1 -mt-1 rounded-md p-1 text-fg-3 hover:bg-hover hover:text-fg"
            >
              <X className="h-4 w-4" />
            </BaseDialog.Close>
          </div>
          {children}
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  );
}
