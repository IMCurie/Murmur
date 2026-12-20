import { isMyGo, preferences } from "mygo-runtime";

/**
 * The accent: the one color the app spends on highlights and selected controls, over a
 * neutral base. The setting names a preset, "system" for the desktop's accent, or a
 * "#rrggbb" of the user's own. Each appearance draws it as these colors, derived here so
 * that any choice stays legible:
 *
 * - `--accent` fills: switches, the send button, primary buttons, progress.
 * - `--accent-fg` is text and icons on those fills: white, or a dark ink where white would not read.
 * - `--accent-text` is the accent as text on the app's surfaces: links, badges, checks.
 * - `--accent-soft` and `--accent-softer` tint what is switched on, such as the composer's Search.
 * - `--accent-bubble` is the user's message bubble.
 * - `--accent-ring` outlines the open artifact and underlines links.
 * - `--accent-knob` is a switch's knob: white, or the surface where the fill is nearly white.
 *
 * The tints are set by lightness, not by a fixed share of the accent. A fixed share makes
 * yellow faint and blue loud. Set this way, every accent's bubble is equally light, so
 * changing the accent changes the hue and nothing else.
 */

export interface AccentPreset {
  id: string;
  name: string;
  light: string;
  dark: string;
}

const AMBER: AccentPreset = { id: "amber", name: "Amber", light: "#e3a42a", dark: "#f0b53e" };

/** Keep in step with accentPresets in app/settings_service.go. */
export const ACCENT_PRESETS: readonly AccentPreset[] = [
  AMBER,
  { id: "blue", name: "Blue", light: "#2f6ee6", dark: "#3b82f6" },
  { id: "green", name: "Green", light: "#1f8f55", dark: "#3fbf7f" },
  { id: "pink", name: "Pink", light: "#e0457f", dark: "#e8578f" },
  { id: "orange", name: "Orange", light: "#ea6a1e", dark: "#f5874a" },
  { id: "purple", name: "Purple", light: "#7b5ce5", dark: "#8f74f2" },
  { id: "black", name: "Black", light: "#181818", dark: "#ececec" },
];

export const DEFAULT_ACCENT = AMBER.id;
export const SYSTEM_ACCENT = "system";
/** The desktop's accent where there is none to read: in a browser, or on a desktop without one. */
const SYSTEM_FALLBACK = "#0a7cff";

export type Appearance = "light" | "dark";

/** --surface-main in each appearance, which the accent has to stand out from. */
const SURFACE: Record<Appearance, string> = { light: "#ffffff", dark: "#212121" };
/** --surface-raised: the composer, where the accent's tint marks a tool that is on. */
const RAISED: Record<Appearance, string> = { light: "#ffffff", dark: "#2a2a2a" };
/** How far a fill must stand out from the surface: a pale pick is deepened, a dark one lifted. */
const FILL_MIN: Record<Appearance, number> = { light: 1.8, dark: 3 };
/** Past 4.5:1, so accent text still reads on sunken surfaces. */
const TEXT_MIN: Record<Appearance, number> = { light: 5.4, dark: 6.4 };
/** Accent text on its own tint, on any surface the tint is laid over. */
const TEXT_ON_SOFT_MIN = 4.6;
/** White on a fill needs this much contrast; below it the fill takes a dark ink of its own hue. */
const WHITE_ON_FILL_MIN = 3;
/** Below this contrast with white, a fill is too pale for a white knob to show on it. */
const WHITE_KNOB_MIN = 1.6;
/** The luminance each tint reaches over --surface-main, whatever the accent. */
const TINT: Record<Appearance, { soft: number; softer: number; bubble: number; ring: number }> = {
  light: { soft: 0.88, softer: 0.94, bubble: 0.85, ring: 0.6 },
  dark: { soft: 0.034, softer: 0.024, bubble: 0.038, ring: 0.16 },
};

type RGB = readonly [number, number, number];

const WHITE: RGB = [255, 255, 255];
const BLACK: RGB = [0, 0, 0];

