import { Brain, ChevronRight, Eye, Globe, RefreshCw, Wrench } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { toast } from "sonner";
import type { ModelInfo, ProviderDTO } from "../../bridge/mygo";
import { useSettingsStore } from "../../stores/settingsStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { SearchField, Segmented } from "../../ui/Controls";
import { compactNumber, count, modelLabel } from "../../ui/format";
import { Menu, menuItemClass } from "../../ui/Menu";
import { ModelIcon, ProviderIcon, VendorIcon } from "../../ui/ProviderIcon";
import { RowMenu, SettingsHeader } from "../../ui/Settings";
import { Switch } from "../../ui/Switch";
import { modelVendor, VENDOR_LABEL, type Vendor } from "../../ui/vendor";

/** Providers with more models than this start collapsed. */
const COLLAPSE_OVER = 30;
const OPEN_KEY = "murmur.models.open";

type Filter = "all" | "enabled";

/** Every whitespace-separated term must appear in the name or id. */
export function matchesModel(m: ModelInfo, query: string): boolean {
  const terms = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (terms.length === 0) return true;
  const hay = `${modelLabel(m)} ${m.ref.model}`.toLowerCase();
  return terms.every((t) => hay.includes(t));
}

/** Disclosure state that survives reopening Settings. Keys are explicit open/closed choices. */
function useDisclosure() {
  const [state, setState] = useState<Record<string, boolean>>(() => {
    try {
      return JSON.parse(localStorage.getItem(OPEN_KEY) ?? "{}") as Record<string, boolean>;
    } catch {
      return {};
    }
  });
  useEffect(() => {
    localStorage.setItem(OPEN_KEY, JSON.stringify(state));
  }, [state]);
  const isOpen = (key: string, fallback: boolean) => state[key] ?? fallback;
  const toggle = (key: string, fallback: boolean) => setState((s) => ({ ...s, [key]: !(s[key] ?? fallback) }));
  return { isOpen, toggle };
}

