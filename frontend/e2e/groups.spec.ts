// SPDX-License-Identifier: Apache-2.0

import { expect, make, test } from "./test";

// What a machine can start from, as far as the pages can tell.
const SYSTEM = {
  arch: "x86_64",
  method: "linux",
  kernel: "https://example.com/linux",
  initrds: ["https://example.com/initrd"],
};

test("a group is added, told what its machines boot, switched off and deleted", async ({ page }) => {
  const window = page.getByRole("dialog");
  const main = page.getByRole("main");
  const title = page.getByRole("heading", { level: 1 });
  const disk = page.getByLabel("Which disk");
  const options = page.getByLabel("Extra kernel options");
  const variables = page.getByRole("group", { name: "Variables" });
  const more = main.getByRole("button", { name: "More" });
  await expect(
    await page.request.post("/api/v1/boot-entries", {
      data: { name: "Debian for the web", arch: "x86_64", method: "linux" },
    }),
  ).toBeOK();

  await page.goto("/groups");
  await page.getByRole("button", { name: "Add group" }).first().click();
  await expect(window.getByLabel("Name", { exact: true })).toBeFocused();
  await page.keyboard.type("Front ends");
  await page.keyboard.press("Tab");
  await page.keyboard.type("Whatever answers on port 443");
  await window.getByRole("radio", { name: "Debian for the web" }).check();
  await expect(window.getByText("Its machines start Debian for the web, once that is finished.")).toBeVisible();
  await window.getByLabel("Name", { exact: true }).press("Enter");
  await expect(page.getByText("Front ends is added.")).toBeVisible();
  await expect(window).toBeHidden();

  // A name is taken however it is written.
  await page.getByRole("button", { name: "Add group" }).first().click();
  await page.keyboard.type("front ENDS");
  await page.keyboard.press("Enter");
  await expect(window.getByLabel("Name", { exact: true })).toHaveAccessibleDescription(
    "There is a group called Front ends already.",
  );
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();

  // Its tile leads to it wherever that is pressed.
  const tile = main.locator(".card", { has: page.getByRole("link", { name: "Front ends" }) });
  await expect(tile).toContainText("No machines yet. Whatever answers on port 443.");
  await tile.click();
  await expect(title).toHaveText("Front ends");
  await expect(page).toHaveURL("/groups/front-ends");
  await expect(page.getByRole("radio", { name: "Debian for the web" })).toBeChecked();
  await expect(page.getByText("Nothing yet. What its machines do is written down here.")).toBeVisible();
  await expect(main.getByRole("button", { name: /^(Install|Start)/ }), "there is nobody to do it").toHaveCount(0);

  // What it adds, and what is wrong with it is said where it is.
  await page.getByLabel("Disk to install onto").selectOption("One I name");
  await disk.fill("the first one");
  await options.fill("quiet console=ttyS0,115200");
  await variables.getByRole("button", { name: "Add one" }).click();
  await page.keyboard.type("packages");
  await page.keyboard.press("Tab");
  await page.keyboard.type("htop nginx");
  await expect(page.getByText("You changed 2 things")).toBeVisible();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(disk).toBeFocused();
  await expect(disk).toHaveAccessibleDescription(/^This is the name of a disk/);
  await disk.fill("sda");
  await page.getByRole("radio", { name: "Each decides" }).check();
  await page.getByRole("switch", { name: "They may boot from the network" }).uncheck();
  await options.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(title).toHaveText(/^Front ends\s*Network boot is off$/);

  await page.reload();
  await expect(disk).toHaveValue("/dev/sda");
  await expect(options).toHaveValue("quiet console=ttyS0,115200");
  await expect(variables.getByLabel("Value of packages")).toHaveValue("htop nginx");
  await expect(page.getByRole("radio", { name: "Each decides" })).toBeChecked();
  await expect(page.getByRole("switch")).not.toBeChecked();

  await more.click();
  await page.getByRole("button", { name: "Delete…" }).click();
  await expect(window.getByRole("heading", { level: 2 })).toHaveText("Delete Front ends?");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/groups");
  await expect(page.getByText("Front ends is deleted.")).toBeVisible();
  await expect(page.getByRole("link", { name: "Front ends" })).toHaveCount(0);
});

