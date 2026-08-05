// SPDX-License-Identifier: Apache-2.0

import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, saves, signedIn } from "@/__tests__/server";
import type { Tried } from "@/features/ways/api";
import {
  at,
  failing,
  NOW,
  openWay,
  pathOf,
  said,
  sent,
  step,
  texts,
  untouched,
  words,
  WORKING,
} from "@/features/ways/__tests__/ways";

beforeEach(() => void vi.useFakeTimers({ now: NOW, toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const PATH = pathOf("directory");
const ASK = `GET ${PATH}`;
const CHANGE = `PATCH ${PATH}`;
const TRY = `POST ${PATH}/try`;
const DIRECTORY = sent("directory");
const DOWN = sent(
  "directory",
  {},
  {
    health: failing(
      [
        step("reach", "failed", "dc.example.net does not answer", "Nothing came back on port 636 in 10 seconds"),
        step("bind", "not_reached", "The bind account"),
      ],
      at(14, 20),
      "Is the address right, and may this server reach port 636 there?",
    ),
  },
);

const fields = (page: Opened, label: string): HTMLInputElement[] =>
  page.app.findAll<HTMLInputElement>(`[aria-label="${label}"]`).map((one) => one.element);
const GROUP = "The group’s distinguished name";
const groups = (page: Opened): string[][] =>
  fields(page, GROUP).map((one, i) => [one.value, fields(page, "What they are")[i]!.value]);
async function write(field: HTMLInputElement, value: string): Promise<void> {
  field.value = value;
  field.dispatchEvent(new Event(field.tagName === "SELECT" ? "change" : "input"));
  await flushPromises();
}
const changesOf = (page: Opened, request: string): unknown =>
  page.server.asked.mock.calls.filter(([one]) => one === request).at(-1)?.[1];
const wrong = (page: Opened): string[] => texts(page, ".invalid-feedback");
const isOpen = (page: Opened): boolean => page.app.get<HTMLDetailsElement>("details").element.open;
// The word before the colon is only heard.
const steps = (page: Opened): string[] => texts(page, ".nb-steps li");
const comesTo = (page: Opened): string[] => texts(page, ".nb-steps + [role=status]");
const card = (page: Opened): string[] => texts(page, ".nb-need :is(h2, p)");

describe("a directory that nobody has set up", () => {
  it("says what it takes, and is begun at a press", async () => {
    const page = await openWay(untouched("directory"));
    expect(texts(page, ".nb-empty")).toEqual([
      "Nobody signs in from a directory yetPeople use their directory password on the ordinary sign-in form. You need its address, an account that may look people up, and the groups that may use Netboot. Set it up",
    ]);
    expect(page.app.findAll("main h1")).toHaveLength(1);
    await page.press("Set it up");
    expect(texts(page, "h1")).toEqual(["LDAP or Active DirectoryNot saved yet"]);
    expect(document.activeElement?.id, "whoever goes by keys begins at the top of what is new").toBe("main");
    expect(page.app.find("[role=switch]").exists(), "saving it switches it on").toBe(false);
    expect(groups(page), "there is a row to begin with").toEqual([["", "admin"]]);
    expect(page.app.find(".nb-save").exists(), "nothing is changed yet").toBe(false);
  });

  it("is switched on by saving it", async () => {
    const page = await openWay(untouched("directory"));
    await page.press("Set it up");
    await page.fill("Address", "ldaps://dc.example.net");
    await page.fill("Where to look for people", "dc=example,dc=net");
    await write(fields(page, GROUP)[0]!, "cn=admins,dc=example,dc=net");
    saves(page.server, PATH, DIRECTORY);
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({
      directory_enabled: "true",
      directory_url: "ldaps://dc.example.net",
      directory_base_dn: "dc=example,dc=net",
      directory_group_roles: "cn=admins,dc=example,dc=net=admin",
    });
    expect(said()).toEqual([["Saved."]]);
    expect(texts(page, "h1")).toEqual(["LDAP or Active DirectoryWorking"]);
  });

  it("is not switched on where a variable has it off", async () => {
    const page = await openWay(untouched("directory", { fixed: { directory_enabled: "DIRECTORY_ENABLED" } }));
    await page.press("Set it up");
    await page.fill("Address", "ldaps://dc.example.net");
    saves(page.server, PATH, DIRECTORY);
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ directory_url: "ldaps://dc.example.net" });
  });
});

describe("the settings of a directory", () => {
  it("say how it does, and by what", async () => {
    const page = await openWay(DIRECTORY);
    expect(document.title).toMatch(/^LDAP or Active Directory/);
    expect(texts(page, ".nb-hero p")).toEqual([
      "People use their directory password on the ordinary sign-in form. It answered 5 minutes ago.",
    ]);
    expect(page.field("Address").value).toBe("ldaps://dc.example.net");
    expect(groups(page)).toEqual([
      ["cn=admins,dc=example,dc=net", "admin"],
      ["cn=staff,dc=example,dc=net", "viewer"],
    ]);
    expect(texts(page, "main .alert"), "nothing is wrong with it").toEqual([]);
  });

  it("are switched off like anything else is changed", async () => {
    const page = await openWay(DIRECTORY);
    await page.app.get("[role=switch]").setValue(false);
    saves(
      page.server,
      PATH,
      sent("directory", { directory_enabled: "false" }, { on: false, health: { ...WORKING, state: "off" } }),
    );
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ directory_enabled: "false" });
    expect(texts(page, "h1")).toEqual(["LDAP or Active DirectoryOff"]);
    expect(texts(page, ".nb-hero p"), "nobody asks it").toEqual([
      "People use their directory password on the ordinary sign-in form.",
    ]);
  });

  it("warn of passwords that are not encrypted on their way, and can encrypt them", async () => {
    const page = await openWay(sent("directory", { directory_url: "ldap://dc.example.net:389" }));
    expect(texts(page, "main .alert")).toEqual(["Passwords would cross the network unencrypted. Encrypt it"]);
    await page.press("Encrypt it");
    expect(page.field("Address").value, "port 389 has no encryption").toBe("ldaps://dc.example.net");
    expect(texts(page, "main .alert")).toEqual([]);
    await page.fill("Address", " LDAP://dc.example.net:10389 ");
    await page.press("Encrypt it");
    expect(page.field("Address").value, "another port is meant").toBe("ldaps://dc.example.net:10389");
  });

  it("do not warn of it with StartTLS, and offer nothing that a variable has set", async () => {
    const page = await openWay(
      sent("directory", { directory_url: "ldap://dc.example.net", directory_start_tls: "true" }),
    );
    expect(texts(page, "main .alert")).toEqual([]);
    await page.app.get(`#${page.field("StartTLS, for an address that begins with ldap://").id}`).setValue(false);
    expect(texts(page, "main .alert")).toHaveLength(1);
    page.app.unmount();
    const fixed = await openWay(
      sent("directory", { directory_url: "ldap://dc.example.net" }, { fixed: { directory_url: "DIRECTORY_URL" } }),
    );
    expect(texts(fixed, "main .alert")).toEqual(["Passwords would cross the network unencrypted."]);
  });

  it("cannot be changed where the server was started with them", async () => {
    const names = Object.keys(DIRECTORY.settings).concat("directory_bind_password");
    const page = await openWay(
      sent("directory", {}, { fixed: Object.fromEntries(names.map((name) => [name, name.toUpperCase()])) }),
    );
    const mine = page.app.findAll<HTMLInputElement>("main :is(input, select, textarea)").map((one) => one.element);
    const free = mine.filter((one) => !one.disabled).map((one) => one.labels?.[0]?.textContent.trim());
    expect(free, "it can be tried all the same").toEqual(["Somebody’s name", "Their password"]);
    const says = page.app.get("main").text();
    for (const name of names) expect(words(says)).toContain(`Set by ${name.toUpperCase()} where this server starts.`);
    expect(page.app.findAll("button").map((one) => one.text())).not.toContain("Add a group");
    expect(
      page.app.findAll("button").map((one) => one.text()),
      "nor taken away",
    ).not.toContain("Take it away");
  });

  it("are read again now and then, and what somebody has typed stays", async () => {
    vi.useFakeTimers({ now: NOW, toFake: ["Date", "setTimeout", "clearTimeout"] });
    const page = await openWay(DIRECTORY);
    await page.fill("Address", "ldaps://typed.example.net");
    page.server.answers[ASK] = { ...DOWN, settings: { ...DOWN.settings, directory_base_dn: "dc=other" } };
    vi.advanceTimersByTime(10_000);
    await settled();
    expect(card(page)[0]).toBe("The directory does not answer");
    expect(page.field("Address").value).toBe("ldaps://typed.example.net");
    expect(page.field("Where to look for people").value).toBe("dc=other");
  });

  it("say at each field what is wrong with it, and open what is folded away for that", async () => {
    const page = await openWay(DIRECTORY);
    expect(isOpen(page)).toBe(false);
    await page.fill("How long to wait", "soon");
    page.server.answers[CHANGE] = refuse(422, "Write how long, such as 10s.", {
      fields: { directory_timeout: "Write how long, such as 10s." },
    });
    await page.press("Save");
    expect(isOpen(page)).toBe(true);
    expect(wrong(page)).toEqual(["Write how long, such as 10s."]);
    expect(document.activeElement).toBe(page.field("How long to wait"));
    expect(said(), "it is said at the field").toEqual([]);
  });

  it("have what is folded away open where something in it was set", async () => {
    const page = await openWay(sent("directory", { directory_insecure_skip_verify: "true" }));
    expect(isOpen(page)).toBe(true);
    expect(words(page.app.get("details").text())).toContain(
      "Anybody on the network could then pose as the directory and collect passwords.",
    );
  });

  it("cannot be found for a way that there is not", async () => {
    const page = await openApp("/settings/sign-in/kerberos", { "GET /auth": signedIn() });
    expect(page.server.asked).not.toHaveBeenCalledWith("GET /settings/sign-in/kerberos");
    expect(page.router.currentRoute.value.name).toBe("not-found");
  });
});

