// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

// The settings of the server are everybody's. So no other test changes these, and this one does all that there is to do
// with them, one after another.
test("the server is told how it is reached, what to log, and who can read its metrics", async ({
  page,
  people,
  baseURL,
}) => {
  const script = await people.elsewhere();
  const metrics = async (token = ""): Promise<number> =>
    (await script.get("/metrics", { headers: { Authorization: `Bearer ${token}` } })).status();
  const window = page.getByRole("dialog");
  expect(await metrics()).toBe(200);

  await page.goto("/settings/general");
  await page.getByLabel("Address machines are told").fill("10.20.0.5");
  await page.getByRole("radio", { name: "Everything" }).check();
  await page.keyboard.press("Enter");
  await expect(page.getByLabel("Address machines are told")).toBeFocused();
  await expect(page.getByText("Write the whole address, such as http://10.20.0.5:8080.")).toBeVisible();
  await page.keyboard.press("ControlOrMeta+A");
  // It is where it is reached already: whoever signs in at a provider in another test meanwhile is sent there.
  await page.keyboard.type(`${baseURL}/`);
  await page.keyboard.press("Enter");
  await expect(page.getByText("Saved.")).toBeVisible();
  await expect(page.getByLabel("Address machines are told")).toHaveValue(baseURL!);

  await page.getByRole("button", { name: "Ask for a token…" }).click();
  await window.getByRole("button", { name: "Make it" }).click();
  const token = await window.getByRole("textbox", { name: "The token" }).inputValue();
  await expect(window.getByRole("region")).toContainText(`credentials: ${token}`);
  await window.getByRole("button", { name: "I have copied it" }).click();
  await expect(page.getByText("It needs a token")).toBeVisible();
  expect([await metrics(), await metrics(token)]).toEqual([401, 200]);
  await page.getByRole("button", { name: "Do without one…" }).click();
  await window.getByRole("button", { name: "Do without it" }).click();
  await expect(page.getByText("The metrics can be read without a token.")).toBeVisible();
  expect(await metrics()).toBe(200);

  // The log has all of that in it, and what was asked for only for whoever wants to see it. Each is looked for, because
  // the page shows the newest lines, and those are about what other tests do meanwhile.
  await page.getByRole("main").getByRole("link", { name: "Logs" }).click();
  const lines = page.getByRole("main").getByRole("listitem");
  const search = page.getByRole("searchbox", { name: "Look for" });
  const nothing = page.getByRole("heading", { name: "Nothing it has said lately matches" });
  await search.fill("Settings were changed");
  await expect(lines.filter({ hasText: "log_level" })).toContainText("Settings were changed");
  await search.fill("The metrics need their token.");
  await expect(nothing).toBeVisible();
  await page.getByRole("switch", { name: "Web requests" }).check();
  await expect(lines.filter({ hasText: "The metrics need their token." })).toContainText("path=/metrics");

  // What machines ask for while they boot is no web request, and there by itself.
  await script.get("/boot.ipxe?mac=52:54:00:ab:cd:ef");
  await page.getByRole("link", { name: "Machines that boot" }).click();
  await search.fill("52:54:00:ab:cd:ef");
  await expect(lines.first()).toContainText("path=/boot.ipxe");
  await page.getByRole("link", { name: "Everything" }).click();

  // It goes on by itself while somebody looks.
  await search.fill("mallory");
  await expect(nothing).toBeVisible();
  await people.add("mallory");
  await expect(lines.first()).toContainText("user=mallory role=operator by=alice");
  await page.reload();
  await expect(search).toHaveValue("mallory");
  await page.getByRole("link", { name: "Warnings and errors" }).click();
  await expect(page).toHaveURL(/level=warn/);
  await expect(page.getByRole("link", { name: "Warnings and errors" })).toHaveAttribute("aria-current", "true");
});
