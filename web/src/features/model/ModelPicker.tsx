import { ChevronDown } from "lucide-react";
import { useEffect } from "react";
import type { ModelInfo, ModelRef } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { modelLabel } from "../../ui/format";
import { Menu, MenuGroupLabel, MenuPopup, MenuRadioItem, MenuSeparator, menuItemClass } from "../../ui/Menu";

const encode = (ref?: ModelRef | null) => (ref ? `${ref.provider}::${ref.model}` : "");
const decode = (val: string): ModelRef | null => {
  const idx = val.indexOf("::");
  return idx === -1 ? null : { provider: val.slice(0, idx), model: val.slice(idx + 2) };
};

const LAST_LABEL_KEY = "murmur.lastModelLabel";

export function ModelPicker({ onOpenSettings }: { onOpenSettings: () => void }) {
  const loaded = useSettingsStore((s) => s.loaded);
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const selectedModel = useSettingsStore((s) => s.selectedModel);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);

  const groups = Object.entries(modelsByProvider)
    .map(([providerId, models]) => ({
      providerId,
      name: providers.find((p) => p.id === providerId)?.name ?? providerId,
      models: models.filter((m) => m.enabled),
    }))
    .filter((g) => g.models.length > 0);

  const all: ModelInfo[] = groups.flatMap((g) => g.models);
  const current = all.find((m) => encode(m.ref) === encode(selectedModel));
  const currentLabel = current ? modelLabel(current) : null;
  useEffect(() => {
    if (currentLabel) localStorage.setItem(LAST_LABEL_KEY, currentLabel);
  }, [currentLabel]);
  const label =
    currentLabel ?? (loaded ? (all.length ? "Choose a model" : "No models") : (localStorage.getItem(LAST_LABEL_KEY) ?? ""));

  return (
    <Menu.Root>
      <Menu.Trigger
        data-testid="model-selector"
        aria-label="Select model"
        className="macos-no-drag focus-ring group flex h-7 min-w-0 max-w-[280px] cursor-default items-center gap-1 rounded-[7px] px-2 text-[13px] font-semibold tracking-[-0.01em] text-fg transition-colors hover:bg-hover data-[popup-open]:bg-pressed"
      >
        <span className="truncate">{label}</span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-fg-3" />
      </Menu.Trigger>
      <MenuPopup className="max-h-[420px] min-w-[260px] overflow-y-auto">
        {all.length === 0 ? (
          <Menu.Item className={menuItemClass} onClick={onOpenSettings}>
            Add Provider…
          </Menu.Item>
        ) : (
          <Menu.RadioGroup value={encode(selectedModel)} onValueChange={(v) => setSelectedModel(decode(String(v)))}>
            {groups.map((g, i) => (
              <Menu.Group key={g.providerId}>
                {i > 0 && <MenuSeparator />}
                <MenuGroupLabel>{g.name}</MenuGroupLabel>
                {g.models.map((m) => (
                  <MenuRadioItem key={encode(m.ref)} value={encode(m.ref)}>
                    <span className="truncate">{modelLabel(m)}</span>
                  </MenuRadioItem>
                ))}
              </Menu.Group>
            ))}
          </Menu.RadioGroup>
        )}
      </MenuPopup>
    </Menu.Root>
  );
}
