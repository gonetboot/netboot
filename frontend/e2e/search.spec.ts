// SPDX-License-Identifier: Apache-2.0

import { expect, test } from "./test";

test("a machine is found by its name, its MAC or its address, and everything else by its name", async ({ page }) => {
  const make = async (what: string, data: object): Promise<void> =>
    expect(await page.request.post(`/api/v1/${what}`, { data })).toBeOK();
  await make("groups", { name: "Finders" });
  await make("networks", { name: "Finding lab", subnet: "10.77.0.0/24" });
  await make("boot-entries", { name: "Find me", arch: "x86_64", method: "ipxe" });
  for (const n of [1, 2, 3, 4, 5, 6, 7])
    await make("machines", {
      name: `finder${n}`,
      interfaces: [{ name: "eno1", mac: `02:77:00:00:0f:0${n}`, address: `10.77.0.${20 + n}`, primary: true }],
    });

  const field = page.getByRole("combobox", { name: "Find a machine, or anything else by its name" });
  const found = page.getByRole("listbox", { name: "What was found" });
  const rows = found.getByRole("option");
  const marked = found.getByRole("option", { selected: true });

  // The / key goes to it, from anywhere on the page.
  await page.goto("/groups");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Groups");
  await page.keyboard.press("/");
  await expect(field).toBeFocused();
  await page.keyboard.type("find");
  await expect(found.getByRole("group")).toHaveCount(5);
  await expect(found.getByRole("group", { name: "Machines" }).getByRole("option")).toHaveText(
    [...[1, 2, 3, 4, 5].map((n) => `finder${n} Nothing to boot yet, 10.77.0.2${n}`), "and 2 more"].map(
      (words) => new RegExp(words.replace(" ", "\\s*")),
    ),
  );
  await expect(marked).toContainText("finder1");

  // The last of them is far down, and in sight once the arrows are at it.
  for (let i = 0; i < 8; i++) await page.keyboard.press("ArrowDown");
  await expect(marked).toContainText("Find me");
  await page.keyboard.press("ArrowDown");
  await expect(marked).toContainText("find-disk");
  await expect(marked).toBeInViewport({ ratio: 0.95 });
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  await expect(marked).toContainText("10.77.0.0/24");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("/networks/finding-lab");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Finding lab");
  await expect(field).toHaveValue("");

  // However its MAC is written, and at once when Enter is quicker than the answer.
  await field.fill("0277.0000.0f03");
  await expect(rows).toHaveText(/finder3.*02:77:00:00:0f:03/);
  await field.fill("10.77.0.24");
  await expect(rows).toHaveText([/finder4.*10\.77\.0\.24/, /Finding lab/]);
  await field.fill("finder6");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL("/machines/finder6");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(/^finder6\s*Nothing yet$/);

  // An answer file and a snippet are found from where another one is written.
  await field.fill("debian-pre");
  await rows.first().click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("debian-preseed");
  await field.fill("find-d");
  await rows.first().click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("find-disk");

  // Nothing is nothing, and whoever goes on to something else is not in its way.
  await page.goto("/groups");
  await field.fill("fnider");
  await expect(page.getByText("Nothing is called “fnider”").last()).toBeVisible();
  await page.getByRole("heading", { level: 1 }).click();
  await expect(page.getByText("A machine is found by its name, its MAC or its address.")).toBeHidden();
  await field.fill("finders");
  await rows.first().click();
  await expect(page).toHaveURL("/groups/finders");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Finders");
});
