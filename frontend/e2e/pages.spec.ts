// SPDX-License-Identifier: Apache-2.0

import fs from "node:fs";
import path from "node:path";

import type { Page } from "@playwright/test";

import { expect, make, test } from "./test";

// scripts watches how often the browser loads the page, and answers for the scripts that the test says are gone.
async function scripts(page: Page, gone: (url: string) => boolean): Promise<{ loads: number }> {
  const watched = { loads: 0 };
  page.on("request", (request) => {
    if (request.isNavigationRequest()) watched.loads++;
  });
  await page.route("**/assets/js/*", (route) =>
    gone(route.request().url())
      ? route.fulfill({ status: 404, json: { error: "There is no such file.", code: "not_found" } })
      : route.fallback(),
  );
  return watched;
}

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

test("an address has the name of what its page is about, in small letters, and keeps to it", async ({ page }) => {
  const title = page.getByRole("heading", { level: 1 });
  await make(page.request, "groups", { name: "Büro 4 (West)" });
  await make(page.request, "machines", { name: "Buero.example.net", interfaces: [{ mac: "52:54:00:9a:00:04" }] });

  await page.goto("/groups");
  await page.getByRole("link", { name: "Büro 4 (West)" }).click();
  await expect(title).toHaveText("Büro 4 (West)");
  await expect(page).toHaveURL(encodeURI("/groups/büro-4-west"));
  await page.reload();
  await expect(title).toHaveText("Büro 4 (West)");

  // It is called something else, here and by somebody else, and the page goes on where it is.
  await page.getByLabel("Name", { exact: true }).fill("West Wing");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("/groups/west-wing");
  await expect(title).toHaveText("West Wing");
  await page.goBack();
  await expect(page).toHaveURL("/groups");
  await page.goForward();
  await expect(title).toHaveText("West Wing");

  // Whoever has the old address is told, and one that is typed in as the name is written is good as well.
  await page.goto("/groups/büro-4-west");
  await expect(title).toHaveText("There is nothing here");
  await expect(page.getByText("Nothing here is called büro-4-west. It may have another name by now.")).toBeVisible();
  await page.getByRole("main").getByRole("link", { name: "Groups" }).click();
  await expect(page).toHaveURL("/groups");
  await page.goto("/machines/BUERO.Example.Net/edit");
  await expect(title).toHaveText("Edit Buero.example.net");
  await expect(page).toHaveURL("/machines/buero.example.net/edit");
});

// All that the router knows, so that a new page is among them by itself, with names as long as somebody might make them.
test("no page is wider than its window, whatever it has to show", async ({ page }) => {
  const long = "The second rack in the cellar of the old building, behind the door that is always locked";
  const add = (what: string, data: object): Promise<number> => make(page.request, what, data);
  const entry = await add("boot-entries", { name: long, arch: "x86_64", method: "linux", kernel: "/media/x/linux" });
  const group = await add("groups", { name: long, description: long, boot_entry_id: entry });
  const interfaces = [{ mac: "52:54:00:9a:00:03", address: "192.168.248.240", ipv6_address: "2001:db8:248::240" }];
  const name = "storage01.second-rack.cellar.internal.example.com";
  const [template, snippet] = ["answers", "disks"].map((what) => `${what}-of-the-second-rack-in-the-cellar`);
  const username = "bartholomew.featherstonehaugh";
  await add("networks", { name: long, subnet: "192.168.248.0/22", domain: name });
  await add("machines", { name, comment: long, group_id: group, interfaces });
  await add("templates", { name: template, format: "preseed", body: long });
  await add("snippets", { name: snippet, format: "preseed", body: long });
  await add("users", { username, password: "maple-harbor-lantern", role: "viewer" });
  const inAddress = long.toLowerCase().replace(/[^a-z]+/g, "-");
  const called: Record<string, string | undefined> = {
    ...{ "boot-entries": inAddress, groups: inAddress, networks: inAddress, machines: name },
    ...{ templates: template, snippets: snippet, users: username },
  };
  const router = fs.readFileSync(path.join(import.meta.dirname, "../src/router/routes.ts"), "utf8");
  const pages = [...router.matchAll(/^ {4}path: "(.+)",$/gm)].flatMap(([, address]) => {
    const [before, kinds] = address!.split(/:kind\((.+)\)/);
    if (kinds) return kinds.split("|").map((kind) => before + kind);
    return address!
      .replace("/:pathMatch(.*)*", "/nowhere")
      .replace(/([a-z-]+)\/:name/, (_, what: string) => `${what}/${called[what]}`);
  });
  expect(pages.length).toBeGreaterThan(30);

  for (const address of pages) {
    await page.goto(address);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByText(/^Loading /)).toHaveCount(0);
    for (const width of [360, 600, 768, 1000, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      const takes = await page.evaluate(() => document.documentElement.scrollWidth);
      expect.soft(takes, address).toBeLessThanOrEqual(width);
    }
  }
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

test("a tab that was open while Netboot was updated goes on, with what the scripts are called now", async ({
  page,
}) => {
  let updated = 0; // how often the page had been loaded by then
  const browser: { loads: number } = await scripts(page, () => browser.loads === updated);
  const title = page.getByRole("heading", { level: 1 });
  const menu = page.getByRole("navigation", { name: "Main", exact: true });
  await page.goto("/machines");
  await menu.getByTitle("Groups").click();
  await expect(title).toHaveText("Groups");
  await page.reload();
  await expect(title).toHaveText("Groups");

  updated = browser.loads;
  await menu.getByTitle("Networks").click();
  await expect(title).toHaveText("Networks");
  await expect(page).toHaveURL("/networks");
  expect(browser.loads).toBe(updated + 1);
  await page.goBack();
  await expect(title).toHaveText("Groups");

  updated = browser.loads;
  await page.evaluate(() => history.back());
  await expect(title).toHaveText("Machines"); // whose script Safari still has from before
  await expect(page).toHaveURL("/machines");

  // Whoever leaves something behind that is not saved is asked on the page, and not by the browser as well.
  const asked: string[] = [];
  page.on("dialog", (dialog) => {
    asked.push(dialog.type());
    void dialog.accept();
  });
  await page.goto("/settings/general");
  await page.getByLabel("Address machines are told").fill("http://10.20.0.5:8080");
  updated = browser.loads;
  await page.getByRole("link", { name: "API tokens" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Leave" }).click();
  await expect(title).toHaveText("API tokens");
  expect([browser.loads, asked]).toEqual([updated + 1, []]);
});

test("a page whose script is missing says so, and is not loaded over and over", async ({ page }) => {
  const known = new Set<string>();
  let missing = false;
  const browser = await scripts(page, (url) => {
    if (!missing) known.add(url);
    return !known.has(url);
  });
  const title = page.getByRole("heading", { level: 1 });
  await page.goto("/");
  await expect(title).toHaveText(/^(Welcome|Good )/);

  missing = true;
  await page.getByRole("navigation", { name: "Main", exact: true }).getByTitle("Networks").click();
  await expect(page.getByRole("alert")).toContainText("This page did not open.");
  await expect(page).toHaveURL("/networks");
  await page.getByRole("link", { name: "Netboot" }).click();
  await expect(title).toHaveText(/^(Welcome|Good )/);
  expect(browser.loads).toBe(2);
});
