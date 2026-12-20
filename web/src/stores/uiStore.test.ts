import { describe, expect, it } from "vitest";
import { ARTIFACT_WIDTH, clampArtifactWidth, useUIStore } from "./uiStore";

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

describe("sidebar and artifact panel in a narrow window", () => {
  const at = (width: number) => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: width });
    useUIStore.setState({ sidebarOpen: true, artifactOpen: false });
  };

  it("keeps both open when the window holds the sidebar, the chat and the panel", () => {
    at(1180);
    useUIStore.getState().openArtifact({ artifactId: "a" });
    expect(useUIStore.getState()).toMatchObject({ sidebarOpen: true, artifactOpen: true });
  });

  it("puts the sidebar away to open the panel at the minimum window width", () => {
    at(760);
    useUIStore.getState().openArtifact({ artifactId: "a" });
    expect(useUIStore.getState()).toMatchObject({ sidebarOpen: false, artifactOpen: true });
  });

  it("closes the panel when the sidebar is asked back in that window", () => {
    at(760);
    useUIStore.getState().openArtifact({ artifactId: "a" });
    useUIStore.getState().toggleSidebar();
    expect(useUIStore.getState()).toMatchObject({ sidebarOpen: true, artifactOpen: false });
  });

  it("hides the sidebar when the window narrows with the panel open", () => {
    at(1180);
    useUIStore.getState().openArtifact({ artifactId: "a" });
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 760 });
    useUIStore.getState().setArtifactWidth(useUIStore.getState().artifactWidth);
    expect(useUIStore.getState()).toMatchObject({ sidebarOpen: false, artifactOpen: true, artifactWidth: 760 - 380 });
  });
});

describe("the chat's outputs in the panel", () => {
  it("opens the outputs, puts the panel away when asked again, and opens an artifact from them with a way back", () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 1440 });
    useUIStore.setState({ artifactOpen: false, panelView: "item", outputsBack: false });
    const ui = () => useUIStore.getState();

    ui().toggleOutputs();
    expect(ui()).toMatchObject({ artifactOpen: true, panelView: "outputs" });
    ui().openArtifact({ artifactId: "a" }, { fromOutputs: true });
    expect(ui()).toMatchObject({ panelView: "item", outputsBack: true });
    // From the artifact, the button brings the outputs back instead of closing the panel.
    ui().toggleOutputs();
    expect(ui()).toMatchObject({ artifactOpen: true, panelView: "outputs" });
    ui().toggleOutputs();
    expect(ui().artifactOpen).toBe(false);

    ui().openArtifact({ artifactId: "b" });
    expect(ui()).toMatchObject({ artifactOpen: true, panelView: "item", outputsBack: false });
  });
});
