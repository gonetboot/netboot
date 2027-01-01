// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

const KEY = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBtN7cVx2QmRzK4yWfHs9uLd3EgJpXa6ToiY8bCq5Z1M";

// These are for all machines of the server, so this is the only test that changes them.
test("an operator says once who can log in to the machines and where those are", async ({ page, people }) => {
  await people.become("nadia");
  const window = page.getByRole("dialog");
  const nobody = page.getByText("nobody can log in to it");
  const row = page.getByRole("listitem").filter({ hasText: "carla@laptop" });
  const bar = page.getByRole("region", { name: "Changes" });

  await page.goto("/settings/account");
  await page.getByRole("link", { name: "Install defaults" }).click();
  await expect(nobody).toBeVisible();
  await page.getByRole("button", { name: "Add a key" }).click();
  await expect(window.getByLabel("SSH public key")).toBeFocused();
  await page.keyboard.insertText(KEY.slice(0, 60));
  await window.getByRole("button", { name: "Add it" }).click();
  await expect(window.getByLabel("SSH public key")).toHaveAccessibleDescription(
    /is no public key, or its end is missing/,
  );
  await window.getByLabel("SSH public key").fill(`${KEY} carla@laptop\n`);
  await expect(window.getByRole("status")).toHaveText("An ed25519 key, named carla@laptop.");
  await window.getByRole("button", { name: "Add it" }).click();
  await expect(row).toContainText("ssh-ed25519 AAAAC3Nza…5Z1M");
  await expect(nobody).toBeHidden();

  // One that is wrong keeps all of them from being saved.
  await page.getByLabel("Time zone", { exact: true }).fill("Berlin time");
  await expect(bar).toContainText("You changed 2 things");
  await bar.getByRole("button", { name: "Save" }).click();
  await expect(page.getByLabel("Time zone", { exact: true })).toBeFocused();
  await page.keyboard.press("ControlOrMeta+A");
  await page.keyboard.type("Europe/Berlin");
  await bar.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("Time zone", { exact: true })).toHaveValue("Europe/Berlin");
  await expect(row).toBeVisible();

  // A machine is given them, as nothing nearer to it says otherwise.
  const { items } = (await (await page.request.get("/api/v1/templates")).json()) as {
    items: Record<string, unknown>[];
  };
  const template_id = items.find(({ name }) => name === "debian-preseed")!.id;
  const kernel = "/media/debian-13/linux";
  const entry = {
    name: "Debian by the defaults",
    icon: "debian",
    method: "linux",
    arch: "x86_64",
    kernel,
    template_id,
  };
  const added = await page.request.post("/api/v1/boot-entries", { data: entry });
  await expect(added).toBeOK();
  const at = `/api/v1/boot-entries/${((await added.json()) as { id: number }).id}`;
  const sent = await page.request.post(`${at}/preview`, { data: { changes: {} } });
  const { answers } = (await sent.json()) as { answers: { text: string } };
  expect(answers.text).toContain(`${KEY} carla@laptop`);
  expect(answers.text).toContain("d-i time/zone string Europe/Berlin");
  await expect(await page.request.delete(at)).toBeOK();

  await row.getByRole("button", { name: "Take carla@laptop away" }).click();
  await expect(page.getByText("The ones that have it keep it.")).toBeVisible();
  await expect(nobody).toBeVisible();
  await page.getByLabel("Time zone", { exact: true }).fill("");
  await bar.getByRole("button", { name: "Save" }).click();
  await expect(bar).toBeHidden();
  await page.reload();
  await expect(nobody).toBeVisible();
  await expect(row).toHaveCount(0);
});
