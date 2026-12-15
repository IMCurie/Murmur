import { Search, X } from "lucide-react";
import { forwardRef, type ReactNode } from "react";
import { cn } from "./cn";
import { codeInputProps } from "./Settings";

/** A rounded search field with a magnifier and a clear button, like NSSearchField. */
export const SearchField = forwardRef<
  HTMLInputElement,
  {
    value: string;
    onChange: (value: string) => void;
    placeholder?: string;
    className?: string;
    "aria-label"?: string;
    "data-testid"?: string;
    autoFocus?: boolean;
  }
>(function SearchField({ value, onChange, placeholder = "Search", className, ...rest }, ref) {
  return (
    <label className={cn("relative flex items-center", className)}>
      <Search className="pointer-events-none absolute left-2.5 h-[14px] w-[14px] text-fg-3" />
      <input
        ref={ref}
        type="text"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape" && value) {
            e.stopPropagation();
            onChange("");
          }
        }}
        placeholder={placeholder}
        aria-label={rest["aria-label"] ?? placeholder}
        data-testid={rest["data-testid"]}
        autoFocus={rest.autoFocus}
        {...codeInputProps}
        className="field h-8 w-full rounded-[8px] pl-8 pr-7 text-[13px] text-fg placeholder:text-fg-3"
      />
      {value && (
        <button
          type="button"
          aria-label="Clear search"
          onClick={() => onChange("")}
          className="absolute right-1.5 flex h-5 w-5 cursor-default items-center justify-center rounded-full text-fg-3 hover:text-fg"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      )}
    </label>
  );
});

/** A macOS segmented control for 2–4 mutually exclusive options. */
export function Segmented<T extends string>({
  value,
  onChange,
  options,
  className,
  "aria-label": ariaLabel,
}: {
  value: T;
  onChange: (value: T) => void;
  options: Array<{ value: T; label: ReactNode }>;
  className?: string;
  "aria-label"?: string;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={ariaLabel}
      className={cn("inline-flex h-8 shrink-0 items-center gap-px rounded-[8px] bg-black/[0.05] p-[2px] dark:bg-white/[0.06]", className)}
    >
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange(opt.value)}
            className={cn(
              "h-full cursor-default select-none whitespace-nowrap rounded-[6px] px-3 text-[12.5px] font-medium transition-[background-color,color,box-shadow] duration-150",
              active ? "bg-raised text-fg shadow-[0_0_0_0.5px_var(--border-strong),0_1px_2px_rgba(0,0,0,0.08)] dark:bg-white/15" : "text-fg-2 hover:text-fg",
            )}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
}
