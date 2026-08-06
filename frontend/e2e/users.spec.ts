// SPDX-License-Identifier: Apache-2.0

import { signedInWith } from "./alice";
import { expect, test } from "./test";

test("somebody is added, changed, stopped, let in again, given another password and deleted", async ({
  page,
  people,
}) => {
  const username = "judy";
  const theirs = await people.elsewhere();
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
});

test("an admin who is one no longer sees less at once, also on a phone", async ({ page, people }) => {
  await people.become("kim", "admin");
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/settings/users");
  await page.getByRole("link", { name: "kim" }).click();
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

test("somebody who may do less by now has a page to read, once nothing on theirs is unsaved", async ({
  page,
  people,
  browserName,
}) => {
  const username = "tomas";
  const hers = await people.elsewhere({ storageState: signedInWith(browserName) });
  await people.become(username);
  const made = await page.request.post("/api/v1/groups", { data: { name: "Night shift" } });
  expect(made.status(), await made.text()).toBe(201);
  const { id } = (await made.json()) as { id: number };

  await page.clock.install();
  const later = async (): Promise<void> => {
    const status = page.waitForResponse("**/api/v1/status"); // which says who asks as well
    await page.clock.fastForward(10_000);
    await (await status).finished();
  };
  await page.goto(`/groups/${id}`);
  const description = page.getByLabel("Description");
  await description.fill("Whatever runs at night");
  const { items } = (await (await hers.get("/api/v1/users")).json()) as { items: { id: number; username: string }[] };
  const { id: his } = items.find((one) => one.username === username)!;
  await expect(await hers.patch(`/api/v1/users/${his}`, { data: { role: "viewer" } })).toBeOK();

  await later();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("alert")).toContainText("It is not saved.");
  await expect(description).toHaveValue("Whatever runs at night");
  await page.getByRole("button", { name: "Undo" }).click();
  await later();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Night shift");
  await expect(description).toHaveCount(0);
});

test("a page is somebody else’s once they have signed in in another tab", async ({ page, people, context }) => {
  const password = await people.become("wanda");
  await people.become("yusuf");
  const made = await page.request.post("/api/v1/groups", { data: { name: "Day shift" } });
  expect(made.status(), await made.text()).toBe(201);
  const { id } = (await made.json()) as { id: number };
  await page.clock.install();
  await page.goto(`/groups/${id}`);
  await page.getByLabel("Description").fill("What only Yusuf knows yet");

  const other = await context.newPage();
  await other.goto("/");
  await other.getByRole("button", { name: "yusuf" }).click();
  await other.getByRole("button", { name: "Sign out" }).click();
  await other.getByLabel("Username").fill("wanda");
  await other.getByLabel("Password").fill(password);
  await other.keyboard.press("Enter");
  await expect(other.getByRole("button", { name: "wanda" })).toBeVisible();

  await page.clock.fastForward(10_000); // which is when the page asks how the server is, and is told who asks
  await expect(page.getByRole("button", { name: "wanda" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Day shift");
  await expect(page.getByLabel("Description")).toHaveValue("");
  await expect(page.getByRole("dialog")).toHaveCount(0);
});
