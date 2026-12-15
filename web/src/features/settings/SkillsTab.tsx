import { AlertTriangle, FolderOpen, FolderPlus, PackagePlus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { InstallPreview } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { count } from "../../ui/format";
import { Menu, MenuSeparator, menuItemClass } from "../../ui/Menu";
import {
  dangerItemClass,
  Group,
  GroupRow,
  RowMenu,
  SettingsHeader,
} from "../../ui/Settings";
import { ModalDialog } from "../../ui/Dialog";
import { Switch } from "../../ui/Switch";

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
  } = useSkillsStore();
  const [preview, setPreview] = useState<{ path: string; data: InstallPreview } | null>(null);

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
        <div className="mb-6 space-y-1 rounded-[10px] wrap-anywhere bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] px-3.5 py-3 text-[12px] text-warning">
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

      <Group title={loaded && skills.length > 0 ? count(skills.length, "Skill", "Skills") : "Skills"}>
        {!loaded ? null : skills.length === 0 ? (
          <div className="px-4 py-7 text-center text-[12.5px] text-fg-3">No skills</div>
        ) : (
          skills.map((skill) => (
            <GroupRow
              key={skill.dir}
              data-testid={`skill-row-${skill.name}`}
              title={skill.name}
              hint={[skill.name, skill.description, ...(skill.warnings ?? []), skill.compatibility && `Compatibility: ${skill.compatibility}`]
                .filter(Boolean)
                .join("\n")}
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
                  <span>{skill.description}</span>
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
