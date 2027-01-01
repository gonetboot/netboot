// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

const PHONE =
  "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1";

test("a token is made, copied, used by a script, and revoked", async ({ page, people }) => {
  await people.become("grace");
  // As on a network of its own, where Netboot is spoken to over plain HTTP: a browser gives a page no clipboard there.
  await page.addInitScript(() => Object.defineProperty(Navigator.prototype, "clipboard", { value: undefined }));
  await page.goto("/settings/tokens");
  await expect(page.getByRole("heading", { name: "No tokens yet" })).toBeVisible();
  await page.getByRole("main").getByRole("button", { name: "Make a token" }).last().click();

  const window = page.getByRole("dialog");
  await expect(window.getByLabel("What will use it")).toBeFocused();
  await window.getByLabel("What will use it").fill("Rack labels");
  await window.getByRole("radio", { name: "Operator" }).check();
  await window.getByLabel("Until when").selectOption("Until it is revoked");
  await window.getByRole("button", { name: "Make it" }).click();
  await expect(window.getByRole("heading", { level: 2 })).toHaveText("Rack labels has its token");
  const token = await window.getByRole("textbox", { name: "The token" }).inputValue();
  expect(token).toMatch(/^nba_[\w-]{43}$/);
  await window.getByRole("button", { name: "Copy" }).click();
  await expect(window.getByRole("status")).toHaveText("Copied.");
  // A browser closes a window by itself when Escape is pressed often enough. This one would take the token along.
  for (let i = 0; i < 5; i++) await page.keyboard.press("Escape");
  await window.getByRole("button", { name: "I have copied it" }).click();
  await expect(window).toBeHidden();

  await page.getByRole("button", { name: "Make a token" }).click();
  await window.getByLabel("What will use it").press("ControlOrMeta+V");
  await expect(window.getByLabel("What will use it")).toHaveValue(token);
  await window.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("button", { name: "Make a token" }), "the window gives the focus back").toBeFocused();

  const script = await people.elsewhere({ extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  await expect(await script.get("/api/v1/auth/me")).toBeOK();
  await page.reload();
  const row = page.getByRole("listitem").filter({ hasText: "Rack labels" });
  await expect(row).toContainText(`${token.slice(0, 8)}…, last used just now, until it is revoked`);
  await row.getByRole("button", { name: "Revoke…" }).click();
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  // Where it does not work, the same key does it once more.
  await page.route("**/api/v1/tokens/*", (route) => route.abort(), { times: 1 });
  await window.getByRole("button", { name: "Revoke" }).press("Enter");
  await expect(window.getByRole("alert")).toHaveText("Netboot does not answer.");
  await expect(window.getByRole("button", { name: "Revoke" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(row).toContainText("Revoked");
  await expect(page.getByRole("main"), "what had the focus is gone").toBeFocused();
  expect((await script.get("/api/v1/auth/me")).status()).toBe(401);
});

test("sessions end one by one, and all the others with another password", async ({ page, people }) => {
  const username = "heidi";
  const password = await people.become(username);
  const others = await Promise.all(
    [PHONE, "Rack-Tablet/2.1"].map(async (userAgent) => {
      const other = await people.elsewhere({ userAgent });
      await expect(await other.post("/api/v1/auth/sign-in", { data: { username, password } })).toBeOK();
      return other;
    }),
  );
  const signedIn = (): Promise<boolean[]> =>
    Promise.all(others.map(async (other) => (await other.get("/api/v1/auth/me")).ok()));
  expect(await signedIn()).toEqual([true, true]);

  await page.goto("/settings/account");
  await page.getByRole("link", { name: "3 places are signed in" }).click();
  await expect(page).toHaveURL("/settings/sessions");
  await page.getByRole("button", { name: "Sign out… Safari on an iPhone" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Sign it out" }).click();
  await expect(page.getByText("Safari on an iPhone is signed out.")).toBeVisible();
  await expect(page.getByRole("main").getByRole("listitem")).toHaveCount(2);
  await expect(page.getByRole("main"), "what had the focus is gone").toBeFocused();
  expect(await signedIn()).toEqual([false, true]);

  await page.getByRole("button", { name: "change your password" }).click();
  await page.getByLabel("Current password").fill(password);
  await page.getByLabel("New password", { exact: true }).fill("another lantern entirely");
  await page.getByLabel("New password again").fill("another lantern entirely");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Your password is changed.")).toBeVisible();
  await expect(page.getByRole("main").getByRole("listitem")).toHaveCount(1);
  expect(await signedIn()).toEqual([false, false]);
});

test("on a phone the settings are behind More", async ({ page, people }) => {
  await people.become("ivan");
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto("/");
  await page.getByRole("button", { name: "More" }).click();
  const more = page.getByRole("dialog");
  await more.getByRole("button", { name: "Settings" }).click();
  await more.getByRole("link", { name: "Sessions" }).click();
  await expect(page).toHaveURL("/settings/sessions");
  await expect(more).toBeHidden();
  await page.getByRole("button", { name: "More" }).click();
  await expect(more.getByRole("link", { name: "Sessions" })).toHaveAttribute("aria-current", "page");
  // Nothing on a phone is wider than it is.
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
});
