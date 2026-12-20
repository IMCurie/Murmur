import { ChevronsUpDown } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { toast } from "sonner";
import { useSettingsStore } from "../../stores/settingsStore";
import {
  ACCENT_PRESETS,
  DEFAULT_ACCENT,
  SYSTEM_ACCENT,
  accentChoice,
  accentColor,
  currentSystemAccent,
  isCustomAccent,
  normalizeHex,
  previewAccent,
} from "../../ui/accent";
import { cn } from "../../ui/cn";
import { Menu, MenuPopup, MenuRadioItem, MenuSeparator } from "../../ui/Menu";
import { codeInputProps, GroupRow } from "../../ui/Settings";

const CUSTOM = "custom";
/** A color picker sends a color for every step of a drag; the last one is saved. */
const SAVE_DELAY_MS = 400;

/** A color's dot, in the shade the app draws for the appearance it is in. */
function Swatch({ light, dark = light, className }: { light: string; dark?: string; className?: string }) {
  return (
    <span
      aria-hidden
      className={cn(
        "size-3 shrink-0 rounded-full bg-[var(--swatch-light)] shadow-[inset_0_0_0_0.5px_rgba(0,0,0,0.2)] dark:bg-[var(--swatch-dark)] dark:shadow-[inset_0_0_0_0.5px_rgba(255,255,255,0.22)]",
        className,
      )}
      style={{ "--swatch-light": light, "--swatch-dark": dark } as CSSProperties}
    />
  );
}

/** Custom's dot before there is a custom color: every hue. */
const RAINBOW = "conic-gradient(#ff5f57, #febc2e, #28c840, #2f6ee6, #7b5ce5, #e0457f, #ff5f57)";

/** Shows an accent at once and saves it; a failed save puts the saved one back. */
async function saveAccent(next: string): Promise<void> {
  const { settings, updateSettings } = useSettingsStore.getState();
  previewAccent(next);
  if ((settings.accent ?? "") === next) return;
  try {
    await updateSettings({ settings: { ...settings, accent: next } });
  } catch (err) {
    previewAccent(useSettingsStore.getState().settings.accent);
    toast.error(err instanceof Error ? err.message : "Couldn't save the accent");
  }
}

/**
 * The Accent row of General: the color the app spends on highlights and selected controls.
 * A choice shows at once and saves without the page's Save button, as appearance settings do.
 */
export function AccentPicker() {
  const accent = useSettingsStore((s) => s.settings.accent);
  const choice = accentChoice(accent);
  const [custom, setCustom] = useState(isCustomAccent(accent) ? accent : "");
  const pending = useRef<string | null>(null);
  const timer = useRef<number | undefined>(undefined);

  // Another window, or the save below, can change it.
  useEffect(() => {
    if (isCustomAccent(accent)) setCustom(accent);
  }, [accent]);

  const flush = useCallback(() => {
    window.clearTimeout(timer.current);
    const next = pending.current;
    pending.current = null;
    if (next) void saveAccent(next);
  }, []);

  // A drag still settling when the page closes is saved, not dropped.
  useEffect(() => flush, [flush]);

  const previewCustom = (hex: string) => {
    setCustom(hex);
    previewAccent(hex);
    pending.current = hex;
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(flush, SAVE_DELAY_MS);
  };

  const choose = (value: string) => {
    if (value === CUSTOM) {
      // Custom starts from the color already showing, so choosing it changes nothing yet.
      const dark = window.matchMedia?.("(prefers-color-scheme: dark)").matches;
      const hex = custom || accentColor(accent, dark ? "dark" : "light");
      setCustom(hex);
      void saveAccent(hex);
    } else {
      pending.current = null;
      window.clearTimeout(timer.current);
      void saveAccent(value === DEFAULT_ACCENT ? "" : value);
    }
  };

  const preset = ACCENT_PRESETS.find((p) => p.id === choice);
  const name = preset?.name ?? (choice === SYSTEM_ACCENT ? "System" : "Custom");

  return (
    <GroupRow title="Accent" description="Highlights and selected controls">
      {choice === CUSTOM && <CustomColor value={custom} onPreview={previewCustom} onCommit={(hex) => void saveAccent(hex)} />}
      <Menu.Root>
        <Menu.Trigger
          data-testid="accent-picker"
          aria-label={`Accent: ${name}`}
          className="field macos-no-drag flex h-7 min-w-[128px] cursor-default items-center gap-2 rounded-[7px] pl-2 pr-1.5 text-[12.5px] text-fg"
        >
          {preset ? (
            <Swatch light={preset.light} dark={preset.dark} />
          ) : (
            <Swatch light={choice === CUSTOM ? custom : currentSystemAccent()} />
          )}
          <span className="flex-1 text-left">{name}</span>
          <ChevronsUpDown className="h-3.5 w-3.5 text-fg-3" />
        </Menu.Trigger>
        <MenuPopup align="end" className="min-w-[184px]">
          <Menu.RadioGroup value={choice} onValueChange={(v) => choose(String(v))}>
            {ACCENT_PRESETS.map((p) => (
              <MenuRadioItem key={p.id} value={p.id} closeOnClick data-testid={`accent-option-${p.id}`}>
                <Swatch light={p.light} dark={p.dark} />
                {p.name}
                {p.id === DEFAULT_ACCENT && <span className="ml-auto pl-4 text-[11.5px] text-fg-3">Default</span>}
              </MenuRadioItem>
            ))}
            <MenuSeparator />
            <MenuRadioItem value={SYSTEM_ACCENT} closeOnClick data-testid="accent-option-system">
              <Swatch light={currentSystemAccent()} />
              System
            </MenuRadioItem>
            <MenuRadioItem value={CUSTOM} closeOnClick data-testid="accent-option-custom">
              {custom ? (
                <Swatch light={custom} />
              ) : (
                <span aria-hidden className="size-3 shrink-0 rounded-full" style={{ background: RAINBOW }} />
              )}
              Custom
            </MenuRadioItem>
          </Menu.RadioGroup>
        </MenuPopup>
      </Menu.Root>
    </GroupRow>
  );
}

/** A custom accent: its dot opens the system color picker, and its hex can be typed. */
function CustomColor({
  value,
  onPreview,
  onCommit,
}: {
  value: string;
  onPreview: (hex: string) => void;
  onCommit: (hex: string) => void;
}) {
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value]);

  const commit = () => {
    const hex = normalizeHex(draft);
    setDraft(hex ?? value);
    if (hex && hex !== value) onCommit(hex);
  };

  return (
    <div className="field flex h-7 items-center gap-1.5 rounded-[7px] pl-1.5 pr-2 focus-within:shadow-[0_0_0_3px_var(--accent-soft),inset_0_0_0_1px_color-mix(in_srgb,var(--accent-text)_60%,transparent)]">
      <span className="relative flex size-4 shrink-0">
        <Swatch light={value} className="size-4" />
        <input
          type="color"
          aria-label="Pick the custom accent"
          value={value}
          onChange={(e) => onPreview(e.target.value)}
          className="absolute inset-0 size-full cursor-default opacity-0"
        />
      </span>
      <input
        type="text"
        aria-label="Custom accent color"
        data-testid="accent-custom-hex"
        {...codeInputProps}
        maxLength={7}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={commit}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            commit();
          } else if (e.key === "Escape") {
            setDraft(value);
          }
        }}
        className="w-[60px] bg-transparent font-mono text-[12px] text-fg outline-none"
      />
    </div>
  );
}
