import { ArrowUpRight, ChevronLeft, Download, Loader2 } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { toast } from "sonner";
import { api } from "../../bridge/client";
import type { RemotePreview, SkillsShResult } from "../../bridge/mygo";
import { useSkillsStore } from "../../stores/skillsStore";
import { Badge } from "../../ui/Badge";
import { Button } from "../../ui/Button";
import { SearchField } from "../../ui/Controls";
import { ModalDialog } from "../../ui/Dialog";
import { GitHubIcon } from "../../ui/ProviderIcon";
import { compactNumber, count } from "../../ui/format";
import { codeInputProps, Field, formInputClass } from "../../ui/Settings";
import { defaultSelection, installable, looksLikeSource, shortCommit, skillsShSource } from "./skillRemote";

export type RemoteMode = "browse" | "github";

const QUICK_QUERIES = ["react", "pdf", "design", "testing", "docs"];

const errorText = (err: unknown, fallback: string) => (err instanceof Error ? err.message : typeof err === "string" ? err : fallback);

/** Install skills from the skills.sh directory or a GitHub repository, always through a preview. */
export function AddRemoteSkillDialog({ mode, onClose }: { mode: RemoteMode | null; onClose: () => void }) {
  const [step, setStep] = useState<RemoteMode>("browse");
  const [preview, setPreview] = useState<RemotePreview | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const previewRemote = useSkillsStore((s) => s.previewRemote);

  useEffect(() => {
    if (mode) {
      setStep(mode);
      setPreview(null);
      setBusy(null);
      setError(null);
    }
  }, [mode]);

  const fetchPreview = async (source: string) => {
    setBusy(source);
    setError(null);
    try {
      setPreview(await previewRemote(source));
    } catch (err) {
      const msg = errorText(err, "Couldn't fetch the repository");
      if (step === "github") setError(msg);
      else toast.error(msg);
    } finally {
      setBusy(null);
    }
  };

  const title = preview ? "Install Skills" : step === "browse" ? "Browse Skills" : "Add from GitHub";

  return (
    <ModalDialog
      open={mode !== null}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={title}
      className="w-[min(94vw,620px)]"
    >
      {preview ? (
        <PreviewStep preview={preview} onBack={() => setPreview(null)} onDone={onClose} />
      ) : step === "browse" ? (
        <BrowseStep busy={busy} onPick={(s) => void fetchPreview(s)} onGithub={() => setStep("github")} />
      ) : (
        <GithubStep busy={busy !== null} error={error} onSubmit={(s) => void fetchPreview(s)} onCancel={onClose} onClearError={() => setError(null)} />
      )}
    </ModalDialog>
  );
}

