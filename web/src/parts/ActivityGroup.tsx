import { AppWindow, BookOpen, ChevronRight, EyeOff, Lightbulb, Search, Sparkles, SquareTerminal, Wrench, type LucideIcon } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { useEffect, useState, type ReactNode } from "react";
import type { ArtifactKind } from "../bridge/mygo";
import { cn } from "../ui/cn";
import { ArtifactCard, KIND_NAME } from "./ArtifactCard";
import { ChangedFiles, CommandOutputBlock } from "./CommandCard";
import { Elapsed } from "./Elapsed";
import { renderMessagePart } from "./registry";
import { hostOf, SiteMark } from "./sites";
import { describeTool, ErrorNote, ToolDetails } from "./ToolCard";
import { normalizeToolPart, safeHttpUrl, type ArtifactPartData, type NormalizedToolPart, type PartRenderContext } from "./types";

type RawPart = { type?: string; state?: string; text?: string };
type Indexed = { raw: unknown; index: number };

export type Segment = { kind: "group"; key: string; parts: Indexed[] } | { kind: "part"; key: string; raw: unknown; index: number };

const asPart = (raw: unknown) => (raw && typeof raw === "object" ? raw : {}) as RawPart;
const isReasoning = (raw: unknown) => asPart(raw).type === "reasoning";

/** Tools whose result is a thing to look at: a card in the reply, not a step. */
const CARD_TOOLS = new Set(["create_artifact", "update_artifact"]);

/** Thinking and tool calls: the work a reply does on its way to an answer. */
function isActivity(raw: unknown): boolean {
  if (isReasoning(raw)) return true;
  const tool = normalizeToolPart(raw);
  if (!tool || CARD_TOOLS.has(tool.toolName)) return false;
  // A request for approval needs the user, so it stays in view on its own.
  return tool.state !== "approval-requested";
}

function isCardTool(raw: unknown): boolean {
  const tool = normalizeToolPart(raw);
  return Boolean(tool && CARD_TOOLS.has(tool.toolName));
}

/** Parts that render nothing in place. A saved artifact's card is drawn by its tool call. */
function isOutOfFlow(raw: unknown): boolean {
  const t = asPart(raw).type;
  return t === "step-start" || t === "source-url" || t === "data-artifact" || t === "data-thought";
}

/**
 * What the app adds to a thought: how long it took, and a short line per
 * stretch of it, with the stretch itself (`sources`, one per line) when the
 * app recorded where each one begins.
 */
export type ThoughtInfo = { durationMs?: number; lines: string[]; sources?: string[] };

type ThoughtData = { index?: unknown; durationMs?: unknown; lines?: unknown; starts?: unknown };

/** The stretch of `text` each line sums up: from its start to the next one's, in code points. */
function stretches(text: string, starts: unknown, count: number): string[] | undefined {
  if (!Array.isArray(starts) || starts.length !== count || count === 0) return undefined;
  const chars = Array.from(text);
  const ok = starts.every((s, i) => typeof s === "number" && s >= 0 && s <= chars.length && (i === 0 || s >= (starts[i - 1] as number)));
  if (!ok) return undefined;
  return starts.map((s: number, i) => chars.slice(s, (starts[i + 1] as number | undefined) ?? chars.length).join("").trim());
}

/**
 * Each thought's info, by the thought's index in the parts. The app tells
 * thoughts apart by their order among the message's reasoning parts.
 */
export function thoughtInfos(parts: readonly unknown[]): Map<number, ThoughtInfo> {
  const byOrdinal = new Map<number, ThoughtData>();
  for (const raw of parts) {
    const p = raw as { type?: string; data?: ThoughtData };
    if (p?.type === "data-thought" && typeof p.data?.index === "number") byOrdinal.set(p.data.index, p.data);
  }
  const out = new Map<number, ThoughtInfo>();
  let ordinal = 0;
  parts.forEach((raw, index) => {
    if (!isReasoning(raw)) return;
    const data = byOrdinal.get(ordinal++);
    if (!data) return;
    const lines = Array.isArray(data.lines) ? data.lines.map((l) => (typeof l === "string" ? l.trim() : "")) : [];
    const sources = stretches(asPart(raw).text ?? "", data.starts, lines.length);
    const keep = lines.map((l) => l !== "");
    out.set(index, {
      durationMs: typeof data.durationMs === "number" ? data.durationMs : undefined,
      lines: lines.filter((_, i) => keep[i]),
      sources: sources?.filter((_, i) => keep[i]),
    });
  });
  return out;
}

/** "4s", "1m 12s", "1h 23m"; under a second reads as a moment. */
export function formatDuration(ms: number): string {
  const s = Math.round(ms / 1000);
  if (s < 1) return "a moment";
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m${s % 60 ? ` ${s % 60}s` : ""}`;
  const m = Math.round(s / 60);
  return `${Math.floor(m / 60)}h${m % 60 ? ` ${m % 60}m` : ""}`;
}

/** Splits a reply into runs of activity, each shown as one line, and everything else. */
export function segmentParts(parts: readonly unknown[]): Segment[] {
  const out: Segment[] = [];
  let group: Indexed[] | null = null;
  parts.forEach((raw, index) => {
    if (isOutOfFlow(raw)) return;
    if (isActivity(raw)) {
      if (!group) {
        group = [];
        out.push({ kind: "group", key: `g${index}`, parts: group });
      }
      group.push({ raw, index });
      return;
    }
    // Whitespace between steps does not split them.
    const p = asPart(raw);
    if (p.type === "text" && !p.text?.trim()) return;
    group = null;
    out.push({ kind: "part", key: `p${index}`, raw, index });
  });
  return out;
}

// ---------------------------------------------------------------------------
// What a step says

const RUNNING = new Set(["streaming", "input-streaming", "input-available", "approval-responded"]);
const isRunning = (raw: unknown) => RUNNING.has(asPart(raw).state ?? "");

const clean = (s: string) => s.replace(/[*_`#>]/g, "").replace(/\s+/g, " ").trim();
const HEADING_LINE = /^\s*\*\*(.+?)\*\*\s*$/;
/**
 * Where a sentence ends: . ! ? before a space or the end, so a URL or "v1.2"
 * stays whole, or any CJK full stop.
 */
const SENTENCE_END = /[.!?]+["')\]]*(?=\s|$)|[。！？]+/g;
/** A title says enough once it is this long; a shorter opening takes the next sentence too. */
const TITLE_ENOUGH = 30;

function headings(text: string): string[] {
  return text
    .split("\n")
    .map((line) => HEADING_LINE.exec(line)?.[1])
    .filter((h): h is string => Boolean(h));
}

/** The finished sentences of a paragraph, and what is left after them. */
function sentences(paragraph: string): { done: string[]; rest: string } {
  const done: string[] = [];
  let from = 0;
  for (const m of paragraph.matchAll(SENTENCE_END)) {
    const end = m.index + m[0].length;
    const s = paragraph.slice(from, end).trim();
    if (s) done.push(s);
    from = end;
  }
  return { done, rest: paragraph.slice(from).trim() };
}

/** Length as read: a CJK character says about as much as two Latin letters. */
const width = (s: string) => s.length + (s.match(/[\u3000-\u9fff\uac00-\ud7af\uff00-\uffef]/g)?.length ?? 0);

/** "https://github.com/a/b/" reads as "github.com/a/b". */
const shortenUrls = (s: string) => s.replace(/\bhttps?:\/\/(?:www\.)?([^\s)]+?)\/?(?=[\s),.;!?]*(?:\s|$))/g, "$1");

