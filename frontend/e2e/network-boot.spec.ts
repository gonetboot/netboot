// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

// The server of the tests listens where only its own computer can ask, whatever is chosen here (server.mjs). No other test
// goes by what this one changes.
test("DHCP is answered once somebody says so, and for as long as they want", async ({ page }) => {
  const window = page.getByRole("dialog");
  const state = page.locator(".card", { hasText: "Who tells a machine where to boot" }).locator("header");
  const beside = page.getByRole("radio", { name: "Beside your DHCP server" });
  const address = page.getByLabel("Its address");
  const saved = page.getByText("Saved.", { exact: true });

  await page.goto("/settings/general");
  await page.getByRole("link", { name: "Network boot" }).click();
  await expect(page).toHaveTitle("Network boot · Netboot");
  await expect(state).toContainText("Off now");
  await expect(page.getByLabel("TFTP", { exact: true })).toHaveAccessibleDescription(
    "Set by TFTP_ADDR where this server starts.",
  );

  // It is chosen as any radio button is, and saved from a field, all without a mouse.
  await page.getByRole("radio", { name: "Off" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(beside).toBeChecked();
  await address.fill("198.51.100");
  await page.keyboard.press("Enter");
  await expect(window).toHaveAccessibleName("Start answering DHCP?");
  await expect(window.getByRole("button", { name: "Cancel" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(window).toBeHidden();
  await expect(address).toBeFocused();
  await expect(page.getByText("You changed 2 things")).toBeVisible();
  await expect(state).toContainText("Off now");

  await page.getByRole("button", { name: "Save" }).click();
  await window.getByRole("button", { name: "Start answering" }).click();
  await expect(address).toBeFocused();
  await expect(address).toHaveAccessibleDescription(/^This is not an address that machines can reach/);
  await address.fill("198.51.100.5");
  await page.keyboard.press("Enter");
  await window.getByRole("button", { name: "Start answering" }).click();
  await expect(saved).toBeVisible();
  await expect(state).toContainText(/Running, on 127\.0\.0\.1:\d+ and 127\.0\.0\.1:\d+/);
  await page.reload();
  await expect(state).toContainText("Running");
  await expect(beside).toBeChecked();
  await expect(address).toHaveValue("198.51.100.5");

  // Nobody is asked before it is turned off.
  await page.getByRole("radio", { name: "Off" }).check();
  await page.getByRole("switch", { name: "Answer TFTP" }).uncheck();
  await address.fill("");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(state).toContainText("Off now");
  await expect(window).toBeHidden();
  await page.reload();
  await expect(page.getByRole("switch", { name: "Answer TFTP" })).not.toBeChecked();
  await page.getByRole("switch", { name: "Answer TFTP" }).check();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(saved).toBeVisible();
  await expect(page.getByRole("heading", { name: "not running" })).toBeHidden();
});
