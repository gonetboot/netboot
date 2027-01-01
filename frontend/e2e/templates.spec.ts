// SPDX-License-Identifier: Apache-2.0

import type { Locator, Page } from "@playwright/test";

import { expect, make, test } from "./test";

// Answer files and their snippets, from nothing to deleted. How one is written is in workbench.spec.ts.

const parts = (page: Page): Record<"window" | "title" | "text" | "finder" | "save", Locator> => ({
  window: page.getByRole("dialog"),
  title: page.getByRole("heading", { level: 1 }),
  text: page.getByRole("textbox", { name: "What is in the file" }),
  finder: page.getByRole("combobox", { name: "Find or add a setting" }),
  save: page.getByRole("button", { name: "Save", exact: true }),
});
async function more(page: Page, item: string): Promise<void> {
  await page.getByRole("main").getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("button", { name: item }).click();
}

test("an answer file is written, checked, read as a machine gets it, and deleted", async ({ page }) => {
  const { window, title, text, finder } = parts(page);
  const problems: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error") problems.push(message.text());
  });
  page.on("pageerror", (error) => problems.push(String(error)));
  const remove = async (name: string): Promise<void> => {
    await more(page, "Delete…");
    await window.getByRole("button", { name: "Delete" }).click();
    await expect(page).toHaveURL("/templates");
    await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
  };

  await page.goto("/templates");
  const [first, second] = [page.locator(".nb-doc").nth(0), page.locator(".nb-doc").nth(1)];
  expect((await first.boundingBox())!.y, "the files are beside each other").toBe((await second.boundingBox())!.y);
  await page.getByRole("button", { name: "Add template" }).click();
  await expect(window.getByLabel("Name")).toBeFocused();
  await page.keyboard.type("rocky-web");
  await window.getByRole("radio", { name: "Kickstart" }).check();
  await window.getByLabel("Root filesystem").selectOption("ext4");
  await window.getByLabel("Name").press("Enter");
  await expect(page.getByText("rocky-web is written.")).toBeVisible();
  await expect(title).toHaveText(/^rocky-web\s*Yours$/);
  await expect(text).toContainText("with ext4 for its root");
  // The editor writes its own styles, which the page lets in for the pass that it was sent with.
  await expect(text).toHaveCSS("white-space", "break-spaces");

  // A setting goes where it belongs, and is undone like anything that was typed.
  await finder.fill("account");
  await page.keyboard.press("Enter");
  const username = page.getByLabel("Username");
  await expect(username).toBeFocused();
  await page.keyboard.type("ops");
  await page.getByRole("button", { name: "Accounts and security as code" }).click();
  await expect(text.getByText("user --name=ops")).toBeInViewport();
  await expect(page.getByText("You changed 1 line")).toBeVisible();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.getByText("You changed 1 line")).toBeHidden();
  await text.press("ControlOrMeta+z");
  await expect(text.getByText("user --name=ops")).toBeVisible();

  // What an installer would trip over is said before one does, at its line, and so is why there is nothing to send.
  await text.press("ControlOrMeta+End");
  await page.keyboard.type('{% include "ssh-authorised-keys" %}');
  const wrong = page.getByText("There is no snippet called “ssh-authorised-keys”");
  await expect(wrong).toBeInViewport();
  await expect(page.getByText("You changed 2 lines, and one thing would stop the installer")).toBeVisible();
  await page.getByRole("button", { name: "What a machine gets" }).click();
  await expect(page.getByRole("main").locator(".alert")).toContainText("There is no snippet called");
  await page.getByRole("button", { name: /^Line \d+$/ }).click();
  await expect(wrong).toBeInViewport();
  await text.press("ControlOrMeta+End");
  await page.keyboard.press("Shift+Home");
  await page.keyboard.press("Delete");
  await expect(wrong).toHaveCount(0);
  await page.getByRole("button", { name: "What a machine gets" }).click();
  const sent = page.locator(".nb-cut-sent");
  await expect(sent.filter({ hasText: "user --name=ops" })).toHaveCount(1);
  await expect(sent.filter({ hasText: "{{" })).toHaveCount(0);
  await page.getByRole("button", { name: "The file", exact: true }).click();

  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.reload();
  await finder.fill("account");
  await page.keyboard.press("Enter");
  await expect(username).toHaveValue("ops");

  await more(page, "Make a copy…");
  await expect(window.getByLabel("Name")).toHaveValue("rocky-web-copy");
  await page.keyboard.press("Enter");
  await expect(title).toHaveText(/^rocky-web-copy\s*Yours$/);
  await remove("rocky-web-copy");
  await page.getByRole("link", { name: "rocky-web", exact: true }).click();
  await remove("rocky-web");
  expect(problems, "nothing of it is refused by the page’s own rules").toEqual([]);
});

