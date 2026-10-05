// SPDX-License-Identifier: Apache-2.0

import { signedInWith } from "./alice";
import { expect, make, test } from "./test";

test("a machine is added, opened, changed, copied and deleted", async ({ page }) => {
  const window = page.getByRole("dialog");
  const main = page.getByRole("main");
  const title = page.getByRole("heading", { level: 1 });
  const more = main.getByRole("button", { name: "More" });
  const name = window.getByLabel("Name", { exact: true });
  const mac = window.getByLabel("MAC address");
  await make(page.request, "networks", { name: "Rack 7", subnet: "10.70.0.0/24", gateway: "10.70.0.1" });
  await make(page.request, "networks", { name: "Rack 8", subnet: "10.80.0.0/24", domain: "rack8.example.net" });
  await make(page.request, "boot-entries", {
    name: "Tester for racks",
    arch: "x86_64",
    method: "linux",
    kernel: "/media/tester/vmlinuz",
  });

  await page.goto("/machines");
  await main.getByRole("link", { name: "Add machine" }).first().click();
  await expect(name).toBeFocused();
  await page.keyboard.type("rack7-node1");
  await page.keyboard.press("Tab");
  await page.keyboard.type("52-54-00-70-00");
  await page.keyboard.press("Tab");
  await expect(mac).toHaveAccessibleDescription("A MAC has six parts, and this has five.");
  await mac.fill("52-54-00-70-00-01");
  await window.getByRole("radio", { name: "Tester for racks" }).check();
  await expect(window.getByText("Starts at its next boot.")).toBeVisible();
  await window.getByLabel("Address", { exact: true }).selectOption("The next free one");
  await window.getByLabel("Network", { exact: true }).selectOption("Rack 7");
  await expect(window.getByLabel("Address", { exact: true })).toHaveAccessibleDescription("10.70.0.2");
  await name.press("Enter");
  await expect(page.getByText("rack7-node1 is added.")).toBeVisible();
  await expect(page.getByText("It has 10.70.0.2. It waits for its next boot.")).toBeVisible();
  await expect(window).toBeHidden();
  await expect(page).toHaveURL("/machines");

  // Its icon opens in place, and leads to its page from there.
  await main.getByRole("button", { name: /^rack7-node1/ }).click();
  await main.getByRole("link", { name: "Open rack7-node1" }).click();
  await expect(title).toHaveText(/^rack7-node1\s*Next boot$/);
  await expect(page).toHaveURL(/\/machines\/\d+$/);
  await expect(main.getByRole("radio", { name: "Boots Tester for racks" })).toBeChecked();

  // What it takes from its network stands in its empty fields, and what is wrong is said where it is.
  await main.getByRole("link", { name: "Edit" }).first().click();
  await expect(title).toHaveText("Edit rack7-node1");
  await page.getByLabel("Comment").fill("By the window");
  await page.getByLabel("Address", { exact: true }).selectOption("Fixed");
  await page.getByLabel("Network", { exact: true }).selectOption("Rack 8");
  await expect(page.getByLabel("Hostname")).toHaveAttribute("placeholder", "rack7-node1.rack8.example.net");
  await expect(page.getByLabel("IP address")).toHaveAttribute("placeholder", "10.80.0.1");
  await page.getByLabel("IP address").fill("10.80.0.300");
  await expect(page.getByText("You changed 2 things")).toBeVisible();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByLabel("IP address")).toBeFocused();
  await expect(page.getByLabel("IP address")).toHaveAccessibleDescription(/^An address is four numbers up to 255/);
  await page.getByLabel("IP address").fill("10.80.0.21");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("Comment")).toHaveValue("By the window");
  await expect(page.getByLabel("IP address")).toHaveValue("10.80.0.21");

  // A copy has all that it has but its name, its MAC and its address, and gets the one after that.
  await page.goBack();
  await expect(main.getByText("10.80.0.21", { exact: true }).first()).toBeVisible();
  await more.press("Enter");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(name).toBeFocused();
  await expect(name).toHaveAttribute("placeholder", "rack7-node2");
  await name.fill("RACK7-node1");
  await expect(name).toHaveAccessibleDescription("rack7-node1 is already a machine.");
  await name.fill("rack7-node2");
  await mac.fill("5254.0070.0002");
  await expect(window.getByLabel("Address", { exact: true })).toHaveAccessibleDescription(/^10\.80\.0\.22, as /);
  await page.keyboard.press("Enter");
  await expect(title).toHaveText(/^rack7-node2\s*Next boot$/);
  await expect(main.getByText("By the window")).toBeVisible();
  await expect(main.getByText("52:54:00:70:00:02")).toBeVisible();

  await more.click();
  await page.getByRole("button", { name: "Delete…" }).click();
  await expect(window.getByRole("heading", { level: 2 }).first()).toHaveText("Delete rack7-node2?");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/machines");
  await expect(page.getByText("rack7-node2 is deleted.")).toBeVisible();
  await expect(main.getByRole("button", { name: /^rack7-node1/ })).toBeVisible();
  await expect(main.getByRole("button", { name: /^rack7-node2/ })).toHaveCount(0);
});

