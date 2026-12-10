import { defineConfig, devices } from "@playwright/test";

// The stand (remote, users, server) is made in e2e/stand.ts. E2E_IMAGE runs
// the server from that container image instead of the binary in ../bin.
export default defineConfig({
  testDir: "e2e",
  outputDir: "e2e/.out",
  globalSetup: "./e2e/stand.ts",
  workers: 1,
  retries: 0,
  reporter: "list",
  use: { trace: "retain-on-failure" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"] } }],
});