/**
 * The opening of a thought as a short line: its first sentence, with the next
 * one when the first is too short to say much ("The user ref'd the repo." →
 * "… Let me build a landing page."). `finished` counts an unfinished last
 * sentence too, for a thought that is done.
 */
function opening(text: string, finished: boolean): string {
  const paragraph = text.trim().split(/\n\s*\n|\n/)[0] ?? "";
  const { done, rest } = sentences(paragraph);
  const all = finished && rest ? [...done, rest] : done;
  let out = "";
  for (const s of all.slice(0, 2)) {
    out = !out ? s : /[。！？]$/.test(out) ? out + s : `${out} ${s}`;
    if (width(out) >= TITLE_ENOUGH) break;
  }
  return clean(shortenUrls(out));
}

/** Whether a thought's title is all of it, so opening it would only say it again. */
export function titleSaysAll(text: string): boolean {
  return !headings(text).length && thoughtTitle(text) === clean(shortenUrls(text));
}

/** The thought's opening line, which is what it set out to do. */
export function thoughtTitle(text: string): string {
  const heading = headings(text)[0];
  return heading ? clean(heading) : opening(text, true);
}

/**
 * What a thought in progress is about. It moves on only at a new heading, which
 * marks a new line of thought; without headings it keeps the opening sentence,
 * so the line reads steadily instead of changing with every sentence.
 */
export function thoughtNow(text: string): string {
  const hs = headings(text);
  return hs.length ? clean(hs[hs.length - 1]!) : opening(text, false);
}

export type Step = { done: string; doing: string; object?: string; mono?: boolean };

function field(v: unknown, key: string): string | undefined {
  const x = v && typeof v === "object" ? (v as Record<string, unknown>)[key] : undefined;
  return typeof x === "string" && x ? x : undefined;
}

function shortUrl(raw: string): string {
  try {
    const u = new URL(raw);
    return (u.host + (u.pathname === "/" ? "" : u.pathname)).replace(/^www\./, "");
  } catch {
    return raw;
  }
}

/** A tool call as a verb and its object: "Fetched  example.com/docs". */
export function describeStep(part: NormalizedToolPart): Step {
  const { input, output } = part;
  switch (part.toolName) {
    case "web_fetch": {
      const url = field(input, "url");
      return { done: "Fetched", doing: "Fetching", object: url ? shortUrl(url) : "a page" };
    }
    case "web_search":
      return { done: "Searched", doing: "Searching", object: field(input, "query") ?? "the web" };
    case "load_skill":
      return { done: "Used skill", doing: "Loading skill", object: field(input, "name") ?? field(output, "name") };
    case "read_skill_file":
      return { done: "Read", doing: "Reading", object: field(input, "path") ?? field(input, "name"), mono: true };
    case "run_command": {
      // A command the model described reads as what it does, like a sentence.
      const description = field(input, "description");
      if (description) return { done: "", doing: "", object: description };
      return { done: "Ran", doing: "Running", object: field(input, "command") ?? "a command", mono: true };
    }
  }
  const { server, action } = describeTool(part.title || part.toolName);
  return server ? { done: "Used", doing: "Using", object: `${server} · ${action}` } : { done: action, doing: action };
}

const plural = (n: number, one: string, many: string) => (n === 1 ? one : many.replace("#", String(n)));

// ---------------------------------------------------------------------------
// Pieces

function Chevron({ open }: { open: boolean }) {
  return (
    <ChevronRight
      aria-hidden
      className={cn(
        "ml-0.5 h-3.5 w-3.5 shrink-0 text-fg-4 transition-transform duration-200 ease-[var(--ease-out)] group-hover/step:text-fg-3",
        open && "rotate-90",
      )}
    />
  );
}

function Collapse({ open, children }: { open: boolean; children: ReactNode }) {
  // MotionConfig's reducedMotion drops transforms but not height: with Reduce Motion
  // on, the section fades in at its full height instead of sliding the reply down.
  const reduce = useReducedMotion();
  const closed = reduce ? { opacity: 0 } : { height: 0, opacity: 0 };
  return (
    <AnimatePresence initial={false}>
      {open && (
        <motion.div
          initial={closed}
          animate={{ height: "auto", opacity: 1 }}
          exit={closed}
          transition={{ type: "spring", bounce: 0, duration: 0.26 }}
          className="overflow-hidden"
        >
          {children}
        </motion.div>
      )}
    </AnimatePresence>
  );
}

/** A thought's line: its newest summary line if it has one, else from its own words. */
function thoughtLine(text: string, info: ThoughtInfo | undefined, live = false): string {
  const last = info?.lines[info.lines.length - 1];
  if (last) return last;
  return live ? thoughtNow(text) : thoughtTitle(text);
}
/** What a tool call was given and what it returned. */
function StepDetails({ tool, ctx }: { tool: NormalizedToolPart; ctx: PartRenderContext }) {
  if (tool.toolName === "run_command")
    return (
      <>
        <CommandOutputBlock part={tool} />
        {tool.errorText && <ErrorNote>{tool.errorText}</ErrorNote>}
      </>
    );
  return <ToolDetails part={tool} ctx={ctx} />;
}

