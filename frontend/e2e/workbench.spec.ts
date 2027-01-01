// SPDX-License-Identifier: Apache-2.0

import type { APIRequestContext, Locator, Page } from "@playwright/test";

import { expect, test } from "./test";

// How an answer file is written: by its settings, whatever the format, with the keyboard, on a phone, and by two people at
// once.

const BODY = "text\nreboot\nlang en_US.UTF-8\nrootpw --lock\n";
interface Template {
  id: number;
  name: string;
  body: string;
}
async function make(request: APIRequestContext, name: string, body = BODY): Promise<Template> {
  const made = await request.post("/api/v1/templates", { data: { name, format: "kickstart", body } });
  expect(made.status(), await made.text()).toBe(201);
  return (await made.json()) as Template;
}
const saved = async (request: APIRequestContext, { id }: Template): Promise<string> =>
  ((await (await request.get(`/api/v1/templates/${id}`)).json()) as Template).body;
const parts = (page: Page): Record<"window" | "text" | "list" | "finder" | "save" | "asCode", Locator> => ({
  window: page.getByRole("dialog"),
  text: page.getByRole("textbox", { name: "What is in the file" }),
  list: page.getByRole("navigation", { name: "Parts of the file" }),
  finder: page.getByRole("combobox", { name: /^Find( or add)? a setting$/ }),
  save: page.getByRole("button", { name: "Save", exact: true }),
  asCode: page.getByRole("button", { name: "As code", exact: true }),
});
// lines turns the part that a field is in into these.
const lines = (field: Locator): Promise<void> =>
  field
    .locator("xpath=ancestor::form")
    .getByRole("button", { name: / as code$/ })
    .click();

// A file of each format as it begins, in which somebody changes one setting and adds another. What each of them is called
// in the file is nothing that they have to know.
const FORMATS: {
  format: string;
  part: string;
  zone: [is: string, line: string];
  adds: [setting: string, field: string, value: string, line: string];
}[] = [
  {
    format: "preseed",
    part: "Clock",
    zone: ["Asia/Tokyo", 'd-i time/zone string {{ timezone | default("Asia/Tokyo") }}'],
    adds: ["Domain", "Domain", "lab.example.com", "d-i netcfg/get_domain string lab.example.com"],
  },
  {
    format: "kickstart",
    part: "Localisation",
    zone: ["Asia/Tokyo", 'timezone {{ timezone | default("Asia/Tokyo") }} --utc'],
    adds: ["Another account", "Username", "carol", "user --name=carol --groups=wheel"],
  },
  {
    format: "cloud-init",
    part: "Language, keyboard and time",
    zone: ["Asia/Tokyo", 'timezone: {{ timezone | default("Asia/Tokyo") }}'],
    adds: ["An account", "Username", "carol", "username: carol"],
  },
  {
    format: "autoyast",
    part: "Language, keyboard and time",
    zone: ["Asia/Tokyo", '<timezone>{{ timezone | default("Asia/Tokyo") }}</timezone>'],
    adds: ["Another account", "Username", "carol", "<username>carol</username>"],
  },
  {
    format: "ignition",
    part: "Files",
    zone: ["Asia/Tokyo", '/usr/share/zoneinfo/{{ timezone | default("Asia/Tokyo", true) }}'],
    adds: ["Kernel options", "Kernel options", "quiet", '"quiet"'],
  },
  {
    format: "unattend",
    part: "Name and owner",
    zone: ["Tokyo Standard Time", '{{ windows_timezone | default("Tokyo Standard Time", true) | e }}'],
    adds: ["Owner", "Owner", "Carol", "<RegisteredOwner>Carol</RegisteredOwner>"],
  },
];
for (const { format, part, zone, adds } of FORMATS) {
  test(`a file in the format ${format} is written by its settings`, async ({ page }) => {
    const { text, list, finder, save, asCode } = parts(page);
    const name = `settings-of-${format}`;
    const made = await page.request.post("/api/v1/templates", { data: { name, format } });
    expect(made.status(), await made.text()).toBe(201);
    const { id, body } = (await made.json()) as Template;
    await page.goto(`/templates/${name}`);

    // Each part is its fields, which the list leads to. As its lines, it goes back to a field by the name at the end of one.
    const form = page.getByRole("form", { name: part });
    const field = form.getByRole("textbox", { name: "Time zone" });
    await list.getByRole("button", { name: part }).click();
    await expect(form.getByRole("heading", { name: part })).toBeInViewport({ ratio: 1 });
    await lines(field);
    await page.getByRole("button", { name: "Change: Time zone" }).click();
    await expect(field).toBeFocused();
    await page.keyboard.press("ControlOrMeta+a");
    await page.keyboard.type(zone[0]);
    await expect(field).toHaveValue(zone[0]);
    await expect(page.getByText("You changed 1 line")).toBeVisible();
    await lines(field);
    await expect(form).toHaveCount(0);
    await expect(page.getByRole("button", { name: `${part} as fields` })).toBeFocused();
    await expect(text.locator(".nb-line-changed")).toContainText(zone[1]);

    // What it does not say yet is found by its name, and goes where it belongs.
    await finder.fill(adds[0]);
    await page.getByRole("option", { name: adds[0] }).filter({ hasText: "Add" }).click();
    const added = page.getByRole("form").getByRole("textbox", { name: adds[1] }).last();
    await expect(added).toBeFocused();
    await added.fill(adds[2]);
    await page.keyboard.press("Tab");
    await lines(added);
    await expect(text.getByText(adds[3], { exact: false }).first()).toBeInViewport();

    // It is sent with everything filled in, and says where that comes from.
    await page.getByRole("button", { name: "What a machine gets" }).click();
    const sent = page.locator(".nb-cut-sent");
    await list.getByRole("button", { name: part }).click();
    await expect(async () => {
      await sent.getByRole("button", { name: zone[0], exact: true }).click(); // the page may still be on its way there
      await expect(page.getByRole("dialog", { name: /^(windows_)?timezone$/ })).toContainText("Time zone", {
        timeout: 500,
      });
    }).toPass();
    await page.keyboard.press("Escape");
    await expect(sent.filter({ hasText: "{{" })).toHaveCount(0);

    // As code it is all there and nothing else is, and whoever looks for a setting is taken to its line.
    await asCode.click();
    await expect(page.getByRole("button", { name: /^(?:Change: .*|.+ as (?:code|fields))$/ })).toHaveCount(0);
    await finder.fill("time zone");
    await finder.press("Enter");
    await expect(text).toBeFocused();
    await expect(text.locator(".cm-line").filter({ hasText: zone[1] })).toBeInViewport();

    await save.click();
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
    const now = (await (await page.request.get(`/api/v1/templates/${id}`)).json()) as Template;
    expect(now.body).toContain(zone[1]);
    expect(now.body).toContain(adds[3]);
    const read = await page.request.post(`/api/v1/formats/${format}/read`, { data: { body: now.body } });
    expect(((await read.json()) as { problems: unknown[] }).problems).toEqual([]);
    expect(now.body.split("\n").length, "and nothing else has gone").toBeGreaterThan(body.split("\n").length);
  });
}

