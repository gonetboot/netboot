// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { NewToken, Session, Token } from "@/features/your-account/api";
import { useToastsStore } from "@/stores/toasts";

// It is the middle of an afternoon, and stays it.
beforeEach(() => void vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 31), toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const LONG = "correct horse battery";
const day = (month: number, date: number, year = 2000): string => new Date(year, month - 1, date, 15).toISOString();

const session = (id: number, browser: string, address: string, last_seen_at: string, current = false): Session => ({
  id,
  browser: `Mozilla/5.0 (${browser}`,
  address,
  current,
  created_at: day(12, 1),
  last_seen_at,
  expires_at: day(1, 20, 2001),
});
const MAC = session(1, "Macintosh; rv:146.0) Gecko/20100101 Firefox/146.0", "10.20.0.90", day(12, 23), true);
const PHONE = session(2, "iPhone) Version/26.1 Mobile/15E148 Safari/604.1", "10.20.0.133", day(12, 22));
const DESK = session(3, "Windows NT 10.0) Chrome/143.0.0.0 Safari/537.36", "10.30.0.14", day(12, 17));

const token = (id: number, name: string, more: Partial<Token> = {}): Token => ({
  id,
  name,
  prefix: `nba_${id}Kq2`,
  role: "viewer",
  created_at: day(11, 1),
  expires_at: null,
  revoked_at: null,
  last_used_at: null,
  ...more,
});
const PIPELINE = token(1, "Provisioning pipeline", {
  role: "operator",
  last_used_at: new Date(2000, 11, 23, 14, 27).toISOString(),
  expires_at: day(3, 1, 2001),
});
const EXPORT = token(2, "Inventory export");
const OLD = token(4, "Old CI job", { revoked_at: day(11, 12), last_used_at: day(11, 11) });
const OVER = token(3, "A trial", { expires_at: day(12, 1) });

const open = (address: string, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn(),
    "GET /sessions": { items: [MAC, PHONE, DESK] },
    "GET /tokens": { items: [OLD, OVER, EXPORT, PIPELINE] },
    ...more,
  });

const rows = (page: Opened): string[] =>
  page.app.findAll(".nb-rows .nb-row-words").map((row) => row.text().replaceAll("\u00a0", " "));
const said = (): string[] => useToastsStore().items.map((one) => one.words);

describe("the profile", () => {
  it("says who they are, where they are signed in and what acts for them", async () => {
    const page = await open("/settings/account");
    expect(page.app.get(".nb-hero").text().replaceAll("\u00a0", " ")).toBe(
      "Alice MoreauAdmin alice, alice@example.net. Here since September 14.",
    );
    expect(rows(page)).toEqual([
      "A password kept here Changing it signs you out everywhere else",
      "3 places are signed in This browser, a phone and a computer",
      "2 tokens act for you Inventory export and Provisioning pipeline",
    ]);
    expect(page.app.findAll(".nb-steps .nb-disc-ok")).toHaveLength(6);
  });

  it("counts one as one", async () => {
    const page = await open("/settings/account", {
      "GET /sessions": { items: [MAC] },
      "GET /tokens": { items: [EXPORT] },
    });
    expect(rows(page).slice(1)).toEqual(["1 place is signed in This browser", "1 token acts for you Inventory export"]);
  });

  it("counts several of a kind together, and none in words", async () => {
    const page = await open("/settings/account", {
      "GET /sessions": { items: [MAC, DESK, { ...DESK, id: 4 }] },
      "GET /tokens": { items: [OLD] },
    });
    expect(rows(page).slice(1)).toEqual([
      "3 places are signed in This browser and 2 computers",
      "No token acts for you One lets a script use Netboot as you",
    ]);
  });

  it("is told what their role is not for, and changes no password that is kept elsewhere", async () => {
    const page = await open("/settings/account", {
      "GET /auth": signedIn({ username: "ben", full_name: "", email: "", role: "operator", source: "directory" }),
    });
    expect(page.app.get(".nb-hero").text().replaceAll("\u00a0", " ")).toBe("benOperator Here since September 14.");
    expect(rows(page)[0]).toBe("With your organisation It looks after your password, so it is not changed here");
    expect(page.app.findAll("button").map((one) => one.text())).not.toContain("Change password…");
    expect(page.app.findAll(".nb-steps .nb-step-todo").map((one) => one.text())).toEqual([
      "Change the settings (takes an admin)",
      "Say who can sign in (takes an admin)",
    ]);
  });

  it("still leads to the other pages when they cannot be counted", async () => {
    const no = refuse(500, "The database does not answer.");
    const page = await open("/settings/account", { "GET /sessions": no, "GET /tokens": no });
    expect(rows(page).slice(1)).toEqual([
      "Sessions The browsers you are signed in with",
      "API tokens One lets a script use Netboot as you",
    ]);
    expect(page.app.findAll("a.nb-row").map((one) => one.attributes("href"))).toEqual([
      "/settings/sessions",
      "/settings/tokens",
    ]);
  });

  it("goes without a word when they sign out on it", async () => {
    const page = await open("/settings/account", { "POST /auth/sign-out": undefined });
    await page.press("Sign out");
    expect(page.at()).toBe("/login");
    expect(said()).toEqual([]);
  });
});

