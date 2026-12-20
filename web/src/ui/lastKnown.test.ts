import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { useLastKnown } from "./lastKnown";

describe("useLastKnown", () => {
  beforeEach(() => localStorage.clear());

  it("passes the live value through before anything is remembered", () => {
    const { result } = renderHook(() => useLastKnown("k", false, false));
    expect(result.current).toBe(false);
  });

  it("shows last visit's value until the live one is known", () => {
    renderHook(() => useLastKnown("k", "11", true));
    const { result, rerender } = renderHook(({ v, known }) => useLastKnown("k", v, known), { initialProps: { v: "", known: false } });
    expect(result.current).toBe("11");
    rerender({ v: "12", known: true });
    expect(result.current).toBe("12");
  });

  it("remembers that a control was absent", () => {
    renderHook(() => useLastKnown<string | null>("k", null, true));
    const { result } = renderHook(() => useLastKnown<string | null>("k", "0", false));
    expect(result.current).toBeNull();
  });
});