describe("a saved password", () => {
  const LABEL = "Its password";
  const help = (page: Opened): string => words(page.field(LABEL).closest("div")!.textContent);

  it("is never shown, and stays while nothing is typed", async () => {
    const page = await openWay(DIRECTORY);
    expect(page.field(LABEL).value).toBe("");
    expect(page.field(LABEL).type).toBe("password");
    expect(page.field(LABEL).autocomplete, "a browser has nothing to do with it").toBe("new-password");
    expect(page.field(LABEL).placeholder).toBe("Saved. Leave it empty to keep it");
    await page.fill(LABEL, "typed");
    await page.fill(LABEL, "");
    expect(page.app.find(".nb-save").exists()).toBe(false);
  });

  it("is sent once another is typed, and only then", async () => {
    const page = await openWay(DIRECTORY);
    await page.fill("Where to look for people", "dc=example,dc=net");
    saves(page.server, PATH, DIRECTORY);
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ directory_base_dn: "dc=example,dc=net" });
    await page.fill(LABEL, "correct horse");
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ directory_bind_password: "correct horse" });
    expect(page.field(LABEL).value, "and it is out of the page again").toBe("");
    expect(page.app.find(".nb-save").exists()).toBe(false);
  });

  it("can be taken away, and kept after all", async () => {
    const page = await openWay(DIRECTORY);
    await page.press("Take it away");
    expect(page.field(LABEL).placeholder).toBe("It goes when you save");
    await page.press("Keep it");
    expect(page.app.find(".nb-save").exists()).toBe(false);
    await page.press("Take it away");
    saves(page.server, PATH, sent("directory", {}, { secrets: { directory_bind_password: false } }));
    await page.press("Save");
    expect(changesOf(page, CHANGE)).toEqual({ directory_bind_password: "" });
    expect(page.field(LABEL).placeholder).toBe("");
    expect(help(page)).not.toContain("Take it away");
  });

  it("does not say that it can be kept once it is refused, and can still be taken away", async () => {
    const page = await openWay(DIRECTORY);
    await page.fill("Address", "ldaps://other.example.net");
    const why = "What was saved can’t be used. Type it again.";
    page.server.answers[CHANGE] = refuse(422, why, { fields: { directory_bind_password: why } });
    await page.press("Save");
    expect(wrong(page)).toEqual([why]);
    expect(page.field(LABEL).placeholder).toBe("");
    expect(document.activeElement).toBe(page.field(LABEL));
    await page.press("Take it away");
    expect(page.field(LABEL).placeholder).toBe("It goes when you save");
  });
});

