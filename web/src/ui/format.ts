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
