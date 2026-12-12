export default {
  name: "AI Chatbot",
  identifier: "dev.imcurie.aichatbot",
  version: "0.1.0",
  main: "./cmd/chatbot",
  devUrl: "http://localhost:5173",
  devCommand: "pnpm --dir web run dev",
  buildCommand: "pnpm --dir web run build",
  frontendDist: "web/dist",
  bindings: "web/src/bridge/mygo.ts",
  out: "build",
  urlSchemes: ["aichatbot"],
  macos: {
    minimumSystemVersion: "13.0",
  },
};
