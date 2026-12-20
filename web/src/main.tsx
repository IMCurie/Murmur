import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import "./preloadFonts";
import { App } from "./App";
import type { ComponentType } from "react";
import { MotionConfig } from "motion/react";
import { TooltipProvider } from "./ui/Tooltip";
import { restoreAccent } from "./ui/accent";

let DevDataToggle: ComponentType | null = null;

async function installDemoBridge() {
  if (!import.meta.env.DEV || !new URLSearchParams(window.location.search).has("demo")) return;
  const [{ createDemoBridge }, { applyDataset, currentDataset, withLatency }, { DataToggle }] = await Promise.all([
    import("./dev/demoBridge"),
    import("./dev/worstCase"),
    import("./dev/DataToggle"),
  ]);
  window.__CHATBOT_BRIDGE__ = withLatency(applyDataset(createDemoBridge(), currentDataset()));
  DevDataToggle = DataToggle;
}

// Before anything renders, so the app never shows in the default accent first.
restoreAccent();

const root = document.getElementById("root");
if (root) {
  void installDemoBridge().then(() => {
    createRoot(root).render(
      <StrictMode>
        {/* Honor macOS Reduce Motion: Motion drops transforms and keeps the fades. */}
        <MotionConfig reducedMotion="user">
          <TooltipProvider delay={500} closeDelay={0}>
            <App />
            {DevDataToggle && <DevDataToggle />}
          </TooltipProvider>
        </MotionConfig>
      </StrictMode>,
    );
  });
}
