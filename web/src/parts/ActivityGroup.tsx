import { ChevronRight, X } from "lucide-react";
import { AnimatePresence, motion } from "motion/react";
import { useEffect, useState, type ReactNode } from "react";
import { cn } from "../ui/cn";
import { ArtifactCard } from "./ArtifactCard";
import { ChangedFiles, CommandOutputBlock } from "./CommandCard";
import { Elapsed } from "./Elapsed";
import { renderMessagePart } from "./registry";
import { describeTool, ErrorNote, ToolDetails } from "./ToolCard";
import { normalizeToolPart, type ArtifactPartData, type NormalizedToolPart, type PartRenderContext } from "./types";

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

/** Parts that render nothing in place. A saved artifact's card is drawn by its tool call. */
function isOutOfFlow(raw: unknown): boolean {
  const t = asPart(raw).type;
  return t === "step-start" || t === "source-url" || t === "data-artifact";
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
    case "run_command":
      return { done: "Ran", doing: "Running", object: field(input, "command") ?? "a command", mono: true };
  }
  const { server, action } = describeTool(part.title || part.toolName);
  return server ? { done: "Used", doing: "Using", object: `${server} · ${action}` } : { done: action, doing: action };
}

const plural = (n: number, one: string, many: string) => (n === 1 ? one : many.replace("#", String(n)));

/** "Fetched 2 pages, ran a command": what a run of tool calls did. */
export function summarizeSteps(parts: readonly unknown[]): string {
  const counts = new Map<string, number>();
  for (const raw of parts) {
    const tool = normalizeToolPart(raw);
    if (!tool) continue;
    const key = tool.toolName.startsWith("mcp__") ? `mcp:${describeTool(tool.toolName).server}` : tool.toolName;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const phrases: string[] = [];
  let others = 0;
  for (const [k, n] of counts) {
    if (k === "web_fetch") phrases.push(plural(n, "fetched a page", "fetched # pages"));
    else if (k === "web_search") phrases.push(plural(n, "searched the web", "searched the web # times"));
    else if (k === "load_skill" || k === "read_skill_file") {
      if (!phrases.includes("used a skill")) phrases.push("used a skill");
    } else if (k === "run_command") phrases.push(plural(n, "ran a command", "ran # commands"));
    else if (k.startsWith("mcp:")) phrases.push(`used ${k.slice(4)}`);
    else others += n;
  }
  if (others > 0) phrases.push(plural(others, "used a tool", "used # tools"));
  const text = phrases.join(", ") || "Thought";
  return text.charAt(0).toUpperCase() + text.slice(1);
}

// ---------------------------------------------------------------------------
// Pieces

/** Three dots that breathe while the reply is working. */
export function WorkingDots() {
  return (
    <span aria-hidden className="working-dots">
      <i />
      <i />
      <i />
    </span>
  );
}

function StepText({ step, live = false, failed = false }: { step: Step; live?: boolean; failed?: boolean }) {
  return (
    <>
      <span className={cn("shrink-0", failed ? "text-danger" : live ? "text-shimmer" : "text-fg-3")}>{live ? step.doing : step.done}</span>
      {step.object && (
        <span title={step.object} className={cn("ml-1.5 min-w-0 truncate", live ? "text-fg-2" : "text-fg", step.mono && "font-mono text-[12.5px]")}>
          {step.object}
        </span>
      )}
    </>
  );
}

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
  return (
    <AnimatePresence initial={false}>
      {open && (
        <motion.div
          initial={{ height: 0, opacity: 0 }}
          animate={{ height: "auto", opacity: 1 }}
          exit={{ height: 0, opacity: 0 }}
          transition={{ type: "spring", bounce: 0, duration: 0.26 }}
          className="overflow-hidden"
        >
          {children}
        </motion.div>
      )}
    </AnimatePresence>
  );
}

