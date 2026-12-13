import { AlertTriangle, FolderOpen, FolderPlus, PackagePlus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { InstallPreview } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import { Menu, MenuSeparator, menuItemClass } from "../../ui/Menu";
import { dangerItemClass, Group, GroupRow, IconTile, RowMenu, rowInputClass, SettingsHeader } from "../../ui/Settings";
import { ModalDialog } from "../../ui/Dialog";
import { Switch } from "../../ui/Switch";

export function SkillsTab() {
  const {
    skills,
    conflicts,
    linkedDirs,
    detectedFolders,
    setEnabled,
    previewInstall,
    install,
    uninstall,
    addFolder,
    removeFolder,
    reveal,
  } = useSkillsStore();

  const [installPath, setInstallPath] = useState("");
  const [preview, setPreview] = useState<{ path: string; data: InstallPreview } | null>(null);
  const [newFolderPath, setNewFolderPath] = useState("");

  const unlinkedDetected = detectedFolders.filter((d) => !linkedDirs.includes(d));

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

  const handlePreviewPath = async () => {
    if (!installPath.trim()) return;
    try {
      const data = await previewInstall(installPath.trim());
      setPreview({ path: installPath.trim(), data });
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
      setInstallPath("");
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
        description="Instructions and scripts the model loads when a task calls for them. Skills from linked folders start off and reload when you edit them."
        action={
          <>
            <Button variant="secondary" size="sm" onClick={() => void handlePickFolder()}>
              <FolderPlus className="h-3.5 w-3.5" />
              Link Folder
            </Button>
            <Button variant="primary" size="sm" onClick={() => void handlePickInstall()}>
              <PackagePlus className="h-3.5 w-3.5" />
              Install Skill
            </Button>
          </>
        }
      />

      {conflicts.length > 0 && (
        <div className="mb-6 space-y-1 rounded-[10px] bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] px-3.5 py-3 text-[12px] text-warning">
          <div className="flex items-center gap-1.5 font-semibold">
            <AlertTriangle className="h-3.5 w-3.5" />
            Two skills share a name
          </div>
          {conflicts.map((c) => (
            <div key={`${c.name}-${c.shadowedDir}`} className="text-fg-2">
              <strong className="font-medium text-fg">{c.name}</strong> loads from <code>{c.winnerDir}</code> ({c.winnerSource})
              and hides <code>{c.shadowedDir}</code> ({c.shadowedSource}).
            </div>
          ))}
        </div>
      )}

      {unlinkedDetected.length > 0 && (
        <Group title="Found on This Mac">
          {unlinkedDetected.map((dir) => (
            <GroupRow
              key={dir}
              icon={<FolderOpen className="h-4 w-4 shrink-0 text-fg-3" />}
              title={<span className="font-mono text-[12px] font-normal">{dir}</span>}
            >
              <Button variant="secondary" size="sm" onClick={() => void addFolder(dir)}>
                Link
              </Button>
            </GroupRow>
          ))}
        </Group>
      )}

      <Group title={skills.length > 0 ? `${skills.length} Skills` : "Skills"}>
        {skills.length === 0 ? (
          <div className="px-4 py-7 text-center text-[12.5px] text-fg-3">No skills yet. Install one or link a folder.</div>
        ) : (
          skills.map((skill) => (
            <GroupRow
              key={skill.dir}
              data-testid={`skill-row-${skill.name}`}
              icon={
                <IconTile color={skill.source === "installed" ? "#e0782f" : "#7a7770"}>
                  {skill.name.slice(0, 1).toUpperCase()}
                </IconTile>
              }
              title={skill.name}
              tags={
                <>
                  {skill.source === "linked" && <Badge tone="neutral">Linked</Badge>}
                  {skill.hasScripts && <Badge tone="warning">Scripts</Badge>}
                </>
              }
              detail={
                skill.warnings && skill.warnings.length > 0 ? (
                  <span className="text-warning">{skill.warnings.join(" · ")}</span>
                ) : (
                  <span title={skill.compatibility ? `Compatibility: ${skill.compatibility}` : undefined}>
                    {skill.description}
                  </span>
                )
              }
            >
              <RowMenu label={`More actions for ${skill.name}`}>
                <Menu.Item
                  aria-label={`Reveal ${skill.name} in Finder`}
                  className={menuItemClass}
                  onClick={() => void reveal(skill.dir)}
                >
                  <FolderOpen className="h-4 w-4 text-fg-3" />
                  Show in Finder
                </Menu.Item>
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

      <Group title="Linked Folders">
        {linkedDirs.map((dir) => (
          <GroupRow
            key={dir}
            icon={<FolderOpen className="h-4 w-4 shrink-0 text-fg-3" />}
            title={<span className="font-mono text-[12px] font-normal">{dir}</span>}
          >
            <Button variant="ghost" size="sm" onClick={() => void removeFolder(dir)}>
              Unlink
            </Button>
          </GroupRow>
        ))}
        <form
          className="flex items-center gap-2 px-3.5 py-2"
          onSubmit={(e) => {
            e.preventDefault();
            const dir = newFolderPath.trim();
            if (!dir) return;
            void addFolder(dir)
              .then(() => {
                setNewFolderPath("");
                toast.success("Folder linked");
              })
              .catch((err) => toast.error(err instanceof Error ? err.message : "Failed to link folder"));
          }}
        >
          <input
            type="text"
            aria-label="Folder to link"
            value={newFolderPath}
            onChange={(e) => setNewFolderPath(e.target.value)}
            placeholder="Folder path, e.g. ~/.agents/skills"
            className={cn(rowInputClass, "flex-1 font-mono placeholder:font-sans")}
          />
          <Button type="submit" variant="secondary" size="sm" disabled={!newFolderPath.trim()}>
            Add Folder
          </Button>
        </form>
      </Group>

      <Group title="Install from a Path" footer="A .zip, a .skill file, or a folder with a SKILL.md. You review its files before anything is copied.">
        <form
          className="flex items-center gap-2 px-3.5 py-2"
          onSubmit={(e) => {
            e.preventDefault();
            void handlePreviewPath();
          }}
        >
          <input
            type="text"
            aria-label="Skill path to install"
            value={installPath}
            onChange={(e) => setInstallPath(e.target.value)}
            placeholder="~/Downloads/brand-voice.skill"
            className={cn(rowInputClass, "flex-1 font-mono placeholder:font-sans")}
          />
          <Button type="submit" variant="secondary" size="sm" disabled={!installPath.trim()}>
            Preview Install
          </Button>
        </form>
      </Group>

      <ModalDialog
        open={Boolean(preview)}
        onOpenChange={(open) => {
          if (!open) setPreview(null);
        }}
        title={preview ? `Install Skill: ${preview.data.skill.name}` : "Install Skill"}
        description="Inspect the files and script warning before copying into your installed skills directory."
      >
        {preview && (
          <div className="space-y-3 text-[12.5px]">
            <p className="text-fg-2">{preview.data.skill.description}</p>
            {preview.data.hasScripts && (
              <div className="rounded-[8px] bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] p-2.5 text-warning dark:text-amber-300">
                This skill includes executable scripts. Running scripts via <code>run_command</code> always requires your approval inside the Seatbelt sandbox.
              </div>
            )}
            <div>
              <div className="mb-1 text-[11.5px] font-semibold text-fg-3">
                Files ({preview.data.files.length})
              </div>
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
