/**
 * A cmdk filter that keeps an item only when every search term appears in its
 * value or keywords. cmdk's default fuzzy score lets "gem" match "gpt-5.1-mini",
 * which buries the model you meant in a long list.
 */
export function termFilter(value: string, search: string, keywords?: string[]): number {
  const terms = search.toLowerCase().split(/\s+/).filter(Boolean);
  if (terms.length === 0) return 1;
  const hay = [value, ...(keywords ?? [])].join(" ").toLowerCase();
  return terms.every((t) => hay.includes(t)) ? 1 : 0;
}
