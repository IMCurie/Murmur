import { RefreshCw } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { useSettingsStore } from "../../stores/settingsStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { SettingsHeader } from "../../ui/Settings";
import { Switch } from "../../ui/Switch";
import { count, modelLabel } from "../../ui/format";

export function ModelsTab() {
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const setModelEnabled = useSettingsStore((s) => s.setModelEnabled);
  const loaded = useSettingsStore((s) => s.loaded);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);
  const [refreshingId, setRefreshingId] = useState<string | null>(null);

  const handleRefresh = async (providerId: string) => {
    setRefreshingId(providerId);
    try {
      const list = await refreshModels(providerId, true);
      toast.success(`Loaded ${count(list.length, "model", "models")} for ${providerId}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to refresh models");
    } finally {
      setRefreshingId(null);
    }
  };

  return (
    <div data-testid="settings-panel-models">
      <SettingsHeader title="Models" />

      {!loaded ? null : providers.length === 0 ? (
        <div className="flex flex-col items-center gap-3 rounded-[10px] bg-raised p-6 text-[12.5px] text-fg-3 shadow-raised dark:bg-white/[0.04]">
          No providers
          <Button variant="secondary" size="sm" onClick={() => setSettingsTab("providers")}>
            Add Provider
          </Button>
        </div>
      ) : (
        <div className="space-y-4">
          {providers.map((provider) => {
            const models = modelsByProvider[provider.id] ?? [];
            return (
              <div
                key={provider.id}
                className="overflow-hidden rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04]"
              >
                <div className="flex items-center justify-between border-b border-line px-3.5 py-2.5">
                  <div className="min-w-0 truncate text-[12.5px] font-semibold text-fg">{provider.name}</div>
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
                  <div className="p-4 text-center text-[12.5px] text-fg-3">
                    No models
                  </div>
                ) : (
                  <div className="divide-y divide-[var(--border-subtle)]">
                    {models.map((m) => (
                      <div key={m.ref.model} className="flex min-h-[40px] items-center justify-between gap-3 px-3.5 py-1.5">
                        <span title={modelLabel(m)} className="min-w-0 truncate text-[12.5px] font-medium text-fg">
                          {modelLabel(m)}
                        </span>

                        <Switch
                          checked={m.enabled}
                          aria-label={`Enable ${modelLabel(m)}`}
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
