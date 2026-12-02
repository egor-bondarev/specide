import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  test: {
    root: "spike",
    include: ["**/*.spike.test.ts"],
    environment: "jsdom",
    setupFiles: ["../src/test/setup.ts"],
    testTimeout: 30_000,
    // Candidates share one jsdom document; run files one by one.
    fileParallelism: false,
    css: false,
  },
});
