import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// In development, Vite serves the UI on :5173 with hot reload and forwards
// API calls to the Go server on :8080. In production the Go binary serves
// the built files itself.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    port: 5173,
    proxy: {
      // Vite's short form rewrites the Host header; the API compares it with
      // Origin to stop cross-site requests, so keep the browser's value.
      "/api": { target: "http://localhost:8080", changeOrigin: false },
      // The bundle imports en.json from the same path, which Vite has to answer itself.
      "/locales": { target: "http://localhost:8080", bypass: ({ url }) => (/[?&](import|t=)/.test(url ?? "") ? url : undefined) },
      "/healthz": "http://localhost:8080",
    },
  },
  build: {
    outDir: "dist",
    // scripts/clean-dist.mjs empties dist/ but keeps .gitkeep, which the Go
    // embed directive needs on a fresh checkout.
    emptyOutDir: false,
  },
});
