import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// In development Vite serves the SPA and proxies /api to the Go server, so
// the browser sees one origin, exactly as in production where Go serves both.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: { "/api": "http://127.0.0.1:8080" },
  },
  build: {
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
  },
  test: {
    include: ["src/**/*.test.{ts,tsx}"],
    // Pure modules run in node; component tests opt into jsdom per file.
    environment: "node",
    setupFiles: ["./src/test/setup.ts"],
  },
});
