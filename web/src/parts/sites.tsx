import { cn } from "../ui/cn";

/** "docs.python.org" from a URL; the URL itself if it has no host. */
export function hostOf(url: string): string {
  try {
    return new URL(url).host.replace(/^www\./, "");
  } catch {
    return url;
  }
}

/** A site's first letter in a small tile: which site, without fetching its icon. */
export function SiteMark({ host, className }: { host: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn("flex h-4 w-4 shrink-0 items-center justify-center rounded-[4px] bg-sunken text-[9.5px] font-semibold text-fg-2 uppercase", className)}
    >
      {host.charAt(0)}
    </span>
  );
}