describe("who gets what", () => {
  const roles = (page: Opened): unknown =>
    (changesOf(page, CHANGE) as { directory_group_roles: string }).directory_group_roles;

  it("is a role for each group, which can be added, changed and taken away", async () => {
    const page = await openWay(DIRECTORY);
    await page.press("Add a group");
    expect(document.activeElement).toBe(fields(page, GROUP)[2]);
    expect(page.app.find(".nb-save").exists(), "one without a name is only on the page").toBe(false);
    await write(fields(page, GROUP)[2]!, "ou=ops,dc=example,dc=net");
    await write(fields(page, "What they are")[2]!, "operator");
    await write(fields(page, "What they are")[1]!, "operator");
    await page.app.get('[aria-label="Take cn=admins,dc=example,dc=net away"]').trigger("click");
    expect(document.activeElement?.textContent?.trim(), "the keyboard is not lost").toBe("Add a group");
    saves(page.server, PATH, DIRECTORY);
    await page.press("Save");
    expect(roles(page)).toBe("cn=staff,dc=example,dc=net=operator\nou=ops,dc=example,dc=net=operator");
  });

  it("is shown as it is saved, and as it was after an undo", async () => {
    const page = await openWay(DIRECTORY);
    await write(fields(page, GROUP)[0]!, "cn=typo");
    await page.press("Undo");
    expect(groups(page)[0]).toEqual(["cn=admins,dc=example,dc=net", "admin"]);
    await write(fields(page, GROUP)[0]!, "  CN=Admins, DC=example, DC=net ");
    saves(page.server, PATH, sent("directory", { directory_group_roles: "CN=Admins, DC=example, DC=net=admin" }));
    await page.press("Save");
    expect(groups(page)).toEqual([["CN=Admins, DC=example, DC=net", "admin"]]);
  });

  it("keeps what somebody else has made of the other groups", async () => {
    const page = await openWay(DIRECTORY);
    await page.press("Add a group");
    const mine = fields(page, GROUP)[2]!;
    await write(mine, "ou=ops,dc=example,dc=net");
    const theirs = "cn=staff,dc=example,dc=net=operator\ncn=night,dc=example,dc=net=viewer";
    page.server.answers[ASK] = sent("directory", { directory_group_roles: theirs });
    const all =
      "cn=staff,dc=example,dc=net=operator\nou=ops,dc=example,dc=net=viewer\ncn=night,dc=example,dc=net=viewer";
    saves(page.server, PATH, sent("directory", { directory_group_roles: all }));
    await page.press("Save");
    expect(roles(page), "one is taken away, one has another role, and one is new").toBe(all);
    expect(groups(page).map(([group]) => group)).toEqual([
      "cn=staff,dc=example,dc=net",
      "ou=ops,dc=example,dc=net",
      "cn=night,dc=example,dc=net",
    ]);
    expect(fields(page, GROUP)[1], "whoever writes there is still in it").toBe(mine);
  });

  it("names the group that is refused", async () => {
    const page = await openWay(DIRECTORY);
    await write(fields(page, GROUP)[1]!, "staff");
    const why = "“staff” is not the whole name of a group.";
    page.server.answers[CHANGE] = refuse(422, why, { fields: { directory_group_roles: why } });
    await page.press("Save");
    expect(wrong(page)).toEqual([why]);
    expect(fields(page, GROUP).map((one) => one.getAttribute("aria-invalid"))).toEqual([null, "true"]);
    const line = document.getElementById(fields(page, GROUP)[1]!.getAttribute("aria-describedby")!);
    expect(line?.textContent).toBe(why);
    expect(document.activeElement).toBe(fields(page, GROUP)[1]);
  });

  it("says what comes of it when everybody is an admin, or nobody is anything", async () => {
    const page = await openWay(sent("directory", { directory_default_role: "admin" }));
    expect(texts(page, "main .alert")).toEqual(["Everybody who can sign in there could wipe any machine here."]);
    expect(words(page.app.get("main").text())).not.toContain("gets the higher role");
    page.app.unmount();
    const none = await openWay(sent("directory", { directory_group_roles: "" }));
    expect(texts(none, "main .alert")).toEqual(["No group has a role, so nobody could sign in."]);
    expect(groups(none)).toEqual([]);
    await write(none.field("Everybody else"), "viewer");
    expect(texts(none, "main .alert")).toEqual([]);
  });
});