// ---------------------------------------------------------------------------
// What the work came to

export type WorkCounts = { searches: number; pages: number; artifacts: number; commands: number };

/** How many searches, pages read, artifacts made and commands run: the work at a glance. */
export function countWork(parts: readonly unknown[]): WorkCounts {
  const counts = { searches: 0, pages: 0, artifacts: 0, commands: 0 };
  const made = new Set<string>();
  for (const raw of parts) {
    // A saved artifact counts even without its tool call, as in older replies.
    const saved = asPart(raw).type === "data-artifact" ? (raw as ArtifactPartData).data?.artifactId : undefined;
    if (saved) made.add(saved);
    const tool = normalizeToolPart(raw);
    // What failed or was refused did not happen.
    if (!tool || tool.state === "output-error" || tool.state === "output-denied") continue;
    if (tool.toolName === "web_search") counts.searches++;
    else if (tool.toolName === "web_fetch") counts.pages++;
    else if (tool.toolName === "run_command") counts.commands++;
    else if (CARD_TOOLS.has(tool.toolName)) made.add(field(tool.output, "artifactId") ?? field(tool.input, "artifactId") ?? tool.toolCallId);
  }
  counts.artifacts = made.size;
  return counts;
}

const COUNTED: [keyof WorkCounts, LucideIcon, string, string][] = [
  ["searches", Search, "search", "searches"],
  ["pages", BookOpen, "page", "pages"],
  ["artifacts", AppWindow, "artifact", "artifacts"],
  ["commands", SquareTerminal, "command", "commands"],
];

function Counts({ counts }: { counts: WorkCounts }) {
  const shown = COUNTED.filter(([k]) => counts[k] > 0);
  if (!shown.length) return null;
  return (
    <span data-testid="work-counts" className="ml-1 inline-flex shrink-0 items-center gap-3">
      {shown.map(([k, Icon, one, many]) => (
        <span key={k} className="inline-flex items-center gap-1 text-fg-3">
          <Icon aria-hidden className="h-3.5 w-3.5" />
          <span className="tabular text-fg-2">
            {counts[k]}
            <span className="sr-only"> {counts[k] === 1 ? one : many}</span>
          </span>
        </span>
      ))}
    </span>
  );
}

// ---------------------------------------------------------------------------
// The work as rounds. Each time the model thinks, maybe says a word, and makes
// its calls is one round: one line that says what the round did, with what it
// used under the line. The rounds hang off one hairline; the answer is outside it.

type Thought = { key: string; text: string; info?: ThoughtInfo; live: boolean };
type CallKind = "search" | "read" | "made" | "step";
type Call = { kind: CallKind; key: string; tool: NormalizedToolPart; live: boolean };
export type Turn = { key: string; thoughts: Thought[]; notes: Indexed[]; calls: Call[]; others: Indexed[]; live: boolean };

const callKind = (tool: NormalizedToolPart): CallKind =>
  tool.toolName === "web_search" ? "search" : tool.toolName === "web_fetch" ? "read" : CARD_TOOLS.has(tool.toolName) ? "made" : "step";

/** For each part, the index of the step-start it comes after, or -1. */
export function stepsOf(parts: readonly unknown[]): number[] {
  let step = -1;
  return parts.map((raw, i) => (asPart(raw).type === "step-start" ? (step = i) : step));
}

/** A round of calls alone, with no thinking or words of its own. */
const bare = (t: Turn) => !t.thoughts.length && !t.notes.length && !t.others.length;

/** The one kind of call a round made, if it made only one kind. */
function onlyKind(t: Turn): CallKind | undefined {
  const kinds = new Set(t.calls.map((c) => c.kind));
  return kinds.size === 1 ? t.calls[0]!.kind : undefined;
}

/**
 * A reply's work as rounds. A round starts where the model starts a new step,
 * or where it thinks or speaks again after its calls. A step of calls alone
 * joins the round before it, which planned it; after a round that was calls
 * alone too, it joins only if it made the same kind of call, so twelve
 * searches one by one are one round. `working` marks the last round as the
 * one going on, even between its calls.
 */
export function workTurns(
  entries: readonly Indexed[],
  steps: readonly number[],
  busy: boolean,
  working: boolean,
  infos?: Map<number, ThoughtInfo>,
): Turn[] {
  const turns: Turn[] = [];
  let cur: Turn | null = null;
  let step: number | undefined;
  const flush = () => {
    const t = cur;
    cur = null;
    if (!t || !(t.thoughts.length || t.notes.length || t.calls.length || t.others.length)) return;
    const prev = turns.at(-1);
    if (prev && bare(t) && (!bare(prev) || (onlyKind(prev) !== undefined && onlyKind(prev) === onlyKind(t)))) prev.calls.push(...t.calls);
    else turns.push(t);
  };
  for (const { raw, index } of entries) {
    const p = asPart(raw);
    const tool = normalizeToolPart(raw);
    const talks = isReasoning(raw) || p.type === "text";
    if (cur && (steps[index] !== step || (talks && (cur as Turn).calls.length > 0))) flush();
    step = steps[index];
    const t: Turn = (cur ??= { key: `t${index}`, thoughts: [], notes: [], calls: [], others: [], live: false });
    const key = `c${index}`;
    // A part left running by a reply that stopped is not running any more.
    const live = busy && isRunning(raw);
    if (isReasoning(raw)) {
      const info = infos?.get(index);
      // A thought with no words still took time: the model kept its reasoning to itself.
      if (p.text?.trim() || live || info?.durationMs !== undefined) t.thoughts.push({ key, text: p.text ?? "", info, live });
    } else if (p.type === "text") {
      if (p.text?.trim()) t.notes.push({ raw, index });
    } else if (tool) t.calls.push({ kind: callKind(tool), key, tool, live });
    else t.others.push({ raw, index });
  }
  flush();
  turns.forEach((t, i) => {
    t.live = t.thoughts.some((x) => x.live) || t.calls.some((c) => c.live) || (working && i === turns.length - 1);
  });
  return turns;
}

