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
  { id: "mcp", label: "MCP", icon: Plug },
  { id: "skills", label: "Skills", icon: Sparkles },
  { id: "search", label: "Search", icon: Globe },
  { id: "general", label: "General", icon: Sliders },
];

export interface SettingsViewProps {
  onBack?: () => void;
}

export function SettingsView({ onBack }: SettingsViewProps) {
  const activeTab = useUIStore((s) => s.settingsTab);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);

  return (
    <div
      data-testid="settings-view"
      className="flex h-screen w-screen overflow-hidden bg-[var(--surface-main)] text-[var(--text-primary)]"
    >
      <aside className="vibrancy-sidebar flex w-[200px] shrink-0 flex-col border-r border-[var(--border-subtle)]">
        <div className="macos-drag flex h-[44px] items-center justify-between px-3 pl-[78px]">
          {onBack && (
            <Button variant="ghost" size="xs" onClick={onBack} className="gap-1">
              <ArrowLeft className="h-3.5 w-3.5" />
              Chat
            </Button>
          )}
        </div>
        <nav className="space-y-0.5 px-2 py-2" aria-label="Settings sections">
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
                  "flex w-full cursor-pointer items-center gap-2 rounded-lg px-2.5 py-2 text-left text-[13px] transition-colors",
                  active
                    ? "bg-black/8 font-medium text-[var(--text-primary)] dark:bg-white/12"
                    : "text-[var(--text-secondary)] hover:bg-black/5 hover:text-[var(--text-primary)] dark:hover:bg-white/6",
                )}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span>{tab.label}</span>
              </button>
            );
          })}
        </nav>
      </aside>

      <main className="min-w-0 flex-1 overflow-y-auto px-7 py-6">
        <div className="mx-auto max-w-2xl">
          {activeTab === "providers" && <ProvidersTab />}
          {activeTab === "models" && <ModelsTab />}
          {activeTab === "mcp" && <McpTab />}
          {activeTab === "skills" && <SkillsTab />}
          {activeTab === "search" && <SearchTab />}
          {activeTab === "general" && <GeneralTab />}
        </div>
      </main>
    </div>
  );
}
