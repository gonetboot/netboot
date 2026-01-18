// SPDX-License-Identifier: Apache-2.0

import { expect, type APIRequestContext, type PlaywrightWorkerArgs } from "@playwright/test";

type BrowserState = Awaited<ReturnType<APIRequestContext["storageState"]>>;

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
  role = "operator",
): Promise<string> {
  const password = "maple-harbor-lantern";
  const asAlice = await playwright.request.newContext({ baseURL, storageState: SIGNED_IN });
  const made = await asAlice.post("/api/v1/users", { data: { username, password, role } });
  expect(made.status(), await made.text()).toBe(201);
  await asAlice.dispose();
  return password;
}

// signInSomebody makes an account like that whose password is already their own, and signs in with it.
export async function signInSomebody(
  playwright: PlaywrightWorkerArgs["playwright"],
  baseURL: string,
  username: string,
  role?: string,
): Promise<{ password: string; browser: BrowserState }> {
  const given = await addSomebody(playwright, baseURL, username, role);
  const password = "a lantern in the harbor";
  const theirs = await playwright.request.newContext({ baseURL });
  await expect(await theirs.post("/api/v1/auth/sign-in", { data: { username, password: given } })).toBeOK();
  await expect(await theirs.post("/api/v1/auth/password", { data: { current: given, password } })).toBeOK();
  const browser = await theirs.storageState();
  await theirs.dispose();
  return { password, browser };
}
