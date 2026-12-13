import { FolderGit2, KeyRound, Plug } from "lucide-react";
import { toast } from "sonner";
import { useMCPStore } from "../../stores/mcpStore";
import { useSettingsStore } from "../../stores/settingsStore";
import { useSkillsStore } from "../../stores/skillsStore";
import { useUIStore, type SettingsTab } from "../../stores/uiStore";
import { Button } from "../../ui/Button";

export interface OnboardingCardProps {
  onOpenSettingsTab: (tab: SettingsTab) => void;
}

export function OnboardingCard({ onOpenSettingsTab }: OnboardingCardProps) {
  const providers = useSettingsStore((s) => s.providers);
  const detectedImports = useMCPStore((s) => s.detectedImports);
  const detectedFolders = useSkillsStore((s) => s.detectedFolders);
  const linkedDirs = useSkillsStore((s) => s.linkedDirs);
  const addFolder = useSkillsStore((s) => s.addFolder);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);

  const unlinkedFolders = detectedFolders.filter((d) => !linkedDirs.includes(d));
  const hasProviders = providers.length > 0;

  const openTab = (tab: SettingsTab) => {
    setSettingsTab(tab);
    onOpenSettingsTab(tab);
  };

  const handleLinkFolder = async (dir: string) => {
    try {
      await addFolder(dir);
      toast.success(`Linked skills folder: ${dir} (skills disabled by default)`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to link folder");
    }
  };

  const rows: Array<{
    key: string;
    testId: string;
    icon: React.ReactNode;
    title: string;
    detail: React.ReactNode;
    action: React.ReactNode;
  }> = [];

  if (!hasProviders) {
    rows.push({
      key: "provider",
      testId: "onboarding-add-provider",
      icon: <KeyRound />,
      title: "Connect a model provider",
      detail: "Claude, GPT, Gemini, DeepSeek or a local Ollama model. Keys stay in your Keychain.",
      action: (
        <Button variant="primary" size="sm" onClick={() => openTab("providers")}>
          Add Provider
        </Button>
      ),
    });
  }

  if (detectedImports.length > 0) {
    rows.push({
      key: "mcp",
      testId: "onboarding-mcp-banner",
      icon: <Plug />,
      title: `Import MCP servers from ${detectedImports.map((d) => d.source).join(" and ")}`,
      detail: "You’ll see every command before anything runs.",
      action: (
        <Button variant="secondary" size="sm" onClick={() => openTab("mcp")}>
          Review Import
        </Button>
      ),
    });
  }

  for (const dir of unlinkedFolders) {
    rows.push({
      key: `skills-${dir}`,
      testId: "onboarding-skills-banner",
      icon: <FolderGit2 />,
      title: "Use your existing skills",
      detail: <span className="font-mono text-[11.5px]">{dir}</span>,
      action: (
        <Button variant="secondary" size="sm" onClick={() => void handleLinkFolder(dir)}>
          Link Folder
        </Button>
      ),
    });
  }

  if (rows.length === 0) {
    return (
      <p className="mt-5 text-center text-[12.5px] text-fg-3">
        Type <span className="kbd rounded-[4px] bg-sunken px-1 py-px">/</span> for skills ·{" "}
        <span className="kbd rounded-[4px] bg-sunken px-1 py-px">⌘K</span> to jump anywhere
      </p>
    );
  }

  return (
    <div className="mt-6 flex flex-col gap-1">
      {rows.map((row, i) => (
        <div
          key={row.key}
          data-testid={row.testId}
          style={{ animationDelay: `${80 + i * 50}ms` }}
          className="rise-in flex items-center gap-3.5 rounded-[14px] px-3 py-2.5 transition-colors hover:bg-hover"
        >
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px] bg-raised text-fg-2 shadow-raised [&_svg]:h-4 [&_svg]:w-4">
            {row.icon}
          </span>
          <div className="min-w-0 flex-1">
            <div className="truncate text-[13px] font-medium text-fg">{row.title}</div>
            <div className="truncate text-[12px] text-fg-3">{row.detail}</div>
          </div>
          {row.action}
        </div>
      ))}
    </div>
  );
}
