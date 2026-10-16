// SPDX-License-Identifier: Apache-2.0

import { expect, numberOf, test } from "./test";

test("something to boot is added, finished later, copied and deleted", async ({ page }) => {
  const window = page.getByRole("dialog");
  const title = page.getByRole("heading", { level: 1 });
  const kernel = page.getByLabel("Kernel", { exact: true });
  const script = page.getByLabel("Script", { exact: true });
  const variables = page.getByRole("group", { name: "Variables" });
  const more = page.getByRole("main").getByRole("button", { name: "More" });
  const remove = async (name: string): Promise<void> => {
    await more.click();
    await page.getByRole("button", { name: "Delete…" }).click();
    await expect(window.getByRole("heading", { level: 2 })).toHaveText(`Delete ${name}?`);
    await window.getByRole("button", { name: "Delete" }).click();
    await expect(page).toHaveURL("/boot-entries");
    await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
  };

  await page.goto("/boot-entries");
  await page.getByRole("button", { name: "Add boot entry" }).first().click();
  await expect(window.getByLabel("Name")).toBeFocused();
  await page.keyboard.type("Rescue shell");
  await window.getByRole("radio", { name: "Rescue", exact: true }).check();
  await window.getByLabel("Name").press("Enter");
  await expect(page.getByText("Rescue shell is added.")).toBeVisible();
  const row = page.getByRole("listitem").filter({ has: page.getByRole("link", { name: "Rescue shell" }) });
  await expect(row).toContainText("It has no kernel yet, so no machine can start it");

  // What is missing is said until it is there, and what is wrong comes first.
  await row.getByRole("link").click();
  await expect(title).toHaveText(/^Rescue shell\s*Incomplete$/);
  await expect(kernel).toHaveAccessibleDescription("It needs one: a path on this server, or a whole address.");
  await kernel.fill("rescue/vmlinuz");
  await page.getByLabel("Initrd").fill("/media/rescue/initrd.img  /media/rescue/firmware.img");
  await variables.getByRole("button", { name: "Add one" }).click();
  await page.keyboard.type("filesystem");
  await page.keyboard.press("Tab");
  await page.keyboard.type("xfs");
  await expect(page.getByText("You changed 3 things")).toBeVisible();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(kernel).toBeFocused();
  await expect(kernel).toHaveAccessibleDescription(/^This is neither a path on this server/);
  await kernel.fill("/media/rescue/vmlinuz");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(title).toHaveText(/^Rescue shell\s*Ready$/);
  await page.reload();
  await expect(page.getByLabel("Initrd")).toHaveValue("/media/rescue/initrd.img /media/rescue/firmware.img");
  await expect(variables.getByLabel("Value of filesystem")).toHaveValue("xfs");

  // What a machine would be sent can be read before it is saved.
  await page.getByLabel("Answer file").selectOption("debian-preseed");
  await page.getByRole("button", { name: "See what it sends" }).click();
  await expect(window.getByRole("region", { name: "Boot script" })).toContainText(
    /kernel http:\S+\/media\/rescue\/vmlinuz initrd=initrd.magic/,
  );
  await window.getByRole("button", { name: "Answer file" }).click();
  await expect(window.getByRole("region", { name: "Answer file" })).toContainText("/install/example/done");
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();
  await page.getByRole("button", { name: "Undo" }).click();

  // A copy has all of it, and is another one from then on.
  await more.press("Enter");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(window.getByLabel("Name")).toBeFocused();
  await window.getByLabel("Name").fill("Rescue script");
  await page.keyboard.press("Enter");
  await expect(title).toHaveText(/^Rescue script\s*Ready$/);
  await expect(page.getByLabel("Stored as")).toHaveValue("rescue-script");
  await expect(kernel).toHaveValue("/media/rescue/vmlinuz");
  await expect(variables.getByLabel("Value of filesystem")).toHaveValue("xfs");
  await page.getByLabel("How it boots").selectOption("iPXE script");
  await script.press("ControlOrMeta+End");
  await page.keyboard.type("shell");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText(/^You changed/)).toBeHidden();
  await page.reload();
  await expect(script).toHaveValue("#!ipxe\nshell");

  await remove("Rescue script");
  await page.getByRole("link", { name: "Rescue shell" }).click();
  await expect(kernel, "which is as it was").toHaveValue("/media/rescue/vmlinuz");
  await remove("Rescue shell");
});

test("Windows is added on a phone, and a viewer is told all but its password", async ({ page, people }) => {
  const window = page.getByRole("dialog");
  const add = window.getByRole("button", { name: "Add boot entry" });
  await page.setViewportSize({ width: 390, height: 780 });
  await expect(
    await page.request.post("/api/v1/boot-entries", { data: { name: "Windows 11", arch: "x86_64", method: "iso" } }),
  ).toBeOK();

  // The window is longer than the screen, and its button is at the end.
  await page.goto("/boot-entries");
  await page.getByRole("button", { name: "Add boot entry" }).first().click();
  await window.getByLabel("Name", { exact: true }).fill("windows 11");
  await window.getByRole("radio", { name: "Windows PE" }).check();
  await window.getByRole("radio", { name: "Windows", exact: true }).check();
  await add.click();
  const name = window.getByLabel("Name", { exact: true }).first();
  await expect(name).toBeFocused();
  await expect(name).toBeInViewport();
  await expect(name).toHaveAccessibleDescription("There is a boot entry called Windows 11 already.");
  await name.fill("Windows Server 2025");
  for (const file of ["bootmgr", "bcd", "boot.sdi", "boot.wim"])
    await window.getByLabel(`Value of ${file}`).fill(`/media/windows-server-2025-x86_64/sources/${file}`);
  await add.click();
  await expect(page.getByText("Windows Server 2025 is added.")).toBeVisible();

  await page.getByRole("link", { name: "Windows Server 2025" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Windows Server 2025\s*Ready$/);
  await page.getByLabel("Product key").fill("12345");
  await page.getByLabel("Administrator password").fill("a lantern in the harbor");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByLabel("Product key")).toBeFocused();
  await expect(page.getByLabel("Product key")).toHaveAccessibleDescription(/^This is five times five/);
  await page.getByLabel("Product key").fill("");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);

  await people.become("nina", "viewer");
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^Windows Server 2025\s*Ready$/);
  await expect(page.getByRole("main").getByRole("textbox")).toHaveCount(0);
  await expect(page.getByRole("definition").filter({ hasText: "sources/boot.wim" })).toBeVisible();
  await expect(page.getByRole("definition").filter({ hasText: "Not shown" })).toBeVisible();
  const at = `/api/v1/boot-entries/${await numberOf(page.request, "boot-entries", "Windows Server 2025")}`;
  const sent = (await (await page.request.get(at)).json()) as Record<string, unknown>;
  expect([sent.variables, sent.hidden_variables], "nor is it sent").toEqual([{}, ["windows_admin_password"]]);
  expect((await page.request.delete(at)).status()).toBe(403);
});
