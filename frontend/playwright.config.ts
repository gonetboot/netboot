// SPDX-License-Identifier: Apache-2.0

import { defineConfig, devices, type PlaywrightTestConfig } from "@playwright/test";

import { signedInWith } from "./e2e/alice";
import { companyOf } from "./e2e/company";

// The interface in real browsers, served by the real server. Each browser has one of its own, so that both can be tested
// at the same time and may change whatever they like. Their ports are used by nothing else, so it does not matter whether
// a server is running for development. A second checkout is tried beside the first with others (E2E_PORT).
//
// WebKit is what Safari is made with, and every browser on an iPhone.
const port = Number(process.env.E2E_PORT ?? 28082);
const BROWSERS = [
  { name: "chromium", device: devices["Desktop Chrome"], addr: `127.0.0.1:${port}` },
  { name: "firefox", device: devices["Desktop Firefox"], addr: `127.0.0.1:${port + 1}` },
  { name: "webkit", device: devices["Desktop Safari"], addr: `127.0.0.1:${port + 2}` },
];

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  timeout: 60_000, // the longest take 7 s on a fast computer, and 18 on a small one
  expect: { timeout: 10_000 }, // what is written to a slow disk can take longer than the usual five
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  reporter: process.env.CI ? "github" : "list",
  use: { trace: "retain-on-failure" },
  projects: BROWSERS.flatMap(({ name, device, addr }): PlaywrightTestConfig["projects"] & object => {
    const use = { ...device, baseURL: `http://${addr}` };
    return [
      { name: `${name}-setup`, testMatch: "setup.ts", use },
      { name, dependencies: [`${name}-setup`], use: { ...use, storageState: signedInWith(name) } },
    ];
  }),
  webServer: BROWSERS.map(({ name, addr }) => ({
    command: `node e2e/server.mjs ${addr} ${companyOf(name)}`,
    url: `http://${addr}/health`,
    gracefulShutdown: { signal: "SIGTERM" as const, timeout: 5000 },
  })),
});
