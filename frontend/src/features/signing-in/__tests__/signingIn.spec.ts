// SPDX-License-Identifier: Apache-2.0

import { describe, expect, it } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { ALICE, NOBODY, refuse, signedIn } from "@/__tests__/server";
import { NOT_REACHED } from "@/api/http";

const LONG = "correct horse battery";
const HEALTH = { "GET /health": { status: "ok", version: "1.2.3" } };

describe("signing in", () => {
  it("begins at the name, and goes on to the page that was asked for", async () => {
    const page = await openApp("/no/such/page", { ...HEALTH, "GET /auth": NOBODY, "POST /auth/sign-in": ALICE });
    expect(page.app.get("h1").text()).toBe("Sign in to Netboot");
    expect(page.app.get(".nb-door-foot").text()).toBe("Netboot 1.2.3");
    expect(document.activeElement).toBe(page.field("Username"));
    await page.fill("Username", "alice");
    await page.fill("Password", LONG);
    page.field("Stay signed in").click();
    await page.press("Sign in");
    expect(page.server.asked).toHaveBeenLastCalledWith("POST /auth/sign-in", {
      username: "alice",
      password: LONG,
      remember: true,
    });
    expect(page.at()).toBe("/no/such/page");
  });

  it("wants both, and goes to the one that is missing", async () => {
    const page = await openApp("/login", { ...HEALTH, "GET /auth": NOBODY });
    page.field("Password").focus();
    await page.press("Sign in");
    expect(document.activeElement).toBe(page.field("Username"));
    await page.fill("Username", "alice");
    await page.press("Sign in");
    expect(document.activeElement).toBe(page.field("Password"));
    expect(page.server.asked).not.toHaveBeenCalledWith("POST /auth/sign-in", expect.anything());
  });

  it("says that a password is wrong, and has it written again", async () => {
    const words = "That name and that password don’t go together.";
    const page = await openApp("/login", { ...HEALTH, "GET /auth": NOBODY, "POST /auth/sign-in": refuse(401, words) });
    await page.fill("Username", "alice");
    await page.fill("Password", "a guess at it");
    await page.press("Sign in");
    expect(page.app.get("[role=alert]").text()).toBe(words);
    expect(page.app.get("[role=alert]").classes()).toContain("alert-danger");
    expect([page.field("Username").value, page.field("Password").value]).toEqual(["alice", ""]);
    expect(document.activeElement).toBe(page.field("Password"));
  });

  it("says what else is in the way, which is no fault of the password", async () => {
    const words = "Too many tries. Wait a minute, then try again.";
    const page = await openApp("/login", { ...HEALTH, "GET /auth": NOBODY, "POST /auth/sign-in": refuse(429, words) });
    await page.fill("Username", "alice");
    await page.fill("Password", LONG);
    await page.press("Sign in");
    expect(page.app.get("[role=alert]").text()).toBe(words);
    expect(page.app.get("[role=alert]").classes()).toContain("alert-warning");
    expect(page.field("Password").value).toBe(LONG);
  });
});

describe("signing in at a provider", () => {
  const WAYS = [
    { kind: "oidc", name: "Sign in with Example ID" },
    { kind: "saml", name: "SAML" },
  ];
  const links = (page: Opened): [string, string | undefined][] =>
    page.app.findAll(".card a").map((one) => [one.text(), one.attributes("href")]);

  it("has a button for each, which leads back to the page that was asked for", async () => {
    const page = await openApp("/machines?q=web 07&up=1#3", { ...HEALTH, "GET /auth": { ...NOBODY, ways: WAYS } });
    const back = "next=%2Fmachines%3Fq%3Dweb%252007%26up%3D1%233";
    expect(links(page)).toEqual([
      ["Sign in with Example ID", `/api/v1/sso/oidc/sign-in?${back}`],
      ["SAML", `/api/v1/sso/saml/sign-in?${back}`],
    ]);
    page.field("Stay signed in").click();
    await settled();
    expect(links(page)[0]![1]).toBe(`/api/v1/sso/oidc/sign-in?${back}&remember=true`);
  });

  it("has none where there is no provider, and no word between it and the form", async () => {
    const page = await openApp("/login", { ...HEALTH, "GET /auth": NOBODY });
    expect(links(page)).toEqual([]);
    expect(page.app.find(".nb-or").exists()).toBe(false);
  });

  it("goes to no address of somebody else’s that a link to it has asked for", async () => {
    for (const next of [
      "https://elsewhere.example/",
      "//elsewhere.example",
      "/\\elsewhere.example",
      "javascript:alert(1)",
    ]) {
      const page = await openApp(`/login?next=${encodeURIComponent(next)}`, {
        ...HEALTH,
        "GET /auth": { ...NOBODY, ways: WAYS },
      });
      expect(links(page)[0]![1]).toBe("/api/v1/sso/oidc/sign-in");
      page.app.unmount();
    }
  });

  it("says why somebody is back from there, until they try something else", async () => {
    const why = "Your account is not in a group that can use Netboot. Ask whoever looks after it.";
    const page = await openApp("/login", {
      ...HEALTH,
      "GET /auth": { ...NOBODY, ways: WAYS, refused: { code: "forbidden", message: why } },
      "POST /auth/sign-in": refuse(401, "That name and that password don’t go together."),
    });
    expect(page.app.get("[role=alert]").text()).toBe(why);
    expect(page.app.get("[role=alert]").classes()).toContain("alert-warning");
    await page.fill("Username", "alice");
    await page.fill("Password", "a guess at it");
    await page.press("Sign in");
    expect(page.app.findAll("[role=alert]").map((one) => one.text())).toEqual([
      "That name and that password don’t go together.",
    ]);
  });
});

