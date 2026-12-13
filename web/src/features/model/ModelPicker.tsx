import { ChevronDown } from "lucide-react";
import type { ModelInfo, ModelRef } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { Menu, MenuGroupLabel, MenuPopup, MenuRadioItem, MenuSeparator } from "../../ui/Menu";

const encode = (ref?: ModelRef | null) => (ref ? `${ref.provider}::${ref.model}` : "");
const decode = (val: string): ModelRef | null => {
  const idx = val.indexOf("::");
  return idx === -1 ? null : { provider: val.slice(0, idx), model: val.slice(idx + 2) };
};

export function ModelPicker() {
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

  return (
    <Menu.Root>
      <Menu.Trigger
        data-testid="model-selector"
        aria-label="Select model"
        className="macos-no-drag focus-ring group flex h-7 max-w-[280px] cursor-default items-center gap-1 rounded-[7px] px-2 text-[13px] font-semibold tracking-[-0.01em] text-fg transition-colors hover:bg-hover data-[popup-open]:bg-pressed"
      >
        <span className="truncate">{current?.displayName ?? (all.length ? "Choose a model" : "No models")}</span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-fg-3 transition-transform duration-150 group-data-[popup-open]:rotate-180" />
      </Menu.Trigger>
      <MenuPopup className="max-h-[420px] min-w-[260px] overflow-y-auto">
        {all.length === 0 ? (
          <div className="px-2 py-3 text-[12px] text-fg-3">Add a provider in Settings to choose a model.</div>
        ) : (
          <Menu.RadioGroup value={encode(selectedModel)} onValueChange={(v) => setSelectedModel(decode(String(v)))}>
            {groups.map((g, i) => (
              <Menu.Group key={g.providerId}>
                {i > 0 && <MenuSeparator />}
                <MenuGroupLabel>{g.name}</MenuGroupLabel>
                {g.models.map((m) => (
                  <MenuRadioItem key={encode(m.ref)} value={encode(m.ref)}>
                    <span className="truncate">{m.displayName}</span>
                    {m.caps.reasoning && <span className="ml-auto pl-4 text-[11.5px] text-fg-3">Thinking</span>}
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
