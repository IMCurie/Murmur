import { describe, expect, it } from "vitest";
import type { RemoteCandidate } from "../../bridge/mygo";
import { matchesSkill } from "./SkillsTab";
import { defaultSelection, looksLikeSource, shortCommit, skillsShSource } from "./skillRemote";

const cand = (relPath: string, extra: Partial<RemoteCandidate> = {}): RemoteCandidate => ({
  relPath,
  installed: false,
  preview: { skill: { name: relPath, description: "", dir: "", source: "installed", enabled: true, hasScripts: false }, files: [], hasScripts: false },
  ...extra,
});

describe("skillRemote", () => {
  it("builds a one-skill source from a skills.sh hit", () => {
    expect(skillsShSource({ source: "vercel-labs/agent-skills", name: "react" })).toBe("vercel-labs/agent-skills@react");
  });

  it("preselects only installable candidates", () => {
    const sel = defaultSelection([cand("a"), cand("b", { installed: true }), cand("c", { error: "bad" })]);
    expect([...sel]).toEqual(["a"]);
  });

  it("recognizes the source spellings the backend accepts", () => {
    for (const ok of [
      "owner/repo",
      "owner/repo@skill",
      "owner/repo/skills/pdf",
      "https://github.com/o/r/tree/main/x",
      "github.com/o/r",
      "https://skills.sh/o/r/s",
      "npx skills add o/r",
    ]) {
      expect(looksLikeSource(ok), ok).toBe(true);
    }
    for (const bad of ["", "   ", "repo", "https://gitlab.com/o/r", "two words/repo"]) {
      expect(looksLikeSource(bad), bad).toBe(false);
    }
  });

  it("shortens commits", () => {
    expect(shortCommit("18e8440f8e9eebe072fe1617bf19af957e942a97")).toBe("18e8440");
  });
});

describe("matchesSkill", () => {
  const sk = { name: "vercel-react-best-practices", description: "Performance guidelines", origin: { source: "vercel-labs/agent-skills" } };
  it("matches every term across name, description and origin", () => {
    expect(matchesSkill(sk, "react perf")).toBe(true);
    expect(matchesSkill(sk, "VERCEL-LABS")).toBe(true);
    expect(matchesSkill(sk, "react pdf")).toBe(false);
    expect(matchesSkill({ name: "pdf", description: "" }, "pdf")).toBe(true);
  });
});
