// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

test("the interface is served, and nothing in it is refused by its own rules", async ({ page }) => {
  const problems: string[] = [];
  page.on("console", (message) => {
    if (["error", "warning"].includes(message.type())) problems.push(message.text());
  });
  page.on("pageerror", (error) => problems.push(String(error)));
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^(Welcome|Good )/);
  await expect(page).toHaveTitle("Overview · Netboot");
  // The letters come with it: a font that was not let through would not be there.
  const fonts = await page.evaluate(async () => {
    await document.fonts.ready;
    return ["Figtree Variable", "bootstrap-icons"].map((name) => document.fonts.check(`16px "${name}"`));
  });
  expect(fonts).toEqual([true, true]);
  expect(problems).toEqual([]);
});

test("it is dark from the first frame for whoever has it dark, and the button turns it round", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/", { waitUntil: "commit" });
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "dark");
  await page.getByRole("button", { name: "Light or dark" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-bs-theme", "light");
});

test("an address with nothing at it says so, and leads back", async ({ page }) => {
  await page.goto("/no/such/page");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("There is nothing here");
  await expect(page).toHaveTitle("Nothing here · Netboot");
  await page.getByRole("link", { name: "Go to the overview" }).click();
  await expect(page).toHaveURL("/");
});

test("on a phone the menu is a dock, and a window keeps the keyboard until it is closed", async ({ page, tab }) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/");
  await expect(page.getByRole("navigation", { name: "Main", exact: true })).toBeHidden();
  const more = page.getByRole("button", { name: "More" });
  await more.click();
  const window = page.getByRole("dialog", { name: "More" });
  await expect(window).toBeVisible();
  const places: (string | null)[] = [];
  for (let i = 0; i < 5; i++) {
    await page.keyboard.press(tab);
    places.push(await page.evaluate(() => document.activeElement!.closest("dialog, body > *")?.tagName ?? "BODY"));
  }
  expect(places.filter((place) => !["DIALOG", "BODY"].includes(place!))).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();
  await expect(more).toBeFocused();
});

test("on a phone what went wrong is there to its end, and is put away", async ({ page }) => {
  const why = "The database can’t be written to, because the disk that it is on is full.";
  await page.route("**/api/v1/auth/sign-out", (route) => route.fulfill({ status: 503, json: { error: why } }));
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/");
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  const said = page.getByRole("alert");
  await expect(said).toContainText(why);
  await page.keyboard.press("Escape");
  await expect(said).toBeInViewport({ ratio: 1 });
  await said.getByRole("button", { name: "Close" }).click();
  await expect(said).toHaveCount(0);
});
