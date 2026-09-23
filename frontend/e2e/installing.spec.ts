// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

// How a machine asks for what it is to boot. Nobody else counts as one.
const MACHINE = { userAgent: "iPXE/1.21.1" };

test("a machine installs, and its page says how far it is until it needs somebody", async ({ page, people }) => {
  const main = page.getByRole("main");
  const window = page.getByRole("dialog");
  const title = page.getByRole("heading", { level: 1 });
  const steps = main.locator(".nb-steps li");
  const mac = "52:54:00:73:00:01";
  const { items } = (await (await page.request.get("/api/v1/templates")).json()) as {
    items: Record<string, unknown>[];
  };
  const entry = await page.request.post("/api/v1/boot-entries", {
    data: {
      name: "Debian for the depot",
      arch: "x86_64",
      method: "linux",
      kernel: "/media/depot/vmlinuz",
      cmdline: "auto=true url={{ autoinstall_url }}",
      template_id: items.find(({ name }) => name === "debian-preseed")!.id,
    },
  });
  expect(entry.status(), await entry.text()).toBe(201);
  const { id: boot_entry_id } = (await entry.json()) as { id: number };
  const made = await page.request.post("/api/v1/machines", {
    data: { name: "depot01", boot_entry_id, interfaces: [{ mac }] },
  });
  expect(made.status(), await made.text()).toBe(201);
  const { id } = (await made.json()) as { id: number };

  const machine = await people.elsewhere(MACHINE);
  const boots = async (): Promise<string> => (await machine.get(`/boot.ipxe?mac=${mac}`)).text();
  const tokenIn = (script: string): string => /\/autoinstall\/(\w+)/.exec(script)![1]!;
  // The page looks every few seconds how it is doing. Nobody waits for that here.
  await page.clock.install();
  const later = (): Promise<void> => page.clock.fastForward(5_000);

  await page.goto(`/machines/${id}`);
  await expect(title).toHaveText(/^depot01\s*Next boot$/);
  await expect(main.getByRole("radio", { name: "Installs Debian for the depot" })).toBeChecked();

  const token = tokenIn(await boots());
  await later();
  await expect(title).toHaveText(/^depot01\s*Booting$/);
  await expect(main.getByRole("heading", { name: "Just booted" })).toBeVisible();

  const answers = await machine.get(`/autoinstall/${token}`);
  expect(await answers.text()).toContain(`/install/${token}/done`);
  await later();
  await expect(title).toHaveText(/^depot01\s*Installing$/);
  await expect(main.getByRole("heading", { name: "Installing now" })).toBeVisible();
  await expect(steps.filter({ hasText: "Fetched its answer file" })).toHaveCount(1);

  await expect(await machine.post(`/install/${token}/done`)).toBeOK();
  await later();
  await expect(title).toHaveText(/^depot01\s*Installed$/);
  expect(await boots(), "nothing is installed twice").not.toContain("vmlinuz");
  await later();
  await expect(steps.last()).toContainText("Restarted from its own disk");

  // It installs again only once somebody has read what that does.
  await main
    .getByRole("link", { name: "Install again…" })
    .or(main.getByRole("button", { name: "Install again…" }))
    .first()
    .click();
  await expect(window.getByRole("heading", { level: 2 }).first()).toHaveText("Install depot01 again?");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await window.getByRole("button", { name: "Install again" }).click();
  await expect(title).toHaveText(/^depot01\s*Next boot$/);

  // One that stops says why, on the page with all of them as well.
  const again = tokenIn(await boots());
  await machine.get(`/autoinstall/${again}`);
  await expect(await machine.post(`/install/${again}/failed?reason=There%20is%20no%20disk.`)).toBeOK();
  await page.goto("/machines?show=need");
  await main.getByRole("button", { name: /^depot01/ }).click();
  await expect(main.getByRole("region", { name: "depot01" })).toContainText("There is no disk.");
});

test("a machine with Secure Boot on says what it refused to start", async ({ page, people }) => {
  const main = page.getByRole("main");
  const mac = "52:54:00:73:00:02";
  const entry = await page.request.post("/api/v1/boot-entries", {
    data: { name: "Rescue 3.24", arch: "x86_64", method: "linux", kernel: "/media/rescue/vmlinuz" },
  });
  expect(entry.status(), await entry.text()).toBe(201);
  const { id: boot_entry_id } = (await entry.json()) as { id: number };
  const made = await page.request.post("/api/v1/machines", {
    data: { name: "depot03", boot_entry_id, interfaces: [{ mac }] },
  });
  expect(made.status(), await made.text()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await page.goto(`/machines/${id}`);
  await expect(main).toContainText("Restart it from the network, and it starts Rescue 3.24.");

  const machine = await people.elsewhere(MACHINE);
  const script = await (await machine.get(`/boot.ipxe?mac=${mac}`)).text();
  const back = /boot \|\| chain (\S+)/.exec(script)![1]!;
  const answer = await machine.get(back.replace("${efi/SecureBoot}", "01").replace("${errno}", "0x7f04819a"));
  expect(await answer.text()).toContain("Turn Secure Boot off in its firmware");

  await page.reload();
  await expect(
    main.getByRole("heading", { name: /^It has Secure Boot on, and refused to start Rescue 3\.24$/ }),
  ).toBeVisible();
  await main.getByRole("link", { name: "Choose something else" }).click();
  await expect(page).toHaveURL(`/machines/${id}/edit`);
});

test("machines that asked to boot are added from the list, or forgotten", async ({ page, people }) => {
  const window = page.getByRole("dialog");
  const [known, dropped] = ["52:54:00:74:00:01", "52:54:00:74:00:02"];
  const row = (mac: string) => page.getByRole("listitem").filter({ hasText: mac });
  const machine = await people.elsewhere(MACHINE);
  for (const mac of [known, dropped]) await machine.get(`/boot.ipxe?mac=${mac}`);

  await page.goto("/machines");
  await page.getByRole("link", { name: /Asked to boot$/ }).click();
  await expect(row(known)).toContainText("Asked once, just now");
  await row(dropped).getByRole("button", { name: "Forget it" }).click();
  await expect(row(dropped)).toHaveCount(0);

  await row(known).getByRole("link", { name: "Add it…" }).click();
  await expect(window.getByLabel("MAC address")).toHaveValue(known);
  await expect(window.getByLabel("MAC address")).toHaveAccessibleDescription(/^Asked just now/);
  await expect(window.getByLabel("Name", { exact: true })).toBeFocused();
  await page.keyboard.type("depot02");
  await page.keyboard.press("Enter");
  await expect(page.getByText("depot02 is added.")).toBeVisible();
  await expect(page).toHaveURL("/machines?asked");
  await expect(row(known)).toHaveCount(0);
  await page.getByRole("link", { name: /^\d+\s*All$/ }).click();
  await expect(page.getByRole("button", { name: /^depot02/ })).toBeVisible();
});
