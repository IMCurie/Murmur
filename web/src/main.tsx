import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import { App } from "./App";
import { TooltipProvider } from "./ui/Tooltip";

async function installDemoBridge() {
  if (!import.meta.env.DEV || !new URLSearchParams(window.location.search).has("demo")) return;
  const { createDemoBridge } = await import("./dev/demoBridge");
  window.__CHATBOT_BRIDGE__ = createDemoBridge();
}

const root = document.getElementById("root");
if (root) {
  void installDemoBridge().then(() => {
    createRoot(root).render(
      <StrictMode>
        <TooltipProvider delay={500} closeDelay={0}>
          <App />
        </TooltipProvider>
      </StrictMode>,
    );
  });
}
