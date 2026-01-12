// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "@playwright/test";

import { addSomebody, ALICE, NOBODY } from "./people";

test.use({ storageState: NOBODY });

test("somebody new signs in, chooses their own password, and signs out", async ({
  page,
  playwright,
  baseURL,
  browserName,
}) => {
  const name = `frank-${browserName}`;
  const given = await addSomebody(playwright, baseURL!, name);
  await page.goto("/no/such/page");
  await expect(page).toHaveURL("/login?next=/no/such/page");
  await page.getByLabel("Username").fill(name);
  await page.getByLabel("Password").fill(given);
  await page.keyboard.press("Enter");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Choose your password");
  await page.getByLabel("The password you were given").fill(given);
  await page.getByLabel("New password", { exact: true }).fill(ALICE.password);
  await page.getByLabel("New password again").fill(ALICE.password);
  await page.getByRole("button", { name: "Save and go on" }).click();
  await expect(page).toHaveURL("/no/such/page");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("There is nothing here");

  await page.getByRole("button", { name }).click();
  await expect(page.getByText(`Signed in as ${name}, an operator`)).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL("/login");
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to Netboot");
});

test("a wrong password is told, and written again", async ({ page }) => {
  await page.goto("/login");
  await expect(page.getByLabel("Username")).toBeFocused();
  await page.getByLabel("Username").fill("nobody");
  await page.getByLabel("Password").fill("a guess at it");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("alert")).toHaveText("That name and that password don’t go together.");
  await expect(page.getByLabel("Password")).toBeFocused();
  await expect(page.getByLabel("Password")).toHaveValue("");
});

test("a server that is not there is waited for", async ({ page }) => {
  await page.goto("/login");
  await page.route("**/api/v1/auth", (route) => route.abort());
  await page.route("**/health", (route) => route.abort());
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Netboot does not answer");
  await page.unrouteAll();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to Netboot");
});
