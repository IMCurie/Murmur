import { Command } from "cmdk";
import { Check, ChevronDown, Search, Settings2 } from "lucide-react";
import { useState } from "react";
import type { ModelInfo } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { modelLabel } from "../../ui/format";
import { Popover, PopoverPopup } from "../../ui/Popover";
import { ModelIcon, ProviderIcon } from "../../ui/ProviderIcon";
import { termFilter } from "../../ui/cmdkFilter";
import { useLastKnown } from "../../ui/lastKnown";
import { Caps } from "../settings/ModelsTab";
import { modelKey, pushRecentModel, readRecentModels } from "./recentModels";

const groupClass =
  "[&_[cmdk-group-heading]]:flex [&_[cmdk-group-heading]]:items-center [&_[cmdk-group-heading]]:gap-1.5 [&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:pb-1 [&_[cmdk-group-heading]]:pt-2 [&_[cmdk-group-heading]]:text-[11.5px] [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-fg-3";

const itemClass =
  "flex h-8 cursor-default select-none items-center gap-2 rounded-[7px] px-2 text-[13px] outline-none data-[selected=true]:bg-hover";

/** The header's model menu: searchable, grouped by provider with logos, with recently used models first. */
export function ModelPicker({ onManageModels }: { onManageModels: () => void }) {
  const loaded = useSettingsStore((s) => s.loaded);
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const selectedModel = useSettingsStore((s) => s.selectedModel);
  const setSelectedModel = useSettingsStore((s) => s.setSelectedModel);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [recent, setRecent] = useState(readRecentModels);

  const groups = providers
    .map((p) => ({ provider: p, models: (modelsByProvider[p.id] ?? []).filter((m) => m.enabled) }))
    .filter((g) => g.models.length > 0);
  const all: ModelInfo[] = groups.flatMap((g) => g.models);
  const byKey = new Map(all.map((m) => [modelKey(m.ref), m]));
  const kindOf = (providerId: string) => providers.find((p) => p.id === providerId)?.kind;
  const providerName = (providerId: string) => providers.find((p) => p.id === providerId)?.name ?? providerId;

  const current = byKey.get(modelKey(selectedModel));
  // The provider is named only when another provider serves a model of the same name.
  const ambiguous = current ? all.some((m) => m !== current && modelLabel(m) === modelLabel(current)) : false;
  // Before the models arrive the button shows last visit's model and icon,
  // so it doesn't grow and rearrange when they come.
  const shown = useLastKnown(
    "modelPicker",
    current
      ? { label: modelLabel(current), modelId: current.ref.model, kind: kindOf(current.ref.provider), provider: ambiguous ? providerName(current.ref.provider) : "" }
      : null,
    loaded,
  );
  const label = shown?.label ?? (loaded ? (all.length ? "Choose a model" : "No models") : "");
  const recentModels = recent.map((r) => byKey.get(modelKey(r))).filter((m): m is ModelInfo => Boolean(m));

  const choose = (m: ModelInfo) => {
    setSelectedModel(m.ref);
    setRecent(pushRecentModel(m.ref));
    setOpen(false);
  };

  const row = (m: ModelInfo, prefix: string) => {
    const key = modelKey(m.ref);
    return (
      <Command.Item
        key={`${prefix}${key}`}
        value={`${prefix}${key}`}
        keywords={[modelLabel(m), m.ref.model, providerName(m.ref.provider)]}
        onSelect={() => choose(m)}
        className={itemClass}
        data-testid={`model-option-${m.ref.model}`}
      >
        <ModelIcon modelId={m.ref.model} providerKind={kindOf(m.ref.provider)} className="h-4 w-4" />
        <span className="min-w-0 flex-1 truncate" title={`${modelLabel(m)}\n${m.ref.model}`}>
          {modelLabel(m)}
        </span>
        <Caps caps={m.caps} />
        <Check className={key === modelKey(selectedModel) ? "h-3.5 w-3.5 shrink-0 text-accent-text" : "invisible h-3.5 w-3.5 shrink-0"} />
      </Command.Item>
    );
  };

  return (
    <Popover.Root
      open={open}
      onOpenChange={(o) => {
        setOpen(o);
        if (!o) setQuery("");
      }}
    >
      <Popover.Trigger
        data-testid="model-selector"
        aria-label="Select model"
        className="macos-no-drag focus-ring group flex h-8 min-w-0 max-w-[300px] cursor-default items-center gap-2 rounded-[8px] px-2 text-left transition-colors hover:bg-hover data-[popup-open]:bg-pressed"
      >
        {shown && <ModelIcon modelId={shown.modelId} providerKind={shown.kind} className="h-4 w-4" />}
        <span className="truncate text-[13px] font-semibold tracking-[-0.01em] text-fg">
          {label}
          {shown?.provider && <span className="ml-1.5 font-normal text-fg-3">{shown.provider}</span>}
        </span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-fg-3" />
      </Popover.Trigger>
      <PopoverPopup className="w-[360px] overflow-hidden p-0">
        <Command label="Models" loop filter={termFilter}>
          <div className="flex items-center gap-2 border-b border-line px-3">
            <Search className="h-3.5 w-3.5 shrink-0 text-fg-3" />
            <Command.Input
              autoFocus
              value={query}
              onValueChange={setQuery}
              placeholder="Search models"
              data-testid="model-search"
              className="h-10 w-full bg-transparent text-[13px] text-fg outline-none placeholder:text-fg-3"
            />
          </div>
          <Command.List className="max-h-[360px] overflow-y-auto p-1.5">
            <Command.Empty className="px-3 py-6 text-center text-[12.5px] text-fg-3">
              {all.length === 0 ? "No models are enabled yet." : `No models match “${query.trim()}”`}
            </Command.Empty>
            {!query && recentModels.length > 0 && (
              <Command.Group heading="Recent" className={groupClass}>
                {recentModels.map((m) => row(m, "recent:"))}
              </Command.Group>
            )}
            {groups.map(({ provider, models }) => (
              <Command.Group
                key={provider.id}
                heading={
                  <>
                    <ProviderIcon kind={provider.kind} className="h-3 w-3" />
                    {provider.name}
                  </>
                }
                className={groupClass}
              >
                {models.map((m) => row(m, ""))}
              </Command.Group>
            ))}
          </Command.List>
          <div className="border-t border-line p-1.5">
            <button
              type="button"
              onClick={() => {
                setOpen(false);
                onManageModels();
              }}
              className="flex h-8 w-full cursor-default items-center gap-2 rounded-[7px] px-2 text-[13px] text-fg-2 hover:bg-hover hover:text-fg"
            >
              <Settings2 className="h-4 w-4" />
              {all.length === 0 ? "Add a Provider…" : "Manage Models…"}
            </button>
          </div>
        </Command>
      </PopoverPopup>
    </Popover.Root>
  );
}
