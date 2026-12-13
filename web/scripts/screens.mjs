// Renders the demo bridge (?demo) in WebKit and saves one PNG per scene.
// Usage: pnpm dev (in another shell), then: node scripts/screens.mjs <outDir> [light|dark|both]
import { webkit } from "@playwright/test";
import { mkdirSync } from "node:fs";

const out = process.argv[2] ?? "screens";
const schemes = (process.argv[3] ?? "both") === "both" ? ["light", "dark"] : [process.argv[3]];
const base = process.env.BASE_URL ?? "http://127.0.0.1:5173";
mkdirSync(out, { recursive: true });

const scenes = {
  async home() {},
  async thread(page) {
    await page.getByText("Designing an offline-first sync engine").first().click();
    await page.waitForTimeout(900);
  },
  async artifact(page) {
    await page.getByText("Designing an offline-first sync engine").first().click();
    await page.waitForTimeout(500);
    await page.getByText("Sync simulator").first().click();
    await page.waitForTimeout(900);
  },
  async approval(page) {
    await page.getByText("Read my project notes").first().click();
    await page.waitForTimeout(800);
  },
  async command(page) {
    await page.getByText("Quarterly report as a .docx").first().click();
    await page.waitForTimeout(800);
  },
  async streaming(page) {
    await page.getByTestId("composer-input").fill("Why is my SwiftUI list stuttering when I scroll fast?");
    await page.getByTestId("send-btn").click();
    await page.waitForTimeout(2600);
  },
  async palette(page) {
    await page.getByText("Designing an offline-first sync engine").first().click();
    await page.waitForTimeout(400);
    await page.keyboard.press("Meta+k");
    await page.waitForTimeout(500);
  },
  async settings(page) {
    await page.goto(`${base}/settings?demo`);
    await page.waitForTimeout(900);
  },
};
for (const tab of ["general", "mcp", "skills", "search"]) {
  scenes[`settings-${tab}`] = async (page) => {
    await scenes.settings(page);
    await page.getByTestId(`settings-tab-${tab}`).click();
    await page.waitForTimeout(400);
  };
}

const only = process.env.SCENES?.split(",");
const browser = await webkit.launch();
for (const scheme of schemes) {
  const ctx = await browser.newContext({ viewport: { width: 1360, height: 860 }, deviceScaleFactor: 2, colorScheme: scheme });
  for (const [name, run] of Object.entries(scenes)) {
    if (only && !only.includes(name)) continue;
    const page = await ctx.newPage();
    page.on("pageerror", (e) => console.error(`[${name}] pageerror`, e.message));
    await page.goto(`${base}/?demo`);
    await page.waitForTimeout(700);
    await run(page);
    await page.screenshot({ path: `${out}/${name}-${scheme}.png` });
    await page.close();
    console.log(`${out}/${name}-${scheme}.png`);
  }
  await ctx.close();
}
await browser.close();
