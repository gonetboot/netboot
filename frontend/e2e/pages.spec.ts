// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "@playwright/test";

test("the interface is served, and nothing in it is refused by its own rules", async ({ page }) => {
  const problems: string[] = [];
  page.on("console", (message) => {
    if (["error", "warning"].includes(message.type())) problems.push(message.text());
  });
  page.on("pageerror", (error) => problems.push(String(error)));
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Netboot");
  await expect(page).toHaveTitle("Netboot");
  expect(problems).toEqual([]);
});

test("it is dark from the first frame for whoever has it dark", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/", { waitUntil: "commit" });
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");
});

test("an address with nothing at it says so, and leads back", async ({ page }) => {
  await page.goto("/no/such/page");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("There is nothing here");
  await expect(page).toHaveTitle("Nothing here · Netboot");
  await page.getByRole("link").click();
  await expect(page).toHaveURL("/");
});