/** How long a round thought, when the app timed all of it. */
function thinkMs(t: Turn): number | undefined {
  if (!t.thoughts.length || t.thoughts.some((x) => x.info?.durationMs === undefined)) return undefined;
  return t.thoughts.reduce((ms, x) => ms + (x.info?.durationMs ?? 0), 0);
}

/** A round whose thinking the model kept to itself. */
const hidden = (t: Turn) => t.thoughts.length > 0 && t.thoughts.every((x) => !x.text.trim() && !x.live);

const noStop = (s: string) => s.replace(/(?<!\.)[.。]$/, "");

/** The model's words on its way, as a round's title. */
const saidTitle = (note: Indexed) => noStop(lastSentence(asPart(note.raw).text ?? ""));

/**
 * What a round is titled by, first that it has: what the model said on its
 * way, the app's newest note on its thinking, the newest heading of its
 * thinking, then its calls. A round that only thought says for how long. The
 * raw opening of a thought is never a title: it is rambling as often as not.
 */
type Title = { from: "said" | "note" | "heading"; text: string } | { from: "calls" } | { from: "time"; text: string };

export function turnTitle(t: Turn): Title {
  const note = t.notes.at(-1);
  if (note) {
    const said = saidTitle(note);
    if (said) return { from: "said", text: said };
  }
  for (const x of [...t.thoughts].reverse()) {
    const line = x.info?.lines.at(-1);
    if (line) return { from: "note", text: line };
  }
  for (const x of [...t.thoughts].reverse()) {
    const h = headings(x.text).at(-1);
    if (h) return { from: "heading", text: clean(h) };
  }
  if (t.calls.length) return { from: "calls" };
  const ms = thinkMs(t);
  return { from: "time", text: t.live ? "Thinking" : ms === undefined ? "Thought" : `Thought for ${formatDuration(ms)}` };
}

/** The calls a title made of calls names: every search or page read of the first call's kind, or that one call. */
function titledCalls(t: Turn): Call[] {
  const first = t.calls[0];
  if (!first) return [];
  return first.kind === "search" || first.kind === "read" ? t.calls.filter((c) => c.kind === first.kind) : [first];
}

const linkProps = { target: "_blank", rel: "noopener noreferrer" } as const;

type Site = { host: string; url: string; pages: string[]; state: "done" | "failed" | "live"; key: string };

/** The pages read, one per site in the order first read, a site's pages counted; one that failed or is loading stands apart. */
function sitesOf(reads: Call[]): Site[] {
  const out: Site[] = [];
  for (const { tool, live } of reads) {
    const url = field(tool.input, "url") ?? "";
    const host = hostOf(url);
    const state = live ? "live" : tool.state === "output-error" ? "failed" : "done";
    const page = field(tool.output, "title") ?? url;
    const same = state === "done" ? out.find((s) => s.host === host && s.state === "done") : undefined;
    if (same) same.pages.push(page);
    else out.push({ host, url, pages: [page], state, key: tool.toolCallId });
  }
  return out;
}

function SiteItem({ site, plain = false }: { site: Site; plain?: boolean }) {
  const failed = site.state === "failed";
  const inner = (
    <>
      <SiteMark host={site.host} className={cn("h-3.5 w-3.5 rounded-[3.5px] text-[8.5px]", failed && "opacity-50")} />
      <span className={cn("min-w-0 truncate", site.state === "live" && "text-shimmer", failed && "line-through decoration-fg-4")}>{site.host}</span>
      {site.pages.length > 1 && <span className="tabular text-fg-3">{site.pages.length}</span>}
    </>
  );
  if (plain)
    return (
      <span data-testid="read-site" className={cn("inline-flex max-w-full min-w-0 items-center gap-1.5", failed ? "text-fg-3" : "text-fg-2")}>
        {inner}
      </span>
    );
  return (
    <a
      data-testid="read-site"
      href={safeHttpUrl(site.url) ?? undefined}
      {...linkProps}
      title={failed ? `Couldn't open ${site.url}` : site.pages.join("\n")}
      className={cn("focus-ring inline-flex max-w-full min-w-0 cursor-default items-center gap-1.5 rounded-[3px] transition-colors", failed ? "text-fg-3" : "text-fg-2 hover:text-fg")}
    >
      {inner}
    </a>
  );
}

const STEP_ICON: Record<string, LucideIcon> = { run_command: SquareTerminal, load_skill: Sparkles, read_skill_file: Sparkles };

/** One thing a round used, a small icon before it. */
function Item({ icon: Icon, children, title, testId, strike = false }: { icon: LucideIcon; children: ReactNode; title?: string; testId?: string; strike?: boolean }) {
  return (
    <span data-testid={testId} title={title} className="inline-flex max-w-full min-w-0 items-center gap-[5px]">
      <Icon aria-hidden className="h-3 w-3 shrink-0" strokeWidth={2} />
      <span className={cn("min-w-0 truncate", strike ? "text-fg-3 line-through decoration-fg-4" : "text-fg-2")}>{children}</span>
    </span>
  );
}

/** A call as one item: what it searched, made or did. Pages read are drawn by site, not here. */
function CallItem({ call, ctx, plain = false }: { call: Call; ctx: PartRenderContext; plain?: boolean }) {
  const { tool, live } = call;
  const failed = tool.state === "output-error";
  if (call.kind === "search") {
    const query = field(tool.input, "query") ?? "the web";
    return (
      <Item icon={Search} testId="search-item" strike={failed} title={failed ? (tool.errorText ?? "Couldn't search") : undefined}>
        <span className={cn(live && "text-shimmer")}>{query}</span>
      </Item>
    );
  }
  if (call.kind === "made") {
    const title = field(tool.output, "title") ?? field(tool.input, "title") ?? "an artifact";
    const kind = (field(tool.output, "kind") ?? field(tool.input, "kind")) as ArtifactKind | undefined;
    const id = field(tool.output, "artifactId");
    const version = (tool.output as { version?: unknown } | undefined)?.version;
    const update = tool.toolName === "update_artifact";
    if (live || !id || failed || plain)
      return (
        <Item icon={AppWindow} testId={`step-${tool.toolName}`} strike={failed} title={failed ? (update ? "Couldn't update" : "Couldn't create") : undefined}>
          <span className={cn(live && "text-shimmer")}>{title}</span>
        </Item>
      );
    return (
      <button
        type="button"
        data-testid={`step-${tool.toolName}`}
        onClick={() => ctx.onOpenArtifact?.({ artifactId: id, version: typeof version === "number" ? version : 0, title, kind: kind ?? "html" })}
        title={`${update ? "Updated" : "Created"} · ${KIND_NAME[kind ?? "html"]}`}
        className="focus-ring inline-flex max-w-full min-w-0 cursor-default items-center gap-[5px] rounded-[3px] text-fg-2 transition-colors hover:text-fg"
      >
        <AppWindow aria-hidden className="h-3 w-3 shrink-0 text-fg-3" strokeWidth={2} />
        <span className="min-w-0 truncate">{title}</span>
      </button>
    );
  }
  const step = describeStep(tool);
  const words = [live ? step.doing : step.done, step.object].filter(Boolean).join(" ");
  return (
    <Item icon={STEP_ICON[tool.toolName] ?? Wrench} testId={`step-${tool.toolName}`} strike={failed} title={failed ? (tool.errorText ?? "Failed") : undefined}>
      <span className={cn(step.mono && "font-mono text-[12px]", live && "text-shimmer")}>{words}</span>
    </Item>
  );
}

