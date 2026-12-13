import { Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { useSettingsStore } from "../../stores/settingsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { Menu } from "../../ui/Menu";
import {
  dangerItemClass,
  Group,
  GroupRow,
  IconTile,
  RowMenu,
  rowInputClass,
  rowSelectClass,
  SettingsHeader,
  StatusText,
} from "../../ui/Settings";

const SEARCH_BACKENDS = [
  { id: "tavily", label: "Tavily", desc: "Search API built for agents", color: "#1f6feb" },
  { id: "exa", label: "Exa", desc: "Neural and semantic web search", color: "#2f2f8f" },
  { id: "brave", label: "Brave Search", desc: "Independent web index", color: "#f05a24" },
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
    <div data-testid="settings-panel-search">
      <SettingsHeader
        title="Web Search"
        description="Models with built-in search use it automatically. Others, such as Ollama or DeepSeek, search through the fallback backend you pick here."
      />

      <Group>
        <GroupRow title="Fallback backend" detail="Used only by models without native search.">
          <select
            aria-label="Active Fallback Backend"
            value={backend}
            onChange={(e) => setBackend(e.target.value)}
            className={rowSelectClass}
          >
            <option value="">Off</option>
            {SEARCH_BACKENDS.map((b) => (
              <option key={b.id} value={b.id} disabled={!searchKeyConfigured[b.id] && !keys[b.id]?.trim()}>
                {b.label}
              </option>
            ))}
          </select>
        </GroupRow>
      </Group>

      <Group title="API Keys" footer="Keys are stored in your macOS Keychain. Paste a new key to replace the saved one.">
        {SEARCH_BACKENDS.map((b) => {
          const configured = Boolean(searchKeyConfigured[b.id]);
          return (
            <GroupRow
              key={b.id}
              data-testid={`search-backend-${b.id}`}
              icon={<IconTile color={b.color}>{b.label.slice(0, 1)}</IconTile>}
              title={b.label}
              tags={backend === b.id && <Badge tone="accent">In use</Badge>}
              detail={configured ? <StatusText tone="success">Key saved</StatusText> : b.desc}
            >
              <input
                type="password"
                aria-label={`${b.label} API key`}
                value={keys[b.id] ?? ""}
                onChange={(e) => setKeys((prev) => ({ ...prev, [b.id]: e.target.value }))}
                placeholder={configured ? "••••••••" : "Paste API key"}
                autoComplete="off"
                className={cn(rowInputClass, "w-[200px] font-mono placeholder:font-sans")}
              />
              {configured ? (
                <RowMenu label={`More actions for ${b.label}`}>
                  <Menu.Item className={dangerItemClass} onClick={() => void handleClearKey(b.id)}>
                    <Trash2 className="h-4 w-4" />
                    Remove Key
                  </Menu.Item>
                </RowMenu>
              ) : (
                <span aria-hidden className="w-7" />
              )}
            </GroupRow>
          );
        })}
      </Group>

      <div className="flex justify-end">
        <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
          {saving ? "Saving…" : "Save Changes"}
        </Button>
      </div>
    </div>
  );
}