test("somebody without a mouse goes from field to field, writes in the lines, and gets out again", async ({
  page,
  tab,
}) => {
  const { text, list, asCode } = parts(page);
  const button = (name: string): Locator => page.getByRole("button", { name, exact: true });
  const made = await make(page.request, "by-keyboard");
  await page.goto(`/templates/${made.name}`);

  // Right after the list come the fields. No lines that nobody sees are in between.
  await list.getByRole("button").last().focus();
  await page.keyboard.press(tab);
  await expect(button("How it installs as code")).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(button("How it installs as fields")).toBeFocused();
  await page.keyboard.press(tab);
  await expect(button("Change: No graphical installer")).toBeFocused();
  await text.press(tab);
  await expect(button("How it installs as fields"), "beside fields it goes on from the lines too").toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "How it installs" })).toBeFocused();
  await expect(page.getByText(/^You changed/)).toHaveCount(0);

  await asCode.press("Enter");
  await expect(text).toHaveAccessibleDescription("Tab indents a line. To get out, press Escape and then Tab.");
  await text.press("ControlOrMeta+Home");
  await page.keyboard.press("Tab");
  await page.keyboard.press("End");
  await page.keyboard.type("\nskipx");
  await page.keyboard.press("ControlOrMeta+f");
  await expect(page.getByRole("textbox", { name: "Find" })).toBeFocused();
  await page.keyboard.type("lang");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Escape");
  await expect(text).toBeFocused();
  await page.keyboard.type("keyboard");
  await expect(page.getByText("“Keyboard” is missing")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await page.keyboard.press(tab);
  await expect(button("Add it").first(), "which is the first that can be pressed there").toBeFocused();
  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toBe("  text\n  skipx\nreboot\nkeyboard en_US.UTF-8\nrootpw --lock\n");
});

test("whoever saves is taken to what cannot be, wherever that is", async ({ page }) => {
  const { list, finder, save } = parts(page);
  const made = await make(page.request, "with-a-mistake");
  await page.goto(`/templates/${made.name}`);
  await finder.fill("another account");
  await finder.press("Enter");
  const username = page.getByRole("textbox", { name: "Username" });
  await username.fill("carol");
  await expect(page.getByText(/^You changed/)).toBeVisible();
  await username.fill("");
  await expect(page.getByText("This cannot be empty.")).toBeVisible();
  await list.getByRole("button").first().click();
  await save.click();
  await expect(username).toBeFocused();
  await expect(username).toBeInViewport();
  expect(await saved(page.request, made)).toBe(BODY);
  await username.fill("dave");
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toContain("user --name=dave");
});

