// SPDX-License-Identifier: Apache-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { openApp, settled, type Opened } from "@/__tests__/app";
import { refuse, signedIn, type Answer } from "@/__tests__/server";
import type { Ways } from "@/features/ways/api";
import {
  at,
  failing,
  listed,
  NOW,
  off,
  peopled,
  said,
  SILENT,
  step,
  texts,
  words,
  WORKING,
} from "@/features/ways/__tests__/ways";

beforeEach(() => void vi.useFakeTimers({ now: NOW, toFake: ["Date"] }));
afterEach(() => vi.useRealTimers());

const ASK = "GET /settings/sign-in";
const AGAIN = "POST /settings/sign-in";
const WAYS: Ways = {
  kept_here: peopled("alice", "dmitri", "erin"),
  ways: [listed("oidc", { people: peopled("ben", "carla") }), off("directory"), off("saml")],
  encrypted_with: "/data/auth-encryption.key",
};
const with_ = (...ways: Ways["ways"]): Ways => ({ ...WAYS, ways });
const open = (ways: Ways = WAYS, more: Record<string, Answer> = {}): Promise<Opened> =>
  openApp("/settings/sign-in", { "GET /auth": signedIn(), [ASK]: ways, ...more });
const rows = (page: Opened): string[] => texts(page, "main .nb-row");
const calls = (page: Opened, request: string): number =>
  page.server.asked.mock.calls.filter(([one]) => one === request).length;

describe("the ways to sign in", () => {
  it("are listed with who uses them and how they do", async () => {
    const page = await open();
    expect(page.app.get("h1").text()).toBe("Sign-in");
    expect(document.title).toMatch(/^Sign-in/);
    expect(rows(page)).toEqual([
      "Accounts kept hereAlways alice, dmitri and erin. They work whatever else is on.",
      "OpenID ConnectWorking A button on the sign-in page. ben and carla use it.",
      "LDAP or Active DirectoryOff People use their directory password on the ordinary form.",
      "SAMLOff A button too, for a provider that offers only this.",
    ]);
    expect(page.app.findAll("main .nb-row").map((one) => one.attributes("href"))).toEqual([
      undefined,
      "/settings/sign-in/oidc",
      "/settings/sign-in/directory",
      "/settings/sign-in/saml",
    ]);
    expect(page.app.find("main [role=alert]").exists()).toBe(false);
  });

  it("name nobody who does not use them, and not everybody of many", async () => {
    const page = await open(
      with_(
        listed("oidc"),
        listed("directory", { people: { names: ["ann", "ben", "carla", "dora"], total: 1240 } }),
        listed("saml", { people: peopled("ben") }),
      ),
    );
    expect(rows(page).slice(1)).toEqual([
      "OpenID ConnectWorking A button on the sign-in page. Nobody has used it yet.",
      "LDAP or Active DirectoryWorking People use their directory password on the ordinary form. ann, ben, carla and 1,237 more use it.",
      "SAMLWorking A button on the sign-in page. ben uses it.",
    ]);
  });

  it("say of whoever came by one that is off now that they can’t sign in", async () => {
    const page = await open(
      with_(off("oidc", { set_up: true, people: peopled("ben", "carla") }), off("directory"), off("saml")),
    );
    expect(rows(page)[1]).toBe(
      "OpenID ConnectOff A button on the sign-in page. ben and carla can’t sign in while it is off.",
    );
  });

  it("say of one that nobody has asked yet that it is being asked, and ask every second until it has answered", async () => {
    vi.useFakeTimers({ now: NOW, toFake: ["Date", "setTimeout", "clearTimeout"] });
    const asking = { ...WORKING, state: "waiting" as const, asked_at: null, since: null, asking: true };
    const page = await open(with_(listed("oidc", { health: asking })));
    expect(rows(page)[1]).toContain("OpenID ConnectAsking…");
    let before = calls(page, ASK);
    const later = async (ms: number): Promise<number> => {
      vi.advanceTimersByTime(ms);
      await settled();
      const more = calls(page, ASK) - before;
      before += more;
      return more;
    };
    expect(await later(1000)).toBe(1);
    page.server.answers[ASK] = WAYS;
    expect(await later(1000)).toBe(1);
    expect(rows(page)[1]).toContain("OpenID ConnectWorking");
    expect(await later(5000), "it has answered").toBe(0);
    expect(await later(5000), "and is looked at now and then").toBe(1);
  });

  it("say where the key is that what is saved is encrypted with, once anything is", async () => {
    const page = await open();
    expect(texts(page, "main .alert")).toEqual([
      "Passwords and keys saved here are encrypted with /data/auth-encryption.key, which is not in the database. Back it up as well: without it they have to be typed in again.",
    ]);
    page.app.unmount();
    expect(texts(await open({ ...WAYS, encrypted_with: null }), "main .alert")).toEqual([]);
  });

  it("are only for admins", async () => {
    const page = await openApp("/settings/sign-in", { "GET /auth": signedIn({ role: "operator" }), [ASK]: WAYS });
    expect(calls(page, ASK)).toBe(0);
    expect(page.app.find("main .nb-row").exists()).toBe(false);
  });

  it("say why they cannot be read", async () => {
    const page = await open(WAYS, { [ASK]: refuse(500, "The database does not answer.") });
    expect(page.app.get("main [role=alert]").text()).toContain("The database does not answer.");
  });
});

