// SPDX-License-Identifier: Apache-2.0

import type { Locator, Page } from "@playwright/test";

import { expect, make, test } from "./test";

// Answer files and their snippets, from nothing to deleted. How one is written is in workbench.spec.ts.

const parts = (page: Page): Record<"window" | "title" | "text" | "beside" | "save", Locator> => ({
  window: page.getByRole("dialog"),
  title: page.getByRole("heading", { level: 1 }),
  text: page.getByRole("textbox", { name: "What is in the file" }),
  beside: page.getByRole("complementary", { name: "Beside the file" }),
  save: page.getByRole("button", { name: "Save", exact: true }),
});
async function more(page: Page, item: string): Promise<void> {
  await page.getByRole("main").getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("button", { name: item }).click();
}

test("an answer file is written, checked, read as a machine gets it, and deleted", async ({ page }) => {
  const { window, title, text, beside } = parts(page);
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
  await expect(text).toHaveCSS("white-space", "pre");

  // A setting goes where it belongs, and is undone like anything that was typed.
  await beside.getByRole("searchbox", { name: "Find a setting" }).fill("account");
  await beside.getByRole("button", { name: "Add An unprivileged account" }).click();
  await expect(beside.getByLabel("Username")).toBeFocused();
  await beside.getByLabel("Username").fill("ops");
  const line = (await beside.getByRole("button", { name: /^Insert at line \d+$/ }).innerText()).replace(
    "Insert at line",
    "Line",
  );
  await page.keyboard.press("Enter");
  await expect(text.getByText("user --name=ops")).toBeInViewport();
  await expect(page.getByText("You changed 1 line")).toBeVisible();
  await expect(beside.getByRole("button", { name: line, exact: true })).toBeFocused();
  await text.press("ControlOrMeta+z");
  await expect(page.getByText("You changed 1 line")).toBeHidden();
  await page.keyboard.press("ControlOrMeta+Shift+z");
  await expect(text.getByText("user --name=ops")).toBeVisible();

  // What an installer would trip over is said before one does, with the line, and so is why there is nothing to send.
  await page.keyboard.press("ControlOrMeta+End");
  await page.keyboard.type('{% include "ssh-authorised-keys" %}');
  await page.getByRole("button", { name: "1 problem" }).click();
  await expect(beside).toBeFocused();
  await expect(beside).toContainText("There is no snippet called “ssh-authorised-keys”");
  await beside.getByRole("button", { name: "Preview" }).click();
  await expect(beside).toContainText("There is no snippet called “ssh-authorised-keys”");
  await beside.getByRole("button", { name: /^Line \d+$/ }).press("Enter");
  await expect(text).toBeFocused();
  await page.keyboard.press("Shift+End");
  await page.keyboard.press("Delete");
  const sent = beside.getByRole("region", { name: "What the machine would be sent" });
  await expect(sent).toContainText("user --name=ops");
  await expect(sent).not.toContainText("{{");
  await expect(page.getByRole("button", { name: "No problems" })).toBeVisible();

  await page.keyboard.press("ControlOrMeta+s");
  await expect(page.getByText("Saved.", { exact: true })).toBeVisible();
  await page.reload();
  await beside.getByRole("searchbox", { name: "Find a setting" }).fill("account");
  await beside.getByRole("button", { name: line, exact: true }).click();
  await expect(text.getByText("user --name=ops")).toBeInViewport();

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
  const { window, title, text, beside, save } = parts(page);
  const made = await page.request.post("/api/v1/templates", {
    data: { name: "debian-lab", format: "preseed", body: "d-i netcfg/get_hostname string lab\n\n" },
  });
  const template = `/templates/${((await made.json()) as { id: number }).id}`;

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
  await expect(beside).toContainText("Nothing yet.");
  const snippet = page.url();

  // It goes in where the cursor is.
  await page.goto(template);
  await text.press("ControlOrMeta+End");
  await beside.getByRole("button", { name: /^Snippets/ }).click();
  await beside.getByRole("button", { name: "Include Message of the day" }).click();
  await expect(beside.getByRole("button", { name: "Line 3" })).toBeFocused();
  await expect(text.getByText('{% include "Message of the day" %}')).toBeVisible();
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
  const made = await page.request.post("/api/v1/templates", {
    data: { name: "rosas-notes", format: "other", body: "one\n" },
  });
  await page.goto(`/templates/${((await made.json()) as { id: number }).id}`);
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
