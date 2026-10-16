// SPDX-License-Identifier: Apache-2.0

import type { APIRequestContext, Locator, Page } from "@playwright/test";

import { expect, test } from "./test";

// How an answer file is written: with the keyboard, on a phone, and by two people at once.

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
const parts = (page: Page): Record<"window" | "text" | "beside" | "save", Locator> => ({
  window: page.getByRole("dialog"),
  text: page.getByRole("textbox", { name: "What is in the file" }),
  beside: page.getByRole("complementary", { name: "Beside the file" }),
  save: page.getByRole("button", { name: "Save", exact: true }),
});

test("somebody without a mouse writes in it, finds something, and gets out again", async ({ page, tab }) => {
  const { text } = parts(page);
  const made = await make(page.request, "by-keyboard");
  await page.goto(`/templates/${made.name}`);
  await expect(text).toHaveAccessibleDescription("Tab indents a line. To get out, press Escape and then Tab.");
  await text.press("Tab");
  await page.keyboard.press("End");
  await page.keyboard.type("\ncmdline");
  await page.keyboard.press("ControlOrMeta+f");
  await expect(page.getByRole("textbox", { name: "Find" })).toBeFocused();
  await page.keyboard.type("lang");
  await page.keyboard.press("Enter");
  await page.keyboard.press("Escape");
  await expect(text).toBeFocused();
  await page.keyboard.type("keyboard");
  await page.keyboard.press("Escape");
  await page.keyboard.press(tab);
  await expect(page.getByRole("button", { name: "Not wrapping" })).toBeFocused();
  await page.keyboard.press(`Shift+${tab}`);
  await expect(text).toBeFocused();
  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toBe("  text\n  cmdline\nreboot\nkeyboard en_US.UTF-8\nrootpw --lock\n");
});

test("two people in one file lose nothing", async ({ page }) => {
  const { window, text, save } = parts(page);
  const made = await make(page.request, "for-two");
  await page.goto(`/templates/${made.name}`);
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
  const { window, text } = parts(page);
  const made = await make(page.request, "half-done");
  await page.goto(`/templates/${made.name}`);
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
  const { text, beside, save } = parts(page);
  const long = `${BODY}${"# a line of a long file, which is as wide as a line of such a file mostly is\n".repeat(80)}`;
  const made = await make(page.request, "on-a-phone", long);
  const wide = (): Promise<number> => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto(`/templates/${made.name}`);
  await expect(text).toContainText("rootpw --lock");
  expect(await wide()).toBeLessThanOrEqual(0);

  // What helps is under the file, and what it does there comes into sight.
  await beside.getByRole("searchbox", { name: "Find a setting" }).fill("time zone");
  await beside.getByRole("button", { name: "Add Time zone" }).click();
  await beside.getByLabel("Zone", { exact: true }).fill("Europe/Berlin");
  await beside.getByRole("button", { name: /^Insert at line/ }).click();
  await expect(text.getByText("timezone Europe/Berlin")).toBeInViewport();
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  expect(await saved(page.request, made)).toContain("timezone Europe/Berlin");

  await people.become("vera", "viewer");
  await page.reload();
  await expect(text).toContainText("timezone Europe/Berlin");
  await expect(text).toHaveAccessibleDescription("You can read it, and not change it.");
  await text.focus();
  await page.keyboard.type("mine");
  await expect(text).not.toContainText("mine");
  await expect(beside.getByRole("button", { name: /^Add/ })).toHaveCount(0);
  await expect(page.getByRole("main").getByRole("button", { name: /^(Preview|Details|More|Save)$/ })).toHaveCount(0);
  expect(await wide()).toBeLessThanOrEqual(0);
  const at = `/api/v1/templates/${made.id}`;
  const refused = await Promise.all([
    page.request.patch(at, { data: { body: "" } }),
    page.request.delete(at),
    page.request.post(`${at}/preview`, { data: { changes: {} } }),
  ]);
  expect(refused.map((answer) => answer.status())).toEqual([403, 403, 403]);
});
