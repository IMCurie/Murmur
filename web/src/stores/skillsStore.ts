import { create } from "zustand";
import { api } from "../bridge/client";
import type { Conflict, InstallPreview, RemoteInstallResult, RemotePreview, Skill } from "../bridge/mygo";

interface SkillsState {
  skills: Skill[];
  conflicts: Conflict[];
  linkedDirs: string[];
  installedDir: string;
  detectedFolders: string[];
  loaded: boolean;
  hydrate: () => Promise<void>;
  setEnabled: (dir: string, enabled: boolean) => Promise<void>;
  previewInstall: (path: string) => Promise<InstallPreview>;
  install: (path: string) => Promise<Skill>;
  previewRemote: (source: string) => Promise<RemotePreview>;
  installRemote: (source: string, commit: string, relPaths: string[]) => Promise<RemoteInstallResult>;
  uninstall: (name: string) => Promise<void>;
  addFolder: (dir: string) => Promise<void>;
  removeFolder: (dir: string) => Promise<void>;
  reveal: (dir: string) => Promise<void>;
}

export const useSkillsStore = create<SkillsState>((set, get) => ({
  skills: [],
  conflicts: [],
  linkedDirs: [],
  installedDir: "",
  detectedFolders: [],
  loaded: false,

  hydrate: async () => {
    try {
      const [listRes, detected] = await Promise.all([
        api.skills.list(),
        api.skills.detectFolders().catch(() => [] as string[]),
      ]);
      set({
        skills: listRes.skills ?? [],
        conflicts: listRes.conflicts ?? [],
        linkedDirs: listRes.linkedDirs ?? [],
        installedDir: listRes.installedDir ?? "",
        detectedFolders: detected ?? [],
        loaded: true,
      });
    } catch {
      set({ loaded: true });
    }
  },

  setEnabled: async (dir: string, enabled: boolean) => {
    await api.skills.setEnabled(dir, enabled);
    set((state) => ({
      skills: state.skills.map((s) => (s.dir === dir ? { ...s, enabled } : s)),
    }));
  },

  previewInstall: async (path: string) => {
    return api.skills.previewInstall(path);
  },

  install: async (path: string) => {
    const skill = await api.skills.install(path);
    await get().hydrate();
    return skill;
  },

  previewRemote: (source) => api.skills.previewRemote(source),

  installRemote: async (source, commit, relPaths) => {
    const res = await api.skills.installRemote(source, commit, relPaths);
    if (res.installed.length > 0) await get().hydrate();
    return res;
  },

  uninstall: async (name: string) => {
    await api.skills.uninstall(name);
    await get().hydrate();
  },

  addFolder: async (dir: string) => {
    await api.skills.addFolder(dir);
    await get().hydrate();
  },

  removeFolder: async (dir: string) => {
    await api.skills.removeFolder(dir);
    await get().hydrate();
  },

  reveal: async (dir: string) => {
    await api.skills.reveal(dir);
  },
}));
