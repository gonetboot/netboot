// SPDX-License-Identifier: Apache-2.0

import js from "@eslint/js";
import pluginVitest from "@vitest/eslint-plugin";
import { defineConfigWithVueTs, vueTsConfigs } from "@vue/eslint-config-typescript";
import skipFormatting from "eslint-config-prettier/flat";
import pluginPlaywright from "eslint-plugin-playwright";
import pluginVue from "eslint-plugin-vue";
import { globalIgnores } from "eslint/config";

// The recommended rules of ESLint, of Vue's style guide and of TypeScript, then those of Vitest and Playwright for
// their tests, and last the switch that turns off every rule about layout, because that is Prettier's.
export default defineConfigWithVueTs(
  { name: "app/files-to-lint", files: ["**/*.{ts,vue,mjs}"] },
  globalIgnores(["playwright-report/**", "test-results/**", "coverage/**"]),
  js.configs.recommended,
  pluginVue.configs["flat/recommended"],
  vueTsConfigs.recommended,
  {
    name: "app/node-scripts",
    files: ["scripts/**/*.mjs", "e2e/**/*.mjs"],
    languageOptions: { globals: { console: "readonly", process: "readonly" } },
  },
  {
    ...pluginVitest.configs.recommended,
    files: ["src/**/__tests__/*"],
    rules: {
      ...pluginVitest.configs.recommended.rules,
      // expect's second argument is the message that says which case failed.
      "vitest/valid-expect": ["error", { maxArgs: 2 }],
      // A test may define small components of its own.
      "vue/one-component-per-file": "off",
    },
  },
  { ...pluginPlaywright.configs["flat/recommended"], files: ["e2e/**/*.ts"] },
  skipFormatting,
);
