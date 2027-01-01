// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { ALICE, refuse, signedIn, type Answer } from "@/__tests__/server";
import type { NewUser, User } from "@/features/users/api";
import type { Source } from "@/content/sources";
import { useSessionStore } from "@/stores/session";
import { useToastsStore } from "@/stores/toasts";

// It is the middle of an afternoon, and stays it.
beforeEach(() => void vi.useFakeTimers({ now: new Date(2000, 11, 23, 14, 31), toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const at = (month: number, date: number, hour = 13, minute = 31): string =>
  new Date(2000, month - 1, date, hour, minute).toISOString();
const user = (id: number, username: string, more: Partial<User> = {}): User => ({
  id,
  username,
  full_name: "",
  email: `${username}@example.net`,
  role: "operator",
  source: "local",
  disabled: false,
  locked_until: null,
  locked_from: "",
  must_change_password: false,
  last_sign_in_at: at(12, 23),
  created_at: at(9, 20),
  ...more,
});
const SELF = user(1, "alice", { full_name: "Alice Moreau", role: "admin" });
const BEN = user(2, "ben", { full_name: "Ben Okafor" });
const DMITRI = user(4, "dmitri", { role: "viewer", last_sign_in_at: at(12, 2), locked_until: at(12, 23, 14, 47) });
const ERIN = user(5, "erin", { disabled: true, last_sign_in_at: null, email: "" });
const CARLA = user(3, "carla", { source: "directory", locked_until: at(12, 23, 14, 47) });

const list = (...items: User[]): object => ({ items, total: items.length });
const ways = (...on: Source[]): object => ({
  ways: ["oidc", "directory", "saml"].map((kind) => ({ kind, on: on.includes(kind as Source) })),
});
const ALL = "GET /users?limit=500&offset=0";
const open = (address: string, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp(address, {
    "GET /auth": signedIn(),
    "GET /settings/sign-in": ways(),
    [ALL]: list(SELF, BEN, CARLA, DMITRI, ERIN),
    "GET /users/1": SELF,
    "GET /users/2": BEN,
    "GET /users/3": CARLA,
    "GET /users/4": DMITRI,
    "GET /users/5": ERIN,
    ...more,
  });
const said = (): string[] => useToastsStore().items.map((one) => one.words);
const plain = (words: string): string => words.replace(/\s+/g, " ").trim();
const note = (page: Opened): string => plain(page.app.get("main .alert p").text()).replace("14:47", "2:47 PM");
const bar = (page: Opened): string => (page.app.find(".nb-save").exists() ? page.app.get(".nb-save p").text() : "");

describe("the users", () => {
  it("say who can sign in, what they can do, when they last did, and who cannot", async () => {
    const page = await open("/settings/users");
    expect(page.app.findAll("main .nb-row").map((row) => plain(row.text()))).toEqual([
      "aliceYou Alice Moreau, alice@example.net AdminLast signed in: Now",
      "ben Ben Okafor, ben@example.net OperatorLast signed in: 1 hour ago",
      "carlaLocked carla@example.net OperatorLast signed in: 1 hour ago",
      "dmitriLocked dmitri@example.net ViewerLast signed in: Dec 2",
      "erinCan’t sign in OperatorLast signed in: Not yet",
    ]);
    await page.app.findAll("main .nb-row")[1]!.trigger("click");
    await settled();
    expect(page.at()).toBe("/settings/users/ben");
    expect(page.app.get("h1").text()).toBe("benOperator");
    expect(document.title).toBe("ben · Netboot");
  });

  it("get another one, who is told a password and what they can do with it", async () => {
    const added = (body: unknown): User => user(6, (body as NewUser).username.trim().toLowerCase());
    const page = await open("/settings/users", { "POST /users": added });
    await page.press("Add user");
    expect(document.activeElement).toBe(page.field("Username"));
    expect(page.app.get(".nb-look").text()).toBe("Somebody newMachines, groups, networks and what they boot.");
    await page.fill("Username", "Frank ");
    const password = page.field("First password").value;
    expect(password).toMatch(/^\w+-\w+-\w+-\w+$/);
    await page.app.get("dialog input[value=viewer]").setValue();
    expect(page.app.get(".nb-look").text()).toBe("Frank Looks at everything, and changes nothing.");
    page.server.answers[ALL] = list(SELF, BEN, user(6, "frank"));
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith("POST /users", { username: "Frank ", password, role: "viewer" });
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(said()).toEqual(["frank is added."]);
    expect(page.app.findAll("main .nb-row")).toHaveLength(3);
  });

  it("say what is wrong with another one beside the field, or over the form", async () => {
    const taken = refuse(422, "username: Somebody else has this name.", {
      fields: { username: "Somebody else has this name.", password: "It has 5 characters, and needs at least 12." },
    });
    const page = await open("/settings/users", { "POST /users": taken });
    await page.press("Add user");
    await page.fill("First password", "short");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.findAll("dialog .invalid-feedback").map((one) => one.text())).toEqual([
      "Somebody else has this name.",
      "It has 5 characters, and needs at least 12.",
    ]);
    page.server.answers["POST /users"] = refuse(500, "The database does not answer.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });
});

describe("people from outside", () => {
  const note = (page: Opened): string =>
    plain(
      page.app
        .findAll("main .alert")
        .map((one) => one.text())
        .join(),
    );

  it.each<[Source[], string]>([
    [[], ""],
    [["oidc"], "People who come from OpenID Connect are added the first time they sign in. Sign-in says who may."],
    [
      ["oidc", "directory", "saml"],
      "People who come from OpenID Connect, the directory and SAML are added the first time they sign in. Sign-in says who may.",
    ],
  ])("are said to come by themselves, where there are such: %j", async (on, words) => {
    const page = await open("/settings/users", { "GET /settings/sign-in": ways(...on) });
    expect(note(page)).toBe(words);
    expect(page.app.findAll("main .alert a").map((one) => one.attributes("href"))).toEqual(
      words ? ["/settings/sign-in"] : [],
    );
  });

  it("are not spoken of when it is not known whether there are any, and the others are there", async () => {
    const page = await open("/settings/users", {
      "GET /settings/sign-in": refuse(500, "The database does not answer."),
    });
    expect([note(page), page.app.findAll("main .nb-row").length]).toEqual(["", 5]);
    await page.press("Add user");
    expect(page.app.findAll("dialog label.form-label").map((one) => one.text())).toEqual([
      "Username",
      "First password",
    ]);
  });

  it("are added from the directory by their name, and nothing else is asked", async () => {
    const page = await open("/settings/users", {
      "GET /settings/sign-in": ways("directory"),
      "POST /users": refuse(422, "username: Nobody there is called fara.", {
        fields: { username: "Nobody there is called fara." },
      }),
    });
    await page.press("Add user");
    expect(page.app.get(".nb-look").text()).toBe("Somebody newMachines, groups, networks and what they boot.");
    const kept = page.app.get("dialog select");
    expect(kept.findAll("option").map((one) => one.text())).toEqual(["Here", "In the directory"]);
    await page.fill("Username", "fara");
    await kept.setValue("directory");
    expect(page.app.findAll("dialog .nb-cards, dialog .nb-copy"), "a role and a password are none of ours").toEqual([]);
    expect(page.app.get(".nb-look").text()).toBe("faraTheir groups say what they can do.");
    expect(page.app.get(`[id="${kept.attributes("aria-describedby")}"]`).text()).toBe(
      "Their name, email and groups are looked up there.",
    );
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenLastCalledWith("POST /users", { username: "fara", source: "directory" });
    expect(page.app.get("dialog .invalid-feedback").text()).toBe("Nobody there is called fara.");
    expect(document.activeElement).toBe(page.field("Username"));

    page.server.answers["POST /users"] = refuse(422, "source: There is no directory.", {
      fields: { source: "There is no directory." },
    });
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect([kept.classes("is-invalid"), page.app.get("dialog .invalid-feedback").text()]).toEqual([
      true,
      "There is no directory.",
    ]);

    page.server.answers["POST /users"] = refuse(503, "The directory does not answer.");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.app.get("dialog [role=alert]").text()).toBe("The directory does not answer.");

    page.server.answers["POST /users"] = user(7, "farah", { source: "directory" });
    await page.fill("Username", "farah");
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(useToastsStore().items.at(-1)).toMatchObject({
      words: "farah is added.",
      more: "They sign in with the password they have in the directory.",
    });
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("are given a password here as before when that is wanted", async () => {
    const page = await open("/settings/users", {
      "GET /settings/sign-in": ways("directory"),
      "POST /users": user(6, "frank"),
    });
    await page.press("Add user");
    await page.fill("Username", "frank");
    await page.app.get("dialog select").setValue("directory");
    await page.app.get("dialog select").setValue("local");
    const password = page.field("First password").value;
    await page.app.get("dialog form").trigger("submit");
    await settled();
    expect(page.server.asked).toHaveBeenCalledWith("POST /users", { username: "frank", password, role: "operator" });
  });

  it("are out once they are in no group any more, which is said and not taken for a role", async () => {
    const GINA = user(6, "gina", { source: "directory", role: "" });
    const page = await open("/settings/users", { [ALL]: list(SELF, GINA), "GET /users/6": GINA });
    const row = page.app.findAll("main .nb-row")[1]!;
    expect(plain(row.text())).toBe("ginaCan’t sign in gina@example.net No roleLast signed in: 1 hour ago");
    await row.trigger("click");
    await settled();
    expect(page.app.get("h1").text()).toBe("ginaNo role");
    expect(note(page)).toBe(
      "They are in none of the groups that have a role here, so they can’t sign in. Sign-in says which groups do.",
    );
    expect(page.app.get("main .alert a").attributes("href")).toBe("/settings/sign-in");
    expect(page.app.findAll("main input[type=radio]:checked")).toEqual([]);
    expect(page.app.get(".nb-facts dd").text()).toBe("The directory");
    await page.press("Delete…");
    expect(page.app.get("dialog p").text()).toContain("If the directory still lets them in, they are added again");
    await page.press("Cancel");

    page.server.answers["GET /users/6"] = { ...GINA, disabled: true };
    page.server.answers["PATCH /users/6"] = { ...GINA, disabled: true };
    await page.press("Stop them signing in…");
    await page.press("Stop them");
    expect([page.app.get("h1").text(), note(page)], "that is why they can’t now").toEqual(["ginaCan’t sign in", ""]);
  });
});

describe("one user", () => {
  it("is changed, counted and saved together", async () => {
    const page = await open("/settings/users/ben", {
      "PATCH /users/2": { ...BEN, role: "admin", full_name: "Benjamin" },
    });
    expect(page.app.get(".nb-hero p").text()).toBe("Ben Okafor, ben@example.net. Last signed in 1 hour ago.");
    expect(page.app.findAll(".nb-facts dd").map((one) => plain(one.text()))).toEqual([
      "A password kept here",
      "1 hour ago",
      "Sep 20",
    ]);
    expect(bar(page)).toBe("");
    await page.app.get("form").trigger("submit");
    expect(page.server.asked, "there is nothing to save").toHaveBeenCalledTimes(2);
    await page.app.get("input[value=admin]").setValue();
    expect(bar(page)).toBe("You changed 1 thing");
    await page.fill("Full name", "Benjamin ");
    expect(bar(page)).toBe("You changed 2 things");
    page.server.answers["GET /users/2"] = { ...BEN, role: "admin", full_name: "Benjamin" };
    page.app.get<HTMLButtonElement>(".nb-save [type=submit]").element.focus();
    await page.press("Save");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /users/2", { role: "admin", full_name: "Benjamin " });
    expect(bar(page)).toBe("");
    expect(said()).toEqual(["Saved."]);
    expect(page.app.get("h1").text()).toBe("benAdmin");
    expect(page.field("Full name").value).toBe("Benjamin");
    expect(document.activeElement, "the button is gone that had the keyboard").toBe(page.app.get("main").element);
  });

  it("is put back as it is saved", async () => {
    const page = await open("/settings/users/ben");
    await page.fill("Full name", "Benjamin");
    await page.press("Undo");
    expect([bar(page), page.field("Full name").value]).toEqual(["", "Ben Okafor"]);
  });

  it("says what is wrong at the field, and goes there, or what else is in the way", async () => {
    const page = await open("/settings/users/ben", {
      "PATCH /users/2": refuse(422, "email: This is no address.", { fields: { email: "This is no address." } }),
    });
    await page.fill("Email", "ben");
    await page.press("Save");
    expect(document.activeElement).toBe(page.field("Email"));
    expect(page.app.get(".invalid-feedback").text()).toBe("This is no address.");
    expect(said()).toEqual([]);
    page.server.answers["PATCH /users/2"] = refuse(409, "ben is the only admin. Make somebody else one first.");
    await page.press("Save");
    expect(useToastsStore().items[0]).toMatchObject({
      words: "It is not saved.",
      more: "ben is the only admin. Make somebody else one first.",
    });
    expect(bar(page)).toBe("You changed 1 thing");
  });

  it("asks whoever leaves before it is saved", async () => {
    const page = await open("/settings/users/ben");
    const closing = (): boolean => {
      const event = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(closing()).toBe(false);
    await page.fill("Full name", "Benjamin");
    expect(closing(), "the browser asks when the tab is closed").toBe(true);
    const back = page.app.get("a.nb-back");
    await back.trigger("click");
    await settled();
    expect(page.app.get("dialog h2").text()).toBe("Leave without saving?");
    expect(page.app.get("dialog p").text()).toBe("You changed ben, and that is not saved.");
    expect(page.app.get("dialog li").text()).toBe("What you changed is lost");
    await page.press("Cancel");
    expect([page.at(), page.field("Full name").value]).toEqual(["/settings/users/ben", "Benjamin"]);
    await page.fill("Email", "benjamin@example.net");
    await back.trigger("click");
    await settled();
    expect(page.app.get("dialog li").text()).toBe("The 2 things you changed are lost");
    await page.press("Leave");
    expect(page.at()).toBe("/settings/users");
    expect(closing()).toBe(false);
    await page.router.push("/settings/users/carla");
    await settled();
    expect(page.at(), "it asks no more once the page is gone").toBe("/settings/users/carla");
  });

  it("is stopped from signing in, and let in again", async () => {
    const page = await open("/settings/users/ben", { "PATCH /users/2": refuse(500, "The database does not answer.") });
    await page.press("Stop them signing in…");
    expect(page.app.get("dialog h2").text()).toBe("Stop ben signing in?");
    await page.press("Stop them");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    page.server.answers["PATCH /users/2"] = { ...BEN, disabled: true };
    page.server.answers["GET /users/2"] = { ...BEN, disabled: true };
    await page.press("Stop them");
    expect(page.server.asked).toHaveBeenCalledWith("PATCH /users/2", { disabled: true });
    expect(page.app.get("h1").text()).toBe("benCan’t sign in");
    expect(page.app.text()).not.toContain("Stop them signing in…");

    page.server.answers["PATCH /users/2"] = refuse(500, "The database does not answer.");
    await page.press("Let them sign in again");
    expect(said()).toEqual(["ben can’t sign in any more.", "That did not work."]);
    page.server.answers["PATCH /users/2"] = BEN;
    page.server.answers["GET /users/2"] = BEN;
    await page.press("Let them sign in again");
    expect(said().at(-1)).toBe("ben can sign in again.");
    expect(page.app.get("h1").text()).toBe("benOperator");
  });

  it("is deleted, which leads back to the others, and asks no more about what was changed", async () => {
    const page = await open("/settings/users/ben", { "DELETE /users/2": undefined, [ALL]: list(SELF) });
    await page.fill("Full name", "Benjamin");
    await page.press("Delete…");
    expect(page.app.get("dialog p").text()).toContain("can’t be brought back");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
    await page.press("Delete…");
    await page.press("Delete");
    expect(page.at()).toBe("/settings/users");
    expect(page.app.find("dialog").exists()).toBe(false);
    expect(said()).toEqual(["ben is deleted."]);
  });

  it("is let in with another password once too many wrong ones have locked them out", async () => {
    const page = await open("/settings/users/dmitri", {
      "POST /users/4/password": refuse(422, "password: It has 5 characters, and needs at least 12.", {
        fields: { password: "It has 5 characters, and needs at least 12." },
      }),
    });
    expect(page.app.get("h1").text()).toBe("dmitriLocked");
    expect(note(page)).toBe(
      "Ten wrong passwords in a row, from where they have never signed in. Until 2:47 PM they can sign in only from " +
        "where they have before, or from anywhere if you reset the password.",
    );
    await page.press("Reset it…");
    expect(page.app.get("dialog h2").text()).toBe("Reset dmitri’s password");
    await page.press("Reset it");
    expect(page.app.get("dialog .invalid-feedback").text()).toBe("It has 5 characters, and needs at least 12.");
    page.server.answers["POST /users/4/password"] = refuse(500, "The database does not answer.");
    await page.press("Reset it");
    expect(page.app.get("dialog [role=alert]").text()).toBe("The database does not answer.");
    page.server.answers["POST /users/4/password"] = undefined;
    page.server.answers["GET /users/4"] = { ...DMITRI, locked_until: null };
    const password = page.field("New password").value;
    await page.press("Reset it");
    expect(page.server.asked).toHaveBeenCalledWith("POST /users/4/password", { password });
    expect(said()).toEqual(["The password of dmitri is reset."]);
    expect(page.app.find("main .alert").exists()).toBe(false);
    await page.press("Reset their password…");
    await page.press("Cancel");
    expect(page.app.find("dialog").exists()).toBe(false);
  });

  it("has no password here when somebody else keeps it, and is told where their role comes from", async () => {
    const page = await open("/settings/users/carla");
    expect(page.app.text()).not.toContain("Reset");
    expect(note(page)).toMatch(/ Until 2:47 PM they can sign in only from where they have before\.$/);
    expect(page.app.text()).toContain("Set again from their groups each time they sign in");
    expect(page.app.get(".nb-facts dd").text()).toBe("The directory");
    await page.press("Delete…");
    expect(page.app.get("dialog p").text()).toContain("If the directory still lets them in, they are added again");
  });

  it("is locked out of a single place, when the wrong passwords come from where they are themselves", async () => {
    const there = { locked_from: "10.20.0.7" };
    const page = await open("/settings/users/dmitri", {
      "GET /users/3": { ...CARLA, ...there },
      "GET /users/4": { ...DMITRI, ...there },
    });
    const says = "Ten wrong passwords in a row from 10.20.0.7. It opens there by itself at 2:47 PM";
    expect(note(page)).toBe(`${says}, or at once if you reset the password.`);
    await page.router.push("/settings/users/carla");
    await settled();
    expect(note(page)).toBe(`${says}.`);
  });

  it("has not signed in yet", async () => {
    const page = await open("/settings/users/erin");
    expect(page.app.get(".nb-hero p").text()).toBe("Has not signed in yet.");
    expect(page.app.findAll(".nb-facts dd")[1]!.text()).toBe("Not yet");
  });

  it("is not there, or not any more", async () => {
    const page = await open("/settings/users/mallory");
    expect(page.app.get("h1").text()).toBe("There is nothing here");
    expect(page.app.text()).toContain("Nothing here is called mallory. It may have another name by now.");
    expect(page.app.get("a.nb-back").attributes("href")).toBe("/settings/users");
  });
});

describe("oneself among the users", () => {
  it("can neither be stopped nor deleted, and has their own page for the rest", async () => {
    const page = await open("/settings/users/alice");
    expect(page.app.get(".nb-hero p").text()).toBe("Alice Moreau, alice@example.net. This is you.");
    expect(page.app.find("main .dropdown").exists()).toBe(false);
    expect(page.app.get(".nb-hero .btn").attributes("href")).toBe("/settings/account");
    expect(page.app.findAll(".nb-facts dd")[1]!.text()).toBe("Now");
  });

  it("may do less from then on when they say so, which the whole page knows", async () => {
    const page = await open("/settings/users/alice", { "PATCH /users/1": { ...SELF, role: "operator" } });
    await page.app.get("input[value=operator]").setValue();
    page.server.answers["GET /auth"] = signedIn({ role: "operator" });
    await page.press("Save");
    expect(useSessionStore().me).toEqual({ ...ALICE, role: "operator" });
    expect(page.at()).toBe("/settings/users/alice");
    expect(page.app.get("h1").text()).toBe("This page is for admins");
    expect(page.app.text()).not.toContain("Server");
  });
});
