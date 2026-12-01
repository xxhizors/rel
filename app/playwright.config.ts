import { defineConfig, devices } from "@playwright/test";

// Needs the backend with seeded data: `docker compose up -d`, `go run ./cmd/rel`
// and `go run ./cmd/seed` (once). Starts the viewer itself unless it is running.
export default defineConfig({
  testDir: "./e2e",
  use: { baseURL: "http://localhost:3000", ...devices["iPhone 13"], browserName: "chromium" },
  webServer: {
    command: "corepack pnpm dev",
    url: "http://localhost:3000",
    reuseExistingServer: true,
    timeout: 120_000,
  },
});