describe("changing one's password", () => {
  async function change(answer: Answer): Promise<Opened> {
    const page = await open("/settings/account", { "POST /auth/password": answer });
    await page.press("Change password…");
    expect(document.activeElement).toBe(page.field("Current password"));
    await page.fill("Current password", "maple-harbor-lantern");
    await page.fill("New password", LONG);
    await page.fill("New password again", LONG);
    page.server.answers["GET /sessions"] = { items: [MAC] };
    await page.press("Change password");
    return page;
  }

  it("signs them out everywhere else, which the page shows", async () => {
    const page = await change(undefined);
    expect(page.server.asked).toHaveBeenCalledWith("POST /auth/password", {
      current: "maple-harbor-lantern",
      password: LONG,
    });
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(said()).toEqual(["Your password is changed."]);
    expect(rows(page)[1]).toBe("1 place is signed in This browser");
  });

  it("says beside the field that the current one is wrong, and over the form what else is", async () => {
    const wrong = refuse(422, "current: This is not your password.", {
      fields: { current: "This is not your password." },
    });
    const page = await change(wrong);
    expect(page.app.get("dialog .invalid-feedback").text()).toBe("This is not your password.");
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    page.server.answers["POST /auth/password"] = refuse(429, "Too many tries. Wait a minute, then try again.");
    await page.press("Change password");
    expect(page.app.get("dialog [role=alert]").text()).toBe("Too many tries. Wait a minute, then try again.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("asks for what is missing before it asks the server", async () => {
    const page = await open("/settings/account");
    await page.press("Change password…");
    page.field("New password").focus();
    await page.press("Change password");
    expect(document.activeElement).toBe(page.field("Current password"));
    await page.fill("Current password", "maple-harbor-lantern");
    await page.press("Change password");
    expect(document.activeElement).toBe(page.field("New password"));
    expect(page.server.asked).not.toHaveBeenCalledWith("POST /auth/password", expect.anything());
    await page.app.get("dialog .nb-close").trigger("click");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("the sessions", () => {
  it("say which browser, from where and since when, and which is this one", async () => {
    const page = await open("/settings/sessions");
    expect(rows(page)).toEqual([
      "Firefox on a MacThis one From 10.20.0.90, in use now",
      "Safari on an iPhone From 10.20.0.133, last used yesterday",
      "Chrome on Windows From 10.30.0.14, last used Dec 17",
    ]);
    expect(page.app.findAll(".nb-rows .btn").map((one) => one.text())).toEqual([
      "Sign out…Safari on an iPhone",
      "Sign out…Chrome on Windows",
    ]);
  });

  it("end one by one, once it has been asked", async () => {
    const page = await open("/settings/sessions", {
      "DELETE /sessions/3": refuse(500, "The database does not answer."),
    });
    await page.press("Sign out…Chrome on Windows");
    expect(page.app.get("dialog h2").text()).toBe("Sign Chrome on Windows out?");
    expect(page.app.get("dialog p").text().replaceAll("\u00a0", " ")).toBe(
      "It was last used on December 17, from 10.30.0.14.",
    );
    await page.press("Sign it out");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(document.activeElement?.textContent.trim(), "the keyboard is where it was").toBe(
      "Sign out…Chrome on Windows",
    );
    await page.press("Sign out…Chrome on Windows");
    expect(page.app.find("dialog [role=alert]").exists()).toBe(false);
    page.server.answers["DELETE /sessions/3"] = undefined;
    page.server.answers["GET /sessions"] = { items: [MAC, PHONE] };
    await page.press("Sign it out");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(rows(page)).toHaveLength(2);
    expect(said()).toEqual(["Chrome on Windows is signed out."]);
    expect(document.activeElement?.id, "its button is gone").toBe("main");
  });

  it("end all at once but this one", async () => {
    const page = await open("/settings/sessions", { "DELETE /sessions": refuse(500, "The database does not answer.") });
    await page.press("Sign out everywhere else");
    expect(useToastsStore().items[0]).toMatchObject({
      words: "Signing them out did not work.",
      more: "The database does not answer.",
    });
    page.server.answers["DELETE /sessions"] = undefined;
    page.server.answers["GET /sessions"] = { items: [MAC] };
    await page.press("Sign out everywhere else");
    expect(said().at(-1)).toBe("Every other place is signed out.");
    expect(rows(page)).toHaveLength(1);
    expect(page.app.text()).not.toContain("Sign out everywhere else");
    expect(page.app.text()).not.toContain("One you do not know?");
    expect(document.activeElement?.id, "the button is gone").toBe("main");
  });

  it("lead to another password for whoever finds one they do not know", async () => {
    const page = await open("/settings/sessions", { "POST /auth/password": undefined });
    await page.press("change your password");
    await page.fill("Current password", "maple-harbor-lantern");
    await page.fill("New password", LONG);
    await page.fill("New password again", LONG);
    page.server.answers["GET /sessions"] = { items: [MAC] };
    await page.press("Change password");
    expect(rows(page)).toHaveLength(1);
  });

  it("lead to no other password where that is not kept here", async () => {
    const page = await open("/settings/sessions", { "GET /auth": signedIn({ source: "oidc" }) });
    expect(rows(page)).toHaveLength(3);
    expect(page.app.text()).not.toContain("One you do not know?");
  });
});

describe("the API tokens", () => {
  it("stand with those that work first, and say until when they do or since when not", async () => {
    const page = await open("/settings/tokens");
    expect(rows(page)).toEqual([
      "Inventory exportViewernba_2Kq2…, never used, until it is revoked",
      "Provisioning pipelineOperatornba_1Kq2…, last used 4 min ago, until Mar 1, 2001",
      "Old CI jobRevoked Nov 12nba_4Kq2…, last used Nov 11",
      "A trialEnded Dec 1nba_3Kq2…, never used",
    ]);
    expect(page.app.findAll(".nb-rows .btn")).toHaveLength(2);
  });

  it("are revoked once it has been asked", async () => {
    const page = await open("/settings/tokens", { "DELETE /tokens/1": refuse(500, "The database does not answer.") });
    await page.press("Revoke…Inventory export");
    expect(page.app.get("dialog p").text()).toBe("Nothing has used it so far.");
    await page.press("Cancel");
    await page.press("Revoke…Provisioning pipeline");
    expect(page.app.get("dialog h2").text()).toBe("Revoke Provisioning pipeline?");
    expect(page.app.get("dialog p").text()).toBe("It was last used 4 minutes ago, so something may still be using it.");
    await page.press("Revoke");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    page.server.answers["DELETE /tokens/1"] = undefined;
    page.server.answers["GET /tokens"] = { items: [EXPORT, { ...PIPELINE, revoked_at: new Date().toISOString() }] };
    await page.press("Revoke");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(rows(page)[1]).toBe("Provisioning pipelineRevoked Dec 23nba_1Kq2…, last used 4 min ago");
    expect(said()).toEqual(["Provisioning pipeline is revoked."]);
    expect(document.activeElement?.id, "its button is gone").toBe("main");
  });
});

describe("making a token", () => {
  const made = (body: unknown): object => ({ ...token(9, (body as NewToken).name.trim()), token: "nba_9Kq2secret" });
  const until = (page: Opened, option: string): Promise<void> =>
    page.app
      .findAll("option")
      .find((one) => one.text().startsWith(option))!
      .setValue();

  it("shows what it will be, and then the token, this once", async () => {
    const page = await open("/settings/tokens", { "GET /tokens": { items: [] }, "POST /tokens": made });
    expect(page.app.get(".nb-empty h2").text()).toBe("No tokens yet");
    await page.app.get(".nb-empty button").trigger("click");
    expect(document.activeElement).toBe(page.field("What will use it"));
    expect(page.app.get(".nb-look").text()).toBe("A new tokenLooks at everything, and changes nothing.");
    await page.fill("What will use it", "Rack labels ");
    await page.app.get("input[value=operator]").setValue();
    expect(page.app.get(".nb-look").text()).toBe("Rack labels Machines, groups, networks and what they boot.");
    page.server.answers["GET /tokens"] = { items: [token(9, "Rack labels")] };
    await page.press("Make it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /tokens", {
      name: "Rack labels ",
      role: "operator",
      expires_at: new Date(2001, 11, 23, 23, 59, 59).toISOString(),
    });
    expect(page.app.get("dialog h2").text()).toBe("Rack labels has its token");
    expect(page.field("The token").value).toBe("nba_9Kq2secret");
    expect(page.app.get("dialog .nb-code").text()).toBe(
      `curl -H "Authorization: Bearer nba_9Kq2secret" ${location.origin}/api/v1/auth/me`,
    );
    expect(rows(page)).toHaveLength(1);
    await page.app.get("dialog").trigger("cancel");
    expect(page.app.find("dialog").exists(), "it is not lost to a press of Escape").toBe(true);
    await page.press("I have copied it");
    expect(page.app.html()).not.toContain("nba_9Kq2secret");
  });

  it("is for as long as they say", async () => {
    const page = await open("/settings/tokens", { "POST /tokens": made });
    const sent = async (): Promise<string | null> => {
      await page.press("Make it");
      const [, body] = page.server.asked.mock.calls.findLast(([request]) => request === "POST /tokens")!;
      await page.press("I have copied it");
      return (body as NewToken).expires_at;
    };
    await page.press("Make a token");
    await until(page, "For 30 days");
    expect(await sent()).toBe(new Date(2001, 0, 22, 23, 59, 59).toISOString());
    await page.press("Make a token");
    await until(page, "Until it is revoked");
    expect(await sent()).toBeNull();
    await page.press("Make a token");
    await until(page, "To a day I choose");
    const button = page.app.get("dialog button[type=submit]");
    expect(button.attributes("disabled")).toBeDefined();
    expect(page.field("Its last day").min).toBe("2000-12-23");
    await page.fill("Its last day", "2001-02-05");
    expect(button.attributes("disabled")).toBeUndefined();
    expect(await sent()).toBe(new Date(2001, 1, 5, 23, 59, 59).toISOString());
  });

  it.each([
    ["viewer", ["Viewer Looks at everything, and changes nothing"]],
    ["operator", ["Viewer Looks", "Operator Machines"]],
    ["admin", ["Viewer Looks", "Operator Machines", "Admin Everything, with the settings, but not who can sign in"]],
  ] as const)("is for no more than %s may do", async (role, names) => {
    const page = await open("/settings/tokens", { "GET /auth": signedIn({ role }) });
    await page.press("Make a token");
    const cards = page.app
      .findAll(".nb-choice span")
      .map((one) => [...one.element.childNodes].map((n) => n.textContent!.trim()).join(" "));
    expect(cards).toEqual(names.map((name) => expect.stringContaining(name)));
  });

  it("says what the server has against it beside the field, or over the form", async () => {
    const page = await open("/settings/tokens", {
      "POST /tokens": refuse(422, "name: Say what will use it, so that you know it again.", {
        fields: {
          name: "Say what will use it, so that you know it again.",
          expires_at: "This has to be in the future.",
        },
      }),
    });
    const wrong = (): string[] => page.app.findAll("dialog .invalid-feedback").map((one) => one.text());
    await page.press("Make a token");
    await page.press("Make it");
    expect(wrong()).toEqual(["Say what will use it, so that you know it again.", "This has to be in the future."]);
    await until(page, "To a day I choose");
    expect(wrong()).toEqual(["Say what will use it, so that you know it again.", "This has to be in the future."]);
    expect(page.field("Its last day").getAttribute("aria-invalid")).toBe("true");
    await page.fill("Its last day", "2001-02-05");
    page.server.answers["POST /tokens"] = refuse(500, "The database does not answer.");
    await page.press("Make it");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});
