import { AlertTriangle, FolderOpen, FolderPlus, PackagePlus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { InstallPreview } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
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
    <div data-testid="settings-panel-skills" className="space-y-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <h2 className="text-[20px] font-semibold tracking-[-0.022em] text-fg">Skills</h2>
          <p className="mt-1 max-w-[520px] text-[12.5px] leading-relaxed text-fg-3">
            Install Agent Skills or link external folders. Linked skills are disabled by default and reload live on edit.
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <Button variant="primary" size="xs" onClick={() => void handlePickInstall()}>
            <PackagePlus className="h-3.5 w-3.5" />
            Install Skill
          </Button>
          <Button variant="secondary" size="xs" onClick={() => void handlePickFolder()}>
            <FolderPlus className="h-3.5 w-3.5" />
            Link Folder
          </Button>
        </div>
      </div>

      {conflicts.length > 0 && (
        <div className="space-y-1.5 rounded-[12px] border border-[color-mix(in_srgb,var(--warning)_25%,transparent)] bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] p-3 text-[12.5px] text-warning">
          <div className="flex items-center gap-1.5 font-semibold">
            <AlertTriangle className="h-3.5 w-3.5" />
            <span>Skill Name Conflicts</span>
          </div>
          {conflicts.map((c) => (
            <div key={`${c.name}-${c.shadowedDir}`} className="text-[11.5px]">
              <strong>{c.name}</strong>: active from <code>{c.winnerDir}</code> ({c.winnerSource}), shadows{" "}
              <code>{c.shadowedDir}</code> ({c.shadowedSource}).
            </div>
          ))}
        </div>
      )}

      {unlinkedDetected.length > 0 && (
        <div className="space-y-2 rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04] p-3">
          <div className="text-[12.5px] font-semibold text-fg">Detected Skill Folders</div>
          {unlinkedDetected.map((dir) => (
            <div key={dir} className="flex items-center justify-between gap-2 text-[12.5px]">
              <span className="truncate font-mono text-[11.5px] text-fg-2">{dir}</span>
              <Button variant="secondary" size="xs" onClick={() => void addFolder(dir)}>
                Link
              </Button>
            </div>
          ))}
        </div>
      )}

      <div className="space-y-2">
        {skills.length === 0 ? (
          <div className="rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04] p-6 text-center text-[12.5px] text-fg-3">
            No skills installed or linked yet.
          </div>
        ) : (
          skills.map((skill) => (
            <div
              key={skill.dir}
              data-testid={`skill-row-${skill.name}`}
              className="flex items-start justify-between gap-3 rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04] p-3"
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-[12.5px] font-semibold text-fg">{skill.name}</span>
                  <Badge tone={skill.source === "installed" ? "accent" : "neutral"}>{skill.source}</Badge>
                  {skill.hasScripts && <Badge tone="warning">Has scripts</Badge>}
                </div>
                <p className="mt-1 max-w-[520px] text-[12.5px] leading-relaxed text-fg-3">{skill.description}</p>
                {skill.compatibility && (
                  <p className="mt-0.5 text-[11.5px] text-fg-3">
                    Compatibility: {skill.compatibility}
                  </p>
                )}
                {skill.warnings && skill.warnings.length > 0 && (
                  <div className="mt-1 text-[11.5px] text-warning">
                    {skill.warnings.join(" · ")}
                  </div>
                )}
              </div>

              <div className="flex shrink-0 items-center gap-2">
                <Button
                  variant="ghost"
                  size="icon"
                  title="Reveal in Finder"
                  aria-label={`Reveal ${skill.name} in Finder`}
                  onClick={() => void reveal(skill.dir)}
                >
                  <FolderOpen className="h-3.5 w-3.5" />
                </Button>
                {skill.source === "installed" && (
                  <Button
                    variant="ghost"
                    size="icon"
                    title="Move to Trash"
                    aria-label={`Uninstall ${skill.name}`}
                    onClick={() => {
                      void uninstall(skill.name)
                        .then(() => toast.success(`Moved "${skill.name}" to Trash`))
                        .catch((err) => toast.error(err instanceof Error ? err.message : "Uninstall failed"));
                    }}
                    className="text-danger hover:bg-[color-mix(in_srgb,var(--danger)_8%,transparent)]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </Button>
                )}
                <Switch
                  checked={skill.enabled}
                  aria-label={`Enable skill ${skill.name}`}
                  onCheckedChange={(checked) => void setEnabled(skill.dir, checked)}
                />
              </div>
            </div>
          ))
        )}
      </div>

      <div className="space-y-2.5 rounded-[10px] bg-raised shadow-raised dark:bg-white/[0.04] p-4">
        <h3 className="text-[13px] font-semibold text-fg">Linked Folders</h3>
        {linkedDirs.length > 0 && (
          <div className="space-y-1.5">
            {linkedDirs.map((dir) => (
              <div
                key={dir}
                className="flex items-center justify-between gap-2 rounded-[8px] bg-elevated px-2.5 py-1.5 text-[12.5px]"
              >
                <span className="truncate font-mono text-[11.5px] text-fg">{dir}</span>
                <Button variant="ghost" size="xs" onClick={() => void removeFolder(dir)}>
                  Unlink
                </Button>
              </div>
            ))}
          </div>
        )}
        <div className="flex gap-2">
          <input
            type="text"
            value={newFolderPath}
            onChange={(e) => setNewFolderPath(e.target.value)}
            placeholder="~/.agents/skills"
            className="h-8 flex-1 rounded-[8px] field px-2.5 font-mono text-[12.5px]"
          />
          <Button
            variant="secondary"
            size="sm"
            disabled={!newFolderPath.trim()}
            onClick={() => {
              void addFolder(newFolderPath.trim())
                .then(() => {
                  setNewFolderPath("");
                  toast.success("Folder linked");
                })
                .catch((err) => toast.error(err instanceof Error ? err.message : "Failed to link folder"));
            }}
          >
            Add Folder
          </Button>
        </div>

        <div className="flex gap-2 border-t border-line pt-3">
          <input
            type="text"
            value={installPath}
            onChange={(e) => setInstallPath(e.target.value)}
            placeholder="Path to .zip, .skill, or folder to preview install"
            className="h-8 flex-1 rounded-[8px] field px-2.5 font-mono text-[12.5px]"
          />
          <Button variant="secondary" size="sm" disabled={!installPath.trim()} onClick={() => void handlePreviewPath()}>
            Preview Install
          </Button>
        </div>
      </div>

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