test("a list of machines is added, and they are picked to be moved into a new group, and deleted", async ({ page }) => {
  const window = page.getByRole("dialog");
  const main = page.getByRole("main");
  const list = window.getByLabel(/^One machine a line/);
  const bar = page.getByRole("region", { name: "What is picked" });
  const icon = (name: string) => main.getByRole("button", { name });
  const names = ["lab-a1", "lab-a2", "lab-a3", "lab-a4"];

  // A press on what is wrong leads to the line, which can be written anew at once.
  await page.goto("/machines?add=several");
  await expect(list).toBeFocused();
  const lines = names.map((name, i) => `${name},52:54:00:71:00:0${i}`);
  await list.fill(["Name,MAC", ...lines, "", "lab-a4,52:54:00:71:00:04"].join("\n"));
  await expect(window.getByRole("alert")).toHaveText("1 of 5 need another look");
  await window.getByRole("button", { name: "Line 7" }).click();
  await expect(list).toBeFocused();
  await page.keyboard.type("lab-a5\t52:54:00:71:00:04");
  await expect(window.getByText("5 lines, all of them fine")).toBeVisible();
  await window.getByRole("button", { name: "Add 5 machines" }).click();
  await expect(page.getByText("5 machines are added.")).toBeVisible();
  await expect(window).toBeHidden();

  // With Shift all between two are picked.
  await main.getByRole("button", { name: "Select" }).click();
  await icon("lab-a1").click();
  await icon("lab-a5").click({ modifiers: ["Shift"] });
  await icon("lab-a5").press("Enter");
  await expect(bar.getByRole("status")).toHaveText("4 picked");
  for (const width of [360, 600, 700, 768, 1000, 1280]) {
    await page.setViewportSize({ width, height: 720 });
    await expect(bar).toBeInViewport({ ratio: 1 });
    const beyond = await bar.evaluate((it) => {
      const end = it.getBoundingClientRect().right;
      return [...it.children].filter((one) => one.getBoundingClientRect().right > end).length;
    });
    expect(beyond, `buttons that are not in the bar at ${width}`).toBe(0);
  }
  await bar.getByRole("button", { name: "Move…" }).click();
  await window.getByRole("radio", { name: "A new one" }).check();
  await window.getByLabel("Name of the new group").fill("Lab benches");
  await page.keyboard.press("Enter");
  await expect(page.getByText("4 machines are in Lab benches.")).toBeVisible();
  const tile = main.locator(".card", { has: page.getByRole("heading", { name: "Lab benches" }) });
  await expect(tile.locator(".nb-app")).toContainText(names);

  await bar.getByRole("button", { name: "Delete…" }).click();
  await expect(window.getByRole("heading", { level: 2 }).first()).toHaveText("Delete 4 machines?");
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("4 machines are deleted.")).toBeVisible();
  await expect(bar).toBeHidden();
  await expect(main.getByRole("button", { name: "Select" })).toBeFocused();
  await expect(tile).toHaveCount(0);
  await expect(icon("lab-a5")).toBeVisible();
});

