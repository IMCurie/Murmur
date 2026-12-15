// Dev-only chrome: swaps the ?demo bridge's dataset. Never rendered in production builds.
import { DATASETS, currentDataset, type Dataset } from "./worstCase";

const LABEL: Record<Dataset, string> = {
  demo: "Demo data",
  worst: "Worst case",
  empty: "Empty",
  one: "One",
  many: "1,284 rows",
};

export function DataToggle() {
  const active = currentDataset();
  const pick = (d: Dataset) => {
    const url = new URL(window.location.href);
    if (d === "demo") url.searchParams.delete("data");
    else url.searchParams.set("data", d);
    window.location.replace(url);
  };
  return (
    <div
      style={{ font: "12px -apple-system, system-ui, sans-serif", zIndex: 2147483647 }}
      className="fixed bottom-3 left-1/2 flex -translate-x-1/2 gap-0.5 rounded-full bg-[#e5e5e5] p-0.5 text-[#333] shadow-sm"
    >
      {DATASETS.map((d) => (
        <button
          key={d}
          type="button"
          onClick={() => pick(d)}
          className={`whitespace-nowrap rounded-full px-2.5 py-1 ${d === active ? "bg-white shadow-sm" : ""}`}
        >
          {LABEL[d]}
        </button>
      ))}
    </div>
  );
}
