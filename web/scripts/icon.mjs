// Renders resources/icon.svg to the PNGs MyGo packages: icon.png for releases and
// icon-dev.png (with a DEV badge) for `mygo dev`, so the two never look alike in the Dock.
// Usage: node web/scripts/icon.mjs   (from the repository root or web/)
import { readFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { webkit } from "@playwright/test";

const resources = join(dirname(fileURLToPath(import.meta.url)), "../../resources");
const svg = await readFile(join(resources, "icon.svg"), "utf8");
const devBadge =
  '<g><rect x="372" y="760" width="280" height="96" rx="48" fill="#f59e0b"/>' +
  '<text x="512" y="826" text-anchor="middle" font-family="-apple-system, Helvetica, sans-serif" font-size="56" font-weight="700" letter-spacing="4" fill="#fff">DEV</text></g>';

const browser = await webkit.launch();
const page = await browser.newPage({ viewport: { width: 1024, height: 1024 }, deviceScaleFactor: 1 });
for (const [file, source] of [
  ["icon.png", svg],
  ["icon-dev.png", svg.replace("<!--dev-->", devBadge)],
]) {
  await page.setContent(`<html><body style="margin:0;background:transparent">${source}</body></html>`);
  await page.screenshot({ path: join(resources, file), omitBackground: true, clip: { x: 0, y: 0, width: 1024, height: 1024 } });
  console.log("wrote", join("resources", file));
}
await browser.close();
