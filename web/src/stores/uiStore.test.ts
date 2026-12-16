import { describe, expect, it } from "vitest";
import { ARTIFACT_WIDTH, clampArtifactWidth } from "./uiStore";

describe("clampArtifactWidth", () => {
  it("keeps the panel between its minimum and what leaves the chat column room", () => {
    expect(clampArtifactWidth(100, 1440, true)).toBe(ARTIFACT_WIDTH.min);
    expect(clampArtifactWidth(600.4, 1440, true)).toBe(600);
    expect(clampArtifactWidth(5000, 1440, true)).toBe(1440 - 380 - 256);
    expect(clampArtifactWidth(5000, 1440, false)).toBe(1440 - 380);
  });

  it("never goes below the minimum in a narrow window", () => {
    expect(clampArtifactWidth(540, 700, true)).toBe(ARTIFACT_WIDTH.min);
  });
});