function ThoughtText({ text }: { text: string }) {
  return <div className="max-h-80 overflow-y-auto pr-2 text-[13.5px] leading-[1.7] whitespace-pre-wrap text-fg-3">{text}</div>;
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

function RowButton({ onClick, expanded, children }: { onClick?: () => void; expanded?: boolean; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-expanded={expanded}
      className="group/step flex w-full min-w-0 cursor-default items-center px-3.5 py-2.5 text-left text-[14px] transition-colors hover:bg-hover"
    >
      {children}
    </button>
  );
}

/** One step in the open list: a thought or a tool call, which opens to its detail. */
function StepRow({ raw, ctx }: { raw: unknown; ctx: PartRenderContext }) {
  const [open, setOpen] = useState(false);
  const tool = normalizeToolPart(raw);

  if (!tool) {
    const text = asPart(raw).text ?? "";
    if (!text.trim()) return null;
    // A short thought is all in its title: it reads in full, with nothing to open.
    if (titleSaysAll(text))
      return (
        <div data-testid="step-thought" className="px-3.5 py-2.5 text-[14px] text-fg-2">
          {thoughtTitle(text)}
        </div>
      );
    return (
      <div data-testid="step-thought">
        <RowButton onClick={() => setOpen(!open)} expanded={open}>
          <span className="min-w-0 truncate text-fg-2">{thoughtTitle(text) || "Thought"}</span>
          <Chevron open={open} />
        </RowButton>
        <Collapse open={open}>
          <div className="px-3.5 pb-3">
            <ThoughtText text={text} />
          </div>
        </Collapse>
      </div>
    );
  }

  const running = isRunning(raw);
  const failed = tool.state === "output-error";
  return (
    <div data-testid={`step-${tool.toolName}`} data-state={running ? "running" : failed ? "failed" : "done"}>
      <RowButton onClick={() => setOpen(!open)} expanded={open}>
        <StepText step={describeStep(tool)} live={running} failed={failed} />
        {failed && <X aria-label="Failed" className="ml-1.5 h-3.5 w-3.5 shrink-0 text-danger" />}
        <Chevron open={open} />
      </RowButton>
      <Collapse open={open}>
        <div className="px-3.5 pb-3">
          <StepDetails tool={tool} ctx={ctx} />
        </div>
      </Collapse>
    </div>
  );
}

/**
 * A run of thinking and tool calls as one line. While the reply works in it,
 * the line says what is happening now ("Fetching example.com 4s"); after, it
 * says what was done, and opens to the steps.
 */
export function ActivityGroup({ parts, active, ctx }: { parts: Indexed[]; active: boolean; ctx: PartRenderContext }) {
  const [open, setOpen] = useState(false);
  const raws = parts.map((p) => p.raw);
  const tools = raws.map(normalizeToolPart).filter((t): t is NormalizedToolPart => t !== null);
  const thoughts = raws.filter(isReasoning).map((r) => asPart(r).text ?? "");
  const current = raws[raws.length - 1];
  const currentTool = normalizeToolPart(current);
  // A lone tool call is its own line: no list that would say it again.
  const solo = parts.length === 1 ? currentTool : null;

  if (tools.length === 0 && !thoughts.some((t) => t.trim()) && !active) return null;

  // A short thought on its own is its own line, in full: there is nothing more to open.
  const thoughtOnly = thoughts.join("\n\n");
  if (!active && tools.length === 0 && titleSaysAll(thoughtOnly))
    return (
      <div data-testid="activity-group" className="my-3 py-0.5 text-[14px] text-fg-2 first:mt-0">
        {thoughtTitle(thoughtOnly)}
      </div>
    );

  let label: ReactNode;
  if (active && currentTool) {
    label = (
      <>
        <StepText step={describeStep(currentTool)} live={isRunning(current)} failed={currentTool.state === "output-error"} />
        {isRunning(current) && <Elapsed key={currentTool.toolCallId} className="ml-2" />}
      </>
    );
  } else if (active) {
    const now = thoughtNow(asPart(current).text ?? "");
    label = <span className={cn("min-w-0 truncate", !now && "text-shimmer")}>{now || "Thinking"}</span>;
  } else if (solo) {
    label = <StepText step={describeStep(solo)} failed={solo.state === "output-error"} />;
  } else if (tools.length > 0) {
    // The list names each step, so the line above it says what they came to, not the first of them again.
    label = <span className="min-w-0 truncate">{summarizeSteps(raws)}</span>;
  } else {
    label = <span className="min-w-0 truncate">{thoughtTitle(thoughts.join("\n")) || "Thought"}</span>;
  }

  // Thinking alone opens to its text, a lone call to its detail, anything else to the list of steps.
  const body = solo ? (
    <div className="mt-1.5 mb-2">
      <StepDetails tool={solo} ctx={ctx} />
    </div>
  ) : tools.length === 0 ? (
    <div className="mt-1 mb-2 ml-0.5 border-l border-line pl-4">
      <ThoughtText text={thoughts.join("\n\n")} />
    </div>
  ) : (
    <div className="mt-1.5 mb-2 divide-y divide-[var(--border-subtle)] overflow-hidden rounded-[12px] bg-raised shadow-[0_0_0_0.5px_var(--border-strong)] dark:bg-white/[0.03]">
      {parts.map(({ raw, index }) => (
        <StepRow key={index} raw={raw} ctx={ctx} />
      ))}
    </div>
  );

  return (
    <div data-testid="activity-group" data-active={active || undefined} className="my-3 first:mt-0">
      <button
        type="button"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
        className="group/step flex max-w-full cursor-default items-center gap-2.5 py-0.5 text-left text-[14px] text-fg-2 transition-colors hover:text-fg"
      >
        {active && <WorkingDots />}
        <span className="flex min-w-0 items-center">{label}</span>
        <Chevron open={open} />
      </button>
      <Collapse open={open}>{body}</Collapse>
      {/* Files a command made are results, so they stay in view when the steps fold. */}
      {tools
        .filter((t) => t.toolName === "run_command")
        .map((t) => (
          <ChangedFiles key={t.toolCallId} conversationId={ctx.conversationId} part={t} />
        ))}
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
    <div data-testid="still-working" className="my-3 flex items-center gap-2.5 py-0.5 text-[14px] text-fg-2">
      <WorkingDots />
      <span className="text-shimmer">Working</span>
      <Elapsed prefix="· " className="-ml-1" />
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

/**
 * A reply's parts as it reads: each run of thinking and tools folded into a
 * line, and the answer and the artifacts it makes in between, in order.
 */
export function renderAssistantParts(parts: readonly unknown[], keyPrefix: string, ctx: PartRenderContext, busy: boolean): ReactNode {
  const segments = segmentParts(parts);
  return (
    <>
      {segments.map((seg, i) => {
        if (seg.kind === "part") return renderMessagePart(seg.raw, `${keyPrefix}-${seg.index}`, ctx);
        const active = busy && i === segments.length - 1;
        return <ActivityGroup key={`${keyPrefix}-${seg.key}`} parts={seg.parts} active={active} ctx={ctx} />;
      })}
      {busy && lastIsText(segments) && <StillWorking progress={progressOf(parts)} />}
      {busy && segments.length === 0 && (
        <div data-testid="activity-group" data-active className="my-3 flex items-center gap-2.5 py-0.5 text-[14px] text-fg-2 first:mt-0">
          <WorkingDots />
          <span className="text-shimmer">Thinking</span>
        </div>
      )}
      {orphanCards(parts).map((card) => (
        <ArtifactCard key={`${keyPrefix}-card-${card.data.artifactId}`} part={card} ctx={ctx} />
      ))}
    </>
  );
}
