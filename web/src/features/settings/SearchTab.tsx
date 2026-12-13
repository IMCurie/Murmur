import { KeyRound, Save } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { useSettingsStore } from "../../stores/settingsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";

const SEARCH_BACKENDS = [
  { id: "tavily", label: "Tavily", desc: "Fast AI-native search API" },
  { id: "exa", label: "Exa", desc: "Neural & semantic web search" },
  { id: "brave", label: "Brave Search", desc: "Independent web search index" },
] as const;

export function SearchTab() {
  const settings = useSettingsStore((s) => s.settings);
  const searchKeyConfigured = useSettingsStore((s) => s.searchKeyConfigured);
  const updateSettings = useSettingsStore((s) => s.updateSettings);

  const [backend, setBackend] = useState(settings.searchBackend ?? "");
  const [keys, setKeys] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    setSaving(true);
    try {
      const searchApiKeys: Record<string, string> = {};
      for (const [k, v] of Object.entries(keys)) {
        if (v.trim()) searchApiKeys[k] = v.trim();
      }
      await updateSettings({
        settings: { ...settings, searchBackend: backend || undefined },
        ...(Object.keys(searchApiKeys).length > 0 ? { searchApiKeys } : {}),
      });
      setKeys({});
      toast.success("Search settings updated");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save search settings");
    } finally {
      setSaving(false);
    }
  };

  const handleClearKey = async (id: string) => {
    try {
      await updateSettings({
        settings,
        searchApiKeys: { [id]: "" },
      });
      toast.success(`Cleared ${id} API key`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to clear key");
    }
  };

  return (
    <div data-testid="settings-panel-search" className="space-y-5">
      <div>
        <h2 className="text-base font-semibold text-[var(--text-primary)]">Web Search</h2>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          Models with native web search use their built-in tool automatically. Configure a fallback search backend for all other models (e.g. Ollama, DeepSeek).
        </p>
      </div>

      <label className="block space-y-1 text-xs">
        <span className="font-medium text-[var(--text-secondary)]">Active Fallback Backend</span>
        <select
          value={backend}
          onChange={(e) => setBackend(e.target.value)}
          className="h-8 w-full max-w-xs rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 text-xs text-[var(--text-primary)]"
        >
          <option value="">Disabled</option>
          {SEARCH_BACKENDS.map((b) => (
            <option key={b.id} value={b.id}>
              {b.label}
            </option>
          ))}
        </select>
      </label>

      <div className="space-y-3">
        {SEARCH_BACKENDS.map((b) => {
          const configured = Boolean(searchKeyConfigured[b.id]);
          return (
            <div
              key={b.id}
              className="space-y-2 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/55 p-3.5"
            >
              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[var(--text-primary)]">{b.label}</span>
                    {configured ? (
                      <Badge tone="success">
                        <KeyRound className="h-2.5 w-2.5" />
                        Configured
                      </Badge>
                    ) : (
                      <Badge tone="neutral">Not configured</Badge>
                    )}
                  </div>
                  <div className="text-[11px] text-[var(--text-muted)]">{b.desc}</div>
                </div>
                {configured && (
                  <Button variant="ghost" size="xs" onClick={() => void handleClearKey(b.id)}>
                    Clear Key
                  </Button>
                )}
              </div>

              <input
                type="password"
                value={keys[b.id] ?? ""}
                onChange={(e) => setKeys((prev) => ({ ...prev, [b.id]: e.target.value }))}
                placeholder={configured ? "Paste new key to replace existing…" : `Paste ${b.label} API key…`}
                autoComplete="off"
                className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] px-2.5 font-mono text-xs text-[var(--text-primary)]"
              />
            </div>
          );
        })}
      </div>

      <div className="flex justify-end">
        <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
          <Save className="h-3.5 w-3.5" />
          {saving ? "Saving…" : "Save Search Settings"}
        </Button>
      </div>
    </div>
  );
}
