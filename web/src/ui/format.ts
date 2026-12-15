const pluralRules = new Intl.PluralRules();
const integer = new Intl.NumberFormat();
const compact = new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 });

/** "1 server", "0 servers", "1,284 servers". */
export function count(n: number, one: string, other: string): string {
  return `${integer.format(n)} ${pluralRules.select(n) === "one" ? one : other}`;
}

/** 1048576 → "1M", 400000 → "400K". */
export function compactNumber(n: number): string {
  return compact.format(n);
}

/** The first user-perceived character, uppercased: emoji and accented letters stay whole. */
export function initial(name: string): string {
  const trimmed = name.trim();
  if (!trimmed) return "?";
  const first = new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(trimmed)[Symbol.iterator]().next().value;
  return (first?.segment ?? trimmed[0]!).toUpperCase();
}

/** Model display names are optional: fall back to the model id. */
export function modelLabel(m: { displayName?: string; ref: { model: string } }): string {
  return m.displayName?.trim() || m.ref.model;
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" });

/** "just now", "5 minutes ago", "yesterday", "3 weeks ago". */
export function relativeTime(iso: string, now = Date.now()): string {
  const seconds = Math.round((new Date(iso).getTime() - now) / 1000);
  const abs = Math.abs(seconds);
  if (!Number.isFinite(seconds)) return "";
  if (abs < 45) return "just now";
  const steps: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ["minute", 60],
    ["hour", 3600],
    ["day", 86400],
    ["week", 604800],
    ["month", 2629800],
    ["year", 31557600],
  ];
  let unit: Intl.RelativeTimeFormatUnit = "minute";
  let size = 60;
  for (const [u, s] of steps) {
    if (abs >= s) [unit, size] = [u, s];
  }
  return relative.format(Math.round(seconds / size), unit);
}

/** "Good morning" before noon, "Good afternoon" until 6pm, then "Good evening". */
export function greeting(date = new Date()): string {
  const h = date.getHours();
  if (h >= 5 && h < 12) return "Good morning";
  if (h >= 12 && h < 18) return "Good afternoon";
  return "Good evening";
}
