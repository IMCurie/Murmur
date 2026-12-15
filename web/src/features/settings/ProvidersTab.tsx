import { CheckCircle2, ChevronRight, Eye, EyeOff, Plus, Trash2, XCircle } from "lucide-react";
import { useState, type ReactNode } from "react";
import { toast } from "sonner";
import type { ProviderDTO, ProviderKind } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { count } from "../../ui/format";
import { Menu, MenuPopup, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { ProviderIcon } from "../../ui/ProviderIcon";
import {
  codeInputProps,
  dangerItemClass,
  formInputClass,
  Group,
  GroupBody,
  GroupRow,
  RowMenu,
  SettingsHeader,
} from "../../ui/Settings";

interface ProviderPreset {
  kind: ProviderKind;
  label: string;
  defaultBaseURL?: string;
  /** Shown as the Base URL placeholder when the provider's default is implicit. */
  baseURLHint: string;
  requiresKey: boolean;
  /** Base URL is the main setting rather than an advanced override. */
  needsBaseURL?: boolean;
  keyHint: string;
  keyURL?: string;
}

const PROVIDER_KINDS: ProviderPreset[] = [
  { kind: "anthropic", label: "Anthropic", baseURLHint: "https://api.anthropic.com", requiresKey: true, keyHint: "sk-ant-…", keyURL: "https://console.anthropic.com/settings/keys" },
  { kind: "openai", label: "OpenAI", baseURLHint: "https://api.openai.com/v1", requiresKey: true, keyHint: "sk-…", keyURL: "https://platform.openai.com/api-keys" },
  { kind: "google", label: "Google Gemini", baseURLHint: "https://generativelanguage.googleapis.com", requiresKey: true, keyHint: "AIza…", keyURL: "https://aistudio.google.com/apikey" },
  { kind: "deepseek", label: "DeepSeek", baseURLHint: "https://api.deepseek.com", requiresKey: true, keyHint: "sk-…", keyURL: "https://platform.deepseek.com/api_keys" },
  { kind: "openrouter", label: "OpenRouter", baseURLHint: "https://openrouter.ai/api/v1", requiresKey: true, keyHint: "sk-or-…", keyURL: "https://openrouter.ai/settings/keys" },
  { kind: "ollama", label: "Ollama", defaultBaseURL: "http://localhost:11434/v1", baseURLHint: "http://localhost:11434/v1", requiresKey: false, needsBaseURL: true, keyHint: "Not needed for local Ollama" },
  { kind: "openai-compatible", label: "OpenAI Compatible", baseURLHint: "https://api.example.com/v1", requiresKey: true, needsBaseURL: true, keyHint: "sk-…" },
];

const presetFor = (kind: ProviderKind) => PROVIDER_KINDS.find((p) => p.kind === kind) ?? PROVIDER_KINDS[0]!;

/** A provider id that doesn't collide: "openrouter", then "openrouter-2", … */
function uniqueId(base: string, taken: string[]): string {
  if (!taken.includes(base)) return base;
  for (let i = 2; ; i++) if (!taken.includes(`${base}-${i}`)) return `${base}-${i}`;
}

type Editing = { mode: "new"; kind: ProviderKind } | { mode: "edit"; id: string };

export function ProvidersTab() {
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const deleteProvider = useSettingsStore((s) => s.deleteProvider);
  const loaded = useSettingsStore((s) => s.loaded);
  const [editing, setEditing] = useState<Editing | null>(null);

  if (editing) {
    const existing = editing.mode === "edit" ? providers.find((p) => p.id === editing.id) : undefined;
    return (
      <ProviderDetail
        key={editing.mode === "edit" ? editing.id : `new-${editing.kind}`}
        existing={existing}
        kind={existing?.kind ?? (editing.mode === "new" ? editing.kind : "anthropic")}
        takenIds={providers.map((p) => p.id)}
        onDone={() => setEditing(null)}
      />
    );
  }

  const handleDelete = async (p: ProviderDTO) => {
    try {
      await deleteProvider(p.id);
      toast.success(`Removed ${p.name}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Delete failed");
    }
  };

  return (
    <div data-testid="settings-panel-providers">
      <SettingsHeader title="Providers" action={<AddProviderMenu onPick={(kind) => setEditing({ mode: "new", kind })} />} />

      {loaded && providers.length === 0 ? (
        <Group>
          <div className="grid grid-cols-2">
            {PROVIDER_KINDS.map((p) => (
              <button
                key={p.kind}
                type="button"
                data-testid={`provider-quick-add-${p.kind}`}
                onClick={() => setEditing({ mode: "new", kind: p.kind })}
                className="flex h-12 cursor-default items-center gap-2.5 px-3.5 text-left text-[13px] font-medium text-fg shadow-[inset_0_0_0_0.25px_var(--border-strong)] transition-colors hover:bg-hover"
              >
                <ProviderIcon kind={p.kind} className="h-[18px] w-[18px]" />
                {p.label}
                <Plus className="ml-auto h-3.5 w-3.5 text-fg-3" />
              </button>
            ))}
          </div>
        </Group>
      ) : (
        providers.length > 0 && (
          <Group>
            {providers.map((p) => {
              const models = modelsByProvider[p.id] ?? [];
              const enabled = models.filter((m) => m.enabled).length;
              return (
                <div key={p.id} className="flex items-center pr-2 transition-colors has-[>button:hover]:bg-hover">
                  <button
                    type="button"
                    data-testid={`provider-row-${p.id}`}
                    onClick={() => setEditing({ mode: "edit", id: p.id })}
                    className="min-w-0 flex-1 cursor-default text-left"
                  >
                    <GroupRow
                      icon={<ProviderIcon kind={p.kind} className="h-5 w-5" />}
                      title={p.name}
                      hint={[p.name, p.baseURL].filter(Boolean).join("\n")}
                      detail={
                        !p.hasKey && presetFor(p.kind).requiresKey ? (
                          <span className="text-warning">No API key</span>
                        ) : (
                          <>
                            {models.length === 0 ? "No models" : `${enabled} of ${count(models.length, "model", "models")} enabled`}
                            {p.baseURL && <span className="font-mono"> · {p.baseURL.replace(/^https?:\/\//, "")}</span>}
                          </>
                        )
                      }
                    >
                      <ChevronRight className="h-4 w-4 text-fg-3" />
                    </GroupRow>
                  </button>
                  <RowMenu label={`More actions for ${p.name}`}>
                    <Menu.Item className={menuItemClass} onClick={() => setEditing({ mode: "edit", id: p.id })}>
                      Edit…
                    </Menu.Item>
                    <MenuSeparator />
                    <Menu.Item aria-label={`Delete provider ${p.name}`} className={dangerItemClass} onClick={() => void handleDelete(p)}>
                      <Trash2 className="h-4 w-4" />
                      Remove Provider
                    </Menu.Item>
                  </RowMenu>
                </div>
              );
            })}
          </Group>
        )
      )}
    </div>
  );
}

function AddProviderMenu({ onPick }: { onPick: (kind: ProviderKind) => void }) {
  return (
    <Menu.Root>
      <Menu.Trigger
        data-testid="add-provider-btn"
        className="focus-ring macos-no-drag inline-flex h-7 cursor-default items-center gap-1.5 rounded-[7px] bg-accent px-2.5 text-[12.5px] font-medium text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.18),0_1px_2px_rgba(0,0,0,0.12)] hover:brightness-[1.06]"
      >
        <Plus className="h-3.5 w-3.5" />
        Add Provider
      </Menu.Trigger>
      <MenuPopup align="end" className="min-w-[220px]">
        {PROVIDER_KINDS.map((p) => (
          <Menu.Item key={p.kind} className={menuItemClass} onClick={() => onPick(p.kind)}>
            <ProviderIcon kind={p.kind} />
            {p.label}
          </Menu.Item>
        ))}
      </MenuPopup>
    </Menu.Root>
  );
}

type Check = { state: "idle" } | { state: "checking" } | { state: "ok" } | { state: "error"; message: string };

function ProviderDetail({
  existing,
  kind,
  takenIds,
  onDone,
}: {
  existing?: ProviderDTO;
  kind: ProviderKind;
  takenIds: string[];
  onDone: () => void;
}) {
  const saveProvider = useSettingsStore((s) => s.saveProvider);
  const validateProvider = useSettingsStore((s) => s.validateProvider);
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);
  const preset = presetFor(kind);
  const isNew = !existing;

  const [name, setName] = useState(existing?.name ?? preset.label);
  const [id, setId] = useState(existing?.id ?? uniqueId(kind, takenIds));
  const [baseURL, setBaseURL] = useState(existing?.baseURL ?? preset.defaultBaseURL ?? "");
  const [apiKey, setApiKey] = useState("");
  const [showKey, setShowKey] = useState(false);
  const [advanced, setAdvanced] = useState(Boolean(existing?.baseURL) && !preset.needsBaseURL);
  const [saving, setSaving] = useState(false);
  const [check, setCheck] = useState<Check>({ state: "idle" });

  const idTaken = isNew && takenIds.includes(id.trim());
  const missingKey = isNew && preset.requiresKey && !apiKey.trim();
  const missingURL = preset.needsBaseURL && !baseURL.trim();
  const canSave = !saving && name.trim() !== "" && id.trim() !== "" && !idTaken && !missingKey && !missingURL;

  const persist = async () => {
    const saved = await saveProvider({
      id: id.trim(),
      kind,
      name: name.trim(),
      baseURL: baseURL.trim() || undefined,
      ...(apiKey.trim() ? { apiKey: apiKey.trim() } : {}),
    });
    setApiKey("");
    return saved;
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      const saved = await persist();
      if (isNew) {
        // Fetch the catalog right away so the provider is usable without a trip to Models.
        void refreshModels(saved.id, true)
          .then((list) => toast.success(`Added ${saved.name} · ${count(list.length, "model", "models")}`))
          .catch((err) => toast.warning(`Added ${saved.name}, but couldn't load models: ${err instanceof Error ? err.message : err}`));
      } else {
        toast.success(`Saved ${saved.name}`);
      }
      onDone();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save provider");
    } finally {
      setSaving(false);
    }
  };

  const handleVerify = async () => {
    setCheck({ state: "checking" });
    try {
      // Unsaved edits are what the user wants checked, so save first.
      if (isNew || apiKey.trim() || baseURL !== (existing?.baseURL ?? "") || name !== existing?.name) await persist();
      await validateProvider(id.trim());
      setCheck({ state: "ok" });
    } catch (err) {
      setCheck({ state: "error", message: err instanceof Error ? err.message : String(err) });
    }
  };

  const baseURLField = (
    <Field label="Base URL" hint={preset.needsBaseURL ? undefined : "Leave empty to use the official endpoint."}>
      <input
        type="text"
        value={baseURL}
        onChange={(e) => setBaseURL(e.target.value)}
        {...codeInputProps}
        placeholder={preset.baseURLHint}
        className={cn(formInputClass, "font-mono")}
      />
    </Field>
  );

  return (
    <div data-testid="settings-panel-providers">
      <SettingsHeader
        onBack={onDone}
        backLabel="Providers"
        icon={<ProviderIcon kind={kind} className="h-6 w-6" />}
        title={isNew ? `Add ${preset.label}` : existing.name}
      />

      <Group>
        <GroupBody className="space-y-4">
          <div className="grid grid-cols-2 gap-3">
            <Field label="Name">
              <input
                data-testid="provider-name-input"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={preset.label}
                className={formInputClass}
              />
            </Field>
            <Field label="ID" hint={isNew ? (idTaken ? undefined : "Stored with chats; can't be changed later.") : undefined} error={idTaken ? "Another provider uses this ID." : undefined}>
              <input
                type="text"
                value={id}
                disabled={!isNew}
                onChange={(e) => setId(e.target.value.toLowerCase().replace(/[^a-z0-9._-]/g, "-"))}
                {...codeInputProps}
                className={cn(formInputClass, "font-mono disabled:opacity-60")}
              />
            </Field>
          </div>

          {preset.needsBaseURL && baseURLField}

          <Field
            label="API Key"
            hint={
              existing?.hasKey && !apiKey ? (
                "Saved in your Keychain. Type a new key to replace it."
              ) : preset.keyURL ? (
                <>
                  Get one at{" "}
                  <a href={preset.keyURL} target="_blank" rel="noreferrer" className="text-accent hover:underline">
                    {new URL(preset.keyURL).host}
                  </a>
                </>
              ) : undefined
            }
          >
            <div className="relative">
              <input
                data-testid="provider-key-input"
                type={showKey ? "text" : "password"}
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder={existing?.hasKey ? "••••••••••••" : preset.keyHint}
                autoComplete="off"
                {...codeInputProps}
                className={cn(formInputClass, "pr-8 font-mono")}
              />
              <button
                type="button"
                aria-label={showKey ? "Hide key" : "Show key"}
                onClick={() => setShowKey((v) => !v)}
                className="absolute right-1.5 top-1/2 flex h-6 w-6 -translate-y-1/2 cursor-default items-center justify-center rounded-[5px] text-fg-3 hover:text-fg"
              >
                {showKey ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
              </button>
            </div>
          </Field>

          {!preset.needsBaseURL &&
            (advanced ? (
              baseURLField
            ) : (
              <button type="button" onClick={() => setAdvanced(true)} className="cursor-default text-[12px] font-medium text-accent hover:underline">
                Custom Base URL…
              </button>
            ))}
        </GroupBody>
      </Group>

      <div className="flex items-center gap-2">
        <Button variant="secondary" size="sm" disabled={!canSave || check.state === "checking"} onClick={() => void handleVerify()}>
          Verify
        </Button>
        <CheckResult check={check} />
        <div className="ml-auto flex gap-2">
          {!isNew && (
            <Button variant="ghost" size="sm" onClick={() => setSettingsTab("models")}>
              Manage Models
            </Button>
          )}
          <Button variant="ghost" size="sm" onClick={onDone}>
            Cancel
          </Button>
          <Button data-testid="provider-save-btn" variant="primary" size="sm" disabled={!canSave} onClick={() => void handleSave()}>
            {saving ? "Saving…" : isNew ? "Add Provider" : "Save"}
          </Button>
        </div>
      </div>
    </div>
  );
}

function CheckResult({ check }: { check: Check }) {
  if (check.state === "checking") return <span className="text-shimmer text-[12px] font-medium">Checking…</span>;
  if (check.state === "ok")
    return (
      <span className="flex items-center gap-1 text-[12px] font-medium text-success">
        <CheckCircle2 className="h-3.5 w-3.5" />
        Connected
      </span>
    );
  if (check.state === "error")
    return (
      <span className="flex min-w-0 items-center gap-1 text-[12px] text-danger" title={check.message}>
        <XCircle className="h-3.5 w-3.5 shrink-0" />
        <span className="truncate">{check.message}</span>
      </span>
    );
  return null;
}

export function Field({
  label,
  hint,
  error,
  children,
}: {
  label: string;
  hint?: ReactNode;
  error?: string;
  children: ReactNode;
}) {
  return (
    <label className="block min-w-0 space-y-1 text-[12.5px]">
      <span className="font-medium text-fg-2">{label}</span>
      {children}
      {error ? <span className="block text-[11.5px] text-danger">{error}</span> : hint && <span className="block text-[11.5px] text-fg-3">{hint}</span>}
    </label>
  );
}
