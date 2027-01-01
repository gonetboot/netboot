// SPDX-License-Identifier: Apache-2.0

import { fileURLToPath } from "node:url";

import { configDefaults, defineConfig, mergeConfig } from "vitest/config";

import viteConfig from "./vite.config.ts";

// On the build's own settings, so that the tests see the @ alias and Vue as the app does.
export default defineConfig((env) =>
  mergeConfig(viteConfig(env), {
    test: {
      environment: "jsdom",
      setupFiles: ["./src/__tests__/setup.ts"],
      testTimeout: 30_000, // because a computer with much else to do is no reason for a test to fail
      restoreMocks: true,
      unstubGlobals: true,
      exclude: [...configDefaults.exclude, "e2e/**"],
      root: fileURLToPath(new URL("./", import.meta.url)),
      coverage: {
        include: ["src/**/*.{ts,vue}"],
        exclude: ["src/**/__tests__/**", "src/main.ts", "src/env.d.ts"],
        reporter: ["text-summary"],
        // A little below what the tests reach. Raise them when that rises, and never lower them.
        thresholds: { statements: 99.2, branches: 98.4, functions: 98.7, lines: 99.4 },
      },
    },
  }),
);