test("a file is written as code, all of it at once", async ({ page }) => {
  const { text, finder, save, asCode } = parts(page);
  const made = await make(page.request, "as-code");
  await page.goto(`/templates/${made.name}`);
  await asCode.click();
  await finder.fill("time zone");
  await finder.press("Enter");
  await expect(text).toBeFocused();
  await page.keyboard.press("End");
  await page.keyboard.type("\n# written as code");
  await expect(text.locator(".nb-line-changed")).toHaveCount(2);

  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toMatch(/^timezone .*\n# written as code$/m);

  // Whoever wants this file as code has it that way the next time, and the others as they were.
  await page.reload();
  await expect(text).toContainText("# written as code");
  await page.getByRole("button", { name: "What a machine gets" }).click();
  await finder.fill("time zone");
  await finder.press("Enter");
  await expect(text).toBeFocused();
  await expect(page.getByRole("form")).toHaveCount(0);
  await page.getByRole("button", { name: "The file", exact: true }).click();
  await expect(page.getByRole("textbox", { name: "Time zone" })).toBeVisible();
});

test("two people in one file lose nothing", async ({ page }) => {
  const { window, text, save, asCode } = parts(page);
  const made = await make(page.request, "for-two");
  await page.goto(`/templates/${made.name}`);
  await asCode.click();
  await text.press("ControlOrMeta+Home");
  await page.keyboard.type("# mine\n");
  const theirs = await page.request.patch(`/api/v1/templates/${made.id}`, { data: { body: `# theirs\n${BODY}` } });
  await expect(theirs).toBeOK();

  await page.keyboard.press("ControlOrMeta+s");
  await expect(window).toHaveAccessibleName("Somebody else has saved it meanwhile");
  await expect(window.getByRole("region", { name: "What is saved now" })).toContainText("# theirs");
  await window.getByRole("button", { name: "Go on writing" }).click();
  await expect(text).toContainText("# mine");
  expect(await saved(page.request, made)).toBe(`# theirs\n${BODY}`);

  await save.click();
  await window.getByRole("button", { name: "Save mine over it" }).click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await expect(save).toHaveCount(0);
  expect(await saved(page.request, made)).toBe(`# mine\n${BODY}`);
});

test("whoever leaves with something that is not saved is asked first", async ({ page }) => {
  const { window, text, asCode } = parts(page);
  const made = await make(page.request, "half-done");
  await page.goto(`/templates/${made.name}`);
  await asCode.click();
  await text.press("ControlOrMeta+Home");
  await page.keyboard.type("# mine\n");
  await page.getByRole("link", { name: /^Media/ }).click();
  await expect(window).toHaveAccessibleName("Leave without saving?");
  await expect(window).toContainText("On line 1.");
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();
  await expect(text).toContainText("# mine");

  const asked = page.waitForEvent("dialog");
  await page.close({ runBeforeUnload: true });
  expect((await asked).type()).toBe("beforeunload");
  await (await asked).dismiss();

  await page.getByRole("link", { name: /^Media/ }).click();
  await window.getByRole("button", { name: "Leave" }).click();
  await expect(page).toHaveURL("/media");
  expect(await saved(page.request, made)).toBe(BODY);
});

test("a file is changed on a phone, and only read by a viewer", async ({ page, people }) => {
  const { text, finder, save } = parts(page);
  const long = `${BODY}${"# a line of a long file, which is as wide as a line of such a file mostly is\n".repeat(80)}`;
  const made = await make(page.request, "on-a-phone", long);
  const wide = (): Promise<number> => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto(`/templates/${made.name}`);
  await expect(page.getByRole("combobox", { name: "Root signs in" })).toBeVisible();
  expect(await wide()).toBeLessThanOrEqual(0);

  // What somebody puts in comes into sight, with what it is for a press away.
  await finder.fill("time zone");
  await finder.press("Enter");
  const zone = page.getByRole("textbox", { name: "Time zone" });
  await expect(zone).toBeFocused();
  await expect(zone).toBeInViewport();
  await zone.fill("Europe/Berlin");
  const about = page.getByText("The zone, such as America/New_York");
  await page.getByRole("button", { name: "About Time zone" }).click();
  await expect(about.first()).toBeVisible();
  expect(await wide()).toBeLessThanOrEqual(0);
  await lines(zone);
  await expect(text.getByText('default("Europe/Berlin")')).toBeInViewport();
  expect(await wide()).toBeLessThanOrEqual(0);
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toContain('timezone {{ timezone | default("Europe/Berlin") }}');

  await people.become("vera", "viewer");
  await page.reload();
  await finder.fill("time zone");
  await finder.press("Enter");
  await expect(text.getByText('default("Europe/Berlin")')).toBeInViewport();
  await expect(text).toHaveAccessibleDescription("You can read it, and not change it.");
  await text.focus();
  await page.keyboard.type("mine");
  await expect(text).not.toContainText("mine");
  await expect(
    page
      .getByRole("main")
      .getByRole("button", { name: /^(Change|What a machine gets|Details|More|Save)|. as fields$/ }),
  ).toHaveCount(0);
  expect(await wide()).toBeLessThanOrEqual(0);
  const at = `/api/v1/templates/${made.id}`;
  const refused = await Promise.all([
    page.request.patch(at, { data: { body: "" } }),
    page.request.delete(at),
    page.request.post(`${at}/preview`, { data: { changes: {} } }),
  ]);
  expect(refused.map((answer) => answer.status())).toEqual([403, 403, 403]);
});