/** A color written the way settings store it: "#" and six lowercase hex digits. */
export function isCustomAccent(value: string | undefined): value is string {
  return !!value && /^#[0-9a-f]{6}$/.test(value);
}

/** Reads what a person types for a color, "#3B82F6", "3b82f6" or "#38f", as "#rrggbb". */
export function normalizeHex(input: string): string | null {
  let hex = input.trim().toLowerCase();
  if (hex.startsWith("#")) hex = hex.slice(1);
  if (/^[0-9a-f]{3}$/.test(hex)) hex = [...hex].map((c) => c + c).join("");
  return /^[0-9a-f]{6}$/.test(hex) ? `#${hex}` : null;
}

function parse(hex: string): RGB {
  const n = Number.parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function format(c: RGB): string {
  return `#${c.map((v) => Math.round(v).toString(16).padStart(2, "0")).join("")}`;
}

function mix(a: RGB, b: RGB, t: number): RGB {
  const at = (i: 0 | 1 | 2) => Math.round(a[i] + (b[i] - a[i]) * t);
  return [at(0), at(1), at(2)];
}

function linear(v: number): number {
  const s = v / 255;
  return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
}

function luminance([r, g, b]: RGB): number {
  return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b);
}

/** WCAG contrast ratio of two colors, from 1 to 21. */
export function contrast(a: string, b: string): number {
  return contrastRGB(parse(a), parse(b));
}

function contrastRGB(a: RGB, b: RGB): number {
  const la = luminance(a);
  const lb = luminance(b);
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05);
}

/** The color moved the least way toward `toward` that has `min` contrast with `against`. */
function reach(color: RGB, against: RGB, toward: RGB, min: number): RGB {
  if (contrastRGB(color, against) >= min) return color;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 20; i++) {
    const t = (lo + hi) / 2;
    if (contrastRGB(mix(color, toward, t), against) >= min) hi = t;
    else lo = t;
  }
  return mix(color, toward, hi);
}

/**
 * How much of `color` over `surface` brings it to luminance `target`: 1 if even the
 * color itself does not get there.
 */
function tintAlpha(color: RGB, surface: RGB, target: number): number {
  const at = (t: number) => luminance(mix(surface, color, t));
  const rising = luminance(color) > luminance(surface);
  if (rising ? at(1) <= target : at(1) >= target) return 1;
  let lo = 0;
  let hi = 1;
  for (let i = 0; i < 24; i++) {
    const t = (lo + hi) / 2;
    if (at(t) < target === rising) lo = t;
    else hi = t;
  }
  // Rounded up, so every accent's tint lands on the same side of the target.
  return Math.ceil(hi * 1000) / 1000;
}

