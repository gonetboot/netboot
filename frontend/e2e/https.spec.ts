// SPDX-License-Identifier: Apache-2.0

import { ALICE } from "./alice";
import { expect, NOBODY, test } from "./test";

// Nobody vouches for the certificate that a server makes itself, which a person is asked about here.
test.use({ ignoreHTTPSErrors: true, storageState: NOBODY });

// It has a server of its own, because every other test would be sent along to HTTPS.
test("the pages come over HTTPS, browsers are sent there, and all of that is undone again", async ({
  page,
  ownServer,
}) => {
  const plain = await ownServer();
  const main = page.getByRole("main");
  const window = page.getByRole("dialog");
  const signIn = async (): Promise<void> => {
    await page.getByLabel("Username").fill(ALICE.username);
    await page.getByLabel("Password", { exact: true }).fill(ALICE.password);
    await page.keyboard.press("Enter");
    await expect(main.getByRole("heading", { name: "General" })).toBeVisible();
  };
  await page.request.post(`${plain}/api/v1/auth/setup`, { data: ALICE });
  await page.goto(`${plain}/settings/general`);
  await main.getByRole("button", { name: "Turn on…" }).click();
  await window.getByRole("button", { name: "Turn it on" }).click();
  await expect(main.getByText("Made by Netboot")).toBeVisible();
  const there = main.getByRole("link", { name: "Open this page there" });
  const secure = new URL((await there.getAttribute("href"))!).origin;
  expect(secure).toMatch(/^https:\/\/127\.0\.0\.1:\d+$/);

  // Whoever is signed in over plain HTTP is there as well.
  await there.click();
  await expect(page).toHaveURL(`${secure}/settings/general`);
  await main.getByRole("button", { name: "Change…" }).click();
  await window.getByRole("switch", { name: "Send browsers here" }).check();
  await window.getByRole("button", { name: "Save" }).click();
  await expect(main.getByText("Browsers that come over plain HTTP are sent there")).toBeVisible();
  await page.goto(`${plain}/machines?state=failed`);
  await expect(page).toHaveURL(`${secure}/machines?state=failed`);

  // Whoever has signed in over HTTPS can still sign in without it, once it is off.
  await page.context().clearCookies();
  await page.goto(`${secure}/settings/general`);
  await signIn();
  await expect(page).toHaveURL(`${secure}/settings/general`);
  await main.getByRole("button", { name: "Turn off…" }).click();
  await window.getByRole("button", { name: "Turn it off" }).click();
  await expect(page).toHaveURL(new RegExp(`^${plain}/`));
  await signIn();
  await expect(page).toHaveURL(`${plain}/settings/general`);
  await expect(main.getByRole("button", { name: "Turn on…" })).toBeVisible();
});