describe("setting up", () => {
  const OPEN = { ...NOBODY, setup: { needed: true, open: true } };
  const CLOSED = { ...NOBODY, setup: { needed: true, open: false } };

  it("makes the first account, and has them in", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": OPEN, "POST /auth/setup": ALICE });
    expect(page.app.get("h1").text()).toBe("Set up Netboot");
    await page.press("Make the account");
    expect(document.activeElement).toBe(page.field("Username"));
    await page.fill("Username", "alice");
    await page.fill("Password", LONG);
    await page.fill("Password again", LONG);
    await page.press("Make the account");
    expect(page.server.asked).toHaveBeenCalledWith("POST /auth/setup", { username: "alice", password: LONG });
    expect(page.at()).toBe("/");
    expect(page.app.get("h1").text()).toMatch(/^Good .*, alice$/);
  });

  it("says what is wrong with a password once they have gone on from it, and not before", async () => {
    const page = await openApp("/setup", { ...HEALTH, "GET /auth": OPEN });
    const button = page.app.get("button[type=submit]");
    const said = (): string[] => page.app.findAll(".invalid-feedback").map((one) => one.text());
    page.field("Password").focus();
    page.field("Password").blur();
    expect(said()).toEqual([]);
    await page.fill("Password", "netboot12");
    expect(said()).toEqual(["It has 9 characters, and needs at least 12."]);
    await page.fill("Password again", "netboot13");
    expect(said()).toEqual(["It has 9 characters, and needs at least 12.", "The two are not the same."]);
    expect(button.attributes("disabled")).toBeDefined();
    await page.fill("Password", LONG);
    await page.fill("Password again", LONG);
    expect(said()).toEqual([]);
    expect(button.attributes("disabled")).toBeUndefined();
  });

  it("goes to what is missing when it is to be saved all the same", async () => {
    for (const [password, missing, why] of [
      ["", "Password", "It has 0 characters, and needs at least 12."],
      [LONG, "Password again", "The two are not the same."],
    ] as const) {
      const page = await openApp("/setup", { ...HEALTH, "GET /auth": OPEN });
      await page.fill("Username", "alice");
      await page.fill("Password", password);
      await page.press("Make the account");
      expect(document.activeElement).toBe(page.field(missing));
      expect(page.app.get(".invalid-feedback").text()).toBe(why);
      expect(page.server.asked).not.toHaveBeenCalledWith("POST /auth/setup", expect.anything());
      page.app.unmount();
    }
  });

  it("says what the server has against it beside the field, or over the form", async () => {
    const taken = refuse(422, "username: It can’t have a space.", { fields: { username: "It can’t have a space." } });
    const page = await openApp("/setup", { ...HEALTH, "GET /auth": OPEN, "POST /auth/setup": taken });
    await page.fill("Username", "al ice");
    await page.fill("Password", LONG);
    await page.fill("Password again", LONG);
    await page.press("Make the account");
    expect(page.app.findAll(".invalid-feedback").map((one) => one.text())).toEqual(["It can’t have a space."]);
    expect(page.field("Username").getAttribute("aria-invalid")).toBe("true");
    expect(page.app.find("[role=alert]").exists()).toBe(false);
    page.server.answers["POST /auth/setup"] = refuse(404, "Netboot is set up already. Sign in instead.");
    await page.press("Make the account");
    expect(page.app.get("[role=alert]").text()).toBe("Netboot is set up already. Sign in instead.");
  });

  it("says how to open it again once it has closed, and looks whether it is", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": CLOSED });
    expect(page.app.get("h1").text()).toBe("Setup has closed");
    await page.press("I started it again");
    expect(page.app.get("[role=alert]").text()).toContain("It is still closed.");
    page.server.answers["GET /auth"] = OPEN;
    await page.press("I started it again");
    expect(page.app.get("h1").text()).toBe("Set up Netboot");
    expect(document.activeElement).toBe(page.field("Username"));
  });

  it("is over when somebody else has made the account in the meantime", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": CLOSED });
    page.server.answers["GET /auth"] = NOBODY;
    await page.press("I started it again");
    expect(page.at()).toBe("/login");
  });
});