/** Calls as items, with the pages read gathered by site where the first of them was read. */
function callItems(calls: Call[], ctx: PartRenderContext): ReactNode[] {
  const reads = calls.filter((c) => c.kind === "read");
  const out: ReactNode[] = [];
  let sitesDrawn = false;
  for (const call of calls) {
    if (call.kind !== "read") out.push(<CallItem key={call.key} call={call} ctx={ctx} />);
    else if (!sitesDrawn) {
      sitesDrawn = true;
      out.push(...sitesOf(reads).map((s) => <SiteItem key={s.key} site={s} />));
    }
  }
  return out;
}

/** A round titled by its calls: the verb, then what they searched, read, made or did. */
function CallsTitle({ calls, live, ctx, plain }: { calls: Call[]; live: boolean; ctx: PartRenderContext; plain: boolean }) {
  const first = calls[0]!;
  const verb =
    first.kind === "search"
      ? live
        ? "Searching"
        : "Searched"
      : first.kind === "read"
        ? live
          ? "Reading"
          : "Read"
        : first.kind === "made"
          ? first.tool.toolName === "update_artifact"
            ? live
              ? "Editing"
              : "Updated"
            : live
              ? "Writing"
              : "Created"
          : "";
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5">
      {verb && <span className={cn("shrink-0 text-fg-3", live && "text-shimmer")}>{verb}</span>}
      {first.kind === "search" ? (
        <span className="min-w-0 truncate">{calls.map((c) => field(c.tool.input, "query") ?? "the web").join(", ")}</span>
      ) : first.kind === "read" ? (
        sitesOf(calls).map((s) => <SiteItem key={s.key} site={s} plain={plain} />)
      ) : first.kind === "made" ? (
        <span className="min-w-0 truncate">{field(first.tool.output, "title") ?? field(first.tool.input, "title") ?? "an artifact"}</span>
      ) : (
        <CallItem call={first} ctx={ctx} plain={plain} />
      )}
    </span>
  );
}

/** The last lines of a thought still being written, the oldest fading out at the top. */
function Excerpt({ text }: { text: string }) {
  const tail = Array.from(text.replace(/\*\*/g, "").replace(/\s+/g, " ").trim()).slice(-360).join("");
  if (!tail) return null;
  return (
    <div aria-hidden data-testid="turn-excerpt" className={cn("mt-1.5 flex max-h-[63px] flex-col justify-end overflow-hidden", width(tail) > 120 && "mask-fade-top")}>
      <p className="text-[13px] leading-[21px] text-fg-3 [overflow-wrap:anywhere]">{tail}</p>
    </div>
  );
}

/** A thought's text cut where its headings are, each heading over what follows it. */
function byHeadings(text: string): { head?: string; body: string }[] {
  const out: { head?: string; body: string }[] = [];
  for (const line of text.trim().split("\n")) {
    const h = HEADING_LINE.exec(line)?.[1];
    const last = out.at(-1);
    if (h) out.push({ head: clean(h), body: "" });
    else if (last) last.body += `\n${line}`;
    else out.push({ body: line });
  }
  return out.map((b) => ({ ...b, body: b.body.trim() }));
}

/**
 * A thought opened, on a sunken panel: each of the app's notes over the
 * stretch of thinking it sums up, or the text cut at its own headings.
 */
function ThoughtBox({ text, info }: { text: string; info?: ThoughtInfo }) {
  const sources = info?.sources;
  const blocks = sources ? info.lines.map((head, i) => ({ head, body: (sources[i] ?? "").replace(/\*\*(.+?)\*\*/g, "$1") })) : byHeadings(text);
  return (
    <div
      data-testid="thought-body"
      className="max-h-64 overflow-y-auto rounded-[10px] bg-sunken py-2.5 pr-4 pl-3.5 text-[13px] leading-[1.7] text-fg-3 [overflow-wrap:anywhere]"
    >
      {blocks.map((b, i) => (
        <div key={i} className={cn(i > 0 && "mt-3")}>
          {b.head && <div className="text-[12px] leading-[18px] font-semibold text-fg-2">{b.head}</div>}
          {b.body && <p className={cn("whitespace-pre-wrap", b.head && "mt-0.5")}>{b.body}</p>}
        </div>
      ))}
    </div>
  );
}

type Found = { title?: string; url: string };

/** A search's results, from its output whichever way the tool returned them. */
function searchResults(output: unknown): Found[] | undefined {
  let out = output;
  if (typeof out === "string") {
    try {
      out = JSON.parse(out);
    } catch {
      return undefined;
    }
  }
  const list = Array.isArray(out) ? out : out && typeof out === "object" ? (out as { results?: unknown }).results : undefined;
  if (!Array.isArray(list)) return undefined;
  return list.flatMap((r) => {
    const url = field(r, "url");
    return url ? [{ url, title: field(r, "title") }] : [];
  });
}

