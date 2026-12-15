import type { RemoteCandidate, SkillsShResult } from "../../bridge/mygo";

/** The source string that installs exactly one skills.sh result. */
export function skillsShSource(r: Pick<SkillsShResult, "source" | "name">): string {
  return `${r.source}@${r.name}`;
}

/** Candidates that can be installed: parsed cleanly and not already present. */
export function installable(c: RemoteCandidate): boolean {
  return !c.error && !c.installed;
}

/** Preselect every installable candidate. */
export function defaultSelection(candidates: RemoteCandidate[]): Set<string> {
  return new Set(candidates.filter(installable).map((c) => c.relPath));
}

/** A cheap check that the text could name a GitHub repo, before asking the backend. */
export function looksLikeSource(text: string): boolean {
  const t = text.trim().replace(/^(npx\s+)?skills\s+add\s+/, "");
  if (!t) return false;
  if (/^(https?:\/\/)?(www\.)?(github\.com|skills\.sh)\//i.test(t)) return true;
  return /^[\w.-]+\/[\w.-]+(\/[^\s@]+)*(@[\w.-]+)?$/.test(t);
}

/** "18e8440f8e…" → "18e8440". */
export function shortCommit(sha: string): string {
  return sha.slice(0, 7);
}
