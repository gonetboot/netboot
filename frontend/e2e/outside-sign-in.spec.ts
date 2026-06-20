// SPDX-License-Identifier: Apache-2.0

import type { Browser, Locator, Page } from "@playwright/test";

import { readCompany } from "./company";
import { expect, NOBODY, test } from "./test";

// Each way to sign in is set up by one test, and each of the people from outside comes in only one of them. The providers
// are at localhost, which is another site to a browser than the 127.0.0.1 of the server.

// visitor is somebody at another computer, where nobody is signed in, and what their browser has complained about. Safari
// says that a page which nobody else can open a window to could also have memory that threads share. Nothing here wants it.
async function visitor(browser: Browser): Promise<{ page: Page; problems: string[] }> {
  const page = await (await browser.newContext({ storageState: NOBODY })).newPage();
  const problems: string[] = [];
  page.on("console", (message) => {
    const said = message.text();
    if (said.startsWith("This document is not cross-origin isolated")) return;
    if (["error", "warning"].includes(message.type())) problems.push(said);
  });
  page.on("pageerror", (error) => problems.push(String(error)));
  return { page, problems };
}

// whoIs is as whom a browser is signed in, as the server has it.
async function whoIs(page: Page): Promise<unknown> {
  const answer = await page.request.get(new URL("/api/v1/auth", page.url()).href);
  return ((await answer.json()) as { me: unknown }).me;
}

// give fills in which group gets which role, from the lines that the server keeps that as.
async function give(page: Page, label: string, lines: string): Promise<void> {
  for (const [i, line] of lines.split("\n").entries()) {
    if (i) await page.getByRole("button", { name: "Add a group" }).click();
    const cut = line.lastIndexOf("=");
    await page.getByLabel(label, { exact: true }).nth(i).fill(line.slice(0, cut));
    await page
      .getByLabel("What they are")
      .nth(i)
      .selectOption(line.slice(cut + 1));
  }
}

const trial = (page: Page): Locator => page.locator(".card", { hasText: "Try it" }).getByRole("status");
const heading = (page: Page): Locator => page.getByRole("heading", { level: 1 });

test("people sign in with the password of their directory", async ({ page, browser, browserName, tab }) => {
  const { directory } = readCompany(browserName);
  await page.goto("/settings/account");
  await page.getByRole("link", { name: "Sign-in" }).click();
  await page.getByRole("link", { name: "LDAP or Active Directory" }).click();
  await expect(page).toHaveTitle("LDAP or Active Directory · Netboot");
  await page.getByRole("button", { name: "Set it up" }).click();
  await page.keyboard.press(tab);
  await expect(page.getByRole("link", { name: "Sign-in" }).last(), "the keyboard begins at the top").toBeFocused();
  await page.getByLabel("Address", { exact: true }).fill(directory.directory_url!);
  await expect(page.getByText("Passwords would cross the network unencrypted.")).toBeVisible();
  await page.getByLabel("Where to look for people").fill(directory.directory_base_dn!);
  await page.getByLabel("Bind account").fill(directory.directory_bind_dn!);
  await page.getByLabel("Its password").fill(directory.directory_bind_password!);
  await give(page, "The group’s distinguished name", directory.directory_group_roles!);

  // It is tried before it is saved, with somebody's password.
  await page.getByLabel("Somebody’s name").fill("farah");
  await page.getByLabel("Their password").fill("not that one");
  await page.keyboard.press("Enter");
  await expect(trial(page)).toHaveText("Everything else is right. Type their password again.");
  await page.getByLabel("Their password").fill("correct horse battery");
  await page.keyboard.press("Enter");
  await expect(trial(page)).toHaveText("farah would sign in as an operator.");
  const farah = await visitor(browser);
  const signIn = async (at: Page, username: string, password: string): Promise<void> => {
    await at.getByLabel("Username").fill(username);
    await at.getByLabel("Password").fill(password);
    await at.keyboard.press("Enter");
  };
  await farah.page.goto("/settings/account");
  await signIn(farah.page, "farah", "correct horse battery");
  await expect(farah.page.getByRole("alert"), "a trial lets nobody in").toHaveText(
    "That name and that password don’t go together.",
  );

  await page.getByRole("button", { name: "Save" }).click();
  await expect(heading(page)).toContainText("Working");
  await expect(page.getByLabel("Its password")).toHaveValue("");
  await expect(page.getByLabel("Its password")).toHaveAttribute("placeholder", "Saved. Leave it empty to keep it");
  await signIn(farah.page, "farah", "correct horse battery");
  await expect(farah.page).toHaveURL("/settings/account");
  await expect(farah.page.getByRole("main")).toContainText("Farah Nasser");
  await expect(farah.page.getByRole("button", { name: "Change password…" })).toHaveCount(0);
  expect(await whoIs(farah.page)).toMatchObject({ username: "farah", role: "operator", source: "directory" });

  const gustav = await visitor(browser);
  await gustav.page.goto("/login");
  await signIn(gustav.page, "gustav", "correct horse battery");
  await expect(gustav.page.getByRole("alert")).toHaveText(
    "Your account is not in a group that can use Netboot. Ask whoever looks after it.",
  );
  expect(await whoIs(gustav.page)).toBeNull();

  // Somebody else is added before they come.
  await page.getByRole("link", { name: "Users" }).click();
  await page.getByRole("button", { name: "Add user" }).click();
  const window = page.getByRole("dialog");
  await window.getByLabel("Username").fill("kwame");
  await window.getByLabel("Password kept").selectOption("In the directory");
  await expect(window.getByLabel("First password")).toHaveCount(0);
  await window.getByRole("button", { name: "Add user" }).click();
  await expect(page.getByText("kwame is added.")).toBeVisible();
  await page.getByRole("link", { name: "kwame" }).click();
  await expect(heading(page)).toHaveText("kwameOperator");
  await expect(page.getByRole("main")).toContainText("The directory");
  await expect(page.getByLabel("Full name")).toHaveValue("Kwame Mensah");
});