function BrowseStep({ busy, onPick, onGithub }: { busy: string | null; onPick: (source: string) => void; onGithub: () => void }) {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SkillsShResult[] | null>(null);
  const [state, setState] = useState<"idle" | "loading" | "error">("idle");
  const seq = useRef(0);

  useEffect(() => {
    const q = query.trim();
    const id = ++seq.current;
    if (q.length < 2) {
      setResults(null);
      setState("idle");
      return;
    }
    setState("loading");
    const timer = window.setTimeout(() => {
      api.skills
        .searchSkillsSh(q)
        .then((r) => {
          if (seq.current !== id) return;
          setResults(r);
          setState("idle");
        })
        .catch(() => {
          if (seq.current === id) setState("error");
        });
    }, 300);
    return () => window.clearTimeout(timer);
  }, [query]);

  return (
    <div className="space-y-3">
      <SearchField value={query} onChange={setQuery} placeholder="Search skills.sh" data-testid="skills-browse-search" autoFocus />
      <div className="h-[340px] overflow-auto rounded-[8px] border border-line" data-testid="skills-browse-results">
        {state === "error" ? (
          <Empty>
            skills.sh search is unavailable right now.
            <Button variant="secondary" size="sm" className="mt-2" onClick={onGithub}>
              Add from GitHub…
            </Button>
          </Empty>
        ) : results === null ? (
          state === "loading" ? (
            <Empty>
              <Loader2 className="h-4 w-4 animate-spin" />
            </Empty>
          ) : (
            <Empty>
              <span>Find skills in the open skills.sh directory. You review each one before it's installed.</span>
              <div className="mt-3 flex flex-wrap justify-center gap-1.5">
                {QUICK_QUERIES.map((q) => (
                  <button
                    key={q}
                    type="button"
                    onClick={() => setQuery(q)}
                    className="focus-ring cursor-default rounded-full bg-hover px-2.5 py-1 text-[12px] text-fg-2 hover:text-fg"
                  >
                    {q}
                  </button>
                ))}
              </div>
            </Empty>
          )
        ) : results.length === 0 ? (
          <Empty>No skills match “{query.trim()}”.</Empty>
        ) : (
          <ul className="divide-y divide-[var(--border-subtle)]">
            {results.map((r) => {
              const source = skillsShSource(r);
              return (
                <li key={r.id} className="flex items-center gap-3 px-3 py-2" data-testid={`skills-result-${r.name}`}>
                  <div className="min-w-0 flex-1" title={`${r.name}\n${r.source}`}>
                    <div className="truncate text-[13px] font-medium text-fg">{r.name}</div>
                    <div className="truncate font-mono text-[11.5px] text-fg-3">{r.source}</div>
                  </div>
                  <span className="tabular shrink-0 text-[11.5px] text-fg-3" title={`${r.installs.toLocaleString()} installs`}>
                    <Download className="mr-1 inline h-3 w-3 align-[-1px]" />
                    {compactNumber(r.installs)}
                  </span>
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={busy !== null}
                    aria-label={`Get ${r.name}`}
                    onClick={() => onPick(source)}
                  >
                    {busy === source ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : "Get"}
                  </Button>
                </li>
              );
            })}
          </ul>
        )}
      </div>
      <div className="flex items-center justify-between">
        <Button variant="ghost" size="sm" onClick={onGithub}>
          <GitHubIcon className="h-3.5 w-3.5" />
          Add from GitHub…
        </Button>
        {state === "loading" && results !== null && <Loader2 className="h-3.5 w-3.5 animate-spin text-fg-3" />}
      </div>
    </div>
  );
}

function Empty({ children }: { children: ReactNode }) {
  return <div className="flex h-full flex-col items-center justify-center px-8 text-center text-[12.5px] text-fg-3">{children}</div>;
}

function GithubStep({
  busy,
  error,
  onSubmit,
  onCancel,
  onClearError,
}: {
  busy: boolean;
  error: string | null;
  onSubmit: (source: string) => void;
  onCancel: () => void;
  onClearError: () => void;
}) {
  const [text, setText] = useState("");
  const ok = looksLikeSource(text);
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (ok && !busy) onSubmit(text.trim());
      }}
    >
      <Field
        label="Repository"
        error={error ?? undefined}
        hint="owner/repo, owner/repo@skill, or a github.com link to a folder. Public repositories only."
      >
        <input
          data-testid="skills-github-input"
          autoFocus
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            if (error) onClearError();
          }}
          placeholder="anthropics/skills"
          className={`${formInputClass} font-mono`}
          {...codeInputProps}
        />
      </Field>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={onCancel}>
          Cancel
        </Button>
        <Button data-testid="skills-github-fetch" type="submit" variant="primary" size="sm" disabled={!ok || busy}>
          {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          {busy ? "Fetching…" : "Fetch"}
        </Button>
      </div>
    </form>
  );
}