function Results({ results }: { results: Found[] }) {
  return (
    <ul className="space-y-0.5">
      {results.map((r, i) => {
        const host = hostOf(r.url);
        return (
          <li key={`${r.url}-${i}`}>
            <a href={safeHttpUrl(r.url) ?? undefined} {...linkProps} title={r.url} className="group/link flex min-w-0 items-baseline gap-2 text-[13px] leading-5">
              <span className="min-w-0 truncate text-fg-2 transition-colors group-hover/link:text-fg">{r.title || host}</span>
              <span className="shrink-0 text-[12px] text-fg-3">{host}</span>
            </a>
          </li>
        );
      })}
    </ul>
  );
}

const DetailLabel = ({ children }: { children: ReactNode }) => <div className="mb-1 text-[12px] leading-[18px] text-fg-3">{children}</div>;

/** What a round opens to: its thinking, what it said that the title does not, search results, and each other call's detail. */
function turnDetail(t: Turn, title: Title, ctx: PartRenderContext, keyPrefix: string): ReactNode[] {
  const out: ReactNode[] = [];
  for (const x of t.thoughts) if (x.text.trim()) out.push(<ThoughtBox key={x.key} text={x.text} info={x.info} />);
  t.notes.forEach((note, i) => {
    // The words the title came from are not said twice.
    const last = i === t.notes.length - 1;
    if (last && title.from === "said" && title.text === noStop(clean(shortenUrls(asPart(note.raw).text ?? "")))) return;
    out.push(
      <div key={`n${note.index}`} className="work-note">
        {renderMessagePart(note.raw, `${keyPrefix}-${note.index}`, ctx)}
      </div>,
    );
  });
  for (const call of t.calls) {
    if (call.live) continue;
    if (call.kind === "search") {
      const results = searchResults(call.tool.output);
      if (!results?.length) continue;
      out.push(
        <div key={call.key}>
          <DetailLabel>
            {field(call.tool.input, "query") ?? "the web"} · {plural(results.length, "1 result", "# results")}
          </DetailLabel>
          <Results results={results} />
        </div>,
      );
    } else if (call.kind === "step") {
      const step = describeStep(call.tool);
      out.push(
        <div key={call.key}>
          <DetailLabel>{[step.done, step.object].filter(Boolean).join(" ")}</DetailLabel>
          <StepDetails tool={call.tool} ctx={ctx} />
        </div>,
      );
    }
  }
  for (const o of t.others) out.push(<div key={`o${o.index}`}>{renderMessagePart(o.raw, `${keyPrefix}-${o.index}`, ctx)}</div>);
  return out;
}

/** The line under a round's title: how long it thought when that says something, then what it used. */
function evidence(t: Turn, title: Title, ctx: PartRenderContext): ReactNode[] {
  const out: ReactNode[] = [];
  if (title.from === "time") {
    if (hidden(t))
      out.push(
        <Item key="hidden" icon={EyeOff}>
          <span className="text-fg-3">This model doesn’t share its reasoning</span>
        </Item>,
      );
    return out;
  }
  const ms = thinkMs(t);
  // Thinking alone, the time is all there is to say; before calls, only a long think is worth a word.
  if (ms !== undefined && !t.live && (!t.calls.length || ms >= 10_000))
    out.push(
      <Item key="thought" icon={Lightbulb}>
        <span className="tabular text-fg-3">{t.calls.length ? formatDuration(ms) : `Thought for ${formatDuration(ms)}`}</span>
      </Item>,
    );
  const named = title.from === "calls" ? new Set(titledCalls(t).map((c) => c.key)) : new Set<string>();
  out.push(...callItems(t.calls.filter((c) => !named.has(c.key)), ctx));
  return out;
}

function TurnRow({ turn, ctx, keyPrefix }: { turn: Turn; ctx: PartRenderContext; keyPrefix: string }) {
  const [open, setOpen] = useState(false);
  const title = turnTitle(turn);
  const detail = turn.live ? [] : turnDetail(turn, title, ctx, keyPrefix);
  const under = evidence(turn, title, ctx);
  const streaming = [...turn.thoughts].reverse().find((x) => x.live && x.text.trim());
  const head = (
    <>
      <span className={cn("min-w-0 flex-1 text-[14px] leading-5 text-fg-2 [overflow-wrap:anywhere]", title.from !== "calls" && "font-medium", detail.length > 0 && "group-hover/step:text-fg")}>
        {title.from === "calls" ? (
          <CallsTitle calls={titledCalls(turn)} live={turn.live} ctx={ctx} plain={detail.length > 0} />
        ) : (
          // A new title fades in, so the change reads as a step and not a flicker.
          <span key={title.text} className={cn("animate-[fade-in_220ms_var(--ease-out)] motion-reduce:animate-none", turn.live && "text-shimmer")}>
            {title.text}
          </span>
        )}
      </span>
      {(turn.live || detail.length > 0) && (
        <span className="inline-flex h-5 shrink-0 items-center gap-1.5 text-[12.5px] text-fg-3">
          {turn.live && <Elapsed />}
          {detail.length > 0 && <Chevron open={open} />}
        </span>
      )}
    </>
  );
  return (
    <li data-testid="work-turn" data-live={turn.live || undefined} className="min-w-0">
      {detail.length > 0 ? (
        <button
          type="button"
          data-testid="turn-title"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          className="group/step flex w-full cursor-default items-start gap-3 text-left"
        >
          {head}
        </button>
      ) : (
        <div data-testid="turn-title" className="flex items-start gap-3">
          {head}
        </div>
      )}
      {under.length > 0 && (
        <div data-testid="turn-evidence" className="mt-[5px] flex flex-wrap items-center gap-x-3.5 gap-y-1 text-[12.5px] leading-5 text-fg-3">
          {under}
        </div>
      )}
      {streaming && <Excerpt text={streaming.text} />}
      <Collapse open={open && detail.length > 0}>
        <div className="mt-2 mb-1 flex flex-col gap-2.5">{detail}</div>
      </Collapse>
    </li>
  );
}

function HiddenNote() {
  return (
    <div className="-mt-0.5 flex items-center gap-1.5 text-[12.5px] leading-5 text-fg-3">
      <EyeOff aria-hidden className="h-[13px] w-[13px] shrink-0" />
      This model doesn’t share its reasoning
    </div>
  );
}

