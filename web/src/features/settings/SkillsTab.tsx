import { AlertTriangle, ArrowUpRight, FileArchive, FolderOpen, FolderPlus, Plus, Store, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { InstallPreview } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { count } from "../../ui/format";
import { SearchField } from "../../ui/Controls";
import { Menu, MenuPopup, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { GitHubIcon } from "../../ui/ProviderIcon";
import { dangerItemClass, Group, GroupRow, RowMenu, SettingsHeader } from "../../ui/Settings";
import { ModalDialog } from "../../ui/Dialog";
import { Switch } from "../../ui/Switch";
import { AddRemoteSkillDialog, type RemoteMode } from "./AddRemoteSkill";

/** Show a filter once the list is long enough to need one. */
const FILTER_THRESHOLD = 8;

export function matchesSkill(skill: { name: string; description: string; origin?: { source: string } }, query: string): boolean {
  const hay = `${skill.name} ${skill.description} ${skill.origin?.source ?? ""}`.toLowerCase();
  return query
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((term) => hay.includes(term));
}

export function SkillsTab() {
  const {
    skills,
    conflicts,
    linkedDirs,
    setEnabled,
    previewInstall,
    install,
    uninstall,
    addFolder,
    removeFolder,
    reveal,
    loaded,
    detectedFolders,
  } = useSkillsStore();
  const [preview, setPreview] = useState<{
    path: string;
    data: InstallPreview;
  } | null>(null);
  const [remote, setRemote] = useState<RemoteMode | null>(null);
  const [query, setQuery] = useState("");
  const suggested = detectedFolders.filter((d) => !linkedDirs.includes(d));
  const shown = query.trim() ? skills.filter((s) => matchesSkill(s, query)) : skills;

  const handlePickInstall = async () => {
    try {
      const picked = await api.skills.pickInstallSource();
      if (!picked) return;
      const data = await previewInstall(picked);
      setPreview({ path: picked, data });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to preview skill");
    }
  };

  const handleConfirmInstall = async () => {
    if (!preview) return;
    try {
      const sk = await install(preview.path);
      toast.success(`Installed skill "${sk.name}"`);
      setPreview(null);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Install failed");
    }
  };

  const handlePickFolder = async () => {
    try {
      const picked = await api.skills.pickFolder();
      if (!picked) return;
      await addFolder(picked);
      toast.success(`Linked folder ${picked}`);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to link folder");
    }
  };

  return (
    <div data-testid="settings-panel-skills">
      <SettingsHeader
        title="Skills"
        action={
          <Menu.Root>
            <Menu.Trigger
              data-testid="skills-add-btn"
              className="focus-ring macos-no-drag inline-flex h-7 cursor-default items-center gap-1.5 rounded-[7px] bg-accent px-2.5 text-[12.5px] font-medium text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.18),0_1px_2px_rgba(0,0,0,0.12)] hover:brightness-[1.06]"
            >
              <Plus className="h-3.5 w-3.5" />
              Add Skill
            </Menu.Trigger>
            <MenuPopup align="end" className="min-w-[220px]">
              <Menu.Item data-testid="skills-add-browse" className={menuItemClass} onClick={() => setRemote("browse")}>
                <Store className="h-4 w-4 text-fg-3" />
                Browse skills.sh…
              </Menu.Item>
              <Menu.Item data-testid="skills-add-github" className={menuItemClass} onClick={() => setRemote("github")}>
                <GitHubIcon className="h-4 w-4 text-fg-3" />
                Add from GitHub…
              </Menu.Item>
              <MenuSeparator />
              <Menu.Item data-testid="skills-add-file" className={menuItemClass} onClick={() => void handlePickInstall()}>
                <FileArchive className="h-4 w-4 text-fg-3" />
                Install from File…
              </Menu.Item>
              <Menu.Item data-testid="skills-add-folder" className={menuItemClass} onClick={() => void handlePickFolder()}>
                <FolderPlus className="h-4 w-4 text-fg-3" />
                Link Folder…
              </Menu.Item>
            </MenuPopup>
          </Menu.Root>
        }
      />

      {conflicts.length > 0 && (
        <div className="mb-6 space-y-1 rounded-[10px] wrap-anywhere bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] px-3.5 py-3 text-[12px] text-warning">
          <div className="flex items-center gap-1.5 font-semibold">
            <AlertTriangle className="h-3.5 w-3.5" />
            Two skills share a name
          </div>
          {conflicts.map((c) => (
            <div key={`${c.name}-${c.shadowedDir}`} className="text-fg-2">
              <strong className="font-medium text-fg">{c.name}</strong> loads from <code>{c.winnerDir}</code> ({c.winnerSource}) and hides{" "}
              <code>{c.shadowedDir}</code> ({c.shadowedSource}).
            </div>
          ))}
        </div>
      )}

      {skills.length > FILTER_THRESHOLD && (
        <SearchField value={query} onChange={setQuery} placeholder="Filter skills" data-testid="skills-filter" className="mb-4" />
      )}

      {loaded && skills.length === 0 ? (
        <div className="mb-6 flex flex-col items-center gap-2 rounded-[10px] bg-raised px-6 py-8 text-center shadow-raised dark:bg-white/[0.04]">
          <div className="text-[13px] font-medium text-fg">No skills yet</div>
          <p className="max-w-[380px] text-[12.5px] text-fg-3">
            Skills teach models how to do specific tasks: write in your style, fill PDFs, follow your team's conventions. Find one on
            skills.sh, or add any GitHub repository that has a SKILL.md.
          </p>
          <div className="mt-2 flex gap-2">
            <Button variant="secondary" size="sm" onClick={() => setRemote("github")}>
              Add from GitHub…
            </Button>
            <Button variant="primary" size="sm" onClick={() => setRemote("browse")}>
              Browse skills.sh…
            </Button>
          </div>
        </div>
      ) : (
        <Group
          title={
            !loaded
              ? "Skills"
              : query.trim()
                ? `${count(shown.length, "match", "matches")} of ${skills.length}`
                : count(skills.length, "Skill", "Skills")
          }
        >
          {!loaded ? null : shown.length === 0 ? (
            <div className="px-4 py-7 text-center text-[12.5px] text-fg-3">No skills match “{query.trim()}”</div>
          ) : (
            shown.map((skill) => (
              <GroupRow
                key={skill.dir}
                data-testid={`skill-row-${skill.name}`}
                title={skill.name}
                hint={[
                  skill.name,
                  skill.description,
                  ...(skill.warnings ?? []),
                  skill.compatibility && `Compatibility: ${skill.compatibility}`,
                ]
                  .filter(Boolean)
                  .join("\n")}
                tags={
                  <>
                    {skill.source === "linked" && <Badge tone="neutral">Linked</Badge>}
                    {skill.origin && (
                      <Badge tone="neutral" title={skill.origin.source}>
                        <GitHubIcon className="h-3 w-3" />
                        GitHub
                      </Badge>
                    )}
                    {skill.hasScripts && <Badge tone="warning">Scripts</Badge>}
                  </>
                }
                detail={
                  skill.warnings && skill.warnings.length > 0 ? (
                    <span className="text-warning">{skill.warnings.join(" · ")}</span>
                  ) : (
                    <span>{skill.description}</span>
                  )
                }
              >
                <RowMenu label={`More actions for ${skill.name}`}>
                  <Menu.Item aria-label={`Reveal ${skill.name} in Finder`} className={menuItemClass} onClick={() => void reveal(skill.dir)}>
                    <FolderOpen className="h-4 w-4 text-fg-3" />
                    Show in Finder
                  </Menu.Item>
                  {skill.origin && (
                    <Menu.Item className={menuItemClass} onClick={() => window.open(skill.origin!.url, "_blank")}>
                      <ArrowUpRight className="h-4 w-4 text-fg-3" />
                      Open on GitHub
                    </Menu.Item>
                  )}
                  {skill.source === "installed" && (
                    <>
                      <MenuSeparator />
                      <Menu.Item
                        aria-label={`Uninstall ${skill.name}`}
                        className={dangerItemClass}
                        onClick={() => {
                          void uninstall(skill.name)
                            .then(() => toast.success(`Moved "${skill.name}" to Trash`))
                            .catch((err) => toast.error(err instanceof Error ? err.message : "Uninstall failed"));
                        }}
                      >
                        <Trash2 className="h-4 w-4" />
                        Move to Trash
                      </Menu.Item>
                    </>
                  )}
                </RowMenu>
                <Switch
                  checked={skill.enabled}
                  aria-label={`Enable skill ${skill.name}`}
                  onCheckedChange={(checked) => void setEnabled(skill.dir, checked)}
                />
              </GroupRow>
            ))
          )}
        </Group>
      )}

      {suggested.length > 0 && (
        <Group title="Found on This Mac">
          {suggested.map((dir) => (
            <GroupRow
              key={dir}
              hint={dir}
              icon={<FolderOpen className="h-4 w-4 shrink-0 text-fg-3" />}
              title={<span className="font-mono text-[12px] font-normal">{dir}</span>}
              detail="Skills here are shared with other agents, like Claude Code"
            >
              <Button
                variant="secondary"
                size="sm"
                aria-label={`Link ${dir}`}
                onClick={() =>
                  void addFolder(dir)
                    .then(() => toast.success(`Linked ${dir}`))
                    .catch((err) => toast.error(err instanceof Error ? err.message : "Failed to link folder"))
                }
              >
                Link
              </Button>
            </GroupRow>
          ))}
        </Group>
      )}

      {linkedDirs.length > 0 && (
        <Group title="Linked Folders">
          {linkedDirs.map((dir) => (
            <GroupRow
              key={dir}
              hint={dir}
              icon={<FolderOpen className="h-4 w-4 shrink-0 text-fg-3" />}
              title={<span className="font-mono text-[12px] font-normal">{dir}</span>}
            >
              <Button variant="ghost" size="sm" onClick={() => void removeFolder(dir)}>
                Unlink
              </Button>
            </GroupRow>
          ))}
        </Group>
      )}

      <AddRemoteSkillDialog mode={remote} onClose={() => setRemote(null)} />

      <ModalDialog
        open={Boolean(preview)}
        onOpenChange={(open) => {
          if (!open) setPreview(null);
        }}
        title={preview ? `Install Skill: ${preview.data.skill.name}` : "Install Skill"}
      >
        {preview && (
          <div className="space-y-3 text-[12.5px]">
            <p className="text-fg-2">{preview.data.skill.description}</p>
            {preview.data.hasScripts && (
              <div className="rounded-[8px] bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] p-2.5 text-warning dark:text-amber-300">
                Includes executable scripts
              </div>
            )}
            <div>
              <div className="mb-1 text-[11.5px] font-semibold text-fg-3">Files ({preview.data.files.length})</div>
              <pre className="max-h-40 overflow-auto rounded-[8px] bg-elevated p-2 font-mono text-[11.5px]">
                {preview.data.files.join("\n")}
              </pre>
            </div>
            <div className="flex justify-end gap-2">
              <Button variant="ghost" size="sm" onClick={() => setPreview(null)}>
                Cancel
              </Button>
              <Button variant="primary" size="sm" onClick={() => void handleConfirmInstall()}>
                Confirm Install
              </Button>
            </div>
          </div>
        )}
      </ModalDialog>
    </div>
  );
}
