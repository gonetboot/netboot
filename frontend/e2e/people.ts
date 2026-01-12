// SPDX-License-Identifier: Apache-2.0

import { expect, type PlaywrightWorkerArgs } from "@playwright/test";

// The server's first account, which setup.ts makes.
export const ALICE = { username: "alice", password: "correct horse battery" };

// Where the browser is kept that she is signed in with. The folder is emptied before each run.
export const SIGNED_IN = "test-results/alice.json";

export const NOBODY = { cookies: [], origins: [] };

// addSomebody has alice make an account, for a test that ends sessions or changes passwords: hers is everybody's. The
// name has to be one that no other test uses, nor the same test in the other browser.
export async function addSomebody(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string,
  username: string,
): Promise<string> {
  const password = "maple-harbor-lantern";
  const asAlice = await playwright.request.newContext({ baseURL, storageState: SIGNED_IN });
  const made = await asAlice.post("/api/v1/users", { data: { username, password, role: "operator" } });
  expect(made.status(), await made.text()).toBe(201);
  await asAlice.dispose();
  return password;
}