function TurnList({ turns, ctx, keyPrefix }: { turns: Turn[]; ctx: PartRenderContext; keyPrefix: string }) {
  return (
    <ol data-testid="work-turns" className="mt-3 mb-1 ml-px flex flex-col gap-4 border-l border-line py-0.5 pl-4">
      {turns.map((t) => (
        <TurnRow key={t.key} turn={t} ctx={ctx} keyPrefix={keyPrefix} />
      ))}
    </ol>
  );
}

/**
 * A reply's work folded into one line. While the reply works, the line is open
 * to the rounds so far and says it is working; once the answer is being
 * written, or the reply is done, it folds, unless the user opened or closed it
 * themselves. Folded, it says what is happening now, or after, how long it
 * worked and what it did. A line with nothing to open is plain text.
 */
function WorkLine({
  busy,
  working,
  label,
  counts,
  live,
  note,
  children,
}: {
  busy: boolean;
  working: boolean;
  label: string;
  counts: WorkCounts;
  live: ReactNode;
  note?: ReactNode;
  children?: ReactNode;
}) {
  const [chosen, setChosen] = useState<boolean | null>(null);
  const open = Boolean(children) && (chosen ?? working);
  const content = (
    <>
      {/* While it works, the words themselves shimmer: nothing sits beside them, so the line
          starts where the reply's text does and stays put when "Worked for" takes over. */}
      {busy ? (
        <span className="flex min-w-0 items-center">{open && working ? <span className="text-shimmer">Working</span> : live}</span>
      ) : (
        <span className="tabular shrink-0">{label}</span>
      )}
      <Counts counts={counts} />
      {busy && <Elapsed className="ml-0.5" />}
      {children && <Chevron open={open} />}
    </>
  );
  const look = "flex max-w-full items-center gap-2 py-0.5 text-left text-[14px] text-fg-2";
  return (
    <div data-testid="worked-for" data-active={busy || undefined} className="my-3 first:mt-0">
      {children ? (
        <button type="button" onClick={() => setChosen(!open)} aria-expanded={open} className={cn(look, "group/step cursor-default transition-colors hover:text-fg")}>
          {content}
        </button>
      ) : (
        <div className={look}>{content}</div>
      )}
      {!children && note}
      <Collapse open={open}>{children}</Collapse>
    </div>
  );
}

/** Whether the reply so far ends in its own words, after which a quiet spell means hidden work. */
function lastIsText(segments: Segment[]): boolean {
  const last = segments[segments.length - 1];
  return last?.kind === "part" && asPart(last.raw).type === "text";
}

/** Something that changes whenever a reply grows. */
function progressOf(parts: readonly unknown[]): string {
  const last = asPart(parts[parts.length - 1]);
  return `${parts.length}:${last.type}:${last.text?.length ?? 0}:${last.state ?? ""}`;
}

/** How long a reply may go quiet before it says it is still working. */
export const STALL_MS = 1500;

/**
 * Dots at the end of a reply that has gone quiet after some text: the model
 * may be writing a long tool call that its provider only sends once it is
 * whole, and without this the reply would look stuck. `progress` changes
 * whenever anything new arrives, which hides the dots again.
 */
function StillWorking({ progress }: { progress: string }) {
  const [stalled, setStalled] = useState(false);
  useEffect(() => {
    setStalled(false);
    const t = window.setTimeout(() => setStalled(true), STALL_MS);
    return () => window.clearTimeout(t);
  }, [progress]);
  if (!stalled) return null;
  return (
    <div data-testid="still-working" className="my-3 flex items-center gap-1.5 py-0.5 text-[14px] text-fg-2">
      <span className="text-shimmer">Working</span>
      <Elapsed prefix="· " />
    </div>
  );
}

/** Artifacts the reply saved but has no tool call for, such as ones from older data. */
function orphanCards(parts: readonly unknown[]): ArtifactPartData[] {
  const drawn = new Set<string>();
  const cards = new Map<string, ArtifactPartData>();
  for (const raw of parts) {
    const tool = normalizeToolPart(raw);
    const id = tool && CARD_TOOLS.has(tool.toolName) ? field(tool.output, "artifactId") : undefined;
    if (id) drawn.add(id);
    if (asPart(raw).type === "data-artifact") {
      const card = raw as ArtifactPartData;
      if (card.data?.artifactId) cards.set(card.data.artifactId, card);
    }
  }
  return [...cards.values()].filter((c) => !drawn.has(c.data.artifactId));
}

/** Parts that stay in view when the work around them folds: what it made, and what needs the user. */
function staysInView(raw: unknown): boolean {
  if (isCardTool(raw) || asPart(raw).type === "file") return true;
  return normalizeToolPart(raw)?.state === "approval-requested";
}

/** Below this a sentence leans on the one before it ("Reading it first."), so the two go together. */
const STAGE_MIN_WIDTH = 32;

/**
 * The last sentence of what the model said on its way, which is usually what
 * it does next. Text still streaming is the answer and never gets here, so
 * the line moves a sentence at a time and not a word at a time.
 */
function lastSentence(text: string): string {
  const paragraph = text.trim().split(/\n+/).filter((l) => l.trim()).at(-1) ?? "";
  const { done, rest } = sentences(paragraph);
  if (rest) done.push(rest);
  const last = done.at(-1);
  if (!last) return "";
  const prev = done.at(-2);
  return clean(shortenUrls(prev && width(clean(last)) < STAGE_MIN_WIDTH ? `${prev} ${last}` : last));
}

/** A call put in a few words, for when the model has said nothing about what it is doing. */
function stepNow(tool: NormalizedToolPart): string {
  if (tool.toolName === "web_fetch") return `Reading ${hostOf(field(tool.input, "url") ?? "a page")}`;
  if (tool.toolName === "web_search") return `Searching “${field(tool.input, "query") ?? "the web"}”`;
  const step = describeStep(tool);
  return [step.doing, step.object].filter(Boolean).join(" ");
}

/**
 * What the line says while the reply works: the stage it is in, in the
 * model's own short words. That is the newest of a thought's note (or its
 * opening, before the first note) and the last sentence the model said on its
 * way. Before either, the call it is making, in a few words.
 */
