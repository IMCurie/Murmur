import { Eye, EyeOff, Minus, Plus } from "lucide-react";
import { useState } from "react";
import { cn } from "./cn";
import { codeInputProps } from "./Settings";

export interface KeyValueRow {
  key: string;
  value: string;
}

/**
 * Rows of name/value pairs (environment variables, HTTP headers) with a
 * trailing "+" row. Values are secrets more often than not, so they're masked
 * until revealed.
 */
export function KeyValueEditor({
  rows,
  onChange,
  keyPlaceholder,
  valuePlaceholder,
  addLabel,
  "data-testid": testId,
}: {
  rows: KeyValueRow[];
  onChange: (rows: KeyValueRow[]) => void;
  keyPlaceholder: string;
  valuePlaceholder: string;
  addLabel: string;
  "data-testid"?: string;
}) {
  const [revealed, setRevealed] = useState(false);
  const update = (i: number, patch: Partial<KeyValueRow>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  const duplicate = (key: string) => key.trim() !== "" && rows.filter((r) => r.key.trim() === key.trim()).length > 1;

  return (
    <div data-testid={testId} className="space-y-1.5">
      {rows.map((row, i) => (
        <div key={i} className="flex items-center gap-1.5">
          <input
            aria-label={`${keyPlaceholder} ${i + 1}`}
            value={row.key}
            onChange={(e) => update(i, { key: e.target.value })}
            placeholder={keyPlaceholder}
            {...codeInputProps}
            className={cn(
              "field h-8 w-[38%] min-w-0 rounded-[8px] px-2.5 font-mono text-[12px] text-fg",
              duplicate(row.key) && "shadow-[0_0_0_1px_var(--warning)]",
            )}
          />
          <input
            aria-label={`${valuePlaceholder} ${i + 1}`}
            type={revealed ? "text" : "password"}
            value={row.value}
            onChange={(e) => update(i, { value: e.target.value })}
            placeholder={valuePlaceholder}
            autoComplete="off"
            {...codeInputProps}
            className="field h-8 min-w-0 flex-1 rounded-[8px] px-2.5 font-mono text-[12px] text-fg"
          />
          <button
            type="button"
            aria-label={`Remove ${row.key || "row"}`}
            onClick={() => onChange(rows.filter((_, j) => j !== i))}
            className="flex h-6 w-6 shrink-0 cursor-default items-center justify-center rounded-full text-fg-3 transition-colors hover:bg-hover hover:text-danger"
          >
            <Minus className="h-3.5 w-3.5" />
          </button>
        </div>
      ))}
      <div className="flex items-center justify-between">
        <button
          type="button"
          onClick={() => onChange([...rows, { key: "", value: "" }])}
          className="flex h-7 cursor-default items-center gap-1 rounded-[6px] px-1 text-[12px] font-medium text-accent-text hover:underline"
        >
          <Plus className="h-3.5 w-3.5" />
          {addLabel}
        </button>
        {rows.some((r) => r.value) && (
          <button
            type="button"
            onClick={() => setRevealed((v) => !v)}
            className="flex h-7 cursor-default items-center gap-1 px-1 text-[12px] text-fg-3 hover:text-fg"
          >
            {revealed ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
            {revealed ? "Hide Values" : "Show Values"}
          </button>
        )}
      </div>
    </div>
  );
}
