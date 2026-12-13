import { CheckCircle2, KeyRound, Plus, ShieldCheck, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import type { ProviderKind } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";

const PROVIDER_KINDS: Array<{ kind: ProviderKind; label: string; defaultBaseURL?: string; requiresKey: boolean }> = [
  { kind: "anthropic", label: "Anthropic", requiresKey: true },
  { kind: "openai", label: "OpenAI", requiresKey: true },
  { kind: "google", label: "Google Gemini", requiresKey: true },
  { kind: "deepseek", label: "DeepSeek", requiresKey: true },
  { kind: "openrouter", label: "OpenRouter", requiresKey: true },
  { kind: "ollama", label: "Ollama (Local)", defaultBaseURL: "http://localhost:11434/v1", requiresKey: false },
  { kind: "openai-compatible", label: "OpenAI Compatible", requiresKey: true },
];

export function ProvidersTab() {
  const providers = useSettingsStore((s) => s.providers);
  const saveProvider = useSettingsStore((s) => s.saveProvider);
  const deleteProvider = useSettingsStore((s) => s.deleteProvider);
  const validateProvider = useSettingsStore((s) => s.validateProvider);

  const [editingId, setEditingId] = useState<string | null>(null);
  const [id, setId] = useState("anthropic");
  const [kind, setKind] = useState<ProviderKind>("anthropic");
  const [name, setName] = useState("Anthropic");
  const [baseURL, setBaseURL] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [saving, setSaving] = useState(false);
  const [validatingId, setValidatingId] = useState<string | null>(null);

  const resetForm = (nextKind: ProviderKind = "anthropic") => {
    const preset = PROVIDER_KINDS.find((p) => p.kind === nextKind) ?? PROVIDER_KINDS[0]!;
    setEditingId(null);
    setKind(preset.kind);
    setId(preset.kind);
    setName(preset.label);
    setBaseURL(preset.defaultBaseURL ?? "");
    setApiKey("");
  };

  const handleSave = async () => {
    if (!id.trim() || !name.trim()) {
      toast.error("Provider ID and name are required.");
      return;
    }
    setSaving(true);
    try {
      await saveProvider({
        id: id.trim(),
        kind,
        name: name.trim(),
        baseURL: baseURL.trim() || undefined,
        ...(apiKey.trim() ? { apiKey: apiKey.trim() } : {}),
      });
      toast.success(`Saved provider "${name.trim()}"`);
      setApiKey("");
      setEditingId(null);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to save provider");
    } finally {
      setSaving(false);
    }
  };

  const handleValidate = async (providerId: string) => {
    setValidatingId(providerId);
    try {
      await validateProvider(providerId);
      toast.success(`Provider "${providerId}" connectivity verified.`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Validation failed");
    } finally {
      setValidatingId(null);
    }
  };

  const handleDelete = async (providerId: string) => {
    try {
      await deleteProvider(providerId);
      toast.success(`Deleted provider "${providerId}"`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Delete failed");
    }
  };

  return (
    <div data-testid="settings-panel-providers" className="space-y-5">
      <div>
        <h2 className="text-base font-semibold text-[var(--text-primary)]">Providers</h2>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          Configure model providers. API keys are stored in macOS Keychain and never sent back to the UI.
        </p>
      </div>

      <div className="space-y-2">
        {providers.map((p) => (
          <div
            key={p.id}
            data-testid={`provider-row-${p.id}`}
            className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/60 p-3"
          >
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="text-xs font-semibold text-[var(--text-primary)]">{p.name}</span>
                <Badge tone="neutral">{p.kind}</Badge>
                {p.hasKey ? (
                  <Badge tone="success">
                    <KeyRound className="h-2.5 w-2.5" />
                    Key configured
                  </Badge>
                ) : (
                  <Badge tone="warning">No key</Badge>
                )}
              </div>
              <div className="mt-0.5 truncate font-mono text-[11px] text-[var(--text-muted)]">
                ID: {p.id}
                {p.baseURL ? ` · ${p.baseURL}` : ""}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              <Button
                variant="secondary"
                size="xs"
                disabled={validatingId === p.id}
                onClick={() => void handleValidate(p.id)}
              >
                <ShieldCheck className="h-3 w-3" />
                {validatingId === p.id ? "Checking…" : "Validate"}
              </Button>
              <Button
                variant="ghost"
                size="xs"
                onClick={() => {
                  setEditingId(p.id);
                  setId(p.id);
                  setKind(p.kind);
                  setName(p.name);
                  setBaseURL(p.baseURL ?? "");
                  setApiKey("");
                }}
              >
                Edit
              </Button>
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Delete provider ${p.name}`}
                onClick={() => void handleDelete(p.id)}
                className="text-red-500 hover:bg-red-500/10 hover:text-red-500"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          </div>
        ))}
      </div>

      <div className="space-y-3 rounded-xl border border-[var(--border-strong)] bg-[var(--surface-main)] p-4">
        <div className="flex items-center justify-between">
          <h3 className="text-xs font-semibold text-[var(--text-primary)]">
            {editingId ? `Edit Provider (${editingId})` : "Add Provider"}
          </h3>
          {editingId && (
            <Button variant="ghost" size="xs" onClick={() => resetForm()}>
              New Provider
            </Button>
          )}
        </div>

        <div className="grid grid-cols-2 gap-3">
          <label className="space-y-1 text-xs">
            <span className="text-[var(--text-secondary)]">Kind</span>
            <select
              value={kind}
              onChange={(e) => {
                const next = e.target.value as ProviderKind;
                setKind(next);
                if (!editingId) {
                  const preset = PROVIDER_KINDS.find((p) => p.kind === next);
                  if (preset) {
                    setId(preset.kind);
                    setName(preset.label);
                    setBaseURL(preset.defaultBaseURL ?? "");
                  }
                }
              }}
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2 text-xs text-[var(--text-primary)]"
            >
              {PROVIDER_KINDS.map((item) => (
                <option key={item.kind} value={item.kind}>
                  {item.label}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1 text-xs">
            <span className="text-[var(--text-secondary)]">Provider ID</span>
            <input
              type="text"
              value={id}
              disabled={Boolean(editingId)}
              onChange={(e) => setId(e.target.value)}
              placeholder="e.g. anthropic"
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 text-xs text-[var(--text-primary)] disabled:opacity-60"
            />
          </label>

          <label className="space-y-1 text-xs">
            <span className="text-[var(--text-secondary)]">Display Name</span>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Anthropic"
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 text-xs text-[var(--text-primary)]"
            />
          </label>

          <label className="space-y-1 text-xs">
            <span className="text-[var(--text-secondary)]">Base URL (optional)</span>
            <input
              type="text"
              value={baseURL}
              onChange={(e) => setBaseURL(e.target.value)}
              placeholder="https://api.example.com/v1"
              className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 text-xs text-[var(--text-primary)]"
            />
          </label>
        </div>

        <label className="block space-y-1 text-xs">
          <span className="text-[var(--text-secondary)]">
            API Key {editingId ? "(leave blank to keep existing key)" : ""}
          </span>
          <input
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="sk-…"
            autoComplete="off"
            className="h-8 w-full rounded-lg border border-[var(--border-strong)] bg-[var(--surface-elevated)] px-2.5 font-mono text-xs text-[var(--text-primary)]"
          />
        </label>

        <div className="flex justify-end">
          <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
            {editingId ? <CheckCircle2 className="h-3.5 w-3.5" /> : <Plus className="h-3.5 w-3.5" />}
            {saving ? "Saving…" : editingId ? "Save Changes" : "Add Provider"}
          </Button>
        </div>
      </div>
    </div>
  );
}
