// SPDX-License-Identifier: Apache-2.0

import { expect, test, type APIRequestContext } from "@playwright/test";

import { NOBODY, signInSomebody } from "./people";

test("somebody is added, changed, stopped, let in again, given another password and deleted", async ({
  page,
  playwright,
  baseURL,
  browserName,
}) => {
  const username = `judy-${browserName}`;
  const theirs: APIRequestContext = await playwright.request.newContext({ baseURL, storageState: NOBODY });
  const signIn = async (password: string): Promise<number> =>
    (await theirs.post("/api/v1/auth/sign-in", { data: { username, password } })).status();
  const me = async (): Promise<unknown> => ((await (await theirs.get("/api/v1/auth")).json()) as { me: unknown }).me;
  const window = page.getByRole("dialog");
  const more = page.getByRole("main").getByRole("button", { name: "More" });

  await page.goto("/settings/users");
  await page.getByRole("button", { name: "Add user" }).click();
  await expect(window.getByLabel("Username")).toBeFocused();
  await page.keyboard.type(username);
  await window.getByRole("radio", { name: "Viewer" }).check();
  const first = await window.getByLabel("First password").inputValue();
  await page.keyboard.press("Enter");
  await expect(page.getByText(`${username} is added.`)).toBeVisible();
  expect(await signIn(first)).toBe(200);
  expect(await me()).toMatchObject({ role: "viewer", must_change_password: true });

  // What is changed is saved together, and nobody leaves it behind without being asked.
  await page.getByRole("link", { name: username }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText(username);
  await page.getByRole("radio", { name: "Operator" }).check();
  await page.getByLabel("Full name").fill("Judy Nakamura");
  await expect(page.getByText("You changed 2 things")).toBeVisible();
  await page.goBack();
  await expect(window.getByRole("heading", { level: 2 })).toHaveText("Leave without saving?");
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();
  await expect(page).toHaveURL(/\/settings\/users\/\d+$/);
  await page.getByRole("button", { name: "Save" }).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(page.getByRole("main")).toBeFocused();
  expect(await me()).toMatchObject({ role: "operator", full_name: "Judy Nakamura" });

  await more.press("Enter");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(window.getByRole("heading", { level: 2 })).toHaveText(`Stop ${username} signing in?`);
  await window.getByRole("button", { name: "Stop them" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Can’t sign in");
  await expect(more).toBeFocused();
  expect(await me()).toBeNull();
  expect(await signIn(first), "whoever knows the password is told why").toBe(403);

  await page.getByRole("button", { name: "Let them sign in again" }).click();
  await expect(page.getByText(`${username} can sign in again.`)).toBeVisible();
  expect(await signIn(first)).toBe(200);

  await more.click();
  await page.getByRole("button", { name: "Reset their password…" }).click();
  await expect(window.getByLabel("New password")).not.toHaveValue(first);
  const second = await window.getByLabel("New password").inputValue();
  await window.getByRole("button", { name: "Reset it" }).click();
  await expect(page.getByText(`The password of ${username} is reset.`)).toBeVisible();
  expect(await me()).toBeNull();
  expect([await signIn(first), await signIn(second)]).toEqual([401, 200]);

  await more.click();
  await page.getByRole("button", { name: "Delete…" }).click();
  await window.getByRole("button", { name: "Delete" }).click();
  await expect(page).toHaveURL("/settings/users");
  await expect(page.getByRole("link", { name: username })).toHaveCount(0);
  expect(await me()).toBeNull();
  await theirs.dispose();
});

test("an admin who is one no longer sees less at once, also on a phone", async ({
  page,
  context,
  playwright,
  baseURL,
  browserName,
}) => {
  const username = `kim-${browserName}`;
  const { browser } = await signInSomebody(playwright, baseURL!, username, "admin");
  await context.clearCookies();
  await context.addCookies(browser.cookies);
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/settings/users");
  await page.getByRole("link", { name: username }).click();
  const dock = page.getByRole("button", { name: "More" });
  await expect(dock).toBeVisible();
  await page.getByRole("radio", { name: "Viewer" }).check();
  await expect(dock, "the bar has taken its place").toBeHidden();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(page.getByRole("radio", { name: "Admin" })).toBeChecked();
  await expect(dock).toBeVisible();

  // Closing the page is asked about by the browser itself.
  await page.getByRole("radio", { name: "Viewer" }).check();
  const asked = page.waitForEvent("dialog");
  const reloaded = page.reload();
  const question = await asked;
  expect(question.type()).toBe("beforeunload");
  await question.accept();
  await reloaded;

  await page.getByRole("radio", { name: "Viewer" }).check();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("This page is for admins");
  await dock.click();
  await page.getByRole("dialog").getByRole("button", { name: "Settings" }).click();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Sessions" })).toBeVisible();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Users" })).toHaveCount(0);
});
