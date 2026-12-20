import type { ArtifactKind } from "../../bridge/mygo";
import { hostOf } from "../../parts/sites";
import { normalizeToolPart } from "../../parts/types";

export interface MadeArtifact {
  artifactId: string;
  title: string;
  kind: ArtifactKind;
  /** The newest version this chat saved. */
  version: number;
  /** How many versions this chat saved. */
  versions: number;
}

export interface Site {
  host: string;
  pages: { url: string; title?: string }[];
}

export interface Attachment {
  filename: string;
  mediaType: string;
}

/** What a chat has made, read and been given, for the "This chat" panel. */
export interface ChatOutputs {
  artifacts: MadeArtifact[];
  sites: Site[];
  pages: number;
  attachments: Attachment[];
}

export const NO_OUTPUTS: ChatOutputs = { artifacts: [], sites: [], pages: 0, attachments: [] };

type Message = { role: string; parts?: readonly unknown[] };
type Raw = { type?: string; data?: Record<string, unknown>; url?: unknown; title?: unknown; filename?: unknown; mediaType?: unknown };

const str = (v: unknown) => (typeof v === "string" && v ? v : undefined);

/**
 * The artifacts a chat saved, newest first; the pages its replies read, by
 * site in the order first read; and the files its user attached.
 */
export function chatOutputs(messages: readonly Message[]): ChatOutputs {
  const artifacts = new Map<string, MadeArtifact & { seen: Set<number>; order: number }>();
  const sites = new Map<string, Site>();
  const read = new Set<string>();
  const attachments: Attachment[] = [];
  let order = 0;

  const addPage = (url: string | undefined, title?: string) => {
    // One page however it was written: with or without "www." or a trailing slash.
    const key = url?.replace(/^(https?:\/\/)www\./, "$1").replace(/\/$/, "");
    if (!url || !key || read.has(key)) return;
    read.add(key);
    const host = hostOf(url);
    const site = sites.get(host) ?? { host, pages: [] };
    site.pages.push({ url, title });
    sites.set(host, site);
  };

  for (const msg of messages) {
    for (const raw of msg.parts ?? []) {
      const p = (raw && typeof raw === "object" ? raw : {}) as Raw;
      if (msg.role === "user") {
        if (p.type === "file") attachments.push({ filename: str(p.filename) ?? "Attachment", mediaType: str(p.mediaType) ?? "application/octet-stream" });
        continue;
      }
      if (p.type === "data-artifact" && p.data) {
        const id = str(p.data.artifactId);
        const version = typeof p.data.version === "number" ? p.data.version : 0;
        if (!id) continue;
        const prev = artifacts.get(id);
        const seen = prev?.seen ?? new Set<number>();
        seen.add(version);
        artifacts.set(id, {
          artifactId: id,
          title: str(p.data.title) ?? prev?.title ?? "Untitled",
          kind: (str(p.data.kind) as ArtifactKind | undefined) ?? prev?.kind ?? "html",
          version: Math.max(version, prev?.version ?? 0),
          versions: seen.size,
          seen,
          order: order++,
        });
        continue;
      }
      if (p.type === "source-url") {
        addPage(str(p.url), str(p.title));
        continue;
      }
      const tool = normalizeToolPart(raw);
      if (tool?.toolName === "web_fetch" && tool.state === "output-available") {
        const input = tool.input as { url?: unknown } | undefined;
        const output = tool.output as { title?: unknown; url?: unknown } | undefined;
        addPage(str(input?.url) ?? str(output?.url), str(output?.title));
      }
    }
  }

  const sorted = [...artifacts.values()].sort((a, b) => b.order - a.order);
  return {
    artifacts: sorted.map(({ seen: _seen, order: _order, ...a }) => a),
    sites: [...sites.values()],
    pages: read.size,
    attachments,
  };
}
