// Records every layout shift in the ?demo app while it loads against a slow backend, and
// during the main flows. One video per scene and width, and a report.md with every shift.
// Usage: pnpm dev (in another shell), then: node scripts/layout-shift.mjs <outDir> <label>
//
// The desktop app serves its bundle from disk, so the slow part is the backend, not the
// network: ?latency delays every bridge call, the cache is off and the CPU runs 4x slower.
import { chromium } from "@playwright/test";
import { mkdirSync, readdirSync, renameSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const outRoot = process.argv[2] ?? "out/layout-shift";
const label = process.argv[3] ?? "before";
const base = process.env.BASE_URL ?? "http://127.0.0.1:5173";
const LATENCY = 800;
const out = join(outRoot, label);
mkdirSync(out, { recursive: true });

// The window's minimum width (app/desktop.go) and a large desktop.
const WIDTHS = { narrow: { width: 760, height: 560 }, wide: { width: 1440, height: 900 } };

const chat = (title) => async (page) => {
  await page.getByText(title).first().click();
};
const tab = (id) => async (page) => {
  await page.getByTestId(`settings-tab-${id}`).click();
};

const SCENES = {
  home: { url: "/?demo" },
  "home-worst": { url: "/?demo&data=worst" },
  thread: { url: "/?demo", flow: [chat("Designing an offline-first sync engine")] },
  "thread-switch": {
    url: "/?demo",
    flow: [chat("Designing an offline-first sync engine"), chat("Quarterly report as a .docx"), chat("Read my project notes")],
  },
  send: {
    url: "/?demo",
    flow: [
      chat("Why is my SwiftUI list stuttering"),
      async (page) => {
        await page.getByTestId("composer-input").fill("Why is my SwiftUI list stuttering when I scroll fast?");
        await page.getByTestId("send-btn").click();
      },
    ],
    settle: 9000,
  },
  artifact: {
    url: "/?demo",
    flow: [chat("Designing an offline-first sync engine"), async (page) => page.getByText("Sync simulator").first().click()],
  },
  "model-picker": { url: "/?demo", flow: [async (page) => page.getByTestId("model-selector").click()] },
  palette: { url: "/?demo", flow: [async (page) => page.keyboard.press("Meta+k")] },
  settings: { url: "/settings?demo" },
  "settings-tabs": { url: "/settings?demo", flow: ["models", "mcp", "skills", "search", "general", "providers"].map(tab) },
};

const observer = () => {
  const selectorPath = (node) => {
    const parts = [];
    for (let n = node && node.nodeType === 1 ? node : node?.parentElement, i = 0; n && i < 3; n = n.parentElement, i++) {
      let s = n.tagName.toLowerCase();
      if (n.id) s += `#${n.id}`;
      const cls = typeof n.className === "string" ? n.className.split(/\s+/).filter(Boolean).slice(0, 3) : [];
      if (cls.length) s += "." + cls.join(".");
      if (n.dataset?.testid) s += `[data-testid=${n.dataset.testid}]`;
      parts.unshift(s);
    }
    return parts.join(" > ");
  };
  const flash = (r) => {
    const d = document.createElement("div");
    Object.assign(d.style, {
      position: "fixed", left: `${r.x}px`, top: `${r.y}px`, width: `${r.width}px`, height: `${r.height}px`,
      outline: "3px solid red", zIndex: 2147483647, pointerEvents: "none", transition: "opacity 1s",
    });
    document.documentElement.appendChild(d);
    setTimeout(() => (d.style.opacity = "0"), 50);
    setTimeout(() => d.remove(), 1100);
  };
  window.__phase = "load";
  window.__lastInput = -1e9;
  for (const t of ["pointerdown", "keydown"]) addEventListener(t, () => (window.__lastInput = performance.now()), true);
  window.__shifts = [];
  new PerformanceObserver((list) => {
    for (const e of list.getEntries()) {
      window.__shifts.push({
        t: Math.round(e.startTime),
        phase: window.__phase,
        value: e.value,
        afterInput: e.hadRecentInput || e.startTime - window.__lastInput < 500,
        sources: e.sources.map((s) => ({
          node: selectorPath(s.node),
          interactive: !!s.node?.parentElement?.closest("a, button, input, select, textarea, [role=button], [role=tab]"),
          from: s.previousRect && { x: s.previousRect.x, y: s.previousRect.y, w: s.previousRect.width, h: s.previousRect.height },
          to: s.currentRect && { x: s.currentRect.x, y: s.currentRect.y, w: s.currentRect.width, h: s.currentRect.height },
        })),
      });
      e.sources.forEach((s) => flash(s.currentRect));
    }
  }).observe({ type: "layout-shift", buffered: true });
};

/** Chrome's CLS: the worst session window of shifts without recent input (<1s apart, <=5s long). */
function cls(shifts) {
  let best = 0, cur = 0, start = 0, last = -Infinity;
  for (const s of shifts.filter((x) => !x.afterInput)) {
    if (s.t - last > 1000 || s.t - start > 5000) {
      cur = 0;
      start = s.t;
    }
    cur += s.value;
    last = s.t;
    best = Math.max(best, cur);
  }
  return best;
}

const browser = await chromium.launch({ channel: "chrome" });
const rows = [];
const details = [];
for (const [name, scene] of Object.entries(SCENES)) {
  for (const [wname, viewport] of Object.entries(WIDTHS)) {
    const id = `${name}-${wname}`;
    const vdir = join(out, ".video", id);
    // STORAGE_STATE: a saved profile, to load as a returning user rather than a first launch.
    const storageState = process.env.STORAGE_STATE || undefined;
    const context = await browser.newContext({ viewport, storageState, recordVideo: { dir: vdir, size: viewport } });
    const page = await context.newPage();
    await page.addInitScript(observer);
    const cdp = await context.newCDPSession(page);
    await cdp.send("Network.setCacheDisabled", { cacheDisabled: true });
    await cdp.send("Emulation.setCPUThrottlingRate", { rate: 4 });
    const sep = scene.url.includes("?") ? "&" : "?";
    await page.goto(`${base}${scene.url}${sep}latency=${LATENCY}`, { waitUntil: "load" });
    await page.waitForLoadState("networkidle");
    await page.waitForTimeout(3000);
    if (scene.flow) {
      await page.evaluate(() => (window.__phase = "flow"));
      for (const step of scene.flow) {
        await step(page);
        await page.waitForTimeout(LATENCY * 3);
      }
      await page.waitForTimeout(scene.settle ?? 3000);
    }
    const shifts = await page.evaluate(() => window.__shifts);
    await context.close();
    const [file] = readdirSync(vdir);
    renameSync(join(vdir, file), join(out, `${id}.webm`));
    const load = shifts.filter((s) => s.phase === "load");
    rows.push({
      id,
      cls: cls(load),
      count: shifts.length,
      interactive: shifts.filter((s) => s.sources.some((x) => x.interactive)).length,
      afterInput: shifts.filter((s) => s.afterInput).length,
      flow: shifts.filter((s) => s.phase === "flow" && !s.afterInput).length,
    });
    details.push({ id, shifts });
    console.log(`${id}: CLS ${cls(load).toFixed(4)}, ${shifts.length} shifts`);
  }
}
await browser.close();

const rect = (r) => (r ? `${Math.round(r.x)},${Math.round(r.y)} ${Math.round(r.w)}×${Math.round(r.h)}` : "—");
let md = `# Layout shift: ${label}\n\nBackend latency ${LATENCY}ms per call, cache off, CPU 4x slower.\n\n`;
md += "| Scene | CLS on load | Shifts | Moved an interactive element | After input | During flow, not after input |\n| --- | --- | --- | --- | --- | --- |\n";
for (const r of rows) md += `| ${r.id} | ${r.cls.toFixed(4)} | ${r.count} | ${r.interactive} | ${r.afterInput} | ${r.flow} |\n`;
for (const d of details) {
  if (!d.shifts.length) continue;
  md += `\n## ${d.id}\n\n`;
  for (const s of d.shifts) {
    md += `- ${s.t}ms · ${s.phase} · ${s.value.toFixed(4)}${s.afterInput ? " · after input" : ""}\n`;
    for (const x of s.sources) md += `  - \`${x.node}\`${x.interactive ? " (interactive)" : ""}: ${rect(x.from)} → ${rect(x.to)}\n`;
  }
}
writeFileSync(join(out, "report.md"), md);
console.log(`wrote ${join(out, "report.md")}`);