/** A tint written so it can lie over any surface: the color at an alpha. */
function rgba([r, g, b]: RGB, alpha: number): string {
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

export interface AccentTokens {
  accent: string;
  fg: string;
  text: string;
  soft: string;
  softer: string;
  bubble: string;
  ring: string;
  knob: string;
}

/** The colors an accent is drawn with in one appearance. */
export function accentTokens(base: string, appearance: Appearance): AccentTokens {
  const surface = parse(SURFACE[appearance]);
  const toward = appearance === "light" ? BLACK : WHITE;
  const tint = TINT[appearance];
  const fill = reach(parse(base), surface, toward, FILL_MIN[appearance]);
  const fg = contrastRGB(fill, WHITE) >= WHITE_ON_FILL_MIN ? WHITE : mix(fill, BLACK, 0.86);
  const softAlpha = tintAlpha(fill, surface, tint.soft);
  // The tint lies over the main surface and the raised composer: the text has to read on both.
  let text = reach(fill, surface, toward, TEXT_MIN[appearance]);
  for (const under of [SURFACE[appearance], RAISED[appearance]]) {
    text = reach(text, mix(parse(under), fill, softAlpha), toward, TEXT_ON_SOFT_MIN);
  }
  return {
    accent: format(fill),
    fg: format(fg),
    text: format(text),
    soft: rgba(fill, softAlpha),
    softer: rgba(fill, tintAlpha(fill, surface, tint.softer)),
    bubble: rgba(fill, tintAlpha(fill, surface, tint.bubble)),
    ring: rgba(fill, tintAlpha(fill, surface, tint.ring)),
    knob: contrastRGB(fill, WHITE) >= WHITE_KNOB_MIN ? "#ffffff" : SURFACE[appearance],
  };
}

/** The color a setting names in an appearance, before it is made legible. */
export function accentColor(setting: string | undefined, appearance: Appearance, system: string | null = systemAccent): string {
  if (setting === SYSTEM_ACCENT) return system ?? SYSTEM_FALLBACK;
  if (isCustomAccent(setting)) return setting;
  return (ACCENT_PRESETS.find((p) => p.id === setting) ?? AMBER)[appearance];
}

/** Which of the picker's choices a setting is: a preset's id, "system" or "custom". */
export function accentChoice(setting: string | undefined): string {
  if (isCustomAccent(setting)) return "custom";
  if (setting && (setting === SYSTEM_ACCENT || ACCENT_PRESETS.some((p) => p.id === setting))) return setting;
  return DEFAULT_ACCENT;
}

/** The style sheet that draws a setting, in both appearances. */
export function accentCss(setting: string | undefined, system: string | null = systemAccent): string {
  const vars = (t: AccentTokens) =>
    `--accent:${t.accent};--accent-fg:${t.fg};--accent-text:${t.text};--accent-soft:${t.soft};--accent-softer:${t.softer};` +
    `--accent-bubble:${t.bubble};--accent-ring:${t.ring};--accent-knob:${t.knob};`;
  const light = accentTokens(accentColor(setting, "light", system), "light");
  const dark = accentTokens(accentColor(setting, "dark", system), "dark");
  return `:root[data-accent]{${vars(light)}}@media (prefers-color-scheme: dark){:root[data-accent]{${vars(dark)}}}`;
}

const STORAGE_KEY = "murmur.accent";
const STYLE_ID = "accent-colors";

let systemAccent: string | null = null;
let shown: string | undefined;

/** The desktop's accent as the app would draw it for "system". */
export function currentSystemAccent(): string {
  return systemAccent ?? SYSTEM_FALLBACK;
}

/** Draws a setting without keeping it: for a choice still being made. */
export function previewAccent(setting: string | undefined): void {
  shown = setting;
  if (typeof document === "undefined") return;
  let style = document.getElementById(STYLE_ID);
  if (!style) {
    style = document.createElement("style");
    style.id = STYLE_ID;
    document.head.appendChild(style);
  }
  style.textContent = accentCss(setting);
  document.documentElement.dataset.accent = accentChoice(setting);
}

/** Draws the saved setting and remembers it, so the next launch paints it before settings load. */
export function applyAccent(setting: string | undefined): void {
  previewAccent(setting);
  try {
    localStorage.setItem(STORAGE_KEY, setting ?? "");
  } catch {
    // Storage can be unavailable; the setting still loads, a moment later.
  }
}

/** Paints the accent the app last saved, before the first render. */
export function restoreAccent(): void {
  if (isMyGo()) {
    try {
      const desktop = preferences().accent;
      systemAccent = desktop ? normalizeHex(desktop) : null;
    } catch {
      systemAccent = null;
    }
  }
  let saved: string | undefined;
  try {
    saved = localStorage.getItem(STORAGE_KEY) ?? undefined;
  } catch {
    saved = undefined;
  }
  previewAccent(saved);
}

/** Takes the desktop's accent as it changes; "system" follows it. */
export function setSystemAccent(hex: string | null | undefined): void {
  const next = hex ? normalizeHex(hex) : null;
  if (next === systemAccent) return;
  systemAccent = next;
  if (shown === SYSTEM_ACCENT) previewAccent(shown);
}
