import { Plus, Save, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { ModelRef } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { Button } from "../../ui/Button";
import { Switch } from "../../ui/Switch";

function encodeModelRef(ref?: ModelRef): string {
  if (!ref) return "";
  return `${ref.provider}::${ref.model}`;
}

function decodeModelRef(val: string): ModelRef | undefined {
  if (!val) return undefined;
  const idx = val.indexOf("::");
  if (idx === -1) return undefined;
  return { provider: val.slice(0, idx), model: val.slice(idx + 2) };
}

export function GeneralTab() {
  const settings = useSettingsStore((s) => s.settings);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const updateSettings = useSettingsStore((s) => s.updateSettings);

  const enabledModels = Object.values(modelsByProvider)
    .flat()
    .filter((m) => m.enabled);

  const [defaultModel, setDefaultModel] = useState(encodeModelRef(settings.defaultModel));
  const [titleModel, setTitleModel] = useState(encodeModelRef(settings.titleModel));
  const [maxSteps, setMaxSteps] = useState(settings.maxSteps || 20);
  const [runCommandEnabled, setRunCommandEnabled] = useState(settings.runCommandEnabled);
  const [allowedReadPaths, setAllowedReadPaths] = useState<string[]>(settings.allowedReadPaths ?? []);
  const [newPath, setNewPath] = useState("");
  const [saving, setSaving] = useState(false);

  const handleSave = async () => {
    setSaving(true);
    try {
      await updateSettings({
        settings: {
          ...settings,
          defaultModel: decodeModelRef(defaultModel),
          titleModel: decodeModelRef(titleModel),
          maxSteps: Math.max(1, Math.min(100, Number(maxSteps) || 20)),
          runCommandEnabled,
          allowedReadPaths,
        },
      });
      toast.success("General settings saved");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save settings");
    } finally {
      setSaving(false);
    }
  };

  return (
    <div data-testid="settings-panel-general" className="space-y-5">
      <div>
        <h2 className="text-base font-semibold text-[var(--text-primary)]">General</h2>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          Configure default models, tool loop limits, and Seatbelt command sandbox permissions.
        </p>
      </div>

      <div className="space-y-4 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/50 p-4 text-xs">
        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">Default Chat Model</span>
          <select
            value={defaultModel}
            onChange={(e) => setDefaultModel(e.target.value)}
            className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] px-2.5 text-xs text-[var(--text-primary)]"
          >
            <option value="">Auto (first enabled model)</option>
            {enabledModels.map((m) => (
              <option key={encodeModelRef(m.ref)} value={encodeModelRef(m.ref)}>
                {m.displayName} ({m.ref.provider})
              </option>
            ))}
          </select>
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">Title Generation Model</span>
          <select
            value={titleModel}
            onChange={(e) => setTitleModel(e.target.value)}
            className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] px-2.5 text-xs text-[var(--text-primary)]"
          >
            <option value="">Auto (cheapest enabled model)</option>
            {enabledModels.map((m) => (
              <option key={encodeModelRef(m.ref)} value={encodeModelRef(m.ref)}>
                {m.displayName} ({m.ref.provider})
              </option>
            ))}
          </select>
        </label>

        <label className="block space-y-1">
          <span className="font-medium text-[var(--text-secondary)]">Max Tool Steps per Turn (1–100)</span>
          <input
            type="number"
            min={1}
            max={100}
            value={maxSteps}
            onChange={(e) => setMaxSteps(Number(e.target.value))}
            className="h-8 w-28 rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] px-2.5 text-xs text-[var(--text-primary)]"
          />
        </label>

        <div className="flex items-center justify-between gap-3 border-t border-[var(--border-subtle)] pt-3">
          <div>
            <div className="font-medium text-[var(--text-primary)]">Enable run_command (Seatbelt Sandbox)</div>
            <div className="text-[11px] text-[var(--text-muted)]">
              Allows skill scripts and workspace commands to run inside macOS sandbox-exec with approval.
            </div>
          </div>
          <Switch
            checked={runCommandEnabled}
            aria-label="Enable run_command"
            onCheckedChange={setRunCommandEnabled}
          />
        </div>

        <div className="space-y-2 border-t border-[var(--border-subtle)] pt-3">
          <div>
            <div className="font-medium text-[var(--text-primary)]">Extra Sandbox Read Directories</div>
            <div className="text-[11px] text-[var(--text-muted)]">
              Home directory is unreadable by default. Add extra read-only paths if needed.
            </div>
          </div>

          {allowedReadPaths.length > 0 && (
            <div className="space-y-1">
              {allowedReadPaths.map((dir) => (
                <div
                  key={dir}
                  className="flex items-center justify-between gap-2 rounded-lg bg-[var(--surface-main)] px-2.5 py-1.5 font-mono text-[11px]"
                >
                  <span className="truncate">{dir}</span>
                  <button
                    type="button"
                    aria-label={`Remove ${dir}`}
                    onClick={() => setAllowedReadPaths((prev) => prev.filter((p) => p !== dir))}
                    className="cursor-pointer text-[var(--text-muted)] hover:text-red-500"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
            </div>
          )}

          <div className="flex gap-2">
            <input
              type="text"
              value={newPath}
              onChange={(e) => setNewPath(e.target.value)}
              placeholder="/opt/homebrew"
              className="h-8 flex-1 rounded-lg border border-[var(--border-strong)] bg-[var(--surface-main)] px-2.5 font-mono text-xs"
            />
            <Button
              variant="secondary"
              size="sm"
              disabled={!newPath.trim()}
              onClick={() => {
                const trimmed = newPath.trim();
                if (!allowedReadPaths.includes(trimmed)) {
                  setAllowedReadPaths((prev) => [...prev, trimmed]);
                }
                setNewPath("");
              }}
            >
              <Plus className="h-3.5 w-3.5" />
              Add
            </Button>
          </div>
        </div>
      </div>

      <div className="flex justify-end">
        <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
          <Save className="h-3.5 w-3.5" />
          {saving ? "Saving…" : "Save General Settings"}
        </Button>
      </div>
    </div>
  );
}