export function stageNow(told: readonly Indexed[], infos: Map<number, ThoughtInfo>): string {
  for (let i = told.length - 1; i >= 0; i--) {
    const { raw, index } = told[i]!;
    const p = asPart(raw);
    const said = isReasoning(raw)
      ? thoughtLine(p.text ?? "", infos.get(index), isRunning(raw))
      : p.type === "text" && p.text?.trim()
        ? lastSentence(p.text)
        : "";
    if (said) return said;
  }
  const last = told.at(-1);
  const tool = last ? normalizeToolPart(last.raw) : null;
  return tool ? stepNow(tool) : "Thinking";
}

function StageLine({ text }: { text: string }) {
  // A new stage fades in, so the change reads as a step and not a flicker.
  return (
    <span key={text} title={text} className="min-w-0 truncate animate-[fade-in_220ms_var(--ease-out)] motion-reduce:animate-none">
      <span className="text-shimmer">{text}</span>
    </span>
  );
}

/** Past this much, or past a line break, words after the work are the answer and not a word on the way to more of it. */
const ANSWER_WIDTH = 120;

/**
 * Whether what follows the work is the answer: anything but words, or words
 * long enough to be one. A short sentence may yet turn out to be the model
 * saying what it does next, so the rounds stay open through it.
 */
function answerStarted(after: Segment[]): boolean {
  let said = "";
  for (const seg of after) {
    if (seg.kind !== "part") continue;
    const p = asPart(seg.raw);
    if (p.type !== "text") return true;
    said += p.text ?? "";
  }
  said = said.trim();
  return said.includes("\n") || width(said) >= ANSWER_WIDTH;
}

/** "Worked for 2m 25s" for work with calls; "Thought for 9s" for thinking alone. */
function workLabel(turns: Turn[], workedMs?: number): string {
  if (turns.some((t) => t.calls.length)) return workedMs === undefined ? "Worked" : `Worked for ${formatDuration(workedMs)}`;
  let ms: number | undefined = 0;
  for (const t of turns) {
    const m = thinkMs(t);
    ms = ms === undefined || m === undefined ? undefined : ms + m;
  }
  ms ??= workedMs;
  return ms === undefined ? "Thought" : `Thought for ${formatDuration(ms)}`;
}

/**
 * A reply's parts as it reads: everything up to its last run of thinking and
 * tools folds into one line that opens to its rounds, and the
 * answer after it stays in view, with the artifacts and files the work made
 * and anything waiting on the user. `workedMs` is how long a finished reply
 * worked, when known.
 */
export function renderAssistantParts(
  parts: readonly unknown[],
  keyPrefix: string,
  ctx: PartRenderContext,
  busy: boolean,
  workedMs?: number,
): ReactNode {
  const segments = segmentParts(parts);
  const infos = thoughtInfos(parts);
  let fold = 0;
  segments.forEach((seg, i) => {
    if (seg.kind === "group") fold = i + 1;
  });
  const told: Indexed[] = [];
  const kept: Indexed[] = [];
  for (const seg of segments.slice(0, fold)) {
    if (seg.kind === "group") told.push(...seg.parts);
    else {
      const entry = { raw: seg.raw, index: seg.index };
      if (staysInView(seg.raw)) kept.push(entry);
      // A card is told as a line in the work too; an approval or a file only in view.
      if (!staysInView(seg.raw) || isCardTool(seg.raw)) told.push(entry);
    }
  }
  const cards = [...kept, ...segments.slice(fold).flatMap((seg) => (seg.kind === "part" ? [{ raw: seg.raw, index: seg.index }] : []))].filter((k) =>
    isCardTool(k.raw),
  );
  const working = busy && !answerStarted(segments.slice(fold));
  const turns = workTurns(told, stepsOf(parts), busy, working, infos);
  // Thinking alone opens straight to the thinking, with no round around it to open again.
  const only = turns.length === 1 && !turns[0]!.live && !turns[0]!.calls.length && !turns[0]!.notes.length && !turns[0]!.others.length ? turns[0] : undefined;
  const shown = only?.thoughts.filter((x) => x.text.trim());
  const body = !only ? (
    <TurnList turns={turns} ctx={ctx} keyPrefix={keyPrefix} />
  ) : shown?.length ? (
    <div className="mt-2.5 mb-1 flex flex-col gap-2.5">
      {shown.map((x) => (
        <ThoughtBox key={x.key} text={x.text} info={x.info} />
      ))}
    </div>
  ) : null;
  // Thinking the model kept to itself has nothing to open: the line says so under it.
  const hiddenNote = only && !shown?.length ? <HiddenNote /> : undefined;
  return (
    <>
      {fold > 0 && (
        <WorkLine
          key={`${keyPrefix}-work`}
          busy={busy}
          working={working}
          label={workLabel(turns, workedMs)}
          // The whole reply's work, with an artifact made after the last step too.
          counts={countWork(parts)}
          live={busy ? <StageLine text={stageNow(told, infos)} /> : null}
          note={hiddenNote}
        >
          {body}
        </WorkLine>
      )}
      {kept.filter((k) => !isCardTool(k.raw)).map((k) => renderMessagePart(k.raw, `${keyPrefix}-${k.index}`, ctx))}
      {/* Files a command made are results, so they stay in view when the steps fold. */}
      {told
        .map((t) => normalizeToolPart(t.raw))
        .filter((t) => t?.toolName === "run_command")
        .map((t) => (
          <ChangedFiles key={t!.toolCallId} conversationId={ctx.conversationId} part={t!} />
        ))}
      {segments.slice(fold).map((seg) => (seg.kind === "part" && !isCardTool(seg.raw) ? renderMessagePart(seg.raw, `${keyPrefix}-${seg.index}`, ctx) : null))}
      {/* What the work made comes after the answer that tells of it. */}
      {cards.map((k) => renderMessagePart(k.raw, `${keyPrefix}-${k.index}`, ctx))}
      {/* While the work line says it is working, a quiet spell after a line on the way says nothing new. */}
      {busy && lastIsText(segments) && !(fold > 0 && working) && <StillWorking progress={progressOf(parts)} />}
      {busy && segments.length === 0 && (
        <div data-testid="worked-for" data-active className="my-3 flex items-center py-0.5 text-[14px] text-fg-2 first:mt-0">
          <span className="text-shimmer">Thinking</span>
        </div>
      )}
      {orphanCards(parts).map((card) => (
        <ArtifactCard key={`${keyPrefix}-card-${card.data.artifactId}`} part={card} ctx={ctx} />
      ))}
    </>
  );
}
