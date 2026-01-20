// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "@playwright/test";

import { ALICE, signedInWith } from "./alice";

// It comes before all the others, and is a test like them: the server is new, and is set up through its own page. The
// others begin signed in as whoever this makes.
test("the first minute of a server", async ({ page, browserName }) => {
  await page.goto("/");
  await expect(page).toHaveURL("/setup");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Set up Netboot");
  await page.getByLabel("Username").fill(ALICE.username);
  await page.getByLabel("Password", { exact: true }).fill(ALICE.password);
  await page.getByLabel("Password again").fill(ALICE.password);
  await page.getByRole("button", { name: "Make the account" }).click();
  await expect(page).toHaveURL("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Good .*, alice$/);
  await page.context().storageState({ path: signedInWith(browserName) });
});
