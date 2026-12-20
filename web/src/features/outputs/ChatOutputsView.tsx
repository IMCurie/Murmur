import { ArrowUpRight, ChevronRight, FileText, Image, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import { ArtifactIcon, KIND_NAME } from "../../parts/ArtifactCard";
import { SiteMark } from "../../parts/sites";
import { safeHttpUrl } from "../../parts/types";
import { useOutputsStore } from "../../stores/outputsStore";
import { useUIStore } from "../../stores/uiStore";
import { Button } from "../../ui/Button";
import { cn } from "../../ui/cn";
import type { Attachment, MadeArtifact, Site } from "./chatOutputs";

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/**
 * Everything the open chat has made, read and been given, in the side panel:
 * its artifacts, which open in the panel with a way back here, the pages its
 * replies read by site, and the files attached to it.
 */
export function ChatOutputsView() {
  const { artifacts, sites, pages, attachments } = useOutputsStore((s) => s.outputs);
  const closeArtifact = useUIStore((s) => s.closeArtifact);
  const empty = !artifacts.length && !sites.length && !attachments.length;

  return (
    <div data-testid="chat-outputs" className="absolute inset-0 z-10 flex flex-col bg-main">
      <div className="macos-drag flex h-[52px] shrink-0 items-center gap-2 border-b border-line pr-2 pl-4">
        <h2 className="min-w-0 flex-1 truncate text-[13px] leading-[1.3] font-semibold tracking-[-0.01em] text-fg">This chat</h2>
        <Button variant="ghost" size="icon" onClick={closeArtifact} title="Close panel" aria-label="Close panel">
          <X />
        </Button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-4 pt-3 pb-6">
        {empty && (
          <p className="px-1 pt-6 text-center text-[13px] leading-relaxed text-fg-3">
            Artifacts made, pages read and files attached in this chat show up here.
          </p>
        )}
        {artifacts.length > 0 && (
          <Section title="Created" meta={String(artifacts.length)}>
            {artifacts.map((a) => (
              <ArtifactRow key={a.artifactId} artifact={a} />
            ))}
          </Section>
        )}
        {sites.length > 0 && (
          <Section title="Sources" meta={`${plural(sites.length, "site", "sites")} · ${plural(pages, "page", "pages")}`}>
            {sites.map((site) => (
              <SiteRow key={site.host} site={site} />
            ))}
          </Section>
        )}
        {attachments.length > 0 && (
          <Section title="Attachments" meta={String(attachments.length)}>
            {attachments.map((a, i) => (
              <AttachmentRow key={`${a.filename}-${i}`} file={a} />
            ))}
          </Section>
        )}
      </div>
    </div>
  );
}

function Section({ title, meta, children }: { title: string; meta: string; children: ReactNode }) {
  return (
    <section className="mt-3 border-t border-line pt-3 first:mt-0 first:border-t-0 first:pt-0">
      <h3 className="mb-1 px-1 text-[12.5px] font-semibold text-fg">
        {title}
        <span className="font-normal text-fg-3"> · {meta}</span>
      </h3>
      <ul>{children}</ul>
    </section>
  );
}

const row = "flex w-full min-w-0 items-center gap-2.5 rounded-[8px] px-1 py-1.5 text-left";

function Tile({ children }: { children: ReactNode }) {
  return (
    <span aria-hidden className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px] bg-sunken text-fg-2 [&_svg]:h-4 [&_svg]:w-4">
      {children}
    </span>
  );
}

function Lines({ name, meta }: { name: string; meta: string }) {
  return (
    <span className="min-w-0 flex-1">
      <span className="block truncate text-[13.5px] text-fg">{name}</span>
      <span className="block truncate text-[12px] text-fg-3">{meta}</span>
    </span>
  );
}

function ArtifactRow({ artifact: a }: { artifact: MadeArtifact }) {
  const openArtifact = useUIStore((s) => s.openArtifact);
  const versions = a.versions > 1 ? ` · ${a.versions} versions` : "";
  return (
    <li>
      <button
        type="button"
        data-testid={`outputs-artifact-${a.artifactId}`}
        onClick={() => openArtifact({ artifactId: a.artifactId, version: a.version, title: a.title, kind: a.kind }, { fromOutputs: true })}
        className={cn(row, "focus-ring cursor-default transition-colors hover:bg-hover")}
      >
        <Tile>
          <ArtifactIcon kind={a.kind} />
        </Tile>
        <Lines name={a.title} meta={`${KIND_NAME[a.kind] ?? a.kind} · v${a.version}${versions}`} />
      </button>
    </li>
  );
}

/** A site, opening to the pages read on it. */
function SiteRow({ site }: { site: Site }) {
  const [open, setOpen] = useState(false);
  return (
    <li>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={cn(row, "focus-ring group/site cursor-default py-[5px] transition-colors hover:bg-hover")}
      >
        <span className="flex w-8 shrink-0 justify-center">
          <SiteMark host={site.host} />
        </span>
        <span className="min-w-0 flex-1 truncate text-[13.5px] text-fg">{site.host}</span>
        <span className="tabular shrink-0 text-[12px] text-fg-3">{plural(site.pages.length, "page", "pages")}</span>
        <ChevronRight
          aria-hidden
          className={cn("h-3.5 w-3.5 shrink-0 text-fg-4 transition-transform duration-200 ease-[var(--ease-out)] group-hover/site:text-fg-3", open && "rotate-90")}
        />
      </button>
      {open && (
        <ul className="mb-1 pl-[46px]">
          {site.pages.map((page) => (
            <li key={page.url}>
              <a
                href={safeHttpUrl(page.url) ?? undefined}
                target="_blank"
                rel="noopener noreferrer"
                title={page.url}
                className="group/page flex min-w-0 items-center gap-1 py-[3px] text-[12.5px] text-fg-2 transition-colors hover:text-fg"
              >
                <span className="min-w-0 truncate">{page.title || page.url}</span>
                <ArrowUpRight aria-hidden className="h-3 w-3 shrink-0 text-fg-4 group-hover/page:text-fg-3" />
              </a>
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}

/** "PNG" from "image/png", "PDF" from "application/pdf". */
function typeName(mediaType: string): string {
  const sub = mediaType.split("/")[1] ?? "";
  if (!sub || sub === "octet-stream") return "File";
  return sub.replace(/^(x-|vnd\.)/, "").split(/[.+;]/)[0]!.toUpperCase();
}

function AttachmentRow({ file }: { file: Attachment }) {
  return (
    <li className={row}>
      <Tile>{file.mediaType.startsWith("image/") ? <Image /> : <FileText />}</Tile>
      <Lines name={file.filename} meta={typeName(file.mediaType)} />
    </li>
  );
}