test("addresses and MACs are never cut off, however wide the page is", async ({ page }) => {
  const network = await make(page.request, "networks", {
    name: "Warehouse",
    subnet: "192.168.100.0/24",
    gateway: "192.168.100.254",
    range_from: "192.168.100.200",
    range_to: "192.168.100.249",
  });
  const machine = await make(page.request, "machines", {
    name: "forklift",
    interfaces: [
      {
        name: "enp0s31f6",
        mac: "dc:a6:32:bd:e8:dd",
        address: "192.168.100.188",
        ipv6_address: "2001:db8:100::188",
        ipv6_gateway: "2001:db8:100::1",
      },
    ],
  });
  const cutOff = () =>
    page.getByRole("main").evaluate(async (main) => {
      await document.fonts.ready;
      const pen = document.createElement("canvas").getContext("2d")!;
      return [...main.querySelectorAll<HTMLInputElement | HTMLSelectElement>("input.form-control, select")].flatMap(
        (it) => {
          const { font, paddingLeft, paddingRight, borderLeftWidth, borderRightWidth } = getComputedStyle(it);
          const sides = [paddingLeft, paddingRight, borderLeftWidth, borderRightWidth].map(parseFloat);
          const words = it instanceof HTMLSelectElement ? it.selectedOptions[0]!.text : it.value;
          pen.font = font;
          const cut =
            pen.measureText(words).width > sides.reduce((room, side) => room - side, it.getBoundingClientRect().width);
          return cut ? [`${it.labels![0]!.textContent}: ${words}`] : [];
        },
      );
    });

  for (const [path, last] of [
    [`/machines/${machine}/edit`, "IPv6 gateway"],
    [`/networks/${network}`, "To"],
  ] as const) {
    await page.goto(path);
    await expect(page.getByLabel(last, { exact: true })).toBeVisible();
    for (const width of [700, 1000, 1100, 1200, 1280, 1400, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      expect(await cutOff(), `${path} at ${width}`).toEqual([]);
    }
  }
});

test("a viewer looks at a machine on a phone, all but its secrets, and can change nothing", async ({
  page,
  people,
  browserName,
}) => {
  const hers = await people.elsewhere({ storageState: signedInWith(browserName) });
  const id = await make(hers, "machines", {
    name: "cellar-east-storage-01",
    comment: "Behind the door that is always locked",
    variables: { root_password: "a lantern in the harbor", timezone: "UTC" },
    interfaces: [{ mac: "52:54:00:72:00:01", address: "10.72.0.21" }],
  });

  await people.become("quentin", "viewer");
  await page.setViewportSize({ width: 390, height: 780 });
  const main = page.getByRole("main");
  const tooWide = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await page.goto("/machines");
  await main.getByRole("button", { name: /^cellar-east/ }).click();
  const opened = main.getByRole("region", { name: "cellar-east-storage-01" });
  await expect(opened).toContainText("10.72.0.21");
  expect(await tooWide()).toBeLessThanOrEqual(0);
  await expect(main.getByRole("link", { name: "Add machine" })).toHaveCount(0);
  await expect(main.getByRole("button", { name: "Select" })).toHaveCount(0);
  await opened.getByRole("link", { name: "Open cellar-east-storage-01" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^cellar-east-storage-01/);
  await expect(main.getByText("Behind the door that is always locked")).toBeVisible();
  await expect(main.getByRole("button")).toHaveCount(0);
  expect(await tooWide()).toBeLessThanOrEqual(0);

  const at = `/api/v1/machines/${id}`;
  const sent = (await (await page.request.get(at)).json()) as Record<string, unknown>;
  expect([sent.variables, sent.hidden_variables], "nor is it sent").toEqual([{ timezone: "UTC" }, ["root_password"]]);
  const refused = await Promise.all([
    page.request.delete(at),
    page.request.patch(at, { data: { comment: "" } }),
    page.request.get(`${at}/preview`),
    ...["install", "start", "own-disk", "delete"].map((what) =>
      page.request.post(`/api/v1/machines/${what}`, { data: { ids: [id] } }),
    ),
  ]);
  expect(refused.map((answer) => answer.status())).toEqual(refused.map(() => 403));
});