test("people sign in at their provider, and come back to where they were", async ({
  page,
  browser,
  browserName,
  tab,
}) => {
  const { oidc } = readCompany(browserName);
  const button = (at: Page): Locator => at.getByRole("link", { name: oidc.oidc_name });
  await page.goto("/settings/sign-in/oidc");
  await page.getByRole("button", { name: "Set it up" }).click();
  await page.getByLabel("Issuer").fill("http://localhost:1");
  await page.getByLabel("Client ID").fill(oidc.oidc_client_id!);
  await page.getByLabel("Client secret").fill(oidc.oidc_client_secret!);
  await page.getByLabel("What the button says").fill(oidc.oidc_name!);
  await give(page, "Group", oidc.oidc_group_roles!);
  await page.getByRole("button", { name: "Try it" }).click();
  await expect(page.locator(".nb-steps")).toContainText("localhost:1 does not answer");
  await page.getByLabel("Issuer").fill(oidc.oidc_issuer!);
  await expect(trial(page)).toHaveText("Something on this page has changed since. Try it again.");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(trial(page)).toContainText("People would be sent there, and come back signed in.");
  const hana = await visitor(browser);
  await hana.page.goto("/login");
  await expect(hana.page.getByRole("button", { name: "Sign in" })).toBeVisible();
  await expect(button(hana.page), "a trial changes nothing").toHaveCount(0);
  await page.getByRole("button", { name: "Save" }).click();
  await expect(heading(page)).toContainText("Working");

  // With the keyboard alone, and to stay.
  await hana.page.goto("/settings/logs?level=warn");
  await expect(hana.page).toHaveURL("/login?next=/settings/logs?level=warn");
  await hana.page.getByLabel("Stay signed in").check();
  await hana.page.keyboard.press(tab);
  await hana.page.keyboard.press(tab);
  await expect(button(hana.page)).toBeFocused();
  await hana.page.keyboard.press("Enter");
  await expect(hana.page).toHaveTitle("Example ID");
  expect(new URL(hana.page.url()).hostname).toBe("localhost");
  await hana.page.getByRole("link", { name: "Hana Sato" }).click();
  await expect(hana.page).toHaveURL("/settings/logs?level=warn");
  await expect(heading(hana.page)).toHaveText("Logs");
  expect(await whoIs(hana.page)).toMatchObject({ username: "hana", role: "admin", source: "oidc" });
  const session = (await hana.page.context().cookies()).find(({ name }) => name === "netboot_session");
  expect(session).toMatchObject({ httpOnly: true, sameSite: "Strict" });
  expect(session!.expires, "it outlasts the browser").toBeGreaterThan(Date.now() / 1000 + 86400);
  expect(hana.problems).toEqual([]);

  // Whoever may not come in is told why, once.
  const gustav = await visitor(browser);
  await gustav.page.setViewportSize({ width: 390, height: 780 });
  await gustav.page.goto("/machines");
  await button(gustav.page).click();
  await gustav.page.getByRole("link", { name: "Gustav Lind" }).click();
  await expect(gustav.page).toHaveURL(
    ({ pathname, searchParams }) => pathname === "/login" && searchParams.get("next") === "/machines",
  );
  const said = gustav.page.getByRole("alert");
  await expect(said).toHaveText("Your account is not in a group that can use Netboot. Ask whoever looks after it.");
  expect(await gustav.page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  expect(await whoIs(gustav.page)).toBeNull();
  await gustav.page.reload();
  await expect(button(gustav.page)).toBeVisible();
  await expect(said).toHaveCount(0);
  expect(gustav.problems).toEqual([]);

  // Whoever knows this server by another name than the provider does comes in all the same, at the name it knows.
  const elsewhere = new URL("/login?next=/settings/users", page.url());
  elsewhere.hostname = "localhost";
  await hana.page.context().clearCookies();
  await hana.page.goto(elsewhere.href);
  await button(hana.page).click();
  await hana.page.getByRole("link", { name: "Hana Sato" }).click();
  await expect(hana.page).toHaveURL(new URL("/settings/users", page.url()).href);
  await expect(hana.page.getByRole("main")).toContainText("People who come from OpenID Connect");
});

test("people sign in at an identity provider that speaks SAML", async ({ page, browser, browserName }) => {
  const { saml } = readCompany(browserName);
  const button = (at: Page): Locator => at.getByRole("link", { name: saml.saml_name });
  await page.goto("/settings/sign-in/saml");
  await page.getByRole("button", { name: "Set it up" }).click();
  await expect(page.getByLabel("Single sign-on URL")).toHaveValue(
    new URL("/api/v1/sso/saml/callback", page.url()).href,
  );
  const downloaded = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download it as a file" }).click();
  expect((await downloaded).suggestedFilename()).toBe("netboot-metadata.xml");
  await page.getByLabel("Metadata address").fill(saml.saml_metadata_url!);
  await page.getByLabel("What the button says").fill(saml.saml_name!);
  await give(page, "Group", saml.saml_group_roles!);
  await page.getByRole("button", { name: "Try it" }).click();
  await expect(trial(page)).toContainText("come back signed in.");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(heading(page)).toContainText("Working");

  // They come back by a form that another site sends, so the browser brings no cookie of theirs with it.
  const imani = await visitor(browser);
  await imani.page.goto("/settings/account");
  await button(imani.page).click();
  await expect(imani.page).toHaveTitle("Example ID");
  await imani.page.getByRole("link", { name: "Imani Okoro" }).click();
  await expect(imani.page).toHaveURL("/settings/account");
  await expect(imani.page.getByRole("main")).toContainText("Imani Okoro");
  expect(await whoIs(imani.page)).toMatchObject({ username: "imani", role: "operator", source: "saml" });
  expect(imani.problems).toEqual([]);

  // Somebody there has the name of an account that is kept here, and does not get it.
  const alice = await visitor(browser);
  await alice.page.goto("/login");
  await button(alice.page).click();
  await alice.page.getByRole("link", { name: "Alice Lindqvist" }).click();
  await expect(alice.page.getByRole("alert")).toHaveText(
    "Somebody else is called alice here. Ask whoever looks after Netboot.",
  );
  expect(await whoIs(alice.page)).toBeNull();

  // Another key is made, of which the provider knows once it has asked.
  const made = page.locator(".card", { hasText: "This server’s certificate" }).locator("code");
  const old = await made.getAttribute("title");
  await page.getByRole("button", { name: "Make a new key…" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Make a new one" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(made).not.toHaveAttribute("title", old!);
  await imani.page.context().clearCookies();
  await imani.page.goto("/login");
  await button(imani.page).click();
  await imani.page.getByRole("link", { name: "Imani Okoro" }).click();
  await expect(heading(imani.page)).toHaveText(/^(Welcome|Good .*), imani$/);

  await page.getByRole("link", { name: "Sign-in" }).first().click();
  await expect(page.getByRole("link", { name: /^SAML/ })).toContainText("Working");
  await expect(page.getByRole("link", { name: /^SAML/ })).toContainText("imani uses it.");
});
