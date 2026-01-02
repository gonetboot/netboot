// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices } from "@playwright/test";

// The interface in real browsers, served by the real server. A port of its own, so that it does not matter whether a
// server is running for development.
const ADDR = "127.0.0.1:18083";

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  reporter: process.env.CI ? "github" : "list",
  use: { baseURL: `http://${ADDR}`, trace: "retain-on-failure" },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
  ],
  webServer: {
    command: `node e2e/server.mjs ${ADDR}`,
    url: `http://${ADDR}/health`,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5000 },
  },
});
