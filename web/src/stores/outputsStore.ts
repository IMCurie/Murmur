import { create } from "zustand";
import { NO_OUTPUTS, type ChatOutputs } from "../features/outputs/chatOutputs";

/** The open chat's outputs, which the thread works out and the header and panel show. */
export const useOutputsStore = create<{ outputs: ChatOutputs; setOutputs: (outputs: ChatOutputs) => void }>((set) => ({
  outputs: NO_OUTPUTS,
  setOutputs: (outputs) => set({ outputs }),
}));
