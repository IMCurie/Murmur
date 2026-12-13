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

const TABS: Array<{ id: SettingsTab; label: string; icon: typeof KeyRound; tint: string }> = [
  { id: "providers", label: "Providers", icon: KeyRound, tint: "#0a7cff" },
  { id: "models", label: "Models", icon: Cpu, tint: "#8e5cf7" },
  { id: "mcp", label: "MCP Servers", icon: Plug, tint: "#2fb35b" },
  { id: "skills", label: "Skills", icon: Sparkles, tint: "#f2911b" },
  { id: "search", label: "Web Search", icon: Globe, tint: "#14a3c7" },
  { id: "general", label: "General", icon: Sliders, tint: "#8a8780" },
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
                onClick={() => setSettingsTab(tab.id)}
                className={cn(
                  "flex h-[32px] w-full cursor-default items-center gap-2.5 rounded-[7px] px-1.5 text-left text-[13px] transition-colors duration-100",
                  active ? "bg-accent text-white" : "text-fg hover:bg-hover",
                )}
              >
                <span
                  className="flex h-[22px] w-[22px] shrink-0 items-center justify-center rounded-[6px] text-white shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.1),0_1px_1px_rgba(0,0,0,0.08)]"
                  style={{ background: `linear-gradient(180deg, color-mix(in srgb, ${tab.tint} 82%, white), ${tab.tint})` }}
                >
                  <Icon className="h-[13px] w-[13px]" strokeWidth={2.2} />
                </span>
                <span className="truncate">{tab.label}</span>
              </button>
            );
          })}
        </nav>
      </aside>

      <main className="my-1.5 mr-1.5 flex min-w-0 flex-1 flex-col overflow-hidden rounded-[12px] bg-elevated shadow-panel">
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
