// SPDX-License-Identifier: Apache-2.0

import { createSocket } from "node:dgram";
import { once } from "node:events";

import type { APIRequestContext, Locator, Page } from "@playwright/test";

import { ALICE } from "./alice";
import { alpines, expect, NOBODY, test } from "./test";

const title = (page: Page): Locator => page.getByRole("heading", { level: 1 });
const tileOf = (page: Page, name: string | RegExp): Locator =>
  page.getByRole("main").locator(".card", { has: page.getByRole("heading", { name }) });

async function setUp(page: Page, server: string): Promise<void> {
  await page.goto(server);
  await page.getByLabel("Username").fill(ALICE.username);
  await page.getByLabel("Password", { exact: true }).fill(ALICE.password);
  await page.getByLabel("Password again").fill(ALICE.password);
  await page.getByRole("button", { name: "Make the account" }).click();
}

// boot has a machine ask what to boot, and gives what its installer reports back with.
async function boot(machine: APIRequestContext, mac: string): Promise<string> {
  const answer = await machine.get(`/boot.ipxe?mac=${mac}`, { headers: { "User-Agent": "iPXE/1.21.1+" } });
  return /\/autoinstall\/([^/\s]+)/.exec(await answer.text())?.[1] ?? "";
}

test.describe("a server of one's own", () => {
  test.use({ storageState: NOBODY });

  test("leads from its first minute to the first machine that installs itself", async ({ page, people, ownServer }) => {
    const server = await ownServer();
    const machine = await people.elsewhere({ baseURL: server });
    const step = (name: string | RegExp): Locator =>
      page.getByRole("listitem").filter({ has: page.getByRole("heading", { name }) });
    const overview = page.getByRole("link", { name: "Netboot" }); // on every page, whichever menu is beside it
    await page.clock.install();
    const later = (): Promise<void> => page.clock.fastForward(10_000); // which is when the page looks again
    await setUp(page, server);
    await expect(title(page)).toHaveText("Welcome, alice");
    const system = `Alpine Linux ${(await alpines(page.request, server))[0]}`;
    await expect(page.getByText("Four things, and the first machine installs itself.")).toBeVisible();

    await step("Get the bootloaders").getByRole("button", { name: "Get them" }).click();
    await expect(step("Get the bootloaders (done)")).toContainText("They are here.");
    await expect(tileOf(page, "This server")).toContainText("All 7 here");

    await step("Get a system").getByRole("link", { name: "Get one" }).click();
    await page.getByRole("button", { name: "Get Alpine Linux" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Get it" }).click();
    await expect(tileOf(page, system)).toContainText("from its mirror");
    await overview.click();
    await expect(step("Get a system (done)")).toContainText(`${system} is here.`);

    await step("Add a machine").getByRole("link", { name: "Add one" }).click();
    const window = page.getByRole("dialog");
    await window.getByLabel("Name", { exact: true }).fill("web01");
    await window.getByLabel("MAC address").fill("52:54:00:12:34:01");
    await window.getByRole("radio", { name: system }).check();
    await window.getByLabel("Name", { exact: true }).press("Enter");
    await expect(page.getByText("web01 is added.")).toBeVisible();
    await overview.click();
    await expect(step("Add a machine (done)")).toContainText("1 machine is here.");

    await step("Have them boot from here").getByRole("link", { name: "Set it up" }).click();
    await page.getByRole("radio", { name: "Beside your DHCP server" }).check();
    await page.getByRole("button", { name: "Save" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Start answering" }).click();
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
    await overview.click();
    await expect(step("Have them boot from here (done)")).toContainText("Netboot does.");
    await expect(
      page.getByText("All is ready. Start a machine from the network, and it installs itself."),
    ).toBeVisible();

    const token = await boot(machine, "52-54-00-12-34-01");
    await later();
    await expect(title(page)).toHaveText(/^Good .*, alice$/);
    await expect(tileOf(page, "Installing now")).toContainText("1 of 1 machine");
    await expect(tileOf(page, "Lately")).toContainText("web01 fetched its boot script");

    await expect(await machine.post(`/install/${token}/done`)).toBeOK();
    await later();
    await expect(page.getByText(/^Nothing is installing\. The last one, web01, finished at /)).toBeVisible();
    await expect(tileOf(page, "Last 30 days").getByRole("row", { name: /^Today 1 0$/ })).toHaveCount(1);
    await page.setViewportSize({ width: 390, height: 780 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  });

  test("says on every page what does not run, until it does", async ({ page, ownServer }) => {
    const other = createSocket("udp4").bind(0, "127.0.0.1");
    await once(other, "listening");
    const { address, port } = other.address();
    const server = await ownServer();
    await setUp(page, server);
    await expect(title(page)).toHaveText("Welcome, alice");
    const data = { tftp_addr: `${address}:${port}` };
    await expect(await page.request.patch(`${server}/api/v1/settings/network-boot`, { data })).toBeOK();

    await page.getByRole("link", { name: "Networks", exact: true }).click();
    await page.getByRole("link", { name: "TFTP is not running" }).click();
    await expect(title(page)).toHaveText("Welcome, alice");
    const trouble = tileOf(page, "Machines cannot fetch their bootloader");
    await expect(trouble).toContainText(`Something else on this server already uses port ${port}.`);
    await trouble.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByRole("status")).toContainText("TFTP");
    await expect(trouble).toBeVisible();

    other.close();
    await once(other, "close");
    await trouble.getByRole("button", { name: "Try again" }).click();
    await expect(trouble).toBeHidden();
    await expect(page.getByRole("link", { name: "TFTP is not running" })).toHaveCount(0);
    await expect(tileOf(page, "This server")).toContainText(`Port ${port}`);
  });
});

test("all that happened can be read, of every machine or of those of a group", async ({ page, people }) => {
  const machine = await people.elsewhere();
  const post = async (path: string, data: object): Promise<number> => {
    const answer = await page.request.post(`/api/v1/${path}`, { data });
    expect(answer.status(), await answer.text()).toBe(201);
    return ((await answer.json()) as { id: number }).id;
  };
  const template = ((await (await page.request.get("/api/v1/templates")).json()) as { items: { id: number }[] })
    .items[0]!.id;
  const system = await post("boot-entries", {
    ...{ name: "Alpine for the attic", arch: "x86_64", method: "linux", template_id: template },
    ...{ kernel: "http://boot.example.net/vmlinuz", initrds: ["http://boot.example.net/initrd"] },
    cmdline: "answers={{ autoinstall_url }}",
  });
  const group = await post("groups", { name: "Attic", boot_entry_id: system });
  for (const [name, mac] of [
    ["attic01", "52:54:00:aa:00:01"],
    ["attic02", "52:54:00:aa:00:02"],
  ]) {
    await post("machines", { name, group_id: group, interfaces: [{ mac }] });
  }
  await expect(await machine.post(`/install/${await boot(machine, "52-54-00-aa-00-01")}/done`)).toBeOK();
  const reason = "?reason=This+machine+has+2+disks.";
  await expect(await machine.post(`/install/${await boot(machine, "52-54-00-aa-00-02")}/failed${reason}`)).toBeOK();
  await machine.get("/boot.ipxe?mac=52-54-00-aa-00-03", { headers: { "User-Agent": "iPXE/1.21.1+" } });

  const row = (words: string | RegExp): Locator =>
    page.getByRole("main").getByRole("listitem").filter({ hasText: words });
  await page.goto("/groups/attic");
  await page.getByRole("link", { name: "All of it" }).click();
  await expect(title(page)).toHaveText("What happened");
  await expect(row(/^attic01\s*Finished installing Alpine for the attic/)).toHaveCount(1);
  await expect(row("52:54:00:aa:00:03"), "which is in no group").toHaveCount(0);
  await page.getByText("Stopped", { exact: true }).click();
  await expect(row("attic01")).toHaveCount(0);
  await expect(row(/^attic02\s*Stopped: This machine has 2 disks/)).toHaveCount(1);
  await page.getByRole("link", { name: "Attic", exact: true }).click();
  await expect(title(page)).toContainText("Attic");

  await page.goto("/activity");
  await expect(row("52:54:00:aa:00:03")).toContainText("nobody has added it");
  await row(/^attic01\s*Finished installing/).click();
  await expect(page).toHaveURL("/machines/attic01");
});
