import { useEffect, useState } from "react";
import { cn } from "../ui/cn";

/** Time since it mounted, from the first whole second: "18s", "1m 12s". */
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
      {s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${s % 60}s`}
    </span>
  ) : null;
}