describe("a password of one's own", () => {
  const FRANK = { username: "frank", must_change_password: true };

  it("is chosen before anything else, and leads to where they were going", async () => {
    const page = await openApp("/no/such/page", { "GET /auth": signedIn(FRANK), "POST /auth/password": undefined });
    expect(page.app.get("h1").text()).toBe("Choose your password");
    expect(page.app.get(".nb-door-foot").text()).toBe("Signed in as frank");
    await page.press("Save and go on");
    expect(document.activeElement).toBe(page.field("The password you were given"));
    await page.fill("The password you were given", "maple-harbor-lantern");
    await page.fill("New password", LONG);
    await page.press("Save and go on");
    expect(document.activeElement).toBe(page.field("New password again"));
    await page.fill("New password again", LONG);
    await page.press("Save and go on");
    expect(page.server.asked).toHaveBeenCalledWith("POST /auth/password", {
      current: "maple-harbor-lantern",
      password: LONG,
    });
    expect(page.at()).toBe("/no/such/page");
  });

  it("says what is wrong with either, and can be tried again", async () => {
    const page = await openApp("/", {
      "GET /auth": signedIn(FRANK),
      "POST /auth/password": refuse(422, "two things", {
        fields: { current: "This is not your password.", password: "This is the password you have now." },
      }),
    });
    await page.fill("The password you were given", LONG);
    await page.fill("New password", LONG);
    await page.fill("New password again", LONG);
    await page.press("Save and go on");
    expect(page.app.findAll(".invalid-feedback").map((one) => one.text())).toEqual([
      "This is not your password.",
      "This is the password you have now.",
    ]);
    expect(page.app.get("button[type=submit]").attributes("disabled")).toBeUndefined();
  });

  it("can be put off by signing out", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": signedIn(FRANK), "POST /auth/sign-out": undefined });
    await page.press("Sign out");
    expect(page.at()).toBe("/login");
  });
});

describe("signing out", () => {
  it("shows the buttons that there are by now", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": signedIn(), "POST /auth/sign-out": undefined });
    page.server.answers["GET /auth"] = { ...NOBODY, ways: [{ kind: "oidc", name: "Single sign-on" }] };
    await page.press("Sign out");
    expect(page.app.get(".card a").text()).toBe("Single sign-on");
  });

  it("is in the menu under one's name, and leads to the door", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": signedIn(), "POST /auth/sign-out": undefined });
    expect(page.app.get(".nb-side .dropdown-header").text()).toBe("Signed in as alice, an admin");
    await page.press("Sign out");
    expect(page.at()).toBe("/login");
    expect(page.app.find(".nb-side").exists()).toBe(false);
  });

  it("is said to have failed when it has, by whoever is about to leave", async () => {
    const page = await openApp("/", { ...HEALTH, "GET /auth": signedIn() });
    await page.press("Sign out");
    expect(page.app.get(".toast").text()).toContain("You are still signed in.");
    expect(page.app.get(".toast small").text()).toBe(NOT_REACHED);
    expect(page.at()).toBe("/");
  });

  it("is behind More on a phone, with who they are", async () => {
    const page = await openApp("/", {
      ...HEALTH,
      "GET /auth": signedIn({ role: "viewer", full_name: "" }),
      "POST /auth/sign-out": undefined,
    });
    await page.press("More");
    expect(page.app.get("dialog .nb-row").text()).toMatch(/^alice\s*a viewer$/);
    const buttons = page.app.findAll("dialog button");
    await buttons.find((one) => one.text() === "Sign out")!.trigger("click");
    await page.router.isReady();
    expect(page.server.asked).toHaveBeenCalledWith("POST /auth/sign-out");
  });
});
