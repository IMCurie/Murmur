import { FolderGit2, KeyRound, Plug, Sparkles } from "lucide-react";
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

  return (
    <div className="mx-auto my-auto flex w-full max-w-lg flex-col gap-3 px-4 py-10">
      <div className="text-center">
        <div className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-2xl bg-[color-mix(in_srgb,var(--mygo-accent)_14%,transparent)] text-[var(--mygo-accent)]">
          <Sparkles className="h-5 w-5" />
        </div>
        <h1 className="text-xl font-semibold tracking-tight text-[var(--text-primary)]">
          {hasProviders ? "How can I help today?" : "Welcome to AI Chatbot"}
        </h1>
        <p className="mt-1 text-xs text-[var(--text-secondary)]">
          {hasProviders
            ? "Start typing below, use / to invoke skills, or press ⌘K to jump anywhere."
            : "Add an AI provider to start chatting with Claude, GPT, Gemini, DeepSeek, or Ollama."}
        </p>
      </div>

      {!hasProviders && (
        <div
          data-testid="onboarding-add-provider"
          className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-strong)] bg-[var(--surface-elevated)] p-3.5"
        >
          <div className="flex items-center gap-3">
            <KeyRound className="h-4 w-4 shrink-0 text-[var(--mygo-accent)]" />
            <div>
              <div className="text-xs font-semibold text-[var(--text-primary)]">Add Provider</div>
              <div className="text-[11px] text-[var(--text-secondary)]">
                Keys are stored securely in macOS Keychain via mygo.Secrets.
              </div>
            </div>
          </div>
          <Button variant="primary" size="sm" onClick={() => openTab("providers")}>
            Add Provider
          </Button>
        </div>
      )}

      {detectedImports.length > 0 && (
        <div
          data-testid="onboarding-mcp-banner"
          className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/70 p-3.5"
        >
          <div className="flex items-center gap-3">
            <Plug className="h-4 w-4 shrink-0 text-[var(--text-secondary)]" />
            <div>
              <div className="text-xs font-semibold text-[var(--text-primary)]">
                Import MCP servers from {detectedImports.map((d) => d.source).join(" / ")}
              </div>
              <div className="text-[11px] text-[var(--text-secondary)]">
                Review every command and argument before enabling.
              </div>
            </div>
          </div>
          <Button variant="secondary" size="sm" onClick={() => openTab("mcp")}>
            Review Import
          </Button>
        </div>
      )}

      {unlinkedFolders.length > 0 && (
        <div
          data-testid="onboarding-skills-banner"
          className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/70 p-3.5"
        >
          <div className="flex items-center gap-2 text-xs font-semibold text-[var(--text-primary)]">
            <FolderGit2 className="h-4 w-4 text-[var(--text-secondary)]" />
            <span>Detected local skills folders</span>
          </div>
          <div className="space-y-1.5">
            {unlinkedFolders.map((dir) => (
              <div key={dir} className="flex items-center justify-between gap-2 text-xs">
                <span className="truncate font-mono text-[11px] text-[var(--text-secondary)]">{dir}</span>
                <Button variant="secondary" size="xs" onClick={() => void handleLinkFolder(dir)}>
                  Link Folder
                </Button>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