export function ModelsTab() {
  const providers = useSettingsStore((s) => s.providers);
  const modelsByProvider = useSettingsStore((s) => s.modelsByProvider);
  const loaded = useSettingsStore((s) => s.loaded);
  const setSettingsTab = useUIStore((s) => s.setSettingsTab);
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const searchRef = useRef<HTMLInputElement>(null);
  const disclosure = useDisclosure();

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const typing = target?.closest("input, textarea, select, [contenteditable=true]");
      if ((e.key === "/" && !typing) || (e.key === "f" && e.metaKey)) {
        e.preventDefault();
        searchRef.current?.focus();
        searchRef.current?.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const sections = useMemo(
    () =>
      providers.map((provider) => {
        const all = modelsByProvider[provider.id] ?? [];
        const shown = all.filter((m) => (filter === "all" || m.enabled) && matchesModel(m, query));
        return { provider, all, shown };
      }),
    [providers, modelsByProvider, filter, query],
  );
  const searching = query.trim() !== "" || filter === "enabled";
  const totalShown = sections.reduce((n, s) => n + s.shown.length, 0);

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
        <>
          <div className="sticky -top-4 z-10 -mx-2 mb-4 flex items-center gap-2 bg-elevated/90 px-2 py-2 backdrop-blur-md">
            <SearchField
              ref={searchRef}
              value={query}
              onChange={setQuery}
              placeholder="Search models"
              data-testid="models-search"
              className="flex-1"
            />
            <Segmented<Filter>
              aria-label="Show"
              value={filter}
              onChange={setFilter}
              options={[
                { value: "all", label: "All" },
                { value: "enabled", label: "Enabled" },
              ]}
            />
          </div>

          {searching && totalShown === 0 ? (
            <div className="px-4 py-10 text-center text-[12.5px] text-fg-3">
              {query.trim() ? <>No models match “{query.trim()}”</> : "No enabled models"}
            </div>
          ) : (
            <div className="space-y-3">
              {sections.map(({ provider, all, shown }) =>
                searching && shown.length === 0 ? null : (
                  <ProviderSection
                    key={provider.id}
                    provider={provider}
                    all={all}
                    shown={shown}
                    forceOpen={searching}
                    disclosure={disclosure}
                  />
                ),
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}

function ProviderSection({
  provider,
  all,
  shown,
  forceOpen,
  disclosure,
}: {
  provider: ProviderDTO;
  all: ModelInfo[];
  shown: ModelInfo[];
  forceOpen: boolean;
  disclosure: ReturnType<typeof useDisclosure>;
}) {
  const refreshModels = useSettingsStore((s) => s.refreshModels);
  const setModelsEnabled = useSettingsStore((s) => s.setModelsEnabled);
  const [refreshing, setRefreshing] = useState(false);
  const enabledCount = all.filter((m) => m.enabled).length;
  const big = all.length > COLLAPSE_OVER;
  const open = forceOpen || disclosure.isOpen(provider.id, !big);

  const vendors = useMemo(() => {
    const groups = new Map<Vendor, ModelInfo[]>();
    for (const m of shown) {
      const v = modelVendor(m.ref.model, provider.kind);
      groups.set(v, [...(groups.get(v) ?? []), m]);
    }
    return [...groups.entries()].sort(([a], [b]) => VENDOR_LABEL[a].localeCompare(VENDOR_LABEL[b]));
  }, [shown, provider.kind]);

  const handleRefresh = async () => {
    setRefreshing(true);
    try {
      const list = await refreshModels(provider.id, true);
      toast.success(`Loaded ${count(list.length, "model", "models")} from ${provider.name}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to refresh models");
    } finally {
      setRefreshing(false);
    }
  };

  const bulk = (models: ModelInfo[], enabled: boolean) => {
    const ids = models.filter((m) => m.enabled !== enabled).map((m) => m.ref.model);
    void setModelsEnabled(provider.id, ids, enabled).catch((err) =>
      toast.error(err instanceof Error ? err.message : "Failed to update models"),
    );
  };

  return (
    <section
      data-testid={`models-provider-${provider.id}`}
      className="overflow-hidden rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04]"
    >
      <div className="flex h-[44px] items-center gap-1 pr-2">
        <button
          type="button"
          aria-expanded={open}
          disabled={forceOpen}
          onClick={() => disclosure.toggle(provider.id, !big)}
          className="flex h-full min-w-0 flex-1 cursor-default items-center gap-2.5 pl-3 text-left"
        >
          <Chevron open={open} hidden={forceOpen} />
          <ProviderIcon kind={provider.kind} className="h-[18px] w-[18px]" />
          <span className="truncate text-[13px] font-semibold text-fg">{provider.name}</span>
          <span className="tabular shrink-0 text-[11.5px] text-fg-3">
            {all.length === 0 ? "No models" : forceOpen ? `${shown.length} of ${all.length}` : `${enabledCount} of ${all.length} enabled`}
          </span>
        </button>
        <Button
          variant="ghost"
          size="icon"
          title="Refresh from provider"
          aria-label={`Refresh ${provider.name} models`}
          disabled={refreshing}
          onClick={() => void handleRefresh()}
        >
          <RefreshCw className={cn(refreshing && "animate-spin motion-reduce:animate-none")} />
        </Button>
        {shown.length > 0 && (
          <RowMenu label={`More actions for ${provider.name}`}>
            <Menu.Item className={menuItemClass} onClick={() => bulk(shown, true)}>
              {forceOpen ? `Enable ${count(shown.length, "Match", "Matches")}` : "Enable All"}
            </Menu.Item>
            <Menu.Item className={menuItemClass} onClick={() => bulk(shown, false)}>
              {forceOpen ? `Disable ${count(shown.length, "Match", "Matches")}` : "Disable All"}
            </Menu.Item>
          </RowMenu>
        )}
      </div>

      {open &&
        (all.length === 0 ? (
          <div className="border-t border-line px-4 py-5 text-center text-[12.5px] text-fg-3">
            No models yet.{" "}
            <button type="button" className="cursor-default text-accent hover:underline" onClick={() => void handleRefresh()}>
              Fetch from {provider.name}
            </button>
          </div>
        ) : vendors.length >= 2 ? (
          vendors.map(([vendor, models]) => (
            <VendorGroup
              key={vendor}
              id={`${provider.id}/${vendor}`}
              vendor={vendor}
              models={models}
              providerKind={provider.kind}
              forceOpen={forceOpen}
              defaultOpen={!big || models.some((m) => m.enabled)}
              disclosure={disclosure}
              onBulk={bulk}
            />
          ))
        ) : (
          <ModelRows models={shown} providerKind={provider.kind} />
        ))}
    </section>
  );
}

function VendorGroup({
  id,
  vendor,
  models,
  providerKind,
  forceOpen,
  defaultOpen,
  disclosure,
  onBulk,
}: {
  id: string;
  vendor: Vendor;
  models: ModelInfo[];
  providerKind: string;
  forceOpen: boolean;
  defaultOpen: boolean;
  disclosure: ReturnType<typeof useDisclosure>;
  onBulk: (models: ModelInfo[], enabled: boolean) => void;
}) {
  const open = forceOpen || disclosure.isOpen(id, defaultOpen);
  const enabled = models.filter((m) => m.enabled).length;
  const allOn = enabled === models.length;
  return (
    <div className="border-t border-line">
      <div className="group/vendor flex h-[34px] items-center gap-2 bg-[color-mix(in_srgb,var(--text-primary)_2.5%,transparent)] pr-3">
        <button
          type="button"
          aria-expanded={open}
          disabled={forceOpen}
          onClick={() => disclosure.toggle(id, defaultOpen)}
          className="flex h-full min-w-0 flex-1 cursor-default items-center gap-2 pl-6 text-left"
        >
          <Chevron open={open} hidden={forceOpen} />
          <VendorIcon vendor={vendor} className="h-[14px] w-[14px]" />
          <span className="truncate text-[12px] font-semibold text-fg-2">{VENDOR_LABEL[vendor]}</span>
          <span className="tabular text-[11px] text-fg-3">
            {enabled}/{models.length}
          </span>
        </button>
        <button
          type="button"
          onClick={() => onBulk(models, !allOn)}
          className="cursor-default text-[11.5px] font-medium text-accent opacity-0 transition-opacity hover:underline focus-visible:opacity-100 group-hover/vendor:opacity-100"
        >
          {allOn ? "Disable All" : "Enable All"}
        </button>
      </div>
      {open && <ModelRows models={models} providerKind={providerKind} indent />}
    </div>
  );
}

function ModelRows({ models, providerKind, indent }: { models: ModelInfo[]; providerKind: string; indent?: boolean }) {
  const setModelEnabled = useSettingsStore((s) => s.setModelEnabled);
  return (
    <div className="divide-y divide-[var(--border-subtle)] border-t border-line">
      {models.map((m) => {
        const label = modelLabel(m);
        return (
          <div
            key={m.ref.model}
            data-testid={`model-row-${m.ref.model}`}
            className={cn("flex min-h-[38px] items-center gap-2.5 py-1.5 pr-3.5", indent ? "pl-[46px]" : "pl-3.5")}
          >
            <ModelIcon modelId={m.ref.model} providerKind={providerKind} className="h-[15px] w-[15px]" />
            <div className="min-w-0 flex-1" title={label === m.ref.model ? label : `${label}\n${m.ref.model}`}>
              <div className="flex min-w-0 items-center gap-1.5">
                <span className="truncate text-[12.5px] font-medium text-fg">{label}</span>
                <Caps caps={m.caps} />
              </div>
            </div>
            {m.contextWindow > 0 && (
              <span className="tabular shrink-0 text-[11px] text-fg-3" title={`${m.contextWindow.toLocaleString()} token context`}>
                {compactNumber(m.contextWindow)}
              </span>
            )}
            <Switch
              checked={m.enabled}
              aria-label={`Enable ${label}`}
              onCheckedChange={(checked) => {
                void setModelEnabled(m.ref.provider, m.ref.model, checked).catch((err) => {
                  toast.error(err instanceof Error ? err.message : "Failed to update model");
                });
              }}
            />
          </div>
        );
      })}
    </div>
  );
}

const CAPS: Array<[keyof ModelInfo["caps"], string, ReactNode]> = [
  ["vision", "Vision", <Eye key="v" />],
  ["reasoning", "Reasoning", <Brain key="r" />],
  ["tools", "Tool use", <Wrench key="t" />],
  ["nativeWebSearch", "Web search", <Globe key="w" />],
];

export function Caps({ caps }: { caps: ModelInfo["caps"] }) {
  const on = CAPS.filter(([k]) => caps[k]);
  if (on.length === 0) return null;
  return (
    <span className="flex shrink-0 items-center gap-1 text-fg-3 [&_svg]:h-3 [&_svg]:w-3" aria-label={on.map(([, l]) => l).join(", ")}>
      {on.map(([k, label, icon]) => (
        <span key={k} title={label}>
          {icon}
        </span>
      ))}
    </span>
  );
}

function Chevron({ open, hidden }: { open: boolean; hidden?: boolean }) {
  return (
    <ChevronRight
      aria-hidden
      className={cn(
        "h-3.5 w-3.5 shrink-0 text-fg-3 transition-transform duration-150 motion-reduce:transition-none",
        open && "rotate-90",
        hidden && "invisible",
      )}
    />
  );
}
