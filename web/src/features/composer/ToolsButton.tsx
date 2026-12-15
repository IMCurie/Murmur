import { Plug, Settings2 } from "lucide-react";
import { useMCPStore } from "../../stores/mcpStore";
import { useChatToolsStore, useDisabledServers } from "../../stores/chatToolsStore";
import { cn } from "../../ui/cn";
import { Popover, PopoverPopup } from "../../ui/Popover";
import { Switch } from "../../ui/Switch";
import { MCP_STATE } from "../settings/mcpForm";

const DOT: Record<(typeof MCP_STATE)[keyof typeof MCP_STATE]["tone"], string> = {
  success: "bg-success",
  accent: "bg-accent",
  warning: "bg-warning",
  danger: "bg-danger",
  neutral: "bg-fg-4",
};

/** Switches each enabled MCP server on or off for one chat. */
export function ToolsButton({ chatId, onManage }: { chatId: string; onManage: () => void }) {
  const servers = useMCPStore((s) => s.servers).filter((s) => s.server.enabled);
  const disabled = useDisabledServers(chatId);
  const setServerEnabled = useChatToolsStore((s) => s.setServerEnabled);
  if (servers.length === 0) return null;

  const on = servers.filter((s) => !disabled.includes(s.server.id));
  const toolCount = on.reduce((n, s) => n + (s.status.state === "ready" ? s.toolCount : 0), 0);

  return (
    <Popover.Root>
      <Popover.Trigger
        data-testid="tools-btn"
        aria-label="Tools"
        className={cn(
          "focus-ring inline-flex h-8 cursor-default items-center gap-1.5 rounded-full px-3 text-[12.5px] font-medium text-fg-2 transition-colors hover:bg-hover hover:text-fg data-[popup-open]:bg-pressed",
        )}
      >
        <Plug className="h-[15px] w-[15px]" />
        Tools
        <span className="tabular text-fg-3">{on.length === servers.length ? toolCount : `${on.length}/${servers.length}`}</span>
      </Popover.Trigger>
      <PopoverPopup side="top" sideOffset={8} className="w-[300px] p-1.5">
        <div className="px-2 pb-1 pt-1 text-[11.5px] font-semibold text-fg-3">MCP servers in this chat</div>
        <div className="max-h-[280px] overflow-y-auto">
          {servers.map((item) => {
            const state = MCP_STATE[item.status.state] ?? MCP_STATE.disabled;
            const checked = !disabled.includes(item.server.id);
            return (
              <label key={item.server.id} className="flex h-10 cursor-default items-center gap-2.5 rounded-[7px] px-2 hover:bg-hover">
                <span aria-hidden className={cn("h-1.5 w-1.5 shrink-0 rounded-full", DOT[state.tone])} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] text-fg">{item.server.name}</span>
                  <span className="block truncate text-[11px] text-fg-3">
                    {item.status.state === "ready" ? `${item.toolCount} tools` : state.label}
                  </span>
                </span>
                <Switch
                  checked={checked}
                  aria-label={`Use ${item.server.name} in this chat`}
                  onCheckedChange={(v) => setServerEnabled(chatId, item.server.id, v)}
                />
              </label>
            );
          })}
        </div>
        <div className="mt-1 border-t border-line pt-1">
          <button
            type="button"
            onClick={onManage}
            className="flex h-8 w-full cursor-default items-center gap-2 rounded-[7px] px-2 text-[13px] text-fg-2 hover:bg-hover hover:text-fg"
          >
            <Settings2 className="h-4 w-4" />
            Manage MCP Servers…
          </button>
        </div>
      </PopoverPopup>
    </Popover.Root>
  );
}
