import { ArrowLeft, Cpu, Globe, KeyRound, Plug, Sliders, Sparkles } from "lucide-react";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { GeneralTab } from "./GeneralTab";
import { McpTab } from "./McpTab";
import { ModelsTab } from "./ModelsTab";
import { ProvidersTab } from "./ProvidersTab";
import { SearchTab } from "./SearchTab";
import { SkillsTab } from "./SkillsTab";

const TABS: Array<{ id: SettingsTab; label: string; icon: typeof KeyRound }> = [
  { id: "providers", label: "Providers", icon: KeyRound },
  { id: "models", label: "Models", icon: Cpu },
  { id: "mcp", label: "MCP Servers", icon: Plug },
  { id: "skills", label: "Skills", icon: Sparkles },
  { id: "search", label: "Web Search", icon: Globe },
  { id: "general", label: "General", icon: Sliders },
];

export interface SettingsViewProps {
  onBack?: () => void;
}

export function SettingsView({ onBack }: SettingsViewProps) {
  const activeTab = useUIStore((s) => s.settingsTab);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);

  return (
    <div data-testid="settings-view" className="vibrancy-sidebar flex h-screen w-screen overflow-hidden text-fg">
      <aside className="flex w-[216px] shrink-0 flex-col">
        <div className="macos-drag flex h-[52px] items-center justify-end px-2.5 pl-[84px]">
          {onBack && (
            <Button variant="ghost" size="sm" onClick={onBack}>
              <ArrowLeft className="h-3.5 w-3.5" />
              Chat
            </Button>
          )}
        </div>
        <nav className="space-y-px px-2.5 py-1" aria-label="Settings sections">
          {TABS.map((tab) => {
            const Icon = tab.icon;
            const active = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                data-testid={`settings-tab-${tab.id}`}
                // Selects as the mouse goes down, as a source list does; click covers the keyboard.
                onPointerDown={(e) => {
                  if (e.button === 0 && !e.ctrlKey) setSettingsTab(tab.id);
                }}
                onClick={() => setSettingsTab(tab.id)}
                className={cn(
                  "flex h-[30px] w-full cursor-default items-center gap-2.5 rounded-[7px] px-2.5 text-left text-[13px]",
                  active ? "bg-pressed font-medium text-fg" : "text-fg hover:bg-hover",
                )}
              >
                <Icon className="h-[15px] w-[15px] shrink-0" />
                <span className="truncate">{tab.label}</span>
              </button>
            );
          })}
        </nav>
      </aside>

      <main className="flex min-w-0 flex-1 flex-col overflow-hidden border-l border-line bg-main">
        <div className="macos-drag h-[40px] shrink-0" />
        <div className="scroll-fade-y min-h-0 flex-1 overflow-y-auto px-8 pb-10 pt-4">
          <div className="settings-page mx-auto max-w-[660px]">
            {activeTab === "providers" && <ProvidersTab />}
            {activeTab === "models" && <ModelsTab />}
            {activeTab === "mcp" && <McpTab />}
            {activeTab === "skills" && <SkillsTab />}
            {activeTab === "search" && <SearchTab />}
            {activeTab === "general" && <GeneralTab />}
          </div>
        </div>
      </main>
    </div>
  );
}