test("the answer file of a group counts more than the one of its boot entry, and a machine’s own more than that", async ({
  page,
}) => {
  const window = page.getByRole("dialog");
  const main = page.getByRole("main");
  const file = main.getByLabel("Answer file");
  const save = page.getByRole("button", { name: "Save" });
  const preseed = (name: string) =>
    make(page.request, "templates", { name, format: "preseed", body: `# This is ${name}.\n` });
  const template_id = await preseed("answers-for-all");
  await preseed("answers-for-the-racks");
  await preseed("answers-for-one");
  const cmdline = "auto=true url={{ autoinstall_url }}";
  const boot_entry_id = await make(page.request, "boot-entries", { name: "Racks", ...SYSTEM, cmdline, template_id });
  const group_id = await make(page.request, "groups", { name: "Racked", boot_entry_id });
  const [one, other] = ["racked-1", "racked-2"] as const;
  for (const name of [one, other]) {
    await make(page.request, "machines", { name, group_id, interfaces: [{ mac: `52:54:00:75:00:0${name.at(-1)}` }] });
  }
  const isSent = async (name: string, body: string): Promise<void> => {
    await page.goto(`/machines/${name}`);
    await main.getByRole("button", { name: "See what it is sent" }).click();
    await window.getByRole("button", { name: "Answer file" }).click();
    await expect(window.getByRole("region", { name: "Answer file" })).toContainText(body);
    await page.keyboard.press("Escape");
    await expect(window).toBeHidden();
  };

  await isSent(one, "This is answers-for-all.");
  await page.goto("/groups/racked");
  await expect(file.locator("option:checked")).toHaveText("As the boot entry says: answers-for-all");
  await file.selectOption("answers-for-the-racks");
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await isSent(one, "This is answers-for-the-racks.");

  await page.goto(`/machines/${one}/edit`);
  await expect(file.locator("option:checked")).toHaveText("As its group says: answers-for-the-racks");
  await file.selectOption("answers-for-one");
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await isSent(one, "This is answers-for-one.");
  await expect(main.getByRole("link", { name: /^answers-for-one/ })).toContainText("by its own choice");
  await isSent(other, "This is answers-for-the-racks.");

  // One that its installer cannot read installs nothing, and that is said before it is saved, and where the machine is.
  await page.goto(`/machines/${other}/edit`);
  await file.selectOption("rhel-kickstart");
  const why = "rhel-kickstart is a Kickstart file, and Racks reads a preseed file.";
  await expect(file).toHaveAccessibleDescription(`${why} Nothing is installed until that is another one.`);
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.goto(`/machines/${other}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^racked-2\s*Can’t boot$/);
  await expect(main).toContainText(why);

  // Nobody deletes a file that something is to install by.
  await main.getByRole("link", { name: /^rhel-kickstart/ }).click();
  await expect(page).toHaveURL("/templates/rhel-kickstart"); // the page before has a button like that as well
  await main.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("button", { name: "Delete…" }).click();
  await window.getByRole("link", { name: /^racked-2/ }).click();
  await expect(page).toHaveURL(`/machines/${other}`);
});

test("a new group is drawn as a folder with its machines in it", async ({ page }) => {
  await page.goto("/groups");
  await page.getByRole("button", { name: "Add group" }).first().click();
  const folder = page.getByRole("dialog").locator(".nb-folder");
  const beyond = await folder.evaluate((it) => {
    const { left, right, bottom } = it.getBoundingClientRect();
    const machines = [...it.children].map((one) => one.getBoundingClientRect());
    return machines.filter((one) => one.left < left || one.right > right || one.bottom > bottom).length;
  });
  expect(beyond, "machines that are larger than their folder").toBe(0);
});

test("what is said of a group stays in its tile, however narrow that is", async ({ page }) => {
  const boot_entry_id = await make(page.request, "boot-entries", { name: "Ubuntu for the cluster", ...SYSTEM });
  const group_id = await make(page.request, "groups", { name: "Kubernetes", boot_entry_id });
  await make(page.request, "machines", { name: "node-1", group_id, interfaces: [{ mac: "52:54:00:9a:00:01" }] });

  await page.goto("/groups");
  const tile = page.locator(".card", { has: page.getByRole("link", { name: "Kubernetes" }) });
  await expect(tile).toContainText("1 at its next boot");
  for (const width of [360, 600, 1000, 1100, 1280]) {
    await page.setViewportSize({ width, height: 720 });
    const beyond = await tile.evaluate((it) => {
      const end = it.getBoundingClientRect().right;
      return [...it.querySelectorAll("*")].filter((one) => one.getBoundingClientRect().right > end).length;
    });
    expect(beyond, `what is not in the tile at ${width}`).toBe(0);
    const name = await tile
      .getByRole("heading")
      .evaluate((it) => it.clientHeight / parseFloat(getComputedStyle(it).lineHeight));
    expect(Math.round(name), `lines that its name takes at ${width}`).toBe(1);
  }
});

test("a long name makes no page and no window wider than there is room for", async ({ page }) => {
  const name = "Windows Server 2022 Datacenter with the Desktop Experience and the latest updates";
  const boot_entry_id = await make(page.request, "boot-entries", { name, ...SYSTEM });
  const group_id = await make(page.request, "groups", { name: "Second rack", boot_entry_id });
  const node = "storage01.cellar.internal.example.com";
  await make(page.request, "machines", {
    name: node,
    group_id,
    interfaces: [{ mac: "52:54:00:9a:00:02" }],
  });
  const beyond = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);

  await page.goto("/groups/second-rack");
  for (const width of [360, 600, 1000]) {
    await page.setViewportSize({ width, height: 720 });
    await expect(page.getByRole("button", { name: `Start ${name}` })).toBeInViewport({ ratio: 1 });
    expect(await beyond(), `what sticks out of the page of the group at ${width}`).toBeLessThanOrEqual(0);
  }

  await page.goto(`/machines/${node}`);
  await page.getByRole("main").getByRole("button", { name: "More" }).click();
  await page.getByRole("button", { name: "See what it is sent" }).click();
  const window = page.getByRole("dialog");
  await expect(window.getByRole("heading", { level: 2 }).first()).toContainText(node);
  for (const width of [360, 600, 1000]) {
    await page.setViewportSize({ width, height: 720 });
    await expect(window.getByRole("button", { name: "Close" }).first()).toBeInViewport({ ratio: 1 });
    expect(await beyond(), `what sticks out of the page of the machine at ${width}`).toBeLessThanOrEqual(0);
  }
});

test("adding a group stays in sight as a whole, whatever there is to choose from", async ({ page }) => {
  const window = page.getByRole("dialog");
  const systems = Array.from({ length: 40 }, (_, i) => ({
    id: i + 1,
    name: `System ${i + 1}`,
    icon: "debian",
    lacks: [],
  }));
  await page.route("**/api/v1/boot-entries", (route) => route.fulfill({ json: { items: systems } })); // for this page alone

  for (const size of [
    { width: 1280, height: 720 },
    { width: 800, height: 900 },
    { width: 390, height: 844 },
  ]) {
    await page.setViewportSize(size);
    await page.goto("/groups");
    await page.getByRole("button", { name: "Add group" }).first().click();
    await window.getByRole("radio", { name: "System 40" }).check();
    for (const seen of [
      window.getByText("System 40", { exact: true }),
      window.getByText("Its machines start System 40."),
      window.getByRole("heading", { name: "Add a group" }),
      window.getByRole("button", { name: "Cancel" }),
      window.getByRole("button", { name: "Add group" }),
    ])
      await expect(seen).toBeInViewport({ ratio: 1 });
  }
});

test("what two people save of a group at the same time is all there", async ({ page }) => {
  const made = await page.request.post("/api/v1/groups", {
    data: { name: "Load balancers", variables: { disk: "/dev/sda", packages: "htop" } },
  });
  expect(made.status(), await made.text()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  const at = `/api/v1/groups/${id}`;

  await page.goto("/groups/load-balancers");
  await page.getByLabel("Value of packages").fill("htop haproxy");
  const theirs = { disk: "/dev/nvme0n1", packages: "htop" };
  await expect(await page.request.patch(at, { data: { description: "In rack 4", variables: theirs } })).toBeOK();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Saved.")).toBeVisible();

  const saved = (await (await page.request.get(at)).json()) as Record<string, unknown>;
  expect(saved).toMatchObject({ description: "In rack 4", variables: { ...theirs, packages: "htop haproxy" } });
  await expect(page.getByLabel("Which disk")).toHaveValue("/dev/nvme0n1");
  await expect(page.getByLabel("Description")).toHaveValue("In rack 4");
});

test("a viewer reads a group on a phone, all but its secrets, and can do nothing with it", async ({ page, people }) => {
  const id = await make(page.request, "groups", {
    name: "Cluster workers",
    description: "All of production",
    cmdline: "console=ttyS0",
    variables: { root_password: "a lantern in the harbor", timezone: "UTC" },
  });

  await people.become("piotr", "viewer");
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/groups");
  await expect(page.getByRole("button", { name: "Add group" })).toHaveCount(0);
  await page.getByRole("link", { name: "Cluster workers" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Cluster workers");
  await expect(page.getByRole("definition")).toHaveText(["console=ttyS0", "Not shown", "UTC"]);
  const main = page.getByRole("main");
  await expect(main.getByRole("button").or(main.getByRole("textbox")).or(main.getByRole("radio"))).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);

  const at = `/api/v1/groups/${id}`;
  const sent = (await (await page.request.get(at)).json()) as Record<string, unknown>;
  expect([sent.variables, sent.hidden_variables], "nor is it sent").toEqual([{ timezone: "UTC" }, ["root_password"]]);
  const refused = await Promise.all([
    page.request.delete(at),
    ...["install", "start", "own-disk"].map((what) => page.request.post(`${at}/${what}`)),
  ]);
  expect(refused.map((answer) => answer.status())).toEqual([403, 403, 403, 403]);
});
