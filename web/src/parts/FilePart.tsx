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
      <figure className="my-2 inline-block overflow-hidden rounded-[12px] border border-line bg-elevated">
        <img
          src={dataURL}
          alt={part.filename ?? "Attached image"}
          className="max-h-72 max-w-full object-contain"
        />
        {part.filename && (
          <figcaption className="border-t border-line px-2.5 py-1 text-[11.5px] text-fg-2">
            {part.filename}
          </figcaption>
        )}
      </figure>
    );
  }

  return (
    <div className="my-1.5 inline-flex items-center gap-2 rounded-[8px] border border-line bg-elevated px-2.5 py-1.5 text-[12.5px] text-fg">
      {isImage ? (
        <ImageIcon className="h-3.5 w-3.5 text-fg-2" />
      ) : (
        <FileText className="h-3.5 w-3.5 text-fg-2" />
      )}
      <span className="max-w-[220px] truncate font-medium">{part.filename ?? part.url}</span>
      <span className="text-[11.5px] text-fg-3">{part.mediaType}</span>
    </div>
  );
}
