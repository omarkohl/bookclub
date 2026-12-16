import { defineConfig } from "@playwright/test";

// Renders the README screenshots: `npm run screenshots` after `make build`.
export default defineConfig({
  testDir: "./screenshots",
  testMatch: "*.shots.ts",
  timeout: 60_000,
  use: { browserName: "chromium", locale: "en-US" },
});
