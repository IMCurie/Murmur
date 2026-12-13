import { RefreshCw } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { useSettingsStore } from "../../stores/settingsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { Switch } from "../../ui/Switch";

function formatContextWindow(tokens: number): string {
  if (!tokens) return "";
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(1)}M ctx`;
  if (tokens >= 1_000) return `${Math.round(tokens / 1_000)}k ctx`;
  return `${tokens} ctx`;
}

export function ModelsTab() {
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const setModelEnabled = useSettingsStore((s) => s.setModelEnabled);
  const [refreshingId, setRefreshingId] = useState<string | null>(null);

  const handleRefresh = async (providerId: string) => {
    setRefreshingId(providerId);
    try {
      const list = await refreshModels(providerId, true);
      toast.success(`Loaded ${list.length} models for ${providerId}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to refresh models");
    } finally {
      setRefreshingId(null);
    }
  };

  return (
    <div data-testid="settings-panel-models" className="space-y-5">
      <div>
        <h2 className="text-base font-semibold text-[var(--text-primary)]">Models</h2>
        <p className="mt-0.5 text-xs text-[var(--text-secondary)]">
          Enable or hide models per provider and inspect capabilities (Vision, PDF, Reasoning, Tools, Native Search).
        </p>
      </div>

      {providers.length === 0 ? (
        <div className="rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/60 p-6 text-center text-xs text-[var(--text-muted)]">
          Add a provider first to manage its models.
        </div>
      ) : (
        <div className="space-y-4">
          {providers.map((provider) => {
            const models = modelsByProvider[provider.id] ?? [];
            return (
              <div
                key={provider.id}
                className="overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]/45"
              >
                <div className="flex items-center justify-between border-b border-[var(--border-subtle)] px-3.5 py-2.5">
                  <div>
                    <div className="text-xs font-semibold text-[var(--text-primary)]">{provider.name}</div>
                    <div className="text-[11px] text-[var(--text-muted)]">{models.length} models</div>
                  </div>
                  <Button
                    variant="secondary"
                    size="xs"
                    disabled={refreshingId === provider.id}
                    onClick={() => void handleRefresh(provider.id)}
                  >
                    <RefreshCw className={`h-3 w-3 ${refreshingId === provider.id ? "animate-spin" : ""}`} />
                    Refresh
                  </Button>
                </div>

                {models.length === 0 ? (
                  <div className="p-4 text-center text-xs text-[var(--text-muted)]">
                    No models cached. Click Refresh to fetch models.
                  </div>
                ) : (
                  <div className="divide-y divide-[var(--border-subtle)]">
                    {models.map((m) => (
                      <div key={m.ref.model} className="flex items-center justify-between gap-3 px-3.5 py-2.5">
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span className="truncate text-xs font-medium text-[var(--text-primary)]">
                              {m.displayName || m.ref.model}
                            </span>
                            {m.contextWindow > 0 && (
                              <span className="font-mono text-[10.5px] text-[var(--text-muted)]">
                                {formatContextWindow(m.contextWindow)}
                              </span>
                            )}
                          </div>
                          <div className="mt-1 flex flex-wrap items-center gap-1">
                            {m.caps.vision && <Badge tone="neutral">Vision</Badge>}
                            {m.caps.pdf && <Badge tone="neutral">PDF</Badge>}
                            {m.caps.reasoning && <Badge tone="accent">Reasoning</Badge>}
                            {m.caps.tools && <Badge tone="neutral">Tools</Badge>}
                            {m.caps.nativeWebSearch && <Badge tone="success">Native Search</Badge>}
                          </div>
                        </div>

                        <Switch
                          checked={m.enabled}
                          aria-label={`Enable ${m.displayName || m.ref.model}`}
                          onCheckedChange={(checked) => {
                            void setModelEnabled(provider.id, m.ref.model, checked).catch((err) => {
                              toast.error(err instanceof Error ? err.message : "Failed to update model");
                            });
                          }}
                        />
                      </div>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
