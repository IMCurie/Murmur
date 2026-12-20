import { create } from "zustand";
import { api } from "../bridge/client";
import type {
  AppSettings,
  ModelInfo,
  ModelRef,
  ProviderDTO,
  SaveProviderInput,
  UpdateSettingsInput,
} from "../bridge/mygo";

const DEFAULT_APP_SETTINGS: AppSettings = {
  maxSteps: 20,
  runCommandEnabled: true,
  summarizeThinking: true,
  allowedReadPaths: [],
  linkedSkillDirs: [],
};

interface SettingsState {
  providers: ProviderDTO[];
  modelsByProvider: Record<string, ModelInfo[]>;
  settings: AppSettings;
  searchKeyConfigured: Record<string, boolean>;
  selectedModel: ModelRef | null;
  loaded: boolean;
  hydrate: () => Promise<void>;
  /** Fetches the app settings again, when another window saved them. */
  reloadSettings: () => Promise<void>;
  refreshProviders: () => Promise<void>;
  refreshModels: (providerId: string, refreshRemote?: boolean) => Promise<ModelInfo[]>;
  saveProvider: (input: SaveProviderInput) => Promise<ProviderDTO>;
  deleteProvider: (id: string) => Promise<void>;
  validateProvider: (id: string) => Promise<void>;
  setModelEnabled: (providerId: string, modelId: string, enabled: boolean) => Promise<void>;
  setModelsEnabled: (providerId: string, modelIds: string[], enabled: boolean) => Promise<void>;
  updateSettings: (input: UpdateSettingsInput) => Promise<void>;
  setSelectedModel: (ref: ModelRef | null) => void;
  getAllEnabledModels: () => ModelInfo[];
  getModelInfo: (ref: ModelRef | null) => ModelInfo | undefined;
}

function modelRefEqual(a?: ModelRef | null, b?: ModelRef | null): boolean {
  return !!a && !!b && a.provider === b.provider && a.model === b.model;
}

/** Flips models' enabled flags locally and keeps the selected model valid. */
function applyEnabled(
  state: Pick<SettingsState, "modelsByProvider" | "selectedModel">,
  providerId: string,
  modelIds: Set<string>,
  enabled: boolean,
): Pick<SettingsState, "modelsByProvider" | "selectedModel"> {
  const list = (state.modelsByProvider[providerId] ?? []).map((m) =>
    modelIds.has(m.ref.model) ? { ...m, enabled } : m,
  );
  const nextMap = { ...state.modelsByProvider, [providerId]: list };
  const allEnabled = Object.values(nextMap).flat().filter((m) => m.enabled);
  let nextSelected = state.selectedModel;
  if (!enabled && nextSelected?.provider === providerId && modelIds.has(nextSelected.model)) {
    nextSelected = allEnabled[0]?.ref ?? null;
  } else if (!nextSelected && enabled) {
    nextSelected = allEnabled[0]?.ref ?? null;
  }
  return { modelsByProvider: nextMap, selectedModel: nextSelected };
}

