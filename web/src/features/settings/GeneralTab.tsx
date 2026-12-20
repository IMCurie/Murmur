import { FolderOpen, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { ModelRef } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { codeInputProps, Group, GroupRow, rowInputClass, rowSelectClass, SettingsHeader } from "../../ui/Settings";
import { Switch } from "../../ui/Switch";
import { AccentPicker } from "./AccentPicker";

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
  const [summarizeThinking, setSummarizeThinking] = useState(settings.summarizeThinking ?? true);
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
          summarizeThinking,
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

  const modelOptions = enabledModels.map((m) => (
    <option key={encodeModelRef(m.ref)} value={encodeModelRef(m.ref)}>
      {m.displayName}
    </option>
  ));

  const addPath = () => {
    const trimmed = newPath.trim();
    if (!trimmed) return;
    if (!allowedReadPaths.includes(trimmed)) setAllowedReadPaths((prev) => [...prev, trimmed]);
    setNewPath("");
  };

  return (
    <div data-testid="settings-panel-general">
      <SettingsHeader title="General" />

      <Group title="Appearance">
        <AccentPicker />
      </Group>

      <Group title="Models">
        <GroupRow title="New chats">
          <select
            aria-label="Default Chat Model"
            value={defaultModel}
            onChange={(e) => setDefaultModel(e.target.value)}
            className={rowSelectClass}
          >
            <option value="">Automatic</option>
            {modelOptions}
          </select>
        </GroupRow>
        <GroupRow title="Chat titles">
          <select
            aria-label="Title Generation Model"
            value={titleModel}
            onChange={(e) => setTitleModel(e.target.value)}
            className={rowSelectClass}
          >
            <option value="">Cheapest enabled model</option>
            {modelOptions}
          </select>
        </GroupRow>
        <GroupRow title="Summarize thinking" hint="The chat-title model writes a short line for each stretch of thinking">
          <Switch checked={summarizeThinking} aria-label="Summarize thinking" onCheckedChange={setSummarizeThinking} />
        </GroupRow>
        <GroupRow title="Max tool steps per turn">
          <input
            type="number"
            aria-label="Max Tool Steps per Turn"
            min={1}
            max={100}
            value={maxSteps}
            onChange={(e) => setMaxSteps(Number(e.target.value))}
            className={cn(rowInputClass, "tabular w-[60px] text-center [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none")}
          />
        </GroupRow>
      </Group>

      <Group title="Command Sandbox">
        <GroupRow title="Run commands">
          <Switch checked={runCommandEnabled} aria-label="Enable run_command" onCheckedChange={setRunCommandEnabled} />
        </GroupRow>
      </Group>

      <Group title="Readable Folders">
        {allowedReadPaths.map((dir) => (
          <GroupRow
            key={dir}
            icon={<FolderOpen className="h-4 w-4 shrink-0 text-fg-3" />}
            title={<span className="font-mono text-[12px] font-normal">{dir}</span>}
          >
            <Button
              variant="ghost"
              size="icon"
              title="Remove"
              aria-label={`Remove ${dir}`}
              onClick={() => setAllowedReadPaths((prev) => prev.filter((p) => p !== dir))}
            >
              <Minus className="h-3.5 w-3.5" />
            </Button>
          </GroupRow>
        ))}
        <form
          className="flex items-center gap-2 px-3.5 py-2"
          onSubmit={(e) => {
            e.preventDefault();
            addPath();
          }}
        >
          <input
            type="text"
            aria-label="Extra read-only directory"
            {...codeInputProps}
            value={newPath}
            onChange={(e) => setNewPath(e.target.value)}
            placeholder="/opt/homebrew"
            className={cn(rowInputClass, "flex-1 font-mono placeholder:font-sans")}
          />
          <Button type="submit" variant="secondary" size="sm" disabled={!newPath.trim()}>
            <Plus className="h-3.5 w-3.5" />
            Add
          </Button>
        </form>
      </Group>

      <div className="flex justify-end">
        <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
          {saving ? "Saving…" : "Save Changes"}
        </Button>
      </div>
    </div>
  );
}
