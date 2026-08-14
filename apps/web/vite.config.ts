import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// COOP/COEP enable crossOriginIsolation → 5µs performance.now() resolution and
// SharedArrayBuffer (PRD §14; research on clock clamping). Safe for local dev.
const coiHeaders = {
  "Cross-Origin-Opener-Policy": "same-origin",
  "Cross-Origin-Embedder-Policy": "require-corp",
};

export default defineConfig({
  plugins: [react()],
  server: { port: 5173, headers: coiHeaders },
  // `vite preview` (used in the Docker image) needs its own headers block.
  preview: { port: 5173, headers: coiHeaders },
});
