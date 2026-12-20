import { Plug, Settings2 } from "lucide-react";
import { useMCPStore } from "../../stores/mcpStore";
import { useChatToolsStore, useDisabledServers } from "../../stores/chatToolsStore";
import { cn } from "../../ui/cn";
import { count as countOf } from "../../ui/format";
import { useLastKnown } from "../../ui/lastKnown";
import { Popover, PopoverPopup } from "../../ui/Popover";
import { Switch } from "../../ui/Switch";
import { Tip } from "../../ui/Tooltip";
import { toolButton } from "./toolbar";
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
  const loaded = useMCPStore((s) => s.loaded);

  const on = servers.filter((s) => !disabled.includes(s.server.id));
  const toolCount = on.reduce((n, s) => n + (s.status.state === "ready" ? s.toolCount : 0), 0);
  const count = on.length === servers.length ? String(toolCount) : `${on.length}/${servers.length}`;
  // Before the servers arrive, the button holds last visit's place instead of popping in.
  const shown = useLastKnown<string | null>("composer.tools", servers.length ? count : null, loaded);
  if (shown === null) return null;

  return (
    <Popover.Root>
      <Tip label="Tools">
        <Popover.Trigger
          data-testid="tools-btn"
          aria-label={`Tools: ${shown}`}
          className={cn(toolButton, "gap-1 pl-2 pr-[9px] text-fg-2 hover:bg-hover hover:text-fg data-[popup-open]:bg-pressed")}
        >
          <Plug className="h-[17px] w-[17px]" />
          <span className="tabular text-[12px] font-medium text-fg-3">{shown}</span>
        </Popover.Trigger>
      </Tip>
      <PopoverPopup side="top" sideOffset={8} className="w-[300px] p-1.5">
        <div className="max-h-[280px] overflow-y-auto">
          {servers.map((item) => {
            const state = MCP_STATE[item.status.state] ?? MCP_STATE.disabled;
            const checked = !disabled.includes(item.server.id);
            return (
              <label
                key={item.server.id}
                title={item.status.state === "ready" ? countOf(item.toolCount, "tool", "tools") : state.label}
                className="flex h-8 cursor-default items-center gap-2.5 rounded-[7px] px-2 hover:bg-hover"
              >
                <span role="img" aria-label={state.label} className={cn("h-1.5 w-1.5 shrink-0 rounded-full", DOT[state.tone])} />
                <span className="min-w-0 flex-1 truncate text-[13px] text-fg">{item.server.name}</span>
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