describe("trying a directory", () => {
  const IN: Tried = {
    good: true,
    says: "farah would sign in as an operator.",
    steps: [
      step("reach", "passed", "Reached dc.example.net"),
      step("person", "passed", "Found Farah Nasser", "cn=Farah Nasser,ou=people,dc=example,dc=net"),
      step("password", "passed", "The password is right"),
    ],
  };
  const NOT: Tried = {
    good: false,
    says: "Everything else is right. Type their password again.",
    steps: [
      step("reach", "passed", "Reached dc.example.net"),
      step("password", "failed", "It would not take that password", "LDAP result 49: invalid credentials"),
      step("groups", "not_reached", "Which groups they are in"),
    ],
  };
  async function as(page: Opened, name: string, password: string): Promise<void> {
    await page.fill("Somebody’s name", name);
    await page.fill("Their password", password);
  }

  it("says step by step whom it would let in, and as what", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: IN });
    await as(page, "farah", "correct horse");
    await page.press("Try it");
    expect(changesOf(page, TRY)).toEqual({ settings: {}, username: "farah", password: "correct horse" });
    expect(steps(page)).toEqual([
      "Done: Reached dc.example.net",
      "Done: Found Farah Nassercn=Farah Nasser,ou=people,dc=example,dc=net",
      "Done: The password is right",
    ]);
    expect(texts(page, ".nb-steps code"), "the address stands apart").toEqual(["dc.example.net"]);
    expect(comesTo(page)).toEqual(["farah would sign in as an operator."]);
    expect(page.app.find(".alert-success").exists()).toBe(true);
    expect(page.app.findAll("button").map((one) => one.text())).toContain("Try again");
    expect(changesOf(page, CHANGE), "nothing is saved by it").toBeUndefined();
  });

  it("says where it stops, and what that means", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: NOT });
    await as(page, "farah", "wrong");
    await page.press("Try it");
    expect(steps(page)).toEqual([
      "Done: Reached dc.example.net",
      "Failed: It would not take that passwordLDAP result 49: invalid credentials",
      "Which groups they are in",
    ]);
    expect(comesTo(page)).toEqual(["Everything else is right. Type their password again."]);
    expect(page.app.find(".alert-warning").exists()).toBe(true);
  });

  it("goes by what is on the page, which stays unsaved", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: IN });
    await page.fill("Address", "ldaps://new.example.net");
    await page.fill("Its password", "for the new one");
    await page.press("Try it");
    expect(changesOf(page, TRY)).toEqual({
      settings: { directory_url: "ldaps://new.example.net", directory_bind_password: "for the new one" },
      username: "",
      password: "",
    });
    expect(texts(page, ".nb-save p")).toEqual(["You changed 2 things"]);
  });

  it("begins with Enter in its own fields, which saves nothing", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: IN });
    await page.fill("Address", "ldaps://new.example.net");
    await page.fill("Somebody’s name", "farah");
    const enter = new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true });
    page.field("Their password").dispatchEvent(enter);
    await settled();
    expect(enter.defaultPrevented, "a browser would send the form").toBe(true);
    expect(comesTo(page)).toEqual(["farah would sign in as an operator."]);
    expect(changesOf(page, CHANGE)).toBeUndefined();
  });

  it("is of before once something on the page is changed", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: IN });
    await page.press("Try it");
    await page.fill("Address", "ldaps://new.example.net");
    expect(comesTo(page)).toEqual(["Something on this page has changed since. Try it again."]);
    await page.press("Undo");
    expect(comesTo(page)).toEqual(["farah would sign in as an operator."]);
  });

  it("says at its field what it cannot be tried with", async () => {
    const page = await openWay(DIRECTORY);
    await page.fill("Address", "dc.example.net");
    const why = "This has to look like ldaps://dc.example.com.";
    page.server.answers[TRY] = refuse(422, why, { fields: { directory_url: why } });
    await page.press("Try it");
    expect(wrong(page)).toEqual([why]);
    expect(document.activeElement).toBe(page.field("Address"));
    expect(texts(page, "main [role=alert]"), "it is said once").toEqual([]);
    page.server.answers[TRY] = IN;
    await page.press("Try it");
    expect(wrong(page)).toEqual([]);
  });

  it("says by itself what no field is wrong with", async () => {
    const why = "Too many tries from here. Wait a minute.";
    const page = await openWay(DIRECTORY, { [TRY]: refuse(429, why) });
    await page.press("Try it");
    expect(texts(page, "main [role=alert]")).toEqual([why]);
    expect(steps(page)).toEqual([]);
    delete page.server.answers[TRY];
    await page.press("Try it");
    expect(texts(page, "main [role=alert]"), "nor could the server be asked").toHaveLength(1);
  });

  it("takes a moment, and another press meanwhile does nothing", async () => {
    let answer: (tried: Tried) => void = () => undefined;
    const page = await openWay(DIRECTORY, { [TRY]: () => new Promise((resolve) => (answer = resolve)) });
    await page.press("Try it");
    await page.press("Trying it…");
    expect(page.server.asked.mock.calls.filter(([one]) => one === TRY)).toHaveLength(1);
    answer(IN);
    await settled();
    expect(comesTo(page)).toHaveLength(1);
  });

  it("is over once what was tried is saved", async () => {
    const page = await openWay(DIRECTORY, { [TRY]: IN });
    await page.fill("Address", "ldaps://new.example.net");
    await page.press("Try it");
    saves(page.server, PATH, sent("directory", { directory_url: "ldaps://new.example.net" }));
    await page.press("Save");
    expect(steps(page)).toEqual([]);
  });
});

