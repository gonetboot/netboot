// SPDX-License-Identifier: Apache-2.0

import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./test";

// Every system comes from a mirror that the server is started with (mirror.mjs), and Debian never gets to its end there.

const tileOf = (page: Page, name: string): Locator =>
  page.getByRole("main").locator(".card", { has: page.getByRole("heading", { name, exact: true }) });

test("a system comes ready to boot, and all that came with it goes with it", async ({ page, people, tab }) => {
  const window = page.getByRole("dialog");
  const tile = tileOf(page, "Alpine Linux 3.24");
  const machine = await people.elsewhere();
  const kernel = "/media/alpine-3.24-x86_64/boot/vmlinuz";
  const remove = async (): Promise<void> => {
    await tile.getByRole("button", { name: "More" }).click();
    await page.getByRole("button", { name: "Remove…" }).click();
  };

  await page.goto("/media");
  await page.getByRole("button", { name: "Get Alpine Linux" }).click();
  await expect(window).toHaveAccessibleName("Get Alpine Linux");
  await page.keyboard.press(tab);
  await page.keyboard.press(tab);
  await expect(window.getByRole("radio", { name: "3.24" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(window).toContainText("Alpine Linux 3.23");
  await page.keyboard.press("ArrowLeft");
  await expect(window).toContainText("Its answer file, alpine-install, is ready for it.");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Alpine Linux 3.24 is on its way.")).toBeVisible();
  await expect(window).toBeHidden();
  await expect(tile).toContainText("from its mirror");
  await expect(tile).toContainText("Nobody boots it");
  expect((await machine.get(kernel)).status(), "a machine has no account").toBe(200);

  // Its tile leads to its boot entry wherever that is pressed.
  await tile.click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Alpine Linux 3\.24\s*Ready$/);
  await expect(page.getByLabel("Kernel", { exact: true })).toHaveValue(kernel);
  await expect(page.getByLabel("Answer file").locator("option:checked")).toHaveText("alpine-install");

  // It stays for as long as something is set to it.
  const entry = Number(new URL(page.url()).pathname.split("/").at(-1));
  const group = await page.request.post("/api/v1/groups", { data: { name: "Edge", boot_entry_id: entry } });
  await expect(group).toBeOK();
  await page.getByRole("link", { name: /^Media/ }).click();
  await remove();
  await expect(window).toHaveAccessibleName("Alpine Linux 3.24 can’t be removed yet");
  await expect(window).toContainText("One group boots it.");
  await window.getByRole("link", { name: "Open the group" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Edge");
  await expect(await page.request.delete(`/api/v1${new URL(page.url()).pathname}`)).toBeOK();

  await page.goto("/media");
  await remove();
  await expect(window).toHaveAccessibleName("Remove Alpine Linux 3.24?");
  await expect(window).toContainText("Its boot entry goes with it");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await window.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Alpine Linux 3.24 is removed.")).toBeVisible();
  await expect(tile).toHaveCount(0);
  await expect(page.getByRole("main"), "what had the focus is gone").toBeFocused();
  const gone = await Promise.all([machine.get(kernel), page.request.get(`/api/v1/boot-entries/${entry}`)]);
  expect(gone.map((answer) => answer.status())).toEqual([404, 404]);
});

test("one that is on its way goes on without the page, until somebody stops it", async ({ page, people }) => {
  const window = page.getByRole("dialog");
  const tile = tileOf(page, "Debian 13");
  const halfOfOne = tile.locator("[role=progressbar][aria-valuenow='17']"); // which there are three of
  const machine = await people.elsewhere();

  await page.goto("/media");
  await page.getByRole("button", { name: "Get Debian" }).click();
  await window.getByRole("button", { name: "Get it" }).click();
  await expect(halfOfOne).toBeVisible();
  await page.reload();
  await expect(halfOfOne).toBeVisible();
  await expect(tile).toContainText("50 of 300 KB");
  const there = await machine.get("/media/debian-13-x86_64/boot/vmlinuz");
  expect(there.status(), "machines get nothing before all of it is there").toBe(404);

  await tile.getByRole("button", { name: "Stop getting Debian 13" }).click();
  await expect(window).toHaveAccessibleName("Stop getting Debian 13?");
  await window.getByRole("button", { name: "Stop it" }).click();
  await expect(page.getByText("Getting Debian 13 is stopped.")).toBeVisible();
  await expect(tile).toHaveCount(0);
});

test("an image is sent while somebody looks at another page, and the browser asks before that ends", async ({
  page,
  people,
}) => {
  const window = page.getByRole("dialog");
  const image = "An image that boots. ".repeat(10_000);
  // It would be there at once, so it is held back until there was a look at everything.
  let go = (): void => {};
  const looked = new Promise<void>((resolve) => (go = resolve));
  await page.route("**/api/v1/media/*/image", async (route) => {
    await looked;
    await route.continue();
  });

  await page.goto("/media");
  await page.getByRole("button", { name: "Get Something else" }).click();
  await expect(window.getByLabel("What it is")).toBeFocused();
  await page.keyboard.type("Rescue disk");
  await page.keyboard.press("Tab");
  await page.keyboard.type("7");
  const dataTransfer = await page.evaluateHandle((content) => {
    const dragged = new DataTransfer();
    dragged.items.add(new File([content], "rescue.iso"));
    return dragged;
  }, image);
  await window.dispatchEvent("drop", { dataTransfer });
  await expect(window).toContainText("rescue.iso");
  await window.getByLabel("Version").press("Enter");
  await expect(window).toContainText("Keep this tab open until it is all there.");
  await window.getByRole("button", { name: "Close" }).click();
  await expect(tileOf(page, "Rescue disk 7")).toContainText("On its way");

  await page.getByRole("link", { name: /^Boot entries/ }).click();
  const asked = page.waitForEvent("dialog");
  await page.close({ runBeforeUnload: true });
  expect((await asked).type()).toBe("beforeunload");
  await (await asked).dismiss();
  go();
  await expect(page.getByText("All of rescue.iso is there.")).toBeVisible();

  await page.getByRole("link", { name: /^Media/ }).click();
  await expect(tileOf(page, "Rescue disk 7")).toContainText("210 KB, uploaded by alice");
  const machine = await people.elsewhere();
  const sent = await machine.get("/media/rescue-disk-7-x86_64/image.iso");
  expect((await sent.text()) === image, "what a machine gets is what was dropped").toBe(true);
});

test("the bootloaders are got on a phone, and a viewer can do nothing there", async ({ page, people }) => {
  const main = page.getByRole("main");
  const wide = (): Promise<number> => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/media");
  await expect(main).toContainText("Machines can’t start: the bootloaders are missing");
  expect(await wide()).toBeLessThanOrEqual(0);
  await main.getByRole("button", { name: "Get them", exact: true }).click();
  await expect(main.getByRole("button", { name: "Get them again" })).toBeVisible();
  const machine = await people.elsewhere();
  expect((await machine.get("/media/ipxe/snponly.efi")).status()).toBe(200);

  await people.become("viola", "viewer");
  await page.reload();
  await expect(main).toContainText("Every machine loads one of these first");
  await expect(main.getByRole("button")).toHaveCount(0);
  expect(await wide()).toBeLessThanOrEqual(0);
  const refused = await Promise.all(
    ["media", "media/bootloaders"].map((what) => page.request.post(`/api/v1/${what}`, { data: {} })),
  );
  expect(refused.map((answer) => answer.status())).toEqual([403, 403]);
});
