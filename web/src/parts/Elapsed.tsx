import { useEffect, useState } from "react";
import { cn } from "../ui/cn";

/** Seconds since it mounted, from the first whole second: "18s". */
export function Elapsed({ prefix = "", className }: { prefix?: string; className?: string }) {
  const [start] = useState(() => Date.now());
  const [now, setNow] = useState(start);
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, []);
  const s = Math.floor((now - start) / 1000);
  return s >= 1 ? (
    <span className={cn("tabular shrink-0 text-fg-3", className)}>
      {prefix}
      {s}s
    </span>
  ) : null;
}