describe("a directory that does not work", () => {
  it("says so first, and how far this server comes with it", async () => {
    const page = await openWay(DOWN);
    expect(texts(page, "h1")).toEqual(["LDAP or Active DirectoryNot working"]);
    expect(card(page)).toEqual([
      "The directory does not answer",
      "dc.example.net has not answered since 2:20 PM, so nobody can sign in with a directory password. The accounts kept here still work, and whoever is signed in stays signed in.",
    ]);
    expect(steps(page)).toEqual([
      "Failed: dc.example.net does not answerNothing came back on port 636 in 10 seconds",
      "The bind account",
    ]);
    expect(comesTo(page)).toEqual(["Is the address right, and may this server reach port 636 there?"]);
    await page.fill("Address", "ldaps://new.example.net");
    expect(comesTo(page)).toEqual(["Something on this page has changed since. Try it again."]);
  });

  it("says what else is wrong with it", async () => {
    const health = failing([step("bind", "failed", "It does not take the bind account")]);
    const page = await openWay(sent("directory", {}, { health }));
    expect(card(page)).toEqual([
      "The directory does not take the bind account",
      "Nobody can sign in with a directory password since 2:20 PM. The accounts kept here still work, and whoever is signed in stays signed in.",
    ]);
  });

  it("is well again at once when it answers whoever tries it", async () => {
    const good: Tried = { good: true, says: "It answers.", steps: [step("reach", "passed", "Reached dc.example.net")] };
    const page = await openWay(DOWN, { [TRY]: good });
    page.server.answers["POST /settings/sign-in"] = () => {
      page.server.answers[ASK] = DIRECTORY;
      return {};
    };
    await page.press("Try again");
    expect(texts(page, "h1")).toEqual(["LDAP or Active DirectoryWorking"]);
    expect(card(page)).toEqual([]);
    expect(comesTo(page)).toEqual(["It answers."]);
  });

  it("is not said to be well by a trial of something else", async () => {
    const good: Tried = { good: true, says: "It answers.", steps: [] };
    const page = await openWay(DOWN, { [TRY]: good });
    await page.fill("Address", "ldaps://new.example.net");
    await page.press("Try again");
    expect(page.server.asked).not.toHaveBeenCalledWith("POST /settings/sign-in");
    expect(card(page)[0]).toBe("The directory does not answer");
  });
});
