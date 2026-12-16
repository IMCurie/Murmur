import { useEffect, useRef } from "react";
import type { ArtifactKind } from "../../bridge/mygo";
import { cn } from "../../ui/cn";
import { ARTIFACT_SANDBOX_ATTR, buildArtifactSrcDoc } from "./sandbox";

/** Kinds a browser can render from a cut-off prefix; React and Mermaid need the whole source. */
export function isLivePreviewable(kind: ArtifactKind | undefined): boolean {
  return kind === undefined || kind === "html" || kind === "svg" || kind === "markdown";
}

/** How often the page being written is drawn again. */
const REFRESH_MS = 200;

export const LIVE_SOURCE = "chatbot-artifact-live";

/**
 * The frame's side: each document the parent sends replaces the head and body
 * in place. Nothing reloads, so nothing flashes and the reader keeps their
 * place, and scripts in it stay inert: a parsed document's scripts never run.
 */
const RECEIVER = `<script>(function(){
var parser = new DOMParser();
function copyAttrs(from, to) {
  for (var i = to.attributes.length - 1; i >= 0; i--) to.removeAttribute(to.attributes[i].name);
  for (var j = 0; j < from.attributes.length; j++) to.setAttribute(from.attributes[j].name, from.attributes[j].value);
}
function adopt(nodes) {
  return Array.prototype.map.call(nodes, function (n) { return document.importNode(n, true); });
}
addEventListener("message", function (e) {
  var d = e.data;
  if (e.source !== parent || !d || d.source !== "${LIVE_SOURCE}" || typeof d.html !== "string") return;
  var next = parser.parseFromString(d.html, "text/html");
  copyAttrs(next.documentElement, document.documentElement);
  copyAttrs(next.body, document.body);
  document.head.replaceChildren.apply(document.head, adopt(next.head.childNodes));
  document.body.replaceChildren.apply(document.body, adopt(next.body.childNodes));
});
})();</script>`;

const SHELL = buildArtifactSrcDoc("html", "<!doctype html><html><head></head><body></body></html>", RECEIVER);

/**
 * The artifact as it is being written, drawn from what has arrived so far
 * into one frame that is patched, not reloaded.
 */
export function LivePreview({ content, kind, className }: { content: string; kind?: ArtifactKind; className?: string }) {
  const frame = useRef<HTMLIFrameElement | null>(null);
  const ready = useRef(false);
  const sent = useRef("");
  const latest = useRef({ content, kind });
  latest.current = { content, kind };

  const send = useRef(() => {
    const win = frame.current?.contentWindow;
    const { content: next, kind: k } = latest.current;
    if (!ready.current || !win || next === sent.current || !next.trim()) return;
    sent.current = next;
    win.postMessage({ source: LIVE_SOURCE, html: buildArtifactSrcDoc(k ?? "html", next) }, "*");
  }).current;

  useEffect(() => {
    const timer = window.setInterval(send, REFRESH_MS);
    return () => window.clearInterval(timer);
  }, [send]);

  return (
    <div data-testid="artifact-live-preview" className={cn("relative h-full w-full", className)}>
      <iframe
        ref={frame}
        title="Live preview"
        sandbox={ARTIFACT_SANDBOX_ATTR}
        referrerPolicy="no-referrer"
        srcDoc={SHELL}
        onLoad={() => {
          ready.current = true;
          sent.current = "";
          send();
        }}
        className="absolute inset-0 h-full w-full border-0 bg-white dark:bg-[#1c1c1b]"
      />
    </div>
  );
}