export const useSettingsStore = create<SettingsState>((set, get) => ({
  providers: [],
  modelsByProvider: {},
  settings: DEFAULT_APP_SETTINGS,
  searchKeyConfigured: {},
  selectedModel: null,
  loaded: false,

  hydrate: async () => {
    try {
      const [settingsRes, providers] = await Promise.all([
        api.settings.get(),
        api.providers.list(),
      ]);

      const modelsEntries = await Promise.all(
        (providers ?? []).map(async (p) => {
          try {
            const models = await api.providers.listModels(p.id, false);
            return [p.id, models ?? []] as const;
          } catch {
            return [p.id, [] as ModelInfo[]] as const;
          }
        }),
      );

      const modelsByProvider: Record<string, ModelInfo[]> = {};
      for (const [id, list] of modelsEntries) {
        modelsByProvider[id] = list;
      }

      const enabledModels = Object.values(modelsByProvider)
        .flat()
        .filter((m) => m.enabled);

      const currentSelected = get().selectedModel;
      const defaultModel = settingsRes.settings.defaultModel;
      let nextSelected: ModelRef | null = currentSelected;

      if (!nextSelected || !enabledModels.some((m) => modelRefEqual(m.ref, nextSelected))) {
        if (defaultModel && enabledModels.some((m) => modelRefEqual(m.ref, defaultModel))) {
          nextSelected = defaultModel;
        } else {
          nextSelected = enabledModels[0]?.ref ?? defaultModel ?? null;
        }
      }

      set({
        providers: providers ?? [],
        modelsByProvider,
        settings: settingsRes.settings ?? DEFAULT_APP_SETTINGS,
        searchKeyConfigured: settingsRes.searchKeyConfigured ?? {},
        selectedModel: nextSelected,
        loaded: true,
      });
    } catch {
      set({ loaded: true });
    }
  },

  reloadSettings: async () => {
    const res = await api.settings.get();
    set({
      settings: res.settings ?? DEFAULT_APP_SETTINGS,
      searchKeyConfigured: res.searchKeyConfigured ?? {},
    });
  },

  refreshProviders: async () => {
    const providers = await api.providers.list();
    set({ providers: providers ?? [] });
  },

  refreshModels: async (providerId: string, refreshRemote = false) => {
    const models = await api.providers.listModels(providerId, refreshRemote);
    set((state) => {
      const nextMap = { ...state.modelsByProvider, [providerId]: models ?? [] };
      const allEnabled = Object.values(nextMap).flat().filter((m) => m.enabled);
      const nextSelected =
        state.selectedModel && allEnabled.some((m) => modelRefEqual(m.ref, state.selectedModel))
          ? state.selectedModel
          : (allEnabled[0]?.ref ?? state.selectedModel);
      return {
        modelsByProvider: nextMap,
        selectedModel: nextSelected,
      };
    });
    return models ?? [];
  },

  saveProvider: async (input: SaveProviderInput) => {
    const saved = await api.providers.save(input);
    await get().refreshProviders();
    try {
      await get().refreshModels(saved.id, false);
    } catch {
      return saved;
    }
    return saved;
  },

  deleteProvider: async (id: string) => {
    await api.providers.delete(id);
    set((state) => {
      const nextModels = { ...state.modelsByProvider };
      delete nextModels[id];
      const nextProviders = state.providers.filter((p) => p.id !== id);
      const nextSelected =
        state.selectedModel?.provider === id
          ? (Object.values(nextModels).flat().find((m) => m.enabled)?.ref ?? null)
          : state.selectedModel;
      return {
        providers: nextProviders,
        modelsByProvider: nextModels,
        selectedModel: nextSelected,
      };
    });
  },

  validateProvider: async (id: string) => {
    await api.providers.validate(id);
  },

  setModelEnabled: async (providerId: string, modelId: string, enabled: boolean) => {
    await api.providers.setModelEnabled(providerId, modelId, enabled);
    set((state) => applyEnabled(state, providerId, new Set([modelId]), enabled));
  },

  setModelsEnabled: async (providerId: string, modelIds: string[], enabled: boolean) => {
    if (modelIds.length === 0) return;
    await api.providers.setModelsEnabled(providerId, modelIds, enabled);
    set((state) => applyEnabled(state, providerId, new Set(modelIds), enabled));
  },

  updateSettings: async (input: UpdateSettingsInput) => {
    const res = await api.settings.update(input);
    set({
      settings: res.settings,
      searchKeyConfigured: res.searchKeyConfigured ?? {},
    });
  },

  setSelectedModel: (ref: ModelRef | null) => {
    set({ selectedModel: ref });
  },

  getAllEnabledModels: () => {
    const { modelsByProvider } = get();
    return Object.values(modelsByProvider)
      .flat()
      .filter((m) => m.enabled);
  },

  getModelInfo: (ref: ModelRef | null) => {
    if (!ref) return undefined;
    return (get().modelsByProvider[ref.provider] ?? []).find((m) => m.ref.model === ref.model);
  },
}));
