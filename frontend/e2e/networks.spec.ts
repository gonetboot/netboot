// SPDX-License-Identifier: Apache-2.0

import { signedInWith } from "./alice";
import { expect, test } from "./test";

test("a network is added, looked at, changed and deleted", async ({ page }) => {
  // As on a network of its own, where Netboot is spoken to over plain HTTP: a browser gives a page no clipboard there.
  await page.addInitScript(() => Object.defineProperty(Navigator.prototype, "clipboard", { value: undefined }));
  const window = page.getByRole("dialog");
  const more = page.getByRole("main").getByRole("button", { name: "More" });
  const key = page.getByRole("main").getByRole("list").first();

  await page.goto("/networks");
  await page.getByRole("button", { name: "Add network" }).first().click();
  await expect(window.getByLabel("Name", { exact: true })).toBeFocused();
  await page.keyboard.type("Office");
  await page.keyboard.press("Tab");
  await page.keyboard.type("10.30.0.77/24");
  await window.getByLabel("Gateway").fill("10.31.0.1");
  await window.getByLabel("Name servers").fill("10.20.0.53, 10.20.0.54");
  await window.getByRole("switch").check();
  await expect(window.getByText("254 addresses for machines, 100 of them to give out.")).toBeVisible();
  await window.getByLabel("Gateway").press("Enter");
  await expect(window.getByLabel("Gateway")).toHaveAccessibleDescription(
    "On 10.30.0.0/24 this can be an address from 10.30.0.1 to 10.30.0.254.",
  );
  await window.getByLabel("Gateway").fill("10.30.0.1");
  await expect(window.getByText("10.30.0.0, 10.30.0.1 and 10.30.0.255 are reserved.")).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page.getByText("Office is added.")).toBeVisible();
  await expect(window).toBeHidden();

  // Its tile leads to it wherever that is pressed.
  const tile = page.getByRole("main").locator(".card", { has: page.getByRole("link", { name: "Office" }) });
  await expect(tile).toContainText("10.30.0.100 to .199");
  await tile.click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Office");
  await expect(page).toHaveURL(/\/networks\/\d+$/);
  await expect(key).toContainText("100 free to give out");
  await expect(key).toContainText("3 reserved");
  for (const [i, words] of [
    [0, "Network address10.30.0.0"],
    [1, "Gateway10.30.0.1"],
    [255, "Broadcast address10.30.0.255"],
  ] as const) {
    await page.locator(".nb-map .nb-spot").nth(i).hover();
    await expect(page.getByText(words)).toBeVisible();
  }

  await page.getByLabel("To", { exact: true }).fill("10.30.0.219");
  await page.getByLabel("MTU").fill("nine thousand");
  await expect(page.getByText("You changed 2 things")).toBeVisible();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByLabel("MTU")).toBeFocused();
  await expect(page.getByLabel("MTU")).toHaveAccessibleDescription(/^An MTU is from 68 to 65535\./);
  await page.getByLabel("MTU").fill("9000");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(key).toContainText("120 free to give out");

  await more.click();
  await page.getByRole("button", { name: "Next free address" }).click();
  await expect(page.getByText("10.30.0.2 is free, and copied.")).toBeVisible();
  await expect(more).toBeFocused();
  await page.getByLabel("Domain").press("ControlOrMeta+V");
  await expect(page.getByLabel("Domain")).toHaveValue("10.30.0.2");
  await page.getByRole("button", { name: "Undo" }).click();
  await page.reload();
  await expect(page.getByLabel("MTU")).toHaveValue("9000");

  await more.click();
  await page.getByRole("button", { name: "Delete…" }).click();
  await expect(window.getByRole("heading", { level: 2 }).first()).toHaveText("Delete Office?");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/networks");
  await expect(page.getByText("Office is deleted.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Office" })).toHaveCount(0);
});

test("a viewer looks through a large one, also on a phone, and can change nothing", async ({
  page,
  people,
  browserName,
}) => {
  const hers = await people.elsewhere({ storageState: signedInWith(browserName) });
  const wanted = { name: "Campus", subnet: "10.60.0.0/16", range_from: "10.60.128.0", range_to: "10.60.191.255" };
  const made = await hers.post("/api/v1/networks", { data: wanted });
  expect(made.status(), await made.text()).toBe(201);

  await people.become("olivia", "viewer");
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/networks");
  await page.getByRole("link", { name: "Campus" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Campus");
  await expect(page.getByRole("main").getByRole("textbox")).toHaveCount(0);
  await expect(page.getByRole("definition").filter({ hasText: "10.60.128.0 to 10.60.191.255" })).toBeVisible();
  const spots = page.locator(".nb-map .nb-spot");
  await expect(spots).toHaveCount(256);
  await spots.nth(130).click();
  await expect(page.getByText("10.60.130.0 to 10.60.130.255")).toBeVisible();
  await expect(spots).toHaveCount(256);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  await page.getByRole("button", { name: "Back" }).press("Enter");
  await expect(page.getByRole("img", { name: "The addresses of Campus: 0 machines" })).toBeFocused();
  const refused = await page.request.delete(`/api/v1${new URL(page.url()).pathname}`);
  expect(refused.status()).toBe(403);

  await expect(await hers.delete(`/api/v1${new URL(page.url()).pathname}`)).toBeOK();
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("There is nothing here");
});