test("a snippet is added, included, and stays for as long as it is", async ({ page }) => {
  const { window, title, text, finder, save } = parts(page);
  const lab = { name: "debian-lab", format: "preseed", body: "d-i netcfg/get_hostname string lab\n\n" };
  await make(page.request, "templates", lab);

  await page.goto("/templates");
  await page.getByRole("button", { name: "Snippets", exact: true }).click();
  await expect(page).toHaveURL("/templates?show=snippets");
  await page.getByRole("button", { name: "Add snippet" }).click();
  await page.keyboard.type("Message of the day");
  await page.keyboard.press("Enter");
  await expect(title).toHaveText(/^Message of the day\s*Yours$/);
  await text.click();
  await page.keyboard.type('echo "Have a good {{ day }}" > /etc/motd\n');
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Beside the file" })).toContainText("Nothing yet.");
  const snippet = page.url();

  // It goes where the others are that run after the install, and the preseed gets what has them run.
  await page.goto("/templates/debian-lab");
  await finder.fill("message of");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("list").getByText("Message of the day")).toBeInViewport();
  await page.getByRole("button", { name: /^After the install.* as code$/ }).click();
  await expect(text.getByText('{% include "Message of the day" %}')).toBeVisible();
  await expect(text).toContainText("d-i preseed/late_command string");
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();

  await page.goto(snippet);
  await more(page, "Delete…");
  await expect(window).toHaveAccessibleName("Message of the day can’t be deleted yet");
  await window.getByRole("link", { name: "debian-lab" }).click();
  await expect(title).toHaveText(/^debian-lab\s*Yours$/);
  await more(page, "Delete…");
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/templates");
  await page.goto(snippet);
  await more(page, "Delete…");
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/templates?show=snippets");
  await expect(page.getByRole("link", { name: "ssh-authorized-keys" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Message of the day" })).toHaveCount(0);
});

test("what is said of an answer file stays on its card, however narrow that is", async ({ page }) => {
  await make(page.request, "templates", { name: "debian-narrow", format: "preseed", body: "# Nothing yet\n" });
  await page.goto("/templates");
  const card = page.locator(".card", { has: page.getByRole("link", { name: "debian-narrow" }) });
  await expect(card).toContainText("Yours");
  for (const width of [360, 600, 1000, 1100, 1280]) {
    await page.setViewportSize({ width, height: 720 });
    const beyond = await card.evaluate((it) => {
      const end = it.getBoundingClientRect().right;
      return [...it.querySelectorAll("*")].filter((one) => one.getBoundingClientRect().right > end).length;
    });
    expect(beyond, `what is not on the card at ${width}`).toBe(0);
  }
});

test("a starter file comes back, whether somebody has changed it or deleted it", async ({ page }) => {
  const { window, title, text, save } = parts(page);
  const starter = window.getByRole("listitem").filter({ hasText: "opensuse-agama" });

  await page.goto("/templates");
  await page.getByRole("link", { name: "opensuse-agama" }).click();
  await expect(title).toHaveText(/^opensuse-agama\s*As it came$/);
  await text.press("ControlOrMeta+Home");
  await page.keyboard.type("# mine\n");
  await save.click();
  await expect(title).toHaveText(/^opensuse-agama\s*Yours$/);
  await page.getByRole("link", { name: "Templates", exact: true }).first().click();
  await page.getByRole("button", { name: "Starter files" }).click();
  await starter.getByRole("button", { name: "Use the starter…" }).click();
  await expect(starter.getByRole("button", { name: "Keep mine" })).toBeFocused();
  await starter.getByRole("button", { name: "Replace" }).click();
  await expect(starter).toContainText("Here");
  await page.keyboard.press("Escape");

  await page.getByRole("link", { name: "opensuse-agama" }).click();
  await expect(title).toHaveText(/^opensuse-agama\s*As it came$/);
  await expect(text).not.toContainText("# mine");
  await more(page, "Delete…");
  await expect(window).toContainText("It is in the starter files.");
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("opensuse-agama is deleted.")).toBeVisible();
  await page.getByRole("button", { name: "Starter files" }).click();
  await starter.getByRole("button", { name: "Put it back" }).click();
  await expect(starter).toContainText("Here");
  await window.getByRole("button", { name: "Close" }).last().click();
  await expect(page.getByRole("link", { name: "opensuse-agama" })).toBeVisible();
});

test("what somebody writes outlives their session", async ({ page, people }) => {
  const { window, text, save } = parts(page);
  const password = await people.become("rosa");
  await make(page.request, "templates", { name: "rosas-notes", format: "other", body: "one\n" });
  await page.goto("/templates/rosas-notes");
  await text.press("ControlOrMeta+End");
  await page.keyboard.type("two");

  await expect(await page.request.post("/api/v1/auth/sign-out")).toBeOK();
  // The page asks for this and that by itself, and may have found out already. Then there is nothing to click on any more.
  await page.keyboard.press("ControlOrMeta+s");
  await expect(window.getByRole("heading", { name: "Sign in to go on" })).toBeVisible();
  await expect(text).toBeHidden();
  await expect(window.getByLabel("Password")).toBeFocused();
  await page.keyboard.type(password);
  await page.keyboard.press("Enter");
  await expect(window).toBeHidden();
  await expect(text).toContainText("two");
  await save.click();
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.reload();
  await expect(text).toContainText("two");
});