function PreviewStep({ preview, onBack, onDone }: { preview: RemotePreview; onBack: () => void; onDone: () => void }) {
  const installRemote = useSkillsStore((s) => s.installRemote);
  const [selected, setSelected] = useState(() => defaultSelection(preview.candidates));
  const [installing, setInstalling] = useState(false);
  const chosen = preview.candidates.filter((c) => selected.has(c.relPath));
  const withScripts = chosen.some((c) => c.preview.hasScripts);

  const install = async () => {
    setInstalling(true);
    try {
      const res = await installRemote(preview.source, preview.commit, chosen.map((c) => c.relPath));
      if (res.installed.length > 0) {
        toast.success(
          res.installed.length === 1 ? `Installed “${res.installed[0]!.name}”` : `Installed ${count(res.installed.length, "skill", "skills")}`,
        );
      }
      for (const f of res.failed) toast.error(`${f.relPath || preview.source}: ${f.error}`);
      if (res.failed.length === 0) onDone();
    } catch (err) {
      toast.error(errorText(err, "Install failed"));
    } finally {
      setInstalling(false);
    }
  };

  return (
    <div className="space-y-3" data-testid="skills-remote-preview">
      <div className="flex items-center gap-2 text-[12px] text-fg-3">
        <span className="min-w-0 truncate font-mono text-fg-2" title={preview.source}>
          {preview.source}
        </span>
        {preview.commit && <span className="shrink-0 font-mono">@ {shortCommit(preview.commit)}</span>}
        <button
          type="button"
          onClick={() => window.open(preview.url, "_blank")}
          className="ml-auto inline-flex shrink-0 cursor-default items-center gap-0.5 text-accent hover:underline"
        >
          View on GitHub
          <ArrowUpRight className="h-3 w-3" />
        </button>
      </div>

      <div className="max-h-[340px] divide-y divide-[var(--border-subtle)] overflow-auto rounded-[8px] border border-line">
        {preview.candidates.map((c) => {
          const name = c.preview.skill.name;
          const can = installable(c);
          return (
            <label key={c.relPath || "."} className="flex cursor-default items-start gap-2.5 px-3 py-2.5" data-testid={`skills-candidate-${name}`}>
              <input
                type="checkbox"
                className="mt-0.5"
                aria-label={`Install ${name}`}
                disabled={!can}
                checked={selected.has(c.relPath)}
                onChange={(e) => {
                  const next = new Set(selected);
                  if (e.target.checked) next.add(c.relPath);
                  else next.delete(c.relPath);
                  setSelected(next);
                }}
              />
              <div className="min-w-0 flex-1">
                <div className="flex min-w-0 items-center gap-1.5">
                  <span className="truncate text-[13px] font-medium text-fg">{name}</span>
                  {c.installed && <Badge tone="neutral">Installed</Badge>}
                  {c.preview.hasScripts && <Badge tone="warning">Scripts</Badge>}
                  {!c.error && <span className="ml-auto shrink-0 text-[11.5px] text-fg-3">{count(c.preview.files.length + 1, "file", "files")}</span>}
                </div>
                {c.error ? (
                  <div className="text-[11.5px] text-danger wrap-anywhere">{c.error}</div>
                ) : (
                  <div className="line-clamp-2 text-[12px] text-fg-2">{c.preview.skill.description}</div>
                )}
                {c.relPath && <div className="truncate font-mono text-[11px] text-fg-3">{c.relPath}</div>}
              </div>
            </label>
          );
        })}
      </div>

      {withScripts && (
        <p className="rounded-[8px] bg-[color-mix(in_srgb,var(--warning)_10%,transparent)] px-3 py-2 text-[12px] text-warning">
          Skills with scripts can run code on your Mac when a model uses them. Install only skills you trust.
        </p>
      )}

      <div className="flex items-center justify-between">
        <Button variant="ghost" size="sm" onClick={onBack}>
          <ChevronLeft className="h-3.5 w-3.5" />
          Back
        </Button>
        <Button data-testid="skills-remote-install" variant="primary" size="sm" disabled={chosen.length === 0 || installing} onClick={() => void install()}>
          {installing && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          {chosen.length > 1 ? `Install ${chosen.length}` : "Install"}
        </Button>
      </div>
    </div>
  );
}
