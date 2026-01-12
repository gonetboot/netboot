// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices } from "@playwright/test";

import { SIGNED_IN } from "./e2e/people";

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
    { name: "setup", testMatch: "setup.ts", use: { ...devices["Desktop Chrome"] } },
    {
      name: "chromium",
      dependencies: ["setup"],
      use: { ...devices["Desktop Chrome"], storageState: SIGNED_IN },
    },
    {
      name: "firefox",
      dependencies: ["setup"],
      use: { ...devices["Desktop Firefox"], storageState: SIGNED_IN },
    },
  ],
  webServer: {
    command: `node e2e/server.mjs ${ADDR}`,
    url: `http://${ADDR}/health`,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5000 },
  },
});