describe("what people see", () => {
  const seen = (page: Opened): string[] => texts(page, ".nb-seen .btn");

  it("is the sign-in page with a button for each provider that is on, and nothing to press", async () => {
    const page = await open(
      with_(listed("oidc"), listed("directory"), listed("saml", { name: "Partners of Example" })),
    );
    expect(page.app.get(".nb-seen h1").text()).toBe("Sign in to Netboot");
    expect(seen(page)).toEqual(["Sign in", "Sign in with Example ID", "Partners of Example"]);
    const card = page.app.get(".nb-seen");
    expect(card.attributes()).toMatchObject({ inert: "", "aria-hidden": "true" });
    expect(card.findAll("a").map((one) => one.attributes("href"))).toEqual([undefined, undefined]);
    expect(card.find("input[type=password]").exists(), "a browser would fill it in").toBe(false);
  });

  it("is only the form while no provider is on", async () => {
    const page = await open(with_(off("oidc"), listed("directory"), off("saml")));
    expect(seen(page)).toEqual(["Sign in"]);
    expect(page.app.find(".nb-seen .nb-or").exists()).toBe(false);
  });
});

describe("a way that does not work", () => {
  const card = (page: Opened): string[] => texts(page, "main [role=alert] :is(h2, p)");
  const broken = with_(listed("oidc", { health: SILENT, people: peopled("ben") }), off("directory"), off("saml"));

  it("is said first, with since when and who can still sign in", async () => {
    const page = await open(broken);
    expect(card(page)).toEqual([
      "People can’t sign in with Example ID",
      "id.example.net has not answered since 2:20 PM. The 3 accounts kept here still work, and whoever is signed in stays signed in.",
    ]);
    expect(rows(page)[1]).toBe("OpenID ConnectNot working A button on the sign-in page. ben uses it.");
    expect(page.app.findAll("main .nb-mark"), "and its picture is marked").toHaveLength(1);
    expect(page.app.get("main [role=alert] a").attributes("href")).toBe("/settings/sign-in/oidc");
  });

  it("is said of a directory in words of its own, and of one account as one", async () => {
    const health = failing([step("reach", "failed", "dc.example.net does not answer")], at(21, 5, 22));
    const page = await open({ ...with_(listed("directory", { health })), kept_here: peopled("alice") });
    expect(card(page)).toEqual([
      "People can’t sign in with their directory password",
      "dc.example.net has not answered since yesterday, 9:05 PM. The account kept here still works, and whoever is signed in stays signed in.",
    ]);
  });

  it("says what is wrong with one that answers", async () => {
    const health = failing([
      step("reach", "passed", "Reached dc.example.net"),
      step("bind", "failed", "It does not take the bind account"),
    ]);
    const page = await open(with_(listed("directory", { health })));
    expect(card(page)[1]).toBe(
      "It does not take the bind account. It has been like that since 2:20 PM. The 3 accounts kept here still work, and whoever is signed in stays signed in.",
    );
  });

  it("is asked again, and is well if it answers", async () => {
    const page = await open(broken, { [AGAIN]: WAYS });
    await page.press("Try again");
    expect(said()).toEqual([["People can sign in with Example ID again."]]);
    expect(page.app.find("main [role=alert]").exists()).toBe(false);
    expect(rows(page)[1]).toContain("OpenID ConnectWorking");
  });

  it("is still said to be wrong if it does not", async () => {
    const both = with_(listed("oidc", { health: SILENT }), listed("saml", { name: "Partners", health: SILENT }));
    const page = await open(both, { [AGAIN]: both });
    await page.press("Try again");
    expect(said()).toEqual([["People still can’t sign in with Example ID and Partners."]]);
    expect(page.app.findAll("main [role=alert]")).toHaveLength(2);
  });

  it("says when nothing could be asked", async () => {
    const page = await open(broken, { [AGAIN]: refuse(500, "The database does not answer.") });
    await page.press("Try again");
    expect(said()).toEqual([["That did not work.", "The database does not answer."]]);
  });

  it("is asked once by whoever presses twice", async () => {
    let answer: (ways: Ways) => void = () => undefined;
    const page = await open(broken, { [AGAIN]: () => new Promise((resolve) => (answer = resolve)) });
    await page.press("Try again");
    await page.press("Try again");
    expect(calls(page, AGAIN)).toBe(1);
    expect(said()).toEqual([]);
    answer(WAYS);
    await settled();
    expect(said()).toHaveLength(1);
  });
});

describe("the words of a page", () => {
  it("leave no space before a full stop, or two in a row", async () => {
    const page = await open(with_(listed("oidc", { health: SILENT }), listed("directory"), listed("saml")));
    const all = page.app.get("main").text();
    expect(words(all)).not.toMatch(/\s[.,]/);
  });
});
