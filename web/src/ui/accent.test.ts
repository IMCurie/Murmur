import { readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import {
  ACCENT_PRESETS,
  accentChoice,
  accentColor,
  accentCss,
  accentTokens,
  applyAccent,
  contrast,
  normalizeHex,
  previewAccent,
  restoreAccent,
  setSystemAccent,
  type Appearance,
} from "./accent";

// The surfaces in index.css the accent is drawn on: main, the raised composer, sunken wells.
const SURFACE: Record<Appearance, string> = { light: "#ffffff", dark: "#212121" };
const RAISED: Record<Appearance, string> = { light: "#ffffff", dark: "#2a2a2a" };
const SUNKEN: Record<Appearance, string> = { light: "#f3f3f3", dark: "#181818" };
const BUBBLE_TEXT: Record<Appearance, string> = { light: "#0d0d0d", dark: "#ececec" };

/** A tint as the browser paints it: an "rgba(...)" token laid over a surface. */
function over(tint: string, surface: string): string {
  const [r, g, b, a] = tint.match(/[\d.]+/g)!.map(Number) as [number, number, number, number];
  const s = Number.parseInt(surface.slice(1), 16);
  const out = [r, g, b].map((c, i) => {
    const under = (s >> (16 - 8 * i)) & 255;
    return Math.round(under + (c - under) * a);
  });
  return `#${out.map((v) => v.toString(16).padStart(2, "0")).join("")}`;
}

/** Relative luminance, read back from the contrast with black. */
const lightness = (color: string) => contrast(color, "#000000") * 0.05 - 0.05;

describe("accent colors", () => {
  for (const appearance of ["light", "dark"] as const) {
    for (const preset of ACCENT_PRESETS) {
      it(`keeps ${preset.name} legible in ${appearance}`, () => {
        const t = accentTokens(preset[appearance], appearance);
        // A preset is drawn as picked, not corrected.
        expect(t.accent).toBe(preset[appearance]);
        expect(contrast(t.text, SURFACE[appearance])).toBeGreaterThanOrEqual(4.5);
        expect(contrast(t.text, SUNKEN[appearance])).toBeGreaterThanOrEqual(4.5);
        // Search switched on: the tint over the composer, and over the page for a badge.
        expect(contrast(t.text, over(t.soft, RAISED[appearance]))).toBeGreaterThanOrEqual(4.5);
        expect(contrast(t.text, over(t.soft, SURFACE[appearance]))).toBeGreaterThanOrEqual(4.5);
        expect(contrast(t.fg, t.accent)).toBeGreaterThanOrEqual(t.fg === "#ffffff" ? 3 : 4.5);
        expect(contrast(BUBBLE_TEXT[appearance], over(t.bubble, SURFACE[appearance]))).toBeGreaterThanOrEqual(7);
      });
    }

    // A fixed share of each accent would spread these by about 0.06; near white, one step
    // of an 8-bit channel is worth about 0.006, so this allows two.
    it(`tints every accent equally light in ${appearance}`, () => {
      for (const tint of ["soft", "bubble"] as const) {
        const levels = ACCENT_PRESETS.map((p) => lightness(over(accentTokens(p[appearance], appearance)[tint], SURFACE[appearance])));
        expect(Math.max(...levels) - Math.min(...levels), tint).toBeLessThan(0.012);
      }
    });
  }

  it("keeps a switch's knob white unless the accent is nearly white", () => {
    expect(accentTokens("#e3a42a", "light").knob).toBe("#ffffff");
    expect(accentTokens("#181818", "light").knob).toBe("#ffffff");
    expect(accentTokens("#f0b53e", "dark").knob).toBe("#ffffff");
    expect(accentTokens("#ececec", "dark").knob).toBe("#212121");
  });

  it("puts dark ink on amber and white on blue", () => {
    expect(accentTokens("#e3a42a", "light").fg).not.toBe("#ffffff");
    expect(accentTokens("#2f6ee6", "light").fg).toBe("#ffffff");
  });

  it("deepens a pale custom color in light and lifts a dark one in dark", () => {
    const pale = accentTokens("#fff1a8", "light");
    expect(pale.accent).not.toBe("#fff1a8");
    expect(contrast(pale.accent, SURFACE.light)).toBeGreaterThanOrEqual(1.8);
    expect(contrast(pale.text, SURFACE.light)).toBeGreaterThanOrEqual(4.5);

    const navy = accentTokens("#14213d", "dark");
    expect(navy.accent).not.toBe("#14213d");
    expect(contrast(navy.accent, SURFACE.dark)).toBeGreaterThanOrEqual(3);
    expect(contrast(navy.text, SURFACE.dark)).toBeGreaterThanOrEqual(4.5);
  });

  it("reads a setting as a preset, the desktop's accent or a color of the user's own", () => {
    expect(accentColor(undefined, "light", null)).toBe("#e3a42a");
    expect(accentColor("", "dark", null)).toBe("#f0b53e");
    expect(accentColor("blue", "dark", null)).toBe("#3b82f6");
    expect(accentColor("#123456", "light", null)).toBe("#123456");
    expect(accentColor("system", "light", "#ff5257")).toBe("#ff5257");
    expect(accentColor("system", "light", null)).toBe("#0a7cff");
    expect(accentColor("chartreuse", "light", null)).toBe("#e3a42a");

    expect(accentChoice(undefined)).toBe("amber");
    expect(accentChoice("purple")).toBe("purple");
    expect(accentChoice("system")).toBe("system");
    expect(accentChoice("#123456")).toBe("custom");
    expect(accentChoice("chartreuse")).toBe("amber");
  });

  it("reads typed colors", () => {
    expect(normalizeHex(" #3B82F6 ")).toBe("#3b82f6");
    expect(normalizeHex("3b82f6")).toBe("#3b82f6");
    expect(normalizeHex("#38f")).toBe("#3388ff");
    expect(normalizeHex("#3b82f")).toBeNull();
    expect(normalizeHex("blue")).toBeNull();
  });

  it("starts the stylesheet on the colors it draws for amber", () => {
    const stylesheet = readFileSync(join(__dirname, "../index.css"), "utf8");
    const declared = (name: string) => [...stylesheet.matchAll(new RegExp(`\\s${name}: ([^;]+);`, "g"))].map((m) => m[1]);
    const light = accentTokens("#e3a42a", "light");
    const dark = accentTokens("#f0b53e", "dark");
    const names = { accent: "--accent", fg: "--accent-fg", text: "--accent-text", soft: "--accent-soft", softer: "--accent-softer", bubble: "--accent-bubble", ring: "--accent-ring", knob: "--accent-knob" } as const;
    for (const [key, name] of Object.entries(names) as [keyof typeof names, string][]) {
      expect(declared(name), name).toEqual([light[key], dark[key]]);
    }
  });
});

describe("drawing the accent", () => {
  afterEach(() => {
    setSystemAccent(null);
    localStorage.clear();
    document.getElementById("accent-colors")?.remove();
    delete document.documentElement.dataset.accent;
  });

  const sheet = () => document.getElementById("accent-colors")?.textContent ?? "";

  it("previews without keeping, and keeps what is applied", () => {
    previewAccent("green");
    expect(document.documentElement.dataset.accent).toBe("green");
    expect(sheet()).toBe(accentCss("green"));
    expect(localStorage.getItem("murmur.accent")).toBeNull();

    applyAccent("#123456");
    expect(document.documentElement.dataset.accent).toBe("custom");
    expect(localStorage.getItem("murmur.accent")).toBe("#123456");

    previewAccent(undefined);
    restoreAccent();
    expect(sheet()).toBe(accentCss("#123456"));
  });

  it("follows the desktop's accent only while the setting is system", () => {
    previewAccent("system");
    setSystemAccent("#FF5257");
    expect(sheet()).toBe(accentCss("system", "#ff5257"));

    previewAccent("blue");
    const blue = sheet();
    setSystemAccent("#30d158");
    expect(sheet()).toBe(blue);
  });
});
