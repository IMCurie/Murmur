import { FileText, Image as ImageIcon } from "lucide-react";
import { useEffect, useState } from "react";
import { api } from "../bridge/client";
import type { FilePartData, PartRendererProps } from "./types";

export function FilePart({ part }: PartRendererProps<FilePartData>) {
  const isImage = part.mediaType.startsWith("image/");
  const [dataURL, setDataURL] = useState<string | null>(
    part.url.startsWith("data:") || part.url.startsWith("blob:") ? part.url : null,
  );

  useEffect(() => {
    if (!isImage || dataURL) return;
    let active = true;
    api.attachments
      .readDataURL(part.url)
      .then((resolved) => {
        if (active && resolved) setDataURL(resolved);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [isImage, dataURL, part.url]);

  if (isImage && dataURL) {
    return (
      <figure className="my-2 inline-block overflow-hidden rounded-xl border border-[var(--border-subtle)] bg-[var(--surface-elevated)]">
        <img
          src={dataURL}
          alt={part.filename ?? "Attached image"}
          className="max-h-72 max-w-full object-contain"
        />
        {part.filename && (
          <figcaption className="border-t border-[var(--border-subtle)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)]">
            {part.filename}
          </figcaption>
        )}
      </figure>
    );
  }

  return (
    <div className="my-1.5 inline-flex items-center gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--surface-elevated)] px-2.5 py-1.5 text-xs text-[var(--text-primary)]">
      {isImage ? (
        <ImageIcon className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
      ) : (
        <FileText className="h-3.5 w-3.5 text-[var(--text-secondary)]" />
      )}
      <span className="max-w-[220px] truncate font-medium">{part.filename ?? part.url}</span>
      <span className="text-[11px] text-[var(--text-muted)]">{part.mediaType}</span>
    </div>
  );
}
